package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// --- upload (files and whole directory trees, streamed to disk) ---

type uploadResult struct {
	Path   string `json:"path"`
	Status string `json:"status"` // ok | skipped | error
	Error  string `json:"error,omitempty"`
	Size   int64  `json:"size,omitempty"`
}

// handleUpload consumes a multipart body part by part so arbitrarily large
// files never sit in memory. The client sends, in order:
//   - one "directories" JSON field listing relative dirs to create
//     (so empty folders from a drag-and-drop survive), then
//   - for each file: a "relative_path" field immediately followed by the
//     "file" part. A separate field is required because Go's multipart
//     parser reduces the filename to its base name.
func (a *app) handleUpload(w http.ResponseWriter, r *http.Request) {
	dirRel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dirAbs, err := a.resolve(dirRel)
	if err != nil {
		writePathError(w, err)
		return
	}
	if st, err := os.Stat(dirAbs); err != nil || !st.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "上传目标不是目录")
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "1"
	if a.cfg.MaxUploadBytes > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadBytes+(10<<20))
	}
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "需要 multipart/form-data 上传")
		return
	}

	var results []uploadResult
	var pendingRel string
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "上传数据损坏: "+err.Error())
			return
		}
		switch part.FormName() {
		case "directories":
			data, _ := io.ReadAll(io.LimitReader(part, 1<<20))
			var dirs []string
			if json.Unmarshal(data, &dirs) == nil {
				for _, d := range dirs {
					if _, err := a.makeDirsWithin(dirRel, d); err != nil {
						results = append(results, uploadResult{
							Path: d, Status: "error", Error: err.Error()})
					}
				}
			}
		case "relative_path":
			data, _ := io.ReadAll(io.LimitReader(part, 4096))
			pendingRel = string(data)
		case "file":
			rel := pendingRel
			if rel == "" {
				rel = part.FileName()
			}
			pendingRel = ""
			res := a.saveUploadedFile(dirRel, rel, part, overwrite)
			results = append(results, res)
		default:
			_, _ = io.Copy(io.Discard, part)
		}
		_ = part.Close()
	}
	if results == nil {
		results = []uploadResult{}
	}
	okCount := 0
	for _, res := range results {
		if res.Status == "ok" {
			okCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": okCount > 0, "uploaded": okCount, "results": results,
	})
}

// makeDirsWithin creates dirRel/sub (and parents) after validating every
// component, returning the absolute path.
func (a *app) makeDirsWithin(dirRel, sub string) (string, error) {
	subRel, err := normalizeRel(sub)
	if err != nil {
		return "", err
	}
	if subRel == "." {
		return a.resolve(dirRel)
	}
	for _, comp := range strings.Split(subRel, "/") {
		if err := validateName(comp); err != nil {
			return "", err
		}
	}
	fullRel := joinRel(dirRel, subRel)
	abs, err := a.resolve(fullRel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	// Re-resolve after creation in case a component was a symlink.
	return a.resolve(fullRel)
}

func (a *app) saveUploadedFile(dirRel, relPath string, src io.Reader, overwrite bool) uploadResult {
	fail := func(err error) uploadResult {
		_, _ = io.Copy(io.Discard, src)
		return uploadResult{Path: relPath, Status: "error", Error: err.Error()}
	}
	clean, err := normalizeRel(relPath)
	if err != nil || clean == "." {
		return fail(errors.New("文件路径不合法"))
	}
	for _, comp := range strings.Split(clean, "/") {
		if err := validateName(comp); err != nil {
			return fail(err)
		}
	}
	parentAbs, err := a.makeDirsWithin(dirRel, parentRel(clean))
	if err != nil {
		return fail(err)
	}
	name := path.Base(clean)
	destAbs := filepath.Join(parentAbs, name)
	displayPath := joinRel(dirRel, clean)

	if st, err := os.Lstat(destAbs); err == nil {
		if st.IsDir() {
			return fail(errors.New("同名目录已存在"))
		}
		if !overwrite {
			_, _ = io.Copy(io.Discard, src)
			return uploadResult{Path: displayPath, Status: "skipped",
				Error: "文件已存在，未覆盖"}
		}
	}

	// Write to a temp file in the same directory, then rename into place:
	// a dropped connection never leaves a truncated file under the real name.
	tmp, err := os.CreateTemp(parentAbs, ".upload-*")
	if err != nil {
		return fail(err)
	}
	tmpName := tmp.Name()
	size, copyErr := io.Copy(tmp, src)
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpName)
		if copyErr != nil {
			return uploadResult{Path: displayPath, Status: "error", Error: copyErr.Error()}
		}
		return uploadResult{Path: displayPath, Status: "error", Error: closeErr.Error()}
	}
	_ = os.Chmod(tmpName, 0o644)
	if err := os.Rename(tmpName, destAbs); err != nil {
		_ = os.Remove(tmpName)
		return uploadResult{Path: displayPath, Status: "error", Error: err.Error()}
	}
	return uploadResult{Path: displayPath, Status: "ok", Size: size}
}

// --- download: single file, one directory as zip, many items as zip ---

func contentDisposition(disposition, filename string) string {
	// RFC 5987 encoding so Chinese filenames survive.
	var b strings.Builder
	for _, c := range []byte(filename) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || strings.ContainsRune("!#$&+-.^_`|~", rune(c)) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return disposition + "; filename*=UTF-8''" + b.String()
}

func (a *app) handleDownload(w http.ResponseWriter, r *http.Request) {
	rel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil || rel == "." {
		writeJSONError(w, http.StatusBadRequest, "缺少文件路径")
		return
	}
	abs, err := a.resolve(rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	if st.IsDir() {
		a.streamZip(w, []string{rel})
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", contentDisposition("attachment", path.Base(rel)))
	w.Header().Set("Content-Type", "application/octet-stream")
	// ServeContent gives Range support, so interrupted downloads can resume.
	http.ServeContent(w, r, path.Base(rel), st.ModTime(), f)
}

type zipRequest struct {
	Paths []string `json:"paths"`
}

func (a *app) handleDownloadZip(w http.ResponseWriter, r *http.Request) {
	var paths []string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var req zipRequest
		if err := decodeJSON(w, r, &req, 1<<20); err != nil {
			writeJSONError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		paths = req.Paths
	} else {
		// Plain form post (the browser streams the response to disk).
		if err := r.ParseForm(); err != nil {
			writeJSONError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		paths = r.Form["paths"]
	}
	if len(paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "没有选择要下载的项目")
		return
	}
	a.streamZip(w, paths)
}

type zipItem struct {
	abs     string
	arcName string
	size    int64
	modTime time.Time
	isDir   bool
}

func (a *app) collectZipItems(rels []string) ([]zipItem, string, error) {
	var items []zipItem
	usedTop := map[string]int{}
	zipName := ""
	for _, raw := range rels {
		rel, err := normalizeRel(raw)
		if err != nil || rel == "." {
			return nil, "", errors.New("不能打包根目录本身，请选择其中的文件或目录")
		}
		abs, err := a.resolve(rel)
		if err != nil {
			return nil, "", err
		}
		st, err := os.Stat(abs)
		if err != nil {
			return nil, "", err
		}
		top := path.Base(rel)
		// De-duplicate colliding top-level names from different folders.
		if n := usedTop[top]; n > 0 {
			ext := path.Ext(top)
			top = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(top, ext), n+1, ext)
		}
		usedTop[path.Base(rel)]++
		if len(rels) == 1 {
			zipName = top + ".zip"
		}
		if !st.IsDir() {
			items = append(items, zipItem{abs, top, st.Size(), st.ModTime(), false})
			continue
		}
		items = append(items, zipItem{abs, top + "/", 0, st.ModTime(), true})
		err = filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // skip unreadable entries rather than aborting
			}
			if p == abs {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil // never follow symlinks into a download
			}
			relToDir, err := filepath.Rel(abs, p)
			if err != nil {
				return nil
			}
			arc := top + "/" + filepath.ToSlash(relToDir)
			info, err := d.Info()
			if err != nil {
				return nil
			}
			if d.IsDir() {
				items = append(items, zipItem{p, arc + "/", 0, info.ModTime(), true})
			} else if d.Type().IsRegular() {
				items = append(items, zipItem{p, arc, info.Size(), info.ModTime(), false})
			}
			return nil
		})
		if err != nil {
			return nil, "", err
		}
	}
	if zipName == "" {
		zipName = "download-" + time.Now().Format("20060102-150405") + ".zip"
	}
	return items, zipName, nil
}

func (a *app) streamZip(w http.ResponseWriter, rels []string) {
	items, zipName, err := a.collectZipItems(rels)
	if err != nil {
		writePathError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", zipName))
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	for _, item := range items {
		method := uint16(zip.Deflate)
		if item.isDir || storedExts[strings.ToLower(path.Ext(item.arcName))] {
			method = zip.Store
		}
		hdr := &zip.FileHeader{Name: item.arcName, Method: method}
		hdr.SetModTime(item.modTime)
		if item.isDir {
			hdr.SetMode(0o755 | os.ModeDir)
		} else {
			hdr.SetMode(0o644)
		}
		out, err := zw.CreateHeader(hdr)
		if err != nil {
			break
		}
		if item.isDir {
			continue
		}
		f, err := os.Open(item.abs)
		if err != nil {
			continue
		}
		_, _ = io.Copy(out, f)
		_ = f.Close()
	}
	_ = zw.Close()
}

// --- inline preview (image / PDF / video / audio / text) ---

func (a *app) handlePreview(w http.ResponseWriter, r *http.Request) {
	rel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil || rel == "." {
		writeJSONError(w, http.StatusBadRequest, "缺少文件路径")
		return
	}
	abs, err := a.resolve(rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	if st.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "目录不能预览")
		return
	}
	kind := kindOf(path.Base(rel), false)
	switch kind {
	case kindImage, kindVideo, kindAudio, kindPDF, kindText:
	default:
		writeJSONError(w, http.StatusUnsupportedMediaType, "该类型不支持在线预览，请下载后查看")
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", mimeOf(path.Base(rel)))
	w.Header().Set("Content-Disposition", contentDisposition("inline", path.Base(rel)))
	w.Header().Set("Cache-Control", "private, max-age=300")
	if kind == kindText || strings.HasSuffix(strings.ToLower(rel), ".svg") {
		// A stored HTML/SVG file must not run script in our origin when
		// opened directly. (PDF/video are left alone: sandboxing them
		// breaks the browser's built-in viewers.)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	// ServeContent handles Range requests: video/audio seeking and PDF
	// progressive loading depend on it.
	http.ServeContent(w, r, path.Base(rel), st.ModTime(), f)
}

// --- text editing ---

func isProbablyText(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	for _, b := range data {
		if b == 0 {
			return false
		}
	}
	return utf8.Valid(data)
}

func (a *app) handleGetText(w http.ResponseWriter, r *http.Request) {
	rel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil || rel == "." {
		writeJSONError(w, http.StatusBadRequest, "缺少文件路径")
		return
	}
	abs, err := a.resolve(rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	if st.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "目录不能编辑")
		return
	}
	if st.Size() > a.cfg.MaxEditBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge,
			fmt.Sprintf("文件 %s 超过在线编辑上限 %s，请下载后编辑",
				formatBytes(st.Size()), formatBytes(a.cfg.MaxEditBytes)))
		return
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	if !isProbablyText(data) {
		writeJSONError(w, http.StatusUnsupportedMediaType,
			"该文件不是 UTF-8 文本，不支持在线编辑")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     rel,
		"content":  string(data),
		"size":     st.Size(),
		"modified": st.ModTime().Format(time.RFC3339Nano),
	})
}

type putTextRequest struct {
	Path             string `json:"path"`
	Content          string `json:"content"`
	ExpectedModified string `json:"expected_modified"`
}

func (a *app) handlePutText(w http.ResponseWriter, r *http.Request) {
	var req putTextRequest
	if err := decodeJSON(w, r, &req, a.cfg.MaxEditBytes+(1<<20)); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误或内容过大")
		return
	}
	if int64(len(req.Content)) > a.cfg.MaxEditBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "内容超过在线编辑上限")
		return
	}
	rel, err := normalizeRel(req.Path)
	if err != nil || rel == "." {
		writeJSONError(w, http.StatusBadRequest, "缺少文件路径")
		return
	}
	abs, err := a.resolve(rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	if st.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "目录不能编辑")
		return
	}
	// Optimistic concurrency: refuse to silently overwrite a file that
	// changed on disk since the editor loaded it.
	if req.ExpectedModified != "" {
		if expected, err := time.Parse(time.RFC3339Nano, req.ExpectedModified); err == nil {
			if !st.ModTime().Equal(expected) {
				writeJSONError(w, http.StatusConflict,
					"文件在打开后已被修改，请重新打开确认后再保存")
				return
			}
		}
	}
	// Atomic save: temp file in the same directory + rename, preserving mode.
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".edit-*")
	if err != nil {
		writePathError(w, err)
		return
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(req.Content); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		writePathError(w, err)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		writePathError(w, err)
		return
	}
	_ = os.Chmod(tmpName, st.Mode().Perm())
	if err := os.Rename(tmpName, abs); err != nil {
		_ = os.Remove(tmpName)
		writePathError(w, err)
		return
	}
	newSt, _ := os.Stat(abs)
	modified := ""
	var size int64
	if newSt != nil {
		modified = newSt.ModTime().Format(time.RFC3339Nano)
		size = newSt.Size()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "path": rel, "size": size, "modified": modified,
	})
}

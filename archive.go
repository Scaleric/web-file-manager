package main

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Online extraction for zip / tar / tar.gz / tar.bz2 / single-file .gz.
// 7z and rar need third-party codecs and are intentionally not supported;
// the API says so plainly instead of failing obscurely.
//
// Safety rules, all enforced before/while writing:
//   - entry paths must stay inside the destination (no zip-slip)
//   - symlink/hardlink/device entries are skipped, never created
//   - total uncompressed size and file count are capped (zip-bomb guard)
//   - existing files follow the caller's overwrite policy

type archiveEntry struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	IsDir    bool   `json:"is_dir"`
	Modified string `json:"modified,omitempty"`
}

func archiveFormat(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return "zip"
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return "tar.gz"
	case strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tbz2"):
		return "tar.bz2"
	case strings.HasSuffix(lower, ".tar"):
		return "tar"
	case strings.HasSuffix(lower, ".gz"):
		return "gz"
	default:
		return ""
	}
}

func (a *app) resolveArchive(rel string) (abs, format string, err error) {
	abs, err = a.resolve(rel)
	if err != nil {
		return "", "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", "", err
	}
	if st.IsDir() {
		return "", "", errors.New("目录不是压缩文件")
	}
	format = archiveFormat(path.Base(rel))
	if format == "" {
		return "", "", errors.New("不支持在线解压该格式（支持 zip、tar、tar.gz、tar.bz2、gz；7z/rar 请下载后解压）")
	}
	return abs, format, nil
}

func (a *app) handleArchiveList(w http.ResponseWriter, r *http.Request) {
	rel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil || rel == "." {
		writeJSONError(w, http.StatusBadRequest, "缺少压缩文件路径")
		return
	}
	abs, format, err := a.resolveArchive(rel)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	entries, truncated, err := a.listArchive(abs, format, rel)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "读取压缩文件失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": rel, "format": format, "entries": entries, "truncated": truncated,
	})
}

func (a *app) listArchive(abs, format, rel string) ([]archiveEntry, bool, error) {
	limit := a.cfg.MaxArchiveList
	var entries []archiveEntry
	truncated := false
	add := func(e archiveEntry) bool {
		if len(entries) >= limit {
			truncated = true
			return false
		}
		entries = append(entries, e)
		return true
	}
	switch format {
	case "zip":
		zr, err := zip.OpenReader(abs)
		if err != nil {
			return nil, false, err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if !add(archiveEntry{
				Name: f.Name, Size: int64(f.UncompressedSize64),
				IsDir:    strings.HasSuffix(f.Name, "/"),
				Modified: f.Modified.Format(time.RFC3339),
			}) {
				break
			}
		}
	case "gz":
		add(archiveEntry{Name: strings.TrimSuffix(path.Base(rel), ".gz"), Size: -1})
	default: // tar family
		tr, closer, err := openTar(abs, format)
		if err != nil {
			return nil, false, err
		}
		defer closer()
		for {
			hdr, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, false, err
			}
			if !add(archiveEntry{
				Name: hdr.Name, Size: hdr.Size,
				IsDir:    hdr.Typeflag == tar.TypeDir,
				Modified: hdr.ModTime.Format(time.RFC3339),
			}) {
				break
			}
		}
	}
	if entries == nil {
		entries = []archiveEntry{}
	}
	return entries, truncated, nil
}

func openTar(abs, format string) (*tar.Reader, func(), error) {
	f, err := os.Open(abs)
	if err != nil {
		return nil, nil, err
	}
	var reader io.Reader = f
	closers := []io.Closer{f}
	switch format {
	case "tar.gz":
		gz, err := gzip.NewReader(f)
		if err != nil {
			_ = f.Close()
			return nil, nil, err
		}
		reader = gz
		closers = append(closers, gz)
	case "tar.bz2":
		reader = bzip2.NewReader(f)
	}
	return tar.NewReader(reader), func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}, nil
}

type extractRequest struct {
	Path         string `json:"path"`
	DestPath     string `json:"dest_path"` // directory to extract into
	CreateSubdir bool   `json:"create_subdir"`
	Overwrite    string `json:"overwrite"` // skip | overwrite | fail
}

type extractStats struct {
	Files        int      `json:"files"`
	Dirs         int      `json:"dirs"`
	Skipped      []string `json:"skipped"` // first entries only; see SkippedTotal
	SkippedTotal int      `json:"skipped_total"`
	Bytes        int64    `json:"bytes"`
	Dest         string   `json:"dest"`
}

func (a *app) handleArchiveExtract(w http.ResponseWriter, r *http.Request) {
	var req extractRequest
	if err := decodeJSON(w, r, &req, 16<<10); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if req.Overwrite == "" {
		req.Overwrite = "skip"
	}
	if req.Overwrite != "skip" && req.Overwrite != "overwrite" && req.Overwrite != "fail" {
		writeJSONError(w, http.StatusBadRequest, "overwrite 只能是 skip、overwrite 或 fail")
		return
	}
	rel, err := normalizeRel(req.Path)
	if err != nil || rel == "." {
		writeJSONError(w, http.StatusBadRequest, "缺少压缩文件路径")
		return
	}
	abs, format, err := a.resolveArchive(rel)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	destRel, err := normalizeRel(req.DestPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.CreateSubdir {
		base := path.Base(rel)
		for _, suffix := range []string{".tar.gz", ".tar.bz2", ".tgz", ".tbz2", ".zip", ".tar", ".gz"} {
			if strings.HasSuffix(strings.ToLower(base), suffix) {
				base = base[:len(base)-len(suffix)]
				break
			}
		}
		if err := validateName(base); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无法从文件名生成目标目录")
			return
		}
		destRel = joinRel(destRel, base)
	}
	destAbs, err := a.makeDirsWithin(".", destRel)
	if err != nil {
		writePathError(w, err)
		return
	}

	stats := &extractStats{Skipped: []string{}, Dest: destRel}
	extractor := &extractor{app: a, destAbs: destAbs, overwrite: req.Overwrite, stats: stats}
	switch format {
	case "zip":
		err = extractor.extractZip(abs)
	case "gz":
		err = extractor.extractGzip(abs, strings.TrimSuffix(path.Base(rel), ".gz"))
	default:
		err = extractor.extractTar(abs, format)
	}
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "解压失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stats": stats})
}

type extractor struct {
	app       *app
	destAbs   string
	overwrite string
	stats     *extractStats
	entries   int   // every entry seen, including skipped ones
	discarded int64 // bytes decompressed and thrown away (skipped entries)
}

// countEntry charges one archive entry against the entry cap. Skipped
// entries count too: a tar full of symlink entries must not grow the
// skipped list (and the response JSON) without bound.
func (e *extractor) countEntry() error {
	e.entries++
	if e.entries > e.app.cfg.MaxExtractFiles {
		return fmt.Errorf("文件数量超过上限 %d", e.app.cfg.MaxExtractFiles)
	}
	return nil
}

func (e *extractor) addSkipped(name string) {
	e.stats.SkippedTotal++
	if len(e.stats.Skipped) < 200 {
		e.stats.Skipped = append(e.stats.Skipped, name)
	}
}

func (e *extractor) checkLimits(addBytes int64) error {
	if e.stats.Bytes+addBytes > e.app.cfg.MaxExtractBytes {
		return fmt.Errorf("解压后总大小超过上限 %s", formatBytes(e.app.cfg.MaxExtractBytes))
	}
	return nil
}

// safeJoin validates an archive entry name and returns its destination.
func (e *extractor) safeJoin(entryName string) (string, error) {
	name := strings.ReplaceAll(entryName, "\\", "/")
	if strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("条目 %q 是绝对路径", entryName)
	}
	for _, comp := range strings.Split(name, "/") {
		if comp == ".." {
			return "", fmt.Errorf("条目 %q 试图写出目标目录", entryName)
		}
	}
	clean := path.Clean("/" + name)
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" || rel == "." {
		return "", errors.New("条目路径为空")
	}
	for _, comp := range strings.Split(rel, "/") {
		if comp == ".." {
			return "", fmt.Errorf("条目 %q 试图写出目标目录", entryName)
		}
	}
	dest := filepath.Join(e.destAbs, filepath.FromSlash(rel))
	if dest != e.destAbs && !strings.HasPrefix(dest, e.destAbs+string(filepath.Separator)) {
		return "", fmt.Errorf("条目 %q 试图写出目标目录", entryName)
	}
	// A pre-existing symlinked directory inside the destination must not
	// redirect writes outside it. Check the deepest existing ancestor,
	// not just the immediate parent (which may not exist yet).
	ancestor := filepath.Dir(dest)
	for {
		if _, err := os.Lstat(ancestor); err == nil {
			break
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return "", fmt.Errorf("条目 %q 路径不合法", entryName)
		}
		ancestor = parent
	}
	if real, err := filepath.EvalSymlinks(ancestor); err == nil {
		if real != e.destAbs && !strings.HasPrefix(real, e.destAbs+string(filepath.Separator)) {
			return "", fmt.Errorf("条目 %q 经过符号链接写出目标目录", entryName)
		}
	}
	return dest, nil
}

func (e *extractor) writeFile(dest string, src io.Reader, size int64, mode os.FileMode, modTime time.Time) error {
	if err := e.checkLimits(max(size, 0)); err != nil {
		return err
	}
	if st, err := os.Lstat(dest); err == nil {
		if st.IsDir() {
			return fmt.Errorf("%s 已存在且是目录", filepath.Base(dest))
		}
		switch e.overwrite {
		case "skip":
			e.addSkipped(filepath.Base(dest))
			// Discarded data counts against a cumulative budget, not a
			// fresh allowance per file: many duplicate entries must not
			// decompress unbounded data in aggregate.
			remaining := e.app.cfg.MaxExtractBytes - e.discarded
			drained, _ := io.Copy(io.Discard, io.LimitReader(src, remaining+1))
			e.discarded += drained
			if drained > remaining {
				return fmt.Errorf("解压后总大小超过上限 %s", formatBytes(e.app.cfg.MaxExtractBytes))
			}
			return nil
		case "fail":
			return fmt.Errorf("%s 已存在", filepath.Base(dest))
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".extract-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	remaining := e.app.cfg.MaxExtractBytes - e.stats.Bytes
	written, copyErr := io.Copy(tmp, io.LimitReader(src, remaining+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpName)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	if written > remaining {
		_ = os.Remove(tmpName)
		return fmt.Errorf("解压后总大小超过上限 %s", formatBytes(e.app.cfg.MaxExtractBytes))
	}
	perm := mode.Perm() & 0o755
	if perm == 0 {
		perm = 0o644
	}
	_ = os.Chmod(tmpName, perm)
	if err := os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if !modTime.IsZero() {
		_ = os.Chtimes(dest, modTime, modTime)
	}
	e.stats.Files++
	e.stats.Bytes += written
	return nil
}

func (e *extractor) makeDir(dest string) error {
	if err := e.checkLimits(0); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	e.stats.Dirs++
	return nil
}

func (e *extractor) extractZip(abs string) error {
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return err
	}
	defer zr.Close()
	if len(zr.File) > e.app.cfg.MaxExtractFiles {
		return fmt.Errorf("文件数量超过上限 %d", e.app.cfg.MaxExtractFiles)
	}
	// Validate every entry before writing anything.
	var total uint64
	for _, f := range zr.File {
		if _, err := e.safeJoin(f.Name); err != nil {
			return err
		}
		total += f.UncompressedSize64
		if total > uint64(e.app.cfg.MaxExtractBytes) {
			return fmt.Errorf("解压后总大小超过上限 %s", formatBytes(e.app.cfg.MaxExtractBytes))
		}
	}
	for _, f := range zr.File {
		if err := e.countEntry(); err != nil {
			return err
		}
		dest, err := e.safeJoin(f.Name)
		if err != nil {
			return err
		}
		mode := f.Mode()
		if strings.HasSuffix(f.Name, "/") || mode.IsDir() {
			if err := e.makeDir(dest); err != nil {
				return err
			}
			continue
		}
		if mode&os.ModeSymlink != 0 || !mode.IsRegular() {
			e.addSkipped(f.Name + "（链接/特殊文件）")
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = e.writeFile(dest, rc, int64(f.UncompressedSize64), mode, f.Modified)
		_ = rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *extractor) extractTar(abs, format string) error {
	tr, closer, err := openTar(abs, format)
	if err != nil {
		return err
	}
	defer closer()
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := e.countEntry(); err != nil {
			return err
		}
		dest, err := e.safeJoin(hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := e.makeDir(dest); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := e.writeFile(dest, tr, hdr.Size, os.FileMode(hdr.Mode), hdr.ModTime); err != nil {
				return err
			}
		default:
			// Symlinks, hardlinks, devices, fifos: never create them.
			// Their payload is discarded by the tar reader on the next
			// Next() call, so charge it to the discard budget first.
			if hdr.Size > 0 {
				if e.discarded+hdr.Size > e.app.cfg.MaxExtractBytes {
					return fmt.Errorf("解压后总大小超过上限 %s", formatBytes(e.app.cfg.MaxExtractBytes))
				}
				e.discarded += hdr.Size
			}
			e.addSkipped(hdr.Name + "（链接/特殊文件）")
		}
	}
}

func (e *extractor) extractGzip(abs, outName string) error {
	if err := validateName(outName); err != nil {
		return err
	}
	f, err := os.Open(abs)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	if err := e.countEntry(); err != nil {
		return err
	}
	dest := filepath.Join(e.destAbs, outName)
	return e.writeFile(dest, gz, -1, 0o644, time.Time{})
}

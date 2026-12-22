package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Common file-manager operations beyond the core list: move (cut/paste),
// copy (copy/paste, duplicate), recursive name search, properties, and
// compressing a selection into a .zip that stays on the server.

type transferRequest struct {
	Paths    []string `json:"paths"`
	DestPath string   `json:"dest_path"`
}

func (a *app) parseTransfer(w http.ResponseWriter, r *http.Request) (rels []string, destRel, destAbs string, ok bool) {
	var req transferRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return nil, "", "", false
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "没有选择项目")
		return nil, "", "", false
	}
	destRel, err := normalizeRel(req.DestPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return nil, "", "", false
	}
	destAbs, err = a.resolve(destRel)
	if err != nil {
		writePathError(w, err)
		return nil, "", "", false
	}
	if st, err := os.Stat(destAbs); err != nil || !st.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "目标不是目录")
		return nil, "", "", false
	}
	for _, p := range req.Paths {
		rel, err := normalizeRel(p)
		if err != nil || rel == "." {
			writeJSONError(w, http.StatusBadRequest, "不能操作根目录本身")
			return nil, "", "", false
		}
		rels = append(rels, rel)
	}
	return rels, destRel, destAbs, true
}

// uniqueDest returns a non-existing destination path, adding " (2)", " (3)"
// … before the extension when the plain name is taken (copy semantics).
func uniqueDest(destAbs, name string) string {
	candidate := filepath.Join(destAbs, name)
	if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		candidate = filepath.Join(destAbs, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}

func (a *app) handleMove(w http.ResponseWriter, r *http.Request) {
	rels, destRel, destAbs, ok := a.parseTransfer(w, r)
	if !ok {
		return
	}
	var moved []string
	var failures []map[string]string
	for _, rel := range rels {
		name := path.Base(rel)
		dstAbs := filepath.Join(destAbs, name)
		fail := func(err error) {
			failures = append(failures, map[string]string{"path": rel, "error": err.Error()})
		}
		if destRel == rel || strings.HasPrefix(destRel, rel+"/") {
			fail(errors.New("不能把目录移动到它自己里面"))
			continue
		}
		if parentRel(rel) == destRel {
			moved = append(moved, rel) // already there
			continue
		}
		srcAbs, err := a.resolveLink(rel)
		if err != nil {
			fail(err)
			continue
		}
		if _, err := os.Lstat(srcAbs); err != nil {
			fail(err)
			continue
		}
		if _, err := os.Lstat(dstAbs); err == nil {
			fail(errors.New("目标位置已有同名项目"))
			continue
		}
		// Lexical checks above cannot see symlink aliases: dest may
		// resolve into the source directory itself. Compare resolved
		// paths before touching anything.
		if st, err := os.Stat(srcAbs); err == nil && st.IsDir() {
			if realSrc, err := filepath.EvalSymlinks(srcAbs); err == nil &&
				(dstAbs == realSrc || strings.HasPrefix(dstAbs, realSrc+string(filepath.Separator))) {
				fail(errors.New("不能把目录移动到它自己里面"))
				continue
			}
		}
		if err := os.Rename(srcAbs, dstAbs); err != nil {
			// Cross-device rename: fall back to copy + delete. The copy
			// skips symlinks and cannot reproduce special files, so
			// refuse the fallback when the tree contains any instead of
			// silently losing them when the source is deleted.
			if treeHasSpecial(srcAbs) {
				fail(fmt.Errorf("移动失败且源包含符号链接/特殊文件，已保留源文件: %w", err))
				continue
			}
			if cerr := copyPath(srcAbs, dstAbs); cerr != nil {
				fail(cerr)
				continue
			}
			if rerr := os.RemoveAll(srcAbs); rerr != nil {
				fail(fmt.Errorf("已复制到目标，但删除源失败: %w", rerr))
				continue
			}
		}
		moved = append(moved, joinRel(destRel, name))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": len(failures) == 0, "moved": moved, "failures": failures,
	})
}

func (a *app) handleCopy(w http.ResponseWriter, r *http.Request) {
	rels, destRel, destAbs, ok := a.parseTransfer(w, r)
	if !ok {
		return
	}
	var copied []string
	var failures []map[string]string
	for _, rel := range rels {
		name := path.Base(rel)
		if destRel == rel || strings.HasPrefix(destRel, rel+"/") {
			failures = append(failures, map[string]string{
				"path": rel, "error": "不能把目录复制到它自己里面"})
			continue
		}
		srcAbs, err := a.resolve(rel)
		if err != nil {
			failures = append(failures, map[string]string{"path": rel, "error": err.Error()})
			continue
		}
		dstAbs := uniqueDest(destAbs, name)
		// destAbs is resolved, srcAbs is resolved: a symlink alias of
		// the source (or of an ancestor) as destination would otherwise
		// recurse into itself, copying a/a/a/... until the disk fills.
		if st, err := os.Stat(srcAbs); err == nil && st.IsDir() &&
			(dstAbs == srcAbs || strings.HasPrefix(dstAbs, srcAbs+string(filepath.Separator))) {
			failures = append(failures, map[string]string{"path": rel, "error": "不能把目录复制到它自己里面"})
			continue
		}
		if err := copyPath(srcAbs, dstAbs); err != nil {
			failures = append(failures, map[string]string{"path": rel, "error": err.Error()})
			continue
		}
		copied = append(copied, joinRel(destRel, filepath.Base(dstAbs)))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": len(failures) == 0, "copied": copied, "failures": failures,
	})
}

// copyPath copies a file or directory tree. Symlinks inside a tree are
// skipped rather than followed.
func copyPath(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errors.New("不支持复制符号链接")
	}
	if !st.IsDir() {
		if !st.Mode().IsRegular() {
			// FIFO/device/socket: opening could block forever or
			// produce unbounded data.
			return errors.New("不支持复制特殊文件")
		}
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, st.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			_ = os.Remove(dst)
			return err
		}
		if err := out.Close(); err != nil {
			_ = os.Remove(dst)
			return err
		}
		_ = os.Chtimes(dst, st.ModTime(), st.ModTime())
		return nil
	}
	if dst == src || strings.HasPrefix(dst, src+string(filepath.Separator)) {
		return errors.New("不能把目录复制到它自己里面")
	}
	if err := os.Mkdir(dst, st.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.Type()&os.ModeSymlink != 0 {
			continue
		}
		if err := copyPath(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name())); err != nil {
			return err
		}
	}
	_ = os.Chtimes(dst, st.ModTime(), st.ModTime())
	return nil
}

// treeHasSpecial reports whether src or anything under it is a symlink
// or a non-regular, non-directory file.
func treeHasSpecial(src string) bool {
	found := false
	_ = filepath.WalkDir(src, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			found = true
			return filepath.SkipAll
		}
		if d.Type()&os.ModeSymlink != 0 || (!d.IsDir() && !d.Type().IsRegular()) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// --- recursive search by name ---

func (a *app) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if query == "" {
		writeJSONError(w, http.StatusBadRequest, "请输入搜索关键词")
		return
	}
	baseRel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	baseAbs, err := a.resolve(baseRel)
	if err != nil {
		writePathError(w, err)
		return
	}
	const limit = 500
	var results []fileEntry
	truncated := false
	_ = filepath.WalkDir(baseAbs, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p == baseAbs {
			return nil
		}
		if len(results) >= limit {
			truncated = true
			return filepath.SkipAll
		}
		isSymlink := d.Type()&os.ModeSymlink != 0
		if strings.Contains(strings.ToLower(d.Name()), query) {
			relToBase, _ := filepath.Rel(baseAbs, p)
			rel := joinRel(baseRel, filepath.ToSlash(relToBase))
			info, ierr := d.Info()
			size := int64(-1)
			modified := ""
			if ierr == nil {
				modified = info.ModTime().Format(time.RFC3339)
				if !d.IsDir() {
					size = info.Size()
				}
			}
			results = append(results, fileEntry{
				Name: d.Name(), Path: rel, IsDir: d.IsDir(), IsSymlink: isSymlink,
				Size: size, Modified: modified, Kind: kindOf(d.Name(), d.IsDir()),
				Ext: strings.TrimPrefix(strings.ToLower(path.Ext(d.Name())), "."),
			})
		}
		if isSymlink && d.IsDir() {
			return filepath.SkipDir // never descend through links
		}
		return nil
	})
	if results == nil {
		results = []fileEntry{}
	}
	sortEntries(results, "name", false, true)
	writeJSON(w, http.StatusOK, map[string]any{
		"query": query, "path": baseRel, "entries": results, "truncated": truncated,
	})
}

// --- properties ---

func (a *app) handleInfo(w http.ResponseWriter, r *http.Request) {
	rel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	abs, err := a.resolveLink(rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	st, err := os.Lstat(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	info := map[string]any{
		"name":       path.Base(rel),
		"path":       rel,
		"is_dir":     st.IsDir(),
		"is_symlink": st.Mode()&os.ModeSymlink != 0,
		"size":       st.Size(),
		"modified":   st.ModTime().Format(time.RFC3339),
		"mode":       st.Mode().String(),
		"kind":       kindOf(path.Base(rel), st.IsDir()),
	}
	if rel == "." {
		info["name"] = rootDisplayName(a.cfg.rootReal)
	}
	if st.IsDir() {
		// Recursive totals, capped so a huge tree cannot hang the request.
		var total int64
		var files, dirs int
		capped := false
		_ = filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if files+dirs > 200000 {
				capped = true
				return filepath.SkipAll
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				if p != abs {
					dirs++
				}
				return nil
			}
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
				files++
			}
			return nil
		})
		info["size"] = total
		info["file_count"] = files
		info["dir_count"] = dirs
		info["capped"] = capped
	}
	writeJSON(w, http.StatusOK, info)
}

// --- compress a selection into a .zip on the server ---

type compressRequest struct {
	Paths    []string `json:"paths"`
	DestPath string   `json:"dest_path"`
	Name     string   `json:"name"`
}

func (a *app) handleCompress(w http.ResponseWriter, r *http.Request) {
	var req compressRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "没有选择项目")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "archive-" + time.Now().Format("20060102-150405") + ".zip"
	}
	if !strings.HasSuffix(strings.ToLower(name), ".zip") {
		name += ".zip"
	}
	if err := validateName(name); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	destRel, err := normalizeRel(req.DestPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	destAbs, err := a.resolve(destRel)
	if err != nil {
		writePathError(w, err)
		return
	}
	items, _, err := a.collectZipItems(req.Paths)
	if err != nil {
		writePathError(w, err)
		return
	}
	outAbs := uniqueDest(destAbs, name)
	tmp, err := os.CreateTemp(destAbs, ".compress-*")
	if err != nil {
		writePathError(w, err)
		return
	}
	tmpName := tmp.Name()
	zw := zip.NewWriter(tmp)
	var writeErr error
	for _, item := range items {
		// Do not include the archive being written if it lives in a
		// selected directory (temp name won't match, but be explicit).
		if item.abs == outAbs {
			continue
		}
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
			writeErr = err
			break
		}
		if item.isDir {
			continue
		}
		f, err := os.Open(item.abs)
		if err != nil {
			continue
		}
		_, writeErr = io.Copy(out, f)
		_ = f.Close()
		if writeErr != nil {
			break
		}
	}
	if cerr := zw.Close(); writeErr == nil {
		writeErr = cerr
	}
	if cerr := tmp.Close(); writeErr == nil {
		writeErr = cerr
	}
	if writeErr != nil {
		_ = os.Remove(tmpName)
		writeJSONError(w, http.StatusInternalServerError, "打包失败: "+writeErr.Error())
		return
	}
	_ = os.Chmod(tmpName, 0o644)
	if err := os.Rename(tmpName, outAbs); err != nil {
		_ = os.Remove(tmpName)
		writePathError(w, err)
		return
	}
	st, _ := os.Stat(outAbs)
	var size int64
	if st != nil {
		size = st.Size()
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok": true, "path": joinRel(destRel, filepath.Base(outAbs)), "size": size,
		"size_human": formatBytes(size), "entries": strconv.Itoa(len(items)),
	})
}

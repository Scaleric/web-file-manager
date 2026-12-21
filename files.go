package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"
)

type fileEntry struct {
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	IsDir     bool     `json:"is_dir"`
	IsSymlink bool     `json:"is_symlink"`
	Size      int64    `json:"size"` // -1 for directories
	Modified  string   `json:"modified"`
	Kind      fileKind `json:"kind"`
	Ext       string   `json:"ext"`
}

func (a *app) handleList(w http.ResponseWriter, r *http.Request) {
	rel, err := normalizeRel(r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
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
	if !st.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "不是目录")
		return
	}
	dirEntries, err := os.ReadDir(abs)
	if err != nil {
		writePathError(w, err)
		return
	}
	entries := make([]fileEntry, 0, len(dirEntries))
	var totalSize int64
	for _, de := range dirEntries {
		info, err := de.Info() // Lstat semantics for DirEntry
		if err != nil {
			continue
		}
		isSymlink := de.Type()&os.ModeSymlink != 0
		isDir := de.IsDir()
		if isSymlink {
			// Show where a link leads (dir vs file) only if it stays
			// inside the root; outside links are listed but not usable.
			if target, err := a.resolve(joinRel(rel, de.Name())); err == nil {
				if tst, err := os.Stat(target); err == nil {
					isDir = tst.IsDir()
				}
			}
		}
		size := info.Size()
		if isDir {
			size = -1
		} else {
			totalSize += size
		}
		entries = append(entries, fileEntry{
			Name:      de.Name(),
			Path:      joinRel(rel, de.Name()),
			IsDir:     isDir,
			IsSymlink: isSymlink,
			Size:      size,
			Modified:  info.ModTime().Format(time.RFC3339),
			Kind:      kindOf(de.Name(), isDir),
			Ext:       strings.TrimPrefix(strings.ToLower(path.Ext(de.Name())), "."),
		})
	}

	sortBy := r.URL.Query().Get("sort")
	if sortBy == "" {
		sortBy = "name"
	}
	desc := r.URL.Query().Get("order") == "desc"
	dirsFirst := r.URL.Query().Get("dirs_first") != "0"
	sortEntries(entries, sortBy, desc, dirsFirst)

	parent := ""
	if rel != "." {
		parent = parentRel(rel)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":       rel,
		"parent":     parent,
		"entries":    entries,
		"total_size": totalSize,
		"sort":       sortBy,
		"order":      map[bool]string{true: "desc", false: "asc"}[desc],
	})
}

func sortEntries(entries []fileEntry, sortBy string, desc, dirsFirst bool) {
	less := func(i, j int) bool {
		a, b := entries[i], entries[j]
		if dirsFirst && a.IsDir != b.IsDir {
			return a.IsDir
		}
		var c int
		switch sortBy {
		case "size":
			c = compareInt64(a.Size, b.Size)
		case "modified":
			c = strings.Compare(a.Modified, b.Modified) // RFC3339 sorts lexicographically
		case "type":
			c = strings.Compare(string(a.Kind)+a.Ext, string(b.Kind)+b.Ext)
		default: // name
			c = naturalCompare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if c == 0 {
			c = naturalCompare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if desc {
			return c > 0
		}
		return c < 0
	}
	sort.SliceStable(entries, less)
}

func compareInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// naturalCompare orders "file2" before "file10".
func naturalCompare(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		if unicode.IsDigit(ra[i]) && unicode.IsDigit(rb[j]) {
			startI, startJ := i, j
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			numA := strings.TrimLeft(string(ra[startI:i]), "0")
			numB := strings.TrimLeft(string(rb[startJ:j]), "0")
			if len(numA) != len(numB) {
				return compareInt64(int64(len(numA)), int64(len(numB)))
			}
			if c := strings.Compare(numA, numB); c != 0 {
				return c
			}
			continue
		}
		if ra[i] != rb[j] {
			if ra[i] < rb[j] {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	return compareInt64(int64(len(ra)-i), int64(len(rb)-j))
}

func writePathError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errOutsideRoot):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, os.ErrNotExist):
		writeJSONError(w, http.StatusNotFound, "文件或目录不存在")
	case errors.Is(err, os.ErrPermission):
		writeJSONError(w, http.StatusForbidden, "服务器进程没有访问权限")
	default:
		writeJSONError(w, http.StatusInternalServerError, err.Error())
	}
}

// --- create / rename / delete ---

type createRequest struct {
	Path string `json:"path"` // parent directory
	Name string `json:"name"`
	Type string `json:"type"` // file | dir
}

func (a *app) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := decodeJSON(w, r, &req, 16<<10); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := validateName(req.Name); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dirRel, err := normalizeRel(req.Path)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dirAbs, err := a.resolve(dirRel)
	if err != nil {
		writePathError(w, err)
		return
	}
	target := dirAbs + string(os.PathSeparator) + req.Name
	switch req.Type {
	case "dir":
		if err := os.Mkdir(target, 0o755); err != nil {
			if errors.Is(err, os.ErrExist) {
				writeJSONError(w, http.StatusConflict, "同名文件或目录已存在")
				return
			}
			writePathError(w, err)
			return
		}
	case "file", "":
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				writeJSONError(w, http.StatusConflict, "同名文件或目录已存在")
				return
			}
			writePathError(w, err)
			return
		}
		_ = f.Close()
	default:
		writeJSONError(w, http.StatusBadRequest, `type 只能是 "file" 或 "dir"`)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok": true, "path": joinRel(dirRel, req.Name),
	})
}

type renameRequest struct {
	Path    string `json:"path"`
	NewName string `json:"new_name"`
}

func (a *app) handleRename(w http.ResponseWriter, r *http.Request) {
	var req renameRequest
	if err := decodeJSON(w, r, &req, 16<<10); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	rel, err := normalizeRel(req.Path)
	if err != nil || rel == "." {
		writeJSONError(w, http.StatusBadRequest, "不能重命名根目录")
		return
	}
	if err := validateName(req.NewName); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.NewName == path.Base(rel) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": rel})
		return
	}
	srcAbs, err := a.resolveLink(rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	if _, err := os.Lstat(srcAbs); err != nil {
		writePathError(w, err)
		return
	}
	dstRel := joinRel(parentRel(rel), req.NewName)
	dstAbs, err := a.resolveLink(dstRel)
	if err != nil {
		writePathError(w, err)
		return
	}
	if _, err := os.Lstat(dstAbs); err == nil {
		writeJSONError(w, http.StatusConflict, "目标名称已存在")
		return
	}
	if err := os.Rename(srcAbs, dstAbs); err != nil {
		writePathError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": dstRel})
}

type deleteRequest struct {
	Paths   []string `json:"paths"`
	Confirm bool     `json:"confirm"`
}

func (a *app) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req deleteRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !req.Confirm {
		// The UI asks twice; the API also refuses an unconfirmed delete so
		// a stray request cannot remove anything.
		writeJSONError(w, http.StatusBadRequest, "删除需要二次确认")
		return
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "没有选择要删除的项目")
		return
	}
	// Shallowest first; descendants of an already-deleted directory count
	// as done rather than erroring.
	rels := make([]string, 0, len(req.Paths))
	for _, p := range req.Paths {
		rel, err := normalizeRel(p)
		if err != nil || rel == "." {
			writeJSONError(w, http.StatusBadRequest, "不能删除根目录")
			return
		}
		rels = append(rels, rel)
	}
	sort.Slice(rels, func(i, j int) bool {
		return strings.Count(rels[i], "/") < strings.Count(rels[j], "/")
	})
	var deleted []string
	var failures []map[string]string
	for _, rel := range rels {
		covered := false
		for _, done := range deleted {
			if strings.HasPrefix(rel, done+"/") {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		abs, err := a.resolveLink(rel)
		if err == nil {
			err = os.RemoveAll(abs)
		}
		if err != nil {
			failures = append(failures, map[string]string{"path": rel, "error": err.Error()})
			continue
		}
		deleted = append(deleted, rel)
	}
	status := http.StatusOK
	if len(failures) > 0 && len(deleted) == 0 {
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, map[string]any{
		"ok": len(failures) == 0, "deleted": deleted, "failures": failures,
	})
}

// formatBytes is used in server-side messages (zip names, errors).
func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

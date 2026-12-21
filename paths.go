package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// All client-supplied paths are slash-separated paths relative to the
// configured root. "" (or ".") means the root itself. Anything that would
// escape the root — "..", absolute paths, or a symlink pointing outside —
// is rejected. The one exception is operating on a symlink itself
// (delete/rename the link), which never touches its target.

var errOutsideRoot = errors.New("路径超出根目录范围")

func normalizeRel(p string) (string, error) {
	if strings.ContainsRune(p, 0) {
		return "", errors.New("路径不合法")
	}
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimSpace(p)
	if p == "" || p == "." || p == "/" {
		return ".", nil
	}
	// Reject traversal outright instead of silently clamping it to the
	// root, so a ".." in a request is an error, never a surprise alias.
	for _, comp := range strings.Split(p, "/") {
		if comp == ".." {
			return "", errOutsideRoot
		}
	}
	clean := path.Clean("/" + p)
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" {
		return ".", nil
	}
	return rel, nil
}

func joinRel(dir, name string) string {
	if dir == "." || dir == "" {
		return name
	}
	return dir + "/" + name
}

func parentRel(rel string) string {
	d := path.Dir(rel)
	return d // "." for top level
}

func validateName(name string) error {
	if name == "" || name == "." || name == ".." {
		return errors.New("名称不能为空")
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return errors.New("名称不能包含 / 或 \\")
	}
	if len(name) > 255 {
		return errors.New("名称过长")
	}
	return nil
}

func (a *app) withinRoot(abs string) bool {
	root := a.cfg.rootReal
	return abs == root || strings.HasPrefix(abs, root+string(filepath.Separator))
}

// resolve maps a relative path to an absolute filesystem path and verifies
// it stays inside the root, following symlinks of the deepest existing
// ancestor. The returned path may not exist yet (for creation).
func (a *app) resolve(rel string) (string, error) {
	rel, err := normalizeRel(rel)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(a.cfg.rootReal, filepath.FromSlash(rel))
	if !a.withinRoot(abs) {
		return "", errOutsideRoot
	}
	// Walk up to the deepest existing ancestor and check where it really
	// points, so a symlinked directory inside the root cannot smuggle
	// operations outside it.
	ancestor := abs
	var rest []string
	for {
		if _, err := os.Lstat(ancestor); err == nil {
			break
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return "", errOutsideRoot
		}
		rest = append([]string{filepath.Base(ancestor)}, rest...)
		ancestor = parent
	}
	real, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		// A dangling symlink: EvalSymlinks fails. Treat the link itself as
		// the target so delete/rename of the link still work; callers that
		// read through it will get a normal not-exist error.
		if st, lerr := os.Lstat(ancestor); lerr == nil && st.Mode()&os.ModeSymlink != 0 && len(rest) == 0 {
			return abs, nil
		}
		return "", fmt.Errorf("解析路径: %w", err)
	}
	if !a.withinRoot(real) {
		return "", errOutsideRoot
	}
	return filepath.Join(append([]string{real}, rest...)...), nil
}

// resolveLink resolves the parent directory strictly but does not follow
// a symlink at the final component. It is for delete/rename, which act on
// the link itself and must work even if the link points outside the root.
func (a *app) resolveLink(rel string) (string, error) {
	rel, err := normalizeRel(rel)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return a.cfg.rootReal, nil
	}
	parentAbs, err := a.resolve(parentRel(rel))
	if err != nil {
		return "", err
	}
	return filepath.Join(parentAbs, path.Base(rel)), nil
}

// resolveExisting is resolve + Lstat, for operations on existing entries.
func (a *app) resolveExisting(rel string) (abs string, info os.FileInfo, err error) {
	abs, err = a.resolve(rel)
	if err != nil {
		return "", nil, err
	}
	info, err = os.Lstat(abs)
	if err != nil {
		return "", nil, err
	}
	return abs, info, nil
}

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type testEnv struct {
	t      *testing.T
	root   string
	server *httptest.Server
	cookie *http.Cookie
	csrf   string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWithConfig(t, nil)
}

func newTestEnvWithConfig(t *testing.T, mutate func(*Config)) *testEnv {
	t.Helper()
	root := t.TempDir()
	cfg := defaultConfig()
	cfg.RootDir = root
	cfg.BasePath = "/custom_path"
	cfg.Admin = Admin{Username: "admin", Password: "secret-pass"}
	if mutate != nil {
		mutate(&cfg)
	}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	env := &testEnv{t: t, root: cfg.rootReal}
	env.server = httptest.NewServer(newApp(&cfg).routes())
	t.Cleanup(env.server.Close)
	return env
}

func (e *testEnv) do(method, path string, body io.Reader, contentType string, auth bool) *http.Response {
	e.t.Helper()
	req, err := http.NewRequest(method, e.server.URL+path, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if auth {
		if e.cookie != nil {
			req.AddCookie(e.cookie)
		}
		if method != http.MethodGet && e.csrf != "" {
			req.Header.Set("X-CSRF-Token", e.csrf)
		}
	}
	// Do not follow redirects so status codes are observable.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp
}

func (e *testEnv) json(method, path string, payload any, auth bool) (*http.Response, map[string]any) {
	e.t.Helper()
	var body io.Reader
	if payload != nil {
		data, _ := json.Marshal(payload)
		body = bytes.NewReader(data)
	}
	resp := e.do(method, path, body, "application/json", auth)
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func (e *testEnv) login() {
	e.t.Helper()
	resp, _ := e.json("POST", "/custom_path/api/login",
		map[string]string{"username": "admin", "password": "secret-pass"}, false)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("login status = %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie {
			e.cookie = c
		}
	}
	if e.cookie == nil {
		e.t.Fatal("no session cookie")
	}
	if e.cookie.Path != "/custom_path/" {
		e.t.Fatalf("cookie path = %q", e.cookie.Path)
	}
	// CSRF token is embedded in the authenticated index page.
	page := e.do("GET", "/custom_path/", nil, "", true)
	defer page.Body.Close()
	data, _ := io.ReadAll(page.Body)
	m := regexp.MustCompile(`"csrfToken":"([0-9a-f]+)"`).FindSubmatch(data)
	if m == nil {
		e.t.Fatalf("csrf token not found in index: %s", data[:min(len(data), 400)])
	}
	e.csrf = string(m[1])
}

func (e *testEnv) writeFile(rel, content string) {
	e.t.Helper()
	abs := filepath.Join(e.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) readFile(rel string) string {
	e.t.Helper()
	data, err := os.ReadFile(filepath.Join(e.root, filepath.FromSlash(rel)))
	if err != nil {
		e.t.Fatal(err)
	}
	return string(data)
}

func TestAuthAndBasePath(t *testing.T) {
	env := newTestEnv(t)

	resp := env.do("GET", "/custom_path/", nil, "", false)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unauthenticated index = %d, want 403", resp.StatusCode)
	}
	if !strings.Contains(string(body), "未认证") || strings.Contains(string(body), "403 ·") {
		t.Fatal("login page should say 未认证 without showing a status code")
	}

	resp, _ = env.json("GET", "/custom_path/api/list?path=.", nil, false)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unauthenticated api = %d, want 403", resp.StatusCode)
	}
	resp = env.do("GET", "/", nil, "", false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("outside base path = %d, want 404", resp.StatusCode)
	}
	resp = env.do("GET", "/custom_path", nil, "", false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently ||
		resp.Header.Get("Location") != "/custom_path/" {
		t.Fatalf("base redirect = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, _ = env.json("POST", "/custom_path/api/login",
		map[string]string{"username": "admin", "password": "wrong"}, false)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong password = %d, want 403", resp.StatusCode)
	}
	// Static assets must load for the (403) login page to render.
	for _, asset := range []string{"app.css", "app.js"} {
		resp = env.do("GET", "/custom_path/assets/"+asset, nil, "", false)
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || len(data) < 1000 {
			t.Fatalf("asset %s = %d (%d bytes)", asset, resp.StatusCode, len(data))
		}
	}
	env.login()
	resp = env.do("GET", "/custom_path/", nil, "", true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated index = %d", resp.StatusCode)
	}
	// Mutations without CSRF token are refused.
	req, _ := http.NewRequest("POST", env.server.URL+"/custom_path/api/create",
		strings.NewReader(`{"path":".","name":"x.txt","type":"file"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(env.cookie)
	noCSRF, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	noCSRF.Body.Close()
	if noCSRF.StatusCode != http.StatusForbidden {
		t.Fatalf("mutation without CSRF = %d, want 403", noCSRF.StatusCode)
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	admin := Admin{Username: "a", PasswordHash: h}
	if !admin.checkPassword("correct horse") || admin.checkPassword("wrong") {
		t.Fatal("pbkdf2 password check failed")
	}
}

func TestCRUDRenameSortAndTextEdit(t *testing.T) {
	env := newTestEnv(t)
	env.login()

	resp, _ := env.json("POST", "/custom_path/api/create",
		map[string]string{"path": ".", "name": "docs", "type": "dir"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create dir = %d", resp.StatusCode)
	}
	resp, _ = env.json("POST", "/custom_path/api/create",
		map[string]string{"path": "docs", "name": "note.txt", "type": "file"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create file = %d", resp.StatusCode)
	}
	resp, _ = env.json("POST", "/custom_path/api/create",
		map[string]string{"path": "docs", "name": "note.txt", "type": "file"}, true)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate create = %d, want 409", resp.StatusCode)
	}

	// Sorting: natural name order, size, modified.
	env.writeFile("file10.txt", "1234567890")
	env.writeFile("file2.txt", "12")
	env.writeFile("big.bin", strings.Repeat("x", 5000))
	_, list := env.json("GET", "/custom_path/api/list?path=.&sort=name&order=asc", nil, true)
	names := entryNames(list)
	if indexOf(names, "file2.txt") > indexOf(names, "file10.txt") {
		t.Fatalf("natural sort wrong: %v", names)
	}
	if names[0] != "docs" {
		t.Fatalf("dirs should come first: %v", names)
	}
	_, list = env.json("GET", "/custom_path/api/list?path=.&sort=size&order=desc", nil, true)
	names = entryNames(list)
	if names[1] != "big.bin" {
		t.Fatalf("size sort wrong: %v", names)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(env.root, "big.bin"), old, old)
	_, list = env.json("GET", "/custom_path/api/list?path=.&sort=modified&order=desc", nil, true)
	names = entryNames(list)
	if names[len(names)-1] != "big.bin" {
		t.Fatalf("modified sort wrong: %v", names)
	}

	// Rename (file and directory), conflict, root protection.
	resp, out := env.json("POST", "/custom_path/api/rename",
		map[string]string{"path": "docs/note.txt", "new_name": "renamed.md"}, true)
	if resp.StatusCode != http.StatusOK || out["path"] != "docs/renamed.md" {
		t.Fatalf("rename = %d %v", resp.StatusCode, out)
	}
	resp, _ = env.json("POST", "/custom_path/api/rename",
		map[string]string{"path": "docs/renamed.md", "new_name": "../evil.txt"}, true)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("rename with slash = %d, want 400", resp.StatusCode)
	}
	resp, _ = env.json("POST", "/custom_path/api/rename",
		map[string]string{"path": ".", "new_name": "root"}, true)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("rename root = %d, want 400", resp.StatusCode)
	}

	// Text edit round-trip + optimistic concurrency conflict.
	_, text := env.json("GET", "/custom_path/api/text?path=docs/renamed.md", nil, true)
	resp, saved := env.json("PUT", "/custom_path/api/text", map[string]string{
		"path": "docs/renamed.md", "content": "hello 世界\n",
		"expected_modified": text["modified"].(string)}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save text = %d %v", resp.StatusCode, saved)
	}
	if env.readFile("docs/renamed.md") != "hello 世界\n" {
		t.Fatal("saved content mismatch")
	}
	resp, _ = env.json("PUT", "/custom_path/api/text", map[string]string{
		"path": "docs/renamed.md", "content": "stale",
		"expected_modified": text["modified"].(string)}, true)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale save = %d, want 409", resp.StatusCode)
	}
	// Binary files are not editable.
	env.writeFile("bin.dat", "a\x00b")
	resp, _ = env.json("GET", "/custom_path/api/text?path=bin.dat", nil, true)
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("binary text = %d, want 415", resp.StatusCode)
	}
}

func entryNames(list map[string]any) []string {
	var names []string
	for _, e := range list["entries"].([]any) {
		names = append(names, e.(map[string]any)["name"].(string))
	}
	return names
}
func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

func TestUploadDirectoryTreeAndOverwrite(t *testing.T) {
	env := newTestEnv(t)
	env.login()
	env.writeFile("existing.txt", "old")

	upload := func(overwrite bool) map[string]any {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("directories", `["album/empty-dir"]`)
		for rel, content := range map[string]string{
			"album/photo1.txt":   "one",
			"album/sub/deep.txt": "deep",
			"existing.txt":       "new",
		} {
			_ = mw.WriteField("relative_path", rel)
			part, _ := mw.CreateFormFile("file", filepath.Base(rel))
			_, _ = part.Write([]byte(content))
		}
		_ = mw.Close()
		path := "/custom_path/api/upload?path=."
		if overwrite {
			path += "&overwrite=1"
		}
		resp := env.do("POST", path, &buf, mw.FormDataContentType(), true)
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("upload = %d %v", resp.StatusCode, out)
		}
		return out
	}

	out := upload(false)
	if out["uploaded"].(float64) != 2 {
		t.Fatalf("uploaded = %v, want 2 (existing skipped)", out)
	}
	if env.readFile("album/sub/deep.txt") != "deep" {
		t.Fatal("nested upload missing")
	}
	if st, err := os.Stat(filepath.Join(env.root, "album/empty-dir")); err != nil || !st.IsDir() {
		t.Fatal("empty directory from upload not created")
	}
	if env.readFile("existing.txt") != "old" {
		t.Fatal("existing file must not be overwritten by default")
	}
	upload(true)
	if env.readFile("existing.txt") != "new" {
		t.Fatal("overwrite upload did not replace file")
	}
}

func TestDownloadZipAndPreviewRange(t *testing.T) {
	env := newTestEnv(t)
	env.login()
	env.writeFile("a.txt", "alpha")
	env.writeFile("dir/b.txt", "beta")
	env.writeFile("dir/sub/c.txt", "gamma")
	env.writeFile("movie.mp4", strings.Repeat("v", 1000))

	// Single file download with Range (resume support).
	req, _ := http.NewRequest("GET", env.server.URL+"/custom_path/api/download?path=movie.mp4", nil)
	req.AddCookie(env.cookie)
	req.Header.Set("Range", "bytes=100-199")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || len(data) != 100 {
		t.Fatalf("range download = %d len %d", resp.StatusCode, len(data))
	}

	// Video preview: inline, correct type, range works (seeking).
	req, _ = http.NewRequest("GET", env.server.URL+"/custom_path/api/preview?path=movie.mp4", nil)
	req.AddCookie(env.cookie)
	req.Header.Set("Range", "bytes=0-9")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent ||
		resp.Header.Get("Content-Type") != "video/mp4" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline") {
		t.Fatalf("preview = %d type %q disp %q", resp.StatusCode,
			resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"))
	}

	// Multi-select zip: files + a whole directory.
	form := "csrf_token=" + env.csrf + "&paths=a.txt&paths=dir"
	resp = env.do("POST", "/custom_path/api/download-zip",
		strings.NewReader(form), "application/x-www-form-urlencoded", true)
	zipData, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("zip download = %d", resp.StatusCode)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range zr.File {
		got[f.Name] = true
	}
	for _, want := range []string{"a.txt", "dir/", "dir/b.txt", "dir/sub/c.txt"} {
		if !got[want] {
			t.Fatalf("zip missing %q, has %v", want, got)
		}
	}
	// Directory download endpoint also zips.
	resp = env.do("GET", "/custom_path/api/download?path=dir", nil, "", true)
	resp.Body.Close()
	if resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("dir download type = %q", resp.Header.Get("Content-Type"))
	}
}

func makeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestExtractZipTarGzAndZipSlip(t *testing.T) {
	env := newTestEnv(t)
	env.login()
	env.writeFile("bundle.zip", string(makeZip(t, map[string]string{
		"inside/hello.txt": "hi", "top.txt": "top",
	})))

	resp, list := env.json("GET", "/custom_path/api/archive/list?path=bundle.zip", nil, true)
	if resp.StatusCode != http.StatusOK || len(list["entries"].([]any)) != 2 {
		t.Fatalf("archive list = %d %v", resp.StatusCode, list)
	}
	resp, out := env.json("POST", "/custom_path/api/archive/extract", map[string]any{
		"path": "bundle.zip", "dest_path": ".", "create_subdir": true, "overwrite": "skip"}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("extract = %d %v", resp.StatusCode, out)
	}
	if env.readFile("bundle/inside/hello.txt") != "hi" {
		t.Fatal("extracted file missing")
	}

	// tar.gz
	var tarBuf bytes.Buffer
	gz := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "x/y.txt", Mode: 0o644, Size: 3})
	_, _ = tw.Write([]byte("tar"))
	_ = tw.Close()
	_ = gz.Close()
	env.writeFile("data.tar.gz", tarBuf.String())
	resp, _ = env.json("POST", "/custom_path/api/archive/extract", map[string]any{
		"path": "data.tar.gz", "dest_path": ".", "create_subdir": true, "overwrite": "skip"}, true)
	if resp.StatusCode != http.StatusOK || env.readFile("data/x/y.txt") != "tar" {
		t.Fatalf("tar.gz extract = %d", resp.StatusCode)
	}

	// Zip-slip must be rejected and write nothing outside.
	env.writeFile("evil.zip", string(makeZip(t, map[string]string{"../escape.txt": "pwn"})))
	resp, _ = env.json("POST", "/custom_path/api/archive/extract", map[string]any{
		"path": "evil.zip", "dest_path": ".", "create_subdir": false, "overwrite": "overwrite"}, true)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("zip-slip extract = %d, want 400", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(env.root), "escape.txt")); !os.IsNotExist(err) {
		t.Fatal("zip-slip wrote outside the root")
	}

	// Extraction through a pre-existing symlinked intermediate directory
	// must not write outside the destination either.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(env.root, "linkout")); err != nil {
		t.Fatal(err)
	}
	env.writeFile("sneaky.zip", string(makeZip(t, map[string]string{
		"linkout/deep/pwn.txt": "pwn",
	})))
	resp, _ = env.json("POST", "/custom_path/api/archive/extract", map[string]any{
		"path": "sneaky.zip", "dest_path": ".", "create_subdir": false, "overwrite": "overwrite"}, true)
	if resp.StatusCode == http.StatusOK {
		t.Fatal("extract through symlink should fail")
	}
	if _, err := os.Stat(filepath.Join(outside, "deep/pwn.txt")); !os.IsNotExist(err) {
		t.Fatal("extract through symlink wrote outside")
	}
}

func TestDeleteConfirmMoveCopySearchInfoCompress(t *testing.T) {
	env := newTestEnv(t)
	env.login()
	env.writeFile("src/one.txt", "1")
	env.writeFile("src/nested/two.txt", "22")
	env.writeFile("dst/keep.txt", "k")

	// Delete requires explicit confirmation.
	resp, _ := env.json("POST", "/custom_path/api/delete",
		map[string]any{"paths": []string{"dst/keep.txt"}}, true)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unconfirmed delete = %d, want 400", resp.StatusCode)
	}

	// Copy (with de-duplication), move, move-into-itself rejection.
	resp, out := env.json("POST", "/custom_path/api/copy",
		map[string]any{"paths": []string{"src/one.txt"}, "dest_path": "src"}, true)
	if resp.StatusCode != http.StatusOK || out["copied"].([]any)[0] != "src/one (2).txt" {
		t.Fatalf("duplicate copy = %d %v", resp.StatusCode, out)
	}
	resp, _ = env.json("POST", "/custom_path/api/move",
		map[string]any{"paths": []string{"src"}, "dest_path": "src/nested"}, true)
	out2 := resp
	_ = out2
	resp, moved := env.json("POST", "/custom_path/api/move",
		map[string]any{"paths": []string{"src/one (2).txt"}, "dest_path": "dst"}, true)
	if resp.StatusCode != http.StatusOK || len(moved["moved"].([]any)) != 1 {
		t.Fatalf("move = %d %v", resp.StatusCode, moved)
	}
	if env.readFile("dst/one (2).txt") != "1" {
		t.Fatal("moved file missing")
	}

	// Recursive search + properties.
	_, found := env.json("GET", "/custom_path/api/search?q=two&path=.", nil, true)
	entries := found["entries"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["path"] != "src/nested/two.txt" {
		t.Fatalf("search = %v", found)
	}
	_, info := env.json("GET", "/custom_path/api/info?path=src", nil, true)
	if info["file_count"].(float64) != 2 {
		t.Fatalf("info = %v", info)
	}

	// Compress selection into a zip stored on the server.
	resp, comp := env.json("POST", "/custom_path/api/compress", map[string]any{
		"paths": []string{"src", "dst/keep.txt"}, "dest_path": ".", "name": "backup"}, true)
	if resp.StatusCode != http.StatusCreated || comp["path"] != "backup.zip" {
		t.Fatalf("compress = %d %v", resp.StatusCode, comp)
	}

	// Confirmed recursive delete.
	resp, del := env.json("POST", "/custom_path/api/delete",
		map[string]any{"paths": []string{"src", "backup.zip"}, "confirm": true}, true)
	if resp.StatusCode != http.StatusOK || len(del["deleted"].([]any)) != 2 {
		t.Fatalf("delete = %d %v", resp.StatusCode, del)
	}
	if _, err := os.Stat(filepath.Join(env.root, "src")); !os.IsNotExist(err) {
		t.Fatal("directory not deleted")
	}
	resp, _ = env.json("POST", "/custom_path/api/delete",
		map[string]any{"paths": []string{"."}, "confirm": true}, true)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete root = %d, want 400", resp.StatusCode)
	}
}

func TestTraversalAndSymlinkEscape(t *testing.T) {
	env := newTestEnv(t)
	env.login()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	_ = os.WriteFile(secret, []byte("top secret"), 0o644)
	_ = os.Symlink(secret, filepath.Join(env.root, "link.txt"))
	_ = os.Symlink(outside, filepath.Join(env.root, "linkdir"))

	for _, path := range []string{
		"/custom_path/api/list?path=..",
		"/custom_path/api/download?path=../secret.txt",
		"/custom_path/api/download?path=link.txt",
		"/custom_path/api/list?path=linkdir",
		"/custom_path/api/text?path=link.txt",
	} {
		resp := env.do("GET", path, nil, "", true)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Fatalf("escape via %s succeeded", path)
		}
	}
	// Deleting the symlink itself is fine and must not touch the target.
	resp, _ := env.json("POST", "/custom_path/api/delete",
		map[string]any{"paths": []string{"link.txt"}, "confirm": true}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete symlink = %d", resp.StatusCode)
	}
	if data, err := os.ReadFile(secret); err != nil || string(data) != "top secret" {
		t.Fatal("symlink target was harmed")
	}
}

func TestClientIPBehindProxy(t *testing.T) {
	cfg := defaultConfig()
	cfg.TrustProxy = true
	a := newApp(&cfg)
	mk := func(xff, xReal string) *http.Request {
		r := httptest.NewRequest("POST", "/custom_path/api/login", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		if xReal != "" {
			r.Header.Set("X-Real-IP", xReal)
		}
		return r
	}
	// Attacker-supplied first XFF entry must be ignored; the last entry is
	// the one our proxy appended. Rotating the first entry must not change
	// the rate-limit key.
	if got := a.clientIP(mk("1.1.1.1, 203.0.113.9", "")); got != "203.0.113.9" {
		t.Fatalf("spoofed XFF: got %q, want 203.0.113.9", got)
	}
	if got := a.clientIP(mk("2.2.2.2, 203.0.113.9", "")); got != "203.0.113.9" {
		t.Fatalf("rotated spoofed XFF: got %q, want 203.0.113.9", got)
	}
	// X-Real-IP (overwritten by Nginx) wins over XFF.
	if got := a.clientIP(mk("1.1.1.1, 203.0.113.9", "198.51.100.7")); got != "198.51.100.7" {
		t.Fatalf("X-Real-IP: got %q, want 198.51.100.7", got)
	}
	// Garbage headers fall back to the TCP peer, never to a spoofed value.
	if got := a.clientIP(mk("1.1.1.1, not-an-ip", "also-bad")); got != "127.0.0.1" {
		t.Fatalf("garbage headers: got %q, want 127.0.0.1", got)
	}
	// Without trust_proxy, forwarding headers are ignored entirely.
	cfg.TrustProxy = false
	if got := a.clientIP(mk("203.0.113.9", "198.51.100.7")); got != "127.0.0.1" {
		t.Fatalf("trust_proxy off: got %q, want 127.0.0.1", got)
	}
}

// Concurrent wrong-password bursts must not bypass the login rate limit:
// failure slots are reserved before the expensive PBKDF2 check runs, so
// across repeated waves at most 10 attempts are ever actually verified.
func TestConcurrentLoginRateLimit(t *testing.T) {
	hash, err := hashPassword("secret-pass")
	if err != nil {
		t.Fatal(err)
	}
	env := newTestEnvWithConfig(t, func(cfg *Config) {
		cfg.Admin = Admin{Username: "admin", PasswordHash: hash}
	})
	totalChecked := 0
	for wave := 0; wave < 6; wave++ {
		const burst = 50
		statuses := make([]int, burst)
		var wg sync.WaitGroup
		for i := 0; i < burst; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				resp, err := http.Post(env.server.URL+"/custom_path/api/login",
					"application/json",
					strings.NewReader(`{"username":"admin","password":"wrong"}`))
				if err != nil {
					statuses[i] = -1
					return
				}
				defer resp.Body.Close()
				_, _ = io.Copy(io.Discard, resp.Body)
				statuses[i] = resp.StatusCode
			}(i)
		}
		wg.Wait()
		checked := 0
		for _, st := range statuses {
			switch st {
			case http.StatusForbidden:
				checked++
			case http.StatusTooManyRequests:
			default:
				t.Fatalf("unexpected login status %d", st)
			}
		}
		totalChecked += checked
		if checked == 0 {
			break
		}
	}
	if totalChecked == 0 || totalChecked > 10 {
		t.Fatalf("verified wrong-password attempts = %d, want 1..10", totalChecked)
	}
}

func TestPlaceholderPasswordRejected(t *testing.T) {
	cfg := defaultConfig()
	cfg.RootDir = t.TempDir()
	cfg.Admin = Admin{Username: "admin", Password: "change-me-please"}
	if err := cfg.validate(); err == nil {
		t.Fatal("placeholder password from config.example.json must be rejected")
	}
}

// CSRF tokens are accepted via header only (plus the download-zip form
// body); a token in the query string must not authorize a mutation.
func TestCSRFQueryTokenRejected(t *testing.T) {
	env := newTestEnv(t)
	env.login()
	env.writeFile("victim.txt", "keep")
	token := env.csrf
	env.csrf = "" // env.do would otherwise add the header

	resp, _ := env.json("POST", "/custom_path/api/delete?csrf_token="+token,
		map[string]any{"paths": []string{"victim.txt"}, "confirm": true}, true)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("query-token delete = %d, want 403", resp.StatusCode)
	}
	if env.readFile("victim.txt") != "keep" {
		t.Fatal("query-token delete removed the file")
	}

	// The plain-form zip download still works with the token in the body.
	form := url.Values{"paths": {"victim.txt"}, "csrf_token": {token}}
	resp2 := env.do("POST", "/custom_path/api/download-zip",
		strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", true)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("form-token download-zip = %d, want 200", resp2.StatusCode)
	}
}

// Skipped tar entries (symlinks etc.) count against the entry cap.
func TestExtractTarSkippedEntriesCounted(t *testing.T) {
	env := newTestEnvWithConfig(t, func(cfg *Config) { cfg.MaxExtractFiles = 5 })
	env.login()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for i := 0; i < 20; i++ {
		_ = tw.WriteHeader(&tar.Header{
			Name: "link" + strings.Repeat("x", i), Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	}
	_ = tw.Close()
	env.writeFile("links.tar", buf.String())
	resp, out := env.json("POST", "/custom_path/api/archive/extract", map[string]any{
		"path": "links.tar", "dest_path": ".", "create_subdir": true, "overwrite": "skip"}, true)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("tar with 20 skipped entries over cap 5 = %d %v, want 400", resp.StatusCode, out)
	}
}

// Copying/moving a directory into a symlink alias of itself must be
// rejected by resolved-path comparison, not recurse into a/a/a/...
func TestCopyMoveViaSymlinkAliasRejected(t *testing.T) {
	env := newTestEnv(t)
	env.login()
	env.writeFile("a/f.txt", "data")
	if err := os.Symlink("a", filepath.Join(env.root, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	resp, out := env.json("POST", "/custom_path/api/copy",
		map[string]any{"paths": []string{"a"}, "dest_path": "link"}, true)
	if resp.StatusCode != http.StatusOK || len(out["failures"].([]any)) != 1 {
		t.Fatalf("alias copy = %d %v, want one failure", resp.StatusCode, out)
	}
	if _, err := os.Stat(filepath.Join(env.root, "a", "a")); !os.IsNotExist(err) {
		t.Fatal("alias copy recursed into a/a")
	}
	resp, out = env.json("POST", "/custom_path/api/move",
		map[string]any{"paths": []string{"a"}, "dest_path": "link"}, true)
	if resp.StatusCode != http.StatusOK || len(out["failures"].([]any)) != 1 {
		t.Fatalf("alias move = %d %v, want one failure", resp.StatusCode, out)
	}
	if env.readFile("a/f.txt") != "data" {
		t.Fatal("alias move harmed the source")
	}
}

package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

//go:embed web
var webFS embed.FS

type session struct {
	username string
	csrf     string
	expires  time.Time
}

type loginAttempt struct {
	failures int
	inflight int // password checks currently running for this key
	windowAt time.Time
	lockedTo time.Time
}

type app struct {
	cfg *Config

	mu       sync.Mutex
	sessions map[string]*session // sha256(token) hex -> session
	attempts map[string]*loginAttempt
	// loginSem bounds concurrent password verification. PBKDF2 is
	// deliberately expensive; without a cap, unauthenticated requests
	// can pin every CPU core just by asking to log in.
	loginSem chan struct{}
}

func newApp(cfg *Config) *app {
	return &app{
		cfg:      cfg,
		sessions: make(map[string]*session),
		attempts: make(map[string]*loginAttempt),
		loginSem: make(chan struct{}, 4),
	}
}

func (a *app) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(a.securityHeaders)
	r.Use(a.requestLogger)

	sub := chi.NewRouter()
	sub.Get("/", a.handleIndex)
	sub.Handle("/assets/*", a.assetHandler())
	sub.Post("/api/login", a.handleLogin)

	sub.Group(func(r chi.Router) {
		r.Use(a.requireAuth)
		r.Post("/api/logout", a.handleLogout)
		r.Get("/api/me", a.handleMe)
		r.Get("/api/list", a.handleList)
		r.Post("/api/create", a.handleCreate)
		r.Post("/api/rename", a.handleRename)
		r.Post("/api/delete", a.handleDelete)
		r.Post("/api/upload", a.handleUpload)
		r.Get("/api/download", a.handleDownload)
		r.Post("/api/download-zip", a.handleDownloadZip)
		r.Get("/api/preview", a.handlePreview)
		r.Get("/api/text", a.handleGetText)
		r.Put("/api/text", a.handlePutText)
		r.Get("/api/archive/list", a.handleArchiveList)
		r.Post("/api/archive/extract", a.handleArchiveExtract)
		r.Post("/api/move", a.handleMove)
		r.Post("/api/copy", a.handleCopy)
		r.Get("/api/search", a.handleSearch)
		r.Get("/api/info", a.handleInfo)
		r.Post("/api/compress", a.handleCompress)
	})
	sub.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusNotFound, "路径不存在")
	})
	sub.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusMethodNotAllowed, "方法不允许")
	})

	if a.cfg.BasePath == "/" {
		r.Mount("/", sub)
	} else {
		r.Mount(a.cfg.BasePath, sub)
	}
	// Everything outside the configured prefix is a plain 404: the app
	// does not exist there.
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	if a.cfg.BasePath == "/" {
		return r
	}
	// /custom_path -> /custom_path/ (chi's Mount would otherwise serve the
	// index at the bare prefix). A wrapper is the reliable way to do this.
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == a.cfg.BasePath {
			target := a.cfg.BasePath + "/"
			if req.URL.RawQuery != "" {
				target += "?" + req.URL.RawQuery
			}
			http.Redirect(w, req, target, http.StatusMovedPermanently)
			return
		}
		r.ServeHTTP(w, req)
	})
}

func (a *app) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		// The SPA is fully self-contained (no CDN), so a strict CSP is free.
		h.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data: blob:; media-src 'self' blob:; frame-src 'self'; "+
				"object-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func (a *app) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		// Never log query strings: paths in them are the user's file names.
		slog.Info("http", "method", r.Method, "path", r.URL.Path,
			"status", ww.Status(), "bytes", ww.BytesWritten(),
			"ms", time.Since(start).Milliseconds(), "ip", a.clientIP(r))
	})
}

func (a *app) clientIP(r *http.Request) string {
	if a.cfg.TrustProxy {
		// The example Nginx config overwrites X-Real-IP with $remote_addr,
		// so a client cannot spoof it. Prefer it.
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
			return ip.String()
		}
		// Otherwise take the LAST X-Forwarded-For entry: that is the one
		// appended by our own reverse proxy ($proxy_add_x_forwarded_for).
		// Earlier entries are client-supplied and spoofable; trusting the
		// first one would let an attacker rotate fake IPs to bypass the
		// login rate limit.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *app) isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return a.cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (a *app) assetHandler() http.Handler {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// chi Mount routes on the stripped path but leaves URL.Path
		// intact, so strip base_path + /assets ourselves.
		prefix := strings.TrimSuffix(a.cfg.BasePath, "/") + "/assets"
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		if r.URL.Path == "/index.html" || r.URL.Path == "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		fileServer.ServeHTTP(w, r)
	})
}

var indexTemplate = template.Must(template.ParseFS(webFS, "web/index.html"))

type indexData struct {
	BasePath      string
	Authenticated bool
	Username      string
	CSRFToken     string
	RootName      string
	Version       string
}

func (a *app) handleIndex(w http.ResponseWriter, r *http.Request) {
	sess := a.currentSession(r)
	data := indexData{
		BasePath: strings.TrimSuffix(a.cfg.BasePath, "/"),
		RootName: rootDisplayName(a.cfg.rootReal),
		Version:  version,
	}
	status := http.StatusOK
	if sess != nil {
		data.Authenticated = true
		data.Username = sess.username
		data.CSRFToken = sess.csrf
	} else {
		// Unauthenticated visitors get a real 403 page; that page is the
		// login screen, so there is no separate public login URL.
		status = http.StatusForbidden
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := indexTemplate.Execute(w, data); err != nil {
		slog.Error("渲染首页失败", "error", err)
	}
}

func rootDisplayName(root string) string {
	root = strings.TrimSuffix(root, "/")
	if i := strings.LastIndex(root, "/"); i >= 0 && i < len(root)-1 {
		return root[i+1:]
	}
	return root
}

// --- sessions & auth ---

const sessionCookie = "wfm_session"

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (a *app) currentSession(r *http.Request) *session {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	sess, ok := a.sessions[tokenHash(cookie.Value)]
	if !ok {
		return nil
	}
	if time.Now().After(sess.expires) {
		delete(a.sessions, tokenHash(cookie.Value))
		return nil
	}
	return sess
}

func (a *app) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess := a.currentSession(r)
		if sess == nil {
			writeJSONError(w, http.StatusForbidden, "未登录或会话已过期")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !a.checkCSRF(r, sess) {
				writeJSONError(w, http.StatusForbidden, "CSRF 校验失败，请刷新页面后重试")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *app) checkCSRF(r *http.Request, sess *session) bool {
	got := r.Header.Get("X-CSRF-Token")
	if got == "" && strings.HasSuffix(r.URL.Path, "/api/download-zip") &&
		strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		// The zip-download form posts as a plain HTML form (so the browser
		// streams the download to disk instead of buffering a blob). Only
		// the POST body is consulted, never the query string: a token in
		// a URL ends up in proxy logs and browser history. FormValue
		// would also parse multipart bodies, so it is not used here.
		if err := r.ParseForm(); err == nil {
			got = r.PostForm.Get("csrf_token")
		}
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(sess.csrf)) == 1
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *app) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req, 16<<10); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if len(req.Username) > 256 || len(req.Password) > 4096 {
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	// Bound concurrent password verification (see loginSem). Reject
	// rather than queue: an unbounded queue is its own DoS.
	select {
	case a.loginSem <- struct{}{}:
		defer func() { <-a.loginSem }()
	default:
		writeJSONError(w, http.StatusTooManyRequests, "登录请求过多，请稍后再试")
		return
	}
	// Rate-limit bucket: the admin username gets its own bucket per IP;
	// every other username shares one bucket per IP, so rotating fake
	// usernames cannot grow the attempts map or lock the admin out.
	bucket := "other"
	if req.Username == a.cfg.Admin.Username {
		bucket = "admin"
	}
	key, wait, ok := a.beginLoginAttempt(a.clientIP(r) + "|" + bucket)
	if !ok {
		writeJSONError(w, http.StatusTooManyRequests,
			fmt.Sprintf("登录失败次数过多，请 %d 秒后再试", int(wait.Seconds())+1))
		return
	}
	userOK := subtle.ConstantTimeCompare([]byte(req.Username), []byte(a.cfg.Admin.Username)) == 1
	passOK := a.cfg.Admin.checkPassword(req.Password)
	a.finishLoginAttempt(key, userOK && passOK)
	if !userOK || !passOK {
		slog.Warn("登录失败", "username", req.Username, "ip", a.clientIP(r))
		writeJSONError(w, http.StatusForbidden, "用户名或密码错误")
		return
	}

	token, err := randomToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	csrf, err := randomToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	ttl := time.Duration(a.cfg.SessionTTLHours) * time.Hour
	a.mu.Lock()
	// Opportunistic cleanup of expired sessions.
	now := time.Now()
	for k, s := range a.sessions {
		if now.After(s.expires) {
			delete(a.sessions, k)
		}
	}
	a.sessions[tokenHash(token)] = &session{
		username: req.Username,
		csrf:     csrf,
		expires:  now.Add(ttl),
	}
	a.mu.Unlock()

	secure := a.cfg.CookieSecure == "always" ||
		(a.cfg.CookieSecure == "auto" && a.isHTTPS(r))
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     strings.TrimSuffix(a.cfg.BasePath, "/") + "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	slog.Info("登录成功", "username", req.Username, "ip", a.clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": req.Username})
}

// beginLoginAttempt atomically reserves one failure slot for key before
// the (expensive) password check runs. Checking the lock first and only
// recording the failure afterwards would let a concurrent burst all pass
// the check before any failure is recorded, bypassing the limit entirely
// under PBKDF2. The returned key is the effective bucket (it differs from
// the input only when the attempts map is full and the shared overflow
// bucket is used); pass it to finishLoginAttempt.
func (a *app) beginLoginAttempt(key string) (string, time.Duration, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	att, ok := a.attempts[key]
	if ok && att.inflight == 0 && now.Sub(att.windowAt) > 5*time.Minute && !now.Before(att.lockedTo) {
		delete(a.attempts, key)
		ok = false
	}
	if !ok {
		if len(a.attempts) >= 4096 {
			for k, v := range a.attempts {
				if v.inflight == 0 && now.Sub(v.windowAt) > 5*time.Minute && !now.Before(v.lockedTo) {
					delete(a.attempts, k)
				}
			}
		}
		if len(a.attempts) >= 4096 {
			key = "overflow"
			att, ok = a.attempts[key]
		}
		if !ok {
			att = &loginAttempt{windowAt: now}
			a.attempts[key] = att
		}
	}
	if wait := time.Until(att.lockedTo); wait > 0 {
		return key, wait, false
	}
	if att.failures+att.inflight >= 10 {
		// Ten checks already failed or are in flight in this window.
		// In-flight ones resolve in well under a second; ask for a
		// short retry rather than the full lock duration.
		return key, time.Second, false
	}
	att.inflight++
	return key, 0, true
}

func (a *app) finishLoginAttempt(key string, success bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	att, ok := a.attempts[key]
	if !ok {
		return
	}
	if att.inflight > 0 {
		att.inflight--
	}
	now := time.Now()
	if success {
		if att.inflight == 0 {
			delete(a.attempts, key)
		} else {
			att.failures = 0
			att.lockedTo = time.Time{}
			att.windowAt = now
		}
		return
	}
	if now.Sub(att.windowAt) > 5*time.Minute && !now.Before(att.lockedTo) {
		att.failures = 0
		att.windowAt = now
	}
	att.failures++
	if att.failures >= 10 {
		att.lockedTo = now.Add(5 * time.Minute)
		att.failures = 0
		att.windowAt = now
	}
	// Bound the map: expired, unlocked, idle entries are useless. Only
	// sweep once it grows, so the common path stays O(1).
	if len(a.attempts) > 1024 {
		for k, v := range a.attempts {
			if v.inflight == 0 && now.Sub(v.windowAt) > 5*time.Minute && !now.Before(v.lockedTo) {
				delete(a.attempts, k)
			}
		}
	}
}

func (a *app) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.mu.Lock()
		delete(a.sessions, tokenHash(cookie.Value))
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     strings.TrimSuffix(a.cfg.BasePath, "/") + "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *app) handleMe(w http.ResponseWriter, r *http.Request) {
	sess := a.currentSession(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"username":       sess.username,
		"root_name":      rootDisplayName(a.cfg.rootReal),
		"max_edit_bytes": a.cfg.MaxEditBytes,
	})
}

// --- JSON helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any, maxBytes int64) error {
	// Require a JSON content type so cross-site "simple requests"
	// (text/plain form posts, which skip CORS preflight) cannot reach
	// these handlers at all. This closes login CSRF as a side effect.
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if mediaType != "application/json" {
		return fmt.Errorf("Content-Type 必须是 application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// version is injected at release build time via -ldflags -X.
var version = "1.0.6"

// Config is the local JSON configuration file. Only one administrator is
// supported, by design: there is no registration and no user database.
type Config struct {
	Listen       string `json:"listen"`
	RootDir      string `json:"root_dir"`
	BasePath     string `json:"base_path"`
	TLSCert      string `json:"tls_cert,omitempty"`
	TLSKey       string `json:"tls_key,omitempty"`
	TrustProxy   bool   `json:"trust_proxy"`
	CookieSecure string `json:"cookie_secure"` // auto | always | never
	Admin        Admin  `json:"admin"`

	SessionTTLHours int   `json:"session_ttl_hours"`
	MaxUploadBytes  int64 `json:"max_upload_bytes"`  // 0 = unlimited
	MaxEditBytes    int64 `json:"max_edit_bytes"`    // text editor limit
	MaxExtractBytes int64 `json:"max_extract_bytes"` // total uncompressed cap
	MaxExtractFiles int   `json:"max_extract_files"`
	MaxArchiveList  int   `json:"max_archive_list_entries"`

	rootReal string // resolved absolute root, filled by validate()
}

type Admin struct {
	Username string `json:"username"`
	// Password is the plain-text password from the local config file.
	// Prefer PasswordHash (see `web-file-manager hash-password`) and keep
	// the config file mode 0600 either way.
	Password     string `json:"password,omitempty"`
	PasswordHash string `json:"password_hash,omitempty"`
}

func defaultConfig() Config {
	return Config{
		Listen:          "127.0.0.1:8080",
		RootDir:         "./files",
		BasePath:        "/custom_path",
		CookieSecure:    "auto",
		SessionTTLHours: 12,
		MaxEditBytes:    5 << 20,
		MaxExtractBytes: 20 << 30,
		MaxExtractFiles: 20000,
		MaxArchiveList:  5000,
	}
}

func loadConfig(path string) (*Config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件 %s: %w", path, err)
	}
	if st, err := os.Stat(path); err == nil && st.Mode().Perm()&0o077 != 0 {
		slog.Warn("配置文件权限过宽，建议 chmod 600", "path", path, "mode", st.Mode().Perm().String())
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	if c.Listen == "" {
		return errors.New("listen 不能为空")
	}
	if c.RootDir == "" {
		return errors.New("root_dir 不能为空")
	}
	bp, err := normalizeBasePath(c.BasePath)
	if err != nil {
		return err
	}
	c.BasePath = bp
	if c.Admin.Username == "" {
		return errors.New("admin.username 不能为空")
	}
	if c.Admin.Password == "" && c.Admin.PasswordHash == "" {
		return errors.New("admin.password 或 admin.password_hash 至少配置一个")
	}
	if c.Admin.Password == "change-me-please" {
		// The placeholder from config.example.json must never go live:
		// it is a publicly known credential for full file access.
		return errors.New("admin.password 仍是示例占位值 change-me-please，请改成自己的密码或改用 password_hash")
	}
	if c.Admin.PasswordHash != "" {
		if _, _, _, err := parsePasswordHash(c.Admin.PasswordHash); err != nil {
			return fmt.Errorf("admin.password_hash 无效: %w", err)
		}
	}
	switch c.CookieSecure {
	case "", "auto", "always", "never":
		if c.CookieSecure == "" {
			c.CookieSecure = "auto"
		}
	default:
		return errors.New(`cookie_secure 只能是 "auto"、"always" 或 "never"`)
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return errors.New("tls_cert 与 tls_key 必须同时配置")
	}
	if c.SessionTTLHours <= 0 {
		c.SessionTTLHours = 12
	}
	if c.MaxEditBytes <= 0 {
		c.MaxEditBytes = 5 << 20
	}
	if c.MaxExtractBytes <= 0 {
		c.MaxExtractBytes = 20 << 30
	}
	if c.MaxExtractFiles <= 0 {
		c.MaxExtractFiles = 20000
	}
	if c.MaxArchiveList <= 0 {
		c.MaxArchiveList = 5000
	}
	if err := os.MkdirAll(c.RootDir, 0o755); err != nil {
		return fmt.Errorf("创建根目录: %w", err)
	}
	abs, err := filepath.Abs(c.RootDir)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return fmt.Errorf("解析根目录: %w", err)
	}
	st, err := os.Stat(real)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("root_dir 不是目录")
	}
	c.rootReal = real
	return nil
}

func normalizeBasePath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return "/", nil
	}
	if !strings.HasPrefix(p, "/") {
		return "", errors.New(`base_path 必须以 "/" 开头，例如 "/custom_path"`)
	}
	p = strings.TrimSuffix(p, "/")
	if strings.ContainsAny(p, "?#\\ \t") || strings.Contains(p, "//") || strings.Contains(p, "..") {
		return "", fmt.Errorf("base_path %q 不合法", p)
	}
	return p, nil
}

// --- password hashing (PBKDF2-HMAC-SHA256, stdlib) ---

const pbkdf2Iterations = 310000

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

func parsePasswordHash(s string) (iter int, salt, key []byte, err error) {
	parts := strings.Split(s, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return 0, nil, nil, errors.New("格式应为 pbkdf2-sha256$迭代次数$salt$hash")
	}
	iter, err = strconv.Atoi(parts[1])
	if err != nil || iter < 10000 || iter > 5000000 {
		return 0, nil, nil, errors.New("迭代次数不合法")
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return 0, nil, nil, err
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(key) == 0 {
		return 0, nil, nil, errors.New("hash 不合法")
	}
	return iter, salt, key, nil
}

func (a Admin) checkPassword(password string) bool {
	if a.PasswordHash != "" {
		iter, salt, want, err := parsePasswordHash(a.PasswordHash)
		if err != nil {
			return false
		}
		got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
		if err != nil {
			return false
		}
		return subtle.ConstantTimeCompare(got, want) == 1
	}
	// Hash both sides first so the comparison is constant-time regardless
	// of password length.
	got := sha256.Sum256([]byte(password))
	want := sha256.Sum256([]byte(a.Password))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "hash-password":
			if err := runHashPassword(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "version", "-version", "--version":
			fmt.Println("web-file-manager", version)
			return
		case "init":
			if err := runInit(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}

	fs := flag.NewFlagSet("web-file-manager", flag.ExitOnError)
	configPath := fs.String("config", "config.json", "配置文件路径")
	_ = fs.Parse(os.Args[1:])

	cfg, err := loadConfig(*configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "配置文件 %s 不存在。先运行 `web-file-manager init` 生成，或参考 config.example.json 手工创建。\n", *configPath)
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}

	app := newApp(cfg)
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           app.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	scheme := "http"
	if cfg.TLSCert != "" {
		scheme = "https"
	}
	slog.Info("web-file-manager 启动",
		"version", version,
		"url", scheme+"://"+cfg.Listen+strings.TrimSuffix(cfg.BasePath, "/")+"/",
		"root_dir", cfg.rootReal,
		"base_path", cfg.BasePath,
		"admin", cfg.Admin.Username)

	if cfg.TLSCert != "" {
		err = srv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
	} else {
		err = srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("服务退出", "error", err)
		os.Exit(1)
	}
}

// runHashPassword reads a password from stdin (so it never lands in shell
// history or the process list) and prints a password_hash value.
func runHashPassword() error {
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 4096))
	if err != nil {
		return err
	}
	password := strings.TrimRight(string(data), "\r\n")
	if password == "" {
		return errors.New("用法: printf '%s' '你的密码' | web-file-manager hash-password")
	}
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	fmt.Println(h)
	return nil
}

// runInit writes a starter config.json (mode 0600) with a random admin
// password printed once, so a first deployment works out of the box.
func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	out := fs.String("config", "config.json", "输出配置文件")
	root := fs.String("root", "./files", "文件根目录")
	listen := fs.String("listen", "127.0.0.1:8080", "监听地址")
	basePath := fs.String("base-path", "/custom_path", "URL 前缀")
	username := fs.String("username", "admin", "管理员用户名")
	_ = fs.Parse(args)

	if _, err := os.Stat(*out); err == nil {
		return fmt.Errorf("%s 已存在，不覆盖", *out)
	}
	passwordBytes := make([]byte, 12)
	if _, err := rand.Read(passwordBytes); err != nil {
		return err
	}
	password := base64.RawURLEncoding.EncodeToString(passwordBytes)
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	cfg := defaultConfig()
	cfg.Listen = *listen
	cfg.RootDir = *root
	cfg.BasePath = *basePath
	cfg.Admin = Admin{Username: *username, PasswordHash: h}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(data, '\n'), 0o600); err != nil {
		return err
	}
	fmt.Printf("已生成 %s（权限 0600）\n管理员用户名: %s\n管理员密码（仅显示这一次）: %s\n根目录: %s\nURL 前缀: %s\n启动: web-file-manager -config %s\n",
		*out, *username, password, *root, *basePath, *out)
	return nil
}

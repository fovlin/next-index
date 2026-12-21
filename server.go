package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"acovia.net/record"
)

type asset struct {
	body        []byte
	gzipped     []byte
	contentType string
	hash        string
}

type Server struct {
	Config           Config
	Root             string
	realRoot         string
	Assets           map[string]asset
	Sessions         *sessionStore
	Limiter          *loginLimiter
	Template         *template.Template
	FsMutex          sync.Mutex
	Quiet            bool
	protectedFolders []string
	Preloads         []string
}

func newServer(cfg Config, root string, assetDir string) (*Server, error) {
	pageTemplate, err := template.ParseFS(webAssets, "web/index.html")
	if err != nil {
		return nil, fmt.Errorf("parse page template: %w", err)
	}

	assets, err := loadAssets(assetDir)
	if err != nil {
		return nil, fmt.Errorf("load assets: %w", err)
	}

	if err := addSiteStylesheet(assets); err != nil {
		return nil, fmt.Errorf("build stylesheet: %w", err)
	}

	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}

	realRoot, err = filepath.Abs(realRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}

	protected := make([]string, 0, len(cfg.EncryptedFolders))

	for _, folder := range cfg.EncryptedFolders {
		protected = append(protected, cleanURLPath(folder))
	}

	return &Server{
		Config:           cfg,
		Assets:           assets,
		Root:             root,
		realRoot:         realRoot,
		Sessions:         newSessionStore(sessionDuration),
		Limiter:          newLoginLimiter(5, 5*time.Minute),
		Template:         pageTemplate,
		protectedFolders: protected,
		Preloads:         themePreloads(assets),
	}, nil
}

// isAuthenticated reports whether the request carries valid session or Basic Auth credentials.
func (server *Server) isAuthenticated(r *http.Request) bool {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && server.Sessions.valid(cookie.Value) {
		return true
	}

	if username, password, ok := r.BasicAuth(); ok {
		return server.checkCredentials(username, password)
	}

	return false
}

// needsLogin reports whether the request is unauthenticated and the path requires login.
func (server *Server) needsLogin(r *http.Request, urlPath string) bool {
	return !server.isAuthenticated(r) && (server.Config.ForceLogin || server.protectedPath(urlPath))
}

func (server *Server) protectedPath(urlPath string) bool {
	cleaned := cleanURLPath(urlPath)

	for _, folder := range server.protectedFolders {
		if folder == "" || cleaned == folder || strings.HasPrefix(cleaned, folder+"/") {
			return true
		}
	}

	return false
}

func (server *Server) handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /@next-index/assets/", server.serveAsset)
	mux.HandleFunc("GET /favicon.ico", server.serveAsset)

	mux.HandleFunc("GET /@next-index/api/session", server.handleSession)
	mux.HandleFunc("POST /@next-index/api/login", server.handleLogin)
	mux.HandleFunc("POST /@next-index/api/logout", server.handleLogout)
	mux.HandleFunc("GET /@next-index/api/list", server.handleList)
	mux.HandleFunc("POST /@next-index/api/upload", server.handleUpload)
	mux.HandleFunc("POST /@next-index/api/mkdir", server.handleMkdir)
	mux.HandleFunc("POST /@next-index/api/rename", server.handleRename)
	mux.HandleFunc("POST /@next-index/api/move", server.handleMove)
	mux.HandleFunc("POST /@next-index/api/copy", server.handleCopy)
	mux.HandleFunc("POST /@next-index/api/delete", server.handleDelete)

	mux.HandleFunc("/", server.handleRoot)

	return server.wrap(mux)
}

func (server *Server) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		origin := r.Header.Get("Origin")
		allowed := server.Config.AllowOrigin != ""

		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", server.Config.AllowOrigin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}

		if r.Method == http.MethodOptions && origin != "" {
			if !allowed {
				http.Error(w, "cross-origin request blocked", http.StatusForbidden)
				return
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		defer func() {
			if value := recover(); value != nil {
				record.Error("panic while serving", r.URL.Path, ":", value)
				record.Error(string(debug.Stack()))
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()

		next.ServeHTTP(w, r)

		if server.loggable(r.URL.Path) {
			record.Info(r.Method, r.URL.RequestURI(), "from:", r.RemoteAddr)
		}
	})
}

func (server *Server) loggable(urlPath string) bool {
	return !server.Quiet && !strings.HasPrefix(urlPath, "/@next-index/assets/") && urlPath != "/favicon.ico"
}

func (server *Server) serveAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/@next-index/assets/"), "/")

	item, ok := server.Assets[name]

	if !ok {
		server.fail(w, r, http.StatusNotFound, "asset not found")
		return
	}

	body := item.body
	encoding := ""

	if item.gzipped != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		body = item.gzipped
		encoding = "-gzip"
		w.Header().Set("Content-Encoding", "gzip")
	}

	etag := `"` + item.hash + encoding + `"`

	w.Header().Set("Content-Type", item.contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	w.Header().Add("Vary", "Accept-Encoding")

	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Write(body)
}

func etagMatches(header string, etag string) bool {
	if header == "" {
		return false
	}

	for _, value := range strings.Split(header, ",") {
		value = strings.TrimSpace(value)

		if value == "*" || value == etag {
			return true
		}
	}

	return false
}

var overridableAssets = map[string]bool{
	"theme.css":   true,
	"favicon.svg": true,
}

func loadAssets(assetDir string) (map[string]asset, error) {
	items := make(map[string]asset)

	err := fs.WalkDir(webAssets, "web", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		body, err := webAssets.ReadFile(name)
		if err != nil {
			return err
		}

		return addAsset(items, strings.TrimPrefix(name, "web/"), body)
	})
	if err != nil {
		return nil, err
	}

	if assetDir == "" {
		return items, nil
	}

	info, err := os.Stat(assetDir)
	if os.IsNotExist(err) {
		return items, nil
	}

	if err != nil {
		return nil, err
	}

	if !info.IsDir() {
		return nil, fmt.Errorf("asset path is not a directory: %v", assetDir)
	}

	err = filepath.WalkDir(assetDir, func(current string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		relative, err := filepath.Rel(assetDir, current)
		if err != nil {
			return err
		}

		name := filepath.ToSlash(relative)

		if _, exists := items[name]; exists && !overridableAssets[name] {
			return nil
		}

		body, err := os.ReadFile(current)
		if err != nil {
			return err
		}

		return addAsset(items, name, body)
	})

	return items, err
}

func addSiteStylesheet(items map[string]asset) error {
	mainCSS, ok := items["main.css"]
	if !ok {
		return nil
	}

	themeCSS, ok := items["theme.css"]
	if !ok {
		return nil
	}

	body := make([]byte, 0, len(mainCSS.body)+1+len(themeCSS.body))
	body = append(body, mainCSS.body...)
	body = append(body, '\n')
	body = append(body, themeCSS.body...)

	return addAsset(items, "site.css", body)
}

var cssURLPattern = regexp.MustCompile(`url\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s]+))\s*\)`)

func themePreloads(items map[string]asset) []string {
	themeCSS, ok := items["theme.css"]
	if !ok {
		return nil
	}

	seen := make(map[string]bool)

	var preloads []string

	for _, match := range cssURLPattern.FindAllSubmatch(themeCSS.body, -1) {
		ref := ""
		for _, group := range match[1:] {
			if len(group) > 0 {
				ref = string(group)
				break
			}
		}

		name, ok := assetNameFromRef(ref)
		if !ok || seen[name] {
			continue
		}

		item, ok := items[name]
		if !ok || !strings.HasPrefix(item.contentType, "image/") {
			continue
		}

		seen[name] = true
		preloads = append(preloads, "/@next-index/assets/"+name)
	}

	return preloads
}

func assetNameFromRef(ref string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(ref))
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.Path == "" {
		return "", false
	}

	const prefix = "/@next-index/assets/"
	pathPart := parsed.Path

	if strings.HasPrefix(pathPart, "/") {
		if !strings.HasPrefix(pathPart, prefix) {
			return "", false
		}

		pathPart = strings.TrimPrefix(pathPart, prefix)
	}

	joined := path.Clean(path.Join(prefix, pathPart))
	if !strings.HasPrefix(joined, prefix) || joined == strings.TrimSuffix(prefix, "/") {
		return "", false
	}

	return strings.TrimPrefix(joined, prefix), true
}

func addAsset(items map[string]asset, name string, body []byte) error {
	extension := path.Ext(name)

	sum := sha256.Sum256(body)

	item := asset{
		body:        body,
		contentType: mime.TypeByExtension(extension),
		hash:        fmt.Sprintf("%x", sum),
	}

	if compressible(extension) {
		var buffer bytes.Buffer
		writer := gzip.NewWriter(&buffer)

		if _, err := writer.Write(body); err != nil {
			return err
		}

		if err := writer.Close(); err != nil {
			return err
		}

		item.gzipped = buffer.Bytes()
	}

	items[name] = item

	return nil
}

func compressible(extension string) bool {
	switch strings.ToLower(extension) {
	case ".css", ".html", ".js", ".json", ".svg", ".txt":
		return true
	}

	return false
}

func acceptsGzip(header string) bool {
	for value := range strings.SplitSeq(header, ",") {
		fields := strings.Split(strings.TrimSpace(value), ";")

		if strings.TrimSpace(fields[0]) != "gzip" {
			continue
		}

		for _, parameter := range fields[1:] {
			if strings.TrimSpace(parameter) == "q=0" {
				return false
			}
		}

		return true
	}

	return false
}

func cleanURLPath(value string) string {
	value = strings.ReplaceAll(value, "\\", "/")
	return strings.Trim(path.Clean("/"+strings.TrimPrefix(value, "/")), "/")
}

func pathWithin(root string, target string) bool {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}

	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

func (server *Server) resolveRealPath(fsPath string) (string, error) {
	resolved, err := filepath.EvalSymlinks(fsPath)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return "", errInvalidPath
		}

		return "", err
	}

	if !pathWithin(server.realRoot, resolved) {
		return "", errInvalidPath
	}

	return resolved, nil
}

func (server *Server) resolveEntryPath(fsPath string) (string, error) {
	parent, err := server.resolveRealPath(filepath.Dir(fsPath))
	if err != nil {
		return "", err
	}

	return filepath.Join(parent, filepath.Base(fsPath)), nil
}

func (server *Server) resolveUrlPath(urlPath string) (string, error) {
	fsPath := filepath.Join(server.Root, filepath.FromSlash(cleanURLPath(urlPath)))

	relative, err := filepath.Rel(server.Root, fsPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errInvalidPath
	}

	return fsPath, nil
}

func (server *Server) resolveReadPath(urlPath string) (string, string, error) {
	fsPath, err := server.resolveUrlPath(urlPath)
	if err != nil {
		return "", "", err
	}

	realPath, err := server.resolveRealPath(fsPath)
	if err != nil {
		return "", "", err
	}

	return fsPath, realPath, nil
}

func (server *Server) urlPath(fsPath string, isDir bool) string {
	relative, err := filepath.Rel(server.Root, fsPath)
	if err != nil || relative == "." {
		return "/"
	}

	urlPath := "/" + filepath.ToSlash(relative)
	if isDir && !strings.HasSuffix(urlPath, "/") {
		urlPath += "/"
	}

	return urlPath
}

func (server *Server) run() error {
	address := net.JoinHostPort(server.Config.Addr, strconv.Itoa(server.Config.Port))

	httpServer := &http.Server{
		Addr:              address,
		Handler:           server.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errChan := make(chan error, 1)

	go func() {
		if server.Config.EnableTLS {
			errChan <- httpServer.ListenAndServeTLS(server.Config.TLSCert, server.Config.TLSKey)
			return
		}

		errChan <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errChan:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err

	case <-ctx.Done():
		record.Info("shutting down")
		shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownContext)
	}
}

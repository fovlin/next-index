package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strings"

	"acovia.net/record"
)

type sessionResponse struct {
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username,omitempty"`
	Version       string `json:"version"`
	MaxUploadMB   int64  `json:"maxUploadMB"`
}

type mkdirRequest struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

type renameRequest struct {
	Dir  string `json:"dir"`
	From string `json:"from"`
	To   string `json:"to"`
}

type deleteRequest struct {
	Dir   string   `json:"dir"`
	Names []string `json:"names"`
}

type transferRequest struct {
	From  string   `json:"from"`
	To    string   `json:"to"`
	Names []string `json:"names"`
}

type uploadResult struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func (server *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, server.session(server.authenticated(r)))
}

func (server *Server) session(authenticated bool) sessionResponse {
	response := sessionResponse{
		Authenticated: authenticated,
		Version:       version,
		MaxUploadMB:   server.Config.MaxUploadMB,
	}

	if authenticated {
		response.Username = server.Config.Username
	}

	return response
}

func (server *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	key := clientIP(r)

	if !server.Limiter.allow(key) {
		w.Header().Set("Retry-After", "300")
		server.apiError(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}

	var request struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if !server.readJSON(w, r, &request) {
		return
	}

	if strings.TrimSpace(request.Username) == "" || request.Password == "" {
		server.apiError(w, http.StatusBadRequest, "Enter both a username and a password.")
		return
	}

	if !server.checkCredentials(request.Username, request.Password) {
		server.Limiter.fail(key)
		server.apiError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	token, err := server.Sessions.create()
	if err != nil {
		server.apiError(w, http.StatusInternalServerError, "could not create session")
		return
	}

	server.Limiter.reset(key)
	server.setSessionCookie(w, token)

	writeJSON(w, http.StatusOK, server.session(true))
}

func (server *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		server.Sessions.destroy(cookie.Value)
	}

	http.SetCookie(w, server.sessionCookie("", -1))

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (server *Server) handleList(w http.ResponseWriter, r *http.Request) {
	if server.loginRequired(r) {
		server.apiError(w, http.StatusUnauthorized, "sign in to list files")
		return
	}

	urlPath := r.URL.Query().Get("dir")

	if !server.requireDir(w, urlPath) {
		return
	}

	if server.protectedPath(urlPath) && !server.authenticated(r) {
		server.apiError(w, http.StatusUnauthorized, "sign in to list files")
		return
	}

	fsPath, ok := server.resolveReadAPIPath(w, urlPath)
	if !ok {
		return
	}

	list, err := server.buildListing(fsPath)
	if err != nil {
		server.failAPI(w, err)
		return
	}

	writeJSON(w, http.StatusOK, list)
}

func (server *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if !server.checkWrite(w, r) {
		return
	}

	dir := r.URL.Query().Get("dir")

	if !server.requireDir(w, dir) {
		return
	}

	if server.Config.MaxUploadMB > 0 {
		limit := int64(server.Config.MaxUploadMB) << 20

		if r.ContentLength > limit {
			drainBody(r.Body, 64<<20)
			server.apiError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload exceeds the %d MB limit", server.Config.MaxUploadMB))
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, limit)
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}

		var maxBytesError *http.MaxBytesError

		if errors.As(err, &maxBytesError) {
			server.apiError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload exceeds the %d MB limit", server.Config.MaxUploadMB))
		} else {
			server.apiError(w, http.StatusBadRequest, "invalid upload request")
		}

		return
	}

	defer r.MultipartForm.RemoveAll()

	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		server.apiError(w, http.StatusBadRequest, "no files in request")
		return
	}

	overwrite := r.URL.Query().Get("overwrite") == "1"

	results := make([]uploadResult, 0, len(files))

	server.FsMutex.Lock()
	defer server.FsMutex.Unlock()

	dirPath, ok := server.resolveRealAPIPath(w, dir)
	if !ok {
		return
	}

	for _, header := range files {
		name, err := sanitizeName(header.Filename)
		if err != nil {
			results = append(results, uploadResult{
				Name:  header.Filename,
				Error: "invalid file name",
			})
			continue
		}

		source, err := header.Open()
		if err != nil {
			results = append(results, uploadResult{
				Name:  name,
				Error: "could not read the upload",
			})
			continue
		}

		storedName, size, err := copyUpload(dirPath, source, overwrite, name)
		source.Close()

		if err != nil {
			results = append(results, uploadResult{
				Name:  name,
				Error: err.Error(),
			})
			continue
		}

		results = append(results, uploadResult{
			Name: storedName,
			Size: size,
			OK:   true,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"files": results})
}

func (server *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	if !server.checkWrite(w, r) {
		return
	}

	var request mkdirRequest

	if !server.readJSON(w, r, &request) {
		return
	}

	if !server.requireDir(w, request.Dir) {
		return
	}

	name, err := validateName(request.Name)
	if err != nil {
		server.apiError(w, http.StatusBadRequest, "invalid directory name")
		return
	}

	server.FsMutex.Lock()
	defer server.FsMutex.Unlock()

	target, ok := server.resolveEntryAPIPath(w, path.Join(request.Dir, name))
	if !ok {
		return
	}

	if err := os.Mkdir(target, 0755); err != nil {
		switch {
		case errors.Is(err, os.ErrExist):
			server.apiError(w, http.StatusConflict, "a folder with that name already exists")
		case errors.Is(err, os.ErrNotExist):
			server.apiError(w, http.StatusNotFound, "the parent folder does not exist")
		default:
			record.Warn("create directory", target, ":", err)
			server.apiError(w, http.StatusInternalServerError, "could not create the directory")
		}

		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}

func (server *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	if !server.checkWrite(w, r) {
		return
	}

	var request renameRequest

	if !server.readJSON(w, r, &request) {
		return
	}

	if !server.requireDir(w, request.Dir) {
		return
	}

	from, err := validateName(request.From)
	if err != nil {
		server.apiError(w, http.StatusBadRequest, "invalid source name")
		return
	}

	to, err := validateName(request.To)
	if err != nil {
		server.apiError(w, http.StatusBadRequest, "invalid target name")
		return
	}

	if from == to {
		writeJSON(w, http.StatusOK, map[string]string{"name": to})
		return
	}

	server.FsMutex.Lock()
	defer server.FsMutex.Unlock()

	fromPath, ok := server.resolveEntryAPIPath(w, path.Join(request.Dir, from))
	if !ok {
		return
	}

	toPath, ok := server.resolveEntryAPIPath(w, path.Join(request.Dir, to))
	if !ok {
		return
	}

	if _, err := os.Lstat(toPath); err == nil {
		server.apiError(w, http.StatusConflict, "file or folder with this name already exists")
		return
	} else if !os.IsNotExist(err) {
		server.failAPI(w, err)
		return
	}

	if _, err := os.Lstat(fromPath); err != nil {
		server.failAPI(w, err)
		return
	}

	if err := os.Rename(fromPath, toPath); err != nil {
		record.Warn("rename", fromPath, "to", toPath, ":", err)
		server.apiError(w, http.StatusInternalServerError, "could not rename the file")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"name": to})
}

func (server *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	if !server.checkWrite(w, r) {
		return
	}

	var request deleteRequest

	if !server.readJSON(w, r, &request) {
		return
	}

	if !server.requireDir(w, request.Dir) {
		return
	}

	if len(request.Names) == 0 {
		server.apiError(w, http.StatusBadRequest, "nothing to delete")
		return
	}

	names, err := checkedNames(request.Names)
	if err != nil {
		server.apiError(w, http.StatusBadRequest, "invalid file name")
		return
	}

	server.FsMutex.Lock()
	defer server.FsMutex.Unlock()

	deleted := make([]string, 0, len(names))

	type deleteObject struct {
		name   string
		target string
	}

	var deleteList []deleteObject

	for _, name := range names {
		target, ok := server.resolveEntryAPIPath(w, path.Join(request.Dir, name))
		if !ok {
			return
		}

		deleteList = append(deleteList, deleteObject{
			name:   name,
			target: target,
		})
	}

	for _, object := range deleteList {
		if err := os.RemoveAll(object.target); err != nil {
			server.apiError(w, http.StatusInternalServerError, fmt.Sprintf("could not delete %v", object.name))
			return
		}

		deleted = append(deleted, object.name)
	}

	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

func (server *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	server.transfer(w, r, true)
}

func (server *Server) handleCopy(w http.ResponseWriter, r *http.Request) {
	server.transfer(w, r, false)
}

func (server *Server) checkWrite(w http.ResponseWriter, r *http.Request) bool {
	if !server.authenticated(r) {
		server.apiError(w, http.StatusUnauthorized, "sign in to manage files")
		return false
	}

	return true
}

func (server *Server) authenticated(r *http.Request) bool {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && server.Sessions.valid(cookie.Value) {
		return true
	}

	if username, password, ok := r.BasicAuth(); ok {
		return server.checkCredentials(username, password)
	}

	return false
}

func (server *Server) checkCredentials(username string, password string) bool {
	usernameOK := subtle.ConstantTimeCompare([]byte(username), []byte(server.Config.Username)) == 1
	passwordOK := verifyPassword(server.Config.Password, password)

	return usernameOK && passwordOK
}

func (server *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, server.sessionCookie(token, int(sessionDuration.Seconds())))
}

func (server *Server) sessionCookie(token string, maxAge int) *http.Cookie {
	secure := server.Config.EnableTLS
	sameSite := http.SameSiteLaxMode

	if secure && server.Config.AllowOrigin != "" {
		sameSite = http.SameSiteNoneMode
	}

	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: sameSite,
		Secure:   secure,
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

func (server *Server) requireDir(w http.ResponseWriter, dir string) bool {
	if strings.TrimSpace(dir) == "" {
		server.apiError(w, http.StatusBadRequest, "enter a directory")
		return false
	}

	return true
}

func (server *Server) readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := decodeJSONBody(r, target); err != nil {
		server.apiError(w, http.StatusBadRequest, "invalid request body")
		return false
	}

	return true
}

func (server *Server) resolveAPIPath(w http.ResponseWriter, value string, check func(string) (string, error)) (string, bool) {
	resolved, err := server.resolveUrlPath(value)
	if err == nil {
		resolved, err = check(resolved)
	}

	if err != nil {
		server.failAPI(w, err)
		return "", false
	}

	return resolved, true
}

func (server *Server) resolveReadAPIPath(w http.ResponseWriter, value string) (string, bool) {
	return server.resolveAPIPath(w, value, func(fsPath string) (string, error) {
		_, err := server.resolveRealPath(fsPath)
		return fsPath, err
	})
}

func (server *Server) resolveRealAPIPath(w http.ResponseWriter, value string) (string, bool) {
	return server.resolveAPIPath(w, value, server.resolveRealPath)
}

func (server *Server) resolveEntryAPIPath(w http.ResponseWriter, value string) (string, bool) {
	return server.resolveAPIPath(w, value, server.resolveEntryPath)
}

func decodeJSONBody(r *http.Request, target any) error {
	defer r.Body.Close()

	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))

	return decoder.Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func (server *Server) apiError(w http.ResponseWriter, status int, message string) {
	record.Warn("api", status, message)

	writeJSON(w, status, map[string]string{"error": message})
}

func drainBody(body io.ReadCloser, max int64) {
	io.Copy(io.Discard, io.LimitReader(body, max))
	body.Close()
}

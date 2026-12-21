package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"
)

//go:embed web
var webAssets embed.FS

const contentSecurityPolicy = "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

type pageData struct {
	Title     string
	Bootstrap template.JS
	Preloads  []string
}

type pageError struct {
	Status  int    `json:"status"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

type bootstrapData struct {
	Title         string     `json:"title"`
	Site          string     `json:"site"`
	Path          string     `json:"path"`
	Parent        Entry      `json:"parent"`
	Crumbs        []Crumb    `json:"crumbs"`
	Entries       []Entry    `json:"entries"`
	Authenticated bool       `json:"authenticated"`
	LoginRequired bool       `json:"loginRequired,omitempty"`
	Error         *pageError `json:"error,omitempty"`
	Username      string     `json:"username,omitempty"`
	Version       string     `json:"version"`
	MaxUploadMB   int64      `json:"maxUploadMB"`
	Now           int64      `json:"now"`
}

func (server *Server) baseBootstrap(r *http.Request) bootstrapData {
	authenticated := server.isAuthenticated(r)
	data := bootstrapData{
		Site:          server.Config.Title,
		Authenticated: authenticated,
		Version:       version,
		MaxUploadMB:   server.Config.MaxUploadMB,
		Now:           time.Now().Unix(),
	}

	if authenticated {
		data.Username = server.Config.Username
	}

	return data
}

func (server *Server) renderPage(w http.ResponseWriter, r *http.Request, list *listing) {
	data := server.baseBootstrap(r)
	data.Title = server.Config.Title
	if list.Path != "/" {
		data.Title += " | " + strings.Trim(list.Path, "/")
	}
	data.Path = list.Path
	data.Parent = list.Parent
	data.Crumbs = list.Crumbs
	data.Entries = list.Entries
	data.LoginRequired = server.needsLogin(r, r.URL.Path)

	server.renderDocument(w, http.StatusOK, data)
}

func (server *Server) renderErrorPage(w http.ResponseWriter, r *http.Request, status int, message string) {
	data := server.baseBootstrap(r)
	data.Title = fmt.Sprintf("%d · %s", status, server.Config.Title)
	data.Error = &pageError{
		Status:  status,
		Title:   http.StatusText(status),
		Message: message,
	}

	server.renderDocument(w, status, data)
}

func (server *Server) renderDocument(w http.ResponseWriter, status int, data bootstrapData) {
	bootstrap, err := json.Marshal(data)
	if err != nil {
		http.Error(w, "could not render this page", http.StatusInternalServerError)
		return
	}

	page := pageData{
		Title:     data.Title,
		Bootstrap: template.JS(bootstrap),
		Preloads:  server.Preloads,
	}

	var buffer bytes.Buffer
	if err := server.Template.ExecuteTemplate(&buffer, "index.html", page); err != nil {
		http.Error(w, "could not render this page", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.WriteHeader(status)
	w.Write(buffer.Bytes())
}

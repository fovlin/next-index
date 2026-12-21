package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPassword = "correct horse battery staple"

type testEnv struct {
	t      *testing.T
	server *Server
	http   *httptest.Server
	root   string
}

func newTestEnv(t *testing.T, cfg Config) *testEnv {
	t.Helper()

	if cfg.Username == "" {
		cfg.Username = "admin"
	}

	if cfg.Password == "" {
		cfg.Password = hashPassword(testPassword)
	}

	if cfg.MaxUploadMB == 0 {
		cfg.MaxUploadMB = 8
	}

	root := t.TempDir()

	server, err := newServer(cfg, root, "")
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}

	server.Quiet = true

	ts := httptest.NewServer(server.handler())
	t.Cleanup(ts.Close)

	return &testEnv{t: t, server: server, http: ts, root: root}
}

func (env *testEnv) seed(name, content string) {
	env.t.Helper()

	full := filepath.Join(env.root, filepath.FromSlash(name))

	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		env.t.Fatalf("seed dir: %v", err)
	}

	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		env.t.Fatalf("seed file: %v", err)
	}
}

func (env *testEnv) exists(name string) bool {
	env.t.Helper()

	_, err := os.Stat(filepath.Join(env.root, filepath.FromSlash(name)))

	return err == nil
}

func (env *testEnv) do(req *http.Request) *http.Response {
	env.t.Helper()

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		env.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}

	env.t.Cleanup(func() { resp.Body.Close() })

	return resp
}

func (env *testEnv) get(path string, cookie *http.Cookie) *http.Response {
	env.t.Helper()

	req, err := http.NewRequest(http.MethodGet, env.http.URL+path, nil)
	if err != nil {
		env.t.Fatal(err)
	}

	if cookie != nil {
		req.AddCookie(cookie)
	}

	return env.do(req)
}

func (env *testEnv) postJSON(path string, body any, cookie *http.Cookie) *http.Response {
	env.t.Helper()

	payload, err := json.Marshal(body)
	if err != nil {
		env.t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, env.http.URL+path, bytes.NewReader(payload))
	if err != nil {
		env.t.Fatal(err)
	}

	req.Header.Set("Content-Type", "application/json")

	if cookie != nil {
		req.AddCookie(cookie)
	}

	return env.do(req)
}

func (env *testEnv) upload(dir, name string, data []byte, overwrite bool, cookie *http.Cookie) *http.Response {
	env.t.Helper()

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		env.t.Fatal(err)
	}

	if _, err := part.Write(data); err != nil {
		env.t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		env.t.Fatal(err)
	}

	target := env.http.URL + "/@next-index/api/upload?dir=" + url.QueryEscape(dir)

	if overwrite {
		target += "&overwrite=1"
	}

	req, err := http.NewRequest(http.MethodPost, target, &body)
	if err != nil {
		env.t.Fatal(err)
	}

	req.Header.Set("Content-Type", writer.FormDataContentType())

	if cookie != nil {
		req.AddCookie(cookie)
	}

	return env.do(req)
}

func (env *testEnv) login() *http.Cookie {
	env.t.Helper()

	resp := env.postJSON("/@next-index/api/login", map[string]string{
		"username": "admin",
		"password": testPassword,
	}, nil)

	if resp.StatusCode != http.StatusOK {
		env.t.Fatalf("login status = %d, want 200", resp.StatusCode)
	}

	cookies := resp.Cookies()
	if len(cookies) == 0 {
		env.t.Fatal("login returned no cookie")
	}

	return cookies[0]
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	return string(body)
}

func TestListingShowsEntries(t *testing.T) {
	env := newTestEnv(t, Config{})

	env.seed("a.txt", "alpha")
	env.seed("sub/b.txt", "beta")

	resp := env.get("/", nil)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	body := readBody(t, resp)

	for _, want := range []string{"a.txt", "sub"} {
		if !strings.Contains(body, want) {
			t.Errorf("page does not mention %q", want)
		}
	}
}

func TestMissingFileIs404(t *testing.T) {
	env := newTestEnv(t, Config{})

	resp := env.get("/nope.txt", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}

	body := readBody(t, resp)
	for _, want := range []string{`"status":404`, `"title":"Not Found"`, `"message":"file or directory not found"`} {
		if !strings.Contains(body, want) {
			t.Errorf("error page does not contain %q", want)
		}
	}
}

func TestFileDownloadAndRange(t *testing.T) {
	env := newTestEnv(t, Config{})

	env.seed("a.txt", "hello world")

	resp := env.get("/a.txt?download=1", nil)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	if disposition := resp.Header.Get("Content-Disposition"); !strings.Contains(disposition, "attachment") {
		t.Errorf("Content-Disposition = %q, want attachment", disposition)
	}

	req, err := http.NewRequest(http.MethodGet, env.http.URL+"/a.txt", nil)
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Range", "bytes=0-4")

	partial := env.do(req)

	if partial.StatusCode != http.StatusPartialContent {
		t.Fatalf("range status = %d, want 206", partial.StatusCode)
	}

	if got := readBody(t, partial); got != "hello" {
		t.Errorf("range body = %q, want %q", got, "hello")
	}
}

func TestLoginProtectsTheAPI(t *testing.T) {
	env := newTestEnv(t, Config{})

	env.seed("a.txt", "alpha")

	// Browsing is public by design; writing needs a session.
	if resp := env.get("/@next-index/api/list?dir=/", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("anonymous list status = %d, want 200", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/mkdir", map[string]string{"dir": "/", "name": "nope"}, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous mkdir status = %d, want 401", resp.StatusCode)
	}

	resp := env.postJSON("/@next-index/api/login", map[string]string{
		"username": "admin",
		"password": "wrong",
	}, nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d, want 401", resp.StatusCode)
	}

	cookie := env.login()

	resp = env.get("/@next-index/api/list?dir=/", cookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("signed-in list status = %d, want 200", resp.StatusCode)
	}

	if body := readBody(t, resp); !strings.Contains(body, "a.txt") {
		t.Errorf("list body does not mention a.txt")
	}
}

func TestWriteFlow(t *testing.T) {
	env := newTestEnv(t, Config{})

	env.seed("keep.txt", "keep me")

	cookie := env.login()

	resp := env.postJSON("/@next-index/api/mkdir", map[string]string{"dir": "/", "name": "docs"}, cookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mkdir status = %d, want 200", resp.StatusCode)
	}

	if !env.exists("docs") {
		t.Fatal("docs was not created")
	}

	if resp := env.postJSON("/@next-index/api/mkdir", map[string]string{"dir": "/", "name": "docs"}, cookie); resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate mkdir status = %d, want 409", resp.StatusCode)
	}

	if resp := env.upload("/docs", "uploaded.txt", []byte("payload"), false, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d, want 200", resp.StatusCode)
	}

	if !env.exists("docs/uploaded.txt") {
		t.Fatal("uploaded.txt was not written")
	}

	if resp := env.postJSON("/@next-index/api/rename", map[string]string{"dir": "/docs", "from": "uploaded.txt", "to": "renamed.txt"}, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("rename status = %d, want 200", resp.StatusCode)
	}

	if !env.exists("docs/renamed.txt") || env.exists("docs/uploaded.txt") {
		t.Fatal("rename did not move the file")
	}

	if resp := env.postJSON("/@next-index/api/copy", map[string]any{"from": "/docs", "names": []string{"renamed.txt"}, "to": "/"}, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("copy status = %d, want 200", resp.StatusCode)
	}

	if !env.exists("renamed.txt") || !env.exists("docs/renamed.txt") {
		t.Fatal("copy did not create the second file")
	}

	if resp := env.postJSON("/@next-index/api/delete", map[string]any{"dir": "/", "names": []string{"renamed.txt"}}, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("delete root copy status = %d, want 200", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/move", map[string]any{"from": "/docs", "names": []string{"renamed.txt"}, "to": "/"}, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("move status = %d, want 200", resp.StatusCode)
	}

	if env.exists("docs/renamed.txt") || !env.exists("renamed.txt") {
		t.Fatal("move did not relocate the file")
	}

	if resp := env.postJSON("/@next-index/api/delete", map[string]any{"dir": "/", "names": []string{"renamed.txt"}}, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", resp.StatusCode)
	}

	if env.exists("renamed.txt") {
		t.Fatal("delete did not remove the file")
	}
}

func TestUploadLimit(t *testing.T) {
	env := newTestEnv(t, Config{MaxUploadMB: 1})

	cookie := env.login()

	small := bytes.Repeat([]byte("a"), 1024)
	if resp := env.upload("/", "small.bin", small, false, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("small upload status = %d, want 200", resp.StatusCode)
	}

	large := bytes.Repeat([]byte("a"), 2<<20)
	if resp := env.upload("/", "large.bin", large, false, cookie); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("large upload status = %d, want 413", resp.StatusCode)
	}

	if env.exists("large.bin") {
		t.Fatal("oversized upload reached the disk")
	}
}

func TestFolderZip(t *testing.T) {
	env := newTestEnv(t, Config{})

	env.seed("top.txt", "top")
	env.seed("sub/a.txt", "alpha")
	env.seed("sub/b.txt", "beta")

	if resp := env.get("/sub/?download=1", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous zip status = %d, want 401", resp.StatusCode)
	}

	cookie := env.login()

	resp := env.get("/sub/?download=1", cookie)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("zip status = %d, want 200", resp.StatusCode)
	}

	if disposition := resp.Header.Get("Content-Disposition"); !strings.Contains(disposition, "sub.zip") {
		t.Errorf("Content-Disposition = %q, want sub.zip", disposition)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}

	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}

	names := make([]string, 0, len(reader.File))
	for _, file := range reader.File {
		names = append(names, file.Name)

		if strings.HasPrefix(file.Name, "/") || strings.Contains(file.Name, "..") {
			t.Errorf("zip entry escapes the folder: %q", file.Name)
		}
	}

	if strings.Join(names, ",") != "a.txt,b.txt" {
		t.Errorf("zip entries = %v, want [a.txt b.txt]", names)
	}

	root := env.get("/?download=1", cookie)

	if disposition := root.Header.Get("Content-Disposition"); !strings.Contains(disposition, "root.zip") {
		t.Errorf("root Content-Disposition = %q, want root.zip", disposition)
	}
}

func TestLoginRejectsEmptyCredentialsWithoutRateLimit(t *testing.T) {
	env := newTestEnv(t, Config{})

	for index := 0; index < 6; index++ {
		resp := env.postJSON("/@next-index/api/login", map[string]string{"username": "", "password": ""}, nil)

		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("empty login status = %d, want 400", resp.StatusCode)
		}
	}

	env.login()
}

func TestForceLoginNeedsASession(t *testing.T) {
	env := newTestEnv(t, Config{ForceLogin: true})

	if resp := env.get("/@next-index/api/list?dir=/", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous list status = %d, want 401", resp.StatusCode)
	}

	cookie := env.login()

	if resp := env.get("/@next-index/api/list?dir=/", cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("signed-in list status = %d, want 200", resp.StatusCode)
	}
}

func TestEncryptedFolderNeedsLogin(t *testing.T) {
	env := newTestEnv(t, Config{EncryptedFolders: []string{"/secret/"}})
	env.seed("public.txt", "public")
	env.seed("secret/a.txt", "hidden")
	env.seed("secret/sub/b.txt", "deep")

	if resp := env.get("/public.txt", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("public file status = %d, want 200", resp.StatusCode)
	}

	resp := env.get("/@next-index/api/list?dir="+url.QueryEscape("/"), nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(readBody(t, resp), `"name":"secret"`) {
		t.Fatalf("root list should show the encrypted folder, status = %d", resp.StatusCode)
	}

	for _, target := range []string{"/secret/", "/secret/sub/"} {
		if resp := env.get("/@next-index/api/list?dir="+url.QueryEscape(target), nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("anonymous list %s status = %d, want 401", target, resp.StatusCode)
		}
	}

	if body := readBody(t, env.get("/secret/a.txt", nil)); strings.Contains(body, "hidden") {
		t.Fatal("anonymous request received the encrypted file")
	}

	cookie := env.login()

	for _, target := range []string{"/secret/", "/secret/sub/"} {
		if resp := env.get("/@next-index/api/list?dir="+url.QueryEscape(target), cookie); resp.StatusCode != http.StatusOK {
			t.Errorf("signed-in list %s status = %d, want 200", target, resp.StatusCode)
		}
	}

	if body := readBody(t, env.get("/secret/a.txt", cookie)); body != "hidden" {
		t.Fatalf("signed-in file body = %q, want hidden", body)
	}
}

func TestInitCreatesWorkingDirectory(t *testing.T) {
	target := filepath.Join(t.TempDir(), "site")

	if err := initWorkdir(target, false); err != nil {
		t.Fatalf("initWorkdir: %v", err)
	}

	for _, name := range []string{configFileName, "web/theme.css", "web/favicon.svg"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(name))); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}

	if info, err := os.Stat(filepath.Join(target, "public")); err != nil || !info.IsDir() {
		t.Fatalf("public directory missing: %v", err)
	}

	themePath := filepath.Join(target, "web", "theme.css")
	custom := ":root { --bg: red; }\n"
	if err := os.WriteFile(themePath, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := initWorkdir(target, false); err != nil {
		t.Fatalf("second initWorkdir: %v", err)
	}

	if data, _ := os.ReadFile(themePath); string(data) != custom {
		t.Fatal("init overwrote theme.css without --force")
	}

	if err := initWorkdir(target, true); err != nil {
		t.Fatalf("forced initWorkdir: %v", err)
	}

	if data, _ := os.ReadFile(themePath); string(data) == custom || !strings.Contains(string(data), "light-dark") {
		t.Fatal("forced init did not restore the embedded theme.css")
	}
}

func TestWorkspaceResolvesRelativePaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")

	if err := initWorkdir(dir, false); err != nil {
		t.Fatalf("initWorkdir: %v", err)
	}

	workspace, err := loadWorkspace(dir)
	if err != nil {
		t.Fatalf("loadWorkspace: %v", err)
	}

	if _, err := workspace.RuntimeConfig(); err == nil {
		t.Fatal("RuntimeConfig should reject a missing password")
	}

	workspace.Config.Password = hashPassword(testPassword)

	if err := workspace.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	cfg, err := workspace.RuntimeConfig()
	if err != nil {
		t.Fatalf("RuntimeConfig: %v", err)
	}

	if cfg.Root != filepath.Join(dir, "public") {
		t.Fatalf("resolved root = %q, want %q", cfg.Root, filepath.Join(dir, "public"))
	}

	if workspace.AssetsDir() != filepath.Join(dir, "web") {
		t.Fatalf("assets dir = %q, want %q", workspace.AssetsDir(), filepath.Join(dir, "web"))
	}
}

func TestAssetETag(t *testing.T) {
	env := newTestEnv(t, Config{})

	resp := env.get("/@next-index/assets/main.css", nil)
	etag := resp.Header.Get("ETag")

	if resp.StatusCode != http.StatusOK || etag == "" {
		t.Fatalf("asset response status = %d, etag = %q", resp.StatusCode, etag)
	}

	readBody(t, resp)

	req, err := http.NewRequest(http.MethodGet, env.http.URL+"/@next-index/assets/main.css", nil)
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("If-None-Match", etag)

	if resp := env.do(req); resp.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional asset status = %d, want 304", resp.StatusCode)
	}
}

func TestAssetOverridesAndExtraFiles(t *testing.T) {
	root := t.TempDir()
	assetDir := filepath.Join(t.TempDir(), "web")

	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(assetDir, "theme.css"), []byte(":root { --bg: #123456 url(\"./bg.png\"); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(assetDir, "bg.png"), []byte("pngdata"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(assetDir, "main.css"), []byte("/* should-not-appear */\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := Config{Username: "admin", Password: hashPassword(testPassword), MaxUploadMB: 8}

	server, err := newServer(cfg, root, assetDir)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}

	server.Quiet = true
	ts := httptest.NewServer(server.handler())
	t.Cleanup(ts.Close)

	fetch := func(path string) string {
		t.Helper()

		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, resp.StatusCode)
		}

		return readBody(t, resp)
	}

	if body := fetch("/@next-index/assets/theme.css"); !strings.Contains(body, "#123456") {
		t.Fatalf("theme.css was not overridden: %q", body)
	}

	if body := fetch("/@next-index/assets/bg.png"); body != "pngdata" {
		t.Fatalf("extra asset body = %q", body)
	}

	if body := fetch("/@next-index/assets/main.css"); strings.Contains(body, "should-not-appear") {
		t.Fatal("workdir main.css should not override the embedded stylesheet")
	}

	if body := fetch("/@next-index/assets/site.css"); !strings.Contains(body, "#123456") {
		t.Fatalf("site.css does not include the effective theme: %q", body)
	}

	if body := fetch("/"); !strings.Contains(body, `<link rel="preload" as="image" href="/@next-index/assets/bg.png">`) {
		t.Fatalf("page does not preload theme images: %q", body)
	}
}

func TestRenameAndCopyNeverOverwrite(t *testing.T) {
	env := newTestEnv(t, Config{})
	env.seed("a.txt", "from-a")
	env.seed("b.txt", "from-b")
	env.seed("dest/b.txt", "from-dest-b")

	cookie := env.login()

	if resp := env.postJSON("/@next-index/api/rename", map[string]string{"dir": "/", "from": "a.txt", "to": "b.txt"}, cookie); resp.StatusCode != http.StatusConflict {
		t.Fatalf("rename onto existing file status = %d, want 409", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/copy", map[string]any{"from": "/", "names": []string{"b.txt"}, "to": "/dest"}, cookie); resp.StatusCode != http.StatusConflict {
		t.Fatalf("copy onto existing file status = %d, want 409", resp.StatusCode)
	}

	if data, _ := os.ReadFile(filepath.Join(env.root, "b.txt")); string(data) != "from-b" {
		t.Fatalf("b.txt was modified: %q", data)
	}

	if data, _ := os.ReadFile(filepath.Join(env.root, "dest", "b.txt")); string(data) != "from-dest-b" {
		t.Fatalf("dest/b.txt was modified: %q", data)
	}

	dangling := filepath.Join(env.root, "dangling")

	if err := os.Symlink("missing", dangling); err == nil {
		if resp := env.postJSON("/@next-index/api/rename", map[string]string{"dir": "/", "from": "a.txt", "to": "dangling"}, cookie); resp.StatusCode != http.StatusConflict {
			t.Fatalf("rename onto dangling symlink status = %d, want 409", resp.StatusCode)
		}

		if info, err := os.Lstat(dangling); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatal("dangling symlink was replaced")
		}
	}
}

func TestSymlinksStayInsideRoot(t *testing.T) {
	env := newTestEnv(t, Config{})
	outside := t.TempDir()

	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	env.seed("real/inside.txt", "inside")

	if err := os.Symlink(outside, filepath.Join(env.root, "escape")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(env.root, "escape-file")); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(env.root, "real"), filepath.Join(env.root, "alias")); err != nil {
		t.Fatal(err)
	}

	if resp := env.get("/escape/secret.txt", nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("escaping symlink file status = %d, want 403", resp.StatusCode)
	}

	if resp := env.get("/escape-file", nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("escaping file symlink status = %d, want 403", resp.StatusCode)
	}

	if resp := env.get("/escape/", nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("escaping dir symlink status = %d, want 403", resp.StatusCode)
	}

	if resp := env.get("/@next-index/api/list?dir="+url.QueryEscape("/escape/"), nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("escaping list status = %d, want 403", resp.StatusCode)
	}

	resp := env.get("/@next-index/api/list?dir=/", nil)
	body := readBody(t, resp)

	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"name":"escape"`) {
		t.Fatalf("root list should still show symlink entries, status = %d", resp.StatusCode)
	}

	if body := readBody(t, env.get("/alias/inside.txt", nil)); body != "inside" {
		t.Fatalf("in-root symlink file body = %q", body)
	}

	if resp := env.get("/@next-index/api/list?dir="+url.QueryEscape("/alias/"), nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("in-root symlink list status = %d, want 200", resp.StatusCode)
	}

	cookie := env.login()

	if resp := env.upload("/escape/", "uploaded.txt", []byte("x"), false, cookie); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("upload through escaping symlink status = %d, want 403", resp.StatusCode)
	}

	if _, err := os.Stat(filepath.Join(outside, "uploaded.txt")); !os.IsNotExist(err) {
		t.Fatal("upload escaped the root")
	}

	if resp := env.postJSON("/@next-index/api/mkdir", map[string]string{"dir": "/escape", "name": "newdir"}, cookie); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mkdir through escaping symlink status = %d, want 403", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/rename", map[string]string{"dir": "/escape", "from": "secret.txt", "to": "renamed.txt"}, cookie); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("rename through escaping symlink status = %d, want 403", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/delete", map[string]any{"dir": "/escape", "names": []string{"secret.txt"}}, cookie); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("delete through escaping symlink status = %d, want 403", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/move", map[string]any{"from": "/real", "names": []string{"inside.txt"}, "to": "/escape/"}, cookie); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("move into escaping symlink status = %d, want 403", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/copy", map[string]any{"from": "/real", "names": []string{"inside.txt"}, "to": "/escape/"}, cookie); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("copy into escaping symlink status = %d, want 403", resp.StatusCode)
	}

	if data, err := os.ReadFile(filepath.Join(outside, "secret.txt")); err != nil || string(data) != "secret" {
		t.Fatalf("outside file changed: %v %q", err, data)
	}

	if _, err := os.Stat(filepath.Join(env.root, "real", "inside.txt")); err != nil {
		t.Fatal("source file was moved or removed")
	}

	linkTarget := filepath.Join(outside, "target")
	if err := os.Symlink(linkTarget, filepath.Join(env.root, "delete-link")); err != nil {
		t.Fatal(err)
	}

	if resp := env.postJSON("/@next-index/api/delete", map[string]any{"dir": "/", "names": []string{"delete-link"}}, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("delete symlink entry status = %d, want 200", resp.StatusCode)
	}

	if _, err := os.Lstat(filepath.Join(env.root, "delete-link")); !os.IsNotExist(err) {
		t.Fatal("symlink entry was not removed")
	}

	if err := os.Symlink(linkTarget, filepath.Join(env.root, "move-link")); err != nil {
		t.Fatal(err)
	}

	if resp := env.postJSON("/@next-index/api/rename", map[string]string{"dir": "/", "from": "move-link", "to": "moved-link"}, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("rename symlink entry status = %d, want 200", resp.StatusCode)
	}

	if _, err := os.Lstat(filepath.Join(env.root, "moved-link")); err != nil {
		t.Fatalf("renamed symlink is missing: %v", err)
	}
}

func TestInvalidNamesAreRejected(t *testing.T) {
	env := newTestEnv(t, Config{})

	cookie := env.login()

	for _, name := range []string{"..", ".", "a/b", "a\\b", ""} {
		if resp := env.postJSON("/@next-index/api/mkdir", map[string]string{"dir": "/", "name": name}, cookie); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("mkdir %q status = %d, want 400", name, resp.StatusCode)
		}
	}

	if resp := env.postJSON("/@next-index/api/rename", map[string]string{"dir": "/", "from": "a.txt", "to": ""}, cookie); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty rename target status = %d, want 400", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/move", map[string]any{"from": "/", "names": []string{"a.txt"}, "to": ""}, cookie); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty move destination status = %d, want 400", resp.StatusCode)
	}
}

func TestOldPathFieldsAreRejected(t *testing.T) {
	env := newTestEnv(t, Config{})
	env.seed("a.txt", "a")

	cookie := env.login()

	if resp := env.get("/@next-index/api/list", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("list without dir status = %d, want 400", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/mkdir", map[string]string{"path": "/", "name": "x"}, cookie); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("mkdir with old path field status = %d, want 400", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/move", map[string]any{"path": "/", "names": []string{"a.txt"}, "to": "/"}, cookie); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("move with old path field status = %d, want 400", resp.StatusCode)
	}
}

func TestPathStaysInsideRoot(t *testing.T) {
	env := newTestEnv(t, Config{})

	env.seed("inside.txt", "inside")

	cookie := env.login()

	// The path is cleaned before it is joined to the root, so a traversal
	// simply points at a folder that does not exist inside it.
	resp := env.get("/@next-index/api/list?dir="+url.QueryEscape("../../etc"), cookie)
	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusOK {
		t.Fatalf("traversal list status = %d, want 200 or 404", resp.StatusCode)
	}

	if body := readBody(t, resp); strings.Contains(body, "passwd") {
		t.Errorf("listing leaked outside the root: %s", body)
	}

	if resp := env.get("/../server_test.go", nil); resp.StatusCode == http.StatusOK {
		t.Errorf("file outside the root was served")
	}
}

func TestPasswordHashing(t *testing.T) {
	encoded := hashPassword("hunter2")

	if !validPasswordHash(encoded) {
		t.Fatalf("hashPassword produced an invalid hash: %q", encoded)
	}

	if !verifyPassword(encoded, "hunter2") {
		t.Error("verifyPassword rejected the right password")
	}

	if verifyPassword(encoded, "hunter3") {
		t.Error("verifyPassword accepted the wrong password")
	}

	if verifyPassword("not-hex", "hunter2") {
		t.Error("verifyPassword accepted a malformed hash")
	}
}

func TestUnknownAPIIs404(t *testing.T) {
	env := newTestEnv(t, Config{})

	if resp := env.get("/@next-index/api/nope", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET status = %d, want 404", resp.StatusCode)
	}

	if resp := env.postJSON("/@next-index/api/nope", map[string]string{}, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST status = %d, want 404", resp.StatusCode)
	}
}

func TestUploadRenamesAndOverwrites(t *testing.T) {
	env := newTestEnv(t, Config{})

	cookie := env.login()

	if resp := env.upload("/", "a.txt", []byte("first"), false, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("first upload status = %d, want 200", resp.StatusCode)
	}

	if resp := env.upload("/", "a.txt", []byte("second"), false, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("second upload status = %d, want 200", resp.StatusCode)
	}

	if !env.exists("a.txt") || !env.exists("a-1.txt") {
		t.Fatal("duplicate upload did not get a free name")
	}

	if got := env.read("a.txt"); got != "first" {
		t.Errorf("a.txt = %q, want %q", got, "first")
	}

	if resp := env.upload("/", "a.txt", []byte("replaced"), true, cookie); resp.StatusCode != http.StatusOK {
		t.Fatalf("overwrite status = %d, want 200", resp.StatusCode)
	}

	if got := env.read("a.txt"); got != "replaced" {
		t.Errorf("a.txt after overwrite = %q, want %q", got, "replaced")
	}

	if !env.exists("a-1.txt") {
		t.Error("overwrite removed the sibling that was renamed earlier")
	}
}

func (env *testEnv) read(name string) string {
	env.t.Helper()

	body, err := os.ReadFile(filepath.Join(env.root, filepath.FromSlash(name)))
	if err != nil {
		env.t.Fatalf("read %s: %v", name, err)
	}

	return string(body)
}

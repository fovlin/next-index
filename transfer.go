package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"acovia.net/record"
)

func (server *Server) transfer(w http.ResponseWriter, r *http.Request, move bool) {
	if !server.checkWrite(w, r) {
		return
	}

	var request transferRequest

	if !server.readJSON(w, r, &request) {
		return
	}

	if strings.TrimSpace(request.From) == "" {
		server.apiError(w, http.StatusBadRequest, "enter a source directory")
		return
	}

	if strings.TrimSpace(request.To) == "" {
		server.apiError(w, http.StatusBadRequest, "enter a destination path")
		return
	}

	names, err := checkedNames(request.Names)
	if err != nil {
		server.apiError(w, http.StatusBadRequest, "invalid file name")
		return
	}

	server.FsMutex.Lock()
	defer server.FsMutex.Unlock()

	fromDir, ok := server.resolveRealAPIPath(w, request.From)
	if !ok {
		return
	}

	toDir, ok := server.resolveRealAPIPath(w, request.To)
	if !ok {
		return
	}

	info, err := os.Stat(toDir)
	if err != nil {
		server.failAPI(w, err)
		return
	}

	if !info.IsDir() {
		server.apiError(w, http.StatusBadRequest, "destination is not a folder")
		return
	}

	action := "copy"
	if move {
		action = "move"
	}

	type targetObject struct {
		name   string
		source string
		target string
	}

	var transferList []targetObject

	for _, name := range names {
		source := filepath.Join(fromDir, name)
		target := filepath.Join(toDir, name)

		sourceInfo, err := os.Lstat(source)
		if err != nil {
			server.failAPI(w, err)
			return
		}

		if _, err := os.Lstat(target); err == nil {
			server.apiError(w, http.StatusConflict, "a file or directory with this name already exists")
			return
		}

		if sourceInfo.IsDir() && pathInside(source, target) {
			server.apiError(w, http.StatusBadRequest, "cannot "+action+" a folder into itself")
			return
		}
		transferList = append(transferList, targetObject{
			name:   name,
			source: source,
			target: target,
		})
	}

	for _, object := range transferList {
		if move {
			err = os.Rename(object.source, object.target)
		} else {
			err = copyPath(object.source, object.target)
		}

		if err != nil {
			record.Warn(action, object.source, "to", object.target, ":", err)
			server.apiError(w, http.StatusInternalServerError, "could not "+action+" "+object.name)
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"names": names, "to": request.To})
}

func checkedNames(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, errInvalidName
	}

	names := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))

	for _, value := range values {
		name, err := validateName(value)
		if err != nil {
			return nil, err
		}

		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}

	return names, nil
}

func pathInside(parent string, target string) bool {
	relative, err := filepath.Rel(parent, target)
	if err != nil {
		return true
	}

	return relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func copyPath(source string, target string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(source)
		if err != nil {
			return err
		}

		return os.Symlink(link, target)
	}

	if !info.IsDir() {
		return copyFile(source, target, info.Mode().Perm())
	}

	if err := os.Mkdir(target, info.Mode().Perm()); err != nil {
		return err
	}

	entries, err := os.ReadDir(source)
	if err != nil {
		os.RemoveAll(target)
		return err
	}

	for _, entry := range entries {
		if err := copyPath(filepath.Join(source, entry.Name()), filepath.Join(target, entry.Name())); err != nil {
			os.RemoveAll(target)
			return err
		}
	}

	return nil
}

func copyFile(source string, target string, mode os.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}

	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		os.Remove(target)
		return err
	}

	if err := output.Close(); err != nil {
		os.Remove(target)
		return err
	}

	return nil
}

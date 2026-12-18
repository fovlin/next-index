package main

import (
	"fmt"
	"os"
	"path/filepath"

	"acovia.net/record"
)

var editableAssets = []string{"theme.css", "favicon.svg"}

func initWorkdir(target string, force bool) error {
	absolute, err := resolveWorkDir(target)
	if err != nil {
		return err
	}

	if info, err := os.Stat(absolute); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("not a directory: %v", absolute)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("working directory: %w", err)
	}

	if err := os.MkdirAll(absolute, 0o755); err != nil {
		return fmt.Errorf("create working directory: %w", err)
	}

	for _, dir := range []string{"public", "web"} {
		if err := os.MkdirAll(filepath.Join(absolute, dir), 0o755); err != nil {
			return fmt.Errorf("create %v: %w", dir, err)
		}
	}

	var created, kept []string

	cfgPath := filepath.Join(absolute, configFileName)

	if _, err := os.Stat(cfgPath); err == nil {
		kept = append(kept, configFileName)
	} else if os.IsNotExist(err) {
		if err := writeConfigFile(cfgPath, defaultConfig()); err != nil {
			return err
		}

		created = append(created, configFileName)
	} else {
		return fmt.Errorf("config file: %w", err)
	}

	for _, name := range editableAssets {
		data, err := webAssets.ReadFile("web/" + name)
		if err != nil {
			return fmt.Errorf("read embedded %v: %w", name, err)
		}

		displayName := "web/" + name
		targetPath := filepath.Join(absolute, "web", name)

		if _, err := os.Stat(targetPath); err == nil && !force {
			kept = append(kept, displayName)
			continue
		} else if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("asset %v: %w", displayName, err)
		}

		if err := os.WriteFile(targetPath, data, 0o644); err != nil {
			return fmt.Errorf("write %v: %w", displayName, err)
		}

		created = append(created, displayName)
	}

	record.Info("initialized", absolute)

	for _, name := range created {
		record.Info("  create  ", name)
	}

	for _, name := range kept {
		record.Info("  keep    ", name)
	}

	return nil
}

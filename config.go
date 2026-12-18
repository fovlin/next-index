package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"acovia.net/record"
	"golang.org/x/term"
)

const (
	configFileName = ".next_index.json"

	defaultRoot        = "public"
	defaultAddr        = "0.0.0.0"
	defaultPort        = 8080
	defaultTitle       = "NEXT_INDEX"
	defaultMaxUploadMB = 1024
	defaultUsername    = "admin"
)

type Config struct {
	Root             string   `json:"root"`
	Addr             string   `json:"addr"`
	Port             int      `json:"port"`
	Title            string   `json:"title"`
	Username         string   `json:"username"`
	Password         string   `json:"password"`
	EnableTLS        bool     `json:"enable_tls"`
	TLSCert          string   `json:"tls_cert"`
	TLSKey           string   `json:"tls_key"`
	MaxUploadMB      int64    `json:"max_upload_mb"`
	ForceLogin       bool     `json:"force_login"`
	AllowOrigin      string   `json:"allow_origin"`
	EncryptedFolders []string `json:"encrypted_folders"`
}

type Workspace struct {
	Dir        string
	ConfigPath string
	Config     Config
}

func defaultConfig() Config {
	return Config{
		Root:             defaultRoot,
		Addr:             defaultAddr,
		Port:             defaultPort,
		Title:            defaultTitle,
		Username:         defaultUsername,
		MaxUploadMB:      defaultMaxUploadMB,
		EncryptedFolders: []string{},
	}
}

func resolveWorkDir(value string) (string, error) {
	if value == "" {
		var err error
		value, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("working directory: %w", err)
		}
	}

	absolute, err := filepath.Abs(expandHome(value))
	if err != nil {
		return "", fmt.Errorf("working directory: %w", err)
	}

	return absolute, nil
}

func expandHome(value string) string {
	if value != "~" && !strings.HasPrefix(value, "~/") {
		return value
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return value
	}

	return filepath.Join(homeDir, strings.TrimPrefix(value, "~"))
}

func loadWorkspace(dir string) (*Workspace, error) {
	absolute, err := resolveWorkDir(dir)
	if err != nil {
		return nil, err
	}

	workspace := &Workspace{
		Dir:        absolute,
		ConfigPath: filepath.Join(absolute, configFileName),
	}

	data, err := os.ReadFile(workspace.ConfigPath)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("config file not found: %v (run `next-index init`)", workspace.ConfigPath)
	}

	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	cfg := defaultConfig()

	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config file %v: %w", workspace.ConfigPath, err)
	}

	cfg.normalize()
	workspace.Config = cfg

	return workspace, nil
}

func (workspace *Workspace) AssetsDir() string {
	return filepath.Join(workspace.Dir, "web")
}

func (workspace *Workspace) RuntimeConfig() (Config, error) {
	cfg := workspace.Config
	cfg.Root = resolvePath(workspace.Dir, cfg.Root)
	cfg.TLSCert = resolvePath(workspace.Dir, cfg.TLSCert)
	cfg.TLSKey = resolvePath(workspace.Dir, cfg.TLSKey)

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (workspace *Workspace) Save() error {
	return writeConfigFile(workspace.ConfigPath, workspace.Config)
}

func resolvePath(workDir string, value string) string {
	if value == "" {
		return ""
	}

	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}

	return filepath.Join(workDir, value)
}

func (config Config) validate() error {
	info, err := os.Stat(config.Root)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("root is not a directory: %v", config.Root)
	}

	if config.Password == "" {
		return fmt.Errorf("no password is set: run `next-index passwd` to choose one")
	}

	if config.EnableTLS {
		if config.TLSCert == "" || config.TLSKey == "" {
			return fmt.Errorf("tls is enabled but the certificate or key is missing from the config")
		}

		if _, err := os.Stat(config.TLSCert); err != nil {
			return fmt.Errorf("tls certificate: %w", err)
		}

		if _, err := os.Stat(config.TLSKey); err != nil {
			return fmt.Errorf("tls key: %w", err)
		}
	}

	return nil
}

func (config *Config) normalize() {
	if config.Root == "" {
		config.Root = defaultRoot
	}

	if config.Addr == "" {
		config.Addr = defaultAddr
	}

	if config.Port <= 0 || config.Port > 65535 {
		config.Port = defaultPort
	}

	if config.Username == "" {
		config.Username = defaultUsername
	}

	if config.Title == "" {
		config.Title = defaultTitle
	}

	if config.MaxUploadMB < 0 {
		config.MaxUploadMB = 0
	}

	if config.MaxUploadMB > 1<<20 {
		config.MaxUploadMB = 1 << 20
	}
}

func writeConfigFile(targetPath string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}

	data = append(data, '\n')

	dir := filepath.Dir(targetPath)

	temp, err := os.CreateTemp(dir, ".next_index-*.tmp")
	if err != nil {
		return fmt.Errorf("create config temp file: %w", err)
	}

	tempPath := temp.Name()

	cleanup := func() {
		temp.Close()
		os.Remove(tempPath)
	}

	if err := temp.Chmod(0600); err != nil {
		cleanup()
		return fmt.Errorf("change config permissions: %w", err)
	}

	if _, err := temp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write config file: %w", err)
	}

	if err := temp.Close(); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("close config file: %w", err)
	}

	if err := os.Rename(tempPath, targetPath); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("save config file: %w", err)
	}

	return nil
}

func setPassword(workspace *Workspace) error {
	password, err := readPassword("new password: ")
	if err != nil {
		return err
	}

	if password == "" {
		return fmt.Errorf("the password cannot be empty")
	}

	again, err := readPassword("repeat password: ")
	if err != nil {
		return err
	}

	if password != again {
		return fmt.Errorf("the passwords do not match")
	}

	if len(password) < 8 {
		record.Warn("this password is shorter than 8 characters")
	}

	workspace.Config.Password = hashPassword(password)

	if err := workspace.Save(); err != nil {
		return err
	}

	fmt.Println("password updated")

	return nil
}

func readPassword(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())

	state, stateErr := term.GetState(fd)

	interrupt := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(interrupt, os.Interrupt)

	go func() {
		select {
		case <-interrupt:
			if stateErr == nil {
				_ = term.Restore(fd, state)
			}
			os.Exit(1)
		case <-done:
		}
	}()

	fmt.Fprint(os.Stderr, prompt)

	raw, err := term.ReadPassword(fd)

	fmt.Fprintln(os.Stderr)

	close(done)
	signal.Stop(interrupt)

	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}

	return string(raw), nil
}

package main

import (
	"net"
	"strconv"

	"acovia.net/record"
)

func run(workspace *Workspace, quiet bool) error {
	cfg, err := workspace.RuntimeConfig()
	if err != nil {
		return err
	}

	srv, err := newServer(cfg, cfg.Root, workspace.AssetsDir())
	if err != nil {
		return err
	}

	srv.Quiet = quiet

	scheme := "http"
	if cfg.EnableTLS {
		scheme = "https"
	}

	listenAddress := net.JoinHostPort(cfg.Addr, strconv.Itoa(cfg.Port))

	if cfg.Addr == "" || cfg.Addr == "0.0.0.0" || cfg.Addr == "::" {
		listenAddress = net.JoinHostPort("localhost", strconv.Itoa(cfg.Port))
	}

	record.Info("next-index:", version)
	record.Info("serving:", cfg.Root)
	record.Info("username:", cfg.Username)
	record.Info("listening on:", scheme+"://"+listenAddress)

	if !validPasswordHash(cfg.Password) {
		record.Warn("the stored password hash is not a SHA-256 digest, run `next-index passwd` to set a new password")
	}

	return srv.run()
}

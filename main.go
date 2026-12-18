package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"acovia.net/opt"
	"acovia.net/record"
)

const version = "1.0.5"

type cliOptions struct {
	command string
	args    []string
	dir     string
	force   bool
	quiet   bool
}

func main() {
	opts, err := parseCLI()
	if err != nil {
		record.Error(err)
	}

	if err := dispatch(opts); err != nil {
		record.Error(err)
	}
}

func parseCLI() (cliOptions, error) {
	var opts cliOptions

	opt.StringVar(&opts.dir, "d", "dir", "")
	opt.BoolSwitch(&opts.force, "", "force")

	opt.BoolSwitch(&opts.quiet, "q", "quiet")
	opt.BoolSwitch(&record.EnableColor, "c", "color")
	opt.BoolSwitch(&record.EnableTimestamp, "t", "time")

	opt.BoolFunc("h", "help", func() {
		record.Print(helpText)
		os.Exit(0)
	})

	opt.BoolFunc("v", "version", func() {
		record.Println("next-index", version)
		os.Exit(0)
	})

	if err := opt.Parse(); err != nil {
		return opts, err
	}

	args := opt.Args()

	if len(args) == 0 {
		opts.command = "run"
		return opts, nil
	}

	opts.command = args[0]
	opts.args = args[1:]

	switch opts.command {
	case "run", "init", "passwd", "about", "help":
		return opts, nil
	}

	return opts, fmt.Errorf("unknown command: %v, run `next-index help` for usage", opts.command)
}

func dispatch(opts cliOptions) error {
	switch opts.command {
	case "run", "passwd":
		workspace, err := loadWorkspace(opts.dir)
		if err != nil {
			return err
		}

		if opts.command == "run" {
			return run(workspace, opts.quiet)
		}

		return setPassword(workspace)

	case "init":
		target := opts.dir
		if len(opts.args) > 0 {
			target = opts.args[0]
		}

		return initWorkdir(target, opts.force)

	case "about":
		dir, err := resolveWorkDir(opts.dir)
		if err != nil {
			return err
		}

		return about(filepath.Join(dir, configFileName))

	case "help":
		return help()
	}

	return fmt.Errorf("unknown command: %v", opts.command)
}

func about(configPath string) error {
	record.Println("NEXT_INDEX", version)
	record.Println("a small, plain web file server with uploads and file management")
	record.Println("github link: https://github.com/fovlin/next-index")
	record.Println("license: GNU General Public License v3")
	record.Println()
	record.Println("built with", runtime.Version(), "·", runtime.GOOS+"/"+runtime.GOARCH)
	record.Println("config file:", configPath)

	return nil
}

func help() error {
	record.Print(helpText)

	return nil
}

const helpText = `NEXT_INDEX — a small, plain web file server

usage:
  next-index [command] [options]

commands:
  run        serve the working directory over http (default)
  init       create a working directory with config and editable assets
  passwd     set the web password in the working directory config
  about      print build information
  help       print this message

options:
  -d, --dir <dir>        working directory (default: current directory)
      --force            overwrite generated theme files on init
  -q, --quiet            do not log every request
  -c, --color            colored log output
  -t, --time             timestamp every log line
      --version          print the version
  -h, --help             print this message

examples:
  next-index init mysite
  next-index --dir mysite passwd
  next-index --dir mysite run
  next-index

working directory:
  .next_index.json stores the root, address, port, credentials, limits and
  encrypted_folders. Relative paths resolve against the working directory.
  init also creates public/ for served files and web/theme.css + web/favicon.svg
  for theme overrides. Extra files in web/ (for example background images) are
  served under /@next-index/assets/.

config:
  password is stored as a SHA-256 hash; set it with "next-index passwd".
  encrypted_folders is an array of paths under root that always require sign-in.
  missing fields are filled with defaults on load.

browsing is public except for encrypted_folders; the username and password are
required to upload files or to rename, create and delete them.
`

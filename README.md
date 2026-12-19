# NEXT_INDEX

> The front-end page of this project is maintained by AI, and the back-end is maintained by myself.

A small, plain, public web file index server. Point it at a directory and browse
it in a browser.

Two ways to use it:

- **Public browsing**: anyone who opens the address can walk the folders and
  download files, except paths listed in `encrypted_folders`.
- **Sign in to manage**: upload, create a folder, rename, move, copy and delete
  need the username and password.

## Quick start

```bash
next-index init mysite
cd mysite
next-index passwd
next-index
```

`init` creates a working directory:

```text
mysite/
  config.json           # config
  public/               # served files (root)
  web/
    theme.css           # CSS variables only
    favicon.svg
```

`init` keeps existing files by default; pass `--force` to overwrite the
generated `web/theme.css` and `web/favicon.svg`. The config file is never
overwritten by `init`.

## Features

- Breadcrumbs, sorting, a list view, and a light and dark theme that follows
  the system until you pick one.
- Theme variables in `web/theme.css` and a custom `web/favicon.svg`; extra files
  in `web/` (for example background images) are served under
  `/@next-index/assets/`.
- Password-protected folders: `encrypted_folders` lists paths under `root` whose
  contents always require sign-in, even when `force_login` is `false`.
- Multi-file and whole-folder uploads with per-file progress, optional overwrite
  and automatic `name-1.ext` renaming.
- Download a file, or a whole folder as a zip, from the row menu, the toolbar
  or the details dialog; folder archives need a signed-in visitor.
- Path traversal is refused, and active content is served as an attachment
  instead of running in the page. Symlinks are followed only when their real
  target stays inside the root.
- Optional TLS and an upload size limit.

## Options

```
next-index [command] [options]
```

| Command | Description |
| --- | --- |
| `run` | serve the working directory (default command) |
| `init [dir]` | create a working directory with config and editable assets |
| `passwd` | set a new password: asked twice, never echoed |
| `about` | build information |
| `help` | usage text |

| Option | Description |
| --- | --- |
| `-d, --dir <dir>` | working directory (default: current directory) |
| `--force` | overwrite generated theme files on `init` |
| `-q, --quiet` | do not log every request |
| `-c, --color` | colored log output |
| `-t, --time` | timestamp every log line |

Keys to press: `u` uploads, `n` creates a folder, `Esc` closes a dialog.

## Config

`config.json` inside the working directory, written with `0600` because it
holds the password hash. Relative paths resolve against the working directory.

| Field | Description |
| --- | --- |
| `root` | directory served by the server (default `public`) |
| `addr`, `port` | listen address and port |
| `title` | site title in the header and page title |
| `username`, `password` | credentials, password stored as a SHA-256 hex hash |
| `enable_tls`, `tls_cert`, `tls_key` | enable HTTPS with a certificate and key path |
| `max_upload_mb` | maximum upload size in MiB (default `1024`), `0` means no limit |
| `force_login` | require sign-in for the whole site |
| `encrypted_folders` | array of paths under `root` that always require sign-in |
| `allow_origin` | exact Origin allowed for cross-origin API calls |

Missing fields are filled with the defaults on load.

## Theme

`web/theme.css` only contains CSS variables under `:root`. The layout and
component CSS stay embedded in the binary. Put extra images or fonts in `web/`
and reference them with relative URLs, for example:

```css
:root {
	--bg: url("./bg.jpg") center / cover no-repeat;
	--topbar-bg: light-dark(rgba(255, 255, 255, 0.86), rgba(15, 15, 15, 0.86));
	--control-bg: light-dark(rgba(239, 239, 239, 0.92), rgba(31, 31, 31, 0.92));
}
```

## HTTP API

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| `GET` | `/` and `/<path>` | public* | directory page or file download |
| `GET` | `/@next-index/api/list?dir=/dir/` | public* | directory entries as JSON |
| `GET` | `/@next-index/api/session` | public | login state |
| `POST` | `/@next-index/api/login` | public | `{"username":…,"password":…}`, sets the session cookie |
| `POST` | `/@next-index/api/logout` | session | clears the session |
| `POST` | `/@next-index/api/upload?dir=/dir/` | write | multipart field `file`, optional `overwrite=1` |
| `POST` | `/@next-index/api/mkdir` | write | `{"dir":"/dir/","name":"new folder"}` |
| `POST` | `/@next-index/api/rename` | write | `{"dir":"/dir/","from":"a.txt","to":"b.txt"}` |
| `POST` | `/@next-index/api/move` | write | `{"from":"/dir/","to":"/other/","names":["a.txt"]}` |
| `POST` | `/@next-index/api/copy` | write | same body as `move` |
| `POST` | `/@next-index/api/delete` | write | `{"dir":"/dir/","names":["a.txt","folder"]}` |

\* Sign-in is required when `force_login` is enabled or the path is inside
`encrypted_folders`.

Write endpoints accept the `next_index_session` cookie or HTTP Basic auth:

```bash
curl -u admin:password -F "file=@photo.jpg" \
  "http://localhost:8080/@next-index/api/upload?dir=/photos/"
```

A request that would overwrite an existing name answers `409`; `403` means the
path is outside the root or the caller is not signed in, and `400` means the name
or the body is invalid.

## Build

```bash
git clone https://github.com/fovlin/next-index
cd next-index
go build .
```

`./build.sh` cross-compiles the release targets.

## Note

Reads are public by default; writes are not. There are no user accounts beyond
the single stored pair, so put it behind a reverse proxy or a VPN before exposing
it to the internet.

## License

GNU General Public License v3. See [LICENSE](LICENSE).

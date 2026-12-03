# s3s

`s3s` is a Linux command-line tool for sharing files through an S3-compatible
bucket. It uploads a file, prints a public link, copies the link to the
clipboard, shows upload progress, lists the shared folder, and deletes files
only after confirmation.

The application is a single Go executable installed at `~/.local/bin/s3s`.
Credentials are stored in the Linux Secret Service (GNOME Keyring), not in a
plaintext configuration file.

Current release: **1.0.0**.

## Features

- Interactive `s3s setup` wizard for all S3 settings.
- Non-interactive import from a local `.env` file during installation.
- Upload progress on stderr and the public URL on stdout.
- Clipboard support through `wl-copy`, `xclip`, or `xsel`.
- Listing with file numbers, sizes, modification times, and totals.
- Retrieving the public link of an already uploaded file by number or name.
- Deletion by number or exact name with an explicit confirmation prompt.
- Short aliases (`up`, `ls`, `rm`, `v`, `h`) and a bare-file upload shortcut.
- Automatic creation of the shared folder marker when the prefix is empty.
- One-file installation and a matching uninstaller.
- No shell profile changes, system services, or root access.

## Requirements

- Linux with a working Secret Service implementation. GNOME Keyring is
  supported and is present on ALT Workstation/GNOME by default.
- A D-Bus user session (`DBUS_SESSION_BUS_ADDRESS` must be set).
- Go 1.24 or newer to build from source.
- Optional: `wl-copy` (Wayland), `xclip` (X11/XWayland), or `xsel` for
  clipboard support. The link is still printed if no clipboard tool exists.
- An S3-compatible endpoint and a bucket that allows public reads for shared
  links.

Tested on ALT Workstation 11.2 with Go 1.27 and GNOME Keyring.

## Build

```sh
make build
./bin/s3s version
```

`make build` produces a static binary by default (`CGO_ENABLED=0`).

## Installation

From the project directory:

```sh
./bin/s3s install --from-env .env
```

This command:

1. Reads and validates the `.env` file.
2. Stores all settings in Secret Service.
3. Copies the executable to `~/.local/bin/s3s`.
4. Prints a PATH hint if needed.

To install without an env file and enter settings interactively:

```sh
./bin/s3s install
```

If no credentials exist, `install` runs the same wizard as `s3s setup`. If an
existing configuration is replaced by `--from-env`, the command warns and asks
for confirmation first.

The `.env` file is only an import source. It is not copied, and the installed
program never reads it. After a successful import you may delete or protect the
file.

### PATH

If `s3s` is not found after installation, add `~/.local/bin` to `PATH` in your
shell profile. The installer does not modify shell startup files.

## Setup wizard

```sh
s3s setup
```

The wizard collects:

| Variable | Meaning |
| --- | --- |
| `S3_URL` | S3 endpoint, for example `https://s3.example.com` |
| `S3_BUCKET` | Bucket name |
| `S3_ACCESS_KEY` | Access key ID |
| `S3_SECRET_ACCESS_KEY` | Secret access key |
| `S3_REGION` | Bucket region |
| `S3_SHARE_FOLDER` | Folder prefix, default `s3s-share` |

The secret access key is read without terminal echo. The final summary masks
both credentials.

If a configuration already exists, `setup` warns **before the first prompt**
that the existing credentials will be replaced. Declining, pressing Ctrl+C, or
ending input leaves the old credentials untouched. The replacement is written
only after validation and a final confirmation, so cancelling is safe.

## Usage

### Command aliases

| Shortcut | Full command |
| --- | --- |
| `s3s <file>` | `s3s upload <file>` |
| `s3s up <file>` | `s3s upload <file>` |
| `s3s ls` | `s3s list` |
| `s3s rm` | `s3s delete` |
| `s3s ln` | `s3s link` |
| `s3s v` | `s3s version` |
| `s3s h` | `s3s help` |

A bare path is treated as an upload only when the path exists and does not
match a command name. Commands always take precedence, so a file literally
named `list` must be uploaded as `s3s up list`.

### Upload a file

```sh
s3s upload ~/Pictures/photo.jpg
# or simply
s3s ~/Pictures/photo.jpg
# or
s3s up ~/Pictures/photo.jpg
```

Example output:

```text
Uploading 100%  2.4 MiB / 2.4 MiB
https://s3.example.com/bucket/s3s-share/photo.jpg
```

The URL is printed to stdout and copied to the clipboard when a supported tool
is available. A clipboard failure only prints a warning.

Files are stored as `<S3_SHARE_FOLDER>/<basename>`. If an object with that name
already exists, upload fails instead of overwriting it. Use `--overwrite` only
when replacement is intentional:

```sh
s3s upload --overwrite ~/Documents/report.pdf
```

### List shared files

```sh
s3s list
# or
s3s ls
```

Example:

```text
  #  NAME        SIZE  MODIFIED
  1  photo.jpg  2.4 MiB  2026-12-03 14:00
  2  notes.txt  120 B    2026-12-03 14:05

Total: 2 files, 2.4 MiB
```

The folder marker itself is never shown.

### Get a link again

If the link was lost, resolve it again from the current share folder:

```sh
s3s link
# or
s3s ln
```

`link` prints the numbered list, asks for a number or exact name, then prints
the public URL and copies it to the clipboard again.

For direct selection:

```sh
s3s link 2
s3s link photo.jpg
s3s ln photo.jpg
```

The table is not printed when a number or name is supplied, so the command can
be used safely in a script:

```sh
url=$(s3s link 2)
```

### Delete a file

Interactive selection:

```sh
s3s delete
# or
s3s rm
```

`delete` prints the numbered list, asks for a number or exact name, and then
asks for confirmation. An empty answer cancels. To select directly:

```sh
s3s delete 2
s3s rm 2
s3s delete notes.txt
```

For scripts, `--yes` provides explicit non-interactive confirmation:

```sh
s3s delete --yes notes.txt
s3s rm --yes notes.txt
```

`--yes` does not bypass selection; with no argument the tool still asks which
file to delete.

### Inspect configuration

```sh
s3s config show
s3s config check
```

`config show` prints non-secret settings and masks the access key. It never
prints the secret key.

### Uninstall

```sh
s3s uninstall
```

The command asks for confirmation, removes `~/.local/bin/s3s`, and deletes the
stored S3 credentials. Use `--yes` for non-interactive removal. It refuses to
remove directories or symbolic links and leaves unrelated keyring entries and
files untouched.

## Security model

- All six settings are stored as one JSON entry in Secret Service:
  - service: `s3s`
  - item: `default`
- There is no plaintext config fallback.
- The installed program reads credentials only from Secret Service.
- The secret is never printed by `config show`, `setup`, upload progress, or
  error messages.
- Secrets are not accepted as command-line flags, so they do not appear in the
  process list or shell history.
- The `.env` file is read only by `install --from-env`. Keep it out of version
  control; the project `.gitignore` excludes it.

If Secret Service is unavailable or locked, commands fail with an explanatory
error rather than writing credentials to disk.

## S3 behavior

- Path-style addressing is used: `<S3_URL>/<bucket>/<key>`.
- The shared folder is a key prefix, not a real directory. If the prefix is
  empty, `s3s` creates a zero-byte `<folder>/` marker.
- The public link is built from `S3_URL`, the bucket, and the object key. The
  bucket must allow public reads; `s3s` does not set ACLs because many
  S3-compatible providers reject ACL headers.
- Lists follow S3 pagination and are sorted by name for stable numbering.
- Deletion operates on a key selected from the current listing; arbitrary keys
  cannot be supplied through the UI.

## Testing

Run the fast suite:

```sh
make check
make test-race
```

The real-bucket test is skipped by default. It reads `.env`, creates a unique
temporary prefix, and cleans up every object it creates:

```sh
S3S_E2E=1 go test ./internal/s3 -run TestE2E -v
```

`S3S_E2E_ENV_FILE` can point to a different env file. Never run the E2E test with
`S3_SHARE_FOLDER` pointing at production data; the test always overrides the
folder with a unique prefix.

## Troubleshooting

- **`configuration store is not available` / Secret Service errors**:
  make sure a D-Bus session is running and the keyring is unlocked. On GNOME,
  log in to the desktop session and unlock the login keyring.
- **`s3s: command not found`**: add `~/.local/bin` to `PATH` and start a new
  shell.
- **Clipboard warning**: install `wl-copy`, `xclip`, or `xsel`. The upload and
  printed link still work.
- **Public link returns 403/404**: check the bucket's public-read policy and the
  endpoint's path-style URL format.
- **Wrong credentials after changing them**: run `s3s setup`, confirm the
  replacement warning, and enter the new values.

## License

Released under the MIT License. See [LICENSE](LICENSE).

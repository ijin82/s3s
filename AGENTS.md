# AGENTS.md

## Project

`s3s` is a Linux command-line tool for sharing files through an S3-compatible
bucket. It uploads a file, prints a public link, copies that link to the
clipboard, shows upload progress, lists the shared folder, and deletes objects
after explicit confirmation.

The tool is written in Go and is distributed as a single executable installed
at `~/.local/bin/s3s`. The same executable provides `install` and `uninstall`
commands.

## Non-negotiable rules

1. **All project artifacts are in English.** Source code, identifiers,
   comments, tests, commits, README, CLI help, and error messages must be
   written in English. Conversation with the user may be in Russian.
2. **Every stage has automated tests.** A stage is not complete until its new
   behavior is covered by tests and the full test suite passes. Do not defer
   tests to a later stage.
3. **Every feature is committed separately.** One logical feature per commit.
   Tests for the feature belong in the same commit. Do not mix unrelated
   refactoring, formatting, or documentation changes into a feature commit.
   Every commit must build and pass `go test ./...`.
4. **Never commit credentials.** `.env` is local-only and git-ignored. Never
   print, log, paste into an issue, or include real S3 credentials in code,
   tests, fixtures, documentation, or commit messages.
5. **Runtime credentials come from the OS secret store.** The Linux Secret
   Service (GNOME Keyring) is the only production credential source. `.env` is
   read once by `s3s install --from-env .env` and is never copied or read at
   runtime. Do not add a plaintext credential file as a fallback.
6. **Keep the installed footprint minimal.** The installed application is one
   executable in `~/.local/bin`. The installer must not edit shell profiles,
   install services, or create files outside `~/.local/bin` and the secret
   store. The uninstaller must remove only the managed executable and the
   managed secret-store entry.

## Target user interface

```text
s3s upload <file> [--overwrite]
s3s list
s3s delete [<number>|<name>] [--yes]
s3s install [--from-env <path>]
s3s uninstall [--yes]
s3s config show
s3s config check
s3s version
```

Behavior:

- `upload` sends `<file>` to `<S3_SHARE_FOLDER>/<basename>`, ensures the folder
  exists, prints progress on stderr, prints the public URL on stdout, and tries
  to copy the URL to the clipboard. Clipboard failure is a warning, not an
  upload failure.
- `list` shows the number, name, size, and modification time of every object in
  the shared folder, plus the file count and total size. It never lists the
  folder marker or object metadata.
- `delete` without an argument shows the numbered list and asks for a number or
  name. It always asks for confirmation before deleting unless `--yes` was
  passed explicitly. An empty answer cancels.
- `install` validates credentials, stores them in Secret Service, and copies the
  current executable to `~/.local/bin/s3s` atomically. It prints a PATH hint and
  never modifies shell startup files.
- `uninstall` asks for confirmation, removes `~/.local/bin/s3s` and the
  `s3s` Secret Service entry, and leaves unrelated keyring entries untouched.
- `config show` may print non-secret settings and must mask the access key and
  never print the secret key.

## Architecture

Use a small standard-library-first design with explicit dependency injection so
that command behavior is testable without network access, a real keyring, or a
real clipboard.

```text
cmd/s3s/                 main package; calls internal/cli.Run and sets exit code
internal/cli/            argument parsing and command dispatch
internal/app/            use cases: upload, list, delete, install, uninstall
internal/config/         config model, .env import, validation, URL building
internal/secrets/        Secret Service abstraction (zalando/go-keyring)
internal/s3/             S3 client wrapper (AWS SDK for Go v2)
internal/clipboard/      wl-copy/xclip/xsel adapter
internal/progress/       upload progress renderer
internal/ui/             prompts, tables, human-readable sizes
```

Core interfaces (names may change, responsibilities must not):

```go
type ConfigStore interface {
    Load(ctx context.Context) (config.Config, error)
    Save(ctx context.Context, cfg config.Config) error
    Delete(ctx context.Context) error
}

type Storage interface {
    EnsureFolder(ctx context.Context, folder string) error
    Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
    List(ctx context.Context, folder string) ([]Object, error)
    Delete(ctx context.Context, key string) error
}
```

Production wiring lives in `cmd/s3s` or a single composition-root function.
Application code receives interfaces and `io.Reader`/`io.Writer` values; it
must not construct AWS clients, keyrings, or clipboard processes directly.

## Configuration and secrets

The six installed settings are:

| Setting | Purpose |
| --- | --- |
| `S3_URL` | S3 endpoint, for example `https://s3.example.com` |
| `S3_BUCKET` | Bucket name |
| `S3_ACCESS_KEY` | Access key ID |
| `S3_SECRET_ACCESS_KEY` | Secret access key |
| `S3_REGION` | Bucket region |
| `S3_SHARE_FOLDER` | Folder/prefix for shared files |

Defaults and validation:

- `S3_SHARE_FOLDER` defaults to `s3s-share` when empty.
- The folder is normalized to a single prefix without leading or trailing
  slashes. Reject empty segments, `.`, `..`, control characters, and absolute
  paths.
- Endpoint must be an absolute `http` or `https` URL.
- Bucket, region, access key, and secret key are required.
- S3 requests use path-style addressing (`endpoint/bucket/key`) because the
  supported providers and endpoint format are path-style.
- The public link is `S3_URL` + `/` + bucket + `/` + percent-encoded object
  path. The bucket must allow public reads; do not add ACL headers that many
  S3-compatible providers reject.

Secret storage:

- Library: `github.com/zalando/go-keyring`.
- Service name: `s3s`.
- Item name: `default`.
- Payload: JSON containing all six settings. There is no plaintext config file.
- Tests must use an injected in-memory `ConfigStore` or `keyring.MockInit()`.
  Tests must never call the real user keyring.
- Missing keyring, locked keyring, and D-Bus errors must produce actionable
  English errors and a non-zero exit code.

Environment handling:

- The `.env` parser supports `KEY=value`, blank lines, `#` comments, optional
  matching single or double quotes, and whitespace around keys. It must not
  execute shell expansions.
- Only `install --from-env` imports `.env`.
- Unit and integration tests may read `.env` only from an explicitly guarded
  end-to-end test. They must not print values.
- Do not add production environment-variable overrides for credentials. The
  installed program reads credentials from Secret Service only.

## S3 behavior

- Use AWS SDK for Go v2 with static credentials from the loaded config, a
  request timeout, and a configurable base endpoint.
- S3 has no real directories. "Ensure folder" means: list the prefix with
  `MaxKeys=1`; if there are no objects, create the zero-byte marker object whose
  key is `<folder>/`. Exclude that marker from listings and counts.
- `upload` writes `<folder>/<basename>`. If the object already exists, fail with
  a clear message unless `--overwrite` is given. Never silently overwrite a
  shared file.
- Use the S3 multipart uploader for large files and ensure progress reflects
  bytes read. The progress renderer writes to stderr only; the URL and
  machine-readable output go to stdout.
- `list` must follow pagination and return objects sorted by name for stable
  numbering. It must not include folder markers.
- `delete` must require the exact object key derived from the selected item.
  Reject names containing path traversal segments and never allow deleting
  outside `S3_SHARE_FOLDER`.
- Delays and retries belong to the AWS SDK defaults unless a test proves a
  project-specific policy is needed.

## Clipboard

Prefer a native tool in this order: `wl-copy` (Wayland), `xclip -selection
clipboard`, `xsel --clipboard --input`. Write the URL to stdin. If no tool is
available or the command fails, keep the command successful and print:
`warning: could not copy the link to the clipboard`.
The clipboard adapter must accept an injected command runner so tests do not
spawn real processes.

## Installer and uninstaller

- Target path: `$HOME/.local/bin/s3s`, mode `0755`. Resolve the home directory
  through `os.UserHomeDir` and allow tests to override it.
- Copy to a temporary file in the same directory, fsync/close it, then rename
  over the target. Never write a partial executable to the final path.
- If the currently running executable is already the target file, skip copying
  and only update credentials.
- Validate and save credentials before or after the copy, but leave no partial
  state: if one step fails, roll back the other.
- `install` must not require root. Do not use `sudo`, system directories, or a
  package manager.
- `uninstall` asks `Remove ~/.local/bin/s3s and stored S3 credentials? [y/N]`.
  `--yes` is the explicit non-interactive confirmation. Refuse to remove a path
  that does not look like the managed file, and never delete a directory.
- Both commands must be idempotent: installing twice succeeds, uninstalling an
  absent installation reports that there was nothing to remove.

## Testing strategy

Required quality gates for every stage:

```sh
gofmt -l .            # must print nothing
go vet ./...
go test ./...
go test -race ./...
```

Test rules:

- No unit test may require network, a real keyring, a real clipboard, or the
  user's home directory.
- Use `t.TempDir()` and `t.Setenv("HOME", ...)` for filesystem tests.
- Use table-driven tests for parsing, validation, selection, and formatting.
- Use `httptest.Server` with a minimal S3 XML handler to test the SDK adapter,
  and fakes for application use cases.
- Test stdout/stderr separation explicitly. Errors and progress go to stderr;
  links and tabular data go to stdout.
- Test cancellation and timeout paths where the code accepts a context.
- Test that secrets never appear in `config show`, errors, logs, or progress.
- Aim for at least 80% statement coverage in changed packages. Do not game
  coverage with trivial tests.
- Run an opt-in end-to-end test only when `S3S_E2E=1`. It reads `.env`, uses a
  unique test prefix, and cleans up all objects it creates. Never run it against
  the user's shared folder by default.

## Commits and workflow

- Conventional Commit prefixes: `feat`, `fix`, `test`, `docs`, `refactor`,
  `chore`.
- Format: `feat(upload): add progress rendering and clipboard copy`.
- One feature per commit. Keep refactors separate unless they are required to
  make the feature possible, and state why in the body.
- Run the quality gates before every commit.
- Never commit `.env`, binaries, coverage output, editor files, or secrets.
- Do not rewrite published history or force-push without explicit permission.
- Update README and CLI `--help` in the same commit when user-visible behavior
  changes, unless a dedicated documentation pass is the committed feature.

## Roadmap

Each stage ends with a green quality gate, its own tests, and one or more
feature-scoped commits. Stages are sequential unless explicitly marked
independent.

### Stage 0 — Repository and CLI skeleton

Scope:

- Initialize the Go module and the directory layout above.
- Add `.gitignore`, `Makefile` targets (`build`, `test`, `vet`, `fmt`), and a
  minimal `main` that dispatches commands and sets exit codes.
- Implement `s3s version` and unknown-command handling.
- Do not add S3, keyring, or clipboard code yet.

Tests:

- `s3s version` writes the version to stdout and exits 0.
- Unknown commands write a diagnostic to stderr and exit non-zero.
- `gofmt`, `go vet`, and `go test ./...` pass.

Commit: `feat(cli): add command skeleton and version output`.

### Stage 1 — Configuration and Secret Service storage

Scope:

- Config model, defaults, validation, and folder normalization.
- `.env` parser and importer.
- `ConfigStore` backed by Secret Service with save/load/delete.
- `config show` with masking and `config check`.
- Clear errors for unavailable/unlocked keyring.

Tests:

- Table-driven validation and `.env` parsing (quotes, comments, CRLF, invalid
  lines, missing required keys, secret values never echoed).
- In-memory store round-trip and delete.
- Keyring adapter tests using `keyring.MockInit()`.
- `config show` masks the access key and contains no secret key bytes.
- Folder default `s3s-share` and normalization/rejection cases.

Commit: `feat(config): store S3 settings in Secret Service`.

### Stage 2 — S3 storage core

Scope:

- AWS SDK client with base endpoint, static credentials, region, path-style
  addressing, and timeouts.
- Ensure-folder marker creation.
- Upload, paginated list, and delete operations.
- Public-link builder with correct percent encoding.

Tests:

- httptest S3 handler verifies path-style URLs, auth header presence, marker
  creation, pagination, and delete key.
- Link builder tests for spaces, Cyrillic names, `#`, `?`, and nested prefixes.
- Ensure-folder skips marker creation when the prefix is non-empty.
- List excludes folder markers and sorts deterministically.
- Context cancellation is propagated.

Commit: `feat(s3): add bucket operations and link builder`.

### Stage 3 — Upload command

Scope:

- `upload <file>` with existence/size checks, basename handling, collision guard,
  `--overwrite`, multipart upload, progress on stderr, public link on stdout,
  and clipboard copy with warning fallback.

Tests:

- Fake storage captures key, size, content type, and progress reads.
- Progress renderer renders to stderr, not stdout, and reaches 100%.
- Collision without `--overwrite` fails without writing.
- Clipboard success and failure paths use an injected runner.
- Missing file, directory input, and unreadable file errors.
- Secret values never appear in output.

Commit: `feat(upload): upload files with progress and clipboard link`.

### Stage 4 — List command

Scope:

- `list` table with number, name, human-readable size, modification time, total
  count, and total size. Empty-folder message.

Tests:

- Golden/table tests for formatting and alignment.
- Count/total calculations use only folder objects.
- Empty list and large sizes.
- Storage error produces non-zero exit and stderr diagnostic.

Commit: `feat(list): show shared folder contents and totals`.

### Stage 5 — Interactive delete command

Scope:

- `delete [number|name]`; no argument shows the numbered list and prompts.
- Exact-match selection by number or name, ambiguity handling, cancellation on
  empty input, confirmation prompt, `--yes`, and post-delete summary.

Tests:

- Index and name selection.
- Confirmation `n`, empty, EOF, and `y` paths.
- `--yes` bypasses the prompt but not selection.
- Invalid index, unknown name, traversal attempt, and storage failure.
- Nothing is deleted without confirmation or explicit `--yes`.

Commit: `feat(delete): add confirmed object deletion`.

### Stage 6 — Installer and uninstaller

Scope:

- `install --from-env <path>`: validate config, save secret, copy current binary
  atomically to `$HOME/.local/bin/s3s`, PATH hint, idempotency.
- `uninstall [--yes]`: confirmation, managed-file safety check, secret deletion,
  idempotency.
- Rollback on partial failure.

Tests:

- Install into a temporary HOME with a fake executable and in-memory store.
- Reinstall is idempotent; executable mode is `0755`.
- Failed secret save rolls back the copied binary and vice versa.
- Uninstall removes only the managed file and config; unrelated files remain.
- Confirmation and `--yes` behavior.
- No shell profile is modified.

Commit: `feat(install): add self-install and uninstall commands`.

### Stage 7 — Documentation and end-to-end hardening

Scope:

- English README: prerequisites (Secret Service, clipboard utility), build,
  install, usage, security model, troubleshooting, and uninstall.
- Opt-in E2E test behind `S3S_E2E=1` using `.env`, a unique prefix, and cleanup.
- Final manual acceptance run against the real endpoint: install, upload, copy
  link, list, delete, uninstall.
- Fix any defects found, each as its own commit.

Tests:

- All quality gates.
- E2E test skipped by default and passing when `S3S_E2E=1`.
- Documentation commands are copy-paste accurate.

Commits:

- `docs: add English user guide and security notes`
- `test(e2e): add opt-in S3 end-to-end coverage`
- Separate `fix(...)` commits for defects found during acceptance.

## Definition of done

The project is done when:

- A new user can build the binary and run `s3s install --from-env .env`.
- Credentials are stored in Secret Service and are absent from disk and process
  arguments.
- `s3s upload`, `s3s list`, and `s3s delete` work against the configured bucket.
- The uploaded link is printed and copied to the clipboard when a clipboard
  tool is available.
- The shared folder is created automatically when missing.
- Deletion always requires explicit confirmation.
- `s3s uninstall` removes the executable and stored credentials.
- All tests, `gofmt`, and `go vet` pass, and every feature has its own commit.

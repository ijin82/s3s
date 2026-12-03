# Development Plan — s3s

Status: planning complete, implementation not started.
Progress: 0 of 9 stages complete.
Last updated: 2026-12-03.

This file is the canonical source of truth for implementation status. Check a
box only when the work is implemented, covered by automated tests, and passes
the full quality gate. Record the commit hash next to completed features when
useful. Keep this file in English, like the rest of the project.

Legend: `[ ]` not done, `[x]` implemented and tested.

## Completed foundation

- [x] Repository initialized.
- [x] Agent rules and quality gates documented in `AGENTS.md`.
- [x] `.env` and build artifacts excluded by `.gitignore`.
- [x] Initial implementation plan recorded in this file.
- [x] Local `.env` inspected for required variable names only; secret values
  were not printed, logged, or committed.

## Stage 0 — Repository and CLI skeleton

Status: not started.

- [ ] Initialize the Go module and the directory layout from `AGENTS.md`.
- [ ] Add `Makefile` targets: `build`, `test`, `test-race`, `vet`, `fmt`.
- [ ] Add `cmd/s3s` and `internal/cli` with explicit exit-code handling.
- [ ] Implement `s3s version` and `s3s help`.
- [ ] Implement unknown-command diagnostics.
- [ ] Ensure stdout is reserved for command output and stderr for diagnostics.

Tests:

- [ ] `version` writes to stdout and exits 0.
- [ ] Unknown command writes to stderr and exits non-zero.
- [ ] `gofmt -l .`, `go vet ./...`, `go test ./...` pass.

Acceptance: binary builds and the CLI contract is testable without S3 or a
keyring.

Commit: `feat(cli): add command skeleton and version output`.

## Stage 1 — Configuration and Secret Service storage

Status: not started.

- [ ] Add the `config.Config` model with the six S3 settings.
- [ ] Implement defaults; `S3_SHARE_FOLDER` defaults to `s3s-share`.
- [ ] Implement folder normalization and rejection cases.
- [ ] Implement endpoint, bucket, region, and required-field validation.
- [ ] Implement the `.env` parser and importer.
- [ ] Implement `ConfigStore` with `Load`, `Save`, and `Delete`.
- [ ] Implement the Secret Service adapter using `zalando/go-keyring`.
- [ ] Implement `s3s config show` with masked access key and no secret output.
- [ ] Implement `s3s config check`.
- [ ] Map missing/locked keyring and D-Bus errors to actionable messages.

Tests:

- [ ] Table-driven `.env` parsing: comments, blank lines, quotes, CRLF,
  whitespace, invalid lines, missing and unknown keys.
- [ ] Validation and normalization cases, including `..`, absolute paths,
  control characters, and a double slash.
- [ ] In-memory store round-trip and delete.
- [ ] Keyring adapter round-trip using `keyring.MockInit()`.
- [ ] `config show` masks the access key and never contains the secret value.
- [ ] Missing, locked, and unavailable keyring error paths.
- [ ] Default folder behavior when the variable is empty.

Acceptance: settings can be persisted and loaded without any plaintext
credential file; `config show` is safe to paste into a chat.

Commit: `feat(config): store S3 settings in Secret Service`.

## Stage 2 — Interactive setup wizard

Status: not started.

- [ ] Implement `s3s setup` for interactive collection of all six settings:
  `S3_URL`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_ACCESS_KEY`,
  `S3_REGION`, `S3_SHARE_FOLDER`.
- [ ] Detect an existing configuration before collecting new values.
- [ ] If a configuration exists, show a warning before the first prompt that
  the existing credentials will be replaced.
- [ ] Require explicit confirmation before collecting replacements; declining,
  EOF, or Ctrl+C leaves the old configuration untouched.
- [ ] Use existing non-secret values as defaults where practical.
- [ ] Show the existing access key only in masked form.
- [ ] Read the secret access key without terminal echo via `golang.org/x/term`.
- [ ] Support an injected line reader and secret reader for tests.
- [ ] Re-prompt invalid input up to a small bounded number of attempts, then
  abort without changing the stored configuration.
- [ ] Show a final summary with masked credentials and ask for confirmation
  before saving.
- [ ] Replace the stored configuration atomically only after successful
  validation and final confirmation.
- [ ] If saving fails, leave the previous configuration intact when possible.
- [ ] Print a short success message and next-step hint.
- [ ] Do not accept secret values through command-line flags.
- [ ] Do not write credentials to `.env`, a config file, logs, or shell history.

Tests:

- [ ] First-time setup collects all required values and saves them.
- [ ] Re-running setup warns before prompting and can be cancelled without
  changes.
- [ ] Empty required values are rejected and re-prompted.
- [ ] Invalid endpoint and folder values are rejected.
- [ ] Empty folder selects the `s3s-share` default.
- [ ] Empty secret with an existing configuration keeps the existing secret,
  but an access-key change requires a new secret.
- [ ] Final summary never contains the secret value and masks the access key.
- [ ] Declining the final confirmation leaves the old configuration unchanged.
- [ ] Save failure is reported and the old configuration remains available.
- [ ] EOF and cancellation paths leave the old configuration unchanged.
- [ ] No secret is passed in process arguments.

Acceptance: a new user can configure the tool entirely interactively; a
returning user is warned before existing credentials are replaced and cannot
lose them by cancelling.

Commit: `feat(setup): add interactive credential setup`.

## Stage 3 — S3 storage core

Status: not started.

- [ ] Add the AWS SDK for Go v2 client wrapper.
- [ ] Configure static credentials, region, base endpoint, path-style access,
  and request timeouts.
- [ ] Implement `EnsureFolder`.
- [ ] Create the zero-byte `<folder>/` marker only when the prefix is empty.
- [ ] Implement upload, including multipart support for large files.
- [ ] Implement paginated list that excludes the folder marker.
- [ ] Implement delete by exact object key.
- [ ] Implement deterministic name sorting for list results.
- [ ] Implement public-link construction with correct percent encoding.

Tests:

- [ ] `httptest.Server` S3 handler verifies path-style URLs and signed auth
  headers.
- [ ] Ensure-folder creates the marker when empty and skips it when non-empty.
- [ ] Upload sends content, size, and content type correctly.
- [ ] List follows pagination and filters markers.
- [ ] Delete targets the exact key.
- [ ] Link encoding covers spaces, Cyrillic, `#`, `?`, `%`, and nested prefixes.
- [ ] Context cancellation is propagated.

Acceptance: the storage layer is independently testable without the real
bucket.

Commit: `feat(s3): add bucket operations and link builder`.

## Stage 4 — Upload command

Status: not started.

- [ ] Implement `s3s upload <file>`.
- [ ] Reject directories, missing files, and unreadable files.
- [ ] Use the base filename as the object name.
- [ ] Ensure the share folder before uploading.
- [ ] Refuse to overwrite an existing object without `--overwrite`.
- [ ] Render progress to stderr only.
- [ ] Print the public link to stdout.
- [ ] Copy the link to the clipboard through the adapter.
- [ ] Treat clipboard failure as a warning, not an upload failure.

Tests:

- [ ] Fake storage captures key, size, content type, and progress reads.
- [ ] Progress reaches 100% and never writes to stdout.
- [ ] Collision without `--overwrite` does not upload.
- [ ] `--overwrite` uploads.
- [ ] Clipboard success and failure paths use an injected runner.
- [ ] File error paths produce non-zero exits and stderr diagnostics.
- [ ] Secrets never appear in output.

Acceptance: upload works end-to-end against a fake and against the real bucket
with the configured credentials.

Commit: `feat(upload): upload files with progress and clipboard link`.

## Stage 5 — List command

Status: not started.

- [ ] Implement `s3s list`.
- [ ] Show number, name, human-readable size, and modification time.
- [ ] Show total file count and total size.
- [ ] Show a clear empty-folder message.
- [ ] Keep numbering stable by sorting names.
- [ ] Never list the folder marker.

Tests:

- [ ] Formatting and alignment table tests.
- [ ] Count and total calculations.
- [ ] Empty list and large sizes.
- [ ] Storage error exits non-zero and writes to stderr.

Acceptance: a user can see what is currently shared and how much space it
uses.

Commit: `feat(list): show shared folder contents and totals`.

## Stage 6 — Interactive delete command

Status: not started.

- [ ] Implement `s3s delete [number|name]`.
- [ ] With no argument, show the numbered list and prompt for a number or name.
- [ ] Support exact name matching and reject ambiguous input.
- [ ] Ask for confirmation before every deletion.
- [ ] Default the confirmation to no.
- [ ] Cancel on an empty answer or EOF.
- [ ] Support `--yes` as explicit non-interactive confirmation.
- [ ] Reject traversal and keys outside the share folder.
- [ ] Print a post-delete summary.

Tests:

- [ ] Selection by index and by name.
- [ ] Confirmation `n`, empty answer, EOF, and `y`.
- [ ] `--yes` bypasses the prompt but not selection.
- [ ] Invalid index, unknown name, and ambiguity handling.
- [ ] Traversal attempt is rejected.
- [ ] Storage failure leaves the object undeleted and exits non-zero.
- [ ] Nothing is deleted without confirmation or explicit `--yes`.

Acceptance: deleting a shared file requires an explicit, informed action.

Commit: `feat(delete): add confirmed object deletion`.

## Stage 7 — Installer and uninstaller

Status: not started.

- [ ] Implement `s3s install [--from-env <path>]`.
- [ ] Implement `s3s uninstall [--yes]`.
- [ ] Resolve the target as `$HOME/.local/bin/s3s`, mode `0755`.
- [ ] Copy the running executable atomically through a temporary file and
  rename.
- [ ] Skip copying when the running executable is already the target.
- [ ] Import `.env` during `install --from-env`.
- [ ] If a configuration already exists, warn and confirm before replacing it,
  matching the setup replacement rules.
- [ ] Print a PATH hint when `~/.local/bin` is not in `PATH`.
- [ ] Do not edit shell profiles or install system services.
- [ ] Roll back a partially completed install on failure.
- [ ] Confirm before uninstall unless `--yes` is given.
- [ ] Remove only the managed executable and the managed keyring entry.
- [ ] Make both commands idempotent.

Tests:

- [ ] Install into a temporary HOME with a fake executable and in-memory store.
- [ ] Reinstall is idempotent and leaves mode `0755`.
- [ ] Secret-save failure rolls back the copied binary.
- [ ] Binary-copy failure restores or preserves the previous configuration.
- [ ] `--from-env` replacement warns before overwriting existing credentials.
- [ ] Uninstall removes only the managed file and keyring item; unrelated files
  remain.
- [ ] Confirmation and `--yes` behavior.
- [ ] No shell profile is modified.

Acceptance: one command installs a working single-file application and one
command removes it without leftovers.

Commit: `feat(install): add self-install and uninstall commands`.

## Stage 8 — Documentation and end-to-end hardening

Status: not started.

- [ ] Write an English README: prerequisites, build, setup, install, upload,
  list, delete, security model, troubleshooting, uninstall.
- [ ] Document the Secret Service and clipboard requirements.
- [ ] Document the credential replacement warning in `setup`.
- [ ] Add an opt-in E2E test behind `S3S_E2E=1`.
- [ ] E2E uses a unique prefix and cleans up every object it creates.
- [ ] Run manual acceptance against the real endpoint.
- [ ] File defects found during acceptance as separate fix commits.

Tests:

- [ ] All quality gates pass.
- [ ] E2E is skipped by default.
- [ ] E2E passes with `S3S_E2E=1`.
- [ ] README commands are copy-paste accurate.

Commits:

- [ ] `docs: add English user guide and security notes`
- [ ] `test(e2e): add opt-in S3 end-to-end coverage`
- [ ] Separate `fix(...)` commits for acceptance defects.

## Definition of done

- [ ] A new user can build the binary and run it.
- [ ] `s3s setup` collects and validates all six settings.
- [ ] Re-running setup warns before replacing credentials and can be cancelled
  safely.
- [ ] `s3s install --from-env .env` stores credentials in Secret Service and
  installs one executable in `~/.local/bin`.
- [ ] Credentials are absent from disk and process arguments.
- [ ] `s3s upload`, `s3s list`, and `s3s delete` work against the configured
  bucket.
- [ ] Upload prints the public link and copies it to the clipboard when a
  clipboard tool is available.
- [ ] The shared folder is created automatically when missing.
- [ ] Deletion always requires explicit confirmation.
- [ ] `s3s uninstall` removes the executable and stored credentials.
- [ ] All tests, `gofmt`, and `go vet` pass.
- [ ] Every feature has its own commit.

## Change log

- 2026-12-03: Initial plan recorded.
- 2026-12-03: Added Stage 2 interactive `setup` and credential replacement
  warning requirements.

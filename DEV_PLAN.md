# Development Plan — s3s

Status: complete.
Progress: 12 of 12 stages complete.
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

Status: complete.

- [x] Initialize the Go module and the directory layout from `AGENTS.md`.
- [x] Add `Makefile` targets: `build`, `test`, `test-race`, `vet`, `fmt`.
- [x] Add `cmd/s3s` and `internal/cli` with explicit exit-code handling.
- [x] Implement `s3s version` and `s3s help`.
- [x] Implement unknown-command diagnostics.
- [x] Ensure stdout is reserved for command output and stderr for diagnostics.

Tests:

- [x] `version` writes to stdout and exits 0.
- [x] Unknown command writes to stderr and exits non-zero.
- [x] `gofmt -l .`, `go vet ./...`, `go test ./...` pass.

Acceptance: binary builds and the CLI contract is testable without S3 or a
keyring.

Commit: `feat(cli): add command skeleton and version output`.

## Stage 1 — Configuration and Secret Service storage

Status: complete.

- [x] Add the `config.Config` model with the six S3 settings.
- [x] Implement defaults; `S3_SHARE_FOLDER` defaults to `s3s-share`.
- [x] Implement folder normalization and rejection cases.
- [x] Implement endpoint, bucket, region, and required-field validation.
- [x] Implement the `.env` parser and importer.
- [x] Implement `ConfigStore` with `Load`, `Save`, and `Delete`.
- [x] Implement the Secret Service adapter using `zalando/go-keyring`.
- [x] Implement `s3s config show` with masked access key and no secret output.
- [x] Implement `s3s config check`.
- [x] Map missing/locked keyring and D-Bus errors to actionable messages.

Tests:

- [x] Table-driven `.env` parsing: comments, blank lines, quotes, CRLF,
  whitespace, invalid lines, missing and unknown keys.
- [x] Validation and normalization cases, including `..`, absolute paths,
  control characters, and a double slash.
- [x] In-memory store round-trip and delete.
- [x] Keyring adapter round-trip using `keyring.MockInit()`.
- [x] `config show` masks the access key and never contains the secret value.
- [x] Missing, locked, and unavailable keyring error paths.
- [x] Default folder behavior when the variable is empty.

Acceptance: settings can be persisted and loaded without any plaintext
credential file; `config show` is safe to paste into a chat.

Commit: `feat(config): store S3 settings in Secret Service`.

## Stage 2 — Interactive setup wizard

Status: complete.

- [x] Implement `s3s setup` for interactive collection of all six settings:
  `S3_URL`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_ACCESS_KEY`,
  `S3_REGION`, `S3_SHARE_FOLDER`.
- [x] Detect an existing configuration before collecting new values.
- [x] If a configuration exists, show a warning before the first prompt that
  the existing credentials will be replaced.
- [x] Require explicit confirmation before collecting replacements; declining,
  EOF, or Ctrl+C leaves the old configuration untouched.
- [x] Use existing non-secret values as defaults where practical.
- [x] Show the existing access key only in masked form.
- [x] Read the secret access key without terminal echo via `golang.org/x/term`.
- [x] Support an injected line reader and secret reader for tests.
- [x] Re-prompt invalid input up to a small bounded number of attempts, then
  abort without changing the stored configuration.
- [x] Show a final summary with masked credentials and ask for confirmation
  before saving.
- [x] Replace the stored configuration atomically only after successful
  validation and final confirmation.
- [x] If saving fails, leave the previous configuration intact when possible.
- [x] Print a short success message and next-step hint.
- [x] Do not accept secret values through command-line flags.
- [x] Do not write credentials to `.env`, a config file, logs, or shell history.

Tests:

- [x] First-time setup collects all required values and saves them.
- [x] Re-running setup warns before prompting and can be cancelled without
  changes.
- [x] Empty required values are rejected and re-prompted.
- [x] Invalid endpoint and folder values are rejected.
- [x] Empty folder selects the `s3s-share` default.
- [x] Empty secret with an existing configuration keeps the existing secret,
  but an access-key change requires a new secret.
- [x] Final summary never contains the secret value and masks the access key.
- [x] Declining the final confirmation leaves the old configuration unchanged.
- [x] Save failure is reported and the old configuration remains available.
- [x] EOF and cancellation paths leave the old configuration unchanged.
- [x] No secret is passed in process arguments.

Acceptance: a new user can configure the tool entirely interactively; a
returning user is warned before existing credentials are replaced and cannot
lose them by cancelling.

Commit: `feat(setup): add interactive credential setup`.

## Stage 3 — S3 storage core

Status: complete.

- [x] Add the AWS SDK for Go v2 client wrapper.
- [x] Configure static credentials, region, base endpoint, path-style access,
  and request timeouts.
- [x] Implement `EnsureFolder`.
- [x] Create the zero-byte `<folder>/` marker only when the prefix is empty.
- [x] Implement upload, including multipart support for large files.
- [x] Implement paginated list that excludes the folder marker.
- [x] Implement delete by exact object key.
- [x] Implement deterministic name sorting for list results.
- [x] Implement public-link construction with correct percent encoding.

Tests:

- [x] `httptest.Server` S3 handler verifies path-style URLs and signed auth
  headers.
- [x] Ensure-folder creates the marker when empty and skips it when non-empty.
- [x] Upload sends content, size, and content type correctly.
- [x] List follows pagination and filters markers.
- [x] Delete targets the exact key.
- [x] Link encoding covers spaces, Cyrillic, `#`, `?`, `%`, and nested prefixes.
- [x] Context cancellation is propagated.

Acceptance: the storage layer is independently testable without the real
bucket.

Commit: `feat(s3): add bucket operations and link builder`.

## Stage 4 — Upload command

Status: complete.

- [x] Implement `s3s upload <file>`.
- [x] Reject directories, missing files, and unreadable files.
- [x] Use the base filename as the object name.
- [x] Ensure the share folder before uploading.
- [x] Refuse to overwrite an existing object without `--overwrite`.
- [x] Render progress to stderr only.
- [x] Print the public link to stdout.
- [x] Copy the link to the clipboard through the adapter.
- [x] Treat clipboard failure as a warning, not an upload failure.

Tests:

- [x] Fake storage captures key, size, content type, and progress reads.
- [x] Progress reaches 100% and never writes to stdout.
- [x] Collision without `--overwrite` does not upload.
- [x] `--overwrite` uploads.
- [x] Clipboard success and failure paths use an injected runner.
- [x] File error paths produce non-zero exits and stderr diagnostics.
- [x] Secrets never appear in output.

Acceptance: upload works end-to-end against a fake and against the real bucket
with the configured credentials.

Commit: `feat(upload): upload files with progress and clipboard link`.

## Stage 5 — List command

Status: complete.

- [x] Implement `s3s list`.
- [x] Show number, name, human-readable size, and modification time.
- [x] Show total file count and total size.
- [x] Show a clear empty-folder message.
- [x] Keep numbering stable by sorting names.
- [x] Never list the folder marker.

Tests:

- [x] Formatting and alignment table tests.
- [x] Count and total calculations.
- [x] Empty list and large sizes.
- [x] Storage error exits non-zero and writes to stderr.

Acceptance: a user can see what is currently shared and how much space it
uses.

Commit: `feat(list): show shared folder contents and totals`.

## Stage 6 — Interactive delete command

Status: complete.

- [x] Implement `s3s delete [number|name]`.
- [x] With no argument, show the numbered list and prompt for a number or name.
- [x] Support exact name matching and reject ambiguous input.
- [x] Ask for confirmation before every deletion.
- [x] Default the confirmation to no.
- [x] Cancel on an empty answer or EOF.
- [x] Support `--yes` as explicit non-interactive confirmation.
- [x] Reject traversal and keys outside the share folder.
- [x] Print a post-delete summary.

Tests:

- [x] Selection by index and by name.
- [x] Confirmation `n`, empty answer, EOF, and `y`.
- [x] `--yes` bypasses the prompt but not selection.
- [x] Invalid index, unknown name, and ambiguity handling.
- [x] Traversal attempt is rejected.
- [x] Storage failure leaves the object undeleted and exits non-zero.
- [x] Nothing is deleted without confirmation or explicit `--yes`.

Acceptance: deleting a shared file requires an explicit, informed action.

Commit: `feat(delete): add confirmed object deletion`.

## Stage 7 — Installer and uninstaller

Status: complete.

- [x] Implement `s3s install [--from-env <path>]`.
- [x] Implement `s3s uninstall [--yes]`.
- [x] Resolve the target as `$HOME/.local/bin/s3s`, mode `0755`.
- [x] Copy the running executable atomically through a temporary file and
  rename.
- [x] Skip copying when the running executable is already the target.
- [x] Import `.env` during `install --from-env`.
- [x] If a configuration already exists, warn and confirm before replacing it,
  matching the setup replacement rules.
- [x] Print a PATH hint when `~/.local/bin` is not in `PATH`.
- [x] Do not edit shell profiles or install system services.
- [x] Roll back a partially completed install on failure.
- [x] Confirm before uninstall unless `--yes` is given.
- [x] Remove only the managed executable and the managed keyring entry.
- [x] Make both commands idempotent.

Tests:

- [x] Install into a temporary HOME with a fake executable and in-memory store.
- [x] Reinstall is idempotent and leaves mode `0755`.
- [x] Secret-save failure leaves no installed binary or partial credentials.
- [x] Binary-copy failure restores or preserves the previous configuration.
- [x] `--from-env` replacement warns before overwriting existing credentials.
- [x] Uninstall removes only the managed file and keyring item; unrelated files
  remain.
- [x] Confirmation and `--yes` behavior.
- [x] No shell profile is modified.

Acceptance: one command installs a working single-file application and one
command removes it without leftovers.

Commit: `feat(install): add self-install and uninstall commands`.

## Stage 8 — Documentation and end-to-end hardening

Status: complete.

- [x] Write an English README: prerequisites, build, setup, install, upload,
  list, delete, security model, troubleshooting, uninstall.
- [x] Document the Secret Service and clipboard requirements.
- [x] Document the credential replacement warning in `setup`.
- [x] Add an opt-in E2E test behind `S3S_E2E=1`.
- [x] E2E uses a unique prefix and cleans up every object it creates.
- [x] Run manual acceptance against the real endpoint.
- [x] File defects found during acceptance as separate fix commits.

Tests:

- [x] All quality gates pass.
- [x] E2E is skipped by default.
- [x] E2E passes with `S3S_E2E=1`.
- [x] README commands are copy-paste accurate.

Commits:

- [x] `docs: add English user guide and security notes`
- [x] `test(e2e): add opt-in S3 end-to-end coverage`
- [x] Separate `fix(...)` commits for acceptance defects:
  `fix(clipboard): avoid waiting for forked clipboard helpers`,
  `fix(progress): avoid duplicate final progress line`.

Acceptance results (2026-12-03):

- `S3S_E2E=1 go test ./internal/s3 -run TestE2E -v` passed against the real
  bucket with a temporary prefix and cleanup.
- Temporary-HOME install, `config show`, upload with progress, public link
  fetch, list, confirmed delete, and uninstall passed.
- Clipboard content was verified through `xclip`.
- The real installation at `~/.local/bin/s3s` was verified with `config check`.
- Clipboard and progress defects found during acceptance were fixed and
  covered by regression tests.

## Stage 9 — Command aliases and bare-file shortcut

Status: complete.

- [x] Add `up` as an alias for `upload`.
- [x] Add `ls` as an alias for `list`.
- [x] Add `rm` as an alias for `delete`.
- [x] Add `v` as an alias for `version`.
- [x] Add `h` as an alias for `help`.
- [x] Treat a bare existing path as `upload`.
- [x] Give command names precedence over bare paths.
- [x] Show aliases and the bare-file shortcut in `s3s help`.
- [x] Keep aliases behaviorally identical to their full commands.

Tests:

- [x] `s3s v` prints the version.
- [x] `s3s h` prints help with all aliases.
- [x] `s3s up <file>` uploads the file.
- [x] `s3s <file>` uploads an existing file.
- [x] A bare directory is routed to upload and rejected as a directory.
- [x] `s3s ls` lists files.
- [x] `s3s rm --yes <number>` deletes the selected file.
- [x] Unknown non-existent commands still fail with usage.
- [x] Full commands continue to work.

Commit: `feat(cli): add command aliases and bare-file upload shortcut`.

## Stage 10 — Public link retrieval

Status: complete.

- [x] Add `s3s link [<number>|<name>]`.
- [x] Add `ln` as an alias for `link`.
- [x] Show the numbered file list and prompt when no selector is supplied.
- [x] Print only the public URL when a selector is supplied.
- [x] Reuse the same number/name selection rules as delete.
- [x] Copy the resolved link to the clipboard.
- [x] Treat clipboard failure as a warning, not a command failure.
- [x] Handle an empty share folder and cancellation without side effects.
- [x] Show `link` and `ln` in help and documentation.

Tests:

- [x] Resolve a link by exact name.
- [x] Resolve a link by number through the interactive prompt.
- [x] Cancel an interactive selection without copying or printing a URL.
- [x] Empty folder message.
- [x] Invalid number and unknown name errors.
- [x] Clipboard failure and missing clipboard adapter warnings.
- [x] Storage, prompter, and configuration error paths.
- [x] CLI direct selection and `ln` alias.
- [x] CLI usage errors.

Commit: `feat(link): retrieve public links for existing files`.

## Stage 11 — Version 1.0.0 release

Status: complete.

- [x] Set the default build version to `1.0.0` in `buildinfo`.
- [x] Set the Makefile default `VERSION` to `1.0.0`.
- [x] Build and install the 1.0.0 binary.
- [x] Verify `s3s version` reports `1.0.0`.
- [x] Run the real-bucket link retrieval acceptance test.
- [x] Create the `v1.0.0` git tag.

Tests:

- [x] The version test asserts `1.0.0`.
- [x] All quality gates pass.
- [x] Installed binary reports `1.0.0`.

Commit: `chore(release): set version 1.0.0`.

## Post-release maintenance

- [x] Add the MIT license and document it in the README.

## Definition of done

- [x] A new user can build the binary and run it.
- [x] `s3s setup` collects and validates all six settings.
- [x] Re-running setup warns before replacing credentials and can be cancelled
  safely.
- [x] `s3s install --from-env .env` stores credentials in Secret Service and
  installs one executable in `~/.local/bin`.
- [x] Credentials are absent from disk and process arguments.
- [x] `s3s upload`, `s3s list`, and `s3s delete` work against the configured
  bucket.
- [x] Upload prints the public link and copies it to the clipboard when a
  clipboard tool is available.
- [x] The shared folder is created automatically when missing.
- [x] Deletion always requires explicit confirmation.
- [x] `s3s uninstall` removes the executable and stored credentials.
- [x] All tests, `gofmt`, and `go vet` pass.
- [x] Every feature has its own commit.
- [x] Short aliases and the bare-file upload shortcut work.
- [x] `s3s link` prints and copies a link for an existing shared file.

## Change log

- 2026-12-03: Initial plan recorded.
- 2026-12-03: Added Stage 2 interactive `setup` and credential replacement
  warning requirements.
- 2026-12-03: Implementation complete; real-bucket acceptance passed; fixed
  clipboard helper hang and duplicate final progress line.
- 2026-12-03: Hardened prompt handling when stdin/stdout are nil.
- 2026-12-03: Added command aliases and the bare-file upload shortcut.
- 2026-12-03: Added public link retrieval for existing files.
- 2026-12-03: Released version 1.0.0.
- 2026-12-03: Added the MIT license.

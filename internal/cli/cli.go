package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"s3s/internal/app"
	"s3s/internal/buildinfo"
	"s3s/internal/config"
	"s3s/internal/s3"
	"s3s/internal/ui"
)

// Deps contains the process dependencies used by the CLI. Tests replace the
// streams with buffers and the execution hooks with fakes.
type Deps struct {
	Stdout         io.Writer
	Stderr         io.Writer
	Stdin          io.Reader
	Store          config.Store
	Prompter       ui.Prompter
	NewStorage     func(config.Config) (s3.Storage, error)
	Clipboard      app.Clipboard
	StderrTTY      bool
	HomeDir        string
	ExecutablePath string
	PathEnv        string
}

// Run executes one command and returns the process exit code.
func Run(ctx context.Context, args []string, deps Deps) int {
	deps = withDefaults(deps)

	if len(args) == 0 {
		printUsage(deps.Stdout)
		return 0
	}

	switch args[0] {
	case "version", "v":
		fmt.Fprintf(deps.Stdout, "s3s %s\n", buildinfo.Version)
		return 0
	case "help", "h", "-h", "--help":
		printUsage(deps.Stdout)
		return 0
	case "config":
		return runConfig(ctx, args[1:], deps)
	case "setup":
		return runSetup(ctx, deps)
	case "upload", "up":
		return runUpload(ctx, args[1:], deps)
	case "list", "ls":
		return runList(ctx, args[1:], deps)
	case "delete", "rm":
		return runDelete(ctx, args[1:], deps)
	case "link", "ln":
		return runLink(ctx, args[1:], deps)
	case "install":
		return runInstall(ctx, args[1:], deps)
	case "uninstall":
		return runUninstall(ctx, args[1:], deps)
	default:
		// A bare existing path is a shortcut for upload. Commands take
		// precedence, so a file named "list" still requires "s3s up list".
		if _, err := os.Stat(args[0]); err == nil {
			return runUpload(ctx, args, deps)
		}
		fmt.Fprintf(deps.Stderr, "s3s: unknown command %q\n\n", args[0])
		printUsage(deps.Stderr)
		return 2
	}
}

func withDefaults(deps Deps) Deps {
	if deps.Stdout == nil {
		deps.Stdout = io.Discard
	}
	if deps.Stderr == nil {
		deps.Stderr = io.Discard
	}
	return deps
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: s3s <command> [options]
       s3s <file> [--overwrite]   Shortcut for upload

Commands:
  setup              Configure S3 credentials interactively
  upload, up         Upload a file and print its public link
  list, ls           Show files in the share folder
  delete, rm         Delete a file after confirmation
  link, ln           Print and copy the public link of a file
  install            Install the executable and configure credentials
  uninstall          Remove the executable and stored credentials
  config             Inspect the stored configuration
  version, v         Print the application version
  help, h            Print this help
`)
}

func runConfig(ctx context.Context, args []string, deps Deps) int {
	if len(args) == 0 {
		fmt.Fprintln(deps.Stderr, "s3s: config requires a subcommand: show or check")
		return 2
	}
	if args[0] != "show" && args[0] != "check" {
		fmt.Fprintf(deps.Stderr, "s3s: unknown config subcommand %q\n", args[0])
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}

	if args[0] == "check" {
		if _, err := deps.Store.Load(ctx); err != nil {
			return printStoreError(deps, err)
		}
		fmt.Fprintln(deps.Stdout, "Configuration is valid.")
		return 0
	}

	cfg, err := deps.Store.Load(ctx)
	if err != nil {
		return printStoreError(deps, err)
	}
	fmt.Fprintf(deps.Stdout, "S3_URL: %s\n", cfg.Endpoint)
	fmt.Fprintf(deps.Stdout, "S3_BUCKET: %s\n", cfg.Bucket)
	fmt.Fprintf(deps.Stdout, "S3_ACCESS_KEY: %s\n", config.MaskAccessKey(cfg.AccessKey))
	fmt.Fprintln(deps.Stdout, "S3_SECRET_ACCESS_KEY: ********")
	fmt.Fprintf(deps.Stdout, "S3_REGION: %s\n", cfg.Region)
	fmt.Fprintf(deps.Stdout, "S3_SHARE_FOLDER: %s\n", cfg.ShareFolder)
	return 0
}

func printStoreError(deps Deps, err error) int {
	if errors.Is(err, config.ErrNotFound) {
		fmt.Fprintln(deps.Stderr, "s3s: no S3 configuration found; run 's3s setup' first")
		return 1
	}
	fmt.Fprintf(deps.Stderr, "s3s: %v\n", err)
	return 1
}

func runSetup(ctx context.Context, deps Deps) int {
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}
	prompter := deps.Prompter
	if prompter == nil {
		prompter = ui.NewTerminal(deps.Stdin, deps.Stdout)
	}
	svc := app.Setup{
		Store:    deps.Store,
		Prompter: prompter,
		Out:      deps.Stdout,
		ErrOut:   deps.Stderr,
	}
	if err := svc.Run(ctx); err != nil {
		if errors.Is(err, ui.ErrCanceled) {
			fmt.Fprintln(deps.Stderr, "s3s: setup canceled")
			return 1
		}
		fmt.Fprintf(deps.Stderr, "s3s: setup failed: %v\n", err)
		return 1
	}
	return 0
}

func runUpload(ctx context.Context, args []string, deps Deps) int {
	fs := flag.NewFlagSet("upload", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	overwrite := fs.Bool("overwrite", false, "replace an existing object with the same name")
	fs.Usage = func() {
		fmt.Fprintln(deps.Stderr, "Usage: s3s upload [--overwrite] <file>")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}
	cfg, err := deps.Store.Load(ctx)
	if err != nil {
		return printStoreError(deps, err)
	}
	if deps.NewStorage == nil {
		fmt.Fprintln(deps.Stderr, "s3s: storage is not available")
		return 1
	}
	storage, err := deps.NewStorage(cfg)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "s3s: %v\n", err)
		return 1
	}
	svc := app.Upload{
		Config:      cfg,
		Storage:     storage,
		Clipboard:   deps.Clipboard,
		Out:         deps.Stdout,
		ErrOut:      deps.Stderr,
		ProgressOut: deps.Stderr,
		ProgressTTY: deps.StderrTTY,
	}
	if err := svc.Run(ctx, fs.Arg(0), *overwrite); err != nil {
		fmt.Fprintf(deps.Stderr, "s3s: upload failed: %v\n", err)
		return 1
	}
	return 0
}

func runList(ctx context.Context, args []string, deps Deps) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	fs.Usage = func() {
		fmt.Fprintln(deps.Stderr, "Usage: s3s list")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}
	cfg, err := deps.Store.Load(ctx)
	if err != nil {
		return printStoreError(deps, err)
	}
	if deps.NewStorage == nil {
		fmt.Fprintln(deps.Stderr, "s3s: storage is not available")
		return 1
	}
	storage, err := deps.NewStorage(cfg)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "s3s: %v\n", err)
		return 1
	}
	svc := app.List{Config: cfg, Storage: storage, Out: deps.Stdout}
	if err := svc.Run(ctx); err != nil {
		fmt.Fprintf(deps.Stderr, "s3s: list failed: %v\n", err)
		return 1
	}
	return 0
}

func runDelete(ctx context.Context, args []string, deps Deps) int {
	fs := flag.NewFlagSet("delete", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	yes := fs.Bool("yes", false, "delete without an interactive confirmation")
	fs.Usage = func() {
		fmt.Fprintln(deps.Stderr, "Usage: s3s delete [--yes] [number|name]")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fs.Usage()
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}
	cfg, err := deps.Store.Load(ctx)
	if err != nil {
		return printStoreError(deps, err)
	}
	if deps.NewStorage == nil {
		fmt.Fprintln(deps.Stderr, "s3s: storage is not available")
		return 1
	}
	storage, err := deps.NewStorage(cfg)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "s3s: %v\n", err)
		return 1
	}
	prompter := deps.Prompter
	if prompter == nil {
		prompter = ui.NewTerminal(deps.Stdin, deps.Stdout)
	}
	selector := ""
	if fs.NArg() == 1 {
		selector = fs.Arg(0)
	}
	svc := app.Delete{
		Config:   cfg,
		Storage:  storage,
		Prompter: prompter,
		Out:      deps.Stdout,
		ErrOut:   deps.Stderr,
	}
	if err := svc.Run(ctx, selector, *yes); err != nil {
		if errors.Is(err, ui.ErrCanceled) {
			fmt.Fprintln(deps.Stderr, "s3s: delete canceled")
			return 1
		}
		fmt.Fprintf(deps.Stderr, "s3s: delete failed: %v\n", err)
		return 1
	}
	return 0
}

func runInstall(ctx context.Context, args []string, deps Deps) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	envPath := fs.String("from-env", "", "import credentials from a .env file")
	fs.Usage = func() {
		fmt.Fprintln(deps.Stderr, "Usage: s3s install [--from-env <path>]")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}
	prompter := deps.Prompter
	if prompter == nil {
		prompter = ui.NewTerminal(deps.Stdin, deps.Stdout)
	}
	installer := app.Installer{
		Store:          deps.Store,
		Prompter:       prompter,
		Out:            deps.Stdout,
		ErrOut:         deps.Stderr,
		HomeDir:        deps.HomeDir,
		ExecutablePath: deps.ExecutablePath,
		PathEnv:        deps.PathEnv,
	}
	if err := installer.Install(ctx, *envPath); err != nil {
		if errors.Is(err, ui.ErrCanceled) {
			fmt.Fprintln(deps.Stderr, "s3s: install canceled")
			return 1
		}
		fmt.Fprintf(deps.Stderr, "s3s: install failed: %v\n", err)
		return 1
	}
	return 0
}

func runUninstall(ctx context.Context, args []string, deps Deps) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	yes := fs.Bool("yes", false, "remove without an interactive confirmation")
	fs.Usage = func() {
		fmt.Fprintln(deps.Stderr, "Usage: s3s uninstall [--yes]")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}
	prompter := deps.Prompter
	if prompter == nil {
		prompter = ui.NewTerminal(deps.Stdin, deps.Stdout)
	}
	installer := app.Installer{
		Store:          deps.Store,
		Prompter:       prompter,
		Out:            deps.Stdout,
		ErrOut:         deps.Stderr,
		HomeDir:        deps.HomeDir,
		ExecutablePath: deps.ExecutablePath,
		PathEnv:        deps.PathEnv,
	}
	if err := installer.Uninstall(ctx, *yes); err != nil {
		if errors.Is(err, ui.ErrCanceled) {
			fmt.Fprintln(deps.Stderr, "s3s: uninstall canceled")
			return 1
		}
		fmt.Fprintf(deps.Stderr, "s3s: uninstall failed: %v\n", err)
		return 1
	}
	return 0
}

func runLink(ctx context.Context, args []string, deps Deps) int {
	fs := flag.NewFlagSet("link", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	fs.Usage = func() {
		fmt.Fprintln(deps.Stderr, "Usage: s3s link [number|name]")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fs.Usage()
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}
	cfg, err := deps.Store.Load(ctx)
	if err != nil {
		return printStoreError(deps, err)
	}
	if deps.NewStorage == nil {
		fmt.Fprintln(deps.Stderr, "s3s: storage is not available")
		return 1
	}
	storage, err := deps.NewStorage(cfg)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "s3s: %v\n", err)
		return 1
	}
	prompter := deps.Prompter
	if prompter == nil {
		prompter = ui.NewTerminal(deps.Stdin, deps.Stdout)
	}
	selector := ""
	if fs.NArg() == 1 {
		selector = fs.Arg(0)
	}
	svc := app.Link{
		Config:    cfg,
		Storage:   storage,
		Clipboard: deps.Clipboard,
		Prompter:  prompter,
		Out:       deps.Stdout,
		ErrOut:    deps.Stderr,
	}
	if err := svc.Run(ctx, selector); err != nil {
		if errors.Is(err, ui.ErrCanceled) {
			fmt.Fprintln(deps.Stderr, "s3s: link canceled")
			return 1
		}
		fmt.Fprintf(deps.Stderr, "s3s: link failed: %v\n", err)
		return 1
	}
	return 0
}

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"s3s/internal/buildinfo"
	"s3s/internal/config"
)

// Deps contains the process dependencies used by the CLI. Tests replace the
// streams with buffers and the execution hooks with fakes.
type Deps struct {
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader
	Store  config.Store
}

// Run executes one command and returns the process exit code.
func Run(ctx context.Context, args []string, deps Deps) int {
	deps = withDefaults(deps)

	if len(args) == 0 {
		printUsage(deps.Stdout)
		return 0
	}

	switch args[0] {
	case "version":
		fmt.Fprintf(deps.Stdout, "s3s %s\n", buildinfo.Version)
		return 0
	case "help", "-h", "--help":
		printUsage(deps.Stdout)
		return 0
	case "config":
		return runConfig(ctx, args[1:], deps)
	default:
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

Commands:
  config     Inspect the stored configuration
  version    Print the application version
  help       Print this help
`)
}

func runConfig(ctx context.Context, args []string, deps Deps) int {
	if len(args) == 0 {
		fmt.Fprintln(deps.Stderr, "s3s: config requires a subcommand: show or check")
		return 2
	}
	if deps.Store == nil {
		fmt.Fprintln(deps.Stderr, "s3s: configuration store is not available")
		return 1
	}

	switch args[0] {
	case "show":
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
	case "check":
		if _, err := deps.Store.Load(ctx); err != nil {
			return printStoreError(deps, err)
		}
		fmt.Fprintln(deps.Stdout, "Configuration is valid.")
		return 0
	default:
		fmt.Fprintf(deps.Stderr, "s3s: unknown config subcommand %q\n", args[0])
		return 2
	}
}

func printStoreError(deps Deps, err error) int {
	if errors.Is(err, config.ErrNotFound) {
		fmt.Fprintln(deps.Stderr, "s3s: no S3 configuration found; run 's3s setup' first")
		return 1
	}
	fmt.Fprintf(deps.Stderr, "s3s: %v\n", err)
	return 1
}

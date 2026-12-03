package cli

import (
	"context"
	"fmt"
	"io"

	"s3s/internal/buildinfo"
)

// Deps contains the process dependencies used by the CLI. Tests replace the
// streams with buffers and the execution hooks with fakes.
type Deps struct {
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader
}

// Run executes one command and returns the process exit code.
func Run(ctx context.Context, args []string, deps Deps) int {
	_ = ctx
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
  version    Print the application version
  help       Print this help
`)
}

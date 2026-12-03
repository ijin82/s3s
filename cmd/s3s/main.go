package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"s3s/internal/cli"
	"s3s/internal/clipboard"
	"s3s/internal/config"
	"s3s/internal/s3"
	"s3s/internal/secrets"
	"s3s/internal/ui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	os.Exit(cli.Run(ctx, os.Args[1:], cli.Deps{
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Stdin:      os.Stdin,
		Store:      secrets.NewStore(),
		NewStorage: func(cfg config.Config) (s3.Storage, error) { return s3.New(cfg) },
		Clipboard:  clipboard.New(),
		StderrTTY:  ui.IsTerminal(os.Stderr),
		PathEnv:    os.Getenv("PATH"),
	}))
}

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"s3s/internal/cli"
	"s3s/internal/secrets"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	os.Exit(cli.Run(ctx, os.Args[1:], cli.Deps{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
		Store:  secrets.NewStore(),
	}))
}

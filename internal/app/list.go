package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"s3s/internal/config"
	"s3s/internal/s3"
	"s3s/internal/ui"
)

// List shows the contents of the configured share folder.
type List struct {
	Config  config.Config
	Storage s3.Storage
	Out     io.Writer
}

// Run prints a table with every object in the share folder.
func (l *List) Run(ctx context.Context) error {
	if l.Storage == nil {
		return errors.New("storage is not available")
	}
	cfg, err := l.Config.Normalize()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	if l.Out == nil {
		l.Out = io.Discard
	}

	files, err := loadFiles(ctx, l.Storage, cfg)
	if err != nil {
		return fmt.Errorf("list share folder: %w", err)
	}
	if len(files) == 0 {
		fmt.Fprintf(l.Out, "No files in %s.\n", cfg.ShareFolder)
		return nil
	}

	printFiles(l.Out, files)
	noun := "files"
	if len(files) == 1 {
		noun = "file"
	}
	fmt.Fprintf(l.Out, "\nTotal: %d %s, %s\n", len(files), noun, ui.HumanBytes(totalSize(files)))
	return nil
}

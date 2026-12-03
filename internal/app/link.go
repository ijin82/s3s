package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"s3s/internal/config"
	"s3s/internal/s3"
	"s3s/internal/ui"
)

// Link prints and copies the public URL of an existing shared file.
type Link struct {
	Config    config.Config
	Storage   s3.Storage
	Clipboard Clipboard
	Prompter  ui.Prompter
	Out       io.Writer
	ErrOut    io.Writer
}

// Run selects a file by number or name and resolves its public URL.
func (l *Link) Run(ctx context.Context, selector string) error {
	if l.Storage == nil {
		return errors.New("storage is not available")
	}
	if l.Prompter == nil {
		return errors.New("prompter is not available")
	}
	cfg, err := l.Config.Normalize()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	if l.Out == nil {
		l.Out = io.Discard
	}
	if l.ErrOut == nil {
		l.ErrOut = io.Discard
	}

	files, err := loadFiles(ctx, l.Storage, cfg)
	if err != nil {
		return fmt.Errorf("list share folder: %w", err)
	}
	if len(files) == 0 {
		fmt.Fprintf(l.Out, "No files in %s.\n", cfg.ShareFolder)
		return nil
	}

	selector = strings.TrimSpace(selector)
	if selector == "" {
		printFiles(l.Out, files)
		selector, err = l.Prompter.ReadLine("\nEnter number or name (empty to cancel): ")
		if err != nil {
			return err
		}
		selector = strings.TrimSpace(selector)
		if selector == "" {
			fmt.Fprintln(l.Out, "Link canceled.")
			return nil
		}
	}

	file, err := selectFile(files, selector)
	if err != nil {
		return err
	}
	link, err := config.PublicURL(cfg, file.Object.Key)
	if err != nil {
		return fmt.Errorf("build public link: %w", err)
	}

	fmt.Fprintln(l.Out, link)
	if l.Clipboard == nil {
		fmt.Fprintln(l.ErrOut, "warning: could not copy the link to the clipboard")
		return nil
	}
	if err := l.Clipboard.Copy(ctx, link); err != nil {
		fmt.Fprintf(l.ErrOut, "warning: could not copy the link to the clipboard: %v\n", err)
	}
	return nil
}

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"s3s/internal/config"
	"s3s/internal/s3"
	"s3s/internal/ui"
)

// Delete removes one file from the share folder after confirmation.
type Delete struct {
	Config   config.Config
	Storage  s3.Storage
	Prompter ui.Prompter
	Out      io.Writer
	ErrOut   io.Writer
}

// Run selects a file by number or name, confirms, and deletes it.
func (d *Delete) Run(ctx context.Context, selector string, yes bool) error {
	if d.Storage == nil {
		return errors.New("storage is not available")
	}
	if d.Prompter == nil {
		return errors.New("prompter is not available")
	}
	cfg, err := d.Config.Normalize()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	if d.Out == nil {
		d.Out = io.Discard
	}
	if d.ErrOut == nil {
		d.ErrOut = io.Discard
	}

	files, err := loadFiles(ctx, d.Storage, cfg)
	if err != nil {
		return fmt.Errorf("list share folder: %w", err)
	}
	if len(files) == 0 {
		fmt.Fprintf(d.Out, "No files in %s.\n", cfg.ShareFolder)
		return nil
	}
	printFiles(d.Out, files)

	selector = strings.TrimSpace(selector)
	if selector == "" {
		selector, err = d.Prompter.ReadLine("\nEnter number or name (empty to cancel): ")
		if err != nil {
			return err
		}
		selector = strings.TrimSpace(selector)
		if selector == "" {
			fmt.Fprintln(d.Out, "Delete canceled.")
			return nil
		}
	}

	file, err := selectFile(files, selector)
	if err != nil {
		return err
	}

	if !yes {
		ok, err := d.Prompter.Confirm(fmt.Sprintf("Delete %q (%s)?", file.Name, ui.HumanBytes(file.Object.Size)))
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(d.Out, "Delete canceled.")
			return nil
		}
	}

	if err := d.Storage.Delete(ctx, file.Object.Key); err != nil {
		return fmt.Errorf("delete %q: %w", file.Name, err)
	}
	fmt.Fprintf(d.Out, "Deleted %q (%s).\n", file.Name, ui.HumanBytes(file.Object.Size))
	return nil
}

func selectFile(files []remoteFile, selector string) (remoteFile, error) {
	if n, err := strconv.Atoi(selector); err == nil {
		if n < 1 || n > len(files) {
			return remoteFile{}, fmt.Errorf("file number %d is out of range (1-%d)", n, len(files))
		}
		return files[n-1], nil
	}
	for _, file := range files {
		if file.Name == selector {
			return file, nil
		}
	}
	return remoteFile{}, fmt.Errorf("file %q was not found", selector)
}

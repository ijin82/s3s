package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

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

	objects, err := l.Storage.List(ctx, cfg.ShareFolder)
	if err != nil {
		return fmt.Errorf("list share folder: %w", err)
	}

	prefix := cfg.ShareFolder + "/"
	files := make([]s3.Object, 0, len(objects))
	names := make([]string, 0, len(objects))
	var total int64
	for _, obj := range objects {
		name := strings.TrimPrefix(obj.Key, prefix)
		if name == "" || name == obj.Key {
			continue
		}
		files = append(files, obj)
		names = append(names, name)
		total += obj.Size
	}
	if len(files) == 0 {
		fmt.Fprintf(l.Out, "No files in %s.\n", cfg.ShareFolder)
		return nil
	}

	nameWidth := utf8.RuneCountInString("NAME")
	sizeWidth := utf8.RuneCountInString("SIZE")
	sizes := make([]string, len(files))
	for i, obj := range files {
		sizes[i] = ui.HumanBytes(obj.Size)
		if w := utf8.RuneCountInString(sizes[i]); w > sizeWidth {
			sizeWidth = w
		}
		if w := utf8.RuneCountInString(names[i]); w > nameWidth {
			nameWidth = w
		}
	}

	fmt.Fprintf(l.Out, "%3s  %-*s  %*s  %s\n", "#", nameWidth, "NAME", sizeWidth, "SIZE", "MODIFIED")
	for i, obj := range files {
		modified := obj.LastModified.Local().Format("2006-01-02 15:04")
		fmt.Fprintf(l.Out, "%3d  %-*s  %*s  %s\n", i+1, nameWidth, names[i], sizeWidth, sizes[i], modified)
	}

	noun := "files"
	if len(files) == 1 {
		noun = "file"
	}
	fmt.Fprintf(l.Out, "\nTotal: %d %s, %s\n", len(files), noun, ui.HumanBytes(total))
	return nil
}

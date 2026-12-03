package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"s3s/internal/config"
	"s3s/internal/progress"
	"s3s/internal/s3"
)

// Clipboard copies a public link to the desktop clipboard.
type Clipboard interface {
	Copy(ctx context.Context, text string) error
}

// Upload implements the upload use case.
type Upload struct {
	Config      config.Config
	Storage     s3.Storage
	Clipboard   Clipboard
	Out         io.Writer
	ErrOut      io.Writer
	ProgressOut io.Writer
	ProgressTTY bool
}

// Run uploads one local file and prints its public URL.
func (u *Upload) Run(ctx context.Context, path string, overwrite bool) error {
	if u.Storage == nil {
		return errors.New("storage is not available")
	}
	cfg, err := u.Config.Normalize()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	if u.Out == nil {
		u.Out = io.Discard
	}
	if u.ErrOut == nil {
		u.ErrOut = io.Discard
	}
	if u.ProgressOut == nil {
		u.ProgressOut = io.Discard
	}

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %q: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%q is a directory, not a file", path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%q is not a regular file", path)
	}

	name := filepath.Base(path)
	key, err := config.JoinObjectKey(cfg.ShareFolder, name)
	if err != nil {
		return err
	}
	if err := u.Storage.EnsureFolder(ctx, cfg.ShareFolder); err != nil {
		return fmt.Errorf("prepare share folder: %w", err)
	}
	exists, err := u.Storage.Exists(ctx, key)
	if err != nil {
		return fmt.Errorf("check remote object: %w", err)
	}
	if exists && !overwrite {
		return fmt.Errorf("object %q already exists in the share folder; use --overwrite to replace it", key)
	}

	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}
	defer f.Close()

	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	tracker := progress.New(u.ProgressOut, info.Size(), u.ProgressTTY)
	if err := u.Storage.Upload(ctx, key, tracker.Reader(f), info.Size(), contentType); err != nil {
		tracker.Abort()
		return fmt.Errorf("upload %q: %w", path, err)
	}
	tracker.Finish()

	link, err := config.PublicURL(cfg, key)
	if err != nil {
		return fmt.Errorf("build public link: %w", err)
	}
	fmt.Fprintln(u.Out, link)

	if u.Clipboard == nil {
		fmt.Fprintln(u.ErrOut, "warning: could not copy the link to the clipboard")
		return nil
	}
	if err := u.Clipboard.Copy(ctx, link); err != nil {
		fmt.Fprintf(u.ErrOut, "warning: could not copy the link to the clipboard: %v\n", err)
	}
	return nil
}

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"s3s/internal/config"
	"s3s/internal/ui"
)

const installBinaryName = "s3s"

// Installer installs and removes the single-file application.
type Installer struct {
	Store          config.Store
	Prompter       ui.Prompter
	Out            io.Writer
	ErrOut         io.Writer
	HomeDir        string
	ExecutablePath string
	PathEnv        string
}

// Install copies the running executable to $HOME/.local/bin/s3s and configures
// credentials from envPath or the interactive setup wizard.
func (i *Installer) Install(ctx context.Context, envPath string) error {
	if i.Store == nil {
		return errors.New("configuration store is not available")
	}
	if i.Prompter == nil {
		return errors.New("prompter is not available")
	}
	if i.Out == nil {
		i.Out = io.Discard
	}
	if i.ErrOut == nil {
		i.ErrOut = io.Discard
	}

	target, err := i.targetPath()
	if err != nil {
		return err
	}
	source, err := i.executablePath()
	if err != nil {
		return err
	}

	oldCfg, hasOld, err := i.loadExisting(ctx)
	if err != nil {
		return err
	}

	configChanged := false
	switch {
	case envPath != "":
		cfg, err := config.LoadConfigFile(envPath)
		if err != nil {
			return fmt.Errorf("load %s: %w", envPath, err)
		}
		if hasOld {
			fmt.Fprintln(i.Out, "WARNING: Existing S3 credentials will be replaced by the values from the env file.")
			ok, err := i.Prompter.Confirm("Continue")
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(i.Out, "Install canceled. No changes were made.")
				return nil
			}
		}
		if err := i.Store.Save(ctx, cfg); err != nil {
			return fmt.Errorf("save configuration: %w", err)
		}
		configChanged = true
	case !hasOld:
		if err := i.runSetup(ctx); err != nil {
			return err
		}
		if _, err := i.Store.Load(ctx); err != nil {
			if delErr := i.Store.Delete(ctx); delErr != nil {
				return fmt.Errorf("load configuration after setup: %w (also failed to remove partial configuration: %v)", err, delErr)
			}
			return fmt.Errorf("load configuration after setup: %w", err)
		}
		configChanged = true
	}

	if err := copyExecutable(source, target); err != nil {
		if configChanged {
			if rbErr := i.restoreConfig(ctx, oldCfg, hasOld); rbErr != nil {
				return fmt.Errorf("copy executable: %w (also failed to restore configuration: %v)", err, rbErr)
			}
		}
		return fmt.Errorf("copy executable: %w", err)
	}

	fmt.Fprintf(i.Out, "Installed s3s to %s\n", target)
	if !pathContainsDir(i.PathEnv, filepath.Dir(target)) {
		fmt.Fprintln(i.Out, "Add ~/.local/bin to PATH, or run the installed binary by its full path.")
	}
	switch {
	case configChanged:
		fmt.Fprintln(i.Out, "S3 credentials stored in Secret Service.")
	case hasOld:
		fmt.Fprintln(i.Out, "Existing S3 credentials were kept.")
	default:
		fmt.Fprintln(i.Out, "No S3 credentials are configured. Run: s3s setup")
	}
	return nil
}

// Uninstall removes the managed executable and stored credentials.
func (i *Installer) Uninstall(ctx context.Context, yes bool) error {
	if i.Store == nil {
		return errors.New("configuration store is not available")
	}
	if i.Prompter == nil {
		return errors.New("prompter is not available")
	}
	if i.Out == nil {
		i.Out = io.Discard
	}
	target, err := i.targetPath()
	if err != nil {
		return err
	}

	if !yes {
		ok, err := i.Prompter.Confirm(fmt.Sprintf("Remove %s and stored S3 credentials?", target))
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(i.Out, "Uninstall canceled.")
			return nil
		}
	}

	removed := false
	info, err := os.Lstat(target)
	switch {
	case err == nil:
		if info.IsDir() {
			return fmt.Errorf("refusing to remove a directory: %s", target)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to remove a symbolic link: %s", target)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to remove a non-regular file: %s", target)
		}
		if err := os.Remove(target); err != nil {
			return fmt.Errorf("remove executable: %w", err)
		}
		removed = true
	case errors.Is(err, os.ErrNotExist):
		// Idempotent: still remove stored credentials below.
	default:
		return fmt.Errorf("inspect executable: %w", err)
	}

	if err := i.Store.Delete(ctx); err != nil {
		return fmt.Errorf("delete configuration: %w", err)
	}

	if removed {
		fmt.Fprintf(i.Out, "Removed %s.\n", target)
	} else {
		fmt.Fprintf(i.Out, "No executable found at %s.\n", target)
	}
	fmt.Fprintln(i.Out, "Removed stored S3 credentials.")
	return nil
}

func (i *Installer) targetPath() (string, error) {
	home := i.HomeDir
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
	}
	return filepath.Join(home, ".local", "bin", installBinaryName), nil
}

func (i *Installer) executablePath() (string, error) {
	if i.ExecutablePath != "" {
		return i.ExecutablePath, nil
	}
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve current executable: %w", err)
	}
	return path, nil
}

func (i *Installer) loadExisting(ctx context.Context) (config.Config, bool, error) {
	cfg, err := i.Store.Load(ctx)
	if err == nil {
		return cfg, true, nil
	}
	if errors.Is(err, config.ErrNotFound) {
		return config.Config{}, false, nil
	}
	return config.Config{}, false, fmt.Errorf("load existing configuration: %w", err)
}

func (i *Installer) runSetup(ctx context.Context) error {
	setup := &Setup{
		Store:    i.Store,
		Prompter: i.Prompter,
		Out:      i.Out,
		ErrOut:   i.ErrOut,
	}
	return setup.Run(ctx)
}

func (i *Installer) restoreConfig(ctx context.Context, old config.Config, existed bool) error {
	if existed {
		return i.Store.Save(ctx, old)
	}
	return i.Store.Delete(ctx)
}

func copyExecutable(source, target string) error {
	if sameFile(source, target) {
		return os.Chmod(target, 0o755)
	}

	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("stat source executable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("source executable is not a regular file: %s", source)
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create install directory: %w", err)
	}

	src, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open source executable: %w", err)
	}
	defer src.Close()

	tmp, err := os.CreateTemp(dir, ".s3s-install-*")
	if err != nil {
		return fmt.Errorf("create temporary executable: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return fmt.Errorf("set executable mode: %w", err)
	}
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		return fmt.Errorf("copy executable: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync executable: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close executable: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("install executable: %w", err)
	}
	return nil
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

func pathContainsDir(pathEnv, dir string) bool {
	cleanDir := filepath.Clean(dir)
	for _, entry := range filepath.SplitList(pathEnv) {
		if entry != "" && filepath.Clean(entry) == cleanDir {
			return true
		}
	}
	return false
}

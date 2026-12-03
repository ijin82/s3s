// Package app contains the use cases behind the s3s commands.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"s3s/internal/config"
	"s3s/internal/ui"
)

const setupAttempts = 3

// Setup interactively collects S3 settings and stores them in the secret store.
type Setup struct {
	Store    config.Store
	Prompter ui.Prompter
	Out      io.Writer
	ErrOut   io.Writer
}

// Run executes the setup wizard.
func (s *Setup) Run(ctx context.Context) error {
	if s.Store == nil {
		return errors.New("configuration store is not available")
	}
	if s.Prompter == nil {
		return errors.New("prompter is not available")
	}
	if s.Out == nil {
		s.Out = io.Discard
	}
	if s.ErrOut == nil {
		s.ErrOut = io.Discard
	}

	existing, err := s.Store.Load(ctx)
	if err != nil && !errors.Is(err, config.ErrNotFound) {
		return fmt.Errorf("load existing configuration: %w", err)
	}
	hasExisting := err == nil

	if hasExisting {
		fmt.Fprintln(s.Out, "WARNING: Re-running setup will replace the existing S3 credentials.")
		fmt.Fprintln(s.Out, "The replacement happens only after the new settings are validated and saved.")
		ok, err := s.Prompter.Confirm("Continue")
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(s.Out, "Setup canceled. Existing credentials were not changed.")
			return nil
		}
	}

	previous := config.Config{}
	if hasExisting {
		previous = existing
	}

	endpoint, err := s.askValue("S3_URL", previous.Endpoint, previous.Endpoint, config.ValidateEndpoint)
	if err != nil {
		return err
	}
	bucket, err := s.askValue("S3_BUCKET", previous.Bucket, previous.Bucket, config.ValidateBucket)
	if err != nil {
		return err
	}

	accessDisplay := ""
	if hasExisting {
		accessDisplay = config.MaskAccessKey(previous.AccessKey)
	}
	accessKey, err := s.askValue("S3_ACCESS_KEY", previous.AccessKey, accessDisplay, config.ValidateAccessKey)
	if err != nil {
		return err
	}

	secret, err := s.askSecret(previous.SecretAccessKey, hasExisting, accessKey == previous.AccessKey)
	if err != nil {
		return err
	}

	region, err := s.askValue("S3_REGION", previous.Region, previous.Region, config.ValidateRegion)
	if err != nil {
		return err
	}

	folderDefault := config.DefaultShareFolder
	folderDisplay := folderDefault
	if hasExisting {
		folderDefault = previous.ShareFolder
		folderDisplay = previous.ShareFolder
	}
	folder, err := s.askValue("S3_SHARE_FOLDER", folderDefault, folderDisplay, func(v string) error {
		_, err := config.NormalizeFolder(v)
		return err
	})
	if err != nil {
		return err
	}
	folder, err = config.NormalizeFolder(folder)
	if err != nil {
		return err
	}

	cfg := config.Config{
		Endpoint:        endpoint,
		Bucket:          bucket,
		AccessKey:       accessKey,
		SecretAccessKey: secret,
		Region:          region,
		ShareFolder:     folder,
	}
	normalized, err := cfg.Normalize()
	if err != nil {
		fmt.Fprintf(s.ErrOut, "Invalid configuration: %v\n", err)
		return err
	}

	s.printSummary(normalized)
	question := "Save these settings"
	if hasExisting {
		question = "Save these settings and replace the existing credentials"
	}
	ok, err := s.Prompter.Confirm(question)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintln(s.Out, "Setup canceled. No changes were made.")
		return nil
	}

	if err := s.Store.Save(ctx, normalized); err != nil {
		return fmt.Errorf("save configuration: %w", err)
	}
	fmt.Fprintln(s.Out, "Configuration saved to Secret Service.")
	fmt.Fprintln(s.Out, "Next: s3s upload <file>")
	return nil
}

func (s *Setup) askValue(label, defaultValue, defaultDisplay string, validate func(string) error) (string, error) {
	for attempt := 0; attempt < setupAttempts; attempt++ {
		prompt := label
		if defaultDisplay != "" {
			prompt += " [" + defaultDisplay + "]"
		}
		prompt += ": "

		value, err := s.Prompter.ReadLine(prompt)
		if err != nil {
			return "", err
		}
		value = strings.TrimSpace(value)
		if value == "" {
			value = defaultValue
		}
		if err := validate(value); err != nil {
			fmt.Fprintf(s.ErrOut, "Invalid %s: %v\n", label, err)
			continue
		}
		return value, nil
	}
	return "", fmt.Errorf("too many invalid attempts for %s", label)
}

func (s *Setup) askSecret(previous string, hasExisting, accessKeyUnchanged bool) (string, error) {
	for attempt := 0; attempt < setupAttempts; attempt++ {
		prompt := "S3_SECRET_ACCESS_KEY: "
		if hasExisting && accessKeyUnchanged {
			prompt = "S3_SECRET_ACCESS_KEY [keep existing]: "
		}
		value, err := s.Prompter.ReadSecret(prompt)
		if err != nil {
			return "", err
		}
		value = strings.TrimSpace(value)
		if value == "" {
			if hasExisting && accessKeyUnchanged {
				return previous, nil
			}
			fmt.Fprintln(s.ErrOut, "Invalid S3_SECRET_ACCESS_KEY: value is required")
			continue
		}
		return value, nil
	}
	return "", errors.New("too many invalid attempts for S3_SECRET_ACCESS_KEY")
}

func (s *Setup) printSummary(cfg config.Config) {
	fmt.Fprintln(s.Out, "Settings:")
	fmt.Fprintf(s.Out, "  S3_URL: %s\n", cfg.Endpoint)
	fmt.Fprintf(s.Out, "  S3_BUCKET: %s\n", cfg.Bucket)
	fmt.Fprintf(s.Out, "  S3_ACCESS_KEY: %s\n", config.MaskAccessKey(cfg.AccessKey))
	fmt.Fprintln(s.Out, "  S3_SECRET_ACCESS_KEY: ********")
	fmt.Fprintf(s.Out, "  S3_REGION: %s\n", cfg.Region)
	fmt.Fprintf(s.Out, "  S3_SHARE_FOLDER: %s\n", cfg.ShareFolder)
}

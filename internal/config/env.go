package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// ParseEnv reads a .env file without performing shell expansion. Unknown keys
// are preserved in the result and ignored by ConfigFromMap.
func ParseEnv(r io.Reader) (map[string]string, error) {
	values := make(map[string]string)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSuffix(scanner.Text(), "\r")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected KEY=value", lineNo)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("line %d: empty key", lineNo)
		}
		if strings.ContainsAny(key, " \t") {
			return nil, fmt.Errorf("line %d: invalid key %q", lineNo, key)
		}
		value = strings.TrimSpace(value)
		if value != "" && (value[0] == '"' || value[0] == '\'') {
			if len(value) < 2 || value[len(value)-1] != value[0] {
				return nil, fmt.Errorf("line %d: unterminated quoted value", lineNo)
			}
			value = value[1 : len(value)-1]
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read .env: %w", err)
	}
	return values, nil
}

// LoadEnvFile parses the file at path.
func LoadEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open env file: %w", err)
	}
	defer f.Close()
	return ParseEnv(f)
}

// ConfigFromMap builds and validates a Config from environment-style keys.
func ConfigFromMap(values map[string]string) (Config, error) {
	cfg := Config{
		Endpoint:        values[EnvEndpoint],
		Bucket:          values[EnvBucket],
		AccessKey:       values[EnvAccessKey],
		SecretAccessKey: values[EnvSecretKey],
		Region:          values[EnvRegion],
		ShareFolder:     values[EnvFolder],
	}
	normalized, err := cfg.Normalize()
	if err != nil {
		return Config{}, err
	}
	return normalized, nil
}

// LoadConfigFile imports a .env file into a validated Config.
func LoadConfigFile(path string) (Config, error) {
	values, err := LoadEnvFile(path)
	if err != nil {
		return Config{}, err
	}
	cfg, err := ConfigFromMap(values)
	if err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

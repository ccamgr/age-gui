// Package config persists only public settings, never identity material.
package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Recipient struct {
	Name        string `json:"name"`
	Key         string `json:"key"`
	Description string `json:"description,omitempty"`
	Enabled     bool   `json:"enabled"`
	Default     bool   `json:"default"`
}

type Settings struct {
	Version    int         `json:"version"`
	Recipients []Recipient `json:"recipients"`
	Options    Options     `json:"options,omitempty"`
}

type Options struct {
	Archive            bool `json:"archive,omitempty"`
	DeleteAfterEncrypt bool `json:"delete_after_encrypt,omitempty"`
	DeleteAfterDecrypt bool `json:"delete_after_decrypt,omitempty"`
	PermanentDelete    bool `json:"permanent_delete,omitempty"`
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "age-gui", "settings.json"), nil
}

func Load(path string) (Settings, error) {
	var s Settings
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{Version: 1}, nil
	}
	if err != nil {
		return s, err
	}
	defer f.Close()
	decoder := json.NewDecoder(io.LimitReader(f, 4<<20))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&s); err != nil {
		return Settings{}, err
	}
	if s.Version != 1 {
		return Settings{}, fmt.Errorf("unsupported settings version: %d", s.Version)
	}
	var extra any
	if err = decoder.Decode(&extra); err != io.EOF {
		return Settings{}, errors.New("invalid trailing settings data")
	}
	if err = s.Validate(); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// Validate checks the settings structure. Cryptographic recipient validation
// is performed separately by the bundled CLI before the setting is saved.
func (s Settings) Validate() error {
	if s.Version != 1 {
		return errors.New("unsupported settings version")
	}
	seen := make(map[string]bool)
	for _, r := range s.Recipients {
		if strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.Key) != r.Key || r.Key == "" {
			return errors.New("invalid recipient")
		}
		if r.Default && !r.Enabled {
			return errors.New("disabled recipient cannot be default")
		}
		if seen[r.Key] {
			return errors.New("duplicate recipient")
		}
		seen[r.Key] = true
	}
	return nil
}

// CheckRecipient asks age itself to parse the key. No user data is encrypted
// and output is discarded; callers must apply a timeout to ctx.
func CheckRecipient(ctx context.Context, executable, key string) error {
	if executable == "" || key == "" || strings.TrimSpace(key) != key {
		return errors.New("invalid recipient")
	}
	cmd := exec.CommandContext(ctx, executable, "-r", key)
	cmd.Stdin = bytes.NewReader(nil)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("recipient validation failed: %w", err)
	}
	return nil
}

func Save(path string, s Settings) (err error) {
	if err := s.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if removeErr := os.Remove(f.Name()); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	if _, err = f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (s Settings) Defaults() []string {
	var result []string
	for _, r := range s.Recipients {
		if r.Enabled && r.Default {
			result = append(result, r.Key)
		}
	}
	return result
}

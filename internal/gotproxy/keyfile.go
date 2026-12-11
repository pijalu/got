// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
)

// GenerateKeyFile creates a new random 32-byte key with owner-only permissions.
// O_EXCL makes accidental key rotation or disclosure-by-overwrite impossible.
func GenerateKeyFile(path string) error {
	if path == "" {
		return errors.New("empty got-proxy key path")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create got-proxy key: %w", err)
	}
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("generate got-proxy key: %w", err)
	}
	if _, err := file.Write(key); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write got-proxy key: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("close got-proxy key: %w", err)
	}
	return nil
}

// LoadKeyFile reads exactly one 32-byte key and rejects unsafe permissions on
// platforms whose file modes enforce them. No key material enters errors.
func LoadKeyFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open got-proxy key: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat got-proxy key: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() != KeySize {
		return nil, fmt.Errorf("got-proxy key must be a regular file of exactly %d bytes", KeySize)
	}
	if err := checkKeyPermissions(info); err != nil {
		return nil, err
	}
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(file, key); err != nil {
		return nil, fmt.Errorf("read got-proxy key: %w", err)
	}
	return key, nil
}

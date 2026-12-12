// internal/snapshot/file.go
package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type File[T any] struct {
	Path string
}

func (f File[T]) Load(initial T) (T, error) {
	return Load(f.Path, initial)
}

func (f File[T]) Save(state T) error {
	return Save(f.Path, state)
}

func Save[T any](path string, state T) error {
	dir := filepath.Dir(path)

	f, err := os.CreateTemp(dir, ".snapshot-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()

	if err = json.NewEncoder(f).Encode(state); err != nil {
		return err
	}

	if err = f.Sync(); err != nil {
		return err
	}

	if err = f.Close(); err != nil {
		return err
	}

	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}

	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()

	return d.Sync()
}

func Load[T any](path string, initial T) (T, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return initial, Save(path, initial)
	}

	if err != nil {
		return initial, err
	}

	var out T

	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&out); err != nil {
		return initial, fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}

	if err = decoder.Decode(new(any)); err != io.EOF {
		return initial, fmt.Errorf("trailing data in %s", filepath.Base(path))
	}

	return out, nil
}

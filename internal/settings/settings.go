package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type Settings struct {
	Roots     []string `json:"roots"`
	RemoverID string   `json:"remover"`
}

type File struct {
	path     string
	defaults Settings
}

func NewFile(path string, defaults Settings) *File {
	return &File{path: path, defaults: defaults}
}

func (f *File) Load() (Settings, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return f.defaults, nil
	}
	if err != nil {
		return f.defaults, err
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return f.defaults, err
	}
	if s.RemoverID == "" {
		s.RemoverID = f.defaults.RemoverID
	}
	return s, nil
}

func (f *File) Save(s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f.path)
}

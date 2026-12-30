package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// register records the location of a workspace. It fails if the name is taken.
func (m *Manager) register(ws Workspace) error {
	if err := os.MkdirAll(m.RegistryDir, 0o750); err != nil {
		return err
	}
	path := filepath.Join(m.RegistryDir, ws.Name)
	// O_EXCL: of two simultaneous creates with the same name only one succeeds
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304,G703 - name is validated
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("workspace %s: %w", ws.Name, ErrExists)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(fh, ws.Dir)
	if err = errors.Join(err, fh.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func (m *Manager) unregister(name string) error {
	return os.Remove(filepath.Join(m.RegistryDir, name))
}

// Get returns the workspace registered as name. Its directory may be missing.
func (m *Manager) Get(name string) (Workspace, error) {
	if err := ValidateName(name); err != nil {
		return Workspace{}, err
	}
	path := filepath.Join(m.RegistryDir, name)
	data, err := os.ReadFile(path) // #nosec G304,G703 - name is validated
	if errors.Is(err, fs.ErrNotExist) {
		return Workspace{}, fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	if err != nil {
		return Workspace{}, err
	}
	dir := strings.TrimRight(string(data), "\r\n")
	if !filepath.IsAbs(dir) {
		return Workspace{}, fmt.Errorf("%s does not contain an absolute path", path)
	}
	return Workspace{Name: name, Dir: filepath.Clean(dir)}, nil
}

// Resolve returns the workspace registered as name, or the active workspace
// if name is empty
func (m *Manager) Resolve(name string) (Workspace, error) {
	if name == "" {
		name = os.Getenv(EnvName)
	}
	if name == "" {
		return Workspace{}, ErrNotActive
	}
	return m.Get(name)
}

// Entry is a workspace as returned by List
type Entry struct {
	Workspace
	Config Config
	Err    error // why the workspace is not usable, if it is not
}

// List returns the registered workspaces ordered by name, including those
// that are not usable
func (m *Manager) List() ([]Entry, error) {
	files, err := os.ReadDir(m.RegistryDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, file := range files {
		if file.IsDir() || ValidateName(file.Name()) != nil {
			continue
		}
		entry := Entry{Workspace: Workspace{Name: file.Name()}}
		ws, err := m.Get(file.Name())
		if err != nil {
			entry.Err = err
		} else {
			entry.Workspace = ws
			entry.Config, _ = ws.Config()
			entry.Err = ws.Check()
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

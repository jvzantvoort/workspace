package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// SetupPath is a directory or file handled by Setup
type SetupPath struct {
	Path    string
	Created bool // false if it already existed
}

// Setup creates the directories and files used by the Manager: the registry,
// the templates with an editable copy of the embedded default template, and the
// directory where that template creates workspaces.
//
// What already exists is not changed, so it can be repeated. If it fails, the
// paths handled so far are returned together with the error.
func (m *Manager) Setup() ([]SetupPath, error) {
	var paths []SetupPath
	addDir := func(dir string) error {
		created, err := setupDir(dir)
		if err == nil {
			paths = append(paths, SetupPath{dir, created})
		}
		return err
	}

	templateDir := filepath.Join(m.TemplateDir, DefaultTemplate)
	for _, dir := range []string{m.RegistryDir, m.TemplateDir, templateDir} {
		if err := addDir(dir); err != nil {
			return paths, err
		}
	}

	contents, err := embeddedDefault()
	if err != nil {
		return paths, err
	}
	err = fs.WalkDir(contents, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		target := filepath.Join(templateDir, filepath.FromSlash(name))
		if entry.IsDir() {
			return addDir(target)
		}
		content, err := fs.ReadFile(contents, name)
		if err != nil {
			return err
		}
		created, err := setupFile(target, content)
		if err == nil {
			paths = append(paths, SetupPath{target, created})
		}
		return err
	})
	if err != nil {
		return paths, err
	}

	// the user can have changed base_dir in an existing default template
	tmpl, err := m.Template(DefaultTemplate)
	if err != nil {
		return paths, err
	}
	base, err := tmpl.baseDir()
	if err != nil {
		return paths, err
	}
	return paths, addDir(base)
}

// setupDir creates a directory and returns if it did not exist
func setupDir(dir string) (bool, error) {
	_, err := os.Stat(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	// also if it exists, as this fails if it is not a directory
	return err != nil, os.MkdirAll(dir, 0o750)
}

// setupFile writes a file and returns true, unless it already exists
func setupFile(path string, content []byte) (bool, error) {
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 - path in the template directory
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = fh.Write(content)
	if err = errors.Join(err, fh.Close()); err != nil {
		// an incomplete file would be kept by the next Setup
		return false, errors.Join(err, os.Remove(path))
	}
	return true, nil
}

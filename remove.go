package workspace

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	log "github.com/sirupsen/logrus"
)

// RemoveOptions are the options of Remove
type RemoveOptions struct {
	Backup bool // create <directory>.tar.gz first
	// Confirm is called with the paths that are going to be removed. Nothing
	// is done if it returns false. Nil means no confirmation is needed.
	Confirm func(paths []string) (bool, error)
}

// Remove removes a workspace and its registration. If the directory is
// already gone only the registration is removed.
func (m *Manager) Remove(ctx context.Context, ws Workspace, opts RemoveOptions) error {
	registration := filepath.Join(m.RegistryDir, ws.Name)
	paths := []string{ws.Dir, registration}

	_, err := os.Lstat(ws.Dir)
	missing := errors.Is(err, fs.ErrNotExist)
	switch {
	case missing && opts.Backup:
		return err
	case missing:
		paths = []string{registration}
	case err != nil:
		return err
	default:
		// never remove a directory that is not this workspace
		if err := ws.Check(); err != nil {
			return err
		}
	}

	if opts.Confirm != nil {
		ok, err := opts.Confirm(paths)
		if err != nil {
			return err
		}
		if !ok {
			return ErrAborted
		}
	}
	if missing {
		return m.unregister(ws.Name)
	}

	if opts.Backup {
		archive, err := m.Backup(ctx, ws, "")
		if err != nil {
			return err
		}
		log.Infof("created %s", archive)
	}
	if err := m.runTasks(ctx, ws, TaskDestroy); err != nil {
		return err
	}
	if err := removeDir(ws); err != nil {
		return err
	}
	return m.unregister(ws.Name)
}

// removeDir removes the metadata last, so a failed removal can be repeated
func removeDir(ws Workspace) error {
	entries, err := os.ReadDir(ws.Dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == MetaDirName {
			continue
		}
		if err := os.RemoveAll(filepath.Join(ws.Dir, entry.Name())); err != nil {
			return err
		}
	}
	return os.RemoveAll(ws.Dir)
}

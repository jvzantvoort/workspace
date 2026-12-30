package workspace

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Backup executes the backup tasks and archives the workspace to output, by
// default <directory>.tar.gz. It returns the path of the archive. Existing
// files are not overwritten.
func (m *Manager) Backup(ctx context.Context, ws Workspace, output string) (string, error) {
	if err := ws.Check(); err != nil {
		return "", err
	}
	output, err := backupPath(ws, output)
	if err != nil {
		return "", err
	}
	if err := m.runTasks(ctx, ws, TaskBackup); err != nil {
		return "", err
	}

	// not readable for others: a workspace can contain credentials
	tmp, err := os.CreateTemp(filepath.Dir(output), "."+filepath.Base(output)+".*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := errors.Join(writeArchive(ctx, tmp, ws.Dir), tmp.Close()); err != nil {
		return "", fmt.Errorf("backup of %s: %w", ws.Name, err)
	}
	if err := os.Rename(tmp.Name(), output); err != nil {
		return "", err
	}
	return output, nil
}

// backupPath returns the absolute path of the archive and checks if it can be
// created there
func backupPath(ws Workspace, output string) (string, error) {
	if output == "" {
		output = ws.Dir + ".tar.gz"
	}
	output, err := filepath.Abs(output)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(output); err == nil {
		return "", fmt.Errorf("%s: %w", output, ErrExists)
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return "", err
	}
	dir, err := filepath.EvalSymlinks(ws.Dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(dir, parent)
	if err != nil {
		return "", err
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is inside the workspace", output)
	}
	return output, nil
}

// writeArchive writes dir as a compressed tar, with the name of dir as the
// top level directory
func writeArchive(ctx context.Context, w io.Writer, dir string) error {
	gzw := gzip.NewWriter(w)
	tw := tar.NewWriter(gzw)
	parent := filepath.Dir(dir)

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err = errors.Join(err, ctx.Err()); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		var link string
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			if link, err = os.Readlink(path); err != nil {
				return err
			}
		case !info.IsDir() && !info.Mode().IsRegular():
			log.Warnf("not in the backup: %s is a special file", path)
			return nil
		}
		header, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(parent, path)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(name)
		if info.IsDir() {
			header.Name += "/"
		}
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(tw, path)
	})
	return errors.Join(err, tw.Close(), gzw.Close())
}

func copyFile(w io.Writer, path string) error {
	fh, err := os.Open(path) // #nosec G304,G122 - reading the user's own workspace
	if err != nil {
		return err
	}
	defer func() { _ = fh.Close() }()
	if _, err := io.Copy(w, fh); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

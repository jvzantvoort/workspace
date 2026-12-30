// Package workspace creates and maintains workspaces: directories holding the
// repositories and configuration needed to focus on one task.
//
// The package does not prompt or print by itself. Questions and confirmations
// are passed to callbacks, so it can be used by other tools as well as by the
// workspace command. Only the output of git and of tasks is written directly,
// to the writers of the Manager.
package workspace

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// MetaDirName is the directory in a workspace holding its metadata
	MetaDirName = ".workspace"
	// DefaultBaseDir is where workspaces are created, unless the template or
	// the user decides otherwise
	DefaultBaseDir = "~/Workspace"
	// DefaultTemplate is the template used if none is given
	DefaultTemplate = "default"

	// EnvName is the variable holding the name of the active workspace
	EnvName = "WORKSPACE"
	// EnvDir is the variable holding the path of the active workspace
	EnvDir = "WSDIR"
)

var (
	// ErrNotFound is returned for workspaces that are not registered
	ErrNotFound = errors.New("workspace does not exist")
	// ErrExists is returned when a name is already in use
	ErrExists = errors.New("already exists")
	// ErrAborted is returned when the user does not confirm an action
	ErrAborted = errors.New("aborted")
	// ErrNotActive is returned when no name is given and no workspace is active
	ErrNotActive = errors.New("no name given and no workspace is active")
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// ValidateName checks if name can be used for a workspace or a template
func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("invalid name %q: use letters, digits, '.', '_' and '-', not starting with '.' or '-'", name)
	}
	return nil
}

// Manager gives access to the workspaces and templates of a user
type Manager struct {
	RegistryDir string    // one file per workspace, holding its path
	TemplateDir string    // one directory per template
	Version     string    // version recorded in new workspaces
	Stdin       io.Reader // input for tasks
	Stdout      io.Writer // output of tasks
	Stderr      io.Writer // errors of tasks and progress of git
}

// New returns a Manager using the default locations of the current user
func New() (*Manager, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return &Manager{
		RegistryDir: filepath.Join(home, ".local", "state", "workspace"),
		TemplateDir: filepath.Join(home, ".config", "workspace", "templates"),
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
	}, nil
}

// Workspace is a registered workspace
type Workspace struct {
	Name string
	Dir  string
}

// MetaPath returns a path below the metadata directory of the workspace
func (w Workspace) MetaPath(elem ...string) string {
	return filepath.Join(append([]string{w.Dir, MetaDirName}, elem...)...)
}

// Check verifies that the directory is the workspace it is registered as
func (w Workspace) Check() error {
	cfg, err := w.Config()
	if err != nil {
		return fmt.Errorf("%s is not a usable workspace: %w", w.Dir, err)
	}
	if cfg.Name != w.Name {
		return fmt.Errorf("%s is registered as %q but contains workspace %q", w.Dir, w.Name, cfg.Name)
	}
	return nil
}

// expandHome replaces a leading "~" with the home directory of the user
func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, path[1:]), nil
}

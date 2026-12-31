package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CreateOptions are the options of Create
type CreateOptions struct {
	Name        string
	Destination string // default: <base_dir of the template>/<Name>
	Description string
	Template    string // default: DefaultTemplate
	// Ask returns the answer to a question of the template. The defaults are
	// used if it is nil.
	Ask func(Variable) (string, error)
}

// Create creates a workspace from a template, clones its repositories and
// executes its setup tasks.
//
// If it fails before the workspace is registered everything is removed again.
// If a repository or a setup task fails the workspace is kept, and returned
// together with the error.
func (m *Manager) Create(ctx context.Context, opts CreateOptions) (Workspace, error) {
	if err := ValidateName(opts.Name); err != nil {
		return Workspace{}, err
	}
	if _, err := os.Lstat(filepath.Join(m.RegistryDir, opts.Name)); err == nil {
		return Workspace{}, fmt.Errorf("workspace %s: %w", opts.Name, ErrExists)
	}
	if opts.Template == "" {
		opts.Template = DefaultTemplate
	}
	tmpl, err := m.Template(opts.Template)
	if err != nil {
		return Workspace{}, err
	}
	dir, err := destination(opts, tmpl)
	if err != nil {
		return Workspace{}, err
	}
	existed, err := checkDestination(dir)
	if err != nil {
		return Workspace{}, err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Workspace{}, err
	}
	// the path without symbolic links stays valid if one is changed
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return Workspace{}, err
	}

	ws := Workspace{Name: opts.Name, Dir: dir}
	err = m.populate(ctx, ws, tmpl, opts)
	if err == nil {
		err = m.register(ws)
	}
	if err != nil {
		return Workspace{}, errors.Join(err, cleanup(dir, existed))
	}

	if _, err := m.syncRepos(ctx, ws); err != nil {
		return ws, err
	}
	return ws, m.runTasks(ctx, ws, TaskSetup)
}

func destination(opts CreateOptions, tmpl Template) (string, error) {
	var dir string
	var err error
	if opts.Destination == "" {
		dir, err = tmpl.baseDir()
		dir = filepath.Join(dir, opts.Name)
	} else {
		dir, err = expandHome(opts.Destination)
	}
	if err != nil {
		return "", err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return "", err
	}
	if strings.ContainsAny(dir, "\r\n") {
		return "", fmt.Errorf("invalid destination %q", dir)
	}
	return dir, nil
}

// baseDir returns the absolute path of where the template creates workspaces
func (t Template) baseDir() (string, error) {
	base := t.Config.BaseDir
	if base == "" {
		base = DefaultBaseDir
	}
	dir, err := expandHome(base)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("template %s: base_dir %q is not an absolute path", t.Name, base)
	}
	return dir, nil
}

// checkDestination fails if dir is something else than an empty directory.
// It returns if dir exists.
func checkDestination(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(entries) > 0 {
		return true, fmt.Errorf("destination %s is not empty", dir)
	}
	return true, nil
}

// cleanup removes what was created in dir, which did not exist or was empty
func cleanup(dir string, keepDir bool) error {
	if !keepDir {
		return os.RemoveAll(dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		errs = append(errs, os.RemoveAll(filepath.Join(dir, entry.Name())))
	}
	return errors.Join(errs...)
}

// populate fills the directory of a new workspace
func (m *Manager) populate(ctx context.Context, ws Workspace, tmpl Template, opts CreateOptions) error {
	if tmpl.Config.Root != "" {
		if err := m.cloneRoot(ctx, ws, tmpl.Config.Root); err != nil {
			return err
		}
	}
	if err := writeDefaults(ws); err != nil {
		return err
	}

	answers := map[string]string{}
	for _, variable := range tmpl.Config.Variables {
		answers[variable.Name] = variable.Default
		if opts.Ask == nil {
			continue
		}
		answer, err := opts.Ask(variable)
		if err != nil {
			return err
		}
		answers[variable.Name] = answer
	}

	data := map[string]string{
		reservedPrefix + "name":        ws.Name,
		reservedPrefix + "dir":         ws.Dir,
		reservedPrefix + "description": opts.Description,
		reservedPrefix + "template":    tmpl.Name,
	}
	for key, value := range answers {
		data[key] = value
	}
	if err := tmpl.apply(ws.Dir, data); err != nil {
		return err
	}

	// last, so it is not replaced by a file of the template
	config, err := Config{
		Name:        ws.Name,
		Description: opts.Description,
		Template:    tmpl.Name,
		Version:     ConfigVersion{Workspace: m.Version, Template: tmpl.Config.Version},
		Answers:     answers,
	}.marshal()
	if err != nil {
		return err
	}
	return os.WriteFile(ws.MetaPath("config.yaml"), config, 0o600)
}

func (m *Manager) cloneRoot(ctx context.Context, ws Workspace, url string) error {
	if err := gitClone(ctx, m.Stderr, url, "", ws.Dir); err != nil {
		return err
	}
	if _, err := os.Lstat(ws.MetaPath()); err == nil {
		return fmt.Errorf("root repository %s already contains %s", url, MetaDirName)
	}
	info := filepath.Join(ws.Dir, ".git", "info")
	if err := os.MkdirAll(info, 0o750); err != nil {
		return err
	}
	fh, err := os.OpenFile(filepath.Join(info, "exclude"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 - path in the new clone
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(fh, "\n/%s/\n", MetaDirName)
	return errors.Join(err, fh.Close())
}

// writeDefaults creates the metadata directory and its default targets
func writeDefaults(ws Workspace) error {
	dirs := []string{ws.MetaPath("bin")}
	for _, task := range allTasks {
		dirs = append(dirs, ws.MetaPath("tasks", string(task)))
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}

	source, err := embedded.ReadFile("embedded/activate.gtmpl")
	if err != nil {
		return err
	}
	activate, err := render("activate", source, map[string]string{
		"name": ws.Name,
		"dir":  shellQuote(ws.Dir),
	})
	if err != nil {
		return err
	}
	files := []struct{ path, content string }{
		{ws.MetaPath("bin", "activate"), string(activate)},
		{ws.MetaPath("repos.lst"), "# path;url[;branch]\n"},
		{ws.MetaPath("bash.env"), "# sourced by bin/activate in bash\n"},
		{ws.MetaPath("zsh.env"), "# sourced by bin/activate in zsh\n"},
	}
	for _, file := range files {
		if err := os.WriteFile(file.path, []byte(file.content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

package workspace

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"go.yaml.in/yaml/v3"
)

const (
	templateConfig = "workspace.yaml"
	templateSuffix = ".gtmpl"
	// reservedPrefix is used by the variables that are always available
	reservedPrefix = "workspace_"
)

//go:embed embedded
var embedded embed.FS

// Variable is a question posed by a template
type Variable struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Default     string `yaml:"default"`
}

// TemplateConfig is the content of the workspace.yaml of a template
type TemplateConfig struct {
	Description string     `yaml:"description"`
	Version     string     `yaml:"version"`
	BaseDir     string     `yaml:"base_dir"` // where workspaces are created
	Root        string     `yaml:"root"`     // repository to use as workspace
	Variables   []Variable `yaml:"variables"`
}

// Template is a source of workspaces
type Template struct {
	Name     string
	Source   string // directory of the template, empty if it is embedded
	Config   TemplateConfig
	contents fs.FS
}

var variablePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func loadTemplate(name, source string, contents fs.FS) (Template, error) {
	tmpl := Template{Name: name, Source: source, contents: contents}
	data, err := fs.ReadFile(contents, templateConfig)
	if err != nil {
		return tmpl, fmt.Errorf("template %s: %w", name, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // report typos instead of ignoring them
	if err := dec.Decode(&tmpl.Config); err != nil {
		return tmpl, fmt.Errorf("template %s: cannot parse %s: %w", name, templateConfig, err)
	}
	seen := map[string]bool{}
	for _, variable := range tmpl.Config.Variables {
		switch {
		case !variablePattern.MatchString(variable.Name):
			err = fmt.Errorf("invalid variable name %q", variable.Name)
		case strings.HasPrefix(variable.Name, reservedPrefix):
			err = fmt.Errorf("variable %q uses the reserved prefix %s", variable.Name, reservedPrefix)
		case seen[variable.Name]:
			err = fmt.Errorf("duplicate variable %q", variable.Name)
		}
		if err != nil {
			return tmpl, fmt.Errorf("template %s: %w", name, err)
		}
		seen[variable.Name] = true
	}
	return tmpl, nil
}

// embeddedDefault returns the files of the embedded default template
func embeddedDefault() (fs.FS, error) {
	return fs.Sub(embedded, "embedded/default")
}

// Template returns the template with the given name. The embedded default
// template is used if there is no local template named "default".
func (m *Manager) Template(name string) (Template, error) {
	if err := ValidateName(name); err != nil {
		return Template{}, err
	}
	dir := filepath.Join(m.TemplateDir, name)
	if _, err := os.Stat(dir); err == nil {
		return loadTemplate(name, dir, os.DirFS(dir))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Template{}, err
	}
	if name != DefaultTemplate {
		return Template{}, fmt.Errorf("template %s does not exist", name)
	}
	contents, err := embeddedDefault()
	if err != nil {
		return Template{}, err
	}
	return loadTemplate(name, "", contents)
}

// TemplateEntry is a template as returned by Templates
type TemplateEntry struct {
	Template
	Err error // why the template is not usable, if it is not
}

// Templates returns the available templates
func (m *Manager) Templates() ([]TemplateEntry, error) {
	files, err := os.ReadDir(m.TemplateDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	names := []string{}
	hasDefault := false
	for _, file := range files {
		info, err := os.Stat(filepath.Join(m.TemplateDir, file.Name()))
		if err != nil || !info.IsDir() || ValidateName(file.Name()) != nil {
			continue
		}
		hasDefault = hasDefault || file.Name() == DefaultTemplate
		names = append(names, file.Name())
	}
	if !hasDefault {
		names = append([]string{DefaultTemplate}, names...)
	}
	entries := make([]TemplateEntry, 0, len(names))
	for _, name := range names {
		tmpl, err := m.Template(name)
		tmpl.Name = name
		entries = append(entries, TemplateEntry{Template: tmpl, Err: err})
	}
	return entries, nil
}

// walk calls fn for every file of the template that ends up in a workspace
func (t Template) walk(fn func(name string, info fs.FileInfo) error) error {
	return fs.WalkDir(t.contents, ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case name == ".git" && entry.IsDir():
			return fs.SkipDir
		case name == templateConfig || name == ".git" || entry.IsDir():
			return nil
		case !entry.Type().IsRegular():
			return fmt.Errorf("%s: only regular files are supported in templates", name)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return fn(name, info)
	})
}

// apply writes the files of the template to dir
func (t Template) apply(dir string, data map[string]string) error {
	// a Root does not follow symbolic links to outside of dir, which the
	// root repository could contain
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	err = t.walk(func(name string, info fs.FileInfo) error {
		content, err := fs.ReadFile(t.contents, name)
		if err != nil {
			return err
		}
		if target, ok := strings.CutSuffix(name, templateSuffix); ok {
			if content, err = render(name, content, data); err != nil {
				return err
			}
			name = target
		}
		if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
			return err
		}
		mode := info.Mode().Perm() | 0o600 // embedded files are read-only
		if err := root.WriteFile(name, content, mode); err != nil {
			return err
		}
		return root.Chmod(name, mode) // for files that already existed
	})
	if err != nil {
		return fmt.Errorf("template %s: %w", t.Name, err)
	}
	return nil
}

func render(name string, content []byte, data map[string]string) ([]byte, error) {
	tmpl, err := template.New(name).Option("missingkey=error").Parse(string(content))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// TemplateImport describes a template that is about to be imported
type TemplateImport struct {
	Template
	URL    string
	Commit string
	Dir    string   // temporary checkout, for inspection
	Code   []string // files that are executed or sourced in a workspace
}

// ImportTemplate clones a template from git. If name is empty it is derived
// from url. As templates can contain code, confirm has to approve it.
func (m *Manager) ImportTemplate(ctx context.Context, url, name string, confirm func(TemplateImport) (bool, error)) (Template, error) {
	if name == "" {
		name = strings.TrimSuffix(strings.TrimRight(url, "/"), ".git")
		name = name[strings.LastIndexAny(name, "/:")+1:]
	}
	if err := ValidateName(name); err != nil {
		return Template{}, err
	}
	dest := filepath.Join(m.TemplateDir, name)
	if _, err := os.Lstat(dest); err == nil {
		return Template{}, fmt.Errorf("template %s: %w", name, ErrExists)
	}
	if err := os.MkdirAll(m.TemplateDir, 0o750); err != nil {
		return Template{}, err
	}
	// in the same directory, so it can be renamed; the name is not a valid
	// template name, so it is not listed
	tmpDir, err := os.MkdirTemp(m.TemplateDir, ".import-")
	if err != nil {
		return Template{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	checkout := filepath.Join(tmpDir, name)
	if err := gitClone(ctx, m.Stderr, url, "", checkout); err != nil {
		return Template{}, err
	}
	tmpl, err := loadTemplate(name, checkout, os.DirFS(checkout))
	if err != nil {
		return Template{}, err
	}
	commit, err := git(ctx, checkout, nil, "rev-parse", "HEAD")
	if err != nil {
		return Template{}, err
	}
	pending := TemplateImport{Template: tmpl, URL: url, Commit: strings.TrimSpace(commit), Dir: checkout}
	err = tmpl.walk(func(name string, _ fs.FileInfo) error {
		if strings.HasPrefix(name, MetaDirName+"/") && path.Base(strings.TrimSuffix(name, templateSuffix)) != "repos.lst" {
			pending.Code = append(pending.Code, name)
		}
		return nil
	})
	if err != nil {
		return Template{}, err
	}
	ok, err := confirm(pending)
	if err != nil {
		return Template{}, err
	}
	if !ok {
		return Template{}, ErrAborted
	}
	if err := os.Rename(checkout, dest); err != nil {
		return Template{}, err
	}
	return m.Template(name)
}

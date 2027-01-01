package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

// AdoptOptions are the options of Adopt
type AdoptOptions struct {
	Name        string
	Directory   string // existing directory
	Description string
	Repos       []Repo // content of .workspace/repos.lst, see FindRepos
}

// Adopt turns an existing directory into a workspace. Only the metadata
// directory is added, no template is applied and no tasks are executed. If it
// fails the metadata is removed again.
func (m *Manager) Adopt(ctx context.Context, opts AdoptOptions) (Workspace, error) {
	if err := ValidateName(opts.Name); err != nil {
		return Workspace{}, err
	}
	if _, err := os.Lstat(filepath.Join(m.RegistryDir, opts.Name)); err == nil {
		return Workspace{}, fmt.Errorf("workspace %s: %w", opts.Name, ErrExists)
	}
	repos, err := formatRepos(opts.Repos)
	if err != nil {
		return Workspace{}, err
	}
	dir, err := existingDir(opts.Directory)
	if err != nil {
		return Workspace{}, err
	}
	ws := Workspace{Name: opts.Name, Dir: dir}
	// fails if it exists, so what is removed below is always our own
	if err := os.Mkdir(ws.MetaPath(), 0o750); err != nil {
		if errors.Is(err, fs.ErrExist) {
			err = fmt.Errorf("%s: %w", ws.MetaPath(), ErrExists)
		}
		return Workspace{}, err
	}
	if err := m.adopt(ctx, ws, opts.Description, repos); err != nil {
		return Workspace{}, errors.Join(err, os.RemoveAll(ws.MetaPath()))
	}
	return ws, nil
}

func (m *Manager) adopt(ctx context.Context, ws Workspace, description, repos string) error {
	if err := writeDefaults(ws); err != nil {
		return err
	}
	if err := os.WriteFile(ws.MetaPath("repos.lst"), []byte(repos), 0o600); err != nil {
		return err
	}
	config, err := Config{
		Name:        ws.Name,
		Description: description,
		Version:     ConfigVersion{Workspace: m.Version},
	}.marshal()
	if err != nil {
		return err
	}
	if err := os.WriteFile(ws.MetaPath("config.yaml"), config, 0o600); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(ws.Dir, ".git")); err == nil {
		if err := excludeMeta(ctx, ws.Dir); err != nil {
			return err
		}
	}
	return m.register(ws)
}

// existingDir returns the absolute path of dir without symbolic links
func existingDir(dir string) (string, error) {
	if dir == "" {
		return "", errors.New("no directory given")
	}
	dir, err := expandHome(dir)
	if err != nil {
		return "", err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return "", err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	if strings.ContainsAny(dir, "\r\n") {
		return "", fmt.Errorf("invalid directory %q", dir)
	}
	return dir, nil
}

// excludeMeta hides the metadata directory from the repository in dir
func excludeMeta(ctx context.Context, dir string) error {
	// dir can also be a worktree or a submodule
	path, err := git(ctx, dir, nil, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	path = strings.TrimSuffix(path, "\n")
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	line := "/" + MetaDirName + "/"
	content, err := os.ReadFile(path) // #nosec G304 - reported by git
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if slices.Contains(strings.Split(string(content), "\n"), line) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 - reported by git
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(fh, "\n%s\n", line)
	return errors.Join(err, fh.Close())
}

// formatRepos returns the content of repos.lst. It fails if reading it would
// not give the same repositories.
func formatRepos(repos []Repo) (string, error) {
	var out strings.Builder
	out.WriteString("# path;url[;branch]\n")
	for _, repo := range repos {
		out.WriteString(repo.Path + ";" + repo.URL)
		if repo.Branch != "" {
			out.WriteString(";" + repo.Branch)
		}
		out.WriteString("\n")
	}
	parsed, err := ParseRepos(strings.NewReader(out.String()))
	if err != nil {
		return "", fmt.Errorf("repositories: %w", err)
	}
	if len(parsed) != len(repos) {
		return "", errors.New("repositories: a path or url cannot be stored in repos.lst")
	}
	for indx, repo := range repos {
		repo.Path = filepath.Clean(repo.Path)
		if parsed[indx] != repo {
			return "", fmt.Errorf("repositories: %q cannot be stored in repos.lst", repo.Path)
		}
	}
	return out.String(), nil
}

// FindRepos returns the git repositories below dir, with the URL of their
// remote "origin", and the paths of those that have none. Submodules,
// worktrees, repositories inside another repository (except the one in dir
// itself) and hidden directories are left out.
func FindRepos(ctx context.Context, dir string) (repos []Repo, withoutOrigin []string, err error) {
	if dir, err = existingDir(dir); err != nil {
		return nil, nil, err
	}
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == dir {
				return err
			}
			log.Warnf("not searched for repositories: %s", err)
			return nil
		}
		if !entry.IsDir() || path == dir {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") {
			return fs.SkipDir
		}
		info, err := os.Lstat(filepath.Join(path, ".git"))
		if err != nil {
			return nil
		}
		if !info.IsDir() { // submodule or worktree
			return fs.SkipDir
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		url, err := git(ctx, path, nil, "config", "--get", "remote.origin.url")
		if url = strings.TrimSpace(url); err != nil || url == "" {
			withoutOrigin = append(withoutOrigin, rel)
		} else {
			repos = append(repos, Repo{Path: rel, URL: url})
		}
		return fs.SkipDir
	})
	return repos, withoutOrigin, err
}

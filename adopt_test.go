package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFindReposAndAdopt(t *testing.T) {
	m, home := testManager(t)
	source := newRepo(t)
	dir := filepath.Join(home, "project")
	runGit(t, home, "clone", "-q", source, dir) // the directory itself is a repository
	for _, path := range []string{"work/one", "two", "two/inside", ".hidden/three"} {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o750))
		runGit(t, dir, "clone", "-q", source, path)
	}
	runGit(t, dir, "init", "-q", "local")
	runGit(t, filepath.Join(dir, "two"), "worktree", "add", "-q", filepath.Join(dir, "tree"))
	before := runGit(t, dir, "status", "--porcelain")

	repos, without, err := FindRepos(t.Context(), dir)
	must(t, err)
	want := []Repo{{Path: "two", URL: source}, {Path: "work/one", URL: source}}
	if !reflect.DeepEqual(repos, want) {
		t.Errorf("repos = %v, want %v", repos, want)
	}
	if !reflect.DeepEqual(without, []string{"local"}) {
		t.Errorf("without origin = %v", without)
	}

	// registered without symbolic links
	link := filepath.Join(home, "link")
	must(t, os.Symlink(dir, link))
	ws, err := m.Adopt(t.Context(), AdoptOptions{Name: "project", Directory: link, Description: "text", Repos: repos})
	must(t, err)
	if ws.Dir != dir {
		t.Errorf("Dir = %s, want %s", ws.Dir, dir)
	}
	got, err := m.Get("project")
	must(t, err)
	must(t, got.Check())
	if cfg, _ := got.Config(); cfg.Description != "text" || cfg.Version.Workspace != "1.2.3" {
		t.Errorf("Config = %+v", cfg)
	}
	if listed, err := got.Repos(); err != nil || !reflect.DeepEqual(listed, want) {
		t.Errorf("Repos = %v, %v", listed, err)
	}
	if !exists(got.MetaPath("bin", "activate")) {
		t.Error("no activate script")
	}
	if after := runGit(t, dir, "status", "--porcelain"); after != before {
		t.Errorf("git status changed from %q to %q", before, after)
	}
	results, err := m.Update(t.Context(), got)
	must(t, err)
	for _, result := range results {
		// "two" is dirty because of the repository inside it
		if result.Action != ActionUpToDate && (result.Path != "two" || result.Action != ActionSkipped) {
			t.Errorf("%s: %s %s", result.Path, result.Action, result.Reason)
		}
	}
}

func TestAdoptWorktree(t *testing.T) {
	m, home := testManager(t)
	dir := filepath.Join(home, "tree")
	runGit(t, newRepo(t), "worktree", "add", "-q", dir)
	_, err := m.Adopt(t.Context(), AdoptOptions{Name: "tree", Directory: dir})
	must(t, err)
	if out := runGit(t, dir, "status", "--porcelain"); out != "" {
		t.Errorf("status = %q", out)
	}
}

// Whatever goes wrong, the directory stays as it was.
func TestAdoptFailures(t *testing.T) {
	m, home := testManager(t)
	dir := filepath.Join(home, "dir")
	write(t, filepath.Join(dir, "file"), "content", 0o600)
	write(t, filepath.Join(home, "used", MetaDirName, "mine"), "content", 0o600)
	_, err := m.Adopt(t.Context(), AdoptOptions{Name: "taken", Directory: t.TempDir()})
	must(t, err)

	tests := map[string]AdoptOptions{
		"bad name":       {Name: "a/b", Directory: dir},
		"registered":     {Name: "taken", Directory: dir},
		"no directory":   {Name: "x"},
		"missing":        {Name: "x", Directory: filepath.Join(home, "missing")},
		"a file":         {Name: "x", Directory: filepath.Join(dir, "file")},
		"has metadata":   {Name: "x", Directory: filepath.Join(home, "used")},
		"path outside":   {Name: "x", Directory: dir, Repos: []Repo{{Path: "../y", URL: "u"}}},
		"path separator": {Name: "x", Directory: dir, Repos: []Repo{{Path: "a;b", URL: "u"}}},
		"path comment":   {Name: "x", Directory: dir, Repos: []Repo{{Path: "#a", URL: "u"}}},
		"url newline":    {Name: "x", Directory: dir, Repos: []Repo{{Path: "a", URL: "u\nb;c"}}},
	}
	for name, opts := range tests {
		if _, err := m.Adopt(t.Context(), opts); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if exists(filepath.Join(dir, MetaDirName)) || exists(filepath.Join(m.RegistryDir, "x")) {
		t.Error("leftovers")
	}
	if !exists(filepath.Join(home, "used", MetaDirName, "mine")) {
		t.Error("existing metadata removed")
	}

	// registering is the last step
	m.RegistryDir = filepath.Join(dir, "file")
	if _, err := m.Adopt(t.Context(), AdoptOptions{Name: "x", Directory: dir}); err == nil {
		t.Error("no error for an unusable registry")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestAdoptExists(t *testing.T) {
	m, home := testManager(t)
	must(t, os.MkdirAll(filepath.Join(home, "d", MetaDirName), 0o750))
	_, err := m.Adopt(t.Context(), AdoptOptions{Name: "d", Directory: filepath.Join(home, "d")})
	if !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), MetaDirName) {
		t.Errorf("error = %v", err)
	}
}

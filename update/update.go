// Package update replaces the binaries of an application with those of its
// latest release on GitHub. It is the mechanism of "tmux-project update", with
// the repository as a parameter so it can be used by more applications.
package update

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	log "github.com/sirupsen/logrus"
)

// Updater updates an application released as
// <name>.<version>.<os>.<arch>.tar.gz with a matching .sha256 file
type Updater struct {
	Owner   string // owner of the GitHub repository
	Repo    string // name of the GitHub repository
	Current string // running version

	// InstallDir is where the binaries are replaced, by default the directory
	// of the running executable
	InstallDir string

	// ReleaseURL is the endpoint describing the latest release, by default
	// that of the GitHub API
	ReleaseURL string
}

// Execute installs the latest release if it is newer than the running version.
// With force it is always installed.
func (u Updater) Execute(force bool) error {
	if u.ReleaseURL == "" {
		u.ReleaseURL = fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", u.Owner, u.Repo)
	}
	release, err := getLatestRelease(u.ReleaseURL)
	if err != nil {
		return fmt.Errorf("failed to check for updates: %w", err)
	}

	if !force {
		current, ok := parseVersion(u.Current)
		if !ok {
			return fmt.Errorf("running development build %s, use --force to install %s", u.Current, release.TagName)
		}
		latest, ok := parseVersion(release.TagName)
		if !ok {
			return fmt.Errorf("cannot parse version of latest release %s", release.TagName)
		}
		if compareVersions(current, latest) >= 0 {
			log.Infof("already running the latest version (%s)", u.Current)
			return nil
		}
	}

	archive, checksum, err := findAssets(release, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}

	if u.InstallDir == "" {
		execPath, err := os.Executable()
		if err != nil {
			return fmt.Errorf("failed to get executable path: %w", err)
		}
		u.InstallDir = filepath.Dir(execPath)
	}

	log.Infof("updating %s to %s", u.Current, release.TagName)
	return Install(archive.BrowserDownloadURL, checksum.BrowserDownloadURL, u.InstallDir)
}

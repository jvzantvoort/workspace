package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestExecute(t *testing.T) {
	archive := buildArchive(t, map[string]string{"./app": "new"})
	sum := sha256.Sum256(archive)
	files := serve(t, archive, hex.EncodeToString(sum[:]))
	name := "app.1.1.0." + runtime.GOOS + "." + runtime.GOARCH + ".tar.gz"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(GitHubRelease{TagName: "v1.1.0", Assets: []GitHubAsset{
			{Name: name, BrowserDownloadURL: files.URL + "/archive.tar.gz"},
			{Name: name + ".sha256", BrowserDownloadURL: files.URL + "/archive.tar.gz.sha256"},
		}})
	}))
	defer api.Close()

	tests := []struct {
		current string
		force   bool
		want    string
		wantErr bool
	}{
		{current: "v1.0.0", want: "new"},
		{current: "v1.1.0", want: "old"},
		{current: "v1.2.0", want: "old"},
		{current: "v1.1.0", force: true, want: "new"},
		{current: "v1.0.0-3-gabcdef", want: "old", wantErr: true},
		{current: "dev", force: true, want: "new"},
	}
	for _, tt := range tests {
		dir := t.TempDir()
		path := filepath.Join(dir, "app")
		if err := os.WriteFile(path, []byte("old"), 0755); err != nil {
			t.Fatal(err)
		}
		err := Updater{Current: tt.current, InstallDir: dir, ReleaseURL: api.URL}.Execute(tt.force)
		if (err != nil) != tt.wantErr {
			t.Errorf("%s: Execute(%v) error = %v", tt.current, tt.force, err)
		}
		if got, _ := os.ReadFile(path); string(got) != tt.want {
			t.Errorf("%s: installed %q, want %q", tt.current, got, tt.want)
		}
	}
}

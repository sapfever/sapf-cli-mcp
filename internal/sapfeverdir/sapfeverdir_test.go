// SPDX-License-Identifier: Apache-2.0

package sapfeverdir

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func home(h string, err error) func() (string, error) {
	return func() (string, error) { return h, err }
}

func TestResolverTable(t *testing.T) {
	cases := []struct {
		name    string
		r       Resolver
		want    string
		wantErr string
	}{
		{"override unix absolute", Resolver{Getenv: env(map[string]string{"SAPFEVER_DIR": "/data/u1/.sapfever", "HOME": "/h"}), UserHomeDir: home("/uh", nil)}, "/data/u1/.sapfever", ""},
		{"override beats HOME", Resolver{Getenv: env(map[string]string{"SAPFEVER_DIR": "/x/reg", "HOME": "/h"}), UserHomeDir: home("/uh", nil)}, "/x/reg", ""},
		{"override with spaces", Resolver{Getenv: env(map[string]string{"SAPFEVER_DIR": "/data/my records/.sapfever"}), UserHomeDir: home("/uh", nil)}, "/data/my records/.sapfever", ""},
		{"unset uses HOME", Resolver{Getenv: env(map[string]string{"HOME": "/h"}), UserHomeDir: home("/uh", nil)}, "/h/.sapfever", ""},
		{"empty override uses HOME", Resolver{Getenv: env(map[string]string{"SAPFEVER_DIR": "", "HOME": "/h"}), UserHomeDir: home("/uh", nil)}, "/h/.sapfever", ""},
		{"HOME unset uses UserHomeDir", Resolver{Getenv: env(nil), UserHomeDir: home("/uh", nil)}, "/uh/.sapfever", ""},
		{"relative override refused", Resolver{Getenv: env(map[string]string{"SAPFEVER_DIR": "reg/.sapfever", "HOME": "/h"}), UserHomeDir: home("/uh", nil)}, "", "SAPFEVER_DIR must be an absolute path"},
		{"dot-relative override refused", Resolver{Getenv: env(map[string]string{"SAPFEVER_DIR": "./reg"}), UserHomeDir: home("/uh", nil)}, "", "SAPFEVER_DIR"},
		{"tilde not expanded (relative)", Resolver{Getenv: env(map[string]string{"SAPFEVER_DIR": "~/.sapfever"}), UserHomeDir: home("/uh", nil)}, "", "SAPFEVER_DIR"},
		{"no home at all", Resolver{Getenv: env(nil), UserHomeDir: home("", errors.New("none"))}, "", "could not determine the home folder"},
		// Windows semantics (pure logic, runs on every OS)
		{"win HOME unset USERPROFILE only", Resolver{Windows: true, Getenv: env(map[string]string{"USERPROFILE": `C:\Work\me`}), UserHomeDir: home("", errors.New("none"))}, `C:\Work\me\.sapfever`, ""},
		{"win UserHomeDir (USERPROFILE) used", Resolver{Windows: true, Getenv: env(nil), UserHomeDir: home(`C:\Work\me`, nil)}, `C:\Work\me\.sapfever`, ""},
		{"win drive-letter override", Resolver{Windows: true, Getenv: env(map[string]string{"SAPFEVER_DIR": `D:\data\dev workdir\7\.sapfever`}), UserHomeDir: home("", errors.New("none"))}, `D:\data\dev workdir\7\.sapfever`, ""},
		{"win drive-letter forward slashes", Resolver{Windows: true, Getenv: env(map[string]string{"SAPFEVER_DIR": `D:/data/7/.sapfever`})}, `D:/data/7/.sapfever`, ""},
		{"win UNC override", Resolver{Windows: true, Getenv: env(map[string]string{"SAPFEVER_DIR": `\\srv\share\records`})}, `\\srv\share\records`, ""},
		{"win drive-relative refused", Resolver{Windows: true, Getenv: env(map[string]string{"SAPFEVER_DIR": `D:records`})}, "", "SAPFEVER_DIR"},
		{"win rooted without drive refused", Resolver{Windows: true, Getenv: env(map[string]string{"SAPFEVER_DIR": `\records`})}, "", "SAPFEVER_DIR"},
		{"win relative refused", Resolver{Windows: true, Getenv: env(map[string]string{"SAPFEVER_DIR": `records\x`})}, "", "SAPFEVER_DIR"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.r.Dir()
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("want error containing %q, got %q, %v", c.wantErr, got, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := c.want
			if c.r.Windows == (runtime.GOOS == "windows") {
				want = filepath.Clean(want)
			}
			if got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		})
	}
}

func TestEnsureCreatesMissingFolder(t *testing.T) {
	d := filepath.Join(t.TempDir(), "a", "b", ".sapfever")
	t.Setenv(EnvVar, d)
	got, err := Ensure()
	if err != nil || got != d {
		t.Fatalf("Ensure = %q, %v", got, err)
	}
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}
}

func TestEnsureUnwritableIsClearErrorNoPanic(t *testing.T) {
	// A regular file in the way makes MkdirAll fail on every OS (no chmod/root dependence).
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvVar, filepath.Join(blocker, "sub", ".sapfever"))
	_, err := Ensure()
	if err == nil || !strings.Contains(err.Error(), "records folder") {
		t.Fatalf("want clear error, got %v", err)
	}
}

func TestEnsureRelativeRefusedBeforeCreating(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(EnvVar, "rel")
	if _, err := Ensure(); err == nil || !strings.Contains(err.Error(), EnvVar) {
		t.Fatalf("want error naming %s, got %v", EnvVar, err)
	}
	if _, err := os.Stat("rel"); err == nil {
		t.Fatal("relative folder must not be created")
	}
}

func TestDisplayFollowsOverride(t *testing.T) {
	d := filepath.Join(t.TempDir(), "reg")
	t.Setenv(EnvVar, d)
	if Display() != d || !Overridden() {
		t.Fatalf("Display=%q Overridden=%v", Display(), Overridden())
	}
	t.Setenv(EnvVar, "")
	t.Setenv("HOME", "/some/home")
	if Overridden() {
		t.Fatal("empty must not count as set")
	}
	if got, want := Display(), filepath.Join("/some/home", ".sapfever"); got != want {
		t.Fatalf("Display=%q want %q", got, want)
	}
}

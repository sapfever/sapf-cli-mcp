// SPDX-License-Identifier: Apache-2.0

package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const manifestPath = "../../scripts/gates/abap-framework-manifest.txt"

func readManifest(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	m := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) != 2 {
			t.Fatalf("bad manifest line %q", l)
		}
		m[f[1]] = f[0]
	}
	return m
}

// The embedded source, the manifest and the file on disk agree, file by file.
func TestRegistryMatchesManifestAndDisk(t *testing.T) {
	man := readManifest(t)
	seen := map[string]bool{}
	for _, o := range Objects() {
		want, ok := man[o.Path]
		if !ok {
			t.Errorf("%s (%s) is not in the manifest", o.Key, o.Path)
			continue
		}
		seen[o.Path] = true
		if got := o.SHA256(); got != want {
			t.Errorf("%s: embedded sha256 %s differs from the manifest %s (run scripts/gen-abap-manifest.sh and review)", o.Key, got, want)
		}
		disk, err := os.ReadFile(filepath.Join("../..", o.Path))
		if err != nil {
			t.Errorf("%s: %v", o.Path, err)
			continue
		}
		h := sha256.Sum256(disk)
		if hex.EncodeToString(h[:]) != want {
			t.Errorf("%s: file on disk differs from the manifest", o.Path)
		}
	}
	for p := range man {
		if !seen[p] {
			t.Errorf("manifest lists %s, which is not in the registry", p)
		}
	}
}

// No ABAP or DDIC source exists in the tree outside the manifest.
func TestNoSourceOutsideTheManifest(t *testing.T) {
	man := readManifest(t)
	re := regexp.MustCompile(`(?i)\.(abap|ddl\.txt|ttyp\.txt|abap\.txt|clas\.abap|intf\.abap)$`)
	root := "../.."
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if !d.IsDir() && re.MatchString(rel) {
			if _, ok := man[rel]; !ok {
				t.Errorf("%s is ABAP or DDIC source but not in the manifest", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Keys are unique and Find is case-insensitive.
func TestKeysAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, o := range Objects() {
		k := strings.ToUpper(o.Key)
		if seen[k] {
			t.Errorf("duplicate key %s", o.Key)
		}
		seen[k] = true
		if f, ok := Find(strings.ToLower(o.Key)); !ok || f.Path != o.Path {
			t.Errorf("Find(%q) failed", o.Key)
		}
	}
}

// Nothing that looks like a tool is part of the framework.
func TestNoToolSources(t *testing.T) {
	for _, o := range Objects() {
		if strings.HasPrefix(o.Name, "ZCL_SF_") || strings.HasPrefix(o.Name, "ZSF_") {
			t.Errorf("%s looks like a tool", o.Name)
		}
		if regexp.MustCompile(`(?im)^\s*REPORT\s+ZSF_D[TR]_`).MatchString(o.Source) {
			t.Errorf("%s contains a tool program", o.Key)
		}
	}
}

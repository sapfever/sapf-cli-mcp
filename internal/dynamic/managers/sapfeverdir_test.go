// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"os"
	"path/filepath"
	"testing"
)

// NewRuntimeManager("") resolves its records folder through SAPFEVER_DIR and creates it.
func TestRuntimeManagerConfigDir(t *testing.T) {
	reg := filepath.Join(t.TempDir(), "x", ".sapfever")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SAPFEVER_DIR", reg)
	rm := NewRuntimeManager(nil, "", nil)
	if got, err := rm.GetConfigDir(); err != nil || got != reg {
		t.Fatalf("GetConfigDir = %q, %v; want %q", got, err, reg)
	}
	if st, err := os.Stat(reg); err != nil || !st.IsDir() {
		t.Fatalf("records folder not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".sapfever")); err == nil {
		t.Fatal("nothing may be created under $HOME/.sapfever")
	}
}

// Unset: unchanged default, <HOME>/.sapfever.
func TestRuntimeManagerConfigDirDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SAPFEVER_DIR", "")
	rm := NewRuntimeManager(nil, "", nil)
	if got, _ := rm.GetConfigDir(); got != filepath.Join(home, ".sapfever") {
		t.Fatalf("default GetConfigDir = %q", got)
	}
}

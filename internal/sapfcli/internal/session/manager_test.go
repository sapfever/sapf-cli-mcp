// SPDX-License-Identifier: Apache-2.0

package session

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

const compatFile = `{
  "x_top_key": "lic",
  "systems": {"ECC": {"host": "h", "sysnr": "00", "x_future": [1, 2]}, "PUB": {"base_url": "https://x", "x_other": "/old"}},
  "default_system": "ECC",
  "cli": {"output": "table"},
  "x_future_top": {"a": 1}
}`

func setup(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	p := filepath.Join(home, ".sapfever-cli.json")
	if err := os.WriteFile(p, []byte(compatFile), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func keys(t *testing.T, p string) map[string]json.RawMessage {
	t.Helper()
	b, _ := os.ReadFile(p)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, b)
	}
	return m
}

// E-10: store login used to drop default_system and cli.
func TestLoginKeepsEveryOtherKey(t *testing.T) {
	p := setup(t)
	before := keys(t, p)
	exp := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	if err := SaveSession(&Session{Token: "tok", ExpiresAt: exp, Email: "a@b.c", UserID: 7}); err != nil {
		t.Fatal(err)
	}
	after := keys(t, p)
	for _, k := range []string{"x_top_key", "systems", "default_system", "cli", "x_future_top"} {
		if !bytes.Equal(compactJSON(t, before[k]), compactJSON(t, after[k])) {
			t.Errorf("login changed %q:\n before %s\n after  %s", k, before[k], after[k])
		}
	}
	if _, ok := after["session"]; !ok {
		t.Fatal("session not stored")
	}
	s, err := LoadSession()
	if err != nil || s.Token != "tok" || s.Email != "a@b.c" || s.UserID != 7 {
		t.Errorf("round trip: %+v %v", s, err)
	}

	// Logout removes the session and nothing else.
	if err := DeleteSession(); err != nil {
		t.Fatal(err)
	}
	after = keys(t, p)
	if _, ok := after["session"]; ok {
		t.Error("session still present after logout")
	}
	for _, k := range []string{"x_top_key", "systems", "default_system", "cli", "x_future_top"} {
		if !bytes.Equal(compactJSON(t, before[k]), compactJSON(t, after[k])) {
			t.Errorf("logout changed %q", k)
		}
	}
	if _, err := LoadSession(); err == nil {
		t.Error("no session expected after logout")
	}
}

func TestLogoutWithoutSessionWritesNothing(t *testing.T) {
	p := setup(t)
	before, _ := os.ReadFile(p)
	if err := DeleteSession(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Error("logout with no session must not rewrite the file")
	}
}

func TestLoginCreatesAPrivateFileWhenMissing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := SaveSession(&Session{Token: "t", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(home, ".sapfever-cli.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no Unix permission bits: the check applies where they exist.
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}

func compactJSON(t *testing.T, raw json.RawMessage) []byte {
	t.Helper()
	var b bytes.Buffer
	if len(raw) == 0 {
		return nil
	}
	if err := json.Compact(&b, raw); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// SPDX-License-Identifier: Apache-2.0

package cliconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// compat is the shape of a real file plus keys no current binary knows.
const compat = `{
  "x_top_key": "value1",
  "systems": {
    "ECC": {"host": "sap1.example.com", "sysnr": "00", "system_id": "DEV", "user": "u", "pass": "p&<q>", "lang": "EN", "saprouter": "/H/x/S/3299/H/", "x_future": {"a": [1, 2, 3]}},
    "PUB": {"base_url": "https://sap.example.com", "system_id": "DEV", "user": "u", "pass": "p", "query_params": {"sap-client": "801", "saml2": "disabled"}, "x_other": "/old", "csrf_required": true, "auth_method": "basic"}
  },
  "default_system": "ECC",
  "cli": {"output": "table", "extra": null},
  "session": {"token": "tok", "expires_at": "2030-01-01T00:00:00Z", "email": "a@b.c", "user_id": 7},
  "edition_leftover": "public",
  "x_future_top": {"deep": {"big": 12345678901234567890}}
}`

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), ".sapfever-cli.json")
	if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	return p
}

func asMap(t *testing.T, b []byte) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, b)
	}
	return m
}

// onlyDifference asserts a semantic diff of exactly the named top-level keys.
func onlyDifference(t *testing.T, before, after []byte, changed ...string) {
	t.Helper()
	b, a := asMap(t, before), asMap(t, after)
	want := map[string]bool{}
	for _, k := range changed {
		want[k] = true
	}
	seen := map[string]bool{}
	for k := range b {
		seen[k] = true
	}
	for k := range a {
		seen[k] = true
	}
	for k := range seen {
		bj, _ := json.Marshal(b[k])
		aj, _ := json.Marshal(a[k])
		same := bytes.Equal(bj, aj)
		if want[k] && same {
			t.Errorf("key %q should have changed", k)
		}
		if !want[k] && !same {
			t.Errorf("key %q changed but must not:\n before %s\n after  %s", k, bj, aj)
		}
	}
}

func TestEveryWriterKeepsEveryOtherKey(t *testing.T) {
	type step struct {
		name    string
		fn      func(top *Doc) error
		changed []string
	}
	steps := []step{
		{"set-default", func(top *Doc) error { return top.Set("default_system", "PUB") }, []string{"default_system"}},
		{"set a top-level key", func(top *Doc) error { return top.Set("x_top_key", "new-key") }, []string{"x_top_key"}},
		{"store login", func(top *Doc) error {
			return top.Set("session", map[string]interface{}{"token": "t2", "email": "x@y.z"})
		}, []string{"session"}},
		{"store logout", func(top *Doc) error { top.Delete("session"); return nil }, []string{"session"}},
		{"add-system", func(top *Doc) error {
			sys, err := top.Sub("systems")
			if err != nil {
				return err
			}
			if err := sys.Set("NEW-001", map[string]string{"host": "h", "sysnr": "01"}); err != nil {
				return err
			}
			return top.SetDoc("systems", sys)
		}, []string{"systems"}},
		{"remove-system", func(top *Doc) error {
			sys, err := top.Sub("systems")
			if err != nil {
				return err
			}
			sys.Delete("ECC")
			return top.SetDoc("systems", sys)
		}, []string{"systems"}},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			p := write(t, compat)
			before, _ := os.ReadFile(p)
			if err := Update(p, s.fn); err != nil {
				t.Fatal(err)
			}
			after, _ := os.ReadFile(p)
			onlyDifference(t, before, after, s.changed...)
		})
	}
}

// Unknown keys inside a system entry survive adding and removing OTHER systems,
// and a Merge into the same entry.
func TestUnknownKeysInsideSystemEntries(t *testing.T) {
	p := write(t, compat)
	if err := Update(p, func(top *Doc) error {
		sys, _ := top.Sub("systems")
		if err := sys.Set("NEW-001", map[string]string{"host": "h"}); err != nil {
			return err
		}
		sys.Delete("PUB")
		return top.SetDoc("systems", sys)
	}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	m := asMap(t, after)
	ecc := m["systems"].(map[string]interface{})["ECC"].(map[string]interface{})
	if _, ok := ecc["x_future"]; !ok || ecc["pass"] != "p&<q>" {
		t.Errorf("ECC changed: %v", ecc)
	}

	// Merge changes one key and keeps the entry's other keys, including unknown ones.
	if err := Update(p, func(top *Doc) error {
		sys, _ := top.Sub("systems")
		if err := sys.Merge("ECC", map[string]string{"description": "primary"}); err != nil {
			return err
		}
		return top.SetDoc("systems", sys)
	}); err != nil {
		t.Fatal(err)
	}
	after, _ = os.ReadFile(p)
	ecc = asMap(t, after)["systems"].(map[string]interface{})["ECC"].(map[string]interface{})
	if ecc["description"] != "primary" || ecc["x_future"] == nil || ecc["host"] != "sap1.example.com" {
		t.Errorf("merge lost keys: %v", ecc)
	}
}

func TestOrderAndValuesSurvive(t *testing.T) {
	p := write(t, compat)
	if err := Update(p, func(top *Doc) error { return top.Set("default_system", "PUB") }); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	top, err := Parse(after)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"x_top_key", "systems", "default_system", "cli", "session", "edition_leftover", "x_future_top"}
	if got := strings.Join(top.Keys(), ","); got != strings.Join(want, ",") {
		t.Errorf("order\n got %s\nwant %s", got, strings.Join(want, ","))
	}
	// A big integer and a null survive untouched (raw values, no float round trip).
	if !strings.Contains(string(after), "12345678901234567890") || !strings.Contains(string(after), `"extra": null`) {
		t.Errorf("raw values changed:\n%s", after)
	}
	if !strings.HasSuffix(string(after), "}\n") || !strings.Contains(string(after), "\n  \"systems\": {\n    \"ECC\": {") {
		t.Errorf("not two-space indented:\n%s", after)
	}
}

// E-03: a no-change update does not touch the file at all.
func TestNoChangeWritesNothing(t *testing.T) {
	p := write(t, compat)
	before, _ := os.ReadFile(p)
	st1, _ := os.Stat(p)
	if err := Update(p, func(top *Doc) error {
		_ = top.Set("default_system", "ECC") // same value
		top.Delete("does-not-exist")
		_, _ = top.Sub("systems")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	st2, _ := os.Stat(p)
	if !bytes.Equal(before, after) || !st2.ModTime().Equal(st1.ModTime()) {
		t.Error("a no-op update must not rewrite the file")
	}
}

func TestSameValueDifferentWhitespaceIsNotAChange(t *testing.T) {
	p := write(t, `{"cli":{"a":1},"default_system":"X"}`)
	before, _ := os.ReadFile(p)
	if err := Update(p, func(top *Doc) error { return top.SetRaw2("cli", `{ "a" : 1 }`) }); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Error("equal JSON must not rewrite the file")
	}
}

// SetRaw2 is a test helper: SetRaw with a string.
func (d *Doc) SetRaw2(key, raw string) error { d.SetRaw(key, json.RawMessage(raw)); return nil }

func TestModeIsKeptAndNewFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	p := write(t, compat) // 0640
	if err := Update(p, func(top *Doc) error { return top.Set("default_system", "PUB") }); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, want 0640", st.Mode().Perm())
	}
	newPath := filepath.Join(t.TempDir(), "new.json")
	if err := Update(newPath, func(top *Doc) error { return top.Set("x_top_key", "k") }); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(newPath); st.Mode().Perm() != 0o600 {
		t.Errorf("new file mode %v, want 0600", st.Mode().Perm())
	}
	b, _ := os.ReadFile(newPath)
	if m := asMap(t, b); len(m) != 1 || m["x_top_key"] != "k" {
		t.Errorf("a new file holds only the keys set: %s", b)
	}
}

func TestSymlinkedConfigIsWrittenThrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges")
	}
	real := write(t, compat)
	link := filepath.Join(t.TempDir(), ".sapfever-cli.json")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("symlink:", err)
	}
	if err := Update(link, func(top *Doc) error { return top.Set("default_system", "PUB") }); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a regular file")
	}
	b, _ := os.ReadFile(real)
	if !strings.Contains(string(b), `"default_system": "PUB"`) {
		t.Errorf("the target was not updated:\n%s", b)
	}
}

func TestFailureLeavesTheFileAndNoTempFiles(t *testing.T) {
	p := write(t, compat)
	before, _ := os.ReadFile(p)
	boom := errors.New("boom")
	if err := Update(p, func(top *Doc) error { _ = top.Set("default_system", "X"); return boom }); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Error("a failed update changed the file")
	}
	// A value that cannot be rendered also fails without touching the file.
	if err := Update(p, func(top *Doc) error { top.SetRaw("bad", json.RawMessage("{not json")); return nil }); err == nil {
		t.Error("an invalid raw value must fail")
	}
	after, _ = os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Error("a failed render changed the file")
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("leftover temp file %s", e.Name())
		}
	}
}

func TestInvalidFileIsNeverOverwritten(t *testing.T) {
	for name, content := range map[string]string{
		"truncated": `{"systems": {"A": {`,
		"array":     `[1,2]`,
		"trailing":  `{"a":1} {"b":2}`,
		"text":      `hello`,
	} {
		t.Run(name, func(t *testing.T) {
			p := write(t, content)
			err := Update(p, func(top *Doc) error { return top.Set("default_system", "X") })
			if err == nil {
				t.Fatal("must fail")
			}
			b, _ := os.ReadFile(p)
			if string(b) != content {
				t.Errorf("the unreadable file was modified: %q", b)
			}
		})
	}
}

func TestMissingAndEmptyFile(t *testing.T) {
	dir := t.TempDir()
	if err := Update(filepath.Join(dir, "a.json"), func(top *Doc) error { return top.Set("x_top_key", "k") }); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.json")
	_ = os.WriteFile(empty, nil, 0o600)
	if err := Update(empty, func(top *Doc) error { return top.Set("x_top_key", "k") }); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(empty)
	if asMap(t, b)["x_top_key"] != "k" {
		t.Errorf("%s", b)
	}
	// Reading a missing file is an empty document, not an error.
	d, err := Read(filepath.Join(dir, "nope.json"))
	if err != nil || len(d.Keys()) != 0 {
		t.Errorf("%v %v", d, err)
	}
}

func TestSubOfNullAndGet(t *testing.T) {
	p := write(t, `{"systems": null, "n": 5}`)
	top, _ := Read(p)
	sys, err := top.Sub("systems")
	if err != nil || len(sys.Keys()) != 0 {
		t.Fatalf("null systems must read as empty: %v %v", sys, err)
	}
	var n int
	if ok, err := top.Get("n", &n); !ok || err != nil || n != 5 {
		t.Errorf("get: %v %v %d", ok, err, n)
	}
	if ok, _ := top.Get("absent", &n); ok {
		t.Error("absent key reported present")
	}
	if _, err := top.Sub("n"); err == nil {
		t.Error("a number is not an object")
	}
}

func TestDuplicateKeyKeepsFirstPositionLastValue(t *testing.T) {
	d, err := Parse([]byte(`{"a":1,"b":2,"a":3}`))
	if err != nil {
		t.Fatal(err)
	}
	var a int
	_, _ = d.Get("a", &a)
	if strings.Join(d.Keys(), ",") != "a,b" || a != 3 {
		t.Errorf("keys %v a=%d", d.Keys(), a)
	}
}

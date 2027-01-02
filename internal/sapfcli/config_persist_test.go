// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const persistCompat = `{
  "x_future_top": "kept",
  "systems": {
    "ECC": {"host": "h", "sysnr": "00", "system_id": "DEV", "user": "u", "pass": "p", "lang": "EN", "x_future": {"a": [1]}},
    "PUB": {"base_url": "https://sap.example.com", "system_id": "DEV", "user": "u", "pass": "p", "query_params": {"saml2": "disabled"}, "x_other": "/old", "csrf_required": true}
  },
  "default_system": "ECC",
  "cli": {"output": "table"},
  "session": {"token": "tok", "email": "a@b.c"},
  "x_future_top": {"deep": 1}
}`

func withConfigFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cfg.json")
	if err := os.WriteFile(p, []byte(persistCompat), 0o600); err != nil {
		t.Fatal(err)
	}
	old := cfgFile
	cfgFile = p
	t.Cleanup(func() { cfgFile = old })
	return p
}

func load(t *testing.T, p string) map[string]json.RawMessage {
	t.Helper()
	b, _ := os.ReadFile(p)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, b)
	}
	return m
}

func same(t *testing.T, a, b json.RawMessage) bool {
	t.Helper()
	var ab, bb bytes.Buffer
	_ = json.Compact(&ab, a)
	_ = json.Compact(&bb, b)
	return bytes.Equal(ab.Bytes(), bb.Bytes())
}

func assertKept(t *testing.T, before, after map[string]json.RawMessage, changed ...string) {
	t.Helper()
	skip := map[string]bool{}
	for _, c := range changed {
		skip[c] = true
	}
	for k := range before {
		if skip[k] {
			continue
		}
		if !same(t, before[k], after[k]) {
			t.Errorf("key %q changed but must not:\n before %s\n after  %s", k, before[k], after[k])
		}
	}
}

// E-10: set-default must keep the store session (it used to drop it).
func TestSetDefaultKeepsSessionAndEverythingElse(t *testing.T) {
	p := withConfigFile(t)
	before := load(t, p)
	if err := persistDefaultSystem("PUB"); err != nil {
		t.Fatal(err)
	}
	after := load(t, p)
	assertKept(t, before, after, "default_system")
	if string(after["default_system"]) != `"PUB"` {
		t.Errorf("default_system %s", after["default_system"])
	}
	if _, ok := after["session"]; !ok {
		t.Error("the store session was dropped")
	}
}

func TestAddSystemOnlyAddsItsEntry(t *testing.T) {
	p := withConfigFile(t)
	before := load(t, p)
	if err := persistAddSystem("NEW-001", SystemInfo{Host: "sap2.example.com", Sysnr: "01", SystemID: "DEV", User: "u", Pass: "p", Lang: "EN"}, false); err != nil {
		t.Fatal(err)
	}
	after := load(t, p)
	assertKept(t, before, after, "systems")
	var sysBefore, sysAfter map[string]json.RawMessage
	_ = json.Unmarshal(before["systems"], &sysBefore)
	_ = json.Unmarshal(after["systems"], &sysAfter)
	if len(sysAfter) != 3 {
		t.Fatalf("want 3 systems, got %d", len(sysAfter))
	}
	for _, k := range []string{"ECC", "PUB"} {
		if !same(t, sysBefore[k], sysAfter[k]) {
			t.Errorf("entry %s changed:\n%s\n%s", k, sysBefore[k], sysAfter[k])
		}
	}
	if string(after["default_system"]) != `"ECC"` {
		t.Errorf("default changed: %s", after["default_system"])
	}
	// Making it the default changes default_system too.
	if err := persistAddSystem("DEF-001", SystemInfo{Host: "h", Sysnr: "02", SystemID: "DEV", User: "u", Pass: "p"}, true); err != nil {
		t.Fatal(err)
	}
	if string(load(t, p)["default_system"]) != `"DEF-001"` {
		t.Error("default_system not set")
	}
}

func TestRemoveSystem(t *testing.T) {
	p := withConfigFile(t)
	before := load(t, p)
	if err := persistRemoveSystem("PUB"); err != nil { // not the default
		t.Fatal(err)
	}
	after := load(t, p)
	assertKept(t, before, after, "systems")
	if string(after["default_system"]) != `"ECC"` {
		t.Errorf("default_system changed: %s", after["default_system"])
	}
	var sys map[string]json.RawMessage
	_ = json.Unmarshal(after["systems"], &sys)
	if _, ok := sys["PUB"]; ok || sys["ECC"] == nil {
		t.Errorf("systems %v", sys)
	}
	// Removing the default blanks default_system (as before) and keeps the rest.
	before = load(t, p)
	if err := persistRemoveSystem("ECC"); err != nil {
		t.Fatal(err)
	}
	after = load(t, p)
	assertKept(t, before, after, "systems", "default_system")
	if string(after["default_system"]) != `""` {
		t.Errorf("default_system %s", after["default_system"])
	}
}

// E-03: nothing is written when nothing changes.
func TestNoOpWritesNothing(t *testing.T) {
	p := withConfigFile(t)
	before, _ := os.ReadFile(p)
	if err := persistDefaultSystem("ECC"); err != nil { // already the default
		t.Fatal(err)
	}
	if err := persistRemoveSystem("NOT-THERE"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Error("a no-op persist rewrote the file")
	}
}

func TestPersistCreatesAMissingFile(t *testing.T) {
	old := cfgFile
	cfgFile = filepath.Join(t.TempDir(), "new.json")
	defer func() { cfgFile = old }()
	if err := persistAddSystem("A-001", SystemInfo{Host: "h", Sysnr: "00", SystemID: "A-001", User: "u", Pass: "p"}, true); err != nil {
		t.Fatal(err)
	}
	m := load(t, cfgFile)
	if m["systems"] == nil || string(m["default_system"]) != `"A-001"` {
		t.Errorf("%v", m)
	}
}

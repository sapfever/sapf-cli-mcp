// SPDX-License-Identifier: Apache-2.0

// Package mock lets sapf-cli and sapf-mcp-server run with no SAP system, no
// SAP NW RFC SDK and no network. It answers tool calls from bundled synthetic
// fixtures (fixtures/*.json). The data is invented; no SAP code or customer
// data is bundled. See fixtures/README.md.
package mock

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed fixtures/*.json
var fixtureFS embed.FS

// ConfigKey and SystemID identify the one fake system of mock mode.
const (
	ConfigKey = "MOCK"
	SystemID  = "MCK"
)

// Parameter describes one tool parameter in a fixture.
type Parameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// ToolDef is the tool a fixture file stands for.
type ToolDef struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Category    string      `json:"category"`
	Version     string      `json:"version"`
	Program     string      `json:"program"`
	Write       bool        `json:"write"`
	Parameters  []Parameter `json:"parameters"`
}

// Message is a SAP message returned with a case.
type Message struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Case is one recorded answer. It applies when every key of Match equals the
// call parameter of the same name (case-insensitive, trimmed).
type Case struct {
	Match    map[string]string `json:"match"`
	Result   json.RawMessage   `json:"result"`
	Messages []Message         `json:"messages"`
}

// Fixture is one fixtures/<tool>.json file.
type Fixture struct {
	Tool  ToolDef `json:"tool"`
	Cases []Case  `json:"cases"`
}

// Fixtures returns every bundled fixture, sorted by tool name.
func Fixtures() ([]Fixture, error) {
	entries, err := fixtureFS.ReadDir("fixtures")
	if err != nil {
		return nil, err
	}
	var out []Fixture
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := fixtureFS.ReadFile("fixtures/" + e.Name())
		if err != nil {
			return nil, err
		}
		var f Fixture
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, fmt.Errorf("fixture %s: %w", e.Name(), err)
		}
		if f.Tool.Name == "" || f.Tool.Program == "" {
			return nil, fmt.Errorf("fixture %s: tool.name and tool.program are required", e.Name())
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tool.Name < out[j].Tool.Name })
	return out, nil
}

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// find returns the first case whose Match fits params.
func (f *Fixture) find(params map[string]string) (*Case, bool) {
	for i := range f.Cases {
		c := &f.Cases[i]
		ok := true
		for k, want := range c.Match {
			got, present := lookup(params, k)
			if !present || norm(got) != norm(want) {
				ok = false
				break
			}
		}
		if ok {
			return c, true
		}
	}
	return nil, false
}

func lookup(params map[string]string, key string) (string, bool) {
	for k, v := range params {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return "", false
}

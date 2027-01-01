// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/backend"
)

func mentions(text, name string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
}

// Every topic names every object of its target, and no object that is not
// part of that target. Both lists come from the registry, which a test keeps
// equal to the manifest.
func TestTopicsMentionExactlyTheirObjects(t *testing.T) {
	for _, tp := range Topics {
		md, err := TopicMarkdown(tp.Slug)
		if err != nil {
			t.Fatalf("%s: %v", tp.Slug, err)
		}
		used := map[string]bool{}
		for _, o := range backend.ForTarget(tp.Target) {
			used[o.Name] = true
			if !mentions(md, o.Name) {
				t.Errorf("%s does not mention %s", tp.Slug, o.Name)
			}
			if !strings.Contains(md, "docs source "+o.Key) {
				t.Errorf("%s does not say how to print %s", tp.Slug, o.Key)
			}
		}
		for _, o := range backend.Objects() {
			if !used[o.Name] && mentions(md, o.Name) {
				t.Errorf("%s mentions %s, which is not part of target %s", tp.Slug, o.Name, tp.Target)
			}
		}
	}
}

// Every manifest object is reachable through `docs source`, byte for byte.
func TestEverySourceIsReachable(t *testing.T) {
	for _, o := range backend.Objects() {
		got, err := Source(o.Key)
		if err != nil || got != o.Source || got == "" {
			t.Errorf("Source(%s): %v", o.Key, err)
		}
	}
	if _, err := Source("ZCL_SF_NOPE"); err == nil {
		t.Error("an unknown object must be an error")
	}
	list := SourceList()
	for _, o := range backend.Objects() {
		if !strings.Contains(list, o.Key+"\t") {
			t.Errorf("docs source --list lacks %s", o.Key)
		}
	}
}

// The install topics are as free of stale and closed terms as the other docs,
// and describe no tool.
func TestTopicsHaveNoStaleOrClosedTerms(t *testing.T) {
	bad := []*regexp.Regexp{
		regexp.MustCompile(`\bRAP\b`), regexp.MustCompile(`(?i)odata|restful|\bxco`),
		regexp.MustCompile(`(?i)licen[cs]e|\btier\b|discover|pricing`),
		regexp.MustCompile(`(?i)orchestrator|dashboard|user_bindings|harness`),
		regexp.MustCompile(`(?i)remote[- ]mcp|streamable|\bsse\b`),
		regexp.MustCompile(`(?i)sapf-license|sapfever\.com|OneDrive|/Users/`),
		regexp.MustCompile(`ZSF_D[TR]_`), regexp.MustCompile(`ZCL_SF_[A-Z]{2,}`),
		regexp.MustCompile(`(?i)my_tool_(cloud|http)|my_inspect_(cloud|http)|free base tools`),
	}
	for _, tp := range Topics {
		md, err := TopicMarkdown(tp.Slug)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(md, "\n") {
			for _, re := range bad {
				if m := re.FindString(line); m != "" {
					t.Errorf("%s line %d: %q", tp.Slug, i+1, m)
				}
			}
			for _, m := range oldBinaryMatches(line) {
				t.Errorf("%s line %d: old binary name %q", tp.Slug, i+1, m)
			}
		}
		if !strings.Contains(md, "store") {
			t.Errorf("%s must say that tools come from the store", tp.Slug)
		}
	}
}

// Slugs are stable and every topic and document is in the JSON list.
func TestEntriesListEverything(t *testing.T) {
	js, err := EntriesJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range Topics {
		if !strings.Contains(js, `"slug": "`+tp.Slug+`"`) {
			t.Errorf("docs list --json lacks %s", tp.Slug)
		}
	}
	if !strings.Contains(js, `"slug": "cli/COMMANDS"`) {
		t.Error("docs list --json lacks cli/COMMANDS")
	}
	want := []string{"install-rfc", "install-http-onprem", "install-http-public"}
	for i, tp := range Topics {
		if tp.Slug != want[i] {
			t.Errorf("topic slug %d = %s, want %s", i, tp.Slug, want[i])
		}
	}
}

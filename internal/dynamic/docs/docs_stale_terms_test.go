// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Guard tests for the embedded customer-facing docs: stale names must not
// creep back in, the viewer must print the right binary name, and no doc may
// make an unverified claim about Public (cloud) systems. Hermetic: reads only
// the embedded FS and calls the viewer's string-returning functions.

var oldBinary = regexp.MustCompile(`(?i)sapfever-cli`)

// oldBinaryMatches returns every case-insensitive "sapfever-cli" in s except
// those immediately followed by ".json": that is the real config file name
// ~/.sapfever-cli.json, which is correct. (RE2 has no lookahead, so the next
// five characters are checked by hand.)
func oldBinaryMatches(s string) []string {
	var out []string
	for _, ix := range oldBinary.FindAllStringIndex(s, -1) {
		if rest := s[ix[1]:]; len(rest) >= 5 && strings.EqualFold(rest[:5], ".json") {
			continue
		}
		out = append(out, s[ix[0]:ix[1]])
	}
	return out
}

func TestOldBinaryNameRule(t *testing.T) {
	if got := oldBinaryMatches("config lives in ~/.sapfever-cli.json and ~/.SAPfever-CLI.JSON"); len(got) != 0 {
		t.Errorf("config file name must pass, got %v", got)
	}
	for _, bad := range []string{"run sapfever-cli docs show", "SAPfever-CLI", "sapfever-cli.jso", "sapfever-cli .json"} {
		if len(oldBinaryMatches(bad)) != 1 {
			t.Errorf("%q must fail", bad)
		}
	}
}

type docRef struct {
	cat  DocCategory
	name string
}

func allDocs(t *testing.T) map[docRef]string {
	t.Helper()
	out := map[docRef]string{}
	for _, c := range ListAllCategories() {
		names, err := ListDocs(c)
		if err != nil {
			t.Fatalf("ListDocs(%s): %v", c, err)
		}
		for _, n := range names {
			body, err := GetDoc(c, n)
			if err != nil {
				t.Fatalf("GetDoc(%s/%s): %v", c, n, err)
			}
			out[docRef{c, n}] = body
		}
	}
	return out
}

func sortedRefs(m map[docRef]string) []docRef {
	refs := make([]docRef, 0, len(m))
	for r := range m {
		refs = append(refs, r)
	}
	sort.Slice(refs, func(i, j int) bool {
		return string(refs[i].cat)+"/"+refs[i].name < string(refs[j].cat)+"/"+refs[j].name
	})
	return refs
}

// 1. Stale terms. Case-insensitive except RAP, which is a case-sensitive
// word-boundary match so WRAP, TRAP and "rap" do not trip it.
func TestEmbeddedDocsHaveNoStaleTerms(t *testing.T) {
	terms := []struct {
		label string
		re    *regexp.Regexp
	}{
		{"RAP", regexp.MustCompile(`\bRAP\b`)},
		{"_cloud", regexp.MustCompile(`(?i)_cloud`)},
		{"deployment_status", regexp.MustCompile(`(?i)deployment_status`)},
		{"auto-deployment", regexp.MustCompile(`(?i)auto-deployment`)},
		{"sap_validate_abap", regexp.MustCompile(`(?i)validate_abap`)},
	}
	docs := allDocs(t)
	for _, r := range sortedRefs(docs) {
		for i, line := range strings.Split(docs[r], "\n") {
			for _, m := range oldBinaryMatches(line) {
				t.Errorf("stale term %q in %s/%s.md line %d: matched %q", "sapfever-cli", r.cat, r.name, i+1, m)
			}
			for _, term := range terms {
				for _, m := range term.re.FindAllString(line, -1) {
					t.Errorf("stale term %q in %s/%s.md line %d: matched %q", term.label, r.cat, r.name, i+1, m)
				}
			}
		}
	}
}

// 2. Viewer text: every string-returning Render* function that prints a footer
// is called directly and its output scanned (no source scanning needed).
func TestViewerOutputNamesSapfCli(t *testing.T) {
	outputs := map[string]string{
		"RenderDocTree":       RenderDocTree(),
		"RenderSearchResults": RenderSearchResults("x", []DocPath{{CategoryCLI, "COMMANDS"}}),
	}
	for _, c := range ListAllCategories() {
		s, err := RenderCategoryDocs(c)
		if err != nil {
			t.Fatal(err)
		}
		outputs["RenderCategoryDocs("+string(c)+")"] = s
	}
	for name, out := range outputs {
		if len(oldBinaryMatches(out)) > 0 {
			t.Errorf("%s output says %q, want sapf-cli", name, oldBinaryMatches(out))
		}
	}
	if !strings.Contains(outputs["RenderDocTree"], "sapf-cli docs show") {
		t.Error("RenderDocTree footer must show 'sapf-cli docs show'")
	}
}

// 3. Smoke: all 8 documents load, are non-empty, render, and the list is exact.
func TestEmbeddedDocsSmoke(t *testing.T) {
	want := map[DocCategory]int{CategoryProtocols: 2, CategoryCLI: 3, CategoryDevelopment: 2, CategoryDeployment: 1}
	docs := allDocs(t)
	if len(docs) != 8 {
		t.Errorf("embedded documents = %d, want 8", len(docs))
	}
	for c, n := range want {
		names, err := ListDocs(c)
		if err != nil || len(names) != n {
			t.Errorf("category %s lists %v (err %v), want %d documents", c, names, err, n)
		}
	}
	for _, r := range sortedRefs(docs) {
		if strings.TrimSpace(docs[r]) == "" {
			t.Errorf("%s/%s.md is empty", r.cat, r.name)
		}
		if rendered, err := RenderMarkdown(docs[r]); err != nil || strings.TrimSpace(rendered) == "" {
			t.Errorf("%s/%s.md does not render: %v", r.cat, r.name, err)
		}
		if _, err := GetDocByPath(string(r.cat) + "/" + r.name); err != nil {
			t.Errorf("GetDocByPath %s/%s: %v", r.cat, r.name, err)
		}
	}
	tree := RenderDocTree()
	for _, r := range sortedRefs(docs) {
		if !strings.Contains(tree, "docs show "+string(r.cat)+"/"+r.name) {
			t.Errorf("docs list does not list %s/%s", r.cat, r.name)
		}
	}
	// 8 documents plus the install topics (generated, tested in install_test.go).
	if got := strings.Count(tree, "- **"); got != 8+len(Topics) {
		t.Errorf("docs list shows %d entries, want %d", got, 8+len(Topics))
	}
}

// 4. Public-claim guard for the 8 embedded documents (the generated install
// topics describe Public Edition in full and are tested in install_test.go). The text is split into sentences (at . ! ? followed by
// whitespace, and at line breaks). A sentence fails if the word "Public"
// (case-insensitive, whole word) appears together with any of: works, supported,
// verified, "available soon" (whole words, either order). "ABAP for Cloud"
// (case-insensitive) fails anywhere. Approximation: "works"/"supported" also
// trip on "Public ... not supported"; that is intended, as Public may only be
// described by confirmed facts, not support claims.
var (
	sentenceSplit = regexp.MustCompile(`[.!?]\s+|\n`)
	publicWord    = regexp.MustCompile(`(?i)\bpublic\b`)
	claimWord     = regexp.MustCompile(`(?i)\b(works|supported|verified|available soon)\b`)
	abapForCloud  = regexp.MustCompile(`(?i)ABAP for Cloud`)
)

func TestEmbeddedDocsMakeNoPublicClaims(t *testing.T) {
	docs := allDocs(t)
	for _, r := range sortedRefs(docs) {
		if m := abapForCloud.FindString(docs[r]); m != "" {
			t.Errorf("%s/%s.md contains %q", r.cat, r.name, m)
		}
		for _, s := range sentenceSplit.Split(docs[r], -1) {
			if publicWord.MatchString(s) && claimWord.MatchString(s) {
				t.Errorf("%s/%s.md pairs Public with a claim: %q", r.cat, r.name, strings.TrimSpace(s))
			}
		}
	}
}

// Item D: the old Public sentence must never return in customer-facing text.
// Whitespace and line breaks are collapsed to single spaces and the match is
// case-insensitive. Narrow on purpose: "in development" alone is not forbidden.
const oldPublicSentence = "in development and is not available yet"

func hasOldPublicSentence(s string) bool {
	collapsed := strings.Join(strings.Fields(s), " ")
	return strings.Contains(strings.ToLower(collapsed), oldPublicSentence)
}

func TestOldPublicSentenceRule(t *testing.T) {
	if !hasOldPublicSentence("Public support is\n  IN  development\tand is not available yet.") {
		t.Error("collapsed, case-insensitive hit expected")
	}
	if hasOldPublicSentence("A page is in development. Not available in the CLI.") {
		t.Error("plain 'in development' must not match")
	}
}

// repoRoot walks up from the test's working directory to the directory that
// holds go.mod. ok is false when there is none (package extracted without the repo).
func repoRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func TestOldPublicSentenceAbsentFromCustomerText(t *testing.T) {
	for r, body := range allDocs(t) {
		if hasOldPublicSentence(body) {
			t.Errorf("embedded doc %s/%s.md contains the old Public sentence", r.cat, r.name)
		}
	}
	root, ok := repoRoot()
	if !ok {
		t.Skip("no go.mod above the test directory: the package was extracted without the repo, source files are not scanned")
	}
	// Paths are repo-root relative, so they do not depend on the package depth.
	var files []string
	httpFiles, _ := filepath.Glob(filepath.Join(root, "internal/sap/httpconn/*.go"))
	for _, f := range httpFiles {
		if rel, err := filepath.Rel(root, f); err == nil && !strings.HasSuffix(rel, "_test.go") {
			files = append(files, filepath.ToSlash(rel))
		}
	}
	httpCount := len(files)
	scanned := 0
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Errorf("expected scanned file %s is missing in a real checkout (root %s): %v", f, root, err)
			continue
		}
		scanned++
		if hasOldPublicSentence(string(b)) {
			t.Errorf("%s contains the old Public sentence", f)
		}
	}
	// Sanity: a wrong path can never pass quietly.
	if httpCount == 0 {
		t.Error("no non-test Go files found in internal/sap/httpconn: wrong path or empty directory")
	}
	if scanned != len(files) || scanned < 3 {
		t.Errorf("scanned %d files, expected %d (at least 3)", scanned, len(files))
	}
	t.Logf("scanned %d source/template files under %s", scanned, root)
}

// The documented commands exist: every `sapf-cli <word>` at the start of a
// code line in the install topics must be a known top-level command.
func TestTopicCommandsExist(t *testing.T) {
	known := map[string]bool{"config": true, "docs": true, "install": true, "system-info": true, "tool": true, "resource": true, "version": true}
	re := regexp.MustCompile("`sapf-cli ([a-z-]+)")
	for _, tp := range Topics {
		md, err := TopicMarkdown(tp.Slug)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(md, -1) {
			if !known[m[1]] {
				t.Errorf("%s mentions an unknown command: sapf-cli %s", tp.Slug, m[1])
			}
		}
	}
}

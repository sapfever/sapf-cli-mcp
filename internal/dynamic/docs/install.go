// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"text/template"

	"github.com/sapfever/sapf-cli-mcp/internal/backend"
)

// The install topics are generated: a hand-written step template per install
// target plus tables built from the embedded framework sources. The sources
// themselves are never copied into the documentation; `docs source` prints
// them from the same embedded files `sapf-cli install` deploys.

//go:embed install/*.tmpl
var installTemplates embed.FS

// Topic is a documentation topic with a stable slug.
type Topic struct {
	Slug   string // stable, for example "install-rfc"
	Title  string
	Target string // install target of the backend registry
}

// Topics are the generated install topics.
var Topics = []Topic{
	{Slug: "install-rfc", Title: "Install the SAP backend over RFC (manual)", Target: backend.TargetRFC},
	{Slug: "install-http-onprem", Title: "Install the SAP backend over HTTP, on-premise (manual)", Target: backend.TargetHTTPOnPrem},
	{Slug: "install-http-public", Title: "Install the SAP backend over HTTP, S/4HANA Cloud Public Edition (manual)", Target: backend.TargetHTTPPublic},
}

// FindTopic looks a topic up by slug.
func FindTopic(slug string) (Topic, bool) {
	for _, t := range Topics {
		if t.Slug == slug {
			return t, true
		}
	}
	return Topic{}, false
}

type topicData struct {
	Target  string
	Objects []backend.Object
}

func topicFuncs() template.FuncMap {
	return template.FuncMap{
		"inc":   func(i int) int { return i + 1 },
		"short": func(s string) string { return s[:12] },
	}
}

// TopicMarkdown renders an install topic as Markdown.
func TopicMarkdown(slug string) (string, error) {
	t, ok := FindTopic(slug)
	if !ok {
		return "", fmt.Errorf("unknown documentation topic %q (known: %s)", slug, strings.Join(topicSlugs(), ", "))
	}
	tpl, err := template.New("").Funcs(topicFuncs()).ParseFS(installTemplates, "install/common.tmpl", "install/"+t.Slug+".md.tmpl")
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, t.Slug+".md.tmpl", topicData{Target: t.Target, Objects: backend.ForTarget(t.Target)}); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func topicSlugs() []string {
	var s []string
	for _, t := range Topics {
		s = append(s, t.Slug)
	}
	return s
}

// Entry is one line of `docs list --json`.
type Entry struct {
	Slug     string `json:"slug"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Kind     string `json:"kind"` // "doc" or "topic"
	Show     string `json:"show"` // the command that prints it
}

// Entries lists every document and topic with a stable slug.
func Entries() []Entry {
	var out []Entry
	for _, c := range ListAllCategories() {
		names, _ := ListDocs(c)
		sort.Strings(names)
		for _, n := range names {
			out = append(out, Entry{Slug: string(c) + "/" + n, Category: string(c), Title: formatDocName(n), Kind: "doc", Show: "sapf-cli docs show " + string(c) + "/" + n})
		}
	}
	for _, t := range Topics {
		out = append(out, Entry{Slug: t.Slug, Category: "install", Title: t.Title, Kind: "topic", Show: "sapf-cli docs show " + t.Slug})
	}
	return out
}

// EntriesJSON is Entries as indented JSON.
func EntriesJSON() (string, error) {
	b, err := json.MarshalIndent(Entries(), "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// SourceList is the table printed by `docs source --list`.
func SourceList() string {
	var sb strings.Builder
	sb.WriteString("KEY\tKIND\tLINES\tUSED BY\n")
	for _, o := range backend.Objects() {
		fmt.Fprintf(&sb, "%s\t%s\t%d\t%s\n", o.Key, o.Kind, o.Lines(), strings.Join(o.Targets, ","))
	}
	return sb.String()
}

// Source returns the exact embedded source of an object.
func Source(key string) (string, error) {
	o, ok := backend.Find(key)
	if !ok {
		return "", fmt.Errorf("unknown object %q (use `sapf-cli docs source --list`)", key)
	}
	return o.Source, nil
}

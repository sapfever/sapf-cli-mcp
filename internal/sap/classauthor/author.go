// SPDX-License-Identifier: Apache-2.0

// Package classauthor creates, updates and validates tool classes over the
// system's ADT service, for systems the client reaches over HTTP (wire
// contract). The HTTP service itself only runs tools.
//
// It uses the same base_url, user, password and query_params as the HTTP
// connection. SAP enforces S_DEVELOP on the ADT calls. Only the package $TMP
// is supported in this release. Every user-facing failure is an
// *httpconn.Error, so it passes through the manager chain unwrapped.
package classauthor

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/adt"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

const (
	// DefaultPackage is the only package supported in this release.
	DefaultPackage = "$TMP"
	scratchPrefix  = "ZCL_SF_CHK_"
	adtTimeout     = 45 * time.Second
	classesPath    = "/sap/bc/adt/oo/classes"
	classesType    = "application/vnd.sap.adt.oo.classes.v2+xml"
)

// Options configures an Author.
type Options struct {
	Package string // default $TMP
	Logf    func(format string, args ...interface{})
}

// Result is the outcome of one authoring call.
type Result struct {
	Name            string
	Action          string // created, updated, unchanged, validated
	Package         string
	Active          bool
	Findings        []httpconn.Finding // warnings and infos; for validate also the errors
	ScratchLeftover string             // a scratch class that could not be deleted
}

// Author authors classes over ADT for one system.
type Author struct {
	conn  *httpconn.Conn
	pkg   string
	logf  func(format string, args ...interface{})
	base  string
	user  string
	pass  string
	query map[string]string
}

// NewAuthor builds an Author from the HTTP connection's credentials.
func NewAuthor(conn *httpconn.Conn, opts Options) (*Author, error) {
	base, user, pass, q := conn.ADTTarget()
	a := &Author{conn: conn, pkg: opts.Package, logf: opts.Logf, base: base, user: user, pass: pass, query: q}
	if a.pkg == "" {
		a.pkg = DefaultPackage
	}
	if _, err := a.newClient(); err != nil {
		return nil, err
	}
	return a, nil
}

// newClient returns a fresh ADT client with its own cookie jar. Each call gets
// its own stateful ADT session, so concurrent validations never share a lock
// session.
func (a *Author) newClient() (*adt.Client, error) {
	c, err := adt.NewClient(adt.Config{BaseURL: a.base, User: a.user, Pass: a.pass, QueryParams: a.query})
	if err != nil {
		return nil, err
	}
	if a.logf != nil {
		c.Log = a.logf
	}
	return c, nil
}

var (
	classNameRe = regexp.MustCompile(`^ZCL_SF_[A-Z0-9_]{1,23}$`)
	declaredRe  = regexp.MustCompile(`(?im)^[ \t]*CLASS[ \t]+([A-Za-z0-9_/]+)[ \t]+DEFINITION\b`)
	statusRe    = regexp.MustCompile(`HTTP (\d{3})`)
	// A 400 on the save whose text says the class "can't be separated into its
	// different source parts" means the class DEFINITION has a syntax error; it
	// is not a transport problem (proven live, 2026-11-07).
	sourcePartsRe = regexp.MustCompile(`(?i)can.?t be separated into its different source parts`)
	lockWordsRe   = regexp.MustCompile(`(?i)(locked|enqueue|currently (being )?edit|in use by|gesperrt)`)
	lockByRe      = regexp.MustCompile(`(?i)\bby\s+(?:user\s+)?([A-Za-z0-9_.@-]{2,12})\b`)
	lockUserRe    = regexp.MustCompile(`(?i)\buser[ :]+([A-Za-z0-9_.@-]{2,12})\b`)
)

func classURI(name string) string { return classesPath + "/" + strings.ToLower(name) }

func toolOf(name string) string {
	return strings.ToLower(strings.TrimPrefix(strings.ToUpper(name), "ZCL_SF_"))
}

func declaredClass(source string) string {
	if m := declaredRe.FindStringSubmatch(source); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

func normalise(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if t := strings.TrimRight(l, " \t"); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}

func (a *Author) unavailable(reason, tool, name, op string) *httpconn.Error {
	e := a.conn.NewError(httpconn.CodeAuthoringUnavailable)
	e.Reason, e.Tool, e.Name, e.Operation = reason, tool, name, op
	return e
}

// gate runs the checks that need no request: Public refusal, the ZCL_SF_
// prefix and the name format.
func (a *Author) gate(op, name string) *httpconn.Error {
	tool := toolOf(name)
	if err := a.conn.CheckAuthoring(op, tool); err != nil {
		if he, ok := httpconn.AsError(err); ok {
			return he
		}
		return a.unavailable(err.Error(), tool, name, op)
	}
	if err := a.conn.CheckClassName(name, tool, op); err != nil {
		if he, ok := httpconn.AsError(err); ok {
			return he
		}
	}
	if !classNameRe.MatchString(name) {
		e := a.conn.NewError(httpconn.CodeTargetNotAllowed)
		e.Tool, e.Name, e.Operation = tool, name, op
		return e
	}
	return nil
}

// adtErr turns an error of the ADT client into a user-facing one. The ADT
// client reports HTTP failures as "... HTTP <status> (body: ...)" text.
func (a *Author) adtErr(err error, stage, name, op string) *httpconn.Error {
	tool := toolOf(name)
	msg := err.Error()
	m := statusRe.FindStringSubmatch(msg)
	if m == nil {
		return a.unreachable(tool, name, op)
	}
	locked := func() *httpconn.Error {
		e := a.conn.NewError(httpconn.CodeClassLocked)
		e.Tool, e.Name, e.Operation = tool, name, op
		if u := lockByRe.FindStringSubmatch(msg); u != nil {
			e.LockedBy = strings.ToUpper(u[1])
		} else if u := lockUserRe.FindStringSubmatch(msg); u != nil {
			e.LockedBy = strings.ToUpper(u[1])
		}
		return e
	}
	switch m[1] {
	case "401":
		return a.credentials(tool, name, op)
	case "403":
		if stage == "lock" && lockWordsRe.MatchString(msg) {
			return locked()
		}
		return a.notDeveloper(tool, name, op)
	case "404":
		if stage == "lock" || stage == "write" {
			e := a.conn.NewError(httpconn.CodeClassNotFound)
			e.Tool, e.Name, e.Operation = tool, name, op
			return e
		}
	case "409", "423":
		return locked()
	}
	if (stage == "lock" || stage == "write") && lockWordsRe.MatchString(msg) {
		return locked()
	}
	return a.unavailable("ADT answered HTTP "+m[1], tool, name, op)
}

// notStored is the failure of a save that SAP refused because the class
// definition has a syntax error: a finding, with a hint, not a transport error.
func (a *Author) notStored(name, op string) *httpconn.Error {
	e := a.activationError(name, op, []httpconn.Finding{{
		Severity: "E",
		Text:     "The class can't be separated into its different source parts (public-, protected-, private section or method implementation).",
	}}, false)
	e.NotStored = true
	e.Hint = "The changes were not stored. Check the class definition (CLASS ... DEFINITION ... ENDCLASS) for syntax errors."
	return e
}

// credentials is the ordinary "SAP rejected the credentials" error: a wrong
// password is not an authoring problem.
func (a *Author) credentials(tool, name, op string) *httpconn.Error {
	e := a.conn.NewError(httpconn.CodeAuthFailed)
	e.Tool, e.Name, e.Operation = tool, name, op
	return e
}

// notDeveloper is raised when SAP refuses the config user for S_DEVELOP.
func (a *Author) notDeveloper(tool, name, op string) *httpconn.Error {
	e := a.conn.NewError(httpconn.CodeNotDeveloper)
	e.Tool, e.Name, e.Operation, e.User = tool, name, op, a.user
	return e
}

// unreachable is raised when the ADT calls cannot reach the system although
// the HTTP service answered: ADT is blocked or not served.
func (a *Author) unreachable(tool, name, op string) *httpconn.Error {
	return a.unavailable("ADT is not reachable at "+a.base, tool, name, op)
}

// preflight checks that ADT answers before any write.
func (a *Author) preflight(c *adt.Client, tool, name, op string) *httpconn.Error {
	status, body, err := c.Discovery()
	if err != nil {
		return a.unreachable(tool, name, op)
	}
	switch {
	case status == 401:
		return a.credentials(tool, name, op)
	case status == 403:
		return a.notDeveloper(tool, name, op)
	case status == 404:
		return a.unavailable("ADT is not active", tool, name, op)
	case status >= 200 && status < 300 && !adt.IsServiceDocument(body):
		return a.unavailable("ADT returned an unreadable answer", tool, name, op)
	case status < 200 || status >= 300:
		return a.unavailable(fmt.Sprintf("ADT answered HTTP %d", status), tool, name, op)
	}
	return nil
}

func classCreateXML(name, pkg string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<class:abapClass xmlns:class="http://www.sap.com/adt/oo/classes" xmlns:adtcore="http://www.sap.com/adt/core"
    class:final="true" class:visibility="public" class:category="generalObjectType"
    adtcore:type="CLAS/OC" adtcore:name="%s" adtcore:description="SAPFEVER tool class" adtcore:language="EN" adtcore:masterLanguage="EN">
  <adtcore:packageRef adtcore:name="%s"/>
</class:abapClass>`, name, pkg)
}

// createObject creates the empty class and returns its URI.
func (a *Author) createObject(c *adt.Client, name, op string) (string, *httpconn.Error) {
	status, location, body, err := c.Create(classesPath, classesType, []byte(classCreateXML(name, a.pkg)))
	if err != nil {
		return "", a.adtErr(err, "create", name, op)
	}
	if status < 200 || status >= 300 {
		return "", a.adtErr(fmt.Errorf("create returned HTTP %d (body: %s)", status, snippet(body)), "create", name, op)
	}
	uri := classURI(name)
	if location != "" {
		if u, perr := url.Parse(location); perr == nil && u.Path != "" {
			uri = u.Path
		}
	}
	return uri, nil
}

// writeSource locks the class, writes the source and unlocks, also after a
// failed write (a stuck lock otherwise needs SM12).
func (a *Author) writeSource(c *adt.Client, uri, name, op, source string) *httpconn.Error {
	token, lock, err := c.Lock(uri)
	if err != nil {
		return a.adtErr(err, "lock", name, op)
	}
	if err := c.PutSource(uri+"/source/main", token, lock, "text/plain; charset=utf-8", []byte(source)); err != nil {
		_ = c.Unlock(uri, token, lock)
		if sourcePartsRe.MatchString(err.Error()) {
			return a.notStored(name, op)
		}
		return a.adtErr(err, "write", name, op)
	}
	if err := c.Unlock(uri, token, lock); err != nil {
		return a.adtErr(err, "unlock", name, op)
	}
	return nil
}

// activate activates and reads the messages. Success is decided by the
// messages and a follow-up status read, not by the HTTP status: class
// activation has returned a cosmetic 500 while succeeding.
//
// fresh is true for a class that has never been active (create, scratch
// validate): there, "active" after a non-2xx answer proves the cosmetic-500
// case. For an update an older version may already be active, so a non-2xx
// answer without messages is a failure whatever the status read says.
func (a *Author) activate(c *adt.Client, uri, name, op string, fresh bool) (findings []httpconn.Finding, active bool, e *httpconn.Error) {
	status, body, err := c.ActivateDetailed(adt.ObjectRef{URI: uri, Name: name})
	if err != nil {
		return nil, false, a.adtErr(err, "activate", name, op)
	}
	findings = ParseActivation(body)
	_, active, _, serr := c.GetStatus(uri)
	if serr != nil {
		return findings, false, a.adtErr(serr, "activate", name, op)
	}
	non2xx := status < 200 || status >= 300
	if !HasErrors(findings) && (!active || (non2xx && !fresh)) {
		text := "the class is not active after activation"
		if non2xx {
			text = fmt.Sprintf("activation answered HTTP %d: %s", status, snippet(body))
		}
		findings = append(findings, httpconn.Finding{Severity: "E", Text: text})
	}
	return findings, active, nil
}

// remove deletes a class quietly; false means it is still there.
func (a *Author) remove(c *adt.Client, uri string) bool {
	if err := c.LockAndDelete(uri); err != nil {
		if a.logf != nil {
			a.logf("cleanup of %s failed: %v", uri, err)
		}
		return false
	}
	return true
}

func snippet(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

func (a *Author) activationError(name, op string, fs []httpconn.Finding, cleanupFailed bool) *httpconn.Error {
	e := a.conn.NewError(httpconn.CodeActivationFailed)
	e.Tool, e.Name, e.Operation, e.Findings, e.CleanupFailed = toolOf(name), name, op, fs, cleanupFailed
	return e
}

func (a *Author) sourceMismatch(name, source, op string) *httpconn.Error {
	declared := declaredClass(source)
	if declared == name {
		return nil
	}
	e := a.conn.NewError(httpconn.CodeClassSourceInvalid)
	e.Tool, e.Name, e.Operation = toolOf(name), name, op
	e.Declared = declared
	if e.Declared == "" {
		e.Declared = "(none)"
	}
	return e
}

// Create creates and activates a new class. It never overwrites an existing
// class, and it leaves nothing behind when it fails.
func (a *Author) Create(name, source string) (*Result, error) {
	name = strings.ToUpper(strings.TrimSpace(name))
	const op = httpconn.AuthorCreate
	if e := a.gate(op, name); e != nil {
		return nil, e
	}
	if a.pkg != DefaultPackage {
		e := a.conn.NewError(httpconn.CodePackageNotSupported)
		e.Tool, e.Name, e.Operation, e.Package = toolOf(name), name, op, a.pkg
		return nil, e
	}
	if e := a.sourceMismatch(name, source, op); e != nil {
		return nil, e
	}
	c, err := a.newClient()
	if err != nil {
		return nil, a.unavailable(err.Error(), toolOf(name), name, op)
	}
	if e := a.preflight(c, toolOf(name), name, op); e != nil {
		return nil, e
	}
	uri := classURI(name)
	exists, _, _, serr := c.GetStatus(uri)
	if serr != nil {
		return nil, a.adtErr(serr, "check", name, op)
	}
	if exists {
		e := a.conn.NewError(httpconn.CodeClassExists)
		e.Tool, e.Name, e.Operation = toolOf(name), name, op
		return nil, e
	}
	uri, e := a.createObject(c, name, op)
	if e != nil {
		return nil, e
	}
	if e := a.writeSource(c, uri, name, op, source); e != nil {
		e.CleanupFailed = !a.remove(c, uri)
		return nil, e
	}
	fs, active, e := a.activate(c, uri, name, op, true)
	if e != nil {
		e.CleanupFailed = !a.remove(c, uri)
		return nil, e
	}
	if !active || HasErrors(fs) {
		return nil, a.activationError(name, op, fs, !a.remove(c, uri))
	}
	return &Result{Name: name, Action: "created", Package: a.pkg, Active: true, Findings: fs}, nil
}

// Update writes the source of an existing class and activates it. An
// unchanged source is not written. A failed activation leaves the class
// inactive; the previously active version is unchanged.
func (a *Author) Update(name, source string) (*Result, error) {
	name = strings.ToUpper(strings.TrimSpace(name))
	const op = httpconn.AuthorUpdate
	if e := a.gate(op, name); e != nil {
		return nil, e
	}
	if e := a.sourceMismatch(name, source, op); e != nil {
		return nil, e
	}
	c, err := a.newClient()
	if err != nil {
		return nil, a.unavailable(err.Error(), toolOf(name), name, op)
	}
	if e := a.preflight(c, toolOf(name), name, op); e != nil {
		return nil, e
	}
	uri := classURI(name)
	exists, active, _, serr := c.GetStatus(uri)
	if serr != nil {
		return nil, a.adtErr(serr, "check", name, op)
	}
	if !exists {
		e := a.conn.NewError(httpconn.CodeClassNotFound)
		e.Tool, e.Name, e.Operation = toolOf(name), name, op
		return nil, e
	}
	same := false
	if ok, current, gerr := c.GetSource(uri + "/source/main"); gerr == nil && ok {
		same = normalise(current) == normalise(source)
	}
	if same && active {
		return &Result{Name: name, Action: "unchanged", Package: a.pkg, Active: true}, nil
	}
	if !same {
		if e := a.writeSource(c, uri, name, op, source); e != nil {
			return nil, e
		}
	}
	fs, nowActive, e := a.activate(c, uri, name, op, false)
	if e != nil {
		return nil, e
	}
	if !nowActive || HasErrors(fs) {
		return nil, a.activationError(name, op, fs, false)
	}
	return &Result{Name: name, Action: "updated", Package: a.pkg, Active: true, Findings: fs}, nil
}

// Validate checks a class source by activating a scratch copy under a unique
// name and deleting it again, always. Compiler messages come back as findings
// (errors included), not as an error. Nothing is written to the tool class.
func (a *Author) Validate(name, source string) (*Result, error) {
	name = strings.ToUpper(strings.TrimSpace(name))
	const op = httpconn.AuthorValidate
	if e := a.gate(op, name); e != nil {
		return nil, e
	}
	declared := declaredClass(source)
	if declared == "" {
		return &Result{Name: name, Action: "validated", Findings: []httpconn.Finding{{Severity: "E", Text: "no CLASS ... DEFINITION found in the source"}}}, nil
	}
	if declared != name {
		return nil, a.sourceMismatch(name, source, op)
	}
	scratch := scratchPrefix + randHex(4)
	renamed := regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(declared)+`\b`).ReplaceAllString(source, scratch)

	c, err := a.newClient()
	if err != nil {
		return nil, a.unavailable(err.Error(), toolOf(name), name, op)
	}
	if e := a.preflight(c, toolOf(name), name, op); e != nil {
		return nil, e
	}
	uri, e := a.createObject(c, scratch, op)
	if e != nil {
		e.Name = name
		return nil, e
	}
	res := &Result{Name: name, Action: "validated"}
	cleanup := func() {
		if !a.remove(c, uri) {
			res.ScratchLeftover = scratch
		}
	}
	back := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(scratch) + `\b`)
	rename := func(fs []httpconn.Finding) {
		for i := range fs {
			fs[i].Text = back.ReplaceAllString(fs[i].Text, name)
		}
	}
	if e := a.writeSource(c, uri, scratch, op, renamed); e != nil {
		cleanup()
		if e.Code == httpconn.CodeActivationFailed && e.NotStored {
			// a syntax error in the class definition: that is the validation result
			rename(e.Findings)
			res.Findings = e.Findings
			return res, nil
		}
		e.Name = name
		return nil, e
	}
	// The syntax check runs on the saved version and activates nothing, so the
	// scratch class never becomes an active object (proven live, 2026-11-07).
	status, body, cerr := c.CheckRun(uri)
	if cerr != nil {
		cleanup()
		e := a.adtErr(cerr, "check", scratch, op)
		e.Name = name
		return nil, e
	}
	fs := ParseActivation(body)
	if (status < 200 || status >= 300) && len(fs) == 0 {
		fs = []httpconn.Finding{{Severity: "E", Text: fmt.Sprintf("the syntax check answered HTTP %d: %s", status, snippet(body))}}
	}
	cleanup()
	rename(fs)
	res.Findings = fs
	return res, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "00000000"
	}
	return strings.ToUpper(hex.EncodeToString(b))
}

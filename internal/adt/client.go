// SPDX-License-Identifier: Apache-2.0

// Package adt implements a minimal SAP ADT REST (ABAP Development Tools)
// client for object authoring: discovery check, CSRF-token fetch, edit
// lock/unlock, source PUT, object creation, and activation.
//
// This is NOT a general ADT client. It implements only the mechanics the HTTP
// transport needs to author and activate classes over SAP's /sap/bc/adt/*
// REST surface.
package adt

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Config is the connection information the client needs. Callers build this
// from a system's BaseURL/User/Pass/QueryParams fields.
type Config struct {
	// BaseURL is the SYSTEM ROOT only, e.g. "https://sap.example.com"
	// -- NOT including "/sap/bc/adt". Required.
	BaseURL string
	User    string
	Pass    string
	// QueryParams are appended to every request, e.g. {"saml2": "disabled"}
	// -- confirmed required on the research landscape to get a Basic Auth
	// challenge instead of a SAML redirect.
	QueryParams map[string]string
}

// Client makes authenticated ADT REST calls against one SAP system.
type Client struct {
	cfg  Config
	http *http.Client

	// Log, if set, receives one line per HTTP call this client makes --
	// install's --verbose mode wires this to fmt.Printf so the operator
	// can see every discovery/lock/PUT/activate/GET call as it happens,
	// per the spec's explicit "install will be verbose" requirement.
	Log func(format string, args ...interface{})
}

// ObjectRef identifies one ADT object for activation calls.
type ObjectRef struct {
	URI  string
	Name string
}

// NewClient builds a Client. Returns an error if BaseURL is empty -- every
// caller needs a real HTTPS endpoint; there is no RFC fallback for ADT REST.
func NewClient(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("no ADT REST base_url configured for this system -- add \"base_url\": \"https://<host>\" (and, if needed, \"query_params\": {\"saml2\": \"disabled\"}) to this system's entry in ~/.sapfever-cli.json")
	}
	if !strings.HasPrefix(cfg.BaseURL, "http://") && !strings.HasPrefix(cfg.BaseURL, "https://") {
		return nil, fmt.Errorf("base_url %q must start with \"http://\" or \"https://\" (got a scheme-less or malformed URL -- check for typos, e.g. \"https;//\" instead of \"https://\")", cfg.BaseURL)
	}
	if _, err := url.Parse(cfg.BaseURL); err != nil {
		return nil, fmt.Errorf("base_url %q is not a valid URL: %w", cfg.BaseURL, err)
	}
	if strings.TrimSpace(cfg.User) == "" {
		return nil, fmt.Errorf("no username available for the ADT REST connection")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create cookie jar: %w", err)
	}
	return &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout: 45 * time.Second,
			Jar:     jar,
		},
	}, nil
}

func (c *Client) log(format string, args ...interface{}) {
	if c.Log != nil {
		c.Log(format, args...)
	}
}

func (c *Client) buildURL(path string, extra url.Values) (string, error) {
	// Parse BaseURL FIRST and join path onto its path component. A BaseURL
	// may legitimately carry its own query string (e.g.
	// "https://host?saml2=disabled"); naive string concatenation would put
	// the path inside that query value. Precedence on key collision: the
	// BaseURL's own query, then cfg.QueryParams, with extra values added.
	u, err := url.Parse(strings.TrimSpace(c.cfg.BaseURL))
	if err != nil {
		return "", fmt.Errorf("invalid ADT REST base URL %q: %w", c.cfg.BaseURL, err)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/" + strings.TrimLeft(path, "/")
	u.RawPath = ""
	u.Fragment = ""
	q := u.Query()
	for k, v := range c.cfg.QueryParams {
		if q.Get(k) == "" {
			q.Set(k, v)
		}
	}
	for k, vs := range extra {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c *Client) do(method, path string, extraQuery url.Values, headers map[string]string, body []byte) (status int, respHeaders http.Header, respBody []byte, err error) {
	fullURL, err := c.buildURL(path, extraQuery)
	if err != nil {
		return 0, nil, nil, err
	}
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequest(method, fullURL, reader)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("failed to build %s %s: %w", method, fullURL, err)
	}
	req.SetBasicAuth(c.cfg.User, c.cfg.Pass)
	// Default Accept header every call needs -- unlike curl (which always
	// sends "Accept: */*" by default), Go's http.NewRequest sets none at
	// all, and this server rejects any request missing one outright
	// ("Accept header missing", SADT_RESOURCE 034). Set as a default here,
	// once, so every call site is covered without repeating it -- callers
	// needing a specific media type (e.g. Lock's lock-result type) still
	// override it via their own headers map below.
	req.Header.Set("Accept", "*/*")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	c.log("ADT REST  %-6s %s", method, fullURL)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%s %s failed: %w", method, fullURL, err)
	}
	defer resp.Body.Close()
	respBody, _ = io.ReadAll(resp.Body)
	c.log("ADT REST  %-6s %s -> HTTP %d", method, fullURL, resp.StatusCode)
	return resp.StatusCode, resp.Header, respBody, nil
}

// CheckDiscovery confirms /sap/bc/adt/discovery is reachable and returns a
// real ADT service document. install's very first step -- if this fails,
// install reports the failure and stops before attempting any object
// writes (per the maintainer's explicit "if adt discovery is failed install
// command will inform" requirement).
// displayBase is BaseURL without any query string, for error messages.
func (c *Client) displayBase() string {
	if u, err := url.Parse(c.cfg.BaseURL); err == nil {
		u.RawQuery = ""
		return strings.TrimRight(u.String(), "/")
	}
	return strings.TrimRight(c.cfg.BaseURL, "/")
}

func (c *Client) CheckDiscovery() error {
	status, _, body, err := c.do(http.MethodGet, "/sap/bc/adt/discovery", nil,
		map[string]string{"Accept": "application/atomsvc+xml"}, nil)
	if err != nil {
		return fmt.Errorf("ADT discovery check failed: could not reach %s/sap/bc/adt/discovery: %w", c.displayBase(), err)
	}
	if status == http.StatusUnauthorized {
		return fmt.Errorf("ADT discovery check failed: HTTP 401 Unauthorized -- check user/pass for this system")
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("ADT discovery check failed: HTTP %d against %s/sap/bc/adt/discovery (body: %s)", status, c.displayBase(), truncate(string(body), 300))
	}
	if !strings.Contains(string(body), "app:collection") && !strings.Contains(string(body), "app:service") {
		return fmt.Errorf("ADT discovery check failed: response did not look like an ADT service document (got HTTP %d, body: %s)", status, truncate(string(body), 300))
	}
	return nil
}

// Discovery returns the raw answer of /sap/bc/adt/discovery without judging
// it, so a caller can tell "ADT is off" (404) from "bad credentials" (401)
// from "not a developer" (403). CheckDiscovery is the judging variant.
func (c *Client) Discovery() (status int, body []byte, err error) {
	status, _, body, err = c.do(http.MethodGet, "/sap/bc/adt/discovery", nil,
		map[string]string{"Accept": "application/atomsvc+xml"}, nil)
	return status, body, err
}

// IsServiceDocument reports whether body looks like an ADT service document.
func IsServiceDocument(body []byte) bool {
	return strings.Contains(string(body), "app:collection") || strings.Contains(string(body), "app:service")
}

// fetchCSRFToken performs the CSRF fetch-and-carry mechanic. When stateful
// is true, x-sap-adt-sessiontype: stateful is set on this call -- required
// before LOCK (a lock acquired on top of a token
// fetched WITHOUT this header is well-formed but functionally useless).
func (c *Client) fetchCSRFToken(stateful bool) (string, error) {
	headers := map[string]string{"x-csrf-token": "fetch", "Accept": "application/atomsvc+xml"}
	if stateful {
		headers["x-sap-adt-sessiontype"] = "stateful"
	}
	status, respHeaders, body, err := c.do(http.MethodGet, "/sap/bc/adt/discovery", nil, headers, nil)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("CSRF token fetch failed: HTTP %d (body: %s)", status, truncate(string(body), 300))
	}
	token := respHeaders.Get("x-csrf-token")
	if token == "" {
		return "", fmt.Errorf("CSRF token fetch succeeded (HTTP %d) but returned no x-csrf-token header", status)
	}
	return token, nil
}

// FetchCSRFToken fetches a fresh, stateful-session CSRF token -- the token
// callers should pass to Lock/Create/Activate. Exported so install can
// fetch one token and reuse it across an object's whole
// lock->create->put->unlock->activate sequence, matching the "continuous
// session" mechanics proven live (a CSRF fetch in between steps can
// invalidate an in-flight lock).
func (c *Client) FetchCSRFToken() (string, error) {
	return c.fetchCSRFToken(true)
}

var versionActiveRe = regexp.MustCompile(`adtcore:version="active"`)

// GetStatus performs a plain GET against path and reports whether the
// object exists (HTTP 200) and, if so, whether it is active
// (adtcore:version="active" in the response body) -- the check every
// object-creation step runs first, and the basis of install's
// detect+report+stop idempotency behavior.
func (c *Client) GetStatus(path string) (exists bool, active bool, body []byte, err error) {
	status, _, respBody, err := c.do(http.MethodGet, path, nil, map[string]string{"Accept": "*/*"}, nil)
	if err != nil {
		return false, false, nil, err
	}
	if status == http.StatusNotFound {
		return false, false, nil, nil
	}
	if status < 200 || status >= 300 {
		return false, false, respBody, fmt.Errorf("GET %s returned HTTP %d (body: %s)", path, status, truncate(string(respBody), 300))
	}
	return true, versionActiveRe.Match(respBody), respBody, nil
}

// GetSource fetches an object's plain-text source (e.g. path+"/source/main")
// and reports whether it exists. Used for content-diff reconciliation --
// deciding whether an existing object needs to be recreated because its
// content has drifted from what install would deploy, as opposed to
// GetStatus's existence/active-only check.
func (c *Client) GetSource(sourcePath string) (exists bool, content string, err error) {
	status, _, body, err := c.do(http.MethodGet, sourcePath, nil, map[string]string{"Accept": "text/plain"}, nil)
	if err != nil {
		return false, "", err
	}
	if status == http.StatusNotFound {
		return false, "", nil
	}
	if status < 200 || status >= 300 {
		return false, "", fmt.Errorf("GET %s returned HTTP %d (body: %s)", sourcePath, status, truncate(string(body), 300))
	}
	return true, string(body), nil
}

// Create performs an object-creation POST against a collection URI (e.g.
// /sap/bc/adt/ddic/structures). Fetches its own fresh CSRF token.
func (c *Client) Create(path, contentType string, body []byte) (status int, location string, respBody []byte, err error) {
	token, err := c.fetchCSRFToken(false)
	if err != nil {
		return 0, "", nil, fmt.Errorf("CSRF token fetch before create failed: %w", err)
	}
	headers := map[string]string{
		"x-csrf-token": token,
		"Content-Type": contentType,
	}
	status, respHeaders, respBody, err := c.do(http.MethodPost, path, nil, headers, body)
	if err != nil {
		return 0, "", nil, err
	}
	return status, respHeaders.Get("Location"), respBody, nil
}

// lockResult is the parsed <DATA><LOCK_HANDLE>...</LOCK_HANDLE></DATA> body
// LOCK returns.
type lockResult struct {
	XMLName xml.Name `xml:"abap"`
	Values  struct {
		Data struct {
			LockHandle string `xml:"LOCK_HANDLE"`
		} `xml:"DATA"`
	} `xml:"values"`
}

// Lock acquires an edit lock on path (stateful session, per the general
// write sequence). Returns the CSRF token used (reuse it for the following
// PUT/UNLOCK/CREATE calls on this same object -- fetching a fresh token
// mid-sequence has been observed to invalidate the lock) and the lock
// handle.
func (c *Client) Lock(path string) (csrfToken, lockHandle string, err error) {
	csrfToken, err = c.fetchCSRFToken(true)
	if err != nil {
		return "", "", fmt.Errorf("CSRF token fetch before lock failed: %w", err)
	}
	headers := map[string]string{
		"x-csrf-token":          csrfToken,
		"x-sap-adt-sessiontype": "stateful",
		"Accept":                "application/vnd.sap.as+xml;charset=UTF-8;dataname=com.sap.adt.lock.Result2",
	}
	status, _, body, err := c.do(http.MethodPost, path, url.Values{"_action": {"LOCK"}, "accessMode": {"MODIFY"}}, headers, nil)
	if err != nil {
		return "", "", err
	}
	if status < 200 || status >= 300 {
		return "", "", fmt.Errorf("LOCK %s failed: HTTP %d (body: %s)", path, status, truncate(string(body), 400))
	}
	var parsed lockResult
	if err := xml.Unmarshal(body, &parsed); err != nil || parsed.Values.Data.LockHandle == "" {
		return "", "", fmt.Errorf("LOCK %s returned HTTP %d but no parseable LOCK_HANDLE (body: %s)", path, status, truncate(string(body), 400))
	}
	return csrfToken, parsed.Values.Data.LockHandle, nil
}

// Unlock releases a previously-acquired lock. Callers should attempt this
// even after a failed PUT -- an interrupted PUT can leave the lock
// genuinely stuck, and re-UNLOCKing with the
// last-known lock handle is the confirmed-working recovery, cheaper than
// escalating to a human SM12 intervention.
func (c *Client) Unlock(path, csrfToken, lockHandle string) error {
	headers := map[string]string{
		"x-csrf-token":          csrfToken,
		"x-sap-adt-sessiontype": "stateful",
	}
	status, _, body, err := c.do(http.MethodPost, path, url.Values{"_action": {"UNLOCK"}, "lockHandle": {lockHandle}}, headers, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("UNLOCK %s failed: HTTP %d (body: %s)", path, status, truncate(string(body), 400))
	}
	return nil
}

// PutSource PUTs body to path (typically "<object>/source/main") using an
// already-acquired lock.
func (c *Client) PutSource(path, csrfToken, lockHandle, contentType string, body []byte) error {
	headers := map[string]string{
		"x-csrf-token":          csrfToken,
		"x-sap-adt-sessiontype": "stateful",
		"Content-Type":          contentType,
	}
	status, _, respBody, err := c.do(http.MethodPut, path, url.Values{"lockHandle": {lockHandle}}, headers, body)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("PUT %s failed: HTTP %d (body: %s)", path, status, truncate(string(respBody), 500))
	}
	return nil
}

// Activate activates one or more objects in one call (universal endpoint
// across every ADT object type).
func (c *Client) Activate(refs ...ObjectRef) error {
	token, err := c.fetchCSRFToken(false)
	if err != nil {
		return fmt.Errorf("CSRF token fetch before activate failed: %w", err)
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<adtcore:objectReferences xmlns:adtcore="http://www.sap.com/adt/core">` + "\n")
	for _, r := range refs {
		b.WriteString(fmt.Sprintf(`  <adtcore:objectReference adtcore:uri=%q adtcore:name=%q/>`+"\n", r.URI, r.Name))
	}
	b.WriteString(`</adtcore:objectReferences>`)

	headers := map[string]string{
		"x-csrf-token": token,
		"Content-Type": "application/xml",
	}
	status, _, body, err := c.do(http.MethodPost, "/sap/bc/adt/activation", url.Values{"method": {"activate"}}, headers, []byte(b.String()))
	if err != nil {
		return err
	}
	// Activation can return a genuinely empty 200 on success, or a body
	// listing warnings/errors -- only a non-2xx status is treated as a hard
	// failure here; callers MUST still independently verify via GetStatus
	// afterward (a premium tool's own success signal, and even this call's
	// own HTTP status for some object types, has been observed live to be
	// unreliable -- the class-activation cosmetic-500
	// quirk).
	if status < 200 || status >= 300 {
		return fmt.Errorf("activation failed: HTTP %d (body: %s)", status, truncate(string(body), 800))
	}
	return nil
}

// CheckRun runs the ABAP syntax check on the SAVED (inactive) version of an
// object, without activating it (proven live on 1909, 2026-11-07). It needs a
// fresh CSRF token. The answer lists the same messages activation would:
// <chkrun:checkMessage chkrun:type="E" chkrun:uri="...#start=line,col"
// chkrun:shortText="..."/>. An empty or absent message list means no findings.
func (c *Client) CheckRun(uri string) (status int, body []byte, err error) {
	token, err := c.fetchCSRFToken(false)
	if err != nil {
		return 0, nil, fmt.Errorf("CSRF token fetch before check run failed: %w", err)
	}
	req := `<?xml version="1.0" encoding="UTF-8"?>
<chkrun:checkObjectList xmlns:chkrun="http://www.sap.com/adt/checkrun" xmlns:adtcore="http://www.sap.com/adt/core">
  <chkrun:checkObject adtcore:uri="` + uri + `" chkrun:version="inactive"/>
</chkrun:checkObjectList>`
	headers := map[string]string{
		"x-csrf-token": token,
		"Content-Type": "application/vnd.sap.adt.checkobjects+xml",
		"Accept":       "application/vnd.sap.adt.checkmessages+xml",
	}
	status, _, body, err = c.do(http.MethodPost, "/sap/bc/adt/checkruns", url.Values{"reporters": {"abapCheckRun"}}, headers, []byte(req))
	return status, body, err
}

// ActivateDetailed is Activate that hands back the HTTP status and the response
// body instead of judging them. The body carries the activation messages
// (errors with line numbers), which Activate throws away. A class activation
// has returned a cosmetic HTTP 500 while succeeding, so
// the caller decides from the body and a follow-up GetStatus, not from the
// status alone. Only a transport failure comes back as err.
func (c *Client) ActivateDetailed(refs ...ObjectRef) (status int, body []byte, err error) {
	token, err := c.fetchCSRFToken(false)
	if err != nil {
		return 0, nil, fmt.Errorf("CSRF token fetch before activate failed: %w", err)
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<adtcore:objectReferences xmlns:adtcore="http://www.sap.com/adt/core">` + "\n")
	for _, r := range refs {
		b.WriteString(fmt.Sprintf(`  <adtcore:objectReference adtcore:uri=%q adtcore:name=%q/>`+"\n", r.URI, r.Name))
	}
	b.WriteString(`</adtcore:objectReferences>`)
	headers := map[string]string{"x-csrf-token": token, "Content-Type": "application/xml"}
	status, _, body, err = c.do(http.MethodPost, "/sap/bc/adt/activation", url.Values{"method": {"activate"}}, headers, []byte(b.String()))
	return status, body, err
}

// Delete deletes the object at path using an already-acquired lock (the
// same lock->write->unlock-on-success shape as PutSource, but DELETE
// implicitly releases the lock on success -- no separate UNLOCK call).
func (c *Client) Delete(path, csrfToken, lockHandle string) error {
	headers := map[string]string{
		"x-csrf-token":          csrfToken,
		"x-sap-adt-sessiontype": "stateful",
	}
	status, _, body, err := c.do(http.MethodDelete, path, url.Values{"lockHandle": {lockHandle}}, headers, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("DELETE %s failed: HTTP %d (body: %s)", path, status, truncate(string(body), 400))
	}
	return nil
}

// LockAndDelete acquires a fresh lock on path and deletes it -- the
// universal lock->delete sequence proven live for every ADT object type in
// this topic (structures, table types, tables, classes, function
// groups/modules -- the research notes). Returns nil without error if the
// object does not exist (idempotent delete, needed for --force's
// delete-then-recreate flow: a prior partial run may have already deleted
// some objects).
func (c *Client) LockAndDelete(path string) error {
	exists, _, _, err := c.GetStatus(path)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	csrfToken, lockHandle, err := c.Lock(path)
	if err != nil {
		return fmt.Errorf("lock before delete failed: %w", err)
	}
	if err := c.Delete(path, csrfToken, lockHandle); err != nil {
		return err
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(truncated)"
}

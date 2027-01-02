// SPDX-License-Identifier: Apache-2.0

// Package httpconn is the HTTP client for the SAPFEVER HTTP service. It
// implements sap.ConnectionInterface, so sapManager, cliManager and
// mcpManager run unchanged over HTTP exactly as over RFC. The wire protocol is
// docs/backend.md.
package httpconn

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
)

// DefaultServicePaths is the ordered candidate list for a non-Public host
// (live on a test system: only /sap/zsapfever_mcp answers there; an ICF 404 on the
// first path means "try the next"). PublicServicePaths is the single path of
// a Public host. The handshake caches the path that answered.
var DefaultServicePaths = []string{"/sap/zsapfever_mcp", "/sap/bc/http/sap/zsapfever_mcp"}

// PublicServicePaths are the candidates on *.s4hana.cloud.sap hosts.
var PublicServicePaths = []string{"/sap/bc/http/sap/zsapfever_mcp"}

const (
	defaultRequestTimeout   = 120 * time.Second
	defaultHandshakeTimeout = 15 * time.Second
	defaultMaxRequestKB     = 2000
	defaultMaxResponseKB    = 15360
	publicHostSuffix        = ".s4hana.cloud.sap"
)

// Config configures a connection.
type Config struct {
	Name          string            // config key, shown as <ID> in messages
	SystemID      string            // configured system_id, used until the handshake
	BaseURL       string            // system root, from base_url
	User, Pass    string            // Basic credentials
	AuthMethod    string            // "" or "basic"
	QueryParams   map[string]string // appended to every request, including the handshake
	Language      string            // sent as sap-language unless query_params sets it
	ClientName    string            // default "sapf-cli"
	ClientVersion string
	ServicePaths  []string // default DefaultServicePaths

	HTTPClient       *http.Client // tests may inject a transport
	RequestTimeout   time.Duration
	HandshakeTimeout time.Duration
	Debug            bool
	Logf             func(format string, args ...interface{})
}

// Conn is an HTTP connection to one SAP system.
type Conn struct {
	cfg    Config
	base   *url.URL
	public bool
	hc     *http.Client
	paths  []string

	hsMu sync.Mutex
	hs   *Handshake
	path string

	csrfMu sync.Mutex
	csrf   string
}

// IsPublicHost reports whether the base URL host is an S/4HANA Cloud Public
// Edition host. Such a host is always treated as Public.
func IsPublicHost(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Hostname()), publicHostSuffix)
}

// New validates the configuration. It does not touch the network: the first
// operation performs the handshake.
func New(cfg Config) (*Conn, error) {
	base, err := normalizeBase(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.User) == "" {
		return nil, fmt.Errorf("no user for the HTTP connection to system '%s'", cfg.Name)
	}
	if cfg.Debug && cfg.Logf == nil {
		cfg.Logf = log.Printf // --debug: one line per request on stderr
	}
	switch strings.ToLower(strings.TrimSpace(cfg.AuthMethod)) {
	case "", "basic":
	default:
		return nil, fmt.Errorf("auth_method %q is not supported for system '%s' (only \"basic\")", cfg.AuthMethod, cfg.Name)
	}
	if cfg.ClientName == "" {
		cfg.ClientName = "sapf-cli"
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = defaultRequestTimeout
	}
	if cfg.HandshakeTimeout <= 0 {
		cfg.HandshakeTimeout = defaultHandshakeTimeout
	}
	paths := cfg.ServicePaths
	if len(paths) == 0 {
		paths = DefaultServicePaths
		if IsPublicHost(cfg.BaseURL) {
			paths = PublicServicePaths
		}
	}

	hc := cfg.HTTPClient
	if hc == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		tr.TLSHandshakeTimeout = 10 * time.Second
		hc = &http.Client{Transport: tr}
	} else {
		copied := *hc
		hc = &copied
	}
	// Never follow a redirect: a login redirect must surface as AUTH_REDIRECT.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if hc.Jar == nil {
		jar, jerr := cookiejar.New(nil)
		if jerr != nil {
			return nil, fmt.Errorf("cookie jar: %w", jerr)
		}
		hc.Jar = jar
	}

	return &Conn{cfg: cfg, base: base, public: IsPublicHost(cfg.BaseURL), hc: hc, paths: paths}, nil
}

// normalizeBase parses base_url. The path stays as a prefix, a trailing slash
// is trimmed.
func normalizeBase(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("base_url is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("base_url %q is not a valid URL: %w", raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("base_url %q must start with http:// or https:// and name a host", raw)
	}
	p := strings.TrimRight(u.Path, "/")
	u.Path = p
	u.RawPath = ""
	u.Fragment = ""
	return u, nil
}

// serviceURL builds the request URL for a service path: base + path + the
// sorted query (base_url's own query, overlaid by query_params).
func (c *Conn) serviceURL(path string) string {
	u := *c.base
	u.Path = c.base.Path + path
	q := url.Values{}
	for k, vs := range c.base.Query() {
		q[k] = vs
	}
	for k, v := range c.cfg.QueryParams {
		q.Set(k, v)
	}
	if c.cfg.Language != "" && q.Get("sap-language") == "" {
		q.Set("sap-language", c.cfg.Language)
	}
	u.RawQuery = q.Encode() // Encode sorts by key
	return u.String()
}

// debugRequest is the --debug line of one request: method, service path, op
// and target, the outcome and the elapsed time. Never headers, credentials,
// query values or the body.
func (c *Conn) debugRequest(path, what, outcome string, start time.Time) {
	if !c.cfg.Debug && c.cfg.Logf == nil {
		return
	}
	c.logf("[HTTP-DEBUG] POST %s %s -> %s, %s", path, what, outcome, time.Since(start).Round(time.Millisecond))
}

// ServicePath is the service path the handshake chose ("" before it).
func (c *Conn) ServicePath() string {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	return c.path
}

func (c *Conn) logf(format string, args ...interface{}) {
	if c.cfg.Logf != nil {
		c.cfg.Logf(format, args...)
	}
}

// NewError returns an Error carrying this connection's message context
// (system name, base URL, client version, query parameters, Public flag). The
// ADT authoring component uses it so that every user-facing error has one
// shape and passes through the manager chain unwrapped.
func (c *Conn) NewError(code string) *Error { return c.newErr(code) }

// TransportError classifies a network failure of a call made outside this
// package (the ADT calls), the same way as our own calls.
func (c *Conn) TransportError(err error, timeout time.Duration) *Error {
	return c.networkError(err, timeout)
}

// ADTTarget returns what the ADT client needs to reach the same system with
// the same credentials: the normalised base URL (no query), the user, the
// password and the merged query parameters (base_url's own query overlaid by
// query_params).
func (c *Conn) ADTTarget() (baseURL, user, pass string, query map[string]string) {
	u := *c.base
	u.RawQuery = ""
	query = map[string]string{}
	for k, vs := range c.base.Query() {
		if len(vs) > 0 {
			query[k] = vs[0]
		}
	}
	for k, v := range c.cfg.QueryParams {
		query[k] = v
	}
	return u.String(), c.cfg.User, c.cfg.Pass, query
}

// newErr returns an Error carrying the connection's message context.
func (c *Conn) newErr(code string) *Error {
	return &Error{
		Code:        code,
		System:      c.cfg.Name,
		BaseURL:     c.base.Scheme + "://" + c.base.Host + c.base.Path,
		Version:     c.cfg.ClientVersion,
		QueryParams: c.cfg.QueryParams,
		Public:      c.public,
		Host:        c.base.Host,
	}
}

func newRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "0000000000000000"
	}
	return hex.EncodeToString(b)
}

type rawResp struct {
	status    int
	hdr       http.Header
	body      []byte
	requestID string
	url       string
}

// post performs one POST. Network failures come back as classified errors.
func (c *Conn) post(path string, payload []byte, timeout time.Duration, maxRespKB int, extra map[string]string, what string) (*rawResp, *Error) {
	target := c.serviceURL(path)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		e := c.newErr(CodeBadRequest)
		e.Detail = "cannot build the request"
		e.Cause = err
		return nil, e
	}
	rid := newRequestID()
	req.SetBasicAuth(c.cfg.User, c.cfg.Pass)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.cfg.ClientName+"/"+c.cfg.ClientVersion)
	req.Header.Set("X-SAPF-Request-Id", rid)
	c.csrfMu.Lock()
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	c.csrfMu.Unlock()
	for k, v := range extra {
		req.Header.Set(k, v)
	}

	start := time.Now()
	resp, err := c.hc.Do(req)
	if err != nil {
		ne := c.networkError(err, timeout)
		c.debugRequest(path, what, "error "+ne.Code, start)
		return nil, ne
	}
	defer resp.Body.Close()

	limit := int64(maxRespKB)*1024 + 1<<20 // limit plus envelope overhead
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if rerr != nil {
		return nil, c.networkError(rerr, timeout)
	}
	if int64(len(body)) > limit {
		e := c.newErr(CodeResponseTooLarge)
		e.MaxKB = maxRespKB
		e.RequestID = rid
		return nil, e
	}
	c.debugRequest(path, what, fmt.Sprintf("HTTP %d, %d bytes", resp.StatusCode, len(body)), start)
	return &rawResp{status: resp.StatusCode, hdr: resp.Header, body: body, requestID: rid, url: target}, nil
}

// networkError classifies a transport failure.
func (c *Conn) networkError(err error, timeout time.Duration) *Error {
	var oe *net.OpError
	isDial := errors.As(err, &oe) && oe.Op == "dial"
	if !isDial && (errors.Is(err, context.DeadlineExceeded) || isTimeout(err)) {
		e := c.newErr(CodeTimeout)
		e.Seconds = int(timeout / time.Second)
		e.Cause = err
		return e
	}
	e := c.newErr(CodeUnreachable)
	e.Cause = err
	e.Reason = ReasonNetwork
	var dns *net.DNSError
	var unknownAuth x509.UnknownAuthorityError
	var certInvalid x509.CertificateInvalidError
	var hostErr x509.HostnameError
	var recHdr tls.RecordHeaderError
	switch {
	case errors.As(err, &dns):
		e.Reason = ReasonNameNotFound
	case isConnRefused(err):
		e.Reason = ReasonRefused
	case errors.As(err, &unknownAuth), errors.As(err, &certInvalid), errors.As(err, &hostErr), errors.As(err, &recHdr):
		e.Reason = ReasonTLS
	}
	return e
}

// isConnRefused reports a refused connection on every OS. Windows reports it
// as WSAECONNREFUSED (10061), which is not syscall.ECONNREFUSED there.
func isConnRefused(err error) bool {
	if errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var en syscall.Errno
	return errors.As(err, &en) && uintptr(en) == 10061
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// looksLikeLoginPage reports an HTML page that is a login or SAML form.
func looksLikeLoginPage(hdr http.Header, body []byte) bool {
	ct := strings.ToLower(hdr.Get("Content-Type"))
	text := strings.ToLower(string(body))
	if !strings.Contains(ct, "html") && !strings.Contains(text, "<html") && !strings.Contains(text, "<form") {
		return false
	}
	return strings.Contains(text, "samlrequest") || strings.Contains(text, "saml") || strings.Contains(text, `type="password"`)
}

// classify turns a raw answer into an envelope or a classified error
// .
func (c *Conn) classify(r *rawResp, tool string) (*envelope, *Error) {
	base := func(code string) *Error {
		e := c.newErr(code)
		e.Status = r.status
		e.RequestID = r.requestID
		e.Tool = tool
		return e
	}
	if r.status >= 300 && r.status < 400 {
		e := base(CodeAuthRedirect)
		if loc := r.hdr.Get("Location"); loc != "" {
			if lu, err := url.Parse(loc); err == nil {
				e.Detail = lu.Host
			}
		}
		return nil, e
	}
	if r.status == http.StatusUnauthorized {
		return nil, base(CodeAuthFailed)
	}

	env, ours := parseEnvelope(r.body)
	if ours {
		if env.RequestID != "" {
			r.requestID = env.RequestID
		}
		p := int(*env.ProtocolVersion)
		if p < MinProtocol {
			e := base(CodeBackendTooOld)
			e.BackendProtocol = p
			return nil, e
		}
		if p > MaxProtocol {
			e := base(CodeClientTooOld)
			e.BackendProtocol = p
			return nil, e
		}
		if r.status >= 200 && r.status < 300 {
			return env, nil
		}
		return nil, c.fromServerError(r, env, base)
	}

	// Not one of our answers: ICF, kernel, proxy or login page.
	switch {
	case r.status == http.StatusForbidden:
		return nil, base(CodeAuthForbidden)
	case r.status == http.StatusNotFound:
		return nil, base(CodeServiceNotFound)
	case r.status >= 500:
		e := base(CodeBackendError)
		e.Detail = "HTML or empty body"
		e.DialogHint = strings.Contains(strings.ToLower(string(r.body)), "dynpro")
		return nil, e
	case r.status >= 200 && r.status < 300:
		if looksLikeLoginPage(r.hdr, r.body) {
			return nil, base(CodeAuthRedirect)
		}
		e := base(CodeBackendError)
		e.NotSAPFEVER = true
		return nil, e
	}
	e := base(CodeBackendError)
	e.NotSAPFEVER = true
	return nil, e
}

// fromServerError maps our handler's error codes.
func (c *Conn) fromServerError(r *rawResp, env *envelope, base func(string) *Error) *Error {
	code, text := "", ""
	if env.Error != nil {
		code, text = strings.ToUpper(strings.TrimSpace(env.Error.Code)), env.Error.Message
	}
	var e *Error
	switch code {
	case "BAD_REQUEST", "UNKNOWN_OP", "METHOD_NOT_ALLOWED":
		e = base(CodeBadRequest)
	case "NOT_AUTHORISED":
		e = base(CodeAuthForbidden)
	case "TARGET_NOT_ALLOWED":
		e = base(CodeTargetNotAllowed)
	case "TARGET_NOT_FOUND":
		e = base(CodeToolNotDeployed)
	case "REQUEST_TOO_LARGE":
		e = base(CodeRequestTooLarge)
	case "RESPONSE_TOO_LARGE":
		e = base(CodeResponseTooLarge)
	case "CAPABILITY_UNAVAILABLE", "TARGET_KIND_NOT_SUPPORTED":
		e = base(CodeCapabilityNA)
		// The server's own text is the reason ("class X does not implement
		// the tool interface", ...): it is more precise than "does not run
		// <kind> tools".
		e.Reason = strings.TrimRight(strings.TrimSpace(text), ". ")
	default:
		e = base(CodeBackendError)
	}
	e.Detail = text
	if e.Detail == "" {
		e.Detail = code
	}
	e.RequestID = r.requestID
	return e
}

// exchange sends one request and classifies the answer. A 403 asking for a
// CSRF token is retried once with a fetched token (safety net, contract 7).
func (c *Conn) exchange(path string, payload []byte, timeout time.Duration, tool string, maxRespKB int, what string) (*envelope, *Error) {
	raw, err := c.post(path, payload, timeout, maxRespKB, nil, what)
	if err != nil {
		err.Tool = tool
		return nil, err
	}
	if raw.status == http.StatusForbidden && strings.EqualFold(raw.hdr.Get("X-CSRF-Token"), "required") {
		if tok := c.fetchCSRF(path); tok != "" {
			raw, err = c.post(path, payload, timeout, maxRespKB, nil, what+" (retry with CSRF token)")
			if err != nil {
				err.Tool = tool
				return nil, err
			}
		}
	}
	env, ce := c.classify(raw, tool)
	if ce != nil && (c.cfg.Debug || c.cfg.Logf != nil) {
		c.logf("[HTTP-DEBUG] POST %s %s classified as %s%s", path, what, ce.Code, reasonSuffix(ce))
	}
	return env, ce
}

// fetchCSRF asks the service for a token with a handshake POST.
func (c *Conn) fetchCSRF(path string) string {
	payload, _ := marshalHandshake(c.cfg)
	raw, err := c.post(path, payload, c.cfg.HandshakeTimeout, defaultMaxResponseKB, map[string]string{"X-CSRF-Token": "Fetch"}, "op=handshake (CSRF token fetch)")
	if err != nil || raw == nil {
		return ""
	}
	tok := raw.hdr.Get("X-CSRF-Token")
	if tok == "" || strings.EqualFold(tok, "required") {
		return ""
	}
	c.csrfMu.Lock()
	c.csrf = tok
	c.csrfMu.Unlock()
	return tok
}

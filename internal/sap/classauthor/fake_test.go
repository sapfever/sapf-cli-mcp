// SPDX-License-Identifier: Apache-2.0

package classauthor

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// fakeADT simulates the part of a system's ADT service and HTTP service that
// class authoring uses: discovery, class create, lock, source PUT, unlock,
// activation, status, source GET and delete. Knobs switch on the failure modes.
type fakeADT struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	classes  map[string]*fakeClass // lower-case name
	locks    map[string]string     // handle -> class
	log      []string
	putTypes []string // Content-Type of every accepted source PUT
	nextH    int

	handshakeType string // onprem (default) or public

	noADT        bool   // discovery answers 404
	adt500       bool   // discovery answers 500
	adtGarbage   bool   // discovery answers 200 with something that is not a service document
	badAuth      bool   // discovery answers 401
	forbidCreate bool   // class create answers 403
	lockedBy     string // every LOCK answers 403 "locked by <user>"
	failPut      bool   // source PUT answers 500
	failDelete   bool   // DELETE answers 500
	cosmetic500  bool   // activation answers 500 although it succeeds
	silent500    bool   // activation answers 500 with no body and does not activate
	noLocation   bool   // class create answers without a Location header (as 1909 does)

	// activation decides the outcome; the default fails on the marker SYNTAX_ERROR_HERE.
	activation func(c *fakeClass) (body string, ok bool)
}

type fakeClass struct {
	name         string // upper case, as activated
	active       bool   // an active version exists
	activeSource string
	workSource   string // latest written source (the working copy)
}

func newFakeADT(t *testing.T, mut func(f *fakeADT)) *fakeADT {
	t.Helper()
	f := &fakeADT{t: t, classes: map[string]*fakeClass{}, locks: map[string]string{}, handshakeType: "onprem"}
	if mut != nil {
		mut(f)
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

// seed adds an existing class.
func (f *fakeADT) seed(name, source string, active bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := &fakeClass{name: strings.ToUpper(name), workSource: source}
	if active {
		c.active, c.activeSource = true, source
	}
	f.classes[strings.ToLower(name)] = c
}

func (f *fakeADT) has(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.classes[strings.ToLower(name)]
	return ok
}

func (f *fakeADT) class(name string) *fakeClass {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.classes[strings.ToLower(name)]
}

func (f *fakeADT) names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.classes {
		out = append(out, c.name)
	}
	return out
}

func (f *fakeADT) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.log...)
}

// adtCalls counts requests to /sap/bc/adt.
func (f *fakeADT) adtCalls() int {
	n := 0
	for _, l := range f.calls() {
		if strings.Contains(l, "/sap/bc/adt") {
			n++
		}
	}
	return n
}

func (f *fakeADT) count(prefix string) int {
	n := 0
	for _, l := range f.calls() {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

var (
	nameAttr = regexp.MustCompile(`adtcore:name="([^"]+)"`)
	uriAttr  = regexp.MustCompile(`adtcore:uri="([^"]+)"`)
)

func (f *fakeADT) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	q := r.URL.Query()
	key := r.Method + " " + r.URL.Path
	if a := q.Get("_action"); a != "" {
		key += " " + a
	}
	f.mu.Lock()
	f.log = append(f.log, key)
	f.mu.Unlock()
	if r.Header.Get("x-csrf-token") == "fetch" {
		w.Header().Set("x-csrf-token", "tok")
	}

	// the HTTP service (handshake)
	if r.URL.Path == "/sap/bc/http/sap/zsapfever_mcp" {
		f.handshake(w)
		return
	}
	if r.URL.Path == "/sap/bc/adt/discovery" {
		switch {
		case f.noADT:
			w.WriteHeader(404)
		case f.badAuth:
			w.WriteHeader(401)
		case f.adt500:
			w.WriteHeader(500)
		case f.adtGarbage:
			io.WriteString(w, "<html>proxy</html>")
		default:
			io.WriteString(w, `<app:service xmlns:app="http://www.w3.org/2007/app"><app:workspace/></app:service>`)
		}
		return
	}
	if r.URL.Path == "/sap/bc/adt/activation" {
		f.activate(w, string(body))
		return
	}
	if r.URL.Path == "/sap/bc/adt/checkruns" {
		f.checkRun(w, string(body))
		return
	}
	if r.URL.Path == "/sap/bc/adt/oo/classes" && r.Method == http.MethodPost {
		f.create(w, string(body))
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/sap/bc/adt/oo/classes/")
	if rest == r.URL.Path {
		w.WriteHeader(404)
		return
	}
	name, sub, _ := strings.Cut(rest, "/")
	f.mu.Lock()
	c := f.classes[name]
	f.mu.Unlock()

	switch {
	case sub == "source/main" && r.Method == http.MethodGet:
		if c == nil {
			w.WriteHeader(404)
			return
		}
		f.mu.Lock()
		src := c.workSource
		f.mu.Unlock()
		io.WriteString(w, src)
	case sub == "source/main" && r.Method == http.MethodPut:
		if c == nil {
			w.WriteHeader(404)
			return
		}
		if f.failPut {
			w.WriteHeader(500)
			io.WriteString(w, "boom")
			return
		}
		f.mu.Lock()
		if f.locks[q.Get("lockHandle")] != name {
			f.mu.Unlock()
			w.WriteHeader(403)
			io.WriteString(w, "no lock")
			return
		}
		if strings.Contains(string(body), "BAD_DEFINITION_HERE") {
			f.mu.Unlock()
			w.WriteHeader(400)
			io.WriteString(w, "<exc:exception><message>An error occured during the save operation. The changes were not stored.</message><localizedMessage>The class can't be separated into its different source parts (public-, protected-, private section or method implementation)</localizedMessage></exc:exception>")
			return
		}
		f.putTypes = append(f.putTypes, r.Header.Get("Content-Type"))
		c.workSource = string(body)
		f.mu.Unlock()
	case sub == "" && r.Method == http.MethodGet:
		if c == nil {
			w.WriteHeader(404)
			return
		}
		f.mu.Lock()
		active := c.active
		f.mu.Unlock()
		v := "inactive"
		if active {
			v = "active"
		}
		fmt.Fprintf(w, `<class:abapClass xmlns:class="x" adtcore:version="%s" adtcore:name="%s"/>`, v, c.name)
	case sub == "" && r.Method == http.MethodPost && q.Get("_action") == "LOCK":
		if c == nil {
			w.WriteHeader(404)
			return
		}
		if f.lockedBy != "" {
			w.WriteHeader(403)
			fmt.Fprintf(w, "<message>Object %s is currently locked by user %s</message>", c.name, f.lockedBy)
			return
		}
		f.mu.Lock()
		f.nextH++
		h := fmt.Sprintf("H%d", f.nextH)
		f.locks[h] = name
		f.mu.Unlock()
		fmt.Fprintf(w, `<abap><values><DATA><LOCK_HANDLE>%s</LOCK_HANDLE></DATA></values></abap>`, h)
	case sub == "" && r.Method == http.MethodPost && q.Get("_action") == "UNLOCK":
		f.mu.Lock()
		delete(f.locks, q.Get("lockHandle"))
		f.mu.Unlock()
	case sub == "" && r.Method == http.MethodDelete:
		if f.failDelete {
			w.WriteHeader(500)
			return
		}
		f.mu.Lock()
		if f.locks[q.Get("lockHandle")] != name {
			f.mu.Unlock()
			w.WriteHeader(403)
			return
		}
		delete(f.classes, name)
		delete(f.locks, q.Get("lockHandle"))
		f.mu.Unlock()
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeADT) create(w http.ResponseWriter, body string) {
	if f.forbidCreate {
		w.WriteHeader(403)
		io.WriteString(w, "no authorisation")
		return
	}
	m := nameAttr.FindStringSubmatch(body)
	if m == nil {
		w.WriteHeader(400)
		return
	}
	key := strings.ToLower(m[1])
	f.mu.Lock()
	if _, ok := f.classes[key]; ok {
		f.mu.Unlock()
		w.WriteHeader(409)
		return
	}
	f.classes[key] = &fakeClass{name: strings.ToUpper(m[1])}
	f.mu.Unlock()
	if !f.noLocation {
		w.Header().Set("Location", "/sap/bc/adt/oo/classes/"+key)
	}
	w.WriteHeader(200)
}

func (f *fakeADT) activate(w http.ResponseWriter, body string) {
	m := uriAttr.FindStringSubmatch(body)
	if m == nil {
		w.WriteHeader(400)
		return
	}
	f.mu.Lock()
	c := f.classes[strings.TrimPrefix(m[1], "/sap/bc/adt/oo/classes/")]
	f.mu.Unlock()
	if c == nil {
		w.WriteHeader(404)
		return
	}
	if f.silent500 {
		w.WriteHeader(500)
		return
	}
	var out string
	var ok bool
	if f.activation != nil {
		out, ok = f.activation(c)
	} else {
		out, ok = defaultActivation(c)
	}
	f.mu.Lock()
	if ok {
		c.active, c.activeSource = true, c.workSource
	}
	f.mu.Unlock()
	if f.cosmetic500 {
		w.WriteHeader(500)
	}
	io.WriteString(w, out)
}

// defaultActivation fails on the marker SYNTAX_ERROR_HERE, with the line of the
// marker. A clean activation answers 200 with an EMPTY body, as on 1909; an
// error also answers 200 and the object stays inactive. The line attribute is
// the placeholder "1" the real system sends; the true position is in the href.
func defaultActivation(c *fakeClass) (string, bool) {
	f := c.workSource
	if i := strings.Index(f, "SYNTAX_ERROR_HERE"); i >= 0 {
		line := strings.Count(f[:i], "\n") + 1
		return errMsg(c.name, line, `Statement "FOO" is unknown in class `+c.name), false
	}
	return "", true
}

func errMsg(class string, line int, text string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<chkl:messages xmlns:chkl="http://www.sap.com/abapxml/checklist">
 <msg objDescr="Class %s, Method ZIF_SAPFEVER_TOOL~EXECUTE" type="E" line="1"
      href="/sap/bc/adt/oo/classes/%s/source/main#start=%d,4" forceSupported="true">
  <shortText><txt>%s</txt></shortText>
  <atom:link href="/sap/bc/adt/documentation/trmsg/documents?language=E" rel="http://www.sap.com/adt/relations/documentation" type="text/html" xmlns:atom="http://www.w3.org/2005/Atom"/>
 </msg>
</chkl:messages>`, class, strings.ToLower(class), line, text)
}

// checkRun answers the syntax check on the saved version, in the real check-run shape.
func (f *fakeADT) checkRun(w http.ResponseWriter, body string) {
	m := uriAttr.FindStringSubmatch(body)
	if m == nil {
		w.WriteHeader(400)
		return
	}
	f.mu.Lock()
	c := f.classes[strings.TrimPrefix(m[1], "/sap/bc/adt/oo/classes/")]
	f.mu.Unlock()
	if c == nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.sap.adt.checkmessages+xml")
	src := c.workSource
	list := ""
	if i := strings.Index(src, "SYNTAX_ERROR_HERE"); i >= 0 {
		line := strings.Count(src[:i], "\n") + 1
		list = fmt.Sprintf(`<chkrun:checkMessageList><chkrun:checkMessage chkrun:uri="/sap/bc/adt/oo/classes/%s/source/main#start=%d,4" chkrun:type="E" chkrun:shortText="Statement &quot;FOO&quot; is unknown in class %s"/></chkrun:checkMessageList>`,
			strings.ToLower(c.name), line, c.name)
	}
	fmt.Fprintf(w, `<chkrun:checkRunReports xmlns:chkrun="http://www.sap.com/adt/checkrun"><chkrun:checkReport chkrun:reporter="abapCheckRun" chkrun:triggeringUri="%s" chkrun:status="processed" chkrun:statusText="Object %s has been checked">%s</chkrun:checkReport></chkrun:checkRunReports>`,
		m[1], c.name, list)
}

func (f *fakeADT) handshake(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	if f.handshakeType == "public" {
		io.WriteString(w, `{"success":true,"protocol_version":1,"data":{"system_type":"public","sid":"KPM","client":"100","sap_user":"CC1","capabilities":{"execute_class":true,"execute_program":false,"delete":false,"create_via":"manual","create_blocked_reason":"COMM_USER_NO_S_DEVELOP"},"limits":{"max_request_kb":2000,"max_response_kb":15360},"namespaces":{"class_prefix":"ZCL_SF_"}}}`)
		return
	}
	io.WriteString(w, `{"success":true,"protocol_version":1,"data":{"system_type":"onprem","sid":"DEV","client":"801","sap_user":"DEV","capabilities":{"execute_class":true,"execute_program":false,"delete":false,"create_via":"adt"},"limits":{"max_request_kb":2000,"max_response_kb":15360},"namespaces":{"class_prefix":"ZCL_SF_"}}}`)
}

// env builds an Author over a fresh fake.
func newEnv(t *testing.T, mut func(f *fakeADT)) (*Author, *fakeADT) {
	t.Helper()
	f := newFakeADT(t, mut)
	conn, err := httpconn.New(httpconn.Config{
		Name: "PUB", SystemID: "DEV", BaseURL: f.srv.URL, User: "dev", Pass: "pw",
		ClientVersion: "t", RequestTimeout: 5 * time.Second, HandshakeTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewAuthor(conn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return a, f
}

// toolSource returns a class source for the given class name.
func toolSource(class string, extra string) string {
	return "CLASS " + strings.ToLower(class) + " DEFINITION PUBLIC FINAL CREATE PUBLIC.\n  PUBLIC SECTION.\n    INTERFACES zif_sapfever_tool.\nENDCLASS.\n\nCLASS " + strings.ToLower(class) + " IMPLEMENTATION.\n  METHOD zif_sapfever_tool~execute.\n" + extra + "  ENDMETHOD.\nENDCLASS.\n"
}

func wantCode(t *testing.T, err error, code string) *httpconn.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %s, got nil", code)
	}
	he, ok := httpconn.AsError(err)
	if !ok {
		t.Fatalf("want *httpconn.Error %s, got %T: %v", code, err, err)
	}
	if he.Code != code {
		t.Fatalf("want %s, got %s: %s", code, he.Code, he.Message())
	}
	return he
}

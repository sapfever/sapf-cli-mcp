// SPDX-License-Identifier: Apache-2.0

package installer

// Shared in-memory ADT REST test harness for the installer tests.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/adt"
)

// fakeADT is a minimal stateful in-memory ADT REST server: enough of
// discovery/CSRF, GET (status + source + includes), create POST, LOCK/UNLOCK,
// PUT, DELETE, activation and publish for InstallHTTP/InstallRFC to run end to
// end. It records every mutating call so tests can assert ordering and
// idempotency without touching a real SAP system.
type fakeADT struct {
	mu      sync.Mutex
	objects map[string]string // object path -> last create/metadata body
	sources map[string]string // full path (source/main, includes/*) -> PUT body
	creates []string          // names, in creation order
	calls   []string          // "METHOD path" for POST-create/PUT/DELETE
	failOn  string            // create of an object with this name returns HTTP 500
	// failActivate: activating an object with this name answers 200 with an
	// error message (the ADT shape of a failed activation), failCount times
	// (0 = always).
	failActivate string
	failCount    int
	activations  []string // names, in activation order
}

var nameAttrRe = regexp.MustCompile(`adtcore:name="([^"]+)"`)

func newFakeADT() *fakeADT {
	return &fakeADT{objects: map[string]string{}, sources: map[string]string{}}
}

func (f *fakeADT) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("x-csrf-token", "tok")
	switch r.Method {
	case http.MethodGet:
		if p == "/sap/bc/adt/discovery" {
			return
		}
		if src, ok := f.sources[p]; ok {
			io.WriteString(w, src)
			return
		}
		if obj, ok := f.objects[p]; ok && !strings.HasSuffix(p, "/source/main") {
			io.WriteString(w, obj+` adtcore:version="active"`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	case http.MethodPost:
		switch r.URL.Query().Get("_action") {
		case "LOCK":
			f.calls = append(f.calls, "LOCK "+p)
			io.WriteString(w, `<abap><values><DATA><LOCK_HANDLE>h</LOCK_HANDLE></DATA></values></abap>`)
			return
		case "UNLOCK":
			f.calls = append(f.calls, "UNLOCK "+p)
			return
		}
		if p == "/sap/bc/adt/activation" {
			m := nameAttrRe.FindStringSubmatch(string(body))
			name := ""
			if len(m) == 2 {
				name = m[1]
			}
			f.activations = append(f.activations, name)
			if f.failActivate != "" && name == f.failActivate {
				if f.failCount > 0 {
					f.failCount--
					if f.failCount == 0 {
						f.failActivate = ""
					}
				}
				io.WriteString(w, `<chkl:messages xmlns:chkl="http://www.sap.com/abapxml/checklist"><msg type="E" line="1" href="/x/source/main#start=7,2"><shortText><txt>boom</txt></shortText></msg></chkl:messages>`)
			}
			return
		}
		if strings.Contains(p, "publishjobs") {
			return
		}
		m := nameAttrRe.FindStringSubmatch(string(body))
		if len(m) != 2 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if f.failOn == m[1] {
			w.WriteHeader(http.StatusInternalServerError)
			io.WriteString(w, "boom")
			return
		}
		loc := p + "/" + strings.ToLower(m[1])
		f.objects[loc] = string(body)
		f.creates = append(f.creates, m[1])
		f.calls = append(f.calls, "CREATE "+m[1])
		w.Header().Set("Location", loc)
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		f.calls = append(f.calls, "PUT "+p)
		if strings.HasSuffix(p, "/source/main") || strings.Contains(p, "/includes/") {
			f.sources[p] = string(body)
		} else {
			f.objects[p] = string(body)
		}
	case http.MethodDelete:
		f.calls = append(f.calls, "DELETE "+p)
		delete(f.objects, p)
		for k := range f.sources {
			if strings.HasPrefix(k, p+"/") {
				delete(f.sources, k)
			}
		}
	}
}

func newTestInstallClient(t *testing.T, f *fakeADT) *adt.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	c, err := adt.NewClient(adt.Config{BaseURL: srv.URL, User: "u", Pass: "p"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func quiet(string, ...interface{}) {}

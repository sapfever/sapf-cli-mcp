// SPDX-License-Identifier: Apache-2.0

package classauthor

import (
	"strings"
	"sync"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

const cls = "ZCL_SF_HELLO"

func hasSeq(t *testing.T, calls []string, seq ...string) {
	t.Helper()
	i := 0
	for _, c := range calls {
		if i < len(seq) && strings.HasPrefix(c, seq[i]) {
			i++
		}
	}
	if i != len(seq) {
		t.Errorf("calls do not contain the sequence %v:\n%s", seq, strings.Join(calls, "\n"))
	}
}

// ---- create ----------------------------------------------------------------

func TestCreateHappyPath(t *testing.T) {
	a, f := newEnv(t, nil)
	src := toolSource(cls, "")
	res, err := a.Create("zcl_sf_hello", src) // lower case is accepted
	if err != nil {
		t.Fatal(err)
	}
	if res.Action != "created" || !res.Active || res.Package != "$TMP" {
		t.Errorf("%+v", res)
	}
	c := f.class(cls)
	if c == nil || !c.active || c.activeSource != src {
		t.Fatalf("class state %+v", c)
	}
	base := "/sap/bc/adt/oo/classes/zcl_sf_hello"
	hasSeq(t, f.calls(),
		"POST /sap/some-never-matches"[:0]+"GET /sap/bc/http/sap/zsapfever_mcp"[:0]+"GET /sap/bc/adt/discovery",
		"GET "+base, // exists?
		"POST /sap/bc/adt/oo/classes",
		"POST "+base+" LOCK",
		"PUT "+base+"/source/main",
		"POST "+base+" UNLOCK",
		"POST /sap/bc/adt/activation",
		"GET "+base,
	)
	if f.count("DELETE") != 0 {
		t.Error("a successful create must not delete anything")
	}
}

func TestCreateNeverOverwrites(t *testing.T) {
	a, f := newEnv(t, nil)
	f.seed(cls, toolSource(cls, "old"), true)
	_, err := a.Create(cls, toolSource(cls, "new"))
	he := wantCode(t, err, httpconn.CodeClassExists)
	if he.Tool != "hello" || he.Name != cls {
		t.Errorf("%+v", he)
	}
	if f.count("POST /sap/bc/adt/oo/classes ") != 0 && f.count("POST /sap/bc/adt/oo/classes\n") != 0 {
		t.Error("nothing may be created")
	}
	if f.class(cls).activeSource != toolSource(cls, "old") {
		t.Error("the existing class was touched")
	}
	if f.count("PUT") != 0 {
		t.Error("nothing may be written")
	}
}

func TestNameGatesSendNothingToADT(t *testing.T) {
	a, f := newEnv(t, nil)
	for name, want := range map[string]string{
		"ZCL_CUSTOM": httpconn.CodeTargetNotAllowed, // outside the prefix
		"ZCL_SF_":    httpconn.CodeTargetNotAllowed, // prefix only
		"ZCL_SF_THIS_NAME_IS_FAR_TOO_LONG_FOR_ABAP": httpconn.CodeTargetNotAllowed, // over 30 characters
		"ZCL_SF_BAD NAME": httpconn.CodeTargetNotAllowed,
	} {
		if _, err := a.Create(name, toolSource(cls, "")); err == nil {
			t.Errorf("%q must be refused", name)
		} else {
			wantCode(t, err, want)
		}
	}
	// A source that declares another class is refused before any call.
	_, err := a.Create(cls, toolSource("ZCL_SF_OTHER", ""))
	he := wantCode(t, err, httpconn.CodeClassSourceInvalid)
	if he.Declared != "ZCL_SF_OTHER" {
		t.Errorf("declared %q", he.Declared)
	}
	_, err = a.Create(cls, "REPORT zsf_dt_x.")
	if he := wantCode(t, err, httpconn.CodeClassSourceInvalid); he.Declared != "(none)" {
		t.Errorf("declared %q", he.Declared)
	}
	if f.adtCalls() != 0 {
		t.Errorf("no ADT request expected, got %v", f.calls())
	}
}

func TestOnlyTmpPackageIsSupported(t *testing.T) {
	a, f := newEnv(t, nil)
	a.pkg = "ZPKG"
	_, err := a.Create(cls, toolSource(cls, ""))
	he := wantCode(t, err, httpconn.CodePackageNotSupported)
	if he.Package != "ZPKG" || he.Tool != "hello" {
		t.Errorf("%+v", he)
	}
	mustContain(t, he.Message(), "--dev-class 'ZPKG' is not supported in this release. Tools are created in $TMP only.",
		"sapf-cli tool import hello --system PUB --template-file <file>")
	if f.adtCalls() != 0 {
		t.Error("nothing may be sent")
	}
}

func TestCreateActivationErrorsLeaveNothingBehind(t *testing.T) {
	a, f := newEnv(t, nil)
	src := toolSource(cls, "    SYNTAX_ERROR_HERE.\n")
	_, err := a.Create(cls, src)
	he := wantCode(t, err, httpconn.CodeActivationFailed)
	if len(he.Findings) != 1 || he.Findings[0].Severity != "E" || he.Findings[0].Line != 8 || he.Findings[0].Column != 4 {
		t.Fatalf("findings %+v", he.Findings)
	}
	msg := he.Message()
	mustContain(t, msg,
		"class ZCL_SF_HELLO did not activate on system 'PUB' (1 error(s)):",
		"8: Statement \"FOO\" is unknown in class ZCL_SF_HELLO",
		"The new class was removed again; nothing was left behind.")
	if f.has(cls) || len(f.names()) != 0 {
		t.Errorf("classes left behind: %v", f.names())
	}
	if he.CleanupFailed {
		t.Error("cleanup succeeded")
	}
}

func TestCreateCleanupFailureIsReported(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.failDelete = true })
	_, err := a.Create(cls, toolSource(cls, "    SYNTAX_ERROR_HERE.\n"))
	he := wantCode(t, err, httpconn.CodeActivationFailed)
	if !he.CleanupFailed || !strings.Contains(he.Message(), "could not be removed again; delete ZCL_SF_HELLO in ADT") {
		t.Errorf("%s", he.Message())
	}
	if !f.has(cls) {
		t.Error("the fake should still hold the class")
	}
}

// Class activation has answered HTTP 500 while succeeding: the status read decides.
func TestCreateToleratesTheCosmetic500(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.cosmetic500 = true })
	res, err := a.Create(cls, toolSource(cls, ""))
	if err != nil || !res.Active {
		t.Fatalf("%v %+v", err, res)
	}
	if !f.class(cls).active {
		t.Error("not active")
	}
}

func TestCreateWithoutAuthorisationOrADT(t *testing.T) {
	// ADT off, failing or unreadable is AUTHORING_UNAVAILABLE
	// with one of four reasons; SAP refusing S_DEVELOP is NOT_DEVELOPER. A wrong
	// password is the ordinary AUTH_FAILED (not in the authoring table; her
	// sign-off is pending).
	for name, tc := range map[string]struct {
		mut    func(f *fakeADT)
		code   string
		reason string
	}{
		"not a developer": {func(f *fakeADT) { f.forbidCreate = true }, httpconn.CodeNotDeveloper, ""},
		"ADT off":         {func(f *fakeADT) { f.noADT = true }, httpconn.CodeAuthoringUnavailable, "ADT is not active"},
		"ADT failing":     {func(f *fakeADT) { f.adt500 = true }, httpconn.CodeAuthoringUnavailable, "ADT answered HTTP 500"},
		"ADT unreadable":  {func(f *fakeADT) { f.adtGarbage = true }, httpconn.CodeAuthoringUnavailable, "ADT returned an unreadable answer"},
		"bad credentials": {func(f *fakeADT) { f.badAuth = true }, httpconn.CodeAuthFailed, ""},
	} {
		t.Run(name, func(t *testing.T) {
			a, f := newEnv(t, tc.mut)
			_, err := a.Create(cls, toolSource(cls, ""))
			he := wantCode(t, err, tc.code)
			if he.Reason != tc.reason {
				t.Errorf("reason %q, want %q", he.Reason, tc.reason)
			}
			if len(f.names()) != 0 {
				t.Errorf("left behind: %v", f.names())
			}
			switch tc.code {
			case httpconn.CodeNotDeveloper:
				mustContain(t, he.Message(), "user 'dev' is not allowed to create or change classes on system 'PUB' (SAP authorization S_DEVELOP).")
			case httpconn.CodeAuthoringUnavailable:
				mustContain(t, he.Message(), "cannot author classes on system 'PUB': "+tc.reason+".", "must be a developer")
			case httpconn.CodeAuthFailed:
				mustContain(t, he.Message(), "SAP rejected the credentials for system 'PUB'.")
			}
		})
	}
}

func TestCreateWriteFailureUnlocksAndCleansUp(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.failPut = true })
	_, err := a.Create(cls, toolSource(cls, ""))
	if err == nil {
		t.Fatal("must fail")
	}
	if f.count("POST /sap/bc/adt/oo/classes/zcl_sf_hello UNLOCK") != 1 {
		t.Errorf("the lock must be released after a failed write: %v", f.calls())
	}
	if len(f.names()) != 0 {
		t.Errorf("left behind: %v", f.names())
	}
}

// ---- update ----------------------------------------------------------------

func TestUpdateHappyPath(t *testing.T) {
	a, f := newEnv(t, nil)
	f.seed(cls, toolSource(cls, "    \" old\n"), true)
	src := toolSource(cls, "    \" new\n")
	res, err := a.Update(cls, src)
	if err != nil || res.Action != "updated" {
		t.Fatalf("%v %+v", err, res)
	}
	if c := f.class(cls); c.activeSource != src || !c.active {
		t.Errorf("%+v", c)
	}
	if f.count("DELETE") != 0 || f.count("POST /sap/bc/adt/oo/classes HTTP") != 0 {
		t.Error("an update neither creates nor deletes")
	}
	hasSeq(t, f.calls(), "POST /sap/bc/adt/oo/classes/zcl_sf_hello LOCK", "PUT", "POST /sap/bc/adt/oo/classes/zcl_sf_hello UNLOCK", "POST /sap/bc/adt/activation")
}

func TestUpdateWithTheSameSourceWritesNothing(t *testing.T) {
	a, f := newEnv(t, nil)
	old := toolSource(cls, "    \" same\n")
	f.seed(cls, old, true)
	// differs only in line endings, trailing blanks and blank lines
	same := strings.ReplaceAll(old, "\n", "  \r\n") + "\r\n\r\n"
	res, err := a.Update(cls, same)
	if err != nil || res.Action != "unchanged" {
		t.Fatalf("%v %+v", err, res)
	}
	if f.count("PUT") != 0 || f.count("POST /sap/bc/adt/oo/classes/zcl_sf_hello LOCK") != 0 || f.count("POST /sap/bc/adt/activation") != 0 {
		t.Errorf("nothing may be written: %v", f.calls())
	}
}

func TestUpdateOfAnInactiveClassWithTheSameSourceOnlyActivates(t *testing.T) {
	a, f := newEnv(t, nil)
	src := toolSource(cls, "")
	f.seed(cls, src, false)
	res, err := a.Update(cls, src)
	if err != nil || res.Action != "updated" || !f.class(cls).active {
		t.Fatalf("%v %+v", err, res)
	}
	if f.count("PUT") != 0 {
		t.Error("the source is unchanged, no write")
	}
}

func TestUpdateOfAMissingClass(t *testing.T) {
	a, f := newEnv(t, nil)
	_, err := a.Update(cls, toolSource(cls, ""))
	he := wantCode(t, err, httpconn.CodeClassNotFound)
	mustContain(t, he.Message(), "class ZCL_SF_HELLO does not exist on system 'PUB'.", "sapf-cli tool create hello --system PUB")
	if f.count("PUT") != 0 {
		t.Error("nothing may be written")
	}
}

func TestUpdateActivationFailureKeepsTheActiveVersion(t *testing.T) {
	a, f := newEnv(t, nil)
	old := toolSource(cls, "    \" good\n")
	f.seed(cls, old, true)
	_, err := a.Update(cls, toolSource(cls, "    SYNTAX_ERROR_HERE.\n"))
	he := wantCode(t, err, httpconn.CodeActivationFailed)
	mustContain(t, he.Message(), "did not activate", "The class stays inactive and the previously active version is unchanged.")
	if !f.has(cls) || f.class(cls).activeSource != old {
		t.Error("the previously active version must be unchanged")
	}
	if f.count("DELETE") != 0 {
		t.Error("an update failure never deletes")
	}
}

// An older active version must not make a failed activation look like success.
func TestUpdateWithAnErrorStatusAndNoMessagesIsAFailure(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.silent500 = true })
	f.seed(cls, toolSource(cls, "    \" good\n"), true)
	_, err := a.Update(cls, toolSource(cls, "    \" changed\n"))
	he := wantCode(t, err, httpconn.CodeActivationFailed)
	if len(he.Findings) != 1 || !strings.Contains(he.Findings[0].Text, "HTTP 500") {
		t.Errorf("%+v", he.Findings)
	}
}

func TestUpdateOfALockedClass(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.lockedBy = "BOB" })
	f.seed(cls, toolSource(cls, ""), true)
	_, err := a.Update(cls, toolSource(cls, "    \" new\n"))
	he := wantCode(t, err, httpconn.CodeClassLocked)
	if he.LockedBy != "BOB" {
		t.Errorf("locked by %q", he.LockedBy)
	}
	mustContain(t, he.Message(), "class ZCL_SF_HELLO is locked by BOB on system 'PUB'.", "SM12")
	if f.count("PUT") != 0 {
		t.Error("nothing may be written")
	}
}

// ---- validate --------------------------------------------------------------

func TestValidateGoodSourceLeavesNothing(t *testing.T) {
	a, f := newEnv(t, nil)
	f.seed(cls, toolSource(cls, "    \" real\n"), true)
	res, err := a.Validate(cls, toolSource(cls, ""))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(res.Findings) || res.Action != "validated" || res.ScratchLeftover != "" {
		t.Errorf("%+v", res)
	}
	if names := f.names(); len(names) != 1 || names[0] != cls {
		t.Errorf("only the real class may exist afterwards: %v", names)
	}
	if f.class(cls).activeSource != toolSource(cls, "    \" real\n") {
		t.Error("the real class was touched")
	}
	// the scratch class got the user's source under a scratch name
	created := ""
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "PUT /sap/bc/adt/oo/classes/zcl_sf_chk_") {
			created = c
		}
	}
	if created == "" {
		t.Errorf("no scratch write: %v", f.calls())
	}
	if f.count("DELETE /sap/bc/adt/oo/classes/zcl_sf_chk_") != 1 {
		t.Errorf("the scratch class must be deleted exactly once: %v", f.calls())
	}
	// validate uses the syntax check run and never activates the scratch class
	if f.count("POST /sap/bc/adt/checkruns") != 1 || f.count("POST /sap/bc/adt/activation") != 0 {
		t.Errorf("want one check run and no activation: %v", f.calls())
	}
}

func TestValidateBadSourceReportsFindings(t *testing.T) {
	a, f := newEnv(t, nil)
	res, err := a.Validate(cls, toolSource(cls, "    SYNTAX_ERROR_HERE.\n"))
	if err != nil {
		t.Fatalf("compiler errors are findings, not an error: %v", err)
	}
	if !HasErrors(res.Findings) || res.Findings[0].Line != 8 || res.Findings[0].Column != 4 {
		t.Fatalf("%+v", res.Findings)
	}
	// the scratch name never reaches the user
	if strings.Contains(res.Findings[0].Text, "ZCL_SF_CHK_") || !strings.Contains(res.Findings[0].Text, "class "+cls) {
		t.Errorf("text %q", res.Findings[0].Text)
	}
	if len(f.names()) != 0 {
		t.Errorf("left behind: %v", f.names())
	}
}

func TestValidateCleansUpAfterAWriteFailure(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.failPut = true })
	if _, err := a.Validate(cls, toolSource(cls, "")); err == nil {
		t.Fatal("must fail")
	}
	if len(f.names()) != 0 || f.count("POST /sap/bc/adt/oo/classes/zcl_sf_chk_") < 1 {
		t.Errorf("left behind %v; calls %v", f.names(), f.calls())
	}
	if f.count("POST") == 0 {
		t.Fatal("no calls")
	}
}

func TestValidateReportsAScratchClassItCouldNotDelete(t *testing.T) {
	a, _ := newEnv(t, func(f *fakeADT) { f.failDelete = true })
	res, err := a.Validate(cls, toolSource(cls, ""))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.ScratchLeftover, "ZCL_SF_CHK_") {
		t.Errorf("leftover %q", res.ScratchLeftover)
	}
	_, msgs, _ := toResponse(res)
	found := false
	for _, m := range msgs {
		if m.Type == "W" && strings.Contains(m.Message, res.ScratchLeftover) {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning about the leftover: %+v", msgs)
	}
}

// Two validations at once never collide on a name or a lock.
func TestConcurrentValidationsAreIndependent(t *testing.T) {
	a, f := newEnv(t, nil)
	var wg sync.WaitGroup
	results := make([]*Result, 6)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			extra := ""
			if i%2 == 1 {
				extra = "    SYNTAX_ERROR_HERE.\n"
			}
			r, err := a.Validate(cls, toolSource(cls, extra))
			if err != nil {
				t.Errorf("validation %d: %v", i, err)
				return
			}
			results[i] = r
		}(i)
	}
	wg.Wait()
	for i, r := range results {
		if r == nil {
			continue
		}
		if want := i%2 == 1; HasErrors(r.Findings) != want {
			t.Errorf("validation %d: errors=%v want %v", i, HasErrors(r.Findings), want)
		}
	}
	if f.count("POST /sap/bc/adt/oo/classes HTTP") != 0 && len(f.names()) != 0 {
		t.Errorf("left behind: %v", f.names())
	}
	created := 0
	for _, c := range f.calls() {
		if c == "POST /sap/bc/adt/oo/classes" {
			created++
		}
	}
	if created != 6 || len(f.names()) != 0 {
		t.Errorf("created %d scratch classes, %d left", created, len(f.names()))
	}
}

func TestValidateWithAMismatchedOrMissingClass(t *testing.T) {
	a, f := newEnv(t, nil)
	res, err := a.Validate(cls, "REPORT zsf_dt_x.")
	if err != nil || !HasErrors(res.Findings) || !strings.Contains(res.Findings[0].Text, "no CLASS") {
		t.Errorf("%v %+v", err, res)
	}
	_, err = a.Validate(cls, toolSource("ZCL_SF_OTHER", ""))
	wantCode(t, err, httpconn.CodeClassSourceInvalid)
	if f.adtCalls() != 0 {
		t.Error("nothing may be sent")
	}
}

// ---- Public -----------------------------------------------------------------

func TestPublicRefusesAuthoringBeforeADT(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.handshakeType = "public" })
	src := toolSource(cls, "")
	for name, call := range map[string]func() error{
		"create": func() error { _, e := a.Create(cls, src); return e },
		"update": func() error { _, e := a.Update(cls, src); return e },
	} {
		he := wantCode(t, call(), httpconn.CodePublicManualDeploy)
		if he.Tool != "hello" {
			t.Errorf("%s: %+v", name, he)
		}
	}
	// validate is refused on Public with the same code, and its own text.
	_, err := a.Validate(cls, src)
	he := wantCode(t, err, httpconn.CodePublicManualDeploy)
	mustContain(t, he.Message(), "the source for 'hello' cannot be validated from sapf-cli on S/4HANA Cloud Public Edition.", "Nothing was sent to SAP.")
	if f.adtCalls() != 0 {
		t.Errorf("ADT must not be contacted on Public: %v", f.calls())
	}
}

// ---- through System ----------------------------------------------------------

func TestSystemShapesMatchTheRFCPath(t *testing.T) {
	a, f := newEnv(t, nil)
	sys := &System{Conn: a.conn, author: a}

	resp, msgs, err := sys.CreateClass(cls, toolSource(cls, ""), false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Structured.Status != "success" || len(msgs) == 0 || msgs[0].Type != "S" || !strings.Contains(msgs[0].Message, "created and activated") {
		t.Errorf("%+v %+v", resp.Structured, msgs)
	}
	if !strings.Contains(string(resp.Structured.Data), `"action":"created"`) {
		t.Errorf("data %s", resp.Structured.Data)
	}

	// a failing validation is a response with an error message and a line, not a Go error
	resp, msgs, err = sys.ValidateClass(cls, toolSource(cls, "    SYNTAX_ERROR_HERE.\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Structured.Status != "error" {
		t.Errorf("status %q", resp.Structured.Status)
	}
	var e *struct{}
	_ = e
	foundE := false
	for _, m := range msgs {
		if m.Type == "E" && m.Row == 8 && strings.HasPrefix(m.Message, "line 8: ") {
			foundE = true
		}
	}
	if !foundE {
		t.Errorf("no E message with its line: %+v", msgs)
	}
	if len(f.names()) != 1 {
		t.Errorf("only the created class may remain: %v", f.names())
	}

	// typed errors come back as errors
	if _, _, err := sys.CreateClass(cls, toolSource(cls, ""), false); err == nil {
		t.Error("a second create must fail")
	} else {
		wantCode(t, err, httpconn.CodeClassExists)
	}
	// a service call still works through the embedded connection
	if sys.GetSystemID() != "DEV" {
		t.Errorf("system id %q", sys.GetSystemID())
	}
}

func mustContain(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("missing %q in:\n%s", p, got)
		}
	}
}

// The real 1909 create answers without a Location header: the URI is built from the name.
func TestCreateWithoutALocationHeader(t *testing.T) {
	a, f := newEnv(t, func(f *fakeADT) { f.noLocation = true })
	res, err := a.Create(cls, toolSource(cls, ""))
	if err != nil || !res.Active {
		t.Fatalf("%v %+v", err, res)
	}
	if !f.class(cls).active {
		t.Error("not active")
	}
}

// A 400 on the save with "can't be separated into its different source parts"
// means the class definition has a syntax error: a finding with a hint, not a
// transport error, and nothing is left behind or changed.
func TestSaveErrorFromABadDefinition(t *testing.T) {
	bad := toolSource(cls, "    BAD_DEFINITION_HERE\n")

	a, f := newEnv(t, nil)
	_, err := a.Create(cls, bad)
	he := wantCode(t, err, httpconn.CodeActivationFailed)
	if !he.NotStored || len(he.Findings) != 1 || !strings.HasPrefix(he.Findings[0].Text, "The class can't be separated into its different source parts") {
		t.Fatalf("%+v", he)
	}
	mustContain(t, he.Message(),
		"class ZCL_SF_HELLO did not activate on system 'PUB' (1 error(s)):",
		"The changes were not stored. Check the class definition (CLASS ... DEFINITION ... ENDCLASS) for syntax errors.",
		"The new class was removed again; nothing was left behind.")
	if len(f.names()) != 0 {
		t.Errorf("left behind: %v", f.names())
	}
	if f.count("POST /sap/bc/adt/oo/classes/zcl_sf_hello UNLOCK") != 1 {
		t.Error("the lock must be released")
	}

	// update: the class is unchanged and the message says so
	a2, f2 := newEnv(t, nil)
	good := toolSource(cls, "    \" good\n")
	f2.seed(cls, good, true)
	_, err = a2.Update(cls, bad)
	he = wantCode(t, err, httpconn.CodeActivationFailed)
	mustContain(t, he.Message(), "The class is unchanged. Fix the source and run the update again.")
	if f2.class(cls).activeSource != good || f2.class(cls).workSource != good {
		t.Error("a refused save must leave the class as it was")
	}

	// validate: the same problem is the validation RESULT, not an error
	a3, f3 := newEnv(t, nil)
	res, err := a3.Validate(cls, bad)
	if err != nil {
		t.Fatalf("a definition error is a finding: %v", err)
	}
	if !HasErrors(res.Findings) || !strings.Contains(res.Findings[0].Text, "source parts") {
		t.Errorf("%+v", res.Findings)
	}
	if len(f3.names()) != 0 {
		t.Errorf("left behind: %v", f3.names())
	}
}

// Source is sent as UTF-8 text so non-ASCII comments survive.
func TestSourceIsSentAsUTF8(t *testing.T) {
	a, f := newEnv(t, nil)
	if _, err := a.Create(cls, toolSource(cls, "    \" Prüfung der Währung\n")); err != nil {
		t.Fatal(err)
	}
	if len(f.putTypes) == 0 {
		t.Fatal("no PUT")
	}
	for _, ct := range f.putTypes {
		if ct != "text/plain; charset=utf-8" {
			t.Errorf("content type %q", ct)
		}
	}
}

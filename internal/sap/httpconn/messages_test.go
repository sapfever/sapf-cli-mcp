// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"encoding/json"
	"strings"
	"testing"
)

// These tests pin the user texts of 4.3a and 4.3b. A
// wording change must be a deliberate edit of both the documentation and this file. The
// texts below are typed from the documentation, not generated from the code. Cobra adds
// the "Error: " prefix at print time.

func ctx(code string, mod func(e *Error)) *Error {
	e := &Error{
		Code:        code,
		System:      "PUB",
		BaseURL:     "https://sap.example.com",
		Version:     "1.5.0",
		QueryParams: map[string]string{"sap-client": "801", "saml2": "disabled"},
		RequestID:   "rid-42",
		Host:        "sap.example.com",
	}
	if mod != nil {
		mod(e)
	}
	return e
}

func TestPinnedMessages(t *testing.T) {
	const flags = " --query-param saml2=disabled --query-param sap-client=801"
	const guide = "https://github.com/sapfever/sapf-cli-mcp/blob/main/docs/backend.md"
	pub := func(e *Error) { e.Public = true }
	cases := []struct {
		name string
		err  *Error
		want string
	}{
		// ---- 4.3 ----
		{"4.3 Message A", ctx(CodeServiceNotFound, nil),
			"system 'PUB' has no SAPFEVER HTTP service at https://sap.example.com.\n" +
				"sapf-cli 1.5.0 connects to base_url systems through the SAPFEVER HTTP service.\n" +
				"\n" +
				"To keep your existing tools (programs), connect over RFC:\n" +
				"    add \"host\" and \"sysnr\" to 'PUB' in ~/.sapfever-cli.json. sapf-cli then uses RFC for it.\n" +
				"\n" +
				"To use HTTP, install the HTTP service:\n" +
				"    sapf-cli install --transport http --url https://sap.example.com --user <user> --password <password>" + flags + "\n" +
				"HTTP runs class tools (ZCL_SF_*) only. Tools deployed earlier as programs are not available over HTTP until they are ported to classes."},
		{"4.3 Message B", ctx(CodeServiceNotFound, func(e *Error) { e.Public = true; e.BaseURL = "https://my300000-api.s4hana.cloud.sap" }),
			"system 'PUB' has no SAPFEVER HTTP service at https://my300000-api.s4hana.cloud.sap.\n" +
				"This URL is an S/4HANA Cloud Public Edition tenant. sapf-cli does not install the backend there: install it by hand in ADT (docs/backend.md lists the steps); then sapf-cli can use the HTTP transport."},
		{"4.3 401", ctx(CodeAuthFailed, nil), "SAP rejected the credentials for system 'PUB'."},
		{"4.3 401 public", ctx(CodeAuthFailed, pub),
			"SAP rejected the credentials for system 'PUB'.\nUse the communication user from your communication arrangement."},
		{"4.3 403", ctx(CodeAuthForbidden, nil), "User is not authorised for the SAPFEVER HTTP service on 'PUB'."},
		{"4.3 403 public", ctx(CodeAuthForbidden, pub),
			"User is not authorised for the SAPFEVER HTTP service on 'PUB'.\nCheck the communication arrangement."},
		{"4.3b redirect on-prem", ctx(CodeAuthRedirect, nil),
			"SAP redirected the request for system 'PUB' to a login page.\n" +
				"Add \"saml2\": \"disabled\" to query_params for 'PUB' in ~/.sapfever-cli.json, for example \"query_params\": {\"saml2\": \"disabled\"}."},
		{"4.3b redirect public", ctx(CodeAuthRedirect, pub),
			"SAP redirected the request for system 'PUB' to a login page.\n" +
				"Check that the user in ~/.sapfever-cli.json is the communication user from your communication arrangement. Public Edition does not use saml2=disabled."},
		{"4.3b backend too old on-prem", ctx(CodeBackendTooOld, func(e *Error) { e.BackendProtocol = 0 }),
			"the SAPFEVER HTTP service on system 'PUB' is older than sapf-cli 1.5.0 supports (backend protocol 0, supported 1 to 1).\n" +
				"Update the backend: sapf-cli install --transport http --url https://sap.example.com --user <user> --password <password>" + flags},
		{"4.3b backend too old public", ctx(CodeBackendTooOld, func(e *Error) { e.BackendProtocol = 0; e.Public = true }),
			"the SAPFEVER HTTP service on system 'PUB' is older than sapf-cli 1.5.0 supports (backend protocol 0, supported 1 to 1).\n" +
				"Update the SAPFEVER software component in your tenant. See " + guide + "."},
		{"4.3b client too old", ctx(CodeClientTooOld, func(e *Error) { e.BackendProtocol = 2 }),
			"the SAPFEVER HTTP service on system 'PUB' is newer than sapf-cli 1.5.0 supports (backend protocol 2, supported 1 to 1).\n" +
				"Upgrade sapf-cli."},

		// ---- 4.3a ----
		{"4.3a TARGET_NOT_ALLOWED", ctx(CodeTargetNotAllowed, func(e *Error) { e.Name = "ZCL_FOO" }),
			"'ZCL_FOO' cannot run over HTTP on system 'PUB': HTTP runs only classes named ZCL_SF_*.\n" +
				"Rename the class to start with ZCL_SF_ (at most 30 characters in total) and deploy it again."},
		{"4.3a TOOL_WRONG_TRANSPORT program on HTTP", ctx(CodeToolWrongTransport, func(e *Error) { e.Tool = "my_tool"; e.Kind = "program" }),
			"tool 'my_tool' is a program (RFC) tool, and system 'PUB' uses HTTP, which runs class tools only.\n" +
				"To run it as it is, connect over RFC: add \"host\" and \"sysnr\" to 'PUB' in ~/.sapfever-cli.json.\n" +
				"To use HTTP, the tool must be ported to a class (ZCL_SF_*). See " + guide + "."},
		{"4.3a TOOL_WRONG_TRANSPORT program on Public", ctx(CodeToolWrongTransport, func(e *Error) { e.Tool = "my_tool"; e.Kind = "program"; e.Public = true }),
			"tool 'my_tool' is a program (RFC) tool, and system 'PUB' uses HTTP, which runs class tools only.\n" +
				"Public Edition has no RFC. The tool must be a class created in ADT. See " + guide + "."},
		{"4.3a TOOL_WRONG_TRANSPORT class on RFC", ctx(CodeToolWrongTransport, func(e *Error) { e.Tool = "my_tool_http"; e.Kind = "class" }),
			"tool 'my_tool_http' is a class (HTTP) tool, and system 'PUB' uses RFC, which runs program tools only.\n" +
				"Use an HTTP system (base_url without host/sysnr) for this tool. A system with both host/sysnr and base_url uses RFC."},
		{"4.3a TOOL_NOT_DEPLOYED on-prem", ctx(CodeToolNotDeployed, func(e *Error) { e.Tool = "hello"; e.Name = "ZCL_SF_HELLO" }),
			"tool 'hello' is not deployed on system 'PUB': class ZCL_SF_HELLO does not exist there.\n" +
				"Deploy it with: sapf-cli tool create hello --system PUB"},
		{"4.3a TOOL_NOT_DEPLOYED public", ctx(CodeToolNotDeployed, func(e *Error) { e.Tool = "hello"; e.Name = "ZCL_SF_HELLO"; e.Public = true }),
			"tool 'hello' is not deployed on system 'PUB': class ZCL_SF_HELLO does not exist in this tenant.\n" +
				"A developer creates it in ADT and transports it to this tenant. See " + guide + "."},
		{"4.3a PUBLIC_MANUAL_DEPLOY create", ctx(CodePublicManualDeploy, func(e *Error) { e.Tool = "hello"; e.Operation = "create" }),
			"tool 'hello' cannot be created from sapf-cli on S/4HANA Cloud Public Edition.\n" +
				"A developer creates and changes tools in ADT. See " + guide + ".\n" +
				"Nothing was sent to SAP and nothing was changed locally."},
		{"4.3a PUBLIC_MANUAL_DEPLOY update", ctx(CodePublicManualDeploy, func(e *Error) { e.Tool = "hello"; e.Operation = "update" }),
			"tool 'hello' cannot be updated from sapf-cli on S/4HANA Cloud Public Edition.\n" +
				"A developer creates and changes tools in ADT. See " + guide + ".\n" +
				"Nothing was sent to SAP and nothing was changed locally."},
		{"4.3a PUBLIC_MANUAL_DEPLOY delete", ctx(CodePublicManualDeploy, func(e *Error) { e.Tool = "hello"; e.Operation = "delete" }),
			"tool 'hello' cannot be deleted from sapf-cli on S/4HANA Cloud Public Edition.\n" +
				"A developer creates and changes tools in ADT. See " + guide + ".\n" +
				"Nothing was sent to SAP and nothing was changed locally."},
		{"4.3b PUBLIC_MANUAL_DEPLOY validate", ctx(CodePublicManualDeploy, func(e *Error) { e.Tool = "hello"; e.Operation = "validate" }),
			"the source for 'hello' cannot be validated from sapf-cli on S/4HANA Cloud Public Edition.\n" +
				"ADT shows the compiler findings when a developer activates the class. See " + guide + ".\n" +
				"Nothing was sent to SAP."},
		{"4.3b PUBLIC_MANUAL_DEPLOY validate without a tool", ctx(CodePublicManualDeploy, func(e *Error) { e.Operation = "validate" }),
			"the source cannot be validated from sapf-cli on S/4HANA Cloud Public Edition.\n" +
				"ADT shows the compiler findings when a developer activates the class. See " + guide + ".\n" +
				"Nothing was sent to SAP."},
		{"4.3a CAPABILITY_UNAVAILABLE on-prem, kind", ctx(CodeCapabilityNA, func(e *Error) { e.Operation = "execute"; e.Kind = "class" }),
			"system 'PUB' does not support execute: this backend does not run class tools.\n" +
				"Update the backend with: sapf-cli install --transport http --url https://sap.example.com --user <user> --password <password>"},
		{"4.3a CAPABILITY_UNAVAILABLE public, reason", ctx(CodeCapabilityNA, func(e *Error) {
			e.Operation = "execute"
			e.Reason = "Class ZCL_SF_X does not implement ZIF_SAPFEVER_TOOL"
			e.Public = true
		}), "system 'PUB' does not support execute: Class ZCL_SF_X does not implement ZIF_SAPFEVER_TOOL."},
		{"4.3a REQUEST_TOO_LARGE", ctx(CodeRequestTooLarge, func(e *Error) { e.Tool = "big"; e.SizeKB = 2500; e.MaxKB = 2000 }),
			"the request for 'big' is 2500 KB, over the 2000 KB limit of system 'PUB'.\n" +
				"Reduce the source or the parameters. A tool source this large should be split."},
		{"4.3a RESPONSE_TOO_LARGE", ctx(CodeResponseTooLarge, func(e *Error) { e.Tool = "my_tool"; e.MaxKB = 15360 }),
			"the result of 'my_tool' is larger than the 15360 KB limit of system 'PUB' and was not returned.\n" +
				"Narrow the query: use maxRows, selectFields or a tighter whereClause."},
		{"4.3a HTTP_UNREACHABLE name", ctx(CodeUnreachable, func(e *Error) { e.Reason = ReasonNameNotFound }),
			"cannot reach sap.example.com for system 'PUB': name not found.\n" +
				"Check base_url in ~/.sapfever-cli.json and your network, VPN or proxy."},
		{"4.3a HTTP_UNREACHABLE refused", ctx(CodeUnreachable, func(e *Error) { e.Reason = ReasonRefused }),
			"cannot reach sap.example.com for system 'PUB': connection refused.\n" +
				"Check base_url in ~/.sapfever-cli.json and your network, VPN or proxy."},
		{"4.3a HTTP_UNREACHABLE network", ctx(CodeUnreachable, func(e *Error) { e.Reason = ReasonNetwork }),
			"cannot reach sap.example.com for system 'PUB': network unreachable.\n" +
				"Check base_url in ~/.sapfever-cli.json and your network, VPN or proxy."},
		{"4.3a HTTP_UNREACHABLE tls", ctx(CodeUnreachable, func(e *Error) { e.Reason = ReasonTLS }),
			"cannot reach sap.example.com for system 'PUB': TLS certificate not trusted.\n" +
				"Check base_url in ~/.sapfever-cli.json and your network, VPN or proxy.\n" +
				"The certificate is not trusted by this machine. Install the CA certificate; do not switch verification off."},
		{"4.3a HTTP_TIMEOUT on-prem", ctx(CodeTimeout, func(e *Error) { e.Seconds = 120 }),
			"system 'PUB' did not answer within 120 seconds.\n" +
				"The request may still be running in SAP. Check before you retry, especially for tools that write.\n" +
				"SAP's HTTP layer commonly stops requests after about 60 seconds. For long-running programs on an on-prem system, use RFC (add \"host\" and \"sysnr\")."},
		{"4.3a HTTP_TIMEOUT public", ctx(CodeTimeout, func(e *Error) { e.Seconds = 120; e.Public = true }),
			"system 'PUB' did not answer within 120 seconds.\n" +
				"The request may still be running in SAP. Check before you retry, especially for tools that write."},
		{"4.3a HTTP_BAD_REQUEST", ctx(CodeBadRequest, func(e *Error) { e.Detail = "missing op" }),
			"system 'PUB' rejected the request as malformed (missing op).\n" +
				"This is a defect or a version mismatch. Run: sapf-cli version, and report it with request id rid-42."},
		{"4.3a HTTP_BACKEND_ERROR text", ctx(CodeBackendError, func(e *Error) { e.Status = 500; e.Detail = "boom" }),
			"system 'PUB' failed while handling the request (HTTP 500, backend error boom).\n" +
				"Check ST22 in SAP, or the ADT runtime error feed on Public Edition. Request id: rid-42."},
		{"4.3a HTTP_BACKEND_ERROR not ours", ctx(CodeBackendError, func(e *Error) { e.Status = 200; e.NotSAPFEVER = true }),
			"system 'PUB' failed while handling the request (HTTP 200, not a SAPFEVER response).\n" +
				"Check ST22 in SAP, or the ADT runtime error feed on Public Edition. Request id: rid-42."},
		{"4.3a HTTP_BACKEND_ERROR dialog", ctx(CodeBackendError, func(e *Error) { e.Status = 500; e.Detail = "dump"; e.DialogHint = true }),
			"system 'PUB' failed while handling the request (HTTP 500, backend error dump).\n" +
				"Check ST22 in SAP, or the ADT runtime error feed on Public Edition. Request id: rid-42.\n" +
				"Tools that open dialogs or list output cannot run over HTTP; use RFC if the system allows it."},

		// ---- authoring (4.3a, 4.3b) ----
		{"4.3b AUTHORING_UNAVAILABLE not reachable", ctx(CodeAuthoringUnavailable, func(e *Error) { e.Reason = "ADT is not reachable at https://sap.example.com" }),
			"cannot author classes on system 'PUB': ADT is not reachable at https://sap.example.com.\n" +
				"Tools are created over ADT with the user of this system entry: that user must be a developer, and ADT (/sap/bc/adt) must be active. Otherwise deploy the class by hand."},
		{"4.3b AUTHORING_UNAVAILABLE not active", ctx(CodeAuthoringUnavailable, func(e *Error) { e.Reason = "ADT is not active" }),
			"cannot author classes on system 'PUB': ADT is not active.\n" +
				"Tools are created over ADT with the user of this system entry: that user must be a developer, and ADT (/sap/bc/adt) must be active. Otherwise deploy the class by hand."},
		{"4.3a NOT_DEVELOPER", ctx(CodeNotDeveloper, func(e *Error) { e.User = "ALICE" }),
			"user 'ALICE' is not allowed to create or change classes on system 'PUB' (SAP authorization S_DEVELOP).\n" +
				"Use a developer user in ~/.sapfever-cli.json for authoring. Running tools does not need developer rights."},
		{"4.3b CLASS_EXISTS", ctx(CodeClassExists, func(e *Error) { e.Name = "ZCL_SF_HELLO"; e.Tool = "hello" }),
			"class ZCL_SF_HELLO already exists on system 'PUB'.\nUse: sapf-cli tool update hello --system PUB"},
		{"4.3b CLASS_NOT_FOUND", ctx(CodeClassNotFound, func(e *Error) { e.Name = "ZCL_SF_HELLO"; e.Tool = "hello" }),
			"class ZCL_SF_HELLO does not exist on system 'PUB'.\nCreate it with: sapf-cli tool create hello --system PUB"},
		{"4.3b CLASS_LOCKED", ctx(CodeClassLocked, func(e *Error) { e.Name = "ZCL_SF_HELLO"; e.LockedBy = "BOB" }),
			"class ZCL_SF_HELLO is locked by BOB on system 'PUB'.\nWait until the lock is released (transaction SM12) and try again."},
		{"4.3b CLASS_LOCKED unknown user", ctx(CodeClassLocked, func(e *Error) { e.Name = "ZCL_SF_HELLO" }),
			"class ZCL_SF_HELLO is locked by another user on system 'PUB'.\nWait until the lock is released (transaction SM12) and try again."},
		{"4.3b CLASS_SOURCE_INVALID", ctx(CodeClassSourceInvalid, func(e *Error) { e.Name = "ZCL_SF_HELLO"; e.Declared = "ZCL_SF_OTHER" }),
			"the source declares class ZCL_SF_OTHER but the tool class is ZCL_SF_HELLO.\nThe class name in the source must be exactly the tool class name."},
		{"4.3b ACTIVATION_FAILED create", ctx(CodeActivationFailed, func(e *Error) {
			e.Name, e.Operation = "ZCL_SF_HELLO", "create"
			e.Findings = []Finding{{Severity: "E", Line: 15, Text: "The statement \"FOO\" is not defined."}, {Severity: "W", Line: 3, Text: "ignored warning"}, {Severity: "E", Text: "no line"}}
		}),
			"class ZCL_SF_HELLO did not activate on system 'PUB' (2 error(s)):\n" +
				"15: The statement \"FOO\" is not defined.\n" +
				"no line\n" +
				"The new class was removed again; nothing was left behind."},
		{"4.3b ACTIVATION_FAILED update", ctx(CodeActivationFailed, func(e *Error) {
			e.Name, e.Operation = "ZCL_SF_HELLO", "update"
			e.Findings = []Finding{{Severity: "E", Line: 8, Text: "boom"}}
		}),
			"class ZCL_SF_HELLO did not activate on system 'PUB' (1 error(s)):\n" +
				"8: boom\n" +
				"The class stays inactive and the previously active version is unchanged. Fix the source and run the update again."},
		{"4.3b PACKAGE_NOT_SUPPORTED", ctx(CodePackageNotSupported, func(e *Error) { e.Package = "ZPKG"; e.Tool = "hello" }),
			"--dev-class 'ZPKG' is not supported in this release. Tools are created in $TMP only.\n" +
				"A transportable package needs a transport request, which sapf-cli does not handle yet.\n" +
				"To use another package, create the class in ADT and register it: sapf-cli tool import hello --system PUB --template-file <file>"},
		{"4.3b TOOL_NAME_CLASH", ctx(CodeToolNameClash, func(e *Error) { e.Tool = "my_admin_tool"; e.ExistingKind = "program (RFC)" }),
			"a tool named 'my_admin_tool' already exists on this machine as a program (RFC) tool.\n" +
				"This release keeps one tool per name. Rename the new tool, or remove the existing one with: sapf-cli tool delete my_admin_tool"},
		{"4.3b SYSTEM_TYPE_MISMATCH on-prem class on Public", ctx(CodeSystemTypeMismatch, func(e *Error) { e.Tool = "hello"; e.Public = true }),
			"tool 'hello' is a class for on-prem systems and cannot run on system 'PUB' (S/4HANA Cloud Public Edition).\n" +
				"Public Edition allows released APIs only. Use a Public Edition version of this tool."},
		{"4.3b SYSTEM_TYPE_MISMATCH Public class on on-prem", ctx(CodeSystemTypeMismatch, func(e *Error) { e.Tool = "hello" }),
			"tool 'hello' was built for S/4HANA Cloud Public Edition and is not accepted on system 'PUB' (on-prem).\n" +
				"Use an on-prem version of this tool."},
		{"2.5 PUBLISH_CLASS_NEEDS_SYSTEM tool", ctx(CodePublishClassNeedsSystem, func(e *Error) { e.Name = "my_tool_http" }),
			"cannot tell whether class tool 'my_tool_http' is for on-prem or Public Edition.\n" +
				"Select the system it was built on: sapf-cli store publish my_tool_http --system <ID>. An RFC system counts as on-prem; default_system is not used for this."},
		{"2.5 PUBLISH_CLASS_NEEDS_SYSTEM resource", ctx(CodePublishClassNeedsSystem, func(e *Error) { e.Name = "t000_http"; e.Object = "resource" }),
			"cannot tell whether class resource 't000_http' is for on-prem or Public Edition.\n" +
				"Select the system it was built on: sapf-cli store publish t000_http --system <ID>. An RFC system counts as on-prem; default_system is not used for this."},
		// cross-type name and class clashes, with and without the delete hint.
		{"TOOL_NAME_CLASH new tool, resource holds the name", ctx(CodeToolNameClash, func(e *Error) {
			e.Tool, e.Object, e.ExistingType, e.ExistingKind = "stock", "tool", "resource", "class (on-prem HTTP)"
		}),
			"the name 'stock' is already used on this machine by a resource (class (on-prem HTTP)).\n" +
				"Tools and resources share one list of names. Choose another name for the tool, or remove the resource with: sapf-cli resource delete stock"},
		{"TOOL_NAME_CLASH new resource, tool holds the name", ctx(CodeToolNameClash, func(e *Error) {
			e.Tool, e.Object, e.ExistingType, e.ExistingKind = "stock", "resource", "tool", "program (RFC)"
		}),
			"the name 'stock' is already used on this machine by a tool (program (RFC)).\n" +
				"Tools and resources share one list of names. Choose another name for the resource, or remove the tool with: sapf-cli tool delete stock"},
		{"TOOL_NAME_CLASH Public record, no delete hint", ctx(CodeToolNameClash, func(e *Error) {
			e.Tool, e.Object, e.ExistingType, e.ExistingKind, e.NoDeleteHint = "stock", "tool", "resource", "class (Public Edition)", true
		}),
			"the name 'stock' is already used on this machine by a resource (class (Public Edition)).\n" +
				"Tools and resources share one list of names. Choose another name for the tool."},
		{"TOOL_NAME_CLASH Public record, new resource, no delete hint", ctx(CodeToolNameClash, func(e *Error) {
			e.Tool, e.Object, e.ExistingType, e.ExistingKind, e.NoDeleteHint = "stock", "resource", "tool", "class (Public Edition)", true
		}),
			"the name 'stock' is already used on this machine by a tool (class (Public Edition)).\n" +
				"Tools and resources share one list of names. Choose another name for the resource."},
		{"CLASS_NAME_CLASH new tool, resource holds the class", ctx(CodeClassNameClash, func(e *Error) {
			e.Name, e.Object, e.ExistingType, e.Other = "ZCL_SF_STOCK", "tool", "resource", "stock_res"
		}),
			"class ZCL_SF_STOCK is already registered on this machine as resource 'stock_res'.\n" +
				"A class can be a tool or a resource, not both. Use another class name (ZCL_SF_..., at most 30 characters), or remove the resource with: sapf-cli resource delete stock_res"},
		{"CLASS_NAME_CLASH new resource, tool holds the class", ctx(CodeClassNameClash, func(e *Error) {
			e.Name, e.Object, e.ExistingType, e.Other = "ZCL_SF_STOCK", "resource", "tool", "stock"
		}),
			"class ZCL_SF_STOCK is already registered on this machine as tool 'stock'.\n" +
				"A class can be a tool or a resource, not both. Use another class name (ZCL_SF_..., at most 30 characters), or remove the tool with: sapf-cli tool delete stock"},
		{"CLASS_NAME_CLASH Public record, no delete hint", ctx(CodeClassNameClash, func(e *Error) {
			e.Name, e.Object, e.ExistingType, e.Other, e.NoDeleteHint = "ZCL_SF_STOCK", "resource", "tool", "stock", true
		}),
			"class ZCL_SF_STOCK is already registered on this machine as tool 'stock'.\n" +
				"A class can be a tool or a resource, not both. Use another class name (ZCL_SF_..., at most 30 characters)."},
		{"CLASS_NAME_CLASH Public record, new tool, no delete hint", ctx(CodeClassNameClash, func(e *Error) {
			e.Name, e.Object, e.ExistingType, e.Other, e.NoDeleteHint = "ZCL_SF_STOCK", "tool", "resource", "stock_res", true
		}),
			"class ZCL_SF_STOCK is already registered on this machine as resource 'stock_res'.\n" +
				"A class can be a tool or a resource, not both. Use another class name (ZCL_SF_..., at most 30 characters)."},
		{"TOOL_NAME_CLASH same type, resource", ctx(CodeToolNameClash, func(e *Error) {
			e.Tool, e.Object, e.ExistingKind = "stock", "resource", "program (RFC)"
		}),
			"a resource named 'stock' already exists on this machine as a program (RFC) resource.\n" +
				"This release keeps one resource per name. Rename the new resource, or remove the existing one with: sapf-cli resource delete stock"},
		{"4.3a TOOL_WRONG_TRANSPORT resource on HTTP", ctx(CodeToolWrongTransport, func(e *Error) { e.Tool, e.Kind, e.Object = "stock", "program", "resource" }),
			"resource 'stock' is a program (RFC) resource, and system 'PUB' uses HTTP, which runs class resources only.\n" +
				"To run it as it is, connect over RFC: add \"host\" and \"sysnr\" to 'PUB' in ~/.sapfever-cli.json.\n" +
				"To use HTTP, the resource must be ported to a class (ZCL_SF_*). See https://github.com/sapfever/sapf-cli-mcp/blob/main/docs/backend.md."},
		{"4.3a PUBLIC_MANUAL_DEPLOY resource create", ctx(CodePublicManualDeploy, func(e *Error) { e.Tool, e.Operation, e.Object = "stock", "create", "resource" }),
			"resource 'stock' cannot be created from sapf-cli on S/4HANA Cloud Public Edition.\n" +
				"A developer creates and changes resources in ADT. See https://github.com/sapfever/sapf-cli-mcp/blob/main/docs/backend.md.\n" +
				"Nothing was sent to SAP and nothing was changed locally."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Message(); got != tc.want {
				t.Errorf("\n got:\n%s\nwant:\n%s", got, tc.want)
			}
			if tc.err.Error() != tc.err.Message() {
				t.Error("Error() must equal Message()")
			}
		})
	}
}

// the finding list is limited to 20 lines, then "... and <M> more."
func TestActivationFindingsAreLimitedTo20(t *testing.T) {
	var fs []Finding
	for i := 1; i <= 23; i++ {
		fs = append(fs, Finding{Severity: "E", Line: i, Text: "e"})
	}
	m := ctx(CodeActivationFailed, func(e *Error) { e.Name, e.Operation, e.Findings = "ZCL_SF_X", "create", fs }).Message()
	if !strings.HasPrefix(m, "class ZCL_SF_X did not activate on system 'PUB' (23 error(s)):\n1: e\n") ||
		!strings.Contains(m, "\n20: e\n... and 3 more.\n") || strings.Contains(m, "\n21: e") {
		t.Errorf("\n%s", m)
	}
}

// With no query_params the install line ends right after <password>.
func TestMessageAWithoutQueryParams(t *testing.T) {
	e := ctx(CodeServiceNotFound, func(e *Error) { e.QueryParams = nil })
	if !strings.Contains(e.Message(), "--user <user> --password <password>\nHTTP runs class tools") {
		t.Errorf("unexpected tail:\n%s", e.Message())
	}
}

func TestJSONFormIsTheFirstLine(t *testing.T) {
	e := ctx(CodeAuthFailed, nil)
	var got struct {
		Error struct{ Code, System, Message string }
	}
	if err := json.Unmarshal(e.JSON(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error.Code != "AUTH_FAILED" || got.Error.System != "PUB" || got.Error.Message != "SAP rejected the credentials for system 'PUB'." {
		t.Errorf("%+v", got)
	}
	// Multi-line text: only the first line is the message.
	e = ctx(CodeServiceNotFound, nil)
	_ = json.Unmarshal(e.JSON(), &got)
	if strings.Contains(got.Error.Message, "\n") || !strings.HasPrefix(got.Error.Message, "system 'PUB' has no SAPFEVER HTTP service at ") {
		t.Errorf("message %q", got.Error.Message)
	}
	if e.FirstLine() != got.Error.Message {
		t.Error("FirstLine and JSON message differ")
	}
}

// Other programs match these substrings in stderr. They must not change
// without telling it.
func TestStableSubstrings(t *testing.T) {
	for substring, e := range map[string]*Error{
		"has no SAPFEVER HTTP service":                 ctx(CodeServiceNotFound, nil),
		"SAP rejected the credentials":                 ctx(CodeAuthFailed, nil),
		"not authorised for the SAPFEVER HTTP service": ctx(CodeAuthForbidden, nil),
		"Update the backend":                           ctx(CodeBackendTooOld, nil),
		"Upgrade sapf-cli":                             ctx(CodeClientTooOld, nil),
	} {
		if !strings.Contains(e.Message(), substring) {
			t.Errorf("%s: %q missing from\n%s", e.Code, substring, e.Message())
		}
	}
	if b := ctx(CodeServiceNotFound, func(e *Error) { e.Public = true }); !strings.Contains(b.Message(), "has no SAPFEVER HTTP service") {
		t.Error("Message B lost the shared substring")
	}
}

func TestQueryParamFlags(t *testing.T) {
	if QueryParamFlags(nil) != "" || QueryParamFlags(map[string]string{}) != "" {
		t.Error("empty must expand to nothing")
	}
	if got := QueryParamFlags(map[string]string{"b": "2", "a": "1"}); got != " --query-param a=1 --query-param b=2" {
		t.Errorf("got %q", got)
	}
}

// Nothing in a message may carry a secret, even if one sits in the error detail path.
func TestNoPasswordInAnyMessage(t *testing.T) {
	for _, code := range []string{CodeServiceNotFound, CodeAuthFailed, CodeBackendTooOld, CodeCapabilityNA, CodeUnreachable} {
		m := ctx(code, nil).Message()
		if strings.Contains(strings.ToLower(m), "secretpw") {
			t.Errorf("%s leaks", code)
		}
		if !strings.Contains(m, "<password>") && strings.Contains(m, "--password") {
			t.Errorf("%s shows a real password argument", code)
		}
	}
}

func TestClassNotAuthoredOverRFCText(t *testing.T) {
	e := NewSystemError(CodeClassNotAuthoredOverRFC, "ECC", false)
	e.Tool = "my_tool"
	want := "classes cannot be created over RFC. Tool 'my_tool' is a class, and system 'ECC' uses RFC, which creates programs only.\n" +
		"Deploy the class by hand (ADT or SE24), then register it: sapf-cli tool import my_tool --system ECC --template-file <file>\n" +
		"To create classes from sapf-cli, register this SAP system as an HTTP-only entry (base_url, no host/sysnr)."
	if e.Error() != want {
		t.Errorf("\n got %s\nwant %s", e.Error(), want)
	}
	e.Object = "resource"
	if !strings.HasPrefix(e.Error(), "classes cannot be created over RFC. Resource 'my_tool' is a class") || !strings.Contains(e.Error(), "sapf-cli resource import my_tool") {
		t.Errorf("resource variant: %s", e.Error())
	}
}

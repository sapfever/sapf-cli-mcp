// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"fmt"
	"strings"
)

// Message returns the user text of the error. Every text is pinned by tests
// Three texts are not part of the documented table; they are marked in place.
func (e *Error) Message() string {
	id := e.System
	switch e.Code {
	case CodeServiceNotFound:
		if e.Public {
			return fmt.Sprintf("system '%s' has no SAPFEVER HTTP service at %s.\n"+
				"This URL is an S/4HANA Cloud Public Edition tenant. sapf-cli does not install the backend there: install it by hand in ADT (docs/backend.md lists the steps); then sapf-cli can use the HTTP transport.",
				id, e.BaseURL)
		}
		return fmt.Sprintf("system '%s' has no SAPFEVER HTTP service at %s.\n"+
			"sapf-cli %s connects to base_url systems through the SAPFEVER HTTP service.\n"+
			"\n"+
			"To keep your existing tools (programs), connect over RFC:\n"+
			"    add \"host\" and \"sysnr\" to '%s' in ~/.sapfever-cli.json. sapf-cli then uses RFC for it.\n"+
			"\n"+
			"To use HTTP, install the HTTP service:\n"+
			"    sapf-cli install --transport http --url %s --user <user> --password <password>%s\n"+
			"HTTP runs class tools (ZCL_SF_*) only. Tools deployed earlier as programs are not available over HTTP until they are ported to classes.",
			id, e.BaseURL, e.Version, id, e.BaseURL, QueryParamFlags(e.QueryParams))

	case CodeAuthFailed:
		m := fmt.Sprintf("SAP rejected the credentials for system '%s'.", id)
		if e.Public {
			m += "\nUse the communication user from your communication arrangement."
		}
		return m

	case CodeAuthForbidden:
		m := fmt.Sprintf("User is not authorised for the SAPFEVER HTTP service on '%s'.", id)
		if e.Public {
			m += "\nCheck the communication arrangement."
		}
		return m

	case CodeAuthRedirect:
		if e.Public {
			return fmt.Sprintf("SAP redirected the request for system '%s' to a login page.\n"+
				"Check that the user in ~/.sapfever-cli.json is the communication user from your communication arrangement. Public Edition does not use saml2=disabled.", id)
		}
		return fmt.Sprintf("SAP redirected the request for system '%s' to a login page.\n"+
			"Add \"saml2\": \"disabled\" to query_params for '%s' in ~/.sapfever-cli.json, for example \"query_params\": {\"saml2\": \"disabled\"}.",
			id, id)

	case CodeBackendTooOld:
		head := fmt.Sprintf("the SAPFEVER HTTP service on system '%s' is older than sapf-cli %s supports (backend protocol %d, supported %d to %d).",
			id, e.Version, e.BackendProtocol, MinProtocol, MaxProtocol)
		if e.Public {
			return head + fmt.Sprintf("\nUpdate the SAPFEVER software component in your tenant. See %s.", PublicGuideLink)
		}
		return head + fmt.Sprintf("\nUpdate the backend: sapf-cli install --transport http --url %s --user <user> --password <password>%s", e.BaseURL, QueryParamFlags(e.QueryParams))

	case CodeClientTooOld:
		return fmt.Sprintf("the SAPFEVER HTTP service on system '%s' is newer than sapf-cli %s supports (backend protocol %d, supported %d to %d).\n"+
			"Upgrade sapf-cli.",
			id, e.Version, e.BackendProtocol, MinProtocol, MaxProtocol)

	case CodeTargetNotAllowed:
		return fmt.Sprintf("'%s' cannot run over HTTP on system '%s': HTTP runs only classes named ZCL_SF_*.\n"+
			"Rename the class to start with ZCL_SF_ (at most 30 characters in total) and deploy it again.", e.Name, id)

	case CodeToolWrongTransport:
		o := e.obj()
		if e.Kind == "class" { // a class tool on an RFC system
			return fmt.Sprintf("%s '%s' is a class (HTTP) %s, and system '%s' uses RFC, which runs program %ss only.\n"+
				"Use an HTTP system (base_url without host/sysnr) for this %s. A system with both host/sysnr and base_url uses RFC.", o, e.Tool, o, id, o, o)
		}
		head := fmt.Sprintf("%s '%s' is a program (RFC) %s, and system '%s' uses HTTP, which runs class %ss only.", o, e.Tool, o, id, o)
		if e.Public {
			return head + fmt.Sprintf("\nPublic Edition has no RFC. The %s must be a class created in ADT. See %s.", o, PublicGuideLink)
		}
		return head + fmt.Sprintf("\nTo run it as it is, connect over RFC: add \"host\" and \"sysnr\" to '%s' in ~/.sapfever-cli.json.", id) +
			fmt.Sprintf("\nTo use HTTP, the %s must be ported to a class (ZCL_SF_*). See %s.", o, PublicGuideLink)

	case CodeToolNotDeployed:
		o := e.obj()
		if e.Public {
			return fmt.Sprintf("%s '%s' is not deployed on system '%s': class %s does not exist in this tenant.\n"+
				"A developer creates it in ADT and transports it to this tenant. See %s.",
				o, e.Tool, id, e.Name, PublicGuideLink)
		}
		return fmt.Sprintf("%s '%s' is not deployed on system '%s': class %s does not exist there.\n"+
			"Deploy it with: sapf-cli %s create %s --system %s",
			o, e.Tool, id, e.Name, o, e.Tool, id)

	case CodePublicManualDeploy:
		if strings.EqualFold(e.Operation, "validate") {
			what := "the source"
			if e.Tool != "" {
				what = "the source for '" + e.Tool + "'"
			}
			return fmt.Sprintf("%s cannot be validated from sapf-cli on S/4HANA Cloud Public Edition.\n"+
				"ADT shows the compiler findings when a developer activates the class. See %s.\n"+
				"Nothing was sent to SAP.", what, PublicGuideLink)
		}
		return fmt.Sprintf("%s '%s' cannot be %s from sapf-cli on S/4HANA Cloud Public Edition.\n"+
			"A developer creates and changes %ss in ADT. See %s.\n"+
			"Nothing was sent to SAP and nothing was changed locally.",
			e.obj(), e.Tool, pastTense(e.Operation), e.obj(), PublicGuideLink)

	case CodeCapabilityNA:
		reason := e.Reason
		if reason == "" {
			if e.Kind != "" {
				reason = fmt.Sprintf("this backend does not run %s tools", e.Kind)
			} else {
				reason = e.Detail
			}
		}
		m := fmt.Sprintf("system '%s' does not support %s: %s.", id, e.Operation, reason)
		if !e.Public {
			m += fmt.Sprintf("\nUpdate the backend with: sapf-cli install --transport http --url %s --user <user> --password <password>", e.BaseURL)
		}
		return m

	case CodeRequestTooLarge:
		return fmt.Sprintf("the request for '%s' is %d KB, over the %d KB limit of system '%s'.\n"+
			"Reduce the source or the parameters. A tool source this large should be split.",
			e.Tool, e.SizeKB, e.MaxKB, id)

	case CodeResponseTooLarge:
		return fmt.Sprintf("the result of '%s' is larger than the %d KB limit of system '%s' and was not returned.\n"+
			"Narrow the query: use maxRows, selectFields or a tighter whereClause.",
			e.Tool, e.MaxKB, id)

	case CodeUnreachable:
		m := fmt.Sprintf("cannot reach %s for system '%s': %s.\n"+
			"Check base_url in ~/.sapfever-cli.json and your network, VPN or proxy.", e.Host, id, e.Reason)
		if e.Reason == ReasonTLS {
			m += "\nThe certificate is not trusted by this machine. Install the CA certificate; do not switch verification off."
		}
		return m

	case CodeTimeout:
		m := fmt.Sprintf("system '%s' did not answer within %d seconds.\n"+
			"The request may still be running in SAP. Check before you retry, especially for tools that write.", id, e.Seconds)
		if !e.Public {
			m += "\nSAP's HTTP layer commonly stops requests after about 60 seconds. For long-running programs on an on-prem system, use RFC (add \"host\" and \"sysnr\")."
		}
		return m

	case CodeBadRequest:
		return fmt.Sprintf("system '%s' rejected the request as malformed (%s).\n"+
			"This is a defect or a version mismatch. Run: sapf-cli version, and report it with request id %s.",
			id, e.Detail, e.RequestID)

	case CodeBackendError:
		what := "backend error " + e.Detail
		if e.NotSAPFEVER {
			what = "not a SAPFEVER response"
		}
		m := fmt.Sprintf("system '%s' failed while handling the request (HTTP %d, %s).\n"+
			"Check ST22 in SAP, or the ADT runtime error feed on Public Edition. Request id: %s.",
			id, e.Status, what, e.RequestID)
		if e.DialogHint {
			m += "\nTools that open dialogs or list output cannot run over HTTP; use RFC if the system allows it."
		}
		return m

	case CodeAuthoringUnavailable:
		return fmt.Sprintf("cannot author classes on system '%s': %s.\n"+
			"Tools are created over ADT with the user of this system entry: that user must be a developer, and ADT (/sap/bc/adt) must be active. Otherwise deploy the class by hand.",
			id, e.Reason)

	case CodeNotDeveloper:
		return fmt.Sprintf("user '%s' is not allowed to create or change classes on system '%s' (SAP authorization S_DEVELOP).\n"+
			"Use a developer user in ~/.sapfever-cli.json for authoring. Running tools does not need developer rights.", e.User, id)

	case CodeClassExists:
		return fmt.Sprintf("class %s already exists on system '%s'.\nUse: sapf-cli %s update %s --system %s", e.Name, id, e.obj(), e.Tool, id)

	case CodeClassNotFound:
		return fmt.Sprintf("class %s does not exist on system '%s'.\nCreate it with: sapf-cli %s create %s --system %s", e.Name, id, e.obj(), e.Tool, id)

	case CodeActivationFailed:
		return e.activationMessage()

	case CodeClassLocked:
		by := e.LockedBy
		if by == "" {
			by = "another user"
		}
		return fmt.Sprintf("class %s is locked by %s on system '%s'.\nWait until the lock is released (transaction SM12) and try again.", e.Name, by, id)

	case CodeClassSourceInvalid:
		return fmt.Sprintf("the source declares class %s but the tool class is %s.\nThe class name in the source must be exactly the tool class name.", e.Declared, e.Name)

	case CodePublishClassNeedsSystem:
		return fmt.Sprintf("cannot tell whether class %s '%s' is for on-prem or Public Edition.\n"+
			"Select the system it was built on: sapf-cli store publish %s --system <ID>. An RFC system counts as on-prem; default_system is not used for this.",
			e.obj(), e.Name, e.Name)

	case CodeToolExecutionFailed:
		detail := strings.TrimSpace(e.Detail)
		if detail == "" {
			detail = "the call failed"
		}
		return fmt.Sprintf("%s '%s' failed on system '%s': %s", e.obj(), e.Tool, id, detail)

	case CodePublishNotAClassFile:
		//
		return fmt.Sprintf("the source file of class %s '%s' is not a complete class: %s.\n"+
			"A class item needs the full class source, starting with CLASS %s DEFINITION and implementing ZIF_SAPFEVER_TOOL. Nothing was sent to the store.",
			e.obj(), e.Tool, e.Reason, e.Name)

	case CodeToolNameClash, CodeClassNameClash:
		return e.clashMessage()

	case CodePackageNotSupported:
		return fmt.Sprintf("--dev-class '%s' is not supported in this release. %ss are created in $TMP only.\n"+
			"A transportable package needs a transport request, which sapf-cli does not handle yet.\n"+
			"To use another package, create the class in ADT and register it: sapf-cli %s import %s --system %s --template-file <file>", e.Package, capFirst(e.obj()), e.obj(), e.Tool, id)

	case CodeSystemTypeMismatch:
		if e.Public {
			return fmt.Sprintf("%s '%s' is a class for on-prem systems and cannot run on system '%s' (S/4HANA Cloud Public Edition).\n"+
				"Public Edition allows released APIs only. Use a Public Edition version of this %s.", e.obj(), e.Tool, id, e.obj())
		}
		return fmt.Sprintf("%s '%s' was built for S/4HANA Cloud Public Edition and is not accepted on system '%s' (on-prem).\n"+
			"Use an on-prem version of this %s.", e.obj(), e.Tool, id, e.obj())

	case CodeClassNotAuthoredOverRFC:
		obj, objCap := e.obj(), capFirst(e.obj())
		return fmt.Sprintf("classes cannot be created over RFC. %s '%s' is a class, and system '%s' uses RFC, which creates programs only.\n"+
			"Deploy the class by hand (ADT or SE24), then register it: sapf-cli %s import %s --system %s --template-file <file>\n"+
			"To create classes from sapf-cli, register this SAP system as an HTTP-only entry (base_url, no host/sysnr).",
			objCap, e.Tool, id, obj, e.Tool, id)
	}
	if e.Detail != "" {
		return fmt.Sprintf("system '%s': %s (%s)", id, e.Detail, e.Code)
	}
	return fmt.Sprintf("system '%s': %s", id, e.Code)
}

// obj is the object word of a message: "tool" or "resource". all
// texts apply to resources with "tool" replaced by "resource".
func (e *Error) obj() string {
	if strings.EqualFold(e.Object, "resource") {
		return "resource"
	}
	return "tool"
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// The texts of TOOL_NAME_CLASH and CLASS_NAME_CLASH (and
// ) are all here. The remedy lines are kept apart because the Public
// variant (no delete hint) may still change with the maintainer's answer to the maintainer's answer.
const (
	clashSameTypeHead = "a %[1]s named '%[2]s' already exists on this machine as a %[3]s %[1]s."
	clashSameTypeBody = "This release keeps one %[1]s per name. Rename the new %[1]s"
	clashSameTypeHint = ", or remove the existing one with: sapf-cli %[1]s delete %[2]s"
	clashNameHead     = "the name '%s' is already used on this machine by a %s (%s)."
	clashNameBody     = "Tools and resources share one list of names. Choose another name for the %s"
	clashNameHint     = ", or remove the %[1]s with: sapf-cli %[1]s delete %[2]s"
	clashClassHead    = "class %s is already registered on this machine as %s '%s'."
	clashClassBody    = "A class can be a tool or a resource, not both. Use another class name (ZCL_SF_..., at most 30 characters)"
	clashClassHint    = ", or remove the %[1]s with: sapf-cli %[1]s delete %[2]s"
	clashPublicNoHint = "." // Public record: no delete hint until the maintainer's answer
)

func (e *Error) clashMessage() string {
	o := e.obj()
	if e.Code == CodeClassNameClash {
		m := fmt.Sprintf(clashClassHead, e.Name, e.ExistingType, e.Other) + "\n" + clashClassBody
		if e.NoDeleteHint {
			return m + clashPublicNoHint
		}
		return m + fmt.Sprintf(clashClassHint, e.ExistingType, e.Other)
	}
	if e.ExistingType != "" && e.ExistingType != o {
		m := fmt.Sprintf(clashNameHead, e.Tool, e.ExistingType, e.ExistingKind) + "\n" + fmt.Sprintf(clashNameBody, o)
		if e.NoDeleteHint {
			return m + clashPublicNoHint
		}
		return m + fmt.Sprintf(clashNameHint, e.ExistingType, e.Tool)
	}
	m := fmt.Sprintf(clashSameTypeHead, o, e.Tool, e.ExistingKind) + "\n" + fmt.Sprintf(clashSameTypeBody, o)
	if e.NoDeleteHint {
		return m + clashPublicNoHint
	}
	return m + fmt.Sprintf(clashSameTypeHint, o, e.Tool)
}

func pastTense(op string) string {
	switch strings.ToLower(op) {
	case "create":
		return "created"
	case "update":
		return "updated"
	case "delete":
		return "deleted"
	}
	return op
}

// maxFindingsShown limits the lines printed for one failed activation.
const maxFindingsShown = 20

func (e *Error) activationMessage() string {
	errs := 0
	for _, f := range e.Findings {
		if f.Severity == "E" {
			errs++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "class %s did not activate on system '%s' (%d error(s)):", e.Name, e.System, errs)
	shown := 0
	for _, f := range e.Findings {
		if f.Severity != "E" {
			continue
		}
		if shown == maxFindingsShown {
			fmt.Fprintf(&b, "\n... and %d more.", errs-shown)
			break
		}
		shown++
		if f.Line > 0 {
			fmt.Fprintf(&b, "\n%d: %s", f.Line, f.Text)
		} else {
			fmt.Fprintf(&b, "\n%s", f.Text)
		}
	}
	if e.Hint != "" {
		b.WriteString("\n" + e.Hint)
	}
	// State line: what was left on the system.
	switch {
	case e.CleanupFailed:
		fmt.Fprintf(&b, "\nThe new class could not be removed again; delete %s in ADT.", e.Name)
	case strings.EqualFold(e.Operation, "create"):
		b.WriteString("\nThe new class was removed again; nothing was left behind.")
	case e.NotStored:
		b.WriteString("\nThe class is unchanged. Fix the source and run the update again.")
	default:
		b.WriteString("\nThe class stays inactive and the previously active version is unchanged. Fix the source and run the update again.")
	}
	return b.String()
}

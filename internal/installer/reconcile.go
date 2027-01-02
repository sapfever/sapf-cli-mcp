// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"fmt"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/adt"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
)

// This file implements install's default (non-force) reconciliation
// policy, replacing the earlier "detect existing object, hard-stop"
// behavior: for source-based objects, compare the existing object's
// content against what install would deploy -- skip if identical, delete
// + recreate if it has drifted, create if missing. This is what actually
// resolves the "customer installs both RFC and HTTP, common objects
// (ZMCP_PARAM/ZTT_ZMCP_PARAMS/ZCL_SAPFEVER_MCP_UTIL) already exist from
// whichever transport ran first" problem cleanly -- a plain existence
// check can't tell "already correct" from "needs updating," and hard-
// stopping on every existing object made a second transport's install
// require an explicit --force (which must stay a blunt
// "always delete+recreate everything, no comparison" operation, not this
// finer-grained reconciliation).
//
// --force is UNCHANGED by this file: deleteRFCObjects and the HTTP --force pass
// still unconditionally delete every recipe object upfront, then every
// create step below runs against a guaranteed-empty slate. This file's
// logic only matters for the default, non-force path.

// normalizeSource makes two source blobs comparable across cosmetic-only
// differences confirmed in this codebase's own live testing: CRLF vs LF
// line endings, trailing whitespace on otherwise-blank lines, and blank
// LINE COUNT (ABAP gives blank lines zero semantic weight; a live
// ZBAPI_SAPFEVER_MCP_RFC recreation on 2026-09-04 was falsely flagged as
// "drifted" on every single install run purely because the live object
// had two extra blank lines the generated source didn't -- functionally
// identical, but real, unnecessary churn: every run deleted and recreated
// a perfectly correct function module). Blank lines are dropped entirely
// for comparison purposes here, not just collapsed, since their count
// never carries meaning. Does NOT normalize statement order (e.g. a
// class's methods in a different order) -- content that differs only by
// reordering will still show as "changed" and be recreated; harmless
// since the resulting content is byte-for-byte what install always
// deploys, just a source of occasional unnecessary recreation rather than
// a correctness risk.
func normalizeSource(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		trimmed := strings.TrimRight(l, " \t")
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return strings.Join(out, "\n")
}

// reconcileSourceObject implements the default-path policy for one
// source-based object (anything with a PUT-able "<uri>/source/main"):
// missing -> create; exists and content matches -> skip (no-op); exists
// and content differs -> update in place (lock, PUT source, unlock,
// activate; never delete). force bypasses all of
// this -- the caller's upfront delete pass already removed the object, so
// this just creates it fresh.
func reconcileSourceObject(client *adt.Client, log Logf, results *[]ObjectStatus, force bool,
	kind, name, createPath, contentType, createBody, sourceContent string) error {
	uri := createPath + "/" + strings.ToLower(name)
	sourcePath := uri + "/source/main"

	if !force {
		exists, existingSource, err := client.GetSource(sourcePath)
		if err != nil {
			return fmt.Errorf("%s: checking existing content failed: %w", name, err)
		}
		if exists {
			if normalizeSource(existingSource) == normalizeSource(sourceContent) {
				log("  %s already exists and matches -- skipping.", name)
				*results = append(*results, ObjectStatus{Name: name, Kind: kind, Action: "already up to date (skipped)"})
				return nil
			}
			// In place, never delete and recreate: a
			// delete leaves a window in which the object is missing (the
			// 2026-09-04 incident) and loses anything SAP keeps per object.
			log("  %s exists but its content differs from what install deploys -- updating it in place (lock, write, activate).", name)
			if err := updateSourceInPlace(client, log, name, uri, sourceContent, existingSource); err != nil {
				return err
			}
			*results = append(*results, ObjectStatus{Name: name, Kind: kind, Action: "updated in place and activated"})
			return nil
		}
	}

	log("Creating %s %s ...", kind, name)
	if err := createAndActivateSource(client, log, name, uri, createPath, contentType, createBody, sourceContent); err != nil {
		return err
	}
	*results = append(*results, ObjectStatus{Name: name, Kind: kind, Action: "created and activated"})
	return nil
}

// skipIfExists implements the default-path policy for object types this
// package can't meaningfully content-diff (table types with no
// source/main, a function group's container shell, the behavior-pool
// class's split-write includes, a service binding's definition-only
// shape): missing -> caller creates; exists -> skip silently, no error.
// force is handled entirely by the caller's upfront delete pass -- by the
// time force-mode code reaches this check, the object should already be
// gone.
func skipIfExists(client *adt.Client, log Logf, name, uri string) (skip bool, err error) {
	exists, active, _, err := client.GetStatus(uri)
	if err != nil {
		return false, err
	}
	if exists {
		log("  %s already exists (active=%v) -- skipping.", name, active)
		return true, nil
	}
	return false, nil
}

// putSourceLocked writes source to <uri>/source/main under a fresh lock.
func putSourceLocked(client *adt.Client, uri, source string) error {
	csrfToken, lockHandle, err := client.Lock(uri)
	if err != nil {
		return fmt.Errorf("lock failed: %w", err)
	}
	if err := client.PutSource(uri+"/source/main", csrfToken, lockHandle, "text/plain", []byte(source)); err != nil {
		_ = client.Unlock(uri, csrfToken, lockHandle)
		return fmt.Errorf("source PUT failed: %w", err)
	}
	if err := client.Unlock(uri, csrfToken, lockHandle); err != nil {
		return fmt.Errorf("unlock failed: %w", err)
	}
	return nil
}

// maxActivationLines limits the activation messages quoted in an error.
const maxActivationLines = 5

// activateInPlace activates an object that already had an active version and
// tells whether the new version became the active one. It returns "" on
// success, otherwise the reason. For an update a non-2xx answer without error
// messages is a failure too (an older version is active either way, so the
// status read alone cannot prove the new one is).
func activateInPlace(client *adt.Client, name, uri string) string {
	status, body, err := client.ActivateDetailed(adt.ObjectRef{URI: uri, Name: name})
	if err != nil {
		return "activation call failed: " + err.Error()
	}
	findings := classauthor.ParseActivation(body)
	if classauthor.HasErrors(findings) {
		var lines []string
		for _, f := range findings {
			if f.Severity != "E" {
				continue
			}
			if len(lines) == maxActivationLines {
				lines = append(lines, "...")
				break
			}
			if f.Line > 0 {
				lines = append(lines, fmt.Sprintf("line %d: %s", f.Line, f.Text))
			} else {
				lines = append(lines, f.Text)
			}
		}
		return "SAP reported errors: " + strings.Join(lines, "; ")
	}
	if status < 200 || status >= 300 {
		return fmt.Sprintf("activation answered HTTP %d without messages", status)
	}
	_, active, _, err := client.GetStatus(uri)
	if err != nil {
		return "status check after activation failed: " + err.Error()
	}
	if !active {
		return "the object is not active after activation"
	}
	return ""
}

// updateSourceInPlace replaces the source of an existing object and activates
// it, with no delete. On an activation failure it writes the previous source
// back and activates that, so no inactive version with the new source is left
// behind, and it stops the install with the reason. The previously active
// version stays active throughout: an object is never missing.
func updateSourceInPlace(client *adt.Client, log Logf, name, uri, newSource, oldSource string) error {
	if err := putSourceLocked(client, uri, newSource); err != nil {
		return fmt.Errorf("%s: in-place update failed: %v. Nothing was activated; the active version is unchanged. Install stopped", name, err)
	}
	reason := activateInPlace(client, name, uri)
	if reason == "" {
		log("  %s updated in place and activated.", name)
		return nil
	}
	restore := "the previous source was written back and is the active version"
	if err := putSourceLocked(client, uri, oldSource); err != nil {
		restore = fmt.Sprintf("writing the previous source back failed (%v): an inactive version with the new source is left on the system, the previous version is still the active one", err)
	} else if r := activateInPlace(client, name, uri); r != "" {
		restore = "the previous source was written back but re-activating it failed (" + r + "); the previous version is still the active one"
	}
	return fmt.Errorf("%s: the in-place update did not activate: %s. %s. Install stopped", name, reason, restore)
}

// createAndActivateSource is the shared create->lock->PUT source->unlock->
// activate->verify sequence, used by reconcileSourceObject (and mirrors
// rfc.go's createSourceObject closure, which is scoped to InstallRFC and
// not reusable here without a larger refactor).
func createAndActivateSource(client *adt.Client, log Logf, name, uri, createPath, contentType, createBody, sourceContent string) error {
	status, location, body, err := client.Create(createPath, contentType, []byte(createBody))
	if err != nil {
		return fmt.Errorf("%s: create failed: %w", name, err)
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("%s: create returned HTTP %d: %s", name, status, string(body))
	}
	objURI := location
	if objURI == "" {
		objURI = uri
	}
	csrfToken, lockHandle, err := client.Lock(objURI)
	if err != nil {
		return fmt.Errorf("%s: lock failed: %w", name, err)
	}
	if err := client.PutSource(objURI+"/source/main", csrfToken, lockHandle, "text/plain", []byte(sourceContent)); err != nil {
		_ = client.Unlock(objURI, csrfToken, lockHandle)
		return fmt.Errorf("%s: source PUT failed: %w", name, err)
	}
	if err := client.Unlock(objURI, csrfToken, lockHandle); err != nil {
		return fmt.Errorf("%s: unlock failed: %w", name, err)
	}
	if err := client.Activate(adt.ObjectRef{URI: objURI, Name: name}); err != nil {
		return fmt.Errorf("%s: activation failed: %w", name, err)
	}
	_, active, _, err := client.GetStatus(objURI)
	if err != nil {
		return fmt.Errorf("%s: post-activation verification failed: %w", name, err)
	}
	if !active {
		return fmt.Errorf("%s: activation call succeeded but object is NOT reporting active on follow-up GET", name)
	}
	log("  %s created and activated.", name)
	return nil
}

// SPDX-License-Identifier: Apache-2.0

// Package installer implements `sapf-cli install`: it deploys the SAPFEVER
// backend entry point (RFC function module and its objects, or the HTTP
// service classes) to a target SAP system through raw ADT REST object
// authoring.
//
// `install` deploys ONLY the backend entry point itself, never tools (that is
// `sapf-cli tool create`'s job). The ABAP sources it deploys are embedded from
// internal/backend; nothing else is ever sent.
package installer

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/adt"
	"github.com/sapfever/sapf-cli-mcp/internal/backend/common"
	"github.com/sapfever/sapf-cli-mcp/internal/backend/rfc"
)

// Logf is the logging hook install wires to fmt.Printf in --verbose mode.
type Logf func(format string, args ...interface{})

// ObjectStatus is the outcome of one object's create-or-detect step,
// reported back to the caller for the final summary.
type ObjectStatus struct {
	Name       string
	Kind       string // e.g. "DDIC structure", "table type", "class", "function module"
	Action     string // "already active (skipped)", "created and activated", "blocked"
	AlreadyHad bool
}

// StopExistingError is returned when an object already exists/is active and
// force was not requested -- per the maintainer's chosen idempotency policy
// , install stops before making
// any further changes rather than silently skipping or overwriting.
type StopExistingError struct {
	ObjectName string
	Active     bool
}

func (e *StopExistingError) Error() string {
	state := "exists but is not active"
	if e.Active {
		state = "already exists and is active"
	}
	return fmt.Sprintf("object %s %s -- rerun with --force to delete and recreate the full chain, or use a different --package", e.ObjectName, state)
}

// NOTE: DDIC definitions are the literal embedded content captured from real
// deployed objects (internal/backend), not generated from Go field lists, so
// there is no second source of truth to drift.

func structureCreateXML(name, description, pkg string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<blue:blueSource xmlns:blue="http://www.sap.com/wbobj/blue" xmlns:adtcore="http://www.sap.com/adt/core"
    adtcore:type="TABL/DS" adtcore:name="%s"
    adtcore:description="%s" adtcore:language="EN" adtcore:masterLanguage="EN">
  <adtcore:packageRef adtcore:name="%s"/>
</blue:blueSource>`, name, description, pkg)
}

func tableCreateXML(name, description, pkg string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<blue:blueSource xmlns:blue="http://www.sap.com/wbobj/blue" xmlns:adtcore="http://www.sap.com/adt/core"
    adtcore:type="TABL/DT" adtcore:name="%s"
    adtcore:description="%s" adtcore:language="EN" adtcore:masterLanguage="EN">
  <adtcore:packageRef adtcore:name="%s"/>
</blue:blueSource>`, name, description, pkg)
}

// tableTypeCreateXML follows the FULL live-proven shape (see the
// ADT schema) -- this schema is strict about structural completeness even for
// logically-empty elements; a semantically-minimal payload is rejected.
func tableTypeCreateXML(name, description, pkg, rowType string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<ttyp:tableType xmlns:ttyp="http://www.sap.com/dictionary/tabletype" xmlns:adtcore="http://www.sap.com/adt/core"
    adtcore:type="TTYP/DA" adtcore:name="%s"
    adtcore:description="%s" adtcore:language="EN" adtcore:masterLanguage="EN">
  <adtcore:packageRef adtcore:name="%s"/>
  <ttyp:rowType>
    <ttyp:typeKind>dictionaryType</ttyp:typeKind>
    <ttyp:typeName>%s</ttyp:typeName>
    <ttyp:builtInType><ttyp:dataType>STRU</ttyp:dataType><ttyp:length>000000</ttyp:length><ttyp:decimals>000000</ttyp:decimals></ttyp:builtInType>
    <ttyp:rangeType/>
  </ttyp:rowType>
  <ttyp:accessType>standard</ttyp:accessType>
  <ttyp:primaryKey ttyp:isVisible="true" ttyp:isEditable="true">
    <ttyp:definition>standard</ttyp:definition>
    <ttyp:kind>nonUnique</ttyp:kind>
    <ttyp:components ttyp:isVisible="false"/>
    <ttyp:alias/>
  </ttyp:primaryKey>
  <ttyp:secondaryKeys ttyp:isVisible="true" ttyp:isEditable="true">
    <ttyp:allowed>notSpecified</ttyp:allowed>
  </ttyp:secondaryKeys>
</ttyp:tableType>`, name, description, pkg, rowType)
}

func classCreateXML(name, description, pkg string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<class:abapClass xmlns:class="http://www.sap.com/adt/oo/classes" xmlns:adtcore="http://www.sap.com/adt/core"
    class:final="true" class:visibility="public" class:category="generalObjectType"
    adtcore:type="CLAS/OC" adtcore:name="%s" adtcore:description="%s" adtcore:language="EN" adtcore:masterLanguage="EN">
  <adtcore:packageRef adtcore:name="%s"/>
</class:abapClass>`, name, description, pkg)
}

func funcGroupCreateXML(name, description, pkg string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<group:abapFunctionGroup xmlns:group="http://www.sap.com/adt/functions/groups" xmlns:adtcore="http://www.sap.com/adt/core"
  adtcore:name="%s" adtcore:type="FUGR/F" adtcore:description="%s">
  <adtcore:packageRef adtcore:name="%s"/>
</group:abapFunctionGroup>`, name, description, pkg)
}

func funcModuleCreateXML(name, description, groupName, groupURI string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<fmodule:abapFunctionModule xmlns:fmodule="http://www.sap.com/adt/functions/fmodules" xmlns:adtcore="http://www.sap.com/adt/core"
  adtcore:name="%s" adtcore:type="FUGR/FF" adtcore:description="%s" fmodule:processingType="rfc">
  <adtcore:containerRef adtcore:uri="%s" adtcore:type="FUGR/F" adtcore:name="%s"/>
</fmodule:abapFunctionModule>`, name, description, groupURI, groupName)
}

// --- Classic-pseudo-comment -> modern FUNCTION-block signature conversion ---
//
// backend/rfc/ZBAPI_SAPFEVER_MCP_RFC.abap is maintained in the classic SE37
// "text representation" (a `*"----.../*"*"Local Interface:` pseudo-comment
// header). ADT REST's source/main rejects that style outright
// . The real,
// live ADT-authored signature uses the modern
// `FUNCTION <name> IMPORTING ... EXPORTING ... TABLES ... EXCEPTIONS ... .`
// block instead -- this parses the classic header and
// re-renders it that way, so the .abap file on disk stays the single
// source of truth for the real signature.
var (
	clauseRe = regexp.MustCompile(`(?i)^\*"\s*(IMPORTING|EXPORTING|CHANGING|TABLES|EXCEPTIONS)\s*$`)
	paramRe  = regexp.MustCompile(`(?i)^\*"\s*(?:VALUE\((\w+)\)|(\w+))\s+TYPE\s+(\w+)\s*$`)
	// tablesParamRe additionally accepts the classic FM-Builder TABLES
	// form, "<name> STRUCTURE <type>" (no TYPE keyword at all) -- distinct
	// from paramRe's TYPE-only form used for IMPORTING/EXPORTING/CHANGING.
	tablesParamRe = regexp.MustCompile(`(?i)^\*"\s*(\w+)\s+(?:STRUCTURE|TYPE)\s+(\w+)\s*$`)
	exceptRe      = regexp.MustCompile(`(?i)^\*"\s*(\w+)\s*$`)
)

type convertedSignature struct {
	Importing  []string // "name TYPE type"
	Exporting  []string
	Changing   []string
	Tables     []string // "name TYPE STANDARD TABLE" (generic/untyped -- see below)
	Exceptions []string
}

// parseClassicHeader parses the pseudo-comment interface block (the lines
// between the function's two `*"----...` delimiter lines).
func parseClassicHeader(headerLines []string) convertedSignature {
	var sig convertedSignature
	clause := ""
	for _, line := range headerLines {
		if m := clauseRe.FindStringSubmatch(line); m != nil {
			clause = strings.ToUpper(m[1])
			continue
		}
		switch clause {
		case "IMPORTING", "EXPORTING", "CHANGING":
			if m := paramRe.FindStringSubmatch(line); m != nil {
				name := m[1]
				if name == "" {
					name = m[2]
				}
				entry := fmt.Sprintf("value(%s) type %s", strings.ToLower(name), strings.ToLower(m[3]))
				switch clause {
				case "IMPORTING":
					sig.Importing = append(sig.Importing, entry)
				case "EXPORTING":
					sig.Exporting = append(sig.Exporting, entry)
				case "CHANGING":
					sig.Changing = append(sig.Changing, entry)
				}
			}
		case "TABLES":
			if m := tablesParamRe.FindStringSubmatch(line); m != nil {
				// Modern dialect rejects a row-type suffix for TABLES
				// params ("Parameter OF declares no type") -- generic
				// TYPE STANDARD TABLE is the only accepted form
				// -- m[2] (the classic
				// row type, STRUCTURE- or TYPE-declared) is deliberately
				// discarded, not carried into the modern signature.
				sig.Tables = append(sig.Tables, fmt.Sprintf("%s type standard table", strings.ToLower(m[1])))
			}
		case "EXCEPTIONS":
			if m := exceptRe.FindStringSubmatch(line); m != nil {
				sig.Exceptions = append(sig.Exceptions, strings.ToLower(m[1]))
			}
		}
	}
	return sig
}

// ConvertClassicFunctionSource converts a classic SE37-text-representation
// FM source (FUNCTION <name>. *"---- ... *"---- <body> ENDFUNCTION.) into
// the modern ADT REST source/main dialect. Returns an error if the source
// doesn't look like the expected classic shape (fail loudly rather than
// silently deploy a malformed signature).
func ConvertClassicFunctionSource(name, classicSource string) (string, error) {
	lines := strings.Split(classicSource, "\n")
	if len(lines) < 3 {
		return "", fmt.Errorf("source too short to be a classic FM text representation")
	}
	if !strings.HasPrefix(strings.TrimSpace(strings.ToUpper(lines[0])), "FUNCTION") {
		return "", fmt.Errorf("expected first line to start with FUNCTION, got: %q", lines[0])
	}

	delimRe := regexp.MustCompile(`^\*"-+\s*$`)
	firstDelim, secondDelim := -1, -1
	for i, l := range lines {
		if delimRe.MatchString(l) {
			if firstDelim == -1 {
				firstDelim = i
			} else {
				secondDelim = i
				break
			}
		}
	}
	if firstDelim == -1 || secondDelim == -1 {
		return "", fmt.Errorf("could not find the classic `*\"----` header delimiters in source")
	}

	sig := parseClassicHeader(lines[firstDelim+1 : secondDelim])
	body := strings.Join(lines[secondDelim+1:], "\n")

	var b strings.Builder
	fmt.Fprintf(&b, "function %s\n", strings.ToLower(name))
	writeClause := func(kw string, entries []string) {
		if len(entries) == 0 {
			return
		}
		fmt.Fprintf(&b, "  %s\n", kw)
		for _, e := range entries {
			fmt.Fprintf(&b, "    %s\n", e)
		}
	}
	writeClause("importing", sig.Importing)
	writeClause("exporting", sig.Exporting)
	writeClause("changing", sig.Changing)
	writeClause("tables", sig.Tables)
	if len(sig.Exceptions) > 0 {
		b.WriteString("  exceptions\n")
		for _, e := range sig.Exceptions {
			fmt.Fprintf(&b, "    %s\n", e)
		}
	}
	// Trim trailing newline before the closing period so the header ends
	// "... TYPE bapiret2_t." on its own clean line, matching the live-
	// proven shape exactly.
	header := strings.TrimRight(b.String(), "\n")
	return header + ".\n" + body, nil
}

// InstallRFC deploys the RFC entry point chain against client, creating the
// package under pkg. Returns per-object statuses on success, or a
// StopExistingError if any object already exists and force is false
// .
func InstallRFC(client *adt.Client, pkg string, force bool, log Logf) ([]ObjectStatus, error) {
	var results []ObjectStatus

	if force {
		log("--force set: deleting any existing RFC recipe objects first, in reverse dependency order ...")
		if err := deleteRFCObjects(client, log); err != nil {
			return results, fmt.Errorf("--force delete pass failed: %w", err)
		}
		log("--force delete pass complete. Rebuilding from scratch.")
	}

	err := installRFCChain(client, pkg, force, log, &results)
	return results, err
}

// installRFCChain creates/reconciles the 8 RFC-stack objects (ZMCP_PARAM,
// ZMCP_DATA_EXCHANGE, ZTT_ZMCP_PARAMS, ZTT_ZMCP_DATA_EXCHANGE, ZMCP_PAGING,
// ZCL_SAPFEVER_MCP_UTIL, function group ZMCP, FM ZBAPI_SAPFEVER_MCP_RFC) in
// dependency order, appending to results. Used by InstallRFC, which does the
// --force delete pass first.
func installRFCChain(client *adt.Client, pkg string, force bool, log Logf, resultsOut *[]ObjectStatus) error {
	results := *resultsOut
	defer func() { *resultsOut = results }()

	// Default (non-force) path: reconcile by content, not by bare
	// existence -- skip if an existing object already matches what we'd
	// deploy, update in place if it has drifted,
	// create if missing. This
	// is what lets the HTTP install run safely on a system where the RFC install
	// already deployed the shared common objects (and vice versa) without
	// requiring --force. --force keeps its own, separate, blunter
	// meaning: deleteRFCObjects already unconditionally deleted everything
	// above, so every reconcileSourceObject call below just creates fresh.
	createSourceObject := func(kind, name, description, createPath, contentType, createBody, ddlSource string) error {
		return reconcileSourceObject(client, log, &results, force, kind, name, createPath, contentType, createBody, ddlSource)
	}

	// 1. ZMCP_PARAM (structure) -- real embedded DDL (backend/common/ZMCP_PARAM.ddl.txt),
	// captured live 2026-09-04. NOT hand-generated -- see embed.go's comment
	// for why the earlier hand-generated version was a real bug (wrong
	// field type for VALUE).
	if err := createSourceObject("DDIC structure", "ZMCP_PARAM", "ZMCP_PARAM",
		"/sap/bc/adt/ddic/structures", "application/vnd.sap.adt.structures.v2+xml",
		structureCreateXML("ZMCP_PARAM", "ZMCP_PARAM", pkg),
		common.ZMCPParamDDL); err != nil {
		return err
	}

	// 2. ZMCP_DATA_EXCHANGE (structure) -- real embedded DDL
	// (backend/rfc/ZMCP_DATA_EXCHANGE.ddl.txt), captured live 2026-09-04.
	// The earlier hand-generated version was MISSING the PAGE_NUM/
	// TOTAL_PAGES fields the real ZBAPI_SAPFEVER_MCP_RFC.abap logic
	// actually reads (`ls_data_in-PAGE_NUM`/`-TOTAL_PAGES`) -- a real,
	// --force-recreation-breaking bug, not a cosmetic one.
	if err := createSourceObject("DDIC structure", "ZMCP_DATA_EXCHANGE", "ZMCP_DATA_EXCHANGE",
		"/sap/bc/adt/ddic/structures", "application/vnd.sap.adt.structures.v2+xml",
		structureCreateXML("ZMCP_DATA_EXCHANGE", "ZMCP_DATA_EXCHANGE", pkg),
		rfc.ZMCPDataExchangeDDL); err != nil {
		return err
	}

	// 3. ZTT_ZMCP_PARAMS (table type, row type = ZMCP_PARAM) -- no
	// source/main, single structured-XML create call.
	// Reconciled by row-type reference (createTableType's own doc comment).
	// Definition in backend/common/ZTT_ZMCP_PARAMS.ttyp.txt (drift test:
	// TestTableTypeDefinitionFilesMatchTheInstaller).
	if err := createTableType("ZTT_ZMCP_PARAMS", "Table of ZMCP_PARAM", pkg, "ZMCP_PARAM", client, log, force, &results); err != nil {
		return err
	}

	// 4. ZTT_ZMCP_DATA_EXCHANGE (table type, row type = ZMCP_DATA_EXCHANGE).
	// Definition in backend/rfc/ZTT_ZMCP_DATA_EXCHANGE.ttyp.txt.
	if err := createTableType("ZTT_ZMCP_DATA_EXCHANGE", "Table of ZMCP_DATA_EXCHANGE", pkg, "ZMCP_DATA_EXCHANGE", client, log, force, &results); err != nil {
		return err
	}

	// 4b. ZIF_SAPFEVER_TOOL (interface): the contract of a class tool, shared
	// with the HTTP install. Always reconciled by content, never force-deleted
	// (an HTTP runner class may depend on it).
	if err := toolInterfaceObject().Install(client, pkg, false, log, &results); err != nil {
		return err
	}

	// 5. ZMCP_PAGING (classic transparent table) -- real embedded DDL
	// (backend/rfc/ZMCP_PAGING.ddl.txt), captured live 2026-09-04. The
	// earlier hand-generated version used the wrong types for PAGE_DATA
	// (unbounded abap.string(0) vs the real bounded abap.string(30000))
	// and TIMESTAMP (abap.dec(21,7) vs the real builtin `timestampl`).
	// NOTE: the optional TIMESTAMP index noted in backend/rfc/README.md
	// is NOT created by this increment -- housekeeping-delete performance
	// only, not required for functional correctness. Flagged as a known,
	// deliberate gap, not an oversight.
	if err := createSourceObject("classic transparent table", "ZMCP_PAGING", "ZMCP_PAGING",
		"/sap/bc/adt/ddic/tables", "application/vnd.sap.adt.tables.v2+xml",
		tableCreateXML("ZMCP_PAGING", "ZMCP_PAGING", pkg),
		rfc.ZMCPPagingDDL); err != nil {
		return err
	}

	// 6. ZCL_SAPFEVER_MCP_UTIL (plain global class, real embedded source)
	if err := createSourceObject("global class", "ZCL_SAPFEVER_MCP_UTIL", "SAPfever MCP framework utility class",
		"/sap/bc/adt/oo/classes", "application/vnd.sap.adt.oo.classes.v2+xml",
		classCreateXML("ZCL_SAPFEVER_MCP_UTIL", "SAPfever MCP framework utility class", pkg),
		rfc.ZCLSapfeverMCPUtilSource); err != nil {
		return err
	}

	// 7. ZMCP (function group) -- active immediately on creation, no
	// separate activation needed for a source-less group shell.
	groupURI := "/sap/bc/adt/functions/groups/zmcp"
	groupSkip, err := skipIfExists(client, log, "ZMCP", groupURI)
	if err != nil {
		return err
	}
	if groupSkip {
		results = append(results, ObjectStatus{Name: "ZMCP", Kind: "function group", Action: "already exists (skipped)"})
	} else {
		log("Creating function group ZMCP ...")
		status, _, body, err := client.Create("/sap/bc/adt/functions/groups", "application/vnd.sap.adt.functions.groups.v2+xml",
			[]byte(funcGroupCreateXML("ZMCP", "SAPfever MCP RFC function group", pkg)))
		if err != nil {
			return fmt.Errorf("ZMCP: create failed: %w", err)
		}
		if status < 200 || status >= 300 {
			return fmt.Errorf("ZMCP: create returned HTTP %d: %s", status, string(body))
		}
		log("  ZMCP created (active).")
		results = append(results, ObjectStatus{Name: "ZMCP", Kind: "function group", Action: "created"})
	}

	// 8. ZBAPI_SAPFEVER_MCP_RFC (function module inside ZMCP), real
	// multi-parameter signature converted from the classic source.
	fmURI := groupURI + "/fmodules/zbapi_sapfever_mcp_rfc"
	modernSource, err := ConvertClassicFunctionSource("ZBAPI_SAPFEVER_MCP_RFC", rfc.ZBAPISapfeverMCPRFCSource)
	if err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: could not convert classic source to modern ADT syntax: %w", err)
	}

	if !force {
		// Check existence via GetStatus FIRST, not GetSource directly --
		// real-incident-confirmed gotcha (2026-09-04): GETting
		// source/main for a function module that genuinely does not
		// exist returns HTTP 500 ExceptionInternalServerError, NOT 404,
		// unlike every other object type in this recipe. GetSource alone
		// can't distinguish "doesn't exist" from "real server error" for
		// this object type, and crashed the reconcile check the one time
		// this module was legitimately missing (mid --force-recovery).
		// GetStatus's own detail-representation GET correctly returns 404
		// for a missing function module, so check that first and only
		// call GetSource when we already know the object exists.
		exists, _, _, err := client.GetStatus(fmURI)
		if err != nil {
			return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: checking existence failed: %w", err)
		}
		if exists {
			_, existingSource, err := client.GetSource(fmURI + "/source/main")
			if err != nil {
				return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: checking existing content failed: %w", err)
			}
			if normalizeSource(existingSource) == normalizeSource(modernSource) {
				log("  ZBAPI_SAPFEVER_MCP_RFC already exists and matches -- skipping.")
				results = append(results, ObjectStatus{Name: "ZBAPI_SAPFEVER_MCP_RFC", Kind: "function module", Action: "already up to date (skipped)"})
				return nil
			}
			// In place, never delete and recreate:
			// deleting the module made every RFC call fail
			// until it was back (the 2026-09-04 incident).
			log("  ZBAPI_SAPFEVER_MCP_RFC exists but its content differs -- updating it in place (lock, write, activate).")
			if err := updateSourceInPlace(client, log, "ZBAPI_SAPFEVER_MCP_RFC", fmURI, modernSource, existingSource); err != nil {
				return err
			}
			if err := ensureFMRemoteEnabled(client, log, fmURI, groupURI); err != nil {
				return err
			}
			results = append(results, ObjectStatus{Name: "ZBAPI_SAPFEVER_MCP_RFC", Kind: "function module", Action: "updated in place and activated"})
			return nil
		}
	}

	log("Creating function module ZBAPI_SAPFEVER_MCP_RFC ...")
	status, location, body, err := client.Create(groupURI+"/fmodules", "application/vnd.sap.adt.functions.fmodules.v2+xml",
		[]byte(funcModuleCreateXML("ZBAPI_SAPFEVER_MCP_RFC", "SAPfever MCP RFC entry point", "ZMCP", groupURI)))
	if err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: create failed: %w", err)
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: create returned HTTP %d: %s", status, string(body))
	}
	modURI := location
	if modURI == "" {
		modURI = fmURI
	}
	csrfToken, lockHandle, err := client.Lock(modURI)
	if err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: lock failed: %w", err)
	}
	if err := client.PutSource(modURI+"/source/main", csrfToken, lockHandle, "text/plain", []byte(modernSource)); err != nil {
		_ = client.Unlock(modURI, csrfToken, lockHandle)
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: source PUT failed: %w", err)
	}
	if err := client.Unlock(modURI, csrfToken, lockHandle); err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: unlock failed: %w", err)
	}
	if err := client.Activate(adt.ObjectRef{URI: modURI, Name: "ZBAPI_SAPFEVER_MCP_RFC"}); err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: activation failed: %w", err)
	}
	_, active, _, err := client.GetStatus(modURI)
	if err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: post-activation verification failed: %w", err)
	}
	if !active {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: activation call succeeded but object is NOT reporting active on follow-up GET")
	}

	if err := setFMRemoteEnabled(client, log, modURI, groupURI); err != nil {
		return err
	}

	log("  ZBAPI_SAPFEVER_MCP_RFC created, activated, and confirmed RFC-remote-enabled.")
	results = append(results, ObjectStatus{Name: "ZBAPI_SAPFEVER_MCP_RFC", Kind: "function module", Action: "created and activated"})

	return nil
}

// ttypRowTypeRe extracts the row-type name a live table type's own GET
// representation references (<ttyp:typeName>...</ttyp:typeName>) -- table
// types have no source/main to diff (the research notes: the whole
// definition is one structured create-time XML doc, no separate content
// endpoint), so this is the one thing worth comparing to decide whether an
// existing table type still matches what install would deploy: its row
// type. If someone hand-edited it to reference a different structure, this
// catches it; a real byte-for-byte diff of the full GET response would be
// far too noisy (createdAt/changedBy/links/etc. differ from the create
// payload even when the definition itself hasn't changed).
var ttypRowTypeRe = regexp.MustCompile(`<ttyp:typeName>([^<]+)</ttyp:typeName>`)

func createTableType(name, description, pkg, rowType string, client *adt.Client, log Logf,
	force bool, results *[]ObjectStatus) error {
	uri := "/sap/bc/adt/ddic/tabletypes/" + strings.ToLower(name)

	if !force {
		exists, _, body, err := client.GetStatus(uri)
		if err != nil {
			return err
		}
		if exists {
			m := ttypRowTypeRe.FindStringSubmatch(string(body))
			if len(m) == 2 && strings.EqualFold(strings.TrimSpace(m[1]), rowType) {
				log("  %s already exists and references the expected row type (%s) -- skipping.", name, rowType)
				*results = append(*results, ObjectStatus{Name: name, Kind: "DDIC table type", Action: "already up to date (skipped)"})
				return nil
			}
			// In place, never delete: lock, PUT the definition,
			// unlock, activate, verify the row type.
			log("  %s exists but does not reference the expected row type (%s) -- updating it in place.", name, rowType)
			if err := fixTableTypeRowType(client, log, name, uri, description, rowType); err != nil {
				return fmt.Errorf("%s: in-place update failed: %w. The table type was not deleted. Install stopped", name, err)
			}
			*results = append(*results, ObjectStatus{Name: name, Kind: "DDIC table type", Action: "updated in place and activated"})
			return nil
		}
	}

	log("Creating table type %s ...", name)
	status, _, body, err := client.Create("/sap/bc/adt/ddic/tabletypes", "application/vnd.sap.adt.tabletype.v1+xml",
		[]byte(tableTypeCreateXML(name, description, pkg, rowType)))
	if err != nil {
		return fmt.Errorf("%s: create failed: %w", name, err)
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("%s: create returned HTTP %d: %s", name, status, string(body))
	}
	if err := client.Activate(adt.ObjectRef{URI: uri, Name: name}); err != nil {
		return fmt.Errorf("%s: activation failed: %w", name, err)
	}

	// CRITICAL, real-incident-confirmed step (2026-09-04): a table type's
	// single-shot create->activate cycle can silently corrupt its OWN
	// row-type reference -- activation succeeds and the object reports
	// "active", but its rowType silently degrades from the requested
	// dictionaryType/<rowType> reference to a generic
	// predefinedAbapType/CHAR(1). Confirmed live, twice, on
	// ZTT_ZMCP_PARAMS and ZTT_ZMCP_DATA_EXCHANGE during a real --force
	// run -- this broke production (ZCL_SAPFEVER_MCP_UTIL/
	// ZBAPI_SAPFEVER_MCP_RFC failed to compile against the corrupted
	// table type: "The type ... is not a structure"). The fix, confirmed
	// live: an explicit lock->PUT (same definition)->unlock->re-activate
	// cycle reliably preserves the reference where create->activate alone
	// does not. Always run this, then verify the row-type reference
	// itself (not just "active" status) before trusting the object --
	// this is the same "never trust a creation/activation call's own
	// status" discipline spec the spec already established, just extended
	// to cover a second, previously-undiscovered failure mode for this
	// specific object type.
	if err := fixTableTypeRowType(client, log, name, uri, description, rowType); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	log("  %s created and activated.", name)
	*results = append(*results, ObjectStatus{Name: name, Kind: "DDIC table type", Action: "created and activated"})
	return nil
}

// fixTableTypeRowType applies the confirmed-necessary lock->PUT->unlock->
// re-activate cycle (see createTableType's doc comment) and verifies the
// row-type reference actually stuck afterward.
func fixTableTypeRowType(client *adt.Client, log Logf, name, uri, description, rowType string) error {
	csrfToken, lockHandle, err := client.Lock(uri)
	if err != nil {
		return fmt.Errorf("lock for row-type fix failed: %w", err)
	}
	if err := client.PutSource(uri, csrfToken, lockHandle, "application/vnd.sap.adt.tabletype.v1+xml", []byte(tableTypePutXML(name, description, rowType))); err != nil {
		_ = client.Unlock(uri, csrfToken, lockHandle)
		return fmt.Errorf("row-type fix PUT failed: %w", err)
	}
	if err := client.Unlock(uri, csrfToken, lockHandle); err != nil {
		return fmt.Errorf("unlock after row-type fix failed: %w", err)
	}
	if err := client.Activate(adt.ObjectRef{URI: uri, Name: name}); err != nil {
		return fmt.Errorf("re-activation after row-type fix failed: %w", err)
	}
	_, active, body, err := client.GetStatus(uri)
	if err != nil {
		return fmt.Errorf("post-fix verification failed: %w", err)
	}
	if !active {
		return fmt.Errorf("row-type fix's re-activation succeeded but object is NOT reporting active on follow-up GET")
	}
	m := ttypRowTypeRe.FindStringSubmatch(string(body))
	if len(m) != 2 || !strings.EqualFold(strings.TrimSpace(m[1]), rowType) {
		return fmt.Errorf("row-type fix did not take effect -- object still does not reference %s (this MUST be fixed before the table type is usable)", rowType)
	}
	log("  %s row-type reference confirmed correct after fix cycle.", name)
	return nil
}

// tableTypePutXML is the edit-path body for fixTableTypeRowType --
// deliberately omits adtcore:packageRef (an edit cannot change package;
// live-confirmed this is unnecessary and safe to omit on PUT, unlike the
// create-time payload which needs it).
func tableTypePutXML(name, description, rowType string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<ttyp:tableType xmlns:ttyp="http://www.sap.com/dictionary/tabletype" xmlns:adtcore="http://www.sap.com/adt/core"
    adtcore:type="TTYP/DA" adtcore:name="%s"
    adtcore:description="%s" adtcore:language="EN" adtcore:masterLanguage="EN">
  <ttyp:rowType>
    <ttyp:typeKind>dictionaryType</ttyp:typeKind>
    <ttyp:typeName>%s</ttyp:typeName>
    <ttyp:builtInType><ttyp:dataType>STRU</ttyp:dataType><ttyp:length>000000</ttyp:length><ttyp:decimals>000000</ttyp:decimals></ttyp:builtInType>
    <ttyp:rangeType/>
  </ttyp:rowType>
  <ttyp:accessType>standard</ttyp:accessType>
  <ttyp:primaryKey ttyp:isVisible="true" ttyp:isEditable="true">
    <ttyp:definition>standard</ttyp:definition>
    <ttyp:kind>nonUnique</ttyp:kind>
    <ttyp:components ttyp:isVisible="false"/>
    <ttyp:alias/>
  </ttyp:primaryKey>
  <ttyp:secondaryKeys ttyp:isVisible="true" ttyp:isEditable="true">
    <ttyp:allowed>notSpecified</ttyp:allowed>
  </ttyp:secondaryKeys>
</ttyp:tableType>`, name, description, rowType)
}

// deleteRFCObjects deletes every object in the RFC recipe, in REVERSE
// dependency order -- the
// only proven-safe reconciliation path per install-command-spec.md the spec:
// "delete-in-reverse-dependency-order then rebuild-in-forward-order...
// never attempt in-place edits across a dependency chain". Each delete is
// idempotent (LockAndDelete no-ops if the object doesn't exist), so this
// is safe to run even after a prior partial install/delete.
func deleteRFCObjects(client *adt.Client, log Logf) error {
	// {uri, display name} pairs, function module first (deepest dependent)
	// down to the two base structures (no dependents) last.
	objects := []struct{ uri, name string }{
		{"/sap/bc/adt/functions/groups/zmcp/fmodules/zbapi_sapfever_mcp_rfc", "ZBAPI_SAPFEVER_MCP_RFC"},
		{"/sap/bc/adt/functions/groups/zmcp", "ZMCP"},
		{"/sap/bc/adt/oo/classes/zcl_sapfever_mcp_util", "ZCL_SAPFEVER_MCP_UTIL"},
		{"/sap/bc/adt/ddic/tables/zmcp_paging", "ZMCP_PAGING"},
		{"/sap/bc/adt/ddic/tabletypes/ztt_zmcp_data_exchange", "ZTT_ZMCP_DATA_EXCHANGE"},
		{"/sap/bc/adt/ddic/tabletypes/ztt_zmcp_params", "ZTT_ZMCP_PARAMS"},
		{"/sap/bc/adt/ddic/structures/zmcp_data_exchange", "ZMCP_DATA_EXCHANGE"},
		{"/sap/bc/adt/ddic/structures/zmcp_param", "ZMCP_PARAM"},
	}
	for _, obj := range objects {
		log("  deleting %s (if it exists) ...", obj.name)
		if err := client.LockAndDelete(obj.uri); err != nil {
			return fmt.Errorf("failed to delete %s: %w", obj.name, err)
		}
	}
	return nil
}

// ensureFMRemoteEnabled checks an existing module after an in-place update and
// sets processingType="rfc" only when it is missing.
func ensureFMRemoteEnabled(client *adt.Client, log Logf, modURI, groupURI string) error {
	_, active, body, err := client.GetStatus(modURI)
	if err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: status check after the in-place update failed: %w", err)
	}
	if active && strings.Contains(string(body), `processingType="rfc"`) {
		return nil
	}
	return setFMRemoteEnabled(client, log, modURI, groupURI)
}

// setFMRemoteEnabled PUTs the module metadata with processingType="rfc" under a
// fresh lock, re-activates and verifies it.
func setFMRemoteEnabled(client *adt.Client, log Logf, modURI, groupURI string) error {
	// CRITICAL, real-incident-confirmed step: the creation payload's
	// `fmodule:processingType="rfc"` attribute is NOT honored by this
	// server -- the module comes back as processingType="normal"
	// (non-remote-callable) despite being requested as "rfc" (flagged as
	// a "minor, non-blocking observation" in the original research,
	// the research notes -- it was NOT minor: a live reconcile-triggered
	// recreation on 2026-09-04 silently broke the real production entry
	// point this way, "RFC_ABAP_RUNTIME_FAILURE, CALL_FUNCTION_NOT_REMOTE"
	// on every subsequent RFC call, until fixed by this exact PUT). The
	// fix: PUT the module's own metadata URI (NOT source/main) with
	// processingType="rfc" under a fresh lock, then re-activate. Live-
	// confirmed this actually takes effect (verified via a real RFC call
	// through my_tool) where the create-time attribute did not.
	log("  Setting ZBAPI_SAPFEVER_MCP_RFC as RFC-remote-enabled (processingType) ...")
	metaCSRFToken, metaLockHandle, err := client.Lock(modURI)
	if err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: lock for processingType fix failed: %w", err)
	}
	metaXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<fmodule:abapFunctionModule xmlns:fmodule="http://www.sap.com/adt/functions/fmodules" xmlns:adtcore="http://www.sap.com/adt/core"
  adtcore:name="ZBAPI_SAPFEVER_MCP_RFC" adtcore:type="FUGR/FF" adtcore:description="SAPfever MCP RFC entry point" fmodule:processingType="rfc">
  <adtcore:containerRef adtcore:uri="%s" adtcore:type="FUGR/F" adtcore:name="ZMCP"/>
</fmodule:abapFunctionModule>`, groupURI)
	if err := client.PutSource(modURI, metaCSRFToken, metaLockHandle, "application/vnd.sap.adt.functions.fmodules.v2+xml", []byte(metaXML)); err != nil {
		_ = client.Unlock(modURI, metaCSRFToken, metaLockHandle)
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: processingType PUT failed: %w", err)
	}
	if err := client.Unlock(modURI, metaCSRFToken, metaLockHandle); err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: unlock after processingType fix failed: %w", err)
	}
	if err := client.Activate(adt.ObjectRef{URI: modURI, Name: "ZBAPI_SAPFEVER_MCP_RFC"}); err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: re-activation after processingType fix failed: %w", err)
	}
	_, metaActive, metaBody, err := client.GetStatus(modURI)
	if err != nil {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: post-processingType-fix verification failed: %w", err)
	}
	if !metaActive || !strings.Contains(string(metaBody), `processingType="rfc"`) {
		return fmt.Errorf("ZBAPI_SAPFEVER_MCP_RFC: processingType fix did not take effect -- module is still not confirmed RFC-remote-enabled (this MUST be fixed before the module is usable over RFC)")
	}

	return nil
}

// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"fmt"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/adt"
	"github.com/sapfever/sapf-cli-mcp/internal/backend/common"
	httpbackend "github.com/sapfever/sapf-cli-mcp/internal/backend/http"
)

// HTTPObject is one object of the HTTP install. The install object list is
// plain data (HTTPObjects): to add, remove or reorder an object, edit that one
// slice. The order is the install order; --force deletes in reverse order.
type HTTPObject struct {
	Kind string
	Name string
	// URI is the object's ADT URI, used for the --force delete pass.
	URI string
	// Shared marks an object other transports also use (the RFC chain's
	// ZMCP_PARAM and ZTT_ZMCP_PARAMS). A shared object is reconciled by content
	// like any other, but --force never deletes it.
	Shared bool
	// Install creates or reconciles the object.
	Install func(c *adt.Client, pkg string, force bool, log Logf, results *[]ObjectStatus) error
}

func sourceObject(kind, name, description, createPath, contentType string, createXML func(name, description, pkg string) string, source func() string) HTTPObject {
	return HTTPObject{
		Kind: kind, Name: name, URI: createPath + "/" + strings.ToLower(name),
		Install: func(c *adt.Client, pkg string, force bool, log Logf, results *[]ObjectStatus) error {
			return reconcileSourceObject(c, log, results, force, kind, name, createPath, contentType,
				createXML(name, description, pkg), source())
		},
	}
}

func interfaceCreateXML(name, description, pkg string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<intf:abapInterface xmlns:intf="http://www.sap.com/adt/oo/interfaces" xmlns:adtcore="http://www.sap.com/adt/core"
    adtcore:type="INTF/OI" adtcore:name="%s" adtcore:description="%s" adtcore:language="EN" adtcore:masterLanguage="EN">
  <adtcore:packageRef adtcore:name="%s"/>
</intf:abapInterface>`, name, description, pkg)
}

// toolInterfaceObject is ZIF_SAPFEVER_TOOL. It is shared: the RFC install
// deploys it too (a class tool runs over either transport), so --force never
// deletes it and the RFC chain always reconciles it by content.
func toolInterfaceObject() HTTPObject {
	o := sourceObject("interface", "ZIF_SAPFEVER_TOOL", "SAPFEVER tool contract",
		"/sap/bc/adt/oo/interfaces", "application/vnd.sap.adt.oo.interfaces.v5+xml",
		interfaceCreateXML, func() string { return common.ToolInterfaceSource })
	o.Shared = true
	return o
}

// HTTPObjects is the install list of `install --transport http`, in order:
// the DDIC objects the tool interface uses, the interface, the shared runner
// and the ICF handler. The SICF node and the handshake proof follow (the
// command, not this list).
//
// The two DDIC objects (ZMCP_PARAM, ZTT_ZMCP_PARAMS) are shared with the RFC
// install because the tool interface uses them. Edit this list to change the set.
func HTTPObjects() []HTTPObject {
	return []HTTPObject{
		{
			Kind: "DDIC structure", Name: "ZMCP_PARAM", URI: "/sap/bc/adt/ddic/structures/zmcp_param", Shared: true,
			Install: func(c *adt.Client, pkg string, force bool, log Logf, results *[]ObjectStatus) error {
				return reconcileSourceObject(c, log, results, force, "DDIC structure", "ZMCP_PARAM",
					"/sap/bc/adt/ddic/structures", "application/vnd.sap.adt.structures.v2+xml",
					structureCreateXML("ZMCP_PARAM", "ZMCP_PARAM", pkg), common.ZMCPParamDDL)
			},
		},
		{
			Kind: "DDIC table type", Name: "ZTT_ZMCP_PARAMS", URI: "/sap/bc/adt/ddic/tabletypes/ztt_zmcp_params", Shared: true,
			Install: func(c *adt.Client, pkg string, force bool, log Logf, results *[]ObjectStatus) error {
				return createTableType("ZTT_ZMCP_PARAMS", "Table of ZMCP_PARAM", pkg, "ZMCP_PARAM", c, log, force, results)
			},
		},
		toolInterfaceObject(),
		sourceObject("global class", "ZCL_SAPFEVER_TOOL_RUNNER", "SAPFEVER tool runner",
			"/sap/bc/adt/oo/classes", "application/vnd.sap.adt.oo.classes.v2+xml",
			classCreateXML, func() string { return httpbackend.ToolRunnerSource }),
		sourceObject("global class", "ZCL_SAPFEVER_MCP_HTTP", "SAPFEVER HTTP backend handler",
			"/sap/bc/adt/oo/classes", "application/vnd.sap.adt.oo.classes.v2+xml",
			classCreateXML, func() string { return httpbackend.OnPremHandlerSource }),
	}
}

// InstallHTTP deploys the HTTP backend objects over ADT: additive (nothing of
// the RFC chain is changed or deleted), idempotent (a re-run is a no-op) and
// content-reconciled: a differing object is updated in place, never deleted
// . With force every non-shared object is deleted first, in
// reverse order, and recreated.
func InstallHTTP(client *adt.Client, pkg string, force bool, log Logf) ([]ObjectStatus, error) {
	return installHTTPObjects(client, HTTPObjects(), pkg, force, log)
}

func installHTTPObjects(client *adt.Client, objects []HTTPObject, pkg string, force bool, log Logf) ([]ObjectStatus, error) {
	var results []ObjectStatus
	if force {
		log("--force set: deleting the HTTP backend objects first, in reverse order (objects shared with the RFC chain are kept) ...")
		for i := len(objects) - 1; i >= 0; i-- {
			o := objects[i]
			if o.Shared {
				log("  keeping %s (shared with the RFC chain).", o.Name)
				continue
			}
			log("  deleting %s (if it exists) ...", o.Name)
			if err := client.LockAndDelete(o.URI); err != nil {
				return results, fmt.Errorf("--force delete pass: failed to delete %s: %w", o.Name, err)
			}
		}
	}
	for _, o := range objects {
		if err := o.Install(client, pkg, force && !o.Shared, log, &results); err != nil {
			return results, err
		}
	}
	return results, nil
}

// SICFSteps is printed when the SICF node is missing or cannot be proven. It
// follows backend/http/onprem-private/README.md, in the same order, security settings
// included.
const SICFSteps = `The ICF service node must be created by hand in SICF (the installer does not create it).
Verified layout (SAP_BASIS 754):

 1. Transaction SICF, Execute.
 2. Go to the node default_host > sap (the "sap" node directly under default_host).
 3. Right-click it, New Sub-Element. Name ZSAPFEVER_MCP (the limit is 15 characters).
    Type: Independent Service. Description: "SAPFEVER HTTP backend".
    The service URL is then <base_url>/sap/zsapfever_mcp.
 4. Handler List tab: ZCL_SAPFEVER_MCP_HTTP.
 5. Service Data tab, Security Requirement: SSL (the node then rejects plain HTTP, so
    Basic credentials never travel in clear text).
 6. Logon Data tab: Required with Logon Procedure. Keep ONLY Basic Authentication in the
    procedure list (remove the SAP logon ticket and SPNEGO entries SICF adds by default).
    Do not store a user. Leave SAML, client certificate and client fields empty.
 7. Service Data tab, SAP Authorization: optional, leave it empty by default. To limit who
    can call the service, enter a value (for example ZSAPFMCP) and give the intended users
    a role with S_ICF (ICF_FIELD = SERVICE, ICF_VALUE = ZSAPFMCP). Recommended for
    production systems.
 8. Save. On a customer system use a transportable package ($TMP nodes cannot be
    transported). Right-click the node, Activate Service.
 9. Check: 200 for an authorised user, 401 without credentials, 403 for a user without the
    S_ICF role (only when a SAP Authorization value is set). Run this command again: it
    proves the service with a handshake.

An ICF node is cross-client: every client of the system can reach it. Without a SAP
Authorization value, any user who can log on to a client can call the service (each call runs
with that user's own authorizations); with a value, only users who have the S_ICF role can.
Deactivate the node when it is not in use. You may create it under default_host > sap >
bc > http > sap instead (then the URL is <base_url>/sap/bc/http/sap/zsapfever_mcp). Create it in
one place only.`

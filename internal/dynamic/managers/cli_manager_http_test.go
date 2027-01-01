// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// CreateHTTPSAPManager returns the handshake failure as the typed error, and
// CreateTool / UpdateTool hand a typed authoring refusal up unwrapped (the
// first line the user sees is the pinned one).
func TestCLIManagerHTTPPassesTypedErrors(t *testing.T) {
	m := newHTTPMock(t, "public")
	cm := NewCLIManager(NewTemplateManager(nil), nil, nil, &CLIConfig{}).(*cliManager)
	sm, sess, info, err := cm.CreateHTTPSAPManager(m.cfg(), classauthor.Options{}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if info == nil || sess.GetSystemID() != "DEV" || sess.GetClient() != "801" || sess.GetUser() != "TESTER" {
		t.Fatalf("identity: %q %q %q", sess.GetSystemID(), sess.GetClient(), sess.GetUser())
	}

	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	cm = NewCLIManager(tm, rm, sm, &CLIConfig{}).(*cliManager)

	tpl := &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Name: "demo", Description: "d", Version: "1.0.0", SAPClass: "ZCL_SF_DEMO", SAPMethod: "EXECUTE"}
	ctx := &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}
	ds := &types.DeploymentSettings{AutoDeploy: true, ObjectType: "CLAS", ObjectName: "ZCL_SF_DEMO", DevClass: "$TMP"}

	_, err = cm.CreateTool(&types.ToolCreationRequest{Template: tpl, SourceCode: "CLASS zcl_sf_demo DEFINITION.\nENDCLASS.\n", DeploymentSettings: ds, ExecutionContext: ctx})
	he, ok := httpconn.AsError(err)
	if !ok || he.Code != httpconn.CodePublicManualDeploy {
		t.Fatalf("create: want PUBLIC_MANUAL_DEPLOY unwrapped, got %v", err)
	}
	if strings.HasPrefix(err.Error(), "ABAP deployment failed") {
		t.Errorf("create reworded the message: %s", err.Error())
	}

	src := "CLASS zcl_sf_demo DEFINITION.\nENDCLASS.\n"
	_, err = cm.UpdateTool(&types.ToolUpdateRequest{Name: "demo", SourceCode: &src, DeploymentSettings: ds, ExecutionContext: ctx})
	if he, ok := httpconn.AsError(err); !ok || he.Code != httpconn.CodePublicManualDeploy {
		t.Fatalf("update: want PUBLIC_MANUAL_DEPLOY unwrapped, got %v", err)
	}
}

func TestCreateHTTPSAPManagerHandshakeFailureIsTyped(t *testing.T) {
	cm := NewCLIManager(NewTemplateManager(nil), nil, nil, &CLIConfig{})
	cfg := httpconn.Config{Name: "X", BaseURL: "http://127.0.0.1:1", User: "u", Pass: "p", ClientVersion: "t"}
	_, _, _, err := cm.CreateHTTPSAPManager(cfg, classauthor.Options{}, false)
	if _, ok := httpconn.AsError(err); !ok {
		t.Fatalf("want a typed error, got %v", err)
	}
}

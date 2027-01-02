// SPDX-License-Identifier: Apache-2.0

package sapfmcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/mock"
)

// rpc drives Run in-process over pipes: it sends the requests, closes the
// input, waits for Run to return and gives back every stdout line.
func rpc(t *testing.T, args []string, requests ...string) (lines []string, code int) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan int, 1)
	go func() {
		done <- Run(args, inR, outW, io.Discard)
		outW.Close()
	}()
	go func() {
		for _, r := range requests {
			io.WriteString(inW, r+"\n")
		}
		inW.Close()
	}()
	sc := bufio.NewScanner(outR)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	select {
	case code = <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return")
	}
	return lines, code
}

const (
	initReq = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	readyNt = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	listReq = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	callReq = `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"sap_demo_query_table","arguments":{"table":"DEMO_CLIENTS","limit":"2"}}}`
)

func byID(t *testing.T, lines []string, id float64) map[string]interface{} {
	t.Helper()
	for _, l := range lines {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("stdout line is not JSON (stdout must carry JSON-RPC only): %q", l)
		}
		if m["id"] == id {
			return m
		}
	}
	t.Fatalf("no response with id %v in %d lines", id, len(lines))
	return nil
}

func isError(m map[string]interface{}) (bool, string) {
	res, _ := m["result"].(map[string]interface{})
	b, _ := res["isError"].(bool)
	text := ""
	if c, ok := res["content"].([]interface{}); ok && len(c) > 0 {
		text, _ = c[0].(map[string]interface{})["text"].(string)
	}
	return b, text
}

// The community build runs a tool with no policy in the way.
func TestMockCallsWork(t *testing.T) {
	lines, code := rpc(t, []string{"-mock"}, initReq, readyNt, listReq, callReq)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if e, text := isError(byID(t, lines, 3)); e || !strings.Contains(text, "Demo client 000") {
		t.Fatalf("call failed: %v %q", e, text)
	}
}

// D7: over MCP every bundled read tool returns the data of its fixture.
func TestMockServesEveryReadFixtureOverMCP(t *testing.T) {
	fx, err := mock.Fixtures()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fx {
		if f.Tool.Write || len(f.Cases) == 0 {
			continue
		}
		c := f.Cases[0]
		args := map[string]interface{}{}
		for k, v := range c.Match {
			args[k] = v
		}
		for _, p := range f.Tool.Parameters {
			if _, ok := args[p.Name]; p.Required && !ok {
				args[p.Name] = "x"
			}
		}
		reqArgs, _ := json.Marshal(args)
		call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"sap_` + f.Tool.Name + `","arguments":` + string(reqArgs) + `}}`
		lines, code := rpc(t, []string{"-mock"}, initReq, readyNt, call)
		if code != 0 {
			t.Fatalf("%s: exit %d", f.Tool.Name, code)
		}
		e, text := isError(byID(t, lines, 3))
		if e {
			t.Fatalf("%s: isError: %s", f.Tool.Name, text)
		}
		var got, want interface{}
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal([]byte(text), &env); err != nil || env.Data == nil {
			t.Fatalf("%s: unexpected result text %q", f.Tool.Name, text)
		}
		json.Unmarshal(env.Data, &got)
		json.Unmarshal(c.Result, &want)
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		if string(g) != string(w) {
			t.Errorf("%s: MCP result differs from the fixture:\n got %s\nwant %s", f.Tool.Name, g, w)
		}
	}
}

// The install topics are served as MCP resources, and the server instructions
// point at them.
func TestInstallTopicsAreMCPResources(t *testing.T) {
	list := `{"jsonrpc":"2.0","id":4,"method":"resources/list"}`
	read := `{"jsonrpc":"2.0","id":5,"method":"resources/read","params":{"uri":"sapf://docs/install-http-onprem"}}`
	lines, code := rpc(t, []string{"-mock"}, initReq, readyNt, list, read)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if init := byID(t, lines, 1); !strings.Contains(toJSON(init), "sapf://docs/install-rfc") {
		t.Error("server instructions do not point at the install topics")
	}
	if l := toJSON(byID(t, lines, 4)); !strings.Contains(l, "sapf://docs/install-rfc") || !strings.Contains(l, "sapf://docs/install-http-public") {
		t.Errorf("resources/list lacks the topics: %s", l)
	}
	if r := toJSON(byID(t, lines, 5)); !strings.Contains(r, "ZCL_SAPFEVER_MCP_HTTP") {
		t.Errorf("resources/read returned no topic text")
	}
}

func toJSON(v interface{}) string { b, _ := json.Marshal(v); return string(b) }

// A wrongly typed argument is refused with isError, not turned into text.
func TestWrongArgumentTypeIsRefused(t *testing.T) {
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"sap_demo_query_table","arguments":{"table":123}}}`
	lines, _ := rpc(t, []string{"-mock"}, initReq, readyNt, call)
	e, text := isError(byID(t, lines, 3))
	if !e || !strings.Contains(text, "invalid argument 'table'") {
		t.Fatalf("want isError naming the argument, got %v %q", e, text)
	}
	ok := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"sap_demo_query_table","arguments":{"table":"DEMO_CLIENTS","limit":2}}}`
	lines, _ = rpc(t, []string{"-mock"}, initReq, readyNt, ok)
	if e, text := isError(byID(t, lines, 4)); e {
		t.Fatalf("a number for a number parameter must work: %s", text)
	}
}

// -auto-deployment is gone: tools deployed to the connected system are always
// loaded, and the error for the old flag says so.
func TestAutoDeploymentFlagIsRemoved(t *testing.T) {
	var out bytes.Buffer
	_, err := parseFlags([]string{"-mock", "-auto-deployment"}, &out)
	if err == nil || !strings.Contains(err.Error(), "remove -auto-deployment") {
		t.Fatalf("err = %v", err)
	}
}

func toolNames(t *testing.T, args ...string) []string {
	t.Helper()
	lines, _ := rpc(t, args, initReq, readyNt, listReq)
	res, _ := byID(t, lines, 2)["result"].(map[string]interface{})
	var names []string
	for _, x := range res["tools"].([]interface{}) {
		names = append(names, x.(map[string]interface{})["name"].(string))
	}
	return names
}

var devTools = []string{"sap_create_tool", "sap_update_tool", "sap_create_resource", "sap_update_resource", "sap_manage_config"}

// By default the server only runs deployed tools: none of the five development
// tools is registered (in mock mode: the six demo tools).
func TestDefaultServerIsExecuteOnly(t *testing.T) {
	names := toolNames(t, "-mock")
	if len(names) != 6 {
		t.Errorf("want the 6 demo tools, got %v", names)
	}
	for _, n := range names {
		for _, d := range devTools {
			if n == d {
				t.Errorf("development tool %s is registered by default", n)
			}
		}
	}
}

// -builtin-tools adds the five development tools.
func TestBuiltinToolsFlagAddsFive(t *testing.T) {
	names := toolNames(t, "-mock", "-builtin-tools")
	if len(names) != 11 {
		t.Fatalf("want 11 tools, got %v", names)
	}
	for _, d := range devTools {
		found := false
		for _, n := range names {
			found = found || n == d
		}
		if !found {
			t.Errorf("missing %s", d)
		}
	}
}

func TestBuiltinToolsFlagParses(t *testing.T) {
	o, err := parseFlags([]string{"-mock"}, &bytes.Buffer{})
	if err != nil || o.builtinTools {
		t.Fatalf("absent must be false: %v %v", o, err)
	}
	o, err = parseFlags([]string{"-mock", "-builtin-tools"}, &bytes.Buffer{})
	if err != nil || !o.builtinTools {
		t.Fatalf("flag not accepted: %v %v", o, err)
	}
}

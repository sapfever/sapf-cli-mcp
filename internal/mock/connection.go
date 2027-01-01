// SPDX-License-Identifier: Apache-2.0

package mock

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/sapfever/sapf-cli-mcp/internal/sap"
)

// WriteRefusal is the answer to every write operation in mock mode.
const WriteRefusal = "mock: nothing was written (mock mode never changes a SAP system)"

// Connection is a sap.ConnectionInterface that answers from fixtures.
type Connection struct {
	*sap.MockSAPConnection
	byProgram map[string]*Fixture

	mu         sync.Mutex
	writeCalls int
}

// NewConnection builds a Connection over the bundled fixtures.
func NewConnection() (*Connection, error) {
	fx, err := Fixtures()
	if err != nil {
		return nil, err
	}
	c := &Connection{
		MockSAPConnection: sap.NewMockSAPConnection(SystemID),
		byProgram:         map[string]*Fixture{},
	}
	c.MockSAPConnection.SystemInfoResponse["system_id"] = "MCK"
	for i := range fx {
		c.byProgram[strings.ToUpper(fx[i].Tool.Program)] = &fx[i]
	}
	return c, nil
}

// WriteCalls is how many write operations were refused (a test hook: a mock
// never sends a write anywhere).
func (c *Connection) WriteCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeCalls
}

// Close ends the session (nothing to release).
func (c *Connection) Close() {}

// GetSystemID, GetClient and GetUser make Connection a managers.SessionConn.
func (c *Connection) GetSystemID() string { return SystemID }
func (c *Connection) GetClient() string   { return "001" }
func (c *Connection) GetUser() string     { return "MOCK" }

func asParams(params []sap.Parameter) map[string]string {
	m := make(map[string]string, len(params))
	for _, p := range params {
		m[p.Name] = p.Value
	}
	return m
}

// ExecuteABAPProgramSubroutine answers a tool call from the fixture of the
// program.
func (c *Connection) ExecuteABAPProgramSubroutine(program, subroutine string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	fx, ok := c.byProgram[strings.ToUpper(program)]
	if !ok {
		return nil, nil, fmt.Errorf("no fixture for program %s (mock mode knows: %s)", program, strings.Join(c.programs(), ", "))
	}
	pm := asParams(params)
	if fx.Tool.Write {
		c.mu.Lock()
		c.writeCalls++
		c.mu.Unlock()
		return nil, nil, fmt.Errorf("%s", WriteRefusal)
	}
	cs, found := fx.find(pm)
	if !found {
		return nil, nil, fmt.Errorf("no fixture for %s with these parameters: %s\nThe mock only answers the bundled synthetic examples (see the README quickstart). Use a real system for anything else", fx.Tool.Name, describe(pm))
	}
	result := cs.Result
	if mr, ok := lookup(pm, "limit"); ok {
		result = limitRows(result, mr)
	}
	msgs := []sap.ZBAPIMessage{}
	for _, m := range cs.Messages {
		msgs = append(msgs, sap.ZBAPIMessage{Type: m.Type, Message: m.Text})
	}
	resp := &sap.ZBAPIResponse{
		Decompressed: string(result),
		Structured: &sap.ZBAPIStructuredResponse{
			Status:  "success",
			Data:    result,
			RawData: map[string]string{},
			DebugInfo: sap.ZBAPIDebugInfo{
				CommandCalled:  program + "." + subroutine,
				ProcessingTime: "0.000",
			},
		},
		Messages:       msgs,
		OriginalSize:   len(result),
		ProcessingTime: "0.000",
	}
	return resp, msgs, nil
}

func (c *Connection) programs() []string {
	var out []string
	for p := range c.byProgram {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func describe(pm map[string]string) string {
	var keys []string
	for k := range pm {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		v := pm[k]
		if len(v) > 40 {
			v = v[:40] + "..."
		}
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, ", ")
}

func limitRows(raw json.RawMessage, n string) json.RawMessage {
	max, err := strconv.Atoi(strings.TrimSpace(n))
	if err != nil || max < 0 {
		return raw
	}
	var rows []json.RawMessage
	if json.Unmarshal(raw, &rows) != nil || len(rows) <= max {
		return raw
	}
	out, err := json.Marshal(rows[:max])
	if err != nil {
		return raw
	}
	return out
}

// ExecuteABAPClassMethod refuses writes and delegates everything else to the
// generic mock.
func (c *Connection) ExecuteABAPClassMethod(class, method string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	switch strings.ToUpper(method) {
	case "INTERNAL_CREATE_PROGRAM", "INTERNAL_UPDATE_PROGRAM":
		c.mu.Lock()
		c.writeCalls++
		c.mu.Unlock()
		return nil, nil, fmt.Errorf("%s", WriteRefusal)
	}
	return c.MockSAPConnection.ExecuteABAPClassMethod(class, method, params, debug)
}

// ExecuteCommand answers the infrastructure check with a fixed, healthy mock
// system and delegates every other command to the generic mock.
func (c *Connection) ExecuteCommand(command string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, error) {
	if command != "VALIDATE_SAP_DEPLOYMENT" {
		return c.MockSAPConnection.ExecuteCommand(command, params, debug)
	}
	data := sap.ValidationData{
		Status: "success",
		Data: sap.ValidationDataPayload{
			OverallStatus: "success",
			SystemInfo: sap.SystemInfo{
				SystemID: "MCK", Client: "001", ABAPRelease: "mock", Hostname: "mock.invalid",
				Database: "mock", CurrentUser: "MOCK", Language: "EN", Timezone: "UTC",
				CurrentDate: "20250101", CurrentTime: "120000", ValidationTimestamp: "2025-01-01T12:00:00Z",
			},
			Constraints: sap.SystemConstraints{
				MaxInputKB: 1024, MaxOutputKB: 2048, PagingInputThreshold: 50000,
				PagingOutputThreshold: 100000, PagingTTLMinutes: 60, MaxParallelCalls: 5,
			},
		},
	}
	raw, _ := json.Marshal(data)
	return &sap.ZBAPIResponse{
		Decompressed: string(raw),
		Structured: &sap.ZBAPIStructuredResponse{
			Status: "success",
			Data:   raw,
			RawData: map[string]string{
				"UTIL_VALIDATE_PROGRAM_STATUS": "success",
				"UTIL_CREATE_PROGRAM_STATUS":   "success",
				"UTIL_UPDATE_PROGRAM_STATUS":   "success",
			},
			DebugInfo: sap.ZBAPIDebugInfo{CommandCalled: command, ProcessingTime: "0.000"},
		},
	}, nil
}

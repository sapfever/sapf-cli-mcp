// SPDX-License-Identifier: Apache-2.0

package classauthor

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// System is an HTTP system: the HTTP connection (handshake, execute) plus the
// ADT class author. It implements sap.ConnectionInterface through the embedded
// connection and sap.ClassAuthor itself, so sapManager sees one object.
type System struct {
	*httpconn.Conn
	author *Author
}

var (
	_ sap.ConnectionInterface = (*System)(nil)
	_ sap.ClassAuthor         = (*System)(nil)
)

// NewSystem wraps conn with a class author using the same credentials.
func NewSystem(conn *httpconn.Conn, opts Options) (*System, error) {
	a, err := NewAuthor(conn, opts)
	if err != nil {
		return nil, err
	}
	return &System{Conn: conn, author: a}, nil
}

// Author returns the underlying author (for callers that want the typed Result).
func (s *System) Author() *Author { return s.author }

// CreateClass implements sap.ClassAuthor.
func (s *System) CreateClass(name, source string, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	res, err := s.author.Create(name, source)
	if err != nil {
		return nil, nil, err
	}
	return toResponse(res)
}

// UpdateClass implements sap.ClassAuthor.
func (s *System) UpdateClass(name, source string, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	res, err := s.author.Update(name, source)
	if err != nil {
		return nil, nil, err
	}
	return toResponse(res)
}

// ValidateClass implements sap.ClassAuthor.
func (s *System) ValidateClass(name, source string, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	res, err := s.author.Validate(name, source)
	if err != nil {
		return nil, nil, err
	}
	return toResponse(res)
}

// toResponse renders a Result in the shape the RFC path returns: findings
// become E/W/I messages (the line is in Row and in the text), and the status
// is "error" when any finding is an error, so the managers' existing parsing
// of deployment and validation results applies unchanged.
func toResponse(r *Result) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	status := "success"
	if HasErrors(r.Findings) {
		status = "error"
	}
	var msgs []sap.ZBAPIMessage
	switch r.Action {
	case "created":
		msgs = append(msgs, sap.ZBAPIMessage{Type: "S", Message: fmt.Sprintf("class %s created and activated in package %s", r.Name, r.Package)})
	case "updated":
		msgs = append(msgs, sap.ZBAPIMessage{Type: "S", Message: fmt.Sprintf("class %s updated and activated", r.Name)})
	case "unchanged":
		msgs = append(msgs, sap.ZBAPIMessage{Type: "S", Message: fmt.Sprintf("class %s is already up to date; nothing was written", r.Name)})
	}
	for _, f := range r.Findings {
		text := f.Text
		if f.Line > 0 {
			text = fmt.Sprintf("line %d: %s", f.Line, f.Text)
		}
		msgs = append(msgs, sap.ZBAPIMessage{Type: f.Severity, Message: text, Row: f.Line})
	}
	if r.ScratchLeftover != "" {
		msgs = append(msgs, sap.ZBAPIMessage{Type: "W", Message: fmt.Sprintf("the scratch class %s could not be deleted; delete it in ADT", r.ScratchLeftover)})
	}
	data, _ := json.Marshal(map[string]interface{}{
		"status": status, "class": r.Name, "action": r.Action, "package": r.Package, "active": r.Active,
	})
	return &sap.ZBAPIResponse{
		Structured: &sap.ZBAPIStructuredResponse{
			Status:    status,
			Data:      data,
			RawData:   map[string]string{},
			DebugInfo: sap.ZBAPIDebugInfo{CommandCalled: strings.ToUpper(r.Action) + " " + r.Name},
		},
		Messages: msgs,
	}, msgs, nil
}

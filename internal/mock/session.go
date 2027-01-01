// SPDX-License-Identifier: Apache-2.0

package mock

import (
	"fmt"
	"os"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// Session is one mock run: the fixture connection plus a private, throw-away
// records folder holding one tool record per fixture. SAPFEVER_DIR points at
// that folder while the session is open, so nothing under the user's home
// folder is read or written.
type Session struct {
	Conn *Connection
	Dir  string

	hadEnv  bool
	prevEnv string
}

// NewSession creates the session. Close it when the run ends.
func NewSession() (*Session, error) {
	conn, err := NewConnection()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "sapf-mock-*")
	if err != nil {
		return nil, fmt.Errorf("mock: cannot create a temporary folder: %w", err)
	}
	s := &Session{Conn: conn, Dir: dir}
	s.prevEnv, s.hadEnv = os.LookupEnv("SAPFEVER_DIR")
	if err := os.Setenv("SAPFEVER_DIR", dir); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := s.seed(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// seed writes one tool record per fixture through the runtime manager, so the
// rest of the program sees ordinary tools.
func (s *Session) seed() error {
	fx, err := Fixtures()
	if err != nil {
		return err
	}
	tm := managers.NewTemplateManager(nil)
	rm := managers.NewRuntimeManager(tm, s.Dir, nil)
	for _, f := range fx {
		tpl := &types.DynamicToolTemplate{
			Type:           types.ConfigTypeTool,
			Name:           f.Tool.Name,
			Description:    f.Tool.Description,
			Version:        f.Tool.Version,
			Author:         "sapf-cli mock",
			SAPProgram:     f.Tool.Program,
			SAPSubroutine:  "EXECUTE",
			Category:       f.Tool.Category,
			Tags:           []string{"mock"},
			AutoDeployment: false,
		}
		for _, p := range f.Tool.Parameters {
			tpl.Parameters = append(tpl.Parameters, types.DynamicParameter{
				Name: p.Name, Type: p.Type, Required: p.Required, Description: p.Description,
			})
		}
		rt := &types.DynamicToolRuntime{
			Template: tpl,
			Enabled:  true,
			DeploymentStatus: map[string]types.SystemDeploymentStatus{
				SystemID: {SystemID: SystemID, User: "MOCK", Status: "DEPLOYED", Version: f.Tool.Version, ProgramName: f.Tool.Program, DeployedBy: "mock"},
			},
		}
		if err := rm.SaveToolRuntime(rt); err != nil {
			return fmt.Errorf("mock: cannot write the record of %s: %w", f.Tool.Name, err)
		}
	}
	return nil
}

// Close removes the temporary folder and restores SAPFEVER_DIR.
func (s *Session) Close() {
	if s == nil {
		return
	}
	if s.hadEnv {
		os.Setenv("SAPFEVER_DIR", s.prevEnv)
	} else {
		os.Unsetenv("SAPFEVER_DIR")
	}
	if s.Dir != "" {
		os.RemoveAll(s.Dir)
		s.Dir = ""
	}
}

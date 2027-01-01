// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sapfever/sapf-cli-mcp/internal/sapfeverdir"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// Record types. Tools and resources live in one directory (~/.sapfever/<name>.json)
// and are told apart by the template's type field, so they share one name space
// .
const (
	RecordTypeTool     = "tool"
	RecordTypeResource = "resource"
)

// RecordClaim is what a create or import is about to write.
type RecordClaim struct {
	Type       string // RecordTypeTool or RecordTypeResource
	Name       string // record name (file name without .json)
	Kind       string // ToolKindProgram or ToolKindClass
	Class      string // the class, for a class record
	SystemType string // "onprem", "public" or empty
}

// storedRecord is the part of a local record the clash checks read.
type storedRecord struct {
	Name, Type, Kind, Class, SystemType string
}

// RecordKindLabel names a stored record for TOOL_NAME_CLASH:
// "program (RFC)", "class (on-prem HTTP)" or "class (Public Edition)".
func RecordKindLabel(kind, systemType string) string {
	if kind != ToolKindClass {
		return "program (RFC)"
	}
	if systemType == httpconn.SystemPublic {
		return "class (Public Edition)"
	}
	return "class (on-prem HTTP)"
}

// RecordProblem reports a record field with a value this release does not
// know: type must be empty, "tool" or "resource"; system_type
// must be empty, "onprem" or "public".
func RecordProblem(typ, systemType string) (field, value string, bad bool) {
	switch typ {
	case "", RecordTypeTool, RecordTypeResource:
	default:
		return "type", typ, true
	}
	switch systemType {
	case "", httpconn.SystemOnPrem, httpconn.SystemPublic:
	default:
		return "system_type", systemType, true
	}
	return "", "", false
}

// recordWarnings is where skip warnings go (stderr); tests replace it.
var recordWarnings io.Writer = os.Stderr

var warnedRecords sync.Map

// WarnSkippedRecord prints the pinned warning once per file per process:
// Warning: skipped ~/.sapfever/<FILE>: unknown <FIELD> '<VALUE>'.
func WarnSkippedRecord(file, field, value string) {
	base := filepath.Base(file)
	if _, seen := warnedRecords.LoadOrStore(base, true); seen {
		return
	}
	where := "~/.sapfever/"
	if sapfeverdir.Overridden() {
		where = filepath.Join(sapfeverdir.Display(), "") + string(filepath.Separator)
	}
	fmt.Fprintf(recordWarnings, "Warning: skipped %s%s: unknown %s '%s'.\n", where, base, field, value)
}

// skipUnknownRecord warns and reports true for a record that must be skipped.
func skipUnknownRecord(file, typ, systemType string) bool {
	if field, value, bad := RecordProblem(typ, systemType); bad {
		WarnSkippedRecord(file, field, value)
		return true
	}
	return false
}

// listRecords reads every record in the runtime manager's directory, tools and
// resources alike. A file that is not a record is skipped.
func listRecords(rm RuntimeManager) []storedRecord {
	if rm == nil {
		return nil
	}
	dir, err := rm.GetConfigDir()
	if err != nil {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	var out []storedRecord
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		// LoadToolRuntime only parses the file; tool and resource templates share
		// the fields read here (type, sap_class, sap_program, system_type).
		rt, lerr := rm.LoadToolRuntime(name)
		if lerr != nil || rt == nil || rt.Template == nil {
			continue
		}
		typ := string(rt.Template.Type)
		if skipUnknownRecord(f, typ, rt.Template.SystemType) {
			continue
		}
		switch typ {
		case "", RecordTypeTool:
			typ = RecordTypeTool // records without a type are old tools
		case RecordTypeResource:
		default:
			continue
		}
		out = append(out, storedRecord{
			Name:       name,
			Type:       typ,
			Kind:       ToolKindOf(rt.Template),
			Class:      strings.ToUpper(strings.TrimSpace(rt.Template.SAPClass)),
			SystemType: rt.Template.SystemType,
		})
	}
	return out
}

// CheckRecordClaim runs the local, machine-wide record checks of the documentation v3.7
// for a create or import, before any SAP or ADT request:
//
//  1. name check: the name is held by the other type (TOOL_NAME_CLASH,
//     cross-type text) or by the same type with another kind or system type
//     (TOOL_NAME_CLASH, same-type text);
//  2. class check (classes only): the class is registered by the other type
//     under another name (CLASS_NAME_CLASH). Classes compare in upper case.
//
// It returns nil or an *httpconn.Error with System and Public left for the
// caller. update does not call it (the class comes from the record).
func CheckRecordClaim(rm RuntimeManager, c RecordClaim) error {
	if c.Type == "" {
		c.Type = RecordTypeTool
	}
	recs := listRecords(rm)
	for _, r := range recs {
		if r.Name != c.Name {
			continue
		}
		sameType := r.Type == c.Type
		if sameType {
			typeDiffers := r.SystemType != "" && c.SystemType != "" && r.SystemType != c.SystemType
			if r.Kind == c.Kind && !typeDiffers {
				break // same name, same type, same kind: an update of the record
			}
		}
		e := &httpconn.Error{Code: httpconn.CodeToolNameClash}
		e.Tool, e.Object, e.ExistingKind = c.Name, c.Type, RecordKindLabel(r.Kind, r.SystemType)
		if !sameType {
			e.ExistingType = r.Type
		}
		e.NoDeleteHint = r.Kind == ToolKindClass && r.SystemType == httpconn.SystemPublic
		return e
	}
	if c.Kind != ToolKindClass || c.Class == "" {
		return nil
	}
	class := strings.ToUpper(strings.TrimSpace(c.Class))
	for _, r := range recs {
		if r.Type == c.Type || r.Kind != ToolKindClass || r.Class != class || r.Name == c.Name {
			continue
		}
		e := &httpconn.Error{Code: httpconn.CodeClassNameClash}
		e.Name, e.Object, e.ExistingType, e.Other = class, c.Type, r.Type, r.Name
		e.NoDeleteHint = r.SystemType == httpconn.SystemPublic
		return e
	}
	return nil
}

// ToolClaim builds the claim of a tool template.
func ToolClaim(name string, t *types.DynamicToolTemplate) RecordClaim {
	c := RecordClaim{Type: RecordTypeTool, Name: name, Kind: ToolKindOf(t)}
	if t != nil {
		c.Class, c.SystemType = t.SAPClass, t.SystemType
	}
	return c
}

// ResourceKindOf reports the kind of a resource template (same rule as tools).
func ResourceKindOf(t *types.DynamicResourceTemplate) string {
	if t != nil && t.SAPClass != "" && t.SAPProgram == "" {
		return ToolKindClass
	}
	return ToolKindProgram
}

// ResourceClaim builds the claim of a resource template.
func ResourceClaim(name string, t *types.DynamicResourceTemplate) RecordClaim {
	c := RecordClaim{Type: RecordTypeResource, Name: name, Kind: ResourceKindOf(t)}
	if t != nil {
		c.Class, c.SystemType = t.SAPClass, t.SystemType
	}
	return c
}

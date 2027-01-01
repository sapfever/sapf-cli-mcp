// SPDX-License-Identifier: Apache-2.0

package classauthor

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strconv"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// ParseActivation reads the body of an ADT activation answer, or of a syntax
// check run, into findings. Both shapes are real (captured on a test system,
// 2026-11-07):
//
//	activation: <chkl:messages><msg objDescr="..." type="E" line="1"
//	            href="/sap/bc/adt/oo/classes/x/source/main#start=9,4">
//	            <shortText><txt>text</txt></shortText></msg></chkl:messages>
//	check run:  <chkrun:checkMessage chkrun:type="E"
//	            chkrun:uri=".../source/main#start=9,4" chkrun:shortText="text"/>
//
// A clean activation answers 200 with an EMPTY body; an error also answers 200
// (the object just stays inactive), so the caller must read these messages and
// then the object status. The line attribute of an activation <msg> is a
// placeholder ("1"); the real position is the href fragment, which wins.
func ParseActivation(body []byte) []httpconn.Finding {
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '<' {
		return nil
	}
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false

	var (
		out    []httpconn.Finding
		cur    *httpconn.Finding
		txt    strings.Builder // text inside <txt> elements of the current msg
		raw    strings.Builder // all text inside the current msg
		inTxt  bool
		msgLvl int
	)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(t.Name.Local) {
			case "msg":
				if cur == nil {
					f := httpconn.Finding{Severity: severity(attr(t, "type"))}
					f.Line, f.Column = position(attr(t, "line"), attr(t, "href"))
					cur = &f
					txt.Reset()
					raw.Reset()
					msgLvl = 0
				}
				msgLvl++
			case "txt":
				if cur != nil {
					inTxt = true
					if txt.Len() > 0 {
						txt.WriteString(" ")
					}
				}
			case "checkmessage": // syntax check run: everything is in attributes
				f := httpconn.Finding{Severity: severity(attr(t, "type")), Text: strings.Join(strings.Fields(attr(t, "shortText")), " ")}
				f.Line, f.Column = position("", attr(t, "uri"))
				if f.Text != "" {
					out = append(out, f)
				}
			}
		case xml.CharData:
			if cur != nil {
				raw.Write(t)
				if inTxt {
					txt.Write(t)
				}
			}
		case xml.EndElement:
			switch strings.ToLower(t.Name.Local) {
			case "txt":
				inTxt = false
			case "msg":
				if cur == nil {
					continue
				}
				msgLvl--
				if msgLvl > 0 {
					continue
				}
				text := strings.TrimSpace(txt.String())
				if text == "" {
					text = strings.TrimSpace(raw.String())
				}
				cur.Text = strings.Join(strings.Fields(text), " ")
				if cur.Text != "" {
					out = append(out, *cur)
				}
				cur = nil
			}
		}
	}
	return out
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}

// severity maps an ADT message type to E, W or I.
func severity(t string) string {
	switch strings.ToUpper(strings.TrimSpace(t)) {
	case "E", "A", "X":
		return "E"
	case "W":
		return "W"
	}
	return "I"
}

var startRe = regexp.MustCompile(`start=(\d+)(?:,(\d+))?`)

// position takes the source line and column from the href fragment
// ("...#start=15,4"), which is the real position. The line attribute is only
// the fallback: in real activation answers it is a placeholder ("1").
func position(line, href string) (int, int) {
	if m := startRe.FindStringSubmatch(href); m != nil {
		l, _ := strconv.Atoi(m[1])
		c := 0
		if m[2] != "" {
			c, _ = strconv.Atoi(m[2])
		}
		return l, c
	}
	l, _ := strconv.Atoi(strings.TrimSpace(line))
	return l, 0
}

// HasErrors reports whether any finding is an error.
func HasErrors(fs []httpconn.Finding) bool {
	for _, f := range fs {
		if f.Severity == "E" {
			return true
		}
	}
	return false
}

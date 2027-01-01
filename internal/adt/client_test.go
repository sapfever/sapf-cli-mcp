// SPDX-License-Identifier: Apache-2.0

package adt

import (
	"net/url"
	"testing"
)

func TestBuildURL(t *testing.T) {
	cases := []struct {
		name  string
		cfg   Config
		path  string
		extra url.Values
		want  string
	}{
		{"plain root", Config{BaseURL: "https://h.example.com"}, "/sap/bc/adt/discovery", nil,
			"https://h.example.com/sap/bc/adt/discovery"},
		{"trailing slash", Config{BaseURL: "https://h.example.com/"}, "/sap/bc/adt/discovery", nil,
			"https://h.example.com/sap/bc/adt/discovery"},
		{"path without leading slash", Config{BaseURL: "https://h.example.com"}, "sap/bc/adt/discovery", nil,
			"https://h.example.com/sap/bc/adt/discovery"},
		// Regression: a base URL with the query string embedded.
		{"query embedded in base", Config{BaseURL: "https://sap.example.com?saml2=disabled"}, "/sap/bc/adt/discovery", nil,
			"https://sap.example.com/sap/bc/adt/discovery?saml2=disabled"},
		{"query and trailing slash", Config{BaseURL: "https://h.example.com/?saml2=disabled"}, "/sap/bc/adt/discovery", nil,
			"https://h.example.com/sap/bc/adt/discovery?saml2=disabled"},
		{"base path prefix kept", Config{BaseURL: "https://h.example.com/prefix/"}, "/sap/bc/adt/x", nil,
			"https://h.example.com/prefix/sap/bc/adt/x"},
		{"QueryParams merged with base query, base wins", Config{
			BaseURL: "https://h.example.com?saml2=disabled", QueryParams: map[string]string{"saml2": "other", "sap-client": "000"}},
			"/sap/bc/adt/x", nil, "https://h.example.com/sap/bc/adt/x?saml2=disabled&sap-client=000"},
		{"QueryParams plus extra", Config{BaseURL: "https://h.example.com", QueryParams: map[string]string{"sap-client": "801"}},
			"/sap/bc/adt/x", url.Values{"_action": {"LOCK"}}, "https://h.example.com/sap/bc/adt/x?_action=LOCK&sap-client=801"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Client{cfg: tc.cfg}
			got, err := c.buildURL(tc.path, tc.extra)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

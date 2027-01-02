// SPDX-License-Identifier: Apache-2.0

package sap

import "errors"

// rfcLink is the only thing the rest of this package needs from the SAP NW RFC
// SDK: one open RFC connection. It is implemented by rfc_link_sdk.go (cgo,
// needs the SDK to build) and by rfc_link_nosdk.go (the "nosdk" build tag,
// no cgo, no SDK).
//
// The SDK is the only reason this repository needs cgo, and it is confined to
// rfc_link_sdk.go: nothing else in the module imports gorfc.
type rfcLink interface {
	Call(function string, params interface{}) (map[string]interface{}, error)
	Ping() error
	Close() error
}

// ErrRFCNotBuilt is returned by every RFC operation of a build made with
// -tags nosdk.
var ErrRFCNotBuilt = errors.New("RFC support not built; use HTTP or mock mode")

// rfcConnectParams maps ConnectionParams onto the SAP NW RFC connection
// parameter names.
func rfcConnectParams(p ConnectionParams) map[string]string {
	m := map[string]string{
		"ashost": p.Host,
		"sysnr":  p.SystemNumber,
		"user":   p.Username,
		"passwd": p.Password,
		"lang":   p.Language,
	}
	// No client is sent when none is configured: the system's default logon
	// client applies.
	if p.Client != "" {
		m["client"] = p.Client
	}
	if p.SAPRouter != "" {
		m["saprouter"] = p.SAPRouter
	}
	return m
}

// SDKBuilt reports whether this binary was built with the SAP NW RFC SDK
// (false for -tags nosdk).
func SDKBuilt() bool { return sdkBuilt }

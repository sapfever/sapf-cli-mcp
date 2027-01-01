// SPDX-License-Identifier: Apache-2.0

//go:build nosdk

package sap

const sdkBuilt = false

// dialRFC always fails in a nosdk build: no cgo, no SAP NW RFC SDK.
func dialRFC(map[string]string) (rfcLink, error) { return nil, ErrRFCNotBuilt }

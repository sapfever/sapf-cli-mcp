// SPDX-License-Identifier: Apache-2.0

//go:build !nosdk

package sap

import "github.com/sap/gorfc/gorfc"

const sdkBuilt = true

// dialRFC opens an RFC connection through the SAP NW RFC SDK (gorfc).
func dialRFC(params map[string]string) (rfcLink, error) {
	conn, err := gorfc.ConnectionFromParams(gorfc.ConnectionParameters(params))
	if err != nil {
		return nil, err
	}
	return conn, nil
}

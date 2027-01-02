// SPDX-License-Identifier: Apache-2.0

package sap

// ClassAuthor creates, updates and validates ABAP classes over a channel other
// than the connection itself. For HTTP systems that channel is ADT: the HTTP
// service only runs tools, it does not create them (see the wire contract). sapManager uses it when the object type is "CLAS" and the
// connection also implements this interface.
//
// Results use the same shapes the RFC path returns, so deployment and
// validation parsing in the managers does not change: Structured.Status is
// "success" or "error", and Messages carry E/W/S/I lines (a source line, when
// known, is in Row and in the text).
type ClassAuthor interface {
	// CreateClass creates and activates a new class. It never overwrites an
	// existing class.
	CreateClass(name, source string, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error)
	// UpdateClass writes the source of an existing class and activates it.
	UpdateClass(name, source string, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error)
	// ValidateClass checks a class source without leaving anything behind.
	ValidateClass(name, source string, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error)
}

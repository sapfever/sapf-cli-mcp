// SPDX-License-Identifier: Apache-2.0

package cliconfig

// Keys returns the keys of the object in order (used by the tests only).
func (d *Doc) Keys() []string { return append([]string(nil), d.keys...) }

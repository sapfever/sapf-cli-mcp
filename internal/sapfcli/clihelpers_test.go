// SPDX-License-Identifier: Apache-2.0

package sapfcli

import "testing"

// runCLI runs the command in-process with an empty HOME and returns the exit
// code and what it wrote to stdout and stderr.
func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	stdout, stderr = captureStd(t, func() { code = Run(args) })
	return
}

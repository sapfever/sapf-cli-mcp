// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// runRoot executes the real root command (PersistentPreRunE included) with HOME
// pointing at an empty dir, so no ~/.sapfever-cli.json exists.
func runRootNoConfig(t *testing.T, args ...string) error {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	oldCfg := cfgFile
	cfgFile = ""
	defer func() { cfgFile = oldCfg }()
	rootCmd.SetArgs(args)
	rootCmd.SilenceUsage, rootCmd.SilenceErrors = true, true
	var err error
	captureStd(t, func() { err = rootCmd.Execute() })
	return err
}

func TestInstallRunsWithoutConfigFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	err := runRootNoConfig(t, "install", "--transport", "http", "--url", srv.URL, "--user", "u", "--password", "p")
	if err == nil {
		t.Fatal("expected a failure at ADT discovery")
	}
	if strings.Contains(err.Error(), "failed to load configuration") {
		t.Fatalf("install was gated by config: %v", err)
	}
	if !strings.Contains(err.Error(), "ADT discovery check failed") {
		t.Fatalf("install did not reach ADT discovery: %v", err)
	}
}

func TestOtherCommandsStillRequireConfig(t *testing.T) {
	err := runRootNoConfig(t, "tool", "list")
	if err == nil || !strings.Contains(err.Error(), "failed to load configuration") {
		t.Fatalf("tool list must still require config, got: %v", err)
	}
}

func TestInstallExemptOnlyTopLevel(t *testing.T) {
	if !isNoSystemCommand(installCmd) {
		t.Fatal("top-level install should be exempt")
	}
}

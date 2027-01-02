// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"fmt"
	"path/filepath"

	"github.com/sapfever/sapf-cli-mcp/internal/cliconfig"
)

// Every write to ~/.sapfever-cli.json goes through these helpers. Each one
// changes only the keys it names (internal/cliconfig keeps every other key,
// at every level, in its original order), writes atomically, and writes
// nothing when nothing changed. The in-memory `config` is only for display.

// configFilePath is the file the config commands read and write: --config, else
// ~/.sapfever-cli.json.
func configFilePath() (string, error) {
	if cfgFile != "" {
		return cfgFile, nil
	}
	homeDir, err := userHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not get user home directory: %w", err)
	}
	return filepath.Join(homeDir, ".sapfever-cli.json"), nil
}

func persist(fn func(top *cliconfig.Doc) error) (string, error) {
	path, err := configFilePath()
	if err != nil {
		return "", err
	}
	return path, cliconfig.Update(path, fn)
}

// persistDefaultSystem sets default_system.
func persistDefaultSystem(name string) error {
	_, err := persist(func(top *cliconfig.Doc) error { return top.Set("default_system", name) })
	return err
}

// persistRemoveSystem deletes one system entry and, if it was the default,
// blanks default_system (as before).
func persistRemoveSystem(name string) error {
	_, err := persist(func(top *cliconfig.Doc) error {
		sys, err := top.Sub("systems")
		if err != nil {
			return err
		}
		sys.Delete(name)
		if err := top.SetDoc("systems", sys); err != nil {
			return err
		}
		var current string
		if ok, _ := top.Get("default_system", &current); ok && current == name {
			return top.Set("default_system", "")
		}
		return nil
	})
	return err
}

// persistAddSystem writes one system entry (keys of an existing entry that the
// CLI does not know are kept) and optionally makes it the default.
func persistAddSystem(name string, info SystemInfo, makeDefault bool) error {
	_, err := persist(func(top *cliconfig.Doc) error {
		sys, err := top.Sub("systems")
		if err != nil {
			return err
		}
		if err := sys.Merge(name, info); err != nil {
			return err
		}
		if err := top.SetDoc("systems", sys); err != nil {
			return err
		}
		if makeDefault {
			return top.Set("default_system", name)
		}
		return nil
	})
	return err
}

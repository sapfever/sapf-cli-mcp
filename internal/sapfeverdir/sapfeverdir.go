// SPDX-License-Identifier: Apache-2.0

// Package sapfeverdir resolves the folder where sapf-cli (and sapf-mcp-server)
// keep their tool and resource records and deployment status: the ".sapfever" folder.
//
// Precedence: SAPFEVER_DIR (non-empty, absolute) > $HOME/.sapfever >
// os.UserHomeDir()/.sapfever. SAPFEVER_DIR names the folder itself, not its
// parent. It does not move .sapfever-cli.json or the login/session store.
package sapfeverdir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EnvVar is the environment variable that overrides the folder.
const EnvVar = "SAPFEVER_DIR"

// Resolver holds the inputs of the resolution so tests can inject them.
type Resolver struct {
	Getenv      func(string) string
	UserHomeDir func() (string, error)
	Windows     bool // apply Windows absolute-path rules (drive letter, UNC)
}

func systemResolver() Resolver {
	return Resolver{Getenv: os.Getenv, UserHomeDir: os.UserHomeDir, Windows: runtime.GOOS == "windows"}
}

// Dir returns the resolved folder without creating it.
func (r Resolver) Dir() (string, error) {
	if v := r.Getenv(EnvVar); strings.TrimSpace(v) != "" {
		if !r.isAbs(v) {
			return "", fmt.Errorf("%s must be an absolute path (got %q); a relative path would depend on the current directory", EnvVar, v)
		}
		return r.clean(v), nil
	}
	home := r.Getenv("HOME")
	if home == "" && r.UserHomeDir != nil {
		if h, err := r.UserHomeDir(); err == nil {
			home = h
		}
	}
	if home == "" {
		home = r.Getenv("USERPROFILE")
	}
	if home == "" {
		return "", errors.New("could not determine the home folder (HOME and USERPROFILE are not set); set " + EnvVar + " to an absolute path")
	}
	return r.join(home, ".sapfever"), nil
}

func (r Resolver) clean(p string) string {
	if r.Windows != (runtime.GOOS == "windows") {
		return p // foreign path style: keep as given
	}
	return filepath.Clean(p)
}

func (r Resolver) join(home, name string) string {
	if r.Windows != (runtime.GOOS == "windows") {
		sep := "/"
		if r.Windows {
			sep = `\`
		}
		return strings.TrimRight(home, `/\`) + sep + name
	}
	return filepath.Join(home, name)
}

func (r Resolver) isAbs(p string) bool {
	if !r.Windows {
		return strings.HasPrefix(p, "/")
	}
	// Drive-letter (C:\x, C:/x) or UNC (\\server\share, //server/share) only;
	// "C:x" (drive-relative) and "\x" (rooted, no drive) are not absolute.
	if len(p) >= 3 && isLetter(p[0]) && p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
		return true
	}
	return len(p) >= 3 && (p[0] == '\\' || p[0] == '/') && (p[1] == '\\' || p[1] == '/') && p[2] != '\\' && p[2] != '/'
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// Overridden reports whether SAPFEVER_DIR is set (non-empty).
func Overridden() bool { return strings.TrimSpace(os.Getenv(EnvVar)) != "" }

// Dir returns the resolved folder for this process without creating it.
func Dir() (string, error) { return systemResolver().Dir() }

// Ensure returns the resolved folder and creates it (0755) if missing.
func Ensure() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", fmt.Errorf("cannot create or use the sapf-cli records folder %s: %w", d, err)
	}
	return d, nil
}

// Display is for messages: the resolved folder, or the default "~/.sapfever"
// if it cannot be resolved.
func Display() string {
	if d, err := Dir(); err == nil {
		return d
	}
	return "~/.sapfever"
}

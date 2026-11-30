// Package paths finds the sis-mock module folder so default paths work from any working directory.
package paths

import (
	"os"
	"path/filepath"
	"strings"
)

// Root returns the folder holding the sis-mock go.mod, or the working directory when not found.
func Root() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	dir := wd
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil && strings.Contains(string(b), "module tracto/sis-mock") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return wd
		}
		dir = parent
	}
}

// Resolve returns p when absolute or existing from the working directory, else p under the module root.
func Resolve(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return filepath.Join(Root(), p)
}

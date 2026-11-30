// Package guard confines file paths to one root folder and makes attachment names safe.
package guard

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"tracto/integration-service/internal/apperr"
)

// Guard allows paths under Root only.
type Guard struct{ root string }

// New resolves root (absolute, symlinks followed) and creates it when missing.
func New(root string) (*Guard, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("SIS_DEMO_ROOT is not set")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	return &Guard{root: real}, nil
}

// Root returns the resolved root folder.
func (g *Guard) Root() string { return g.root }

func denied() error {
	return apperr.New(apperr.PathNotAllowed, "the path is outside the run data folder")
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// Resolve checks p and returns the absolute path to use. A relative path is taken under the root.
// A path containing a ".." element is refused. Existing parts of the path are resolved through
// symlinks before the check, so a link that leads out of the root is refused.
func (g *Guard) Resolve(p string) (string, error) {
	if strings.TrimSpace(p) == "" || strings.ContainsRune(p, 0) {
		return "", apperr.New(apperr.InvalidRequest, "path is required")
	}
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return "", denied()
		}
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(g.root, p)
	}
	p = filepath.Clean(p)
	// Resolve the longest existing prefix through symlinks.
	existing, rest := p, ""
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", denied()
		}
		rest = filepath.Join(filepath.Base(existing), rest)
		existing = parent
	}
	real, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return "", denied()
	}
	full := filepath.Join(real, rest)
	if !within(g.root, full) {
		return "", denied()
	}
	return full, nil
}

var (
	reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)
	badChars = regexp.MustCompile(`[<>:"/\|?*\x00-\x1f\x7f]`)
)

// MaxName is the longest file name returned by SafeName.
const MaxName = 150

// SafeName turns an attachment name into a file name that is safe on Windows: no path parts, no
// "..", no control or reserved characters, no reserved device names, at most 150 characters.
func SafeName(name string) string {
	// keep only the last path element
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = badChars.ReplaceAllString(name, "_")
	name = strings.TrimSpace(name)
	name = strings.TrimRight(name, ". ")
	name = strings.TrimLeft(name, ".")
	for strings.Contains(name, "..") {
		name = strings.ReplaceAll(name, "..", ".")
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if reserved.MatchString(base) || base == "" {
		base = "_" + base
		if base == "_" {
			base = "attachment"
		}
	}
	if len(ext) > 20 {
		ext = ext[:20]
	}
	runes := []rune(base)
	for len([]byte(string(runes)))+len(ext) > MaxName {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + ext
}

// UniqueName returns name, or name with " (n)" before the extension when taken reports it used.
func UniqueName(name string, taken func(string) bool) string {
	if !taken(name) {
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 2; ; n++ {
		c := fmt.Sprintf("%s (%d)%s", base, n, ext)
		if !taken(c) {
			return c
		}
	}
}

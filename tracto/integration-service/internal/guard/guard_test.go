package guard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tracto/integration-service/internal/apperr"
)

func newGuard(t *testing.T) *Guard {
	t.Helper()
	g, err := New(filepath.Join(t.TempDir(), "root"))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestResolve_AllowsInsideAndRelative(t *testing.T) {
	g := newGuard(t)
	for _, p := range []string{
		filepath.Join(g.Root(), "Payment Advices", "27 Nov 2026", "DEMOIN"),
		filepath.Join(g.Root(), "a.txt"),
		"relative/dir/file.pdf",
		g.Root(),
	} {
		got, err := g.Resolve(p)
		if err != nil {
			t.Errorf("%q refused: %v", p, err)
			continue
		}
		if !within(g.Root(), got) {
			t.Errorf("%q resolved outside the root: %s", p, got)
		}
	}
}

func TestResolve_RefusesOutsideAndDotDot(t *testing.T) {
	g := newGuard(t)
	outside := t.TempDir()
	for _, p := range []string{
		outside,
		filepath.Join(outside, "x.txt"),
		filepath.Join(g.Root(), "..", "other"),
		g.Root() + "/../other",
		`sub\..\..\other`,
		"../x",
		g.Root() + `\..`,
		g.Root() + "-sibling",
		filepath.Dir(g.Root()),
	} {
		_, err := g.Resolve(p)
		var ae *apperr.Error
		if err == nil {
			t.Errorf("%q was allowed", p)
			continue
		}
		if e, ok := err.(*apperr.Error); ok {
			ae = e
		}
		if ae == nil || ae.Code != apperr.PathNotAllowed {
			t.Errorf("%q: want PATH_NOT_ALLOWED, got %v", p, err)
		}
	}
}

func TestResolve_RefusesSymlinkOut(t *testing.T) {
	g := newGuard(t)
	outside := t.TempDir()
	link := filepath.Join(g.Root(), "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}
	for _, p := range []string{link, filepath.Join(link, "new", "file.txt")} {
		if _, err := g.Resolve(p); err == nil {
			t.Errorf("%q through a link leading out was allowed", p)
		}
	}
}

func TestResolve_EmptyIsInvalid(t *testing.T) {
	g := newGuard(t)
	_, err := g.Resolve("  ")
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.InvalidRequest {
		t.Fatalf("got %v", err)
	}
}

func TestSafeName(t *testing.T) {
	long := strings.Repeat("a", 400) + ".pdf"
	cases := map[string]string{
		"advice.pdf":             "advice.pdf",
		`..\..\Windows\evil.pdf`: "evil.pdf",
		"../../etc/passwd":       "passwd",
		"a/b\\c.pdf":             "c.pdf",
		"CON":                    "_CON",
		"nul.txt":                "_nul.txt",
		"COM1.pdf":               "_COM1.pdf",
		"lpt9":                   "_lpt9",
		"bad:name?.pdf":          "bad_name_.pdf",
		"tab\there\x00.pdf":      "tab_here_.pdf",
		"..":                     "attachment",
		"":                       "attachment",
		"   ":                    "attachment",
		"trailing dot. ":         "trailing dot",
		"...hidden.pdf":          "hidden.pdf",
		"a..b.pdf":               "a.b.pdf",
		`<script>"x".pdf`:        "_script__x_.pdf",
		"report CON.pdf":         "report CON.pdf",
		"naïve résumé.pdf":       "naïve résumé.pdf",
	}
	for in, want := range cases {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
	got := SafeName(long)
	if len(got) > MaxName || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("long name: len %d, %q", len(got), got[len(got)-10:])
	}
	// multi-byte characters are not cut in the middle
	if got := SafeName(strings.Repeat("é", 200) + ".pdf"); len(got) > MaxName || !strings.HasSuffix(got, "é.pdf") {
		t.Errorf("multibyte: len %d", len(got))
	}
	for in := range cases {
		out := SafeName(in)
		if strings.ContainsAny(out, `/\:*?"<>|`) || strings.Contains(out, "..") {
			t.Errorf("SafeName(%q) = %q has unsafe characters", in, out)
		}
	}
}

func TestUniqueName(t *testing.T) {
	taken := map[string]bool{"a.pdf": true, "a (2).pdf": true, "noext": true}
	check := func(n string) bool { return taken[n] }
	if got := UniqueName("b.pdf", check); got != "b.pdf" {
		t.Errorf("free name changed: %s", got)
	}
	if got := UniqueName("a.pdf", check); got != "a (3).pdf" {
		t.Errorf("got %s", got)
	}
	if got := UniqueName("noext", check); got != "noext (2)" {
		t.Errorf("got %s", got)
	}
}

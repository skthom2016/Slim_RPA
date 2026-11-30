package demogen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tracto/sis-mock/internal/scenario"
)

// FusionManifest lists the generated Fusion files so mock Fusion can load them.
type FusionManifest struct {
	Date  string              `json:"date"`
	Files []FusionManifestRow `json:"files"`
}

type FusionManifestRow struct {
	Kind   string `json:"kind"`
	Entity string `json:"entity"`
	File   string `json:"file"`
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// MailFileName is the name of a mail's PDF in the mail pack.
func MailFileName(m scenario.Mail) string { return fmt.Sprintf("%d_%s", m.ID, m.Attachment) }

// MailsText renders mails.txt of one mailbox.
func MailsText(sc *scenario.Scenario, mailbox string) string {
	var b strings.Builder
	for _, m := range sc.Mails {
		if m.Mailbox != mailbox {
			continue
		}
		fmt.Fprintf(&b, "Mail %d\nEntity: %s\nSubject: %s\n", m.ID, m.Entity, m.Subject)
		if m.Attachment != "" {
			fmt.Fprintf(&b, "Attachment: %s\n", MailFileName(m))
		} else {
			b.WriteString("Attachment: (none)\n")
		}
		fmt.Fprintf(&b, "Body:\n%s\n\n----------------------------------------\n\n", m.Body)
	}
	return b.String()
}

// Generate writes the whole output tree into out and the configuration workbooks into configDir.
func Generate(sc *scenario.Scenario, out, configDir string) (files []string, err error) {
	add := func(p string) { files = append(files, p) }
	for i := range sc.Mails {
		m := &sc.Mails[i]
		if m.Attachment == "" {
			continue
		}
		b, e := RenderPDF(sc, m)
		if e != nil {
			return files, fmt.Errorf("mail %d: %w", m.ID, e)
		}
		p := filepath.Join(out, "mails", m.Mailbox, MailFileName(*m))
		if err = write(p, b); err != nil {
			return files, err
		}
		add(p)
	}
	for _, mb := range []string{"gmail", "outlook"} {
		p := filepath.Join(out, "mails", mb, "mails.txt")
		if err = write(p, []byte(MailsText(sc, mb))); err != nil {
			return files, err
		}
		add(p)
	}
	man := FusionManifest{Date: sc.Date}
	for _, e := range sc.Entities {
		set := []struct {
			kind, file string
			data       []byte
		}{
			{"bank-statement", "bankstatement.xml", Statement(sc, e.Entity)},
			{"outstanding", "outstanding_report.xml", Outstanding(sc, e.Entity)},
			{"unapplied", "unapplied.xml", UnappliedReport(sc, e.Entity)},
		}
		for _, s := range set {
			p := filepath.Join(out, "fusion", e.Entity, s.file)
			if err = write(p, s.data); err != nil {
				return files, err
			}
			add(p)
			man.Files = append(man.Files, FusionManifestRow{Kind: s.kind, Entity: e.Entity, File: e.Entity + "/" + s.file})
		}
	}
	mb, _ := json.MarshalIndent(man, "", "  ")
	p := filepath.Join(out, "fusion", "manifest.json")
	if err = write(p, mb); err != nil {
		return files, err
	}
	add(p)
	eb, _ := json.MarshalIndent(BuildExpected(sc), "", "  ")
	p = filepath.Join(out, "expected.json")
	if err = write(p, eb); err != nil {
		return files, err
	}
	add(p)
	cfg, err := WriteConfig(sc, configDir)
	files = append(files, cfg...)
	return files, err
}

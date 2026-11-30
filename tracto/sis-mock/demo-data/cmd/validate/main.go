// Command validate checks the scenario file and, when present, the generated PDFs.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"tracto/sis-mock/internal/demogen"
	"tracto/sis-mock/internal/paths"
	"tracto/sis-mock/internal/scenario"
)

func main() {
	root := paths.Root()
	sp := flag.String("scenario", filepath.Join(root, "demo-data", "scenario.json"), "scenario file")
	out := flag.String("out", filepath.Join(root, "demo-data", "out"), "generated output folder (optional check)")
	flag.Parse()

	sc, err := scenario.Load(*sp)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	problems := sc.Validate()
	for _, m := range sc.Mails {
		if m.DuplicateOf == 0 {
			continue
		}
		o := sc.MailByID(m.DuplicateOf)
		if o == nil || m.Attachment == "" {
			continue
		}
		a, ea := os.ReadFile(filepath.Join(*out, "mails", m.Mailbox, demogen.MailFileName(m)))
		b, eb := os.ReadFile(filepath.Join(*out, "mails", o.Mailbox, demogen.MailFileName(*o)))
		if ea == nil && eb == nil && !bytes.Equal(a, b) {
			problems = append(problems, fmt.Sprintf("mail %d: generated PDF differs from mail %d", m.ID, o.ID))
		}
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Println("FAIL", p)
		}
		fmt.Printf("%d problem(s)\n", len(problems))
		os.Exit(1)
	}
	fmt.Printf("OK: %d mails, %d deposits, %d invoices, %d entities\n", len(sc.Mails), len(sc.Deposits), len(sc.Invoices), len(sc.Entities))
}

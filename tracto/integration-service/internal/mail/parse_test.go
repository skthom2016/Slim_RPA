package mail

import (
	"bytes"
	"testing"
)

func TestParse_PDFMessage(t *testing.T) {
	p, err := ParseRFC822(msgPDF())
	if err != nil {
		t.Fatal(err)
	}
	if p.MessageID != "<pdf-1@example.test>" || p.From != "ap@alpha.example" || p.Subject != "Payment advice ALPHA" {
		t.Fatalf("headers: %+v", p)
	}
	if p.Body != "Please find the advice. Total ₹150." {
		t.Fatalf("body (quoted-printable): %q", p.Body)
	}
	if len(p.Files) != 1 || p.Files[0].Name != "alpha_1.pdf" || p.Files[0].Type != "application/pdf" || !bytes.Equal(p.Files[0].Data, pdfBytes) {
		t.Fatalf("attachment: %+v", p.Files)
	}
}

func TestParse_HTMLOnlyBodyAndHostileNames(t *testing.T) {
	p, err := ParseRFC822(msgHostile())
	if err != nil {
		t.Fatal(err)
	}
	if p.Body != "See attached" {
		t.Fatalf("html body: %q", p.Body)
	}
	if len(p.Files) != 2 || p.Files[0].Name != `..\..\Windows\CON.pdf` || p.Files[1].Name != "NUL" {
		t.Fatalf("files: %+v", p.Files)
	}
}

func TestParse_EncodedWordSubjectAndLatin1(t *testing.T) {
	raw := crlf(`From: a@b.example
Subject: =?iso-8859-1?q?Caf=E9_advice?=
Content-Type: text/plain; charset=iso-8859-1
Content-Transfer-Encoding: base64

` + b64([]byte("caf\xe9")) + `
`)
	p, err := ParseRFC822(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Subject != "Café advice" || p.Body != "café" {
		t.Fatalf("%q %q", p.Subject, p.Body)
	}
}

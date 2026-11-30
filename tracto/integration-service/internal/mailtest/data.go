package mailtest

import (
	"encoding/base64"
	"strings"
)

var PDFBytes = []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n\x00\x01\x02\xff")

func B64(b []byte) string {
	e := base64.StdEncoding.EncodeToString(b)
	var sb strings.Builder
	for len(e) > 76 {
		sb.WriteString(e[:76] + "\r\n")
		e = e[76:]
	}
	sb.WriteString(e)
	return sb.String()
}

func Crlf(s string) []byte { return []byte(strings.ReplaceAll(s, "\n", "\r\n")) }

// msgPDF has a PDF attachment and a plain body.
func MsgPDF() []byte {
	return Crlf(`Message-ID: <pdf-1@example.test>
From: =?utf-8?q?Alpha_Foods?= <ap@alpha.example>
To: demo@example.test
Subject: Payment advice ALPHA
Date: Mon, 30 Nov 2026 10:00:00 +0530
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="BND"

--BND
Content-Type: text/plain; charset=utf-8
Content-Transfer-Encoding: quoted-printable

Please find the advice. Total =E2=82=B9150.
--BND
Content-Type: application/pdf; name="alpha_1.pdf"
Content-Disposition: attachment; filename="alpha_1.pdf"
Content-Transfer-Encoding: base64

` + B64(PDFBytes) + `
--BND--
`)
}

// msgNoAttachment has a plain body only.
func MsgNoAttachment() []byte {
	return Crlf(`Message-ID: <plain-2@example.test>
From: Beta <ap@beta.example>
To: demo@example.test
Subject: Payment advice BETA, no file
Date: Mon, 30 Nov 2026 11:00:00 +0530
Content-Type: text/plain; charset=utf-8

Paid 100 against INV-2001.
`)
}

// msgHostile has an attachment name that tries to leave the folder and is a reserved device name.
func MsgHostile() []byte {
	return Crlf(`Message-ID: <evil-3@example.test>
From: Eve <eve@evil.example>
To: demo@example.test
Subject: Payment advice EVE
Date: Mon, 30 Nov 2026 12:00:00 +0530
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="BND"

--BND
Content-Type: text/html; charset=utf-8

<html><body><p>See attached</p><script>x()</script></body></html>
--BND
Content-Type: application/pdf
Content-Disposition: attachment; filename="..\..\Windows\CON.pdf"
Content-Transfer-Encoding: base64

` + B64(PDFBytes) + `
--BND
Content-Type: text/plain
Content-Disposition: attachment; filename="NUL"

nul content
--BND--
`)
}

package mail

import "tracto/integration-service/internal/mailtest"

var pdfBytes = mailtest.PDFBytes

func msgPDF() []byte          { return mailtest.MsgPDF() }
func msgNoAttachment() []byte { return mailtest.MsgNoAttachment() }
func msgHostile() []byte      { return mailtest.MsgHostile() }
func crlf(s string) []byte    { return mailtest.Crlf(s) }
func b64(b []byte) string     { return mailtest.B64(b) }

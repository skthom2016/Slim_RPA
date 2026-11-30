package portal

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"tracto/billing-portal/internal/data"
	"tracto/billing-portal/internal/docs"
)

type docLink struct{ Name, URL string }

type documentsView struct {
	Query    string
	Found    bool
	NotFound bool
	Invoice  data.Invoice
	Links    []docLink
}

// documentsPage shows the invoice number form and, for ?invoice=X, the invoice's document links.
// An unknown invoice shows "Invoice X not found" and no "Invoice X" heading.
func (s *Server) documentsPage(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("invoice"))
	view := documentsView{Query: q}
	status := http.StatusOK
	if q != "" {
		if inv, ok := s.store.Invoice(q); ok {
			view.Found, view.Invoice = true, inv
			for _, key := range data.DocKeys {
				if inv.HasDoc(key) {
					view.Links = append(view.Links, docLink{data.DocNames[key], "/documents/" + inv.Number + "/" + key + ".pdf"})
				}
			}
		} else {
			view.NotFound = true
			status = http.StatusNotFound
		}
	}
	s.render(w, "documents", status, pageData{Title: "Invoice documents", SignedIn: true, Data: view})
}

// download sends one generated document. A planted missing document is a 404; a planted empty
// document is sent as a 0-byte PDF.
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	number := r.PathValue("invoice")
	key := strings.TrimSuffix(r.PathValue("doc"), ".pdf")
	inv, ok := s.store.Invoice(number)
	if _, known := data.DocNames[key]; !ok || !known || !inv.HasDoc(key) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%s.pdf"`, inv.Number, data.DocFileNames[key]))
	if inv.EmptyDocs[key] {
		w.Header().Set("Content-Length", "0")
		return
	}
	b, err := docs.Build(inv, key)
	if err != nil {
		log.Printf("building %s %s: %v", number, key, err)
		http.Error(w, "document could not be built", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(b)
}

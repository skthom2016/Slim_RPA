package portal

import "net/http"

func (s *Server) reportPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "report", http.StatusOK, pageData{Title: "Invoice report", SignedIn: true})
}

func (s *Server) documentsPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "documents", http.StatusOK, pageData{Title: "Invoice documents", SignedIn: true})
}

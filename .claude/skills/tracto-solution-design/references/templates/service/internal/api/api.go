// Package api serves the endpoints.
package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"

	"tracto/example-service/internal/files"
)

const maxBody = 1 << 20

// failure is an error the caller can act on. Its message never holds a value of the request
// body, a secret, or the text of an underlying error.
type failure struct {
	status  int
	code    string
	message string
}

func invalid(message string) *failure {
	return &failure{http.StatusBadRequest, "INVALID_REQUEST", message}
}

// New returns the routes. root is the only folder the service reads and writes.
func New(root *os.Root) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /text/find", post(func(r *http.Request) (any, *failure) {
		return find(root, r)
	}))
	mux.HandleFunc("POST /text/save", post(func(r *http.Request) (any, *failure) {
		return save(root, r)
	}))
	return mux
}

// post requires a JSON body, so that a web page cannot call the service with a plain form, and
// writes the reply or the error. Only the path and the code are logged.
func post(h func(*http.Request) (any, *failure)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var out any
		var f *failure
		if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
			f = invalid("the content type must be application/json")
		} else {
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			out, f = h(r)
		}
		if f != nil {
			log.Printf("%s %s %s", r.Method, r.URL.Path, f.code)
			writeJSON(w, f.status, map[string]any{"error": map[string]string{"code": f.code, "message": f.message}})
			return
		}
		log.Printf("%s %s 200", r.Method, r.URL.Path)
		writeJSON(w, http.StatusOK, out)
	}
}

func decode(r *http.Request, v any) *failure {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return invalid("the body is not JSON of the expected shape")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type findRequest struct {
	Path     string `json:"path"` // under the root folder
	Contains string `json:"contains"`
}

// findReply is flat: a script reads only the top-level fields of a reply.
type findReply struct {
	Found bool `json:"found"`
	Line  int  `json:"line"` // the first line that holds the text, 0 when none does
	Count int  `json:"count"`
}

// find answers "not found" with 200: a script can branch on a field of a reply, while any reply
// that is not 2xx fails its step.
func find(root *os.Root, r *http.Request) (any, *failure) {
	var in findRequest
	if f := decode(r, &in); f != nil {
		return nil, f
	}
	if in.Path == "" || in.Contains == "" {
		return nil, invalid("path and contains are required")
	}
	file, err := root.Open(in.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &failure{http.StatusNotFound, "NOT_FOUND", "file not found"}
		}
		return nil, &failure{http.StatusForbidden, "PATH_NOT_ALLOWED", "the file cannot be opened inside the allowed folder"}
	}
	defer file.Close()
	if st, err := file.Stat(); err != nil || st.Mode()&fs.ModeType != 0 {
		return nil, invalid("path is not a file")
	}
	var out findReply
	sc := bufio.NewScanner(file)
	for n := 1; sc.Scan(); n++ {
		if strings.Contains(sc.Text(), in.Contains) {
			if !out.Found {
				out.Found, out.Line = true, n
			}
			out.Count++
		}
	}
	if sc.Err() != nil {
		return nil, &failure{http.StatusInternalServerError, "INTERNAL", "the file could not be read"}
	}
	return out, nil
}

type saveRequest struct {
	Path      string `json:"path"` // under the root folder; its folder must exist
	Text      string `json:"text"`
	Overwrite bool   `json:"overwrite"`
}

type saveReply struct {
	Saved bool   `json:"saved"` // false when the file already held this text
	Path  string `json:"path"`
}

func save(root *os.Root, r *http.Request) (any, *failure) {
	var in saveRequest
	if f := decode(r, &in); f != nil {
		return nil, f
	}
	if in.Path == "" {
		return nil, invalid("path is required")
	}
	saved, err := files.Save(root, in.Path, []byte(in.Text), in.Overwrite)
	switch {
	case err == nil:
		return saveReply{Saved: saved, Path: in.Path}, nil
	case errors.Is(err, files.ErrDifferent):
		return nil, &failure{http.StatusConflict, "CONFLICT", "a different file is already there"}
	case errors.Is(err, files.ErrInUse):
		return nil, &failure{http.StatusConflict, "FILE_IN_USE", "the file could not be replaced; close it if it is open"}
	case errors.Is(err, files.ErrWrite):
		return nil, &failure{http.StatusInternalServerError, "INTERNAL", "the file could not be written"}
	case errors.Is(err, fs.ErrNotExist):
		return nil, &failure{http.StatusNotFound, "NOT_FOUND", "folder not found"}
	default:
		return nil, &failure{http.StatusForbidden, "PATH_NOT_ALLOWED", "the file cannot be written inside the allowed folder"}
	}
}

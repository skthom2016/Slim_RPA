package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"

	"tracto/integration-service/internal/apperr"
	"tracto/integration-service/internal/guard"
)

type pathReq struct {
	Path string `json:"path"`
}

func (s *Server) filesExists(ctx context.Context, r *http.Request) (any, []string, error) {
	var in pathReq
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	p, err := s.Guard.Resolve(in.Path)
	if err != nil {
		return nil, nil, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return map[string]any{"exists": false, "isDir": false, "size": 0}, nil, nil
	}
	return map[string]any{"exists": true, "isDir": st.IsDir(), "size": st.Size()}, nil, nil
}

func (s *Server) filesList(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Path    string `json:"path"`
		Pattern string `json:"pattern"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	p, err := s.Guard.Resolve(in.Path)
	if err != nil {
		return nil, nil, err
	}
	if in.Pattern != "" {
		if _, err := filepath.Match(in.Pattern, "x"); err != nil {
			return nil, nil, apperr.New(apperr.InvalidRequest, "bad pattern")
		}
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		return nil, nil, apperr.New(apperr.NotFound, "folder not found")
	}
	type entry struct {
		Name  string `json:"name"`
		Path  string `json:"path"`
		IsDir bool   `json:"isDir"`
		Size  int64  `json:"size"`
	}
	out := []entry{}
	for _, e := range ents {
		if in.Pattern != "" {
			if ok, _ := filepath.Match(in.Pattern, e.Name()); !ok {
				continue
			}
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		size := info.Size()
		if e.IsDir() {
			size = 0
		}
		out = append(out, entry{e.Name(), filepath.Join(p, e.Name()), e.IsDir(), size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return map[string]any{"entries": out}, nil, nil
}

func (s *Server) filesMkdirs(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Paths []string `json:"paths"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	resolved := make([]string, 0, len(in.Paths))
	for _, p := range in.Paths {
		abs, err := s.Guard.Resolve(p)
		if err != nil {
			return nil, nil, err
		}
		resolved = append(resolved, abs)
	}
	created := []string{}
	for _, abs := range resolved {
		// report each folder that was missing, from the top down
		var missing []string
		for d := abs; ; d = filepath.Dir(d) {
			if _, err := os.Stat(d); err == nil || d == s.Guard.Root() {
				break
			}
			missing = append([]string{d}, missing...)
			if filepath.Dir(d) == d {
				break
			}
		}
		for _, d := range missing {
			if err := os.Mkdir(d, 0o755); err != nil && !os.IsExist(err) {
				return nil, nil, apperr.New(apperr.Internal, "a folder could not be created")
			}
			created = append(created, d)
		}
	}
	return map[string]any{"created": created}, nil, nil
}

// target works out the destination of a copy or move: a folder takes the source's name, and an
// existing file is kept unless overwrite, in which case a numeric suffix is added.
func target(src, dst string, overwrite bool) string {
	if st, err := os.Stat(dst); err == nil && st.IsDir() {
		dst = filepath.Join(dst, filepath.Base(src))
	}
	if overwrite {
		return dst
	}
	dir := filepath.Dir(dst)
	n := guard.UniqueName(filepath.Base(dst), func(c string) bool { _, err := os.Lstat(filepath.Join(dir, c)); return err == nil })
	return filepath.Join(dir, n)
}

func (s *Server) filesCopy(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		From      string `json:"from"`
		To        string `json:"to"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	from, err := s.Guard.Resolve(in.From)
	if err != nil {
		return nil, nil, err
	}
	to, err := s.Guard.Resolve(in.To)
	if err != nil {
		return nil, nil, err
	}
	st, err := os.Stat(from)
	if err != nil || st.IsDir() {
		return nil, nil, apperr.New(apperr.NotFound, "source file not found")
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return nil, nil, apperr.New(apperr.Internal, "the target folder could not be created")
	}
	for try := 0; try < 1000; try++ {
		dst := target(from, to, in.Overwrite)
		flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if in.Overwrite {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		if in.Overwrite && filepath.Clean(dst) == filepath.Clean(from) {
			return map[string]string{"to": dst}, nil, nil
		}
		// the destination must also be inside the root after the name is chosen
		if _, err := s.Guard.Resolve(dst); err != nil {
			return nil, nil, err
		}
		out, err := os.OpenFile(dst, flags, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return nil, nil, apperr.New(apperr.Internal, "the file could not be copied")
		}
		src, err := os.Open(from)
		if err != nil {
			out.Close()
			return nil, nil, apperr.New(apperr.NotFound, "source file not found")
		}
		_, cerr := io.Copy(out, src)
		src.Close()
		if e := out.Close(); cerr == nil {
			cerr = e
		}
		if cerr != nil {
			return nil, nil, apperr.New(apperr.Internal, "the file could not be copied")
		}
		return map[string]string{"to": dst}, nil, nil
	}
	return nil, nil, apperr.New(apperr.Internal, "no free file name")
}

func (s *Server) filesMove(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	from, err := s.Guard.Resolve(in.From)
	if err != nil {
		return nil, nil, err
	}
	to, err := s.Guard.Resolve(in.To)
	if err != nil {
		return nil, nil, err
	}
	if from == s.Guard.Root() {
		return nil, nil, apperr.New(apperr.PathNotAllowed, "the run data folder itself cannot be moved")
	}
	if _, err := os.Stat(from); err != nil {
		return nil, nil, apperr.New(apperr.NotFound, "source not found")
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return nil, nil, apperr.New(apperr.Internal, "the target folder could not be created")
	}
	dst := target(from, to, false)
	if _, err := s.Guard.Resolve(dst); err != nil {
		return nil, nil, err
	}
	if err := os.Rename(from, dst); err != nil {
		return nil, nil, apperr.New(apperr.Internal, "the file could not be moved")
	}
	return map[string]string{"to": dst}, nil, nil
}

func (s *Server) filesDelete(ctx context.Context, r *http.Request) (any, []string, error) {
	var in pathReq
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	p, err := s.Guard.Resolve(in.Path)
	if err != nil {
		return nil, nil, err
	}
	if p == s.Guard.Root() {
		return nil, nil, apperr.New(apperr.PathNotAllowed, "the run data folder itself cannot be deleted")
	}
	if _, err := os.Lstat(p); err != nil {
		return nil, nil, apperr.New(apperr.NotFound, "path not found")
	}
	if err := os.RemoveAll(p); err != nil {
		return nil, nil, apperr.New(apperr.Internal, "the path could not be deleted")
	}
	return map[string]bool{"ok": true}, nil, nil
}

func (s *Server) filesHash(ctx context.Context, r *http.Request) (any, []string, error) {
	var in pathReq
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	p, err := s.Guard.Resolve(in.Path)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, nil, apperr.New(apperr.NotFound, "file not found")
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.IsDir() {
		return nil, nil, apperr.New(apperr.NotFound, "file not found")
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, nil, apperr.New(apperr.Internal, "the file could not be read")
	}
	return map[string]string{"sha256": hex.EncodeToString(h.Sum(nil))}, nil, nil
}

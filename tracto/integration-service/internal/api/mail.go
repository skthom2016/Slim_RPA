package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"tracto/integration-service/internal/apperr"
	"tracto/integration-service/internal/guard"
	"tracto/integration-service/internal/mail"
)

func (s *Server) client(a mail.Account) (mail.Client, error) {
	if a.Name == "" {
		return nil, apperr.New(apperr.InvalidRequest, "account.name is required")
	}
	return s.Mail.New(a)
}

func (s *Server) mailTest(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Account mail.Account `json:"account"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	sec := in.Account.Secrets()
	c, err := s.client(in.Account)
	if err != nil {
		return nil, sec, err
	}
	if err := c.Test(ctx); err != nil {
		return nil, sec, err
	}
	return map[string]bool{"ok": true}, sec, nil
}

func (s *Server) mailFetch(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Account         mail.Account `json:"account"`
		Folder          string       `json:"folder"`
		Max             int          `json:"max"`
		SubjectContains string       `json:"subjectContains"`
		SinceDays       int          `json:"sinceDays"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	sec := in.Account.Secrets()
	if in.Max < 0 || in.SinceDays < 0 {
		return nil, sec, apperr.New(apperr.InvalidRequest, "max and sinceDays cannot be negative")
	}
	c, err := s.client(in.Account)
	if err != nil {
		return nil, sec, err
	}
	msgs, err := c.Fetch(ctx, mail.FetchOptions{
		Folder: in.Folder, Max: in.Max, SubjectContains: in.SubjectContains, SinceDays: in.SinceDays,
		Skip: func(ids []string) (map[string]bool, error) {
			m, err := s.Store.Processed(ctx, in.Account.Name, ids)
			return m, dbErr(err)
		},
	})
	if err != nil {
		return nil, sec, err
	}
	return map[string]any{"messages": msgs}, sec, nil
}

type savedFile struct {
	Name     string `json:"name"`
	Original string `json:"original"`
	Path     string `json:"path"`
	Size     int    `json:"size"`
	SHA256   string `json:"sha256"`
}

// writeNew writes data to dir under name, or under name with a numeric suffix when taken. It
// never overwrites: the file is created exclusively.
func writeNew(dir, name string, data []byte) (string, string, error) {
	for try := 0; try < 1000; try++ {
		n := guard.UniqueName(name, func(c string) bool { _, err := os.Lstat(filepath.Join(dir, c)); return err == nil })
		p := filepath.Join(dir, n)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", "", apperr.New(apperr.Internal, "the file could not be written")
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			return "", "", apperr.New(apperr.Internal, "the file could not be written")
		}
		return n, p, nil
	}
	return "", "", apperr.New(apperr.Internal, "no free file name")
}

func (s *Server) mailSave(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Account mail.Account `json:"account"`
		ID      string       `json:"id"`
		What    string       `json:"what"`
		Folder  string       `json:"folder"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	sec := in.Account.Secrets()
	if in.ID == "" || in.Folder == "" {
		return nil, sec, apperr.New(apperr.InvalidRequest, "id and folder are required")
	}
	if in.What != "attachments" && in.What != "eml" {
		return nil, sec, apperr.New(apperr.InvalidRequest, `what must be "attachments" or "eml"`)
	}
	dir, err := s.Guard.Resolve(in.Folder)
	if err != nil {
		return nil, sec, err
	}
	c, err := s.client(in.Account)
	if err != nil {
		return nil, sec, err
	}
	type item struct {
		name, original string
		data           []byte
	}
	var items []item
	if in.What == "eml" {
		raw, err := c.Raw(ctx, "", in.ID)
		if err != nil {
			return nil, sec, err
		}
		items = append(items, item{"message.eml", "message.eml", raw})
	} else {
		files, err := c.Attachments(ctx, "", in.ID)
		if err != nil {
			return nil, sec, err
		}
		for _, f := range files {
			items = append(items, item{guard.SafeName(f.Name), f.Name, f.Data})
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, sec, apperr.New(apperr.Internal, "the folder could not be created")
	}
	out := []savedFile{}
	for _, it := range items {
		name, p, err := writeNew(dir, it.name, it.data)
		if err != nil {
			return nil, sec, err
		}
		sum := sha256.Sum256(it.data)
		out = append(out, savedFile{Name: name, Original: it.original, Path: p, Size: len(it.data), SHA256: hex.EncodeToString(sum[:])})
	}
	return map[string]any{"files": out}, sec, nil
}

func (s *Server) mailProcessed(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Account json.RawMessage `json:"account"`
		ID      string          `json:"id"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	// account is the account name; a whole account object is accepted too.
	var name string
	var sec []string
	if err := json.Unmarshal(in.Account, &name); err != nil {
		var a mail.Account
		if err := json.Unmarshal(in.Account, &a); err != nil {
			return nil, nil, apperr.New(apperr.InvalidRequest, "account must be a name")
		}
		name, sec = a.Name, a.Secrets()
	}
	if in.ID == "" || strings.TrimSpace(name) == "" {
		return nil, sec, apperr.New(apperr.InvalidRequest, "account and id are required")
	}
	if err := s.Store.MarkProcessed(ctx, name, in.ID); err != nil {
		return nil, sec, dbErr(err)
	}
	return map[string]bool{"ok": true}, sec, nil
}

func (s *Server) mailSend(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Account     mail.Account `json:"account"`
		To          []string     `json:"to"`
		Cc          []string     `json:"cc"`
		Subject     string       `json:"subject"`
		Body        string       `json:"body"`
		Attachments []string     `json:"attachments"`
		ReplyToID   string       `json:"replyToId"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	sec := in.Account.Secrets()
	if len(in.To) == 0 {
		return nil, sec, apperr.New(apperr.InvalidRequest, "at least one recipient (to) is required")
	}
	var files []mail.File
	for _, p := range in.Attachments {
		abs, err := s.Guard.Resolve(p)
		if err != nil {
			return nil, sec, err
		}
		st, err := os.Stat(abs)
		if err != nil || st.IsDir() {
			return nil, sec, apperr.New(apperr.NotFound, "attachment file not found: "+filepath.Base(abs))
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, sec, apperr.New(apperr.Internal, "an attachment could not be read")
		}
		files = append(files, mail.File{Name: filepath.Base(abs), Data: data})
	}
	c, err := s.client(in.Account)
	if err != nil {
		return nil, sec, err
	}
	if err := c.Send(ctx, mail.SendRequest{To: in.To, Cc: in.Cc, Subject: in.Subject, Body: in.Body, Attachments: files, ReplyToID: in.ReplyToID}); err != nil {
		return nil, sec, err
	}
	return map[string]bool{"ok": true}, sec, nil
}

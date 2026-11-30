package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

type bankAccount struct{ Name, Number string }

type bankEntity struct {
	Entity   string
	Legal    string
	OrgID    string
	Accounts []bankAccount
}

func sheetRows(path, sheet string) ([]map[string]string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	var out []map[string]string
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			if i < len(r) {
				m[strings.TrimSpace(h)] = strings.TrimSpace(r[i])
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// loadEntities reads the bank account list (bankmaster.xlsx, sheet BankMaster) and, when present,
// the organisation ids of entities.xlsx.
func (s *Server) loadEntities() ([]bankEntity, error) {
	rows, err := sheetRows(filepath.Join(s.cfg.ConfigDir, "bankmaster.xlsx"), "BankMaster")
	if err != nil {
		return nil, fmt.Errorf("cannot read bankmaster.xlsx: %w", err)
	}
	var list []bankEntity
	idx := map[string]int{}
	for _, r := range rows {
		name := r["Entity"]
		if name == "" {
			continue
		}
		i, ok := idx[name]
		if !ok {
			list = append(list, bankEntity{Entity: name, Legal: r["LegalEntity"]})
			i = len(list) - 1
			idx[name] = i
		}
		list[i].Accounts = append(list[i].Accounts, bankAccount{r["BankAccountName"], r["BankAccountNumber"]})
	}
	if er, err := sheetRows(filepath.Join(s.cfg.ConfigDir, "entities.xlsx"), "Entities"); err == nil {
		for _, r := range er {
			if i, ok := idx[r["Entity"]]; ok {
				list[i].OrgID = r["OrgId"]
			}
		}
	}
	return list, nil
}

// entity returns the entity of the bank master or an apiError 404.
func (s *Server) entity(name string) (*bankEntity, error) {
	if name == "" {
		return nil, errf(400, "ENTITY_REQUIRED", "the entity is required")
	}
	list, err := s.loadEntities()
	if err != nil {
		return nil, errf(500, "CONFIG_UNREADABLE", "%v", err)
	}
	for i := range list {
		if list[i].Entity == name {
			return &list[i], nil
		}
	}
	return nil, errf(404, "ENTITY_NOT_FOUND", "entity %q is not in the bank master", name)
}

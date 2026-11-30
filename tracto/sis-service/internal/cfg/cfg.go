// Package cfg reads the configuration workbooks of the demo entities through the sheet service.
package cfg

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"tracto/sis-service/internal/xl"
)

// Reader reads all rows of a sheet of a workbook.
type Reader interface {
	ReadAll(ctx context.Context, path, sheet string) ([]xl.Row, error)
}

// Entity is one row of entities.xlsx.
type Entity struct {
	Name        string
	Mailbox     string // gmail or outlook
	MailFilter  string
	Layout      string // IN24 or AU15
	LegalEntity string
	OrgID       string
}

// Config is everything the flows read from the configuration folder.
type Config struct {
	Dir      string
	Entities []Entity
	Settings map[string]string
	aliases  map[string]map[string][]string // entity -> customer -> names and aliases
}

// Load reads entities.xlsx, the Settings sheet of masterconfig.xlsx and the alias workbook of each
// entity (a missing alias workbook gives no aliases).
func Load(ctx context.Context, r Reader, dir string) (*Config, error) {
	c := &Config{Dir: dir, Settings: map[string]string{}, aliases: map[string]map[string][]string{}}
	rows, err := r.ReadAll(ctx, filepath.Join(dir, "entities.xlsx"), "Entities")
	if err != nil {
		return nil, fmt.Errorf("entities.xlsx: %w", err)
	}
	for _, row := range rows {
		if strings.TrimSpace(row["Entity"]) == "" {
			continue
		}
		c.Entities = append(c.Entities, Entity{
			Name: strings.TrimSpace(row["Entity"]), Mailbox: strings.ToLower(strings.TrimSpace(row["Mailbox"])),
			MailFilter: strings.TrimSpace(row["MailFilter"]), Layout: strings.ToUpper(strings.TrimSpace(row["Layout"])),
			LegalEntity: strings.TrimSpace(row["LegalEntity"]), OrgID: strings.TrimSpace(row["OrgId"]),
		})
	}
	srows, err := r.ReadAll(ctx, filepath.Join(dir, "masterconfig.xlsx"), "Settings")
	if err != nil {
		return nil, fmt.Errorf("masterconfig.xlsx: %w", err)
	}
	for _, row := range srows {
		c.Settings[strings.TrimSpace(row["Key"])] = strings.TrimSpace(row["Value"])
	}
	for _, ent := range c.Entities {
		arows, err := r.ReadAll(ctx, filepath.Join(dir, "customer_alias_"+ent.Name+".xlsx"), "Alias")
		if err != nil {
			c.aliases[ent.Name] = map[string][]string{}
			continue
		}
		m := map[string][]string{}
		for _, row := range arows {
			name := strings.TrimSpace(row["CustomerName"])
			if name == "" {
				continue
			}
			if len(m[name]) == 0 {
				m[name] = append(m[name], name)
			}
			if a := strings.TrimSpace(row["Alias"]); a != "" {
				m[name] = append(m[name], a)
			}
		}
		c.aliases[ent.Name] = m
	}
	return c, nil
}

// Entity returns the named entity.
func (c *Config) Entity(name string) (Entity, bool) {
	for _, e := range c.Entities {
		if strings.EqualFold(e.Name, name) {
			return e, true
		}
	}
	return Entity{}, false
}

// Select returns the entities named, or all when names is empty. An unknown name is an error.
func (c *Config) Select(names []string) ([]Entity, error) {
	if len(names) == 0 {
		return c.Entities, nil
	}
	var out []Entity
	for _, n := range names {
		e, ok := c.Entity(n)
		if !ok {
			return nil, fmt.Errorf("unknown entity %q", n)
		}
		out = append(out, e)
	}
	return out, nil
}

// Receivers returns the report mail receivers.
func (c *Config) Receivers() []string {
	var out []string
	for p := range strings.SplitSeq(c.Settings["ReportReceivers"], ";") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Float returns a numeric setting or def.
func (c *Config) Float(key string, def float64) float64 {
	if v, err := strconv.ParseFloat(c.Settings[key], 64); err == nil {
		return v
	}
	return def
}

// Aliases returns, per customer name, the names and aliases of the entity's customers.
func (c *Config) Aliases(entity string) map[string][]string {
	if m, ok := c.aliases[entity]; ok {
		return m
	}
	return map[string][]string{}
}

// FindCustomer returns the customer whose name or alias appears in the text, or "".
func FindCustomer(aliases map[string][]string, text string) string {
	t := strings.ToLower(text)
	best, bestLen := "", 0
	for name, list := range aliases {
		for _, a := range list {
			if a = strings.ToLower(strings.TrimSpace(a)); a != "" && strings.Contains(t, a) && len(a) > bestLen {
				best, bestLen = name, len(a)
			}
		}
	}
	return best
}

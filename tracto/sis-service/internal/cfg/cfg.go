// Package cfg reads the configuration workbooks of the demo entities.
package cfg

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"tracto/sis-service/internal/xl"
)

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
}

// Load reads entities.xlsx and the Settings sheet of masterconfig.xlsx.
func Load(dir string) (*Config, error) {
	c := &Config{Dir: dir, Settings: map[string]string{}}
	_, rows, err := xl.ReadFirst(filepath.Join(dir, "entities.xlsx"), "")
	if err != nil {
		return nil, fmt.Errorf("entities.xlsx: %w", err)
	}
	for _, r := range rows {
		if strings.TrimSpace(r["Entity"]) == "" {
			continue
		}
		c.Entities = append(c.Entities, Entity{
			Name: strings.TrimSpace(r["Entity"]), Mailbox: strings.ToLower(strings.TrimSpace(r["Mailbox"])),
			MailFilter: strings.TrimSpace(r["MailFilter"]), Layout: strings.ToUpper(strings.TrimSpace(r["Layout"])),
			LegalEntity: strings.TrimSpace(r["LegalEntity"]), OrgID: strings.TrimSpace(r["OrgId"]),
		})
	}
	_, srows, err := xl.ReadFirst(filepath.Join(dir, "masterconfig.xlsx"), "Settings")
	if err != nil {
		return nil, fmt.Errorf("masterconfig.xlsx: %w", err)
	}
	for _, r := range srows {
		c.Settings[strings.TrimSpace(r["Key"])] = strings.TrimSpace(r["Value"])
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
	for _, p := range strings.Split(c.Settings["ReportReceivers"], ";") {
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

// Aliases returns, per customer name, the aliases from customer_alias_<entity>.xlsx. A missing
// workbook gives an empty map.
func (c *Config) Aliases(entity string) map[string][]string {
	out := map[string][]string{}
	_, rows, err := xl.ReadFirst(filepath.Join(c.Dir, "customer_alias_"+entity+".xlsx"), "")
	if err != nil {
		return out
	}
	for _, r := range rows {
		name := strings.TrimSpace(r["CustomerName"])
		if name == "" {
			continue
		}
		out[name] = append(out[name], name)
		if a := strings.TrimSpace(r["Alias"]); a != "" {
			out[name] = append(out[name], a)
		}
	}
	return out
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

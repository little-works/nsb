package core

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

//go:embed default-snippet.json
var DefaultSnippet string

type PortableSnippet struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Source  string   `json:"source"`
	Content string   `json:"content"`
	URL     string   `json:"url"`
	Headers []Header `json:"headers"`
	Hook    *string  `json:"hook"`
}

type PortableProfile struct {
	Name                string   `json:"name"`
	Snippets            []string `json:"snippets"`
	Hook                *string  `json:"hook"`
	UpdateIntervalHours *uint32  `json:"update_interval_hours"`
	UpdateCron          *string  `json:"update_cron"`
}

type Archive struct {
	Format   string            `json:"format"`
	Version  int               `json:"version"`
	Snippets []PortableSnippet `json:"snippets"`
	Profiles []PortableProfile `json:"profiles"`
}

func Export(c Config) Archive {
	a := Archive{Format: "nsb-portable-data", Version: 2, Snippets: []PortableSnippet{}, Profiles: []PortableProfile{}}
	for _, sn := range c.Snippets {
		a.Snippets = append(a.Snippets, PortableSnippet{sn.Key, sn.Name, sn.Source, sn.Content, sn.URL, sn.Headers, sn.Hook})
	}
	for _, p := range c.Profiles {
		names := []string{}
		for _, id := range p.Snippets {
			if sn, ok := c.Snippet(id); ok {
				names = append(names, sn.Name)
			}
		}
		a.Profiles = append(a.Profiles, PortableProfile{p.Name, names, p.Hook, p.UpdateIntervalHours, p.UpdateCron})
	}
	return a
}

type ImportReport struct {
	Added, Overwritten, Skipped int
	Issues                      []string
}

func Import(data []byte, current Config) (Config, ImportReport, error) {
	c := Clone(current)
	report := ImportReport{}
	var a Archive
	if e := json.Unmarshal(data, &a); e != nil {
		return c, report, e
	}
	if a.Format != "nsb-portable-data" || a.Version != 2 {
		return c, report, fmt.Errorf("unsupported archive format or version")
	}
	skip := func(name string, err error) {
		report.Skipped++
		report.Issues = append(report.Issues, name+": "+err.Error())
	}
	keys := map[string]bool{}
	for _, v := range c.Snippets {
		keys[v.Key] = true
	}
	for _, ps := range a.Snippets {
		sn := Snippet{ID: NewID(), Key: ps.Key, Name: ps.Name, Source: ps.Source, Content: ps.Content, URL: ps.URL, Headers: ps.Headers, Hook: ps.Hook, UpdatedAt: uint64(time.Now().Unix())}
		if sn.Source == "" {
			sn.Source = SourceLocal
		}
		if strings.TrimSpace(sn.Name) == "" {
			skip(sn.Name, fmt.Errorf("missing name"))
			continue
		}
		if e := sn.Validate(); e != nil {
			skip(sn.Name, e)
			continue
		}
		i := -1
		for j, v := range c.Snippets {
			if v.Name == sn.Name {
				i = j
				break
			}
		}
		if i < 0 {
			sn.Key = UniqueSnippetKey(sn.Key, sn.Name, keys)
			c.Snippets = append(c.Snippets, sn)
			report.Added++
		} else {
			sn.ID = c.Snippets[i].ID
			delete(keys, c.Snippets[i].Key)
			sn.Key = UniqueSnippetKey(sn.Key, sn.Name, keys)
			c.Snippets[i] = sn
			report.Overwritten++
		}
	}
	for _, pp := range a.Profiles {
		p := Profile{ID: NewID(), Name: pp.Name, Hook: pp.Hook, UpdateIntervalHours: pp.UpdateIntervalHours, UpdateCron: pp.UpdateCron}
		missing := false
		for _, name := range pp.Snippets {
			sn, ok := snippetByName(c.Snippets, name)
			if !ok {
				missing = true
				break
			}
			p.Snippets = append(p.Snippets, sn.ID)
		}
		if strings.TrimSpace(p.Name) == "" {
			skip(p.Name, fmt.Errorf("missing name"))
			continue
		}
		if missing || len(p.Snippets) == 0 {
			skip(p.Name, fmt.Errorf("missing snippets"))
			continue
		}
		if e := (Config{Snippets: c.Snippets, Profiles: []Profile{p}}).Validate(); e != nil {
			skip(p.Name, e)
			continue
		}
		i := -1
		for j, v := range c.Profiles {
			if v.Name == p.Name {
				i = j
				break
			}
		}
		if i < 0 {
			c.Profiles = append(c.Profiles, p)
			report.Added++
		} else {
			p.ID = c.Profiles[i].ID
			p.Revision = c.Profiles[i].Revision + 1
			c.Profiles[i] = p
			report.Overwritten++
		}
	}
	if e := c.Validate(); e != nil {
		return current, report, e
	}
	return c, report, nil
}

func snippetByName(snippets []Snippet, name string) (Snippet, bool) {
	for _, s := range snippets {
		if s.Name == name {
			return s, true
		}
	}
	return Snippet{}, false
}

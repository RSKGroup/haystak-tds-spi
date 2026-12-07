// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// legacy_views_oracle.json holds SQL Server 2022's own answers of sysobjects, syscolumns and sysindexes for tables of random shapes
// (generated against the oracle, one table at a time); each test table is built from its declaration and answered by the gateway's views.
type oracleSpec struct {
	Name    string `json:"name"`
	Columns []struct {
		Name     string `json:"name"`
		Decl     string `json:"decl"`
		Null     bool   `json:"null"`
		Identity bool   `json:"identity"`
		Default  string `json:"default"`
		Computed string `json:"computed"`
	} `json:"columns"`
	Indexes []struct {
		Name      string   `json:"name"`
		Cols      []string `json:"cols"`
		Unique    bool     `json:"unique"`
		Primary   bool     `json:"primary"`
		Clustered bool     `json:"clustered"`
	} `json:"indexes"`
	Oracle struct {
		O []map[string]any `json:"o"`
		C []map[string]any `json:"c"`
		I []map[string]any `json:"i"`
	} `json:"oracle"`
}

func loadOracleTables(t *testing.T) []oracleSpec {
	t.Helper()
	b, err := os.ReadFile("testdata/legacy_views_oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var specs []oracleSpec
	if err := json.Unmarshal(b, &specs); err != nil {
		t.Fatal(err)
	}
	return specs
}

func (s oracleSpec) table() catalog.Table {
	tb := catalog.Table{Name: s.Name}
	for _, c := range s.Columns {
		ty := systypes.FromDeclared(c.Decl)
		ty.Nullable = c.Null && c.Decl != "timestamp" // a timestamp is declared with no NULL clause and is NOT NULL
		tb.Columns = append(tb.Columns, catalog.Column{Name: c.Name, Type: ty, Default: c.Default, Identity: c.Identity, Computed: c.Computed})
	}
	// the indexes in the order of the ids SQL Server gave them
	indid := map[string]float64{}
	for _, r := range s.Oracle.I {
		if n, ok := r["name"].(string); ok {
			indid[n], _ = r["indid"].(float64)
		}
	}
	ixs := append(s.Indexes[:0:0], s.Indexes...)
	sort.SliceStable(ixs, func(a, b int) bool { return indid[ixs[a].Name] < indid[ixs[b].Name] })
	for _, ix := range ixs {
		tb.Indexes = append(tb.Indexes, catalog.Index{Name: ix.Name, Columns: ix.Cols, Unique: ix.Unique, Primary: ix.Primary, Clustered: ix.Clustered})
	}
	return tb
}

// rowsByKey is the rows of a view as maps of column name to value, keyed by the value of one column.
func rowsByKey(cols []catalog.Column, rows [][]any, key string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, r := range rows {
		m := map[string]any{}
		for i, c := range cols {
			m[c.Name] = r[i]
		}
		out[fmt.Sprint(m[key])] = m
	}
	return out
}

func sameValue(want, got any) bool {
	switch w := want.(type) {
	case nil:
		return got == nil
	case float64:
		switch g := got.(type) {
		case int64:
			return g == int64(w)
		case int:
			return int64(g) == int64(w)
		case bool:
			return g == (w != 0)
		}
		return false
	case string:
		if g, ok := got.([]byte); ok {
			raw, err := base64.StdEncoding.DecodeString(w)
			return err == nil && bytes.Equal(raw, g)
		}
		g, ok := got.(string)
		return ok && g == w
	}
	return fmt.Sprint(want) == fmt.Sprint(got)
}

// diffs collects what differs per column, with the first few examples.
type diffs struct {
	n   map[string]int
	ex  map[string][]string
	all int
}

func newDiffs() *diffs { return &diffs{n: map[string]int{}, ex: map[string][]string{}} }

func (d *diffs) add(col, msg string) {
	d.n[col]++
	d.all++
	if len(d.ex[col]) < 4 {
		d.ex[col] = append(d.ex[col], msg)
	}
}

func (d *diffs) report(t *testing.T, view string) {
	t.Helper()
	var names []string
	for k := range d.n {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		t.Errorf("%s.%s differs in %d rows, e.g. %s", view, k, d.n[k], strings.Join(d.ex[k], " ; "))
	}
}

func TestLegacyViewsAnswerAsSQLServerDoes(t *testing.T) {
	specs := loadOracleTables(t)
	var schema catalog.Schema
	for _, s := range specs {
		schema.Tables = append(schema.Tables, s.table())
	}
	oc, orows := sysobjectsRows(schema, nil)
	cc, crows := syscolumnsRows(schema, nil, nil)
	ic, irows := sysindexesRows(schema)
	objs := rowsByKey(oc, orows, "name")
	skip := map[string]bool{"crdate": true, "refdate": true, "id": true}
	dO, dC, dI := newDiffs(), newDiffs(), newDiffs()
	for _, s := range specs {
		names := map[float64]string{}
		for _, o := range s.Oracle.O {
			names[o["id"].(float64)] = o["name"].(string)
		}
		parentName := func(v any) string {
			f, _ := v.(float64)
			return names[f]
		}
		for _, w := range s.Oracle.O {
			name := w["name"].(string)
			g, ok := objs[name]
			if !ok {
				dO.add("(row)", fmt.Sprintf("%s: no row", name))
				continue
			}
			for k, wv := range w {
				if skip[k] {
					continue
				}
				if k == "parent_obj" {
					gp := ""
					for _, o := range orows {
						if o[1] == g["parent_obj"] {
							gp = o[0].(string)
						}
					}
					if parentName(wv) != gp {
						dO.add(k, fmt.Sprintf("%s: want %q got %q", name, parentName(wv), gp))
					}
					continue
				}
				if !sameValue(wv, g[k]) {
					dO.add(k, fmt.Sprintf("%s: want %v got %v", name, wv, g[k]))
				}
			}
		}
		// syscolumns
		byID := map[string]map[string]any{}
		for _, r := range crows {
			if r[1] == oid(s.Name) {
				m := map[string]any{}
				for i, c := range cc {
					m[c.Name] = r[i]
				}
				byID[fmt.Sprint(m["colid"])] = m
			}
		}
		if len(byID) != len(s.Oracle.C) {
			dC.add("(rows)", fmt.Sprintf("%s: want %d columns got %d", s.Name, len(s.Oracle.C), len(byID)))
		}
		for _, w := range s.Oracle.C {
			g := byID[fmt.Sprint(w["colid"])]
			if g == nil {
				continue
			}
			decl := s.Columns[int(w["colid"].(float64))-1]
			for k, wv := range w {
				if k == "id" {
					continue
				}
				if k == "cdefault" {
					if gi, _ := g[k].(int64); (wv.(float64) != 0) != (gi != 0) {
						dC.add(k, fmt.Sprintf("%s.%s: want %v got %v", s.Name, decl.Name, wv, g[k]))
					}
					continue
				}
				if !sameValue(wv, g[k]) {
					dC.add(k, fmt.Sprintf("%s.%s %s null=%v: want %v got %v", s.Name, decl.Name, decl.Decl, decl.Null, wv, g[k]))
				}
			}
		}
		// sysindexes
		ix := map[string]map[string]any{}
		for _, r := range irows {
			if r[0] == oid(s.Name) {
				m := map[string]any{}
				for i, c := range ic {
					m[c.Name] = r[i]
				}
				ix[fmt.Sprint(m["indid"])] = m
			}
		}
		if len(ix) != len(s.Oracle.I) {
			dI.add("(rows)", fmt.Sprintf("%s: want %d rows got %d", s.Name, len(s.Oracle.I), len(ix)))
		}
		for _, w := range s.Oracle.I {
			g := ix[fmt.Sprint(w["indid"])]
			if g == nil {
				continue
			}
			for k, wv := range w {
				if k == "id" {
					continue
				}
				if !sameValue(wv, g[k]) {
					dI.add(k, fmt.Sprintf("%s indid %v: want %v got %v", s.Name, w["indid"], wv, g[k]))
				}
			}
		}
	}
	dO.report(t, "sysobjects")
	dC.report(t, "syscolumns")
	dI.report(t, "sysindexes")
}

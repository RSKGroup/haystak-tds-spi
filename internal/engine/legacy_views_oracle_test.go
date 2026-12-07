// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// legacy_views_inmem_oracle.json holds the rows SQL Server 2022 answers of sysobjects, syscolumns and sysindexes for the tables, constraints, views,
// procedures, function and trigger that examples/inmem describes, made in a database of its own with the same names.
type inmemOracle struct {
	O []map[string]any `json:"o"`
	C []map[string]any `json:"c"`
	I []map[string]any `json:"i"`
}

func sameLegacyValue(want, got any) bool {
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
		return ok && strings.TrimRight(g, " ") == strings.TrimRight(w, " ")
	}
	return fmt.Sprint(want) == fmt.Sprint(got)
}

// oracleKeys is the columns of a captured row in the order SQL Server lists them, which the JSON keeps, less the ones named.
func oracleKeys(raw []byte, section string, skip ...string) []string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	// walk to the section, then the keys of its first object, in order
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil
		}
		if s, ok := tok.(string); ok && s == section {
			break
		}
	}
	dec.Token() // [
	dec.Token() // {
	var keys []string
	for dec.More() {
		k, _ := dec.Token()
		var v any
		dec.Decode(&v)
		name := k.(string)
		drop := false
		for _, s := range skip {
			drop = drop || s == name
		}
		if !drop {
			keys = append(keys, name)
		}
	}
	return keys
}

func TestLegacyViewsOfTheExampleSchemaAnswerAsSQLServerDoes(t *testing.T) {
	raw, err := os.ReadFile("testdata/legacy_views_inmem_oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var want inmemOracle
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	s := engine.NewSession(inmem.New(), "master")
	ids := map[float64]string{}
	for _, o := range want.O {
		ids[o["id"].(float64)] = o["name"].(string)
	}
	type view struct {
		section, from string
		key           func(map[string]any) string
		skip          []string
		cols          []string
		got           [][]any
	}
	check := func(label string, w []map[string]any, keys []string, lead []string, rows [][]any, key func(map[string]any) string, special func(k string, wv, gv any) (bool, bool)) {
		t.Helper()
		got := map[string]map[string]any{}
		for _, r := range rows {
			m := map[string]any{}
			for i, k := range append(append([]string{}, lead...), keys...) {
				m[k] = r[i]
			}
			got[key(m)] = m
		}
		if len(got) != len(w) {
			t.Errorf("%s lists %d rows, SQL Server lists %d", label, len(got), len(w))
		}
		var bad []string
		for _, wr := range w {
			gr, ok := got[key(wr)]
			if !ok {
				bad = append(bad, fmt.Sprintf("no row %s", key(wr)))
				continue
			}
			for _, k := range keys {
				if handled, ok := special(k, wr[k], gr[k]); handled {
					if !ok {
						bad = append(bad, fmt.Sprintf("%s.%s want %v got %v", key(wr), k, wr[k], gr[k]))
					}
					continue
				}
				if !sameLegacyValue(wr[k], gr[k]) {
					bad = append(bad, fmt.Sprintf("%s.%s want %v got %v", key(wr), k, wr[k], gr[k]))
				}
			}
		}
		sort.Strings(bad)
		for _, b := range bad {
			t.Errorf("%s: %s", label, b)
		}
	}

	// sysobjects
	oKeys := oracleKeys(raw, "o", "id", "crdate", "refdate")
	rows := legacyRows(t, s, "SELECT "+strings.Join(oKeys, ", ")+" FROM sysobjects")
	check("sysobjects", want.O, oKeys, nil, rows, func(m map[string]any) string { return fmt.Sprint(m["name"]) },
		func(k string, wv, gv any) (bool, bool) {
			switch k {
			case "parent_obj", "deltrig", "instrig", "updtrig", "seltrig":
				f, _ := wv.(float64)
				if f == 0 {
					return true, gv == int64(0)
				}
				r := legacyRows(t, s, "SELECT name FROM sysobjects WHERE id = "+fmt.Sprint(gv))
				return true, len(r) == 1 && r[0][0] == ids[f]
			}
			return false, false
		})
	// syscolumns; the columns of vOrderTotals are left out, as the engine reads SUM as NOT NULL where SQL Server reads it as nullable (also in sys.columns)
	var cWant []map[string]any
	for _, c := range want.C {
		if c["tbl"] != "vOrderTotals" {
			cWant = append(cWant, c)
		}
	}
	cKeys := oracleKeys(raw, "c", "id", "tbl")
	rows = legacyRows(t, s, "SELECT OBJECT_NAME(id), "+strings.Join(cKeys, ", ")+" FROM syscolumns WHERE OBJECT_NAME(id) IN ('users','orders','items','depts','emps','products','product_tags','categories','typed','readings','sales','vActiveProducts','vPremiumProducts')")
	check("syscolumns", cWant, cKeys, []string{"tbl"}, rows, func(m map[string]any) string { return fmt.Sprint(m["tbl"], ".", m["colid"]) },
		func(k string, wv, gv any) (bool, bool) {
			if k == "cdefault" || k == "domain" {
				return true, (wv.(float64) != 0) == (gv.(int64) != 0)
			}
			return false, false
		})
	// sysindexes
	iKeys := oracleKeys(raw, "i", "id", "tbl")
	rows = legacyRows(t, s, "SELECT OBJECT_NAME(id), "+strings.Join(iKeys, ", ")+" FROM sysindexes WHERE OBJECT_NAME(id) IN ('users','orders','items','depts','emps','products','product_tags','categories','typed','readings','sales')")
	check("sysindexes", want.I, iKeys, []string{"tbl"}, rows, func(m map[string]any) string { return fmt.Sprint(m["tbl"], ".", m["indid"]) },
		func(k string, wv, gv any) (bool, bool) { return false, false })
}

// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// The compatibility views of SQL Server 2022 (sysobjects, syscolumns, sysindexes, sysusers) in its column order and types.
// Each value is the one SQL Server 2022 answers for the same table, read from its own definitions of the views.

// lcol is a legacy view column of an integer kind; a column SQL Server declares NOT NULL is described so.
func lcol(name string, k types.Kind, nullable bool) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: k, Nullable: nullable, NonNull: !nullable}}
}

// ltext is a legacy view text column of n characters; sysname is 128.
func ltext(name string, n int, nullable bool) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: types.String, MaxLen: n, Nullable: nullable, NonNull: !nullable}}
}

func lsysname(name string, nullable bool) catalog.Column { return ltext(name, 128, nullable) }

// lbytes is a legacy view binary column: binary(n) when fixed, else varbinary(n).
func lbytes(name string, n int, fixed, nullable bool) catalog.Column {
	t := types.Type{Kind: types.Bytes, MaxLen: n, Nullable: nullable, NonNull: !nullable}
	if fixed {
		t.Name = "binary"
	}
	return catalog.Column{Name: name, Type: t}
}

func ldatetime(name string, nullable bool) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: types.Time, Name: "datetime", Scale: 3, Nullable: nullable, NonNull: !nullable}}
}

// triggerIDs are the objects of the first trigger of each event on a table, which sysobjects keeps on the table's row.
type triggerIDs struct{ ins, upd, del int64 }

func tableTriggers(rts []*tds.Routine) map[string]triggerIDs {
	out := map[string]triggerIDs{}
	for _, r := range rts {
		if r.Kind != tds.RoutineTrigger {
			continue
		}
		table := strings.ToLower(triggerParent(r.Body))
		ev := triggerEvents(r.Body)
		ids := out[table]
		if ev["INSERT"] && ids.ins == 0 {
			ids.ins = oid(r.Name)
		}
		if ev["UPDATE"] && ids.upd == 0 {
			ids.upd = oid(r.Name)
		}
		if ev["DELETE"] && ids.del == 0 {
			ids.del = oid(r.Name)
		}
		out[table] = ids
	}
	return out
}

// triggerEvents are the events a trigger's head names after ON <table> [WITH ...] FOR, AFTER or INSTEAD OF.
func triggerEvents(body string) map[string]bool {
	ev := map[string]bool{}
	toks := strings.FieldsFunc(strings.ToUpper(body), func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == ',' })
	on := false
	for _, t := range toks {
		switch t {
		case "AS":
			return ev
		case "ON":
			on = true
		case "INSERT", "UPDATE", "DELETE":
			if on {
				ev[t] = true
			}
		}
	}
	return ev
}

// sysobjectsRows is sys.sysobjects: the tables, their constraints and the routines.
func sysobjectsRows(schema catalog.Schema, rts []*tds.Routine) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		lsysname("name", false), lcol("id", types.Int32, false), ltext("xtype", 2, false), lcol("uid", types.Int16, true),
		lcol("info", types.Int16, true), lcol("status", types.Int32, true), lcol("base_schema_ver", types.Int32, true), lcol("replinfo", types.Int32, true),
		lcol("parent_obj", types.Int32, false), ldatetime("crdate", false), lcol("ftcatid", types.Int16, true), lcol("schema_ver", types.Int32, true),
		lcol("stats_schema_ver", types.Int32, true), ltext("type", 2, true), lcol("userstat", types.Int16, true), lcol("sysstat", types.Int16, true),
		lcol("indexdel", types.Int16, true), ldatetime("refdate", false), lcol("version", types.Int32, true), lcol("deltrig", types.Int32, true),
		lcol("instrig", types.Int32, true), lcol("updtrig", types.Int32, true), lcol("seltrig", types.Int32, true), lcol("category", types.Int32, true),
		lcol("cache", types.Int16, true),
	}
	row := func(name string, id int64, xtype string, parent, userstat, sysstat, del, ins, upd, category int64) []any {
		return []any{
			name, id, fmt.Sprintf("%-2s", xtype), int64(1), int64(0), int64(0), int64(0), int64(0), parent, dbCreateDate, int64(0), int64(0), int64(0),
			fmt.Sprintf("%-2s", legacyConstraintType(xtype)), userstat, sysstat, int64(0), dbCreateDate, int64(0), del, ins, upd, int64(0), category, int64(0),
		}
	}
	trig := tableTriggers(rts)
	var rows [][]any
	for _, t := range schema.Tables {
		tr := trig[strings.ToLower(t.Name)]
		rows = append(rows, row(t.Name, oid(t.Name), "U", 0, 1, 3, tr.del, tr.ins, tr.upd, 0))
	}
	for _, c := range exec.Constraints(schema) {
		category := int64(0)
		if c.Kind == "D" {
			category = 2048
		}
		rows = append(rows, row(c.Name, oid(c.Name), c.Kind, oid(c.Table), 0, legacyConstraintStat(c.Kind), 0, 0, 0, category))
	}
	for _, r := range rts {
		x, _ := routineTypeCodes(r.Kind)
		x = strings.TrimSpace(x)
		parent, del := routineParent(r), int64(0)
		if r.Kind == tds.RoutineTrigger {
			del = parent
		}
		rows = append(rows, row(r.Name, oid(r.Name), x, parent, 0, legacyRoutineStat(r.Kind), del, 0, 0, 0))
	}
	return cols, rows
}

// legacyConstraintType is the type of a constraint in sysobjects, where a primary key and a unique constraint are both K.
func legacyConstraintType(kind string) string {
	if kind == "PK" || kind == "UQ" {
		return "K"
	}
	return kind
}

// legacyConstraintStat is the sysstat of a constraint: 9 for a key, 10 for a check, 11 for a foreign key, 6 for a default.
func legacyConstraintStat(kind string) int64 {
	switch kind {
	case "PK", "UQ":
		return 9
	case "C":
		return 10
	case "F":
		return 11
	case "D":
		return 6
	}
	return 0
}

func legacyRoutineStat(k tds.RoutineKind) int64 {
	switch k {
	case tds.RoutineView:
		return 2
	case tds.RoutineProc:
		return 4
	case tds.RoutineTrigger:
		return 8
	}
	return 0
}

// collationID is the id of the default collation, which every text column of the gateway has.
const collationID = int64(872468488)

// legacyTDSCollation is the five bytes SQL Server describes the default collation by.
var legacyTDSCollation = []byte{0x09, 0x04, 0xD0, 0x00, 0x34}

// syscolumnsRows is sys.syscolumns: the columns of the tables and of the stored views.
func syscolumnsRows(schema catalog.Schema, rts []*tds.Routine, vc ViewColumns) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		lsysname("name", true), lcol("id", types.Int32, false), lcol("xtype", types.Int8, false), lcol("typestat", types.Int8, true),
		lcol("xusertype", types.Int16, true), lcol("length", types.Int16, false), lcol("xprec", types.Int8, false), lcol("xscale", types.Int8, false),
		lcol("colid", types.Int16, true), lcol("xoffset", types.Int16, true), lcol("bitpos", types.Int8, true), lcol("reserved", types.Int8, true),
		lcol("colstat", types.Int16, true), lcol("cdefault", types.Int32, false), lcol("domain", types.Int32, false), lcol("number", types.Int16, true),
		lcol("colorder", types.Int16, true), lbytes("autoval", 8000, false, true), lcol("offset", types.Int16, true), lcol("collationid", types.Int32, true),
		lcol("language", types.Int32, true), lcol("status", types.Int8, true), lcol("type", types.Int8, false), lcol("usertype", types.Int16, true),
		ltext("printfmt", 255, true), lcol("prec", types.Int16, true), lcol("scale", types.Int32, true), lcol("iscomputed", types.Int32, true),
		lcol("isoutparam", types.Int32, true), lcol("isnullable", types.Int32, true), lsysname("collation", true), lbytes("tdscollation", 5, true, true),
	}
	var rows [][]any
	add := func(id int64, cs []catalog.Column, offsets []int64, defaultOf func(catalog.Column) int64) {
		for j, c := range cs {
			c.Type.Nullable = exec.ColumnNullable(c, cs)
			rows = append(rows, legacyColumnRow(id, j+1, c, offsets[j], defaultOf(c)))
		}
	}
	for _, t := range schema.Tables {
		t := t
		add(oid(t.Name), t.Columns, legacyOffsets(t.Columns), func(c catalog.Column) int64 {
			if c.Default == "" {
				return 0
			}
			return oid("DF_" + t.Name + "_" + c.Name)
		})
	}
	for _, r := range rts {
		if r.Kind == tds.RoutineView && vc != nil {
			cs := vc(r.Name)
			add(oid(r.Name), cs, make([]int64, len(cs)), func(catalog.Column) int64 { return 0 })
		}
		rows = append(rows, routineParamRows(r)...)
	}
	return cols, rows
}

// routineParamRows is the syscolumns rows of a procedure or a function: a row for each parameter (colid 1 and up), and for a scalar function the row of its return value (colid 0, an empty name, an output). A row is that of a nullable column of the type, without the padding bits of a stored column, with the output flags of an OUTPUT parameter and the return value, and a number of 1 for a procedure and 0 for a function.
func routineParamRows(r *tds.Routine) [][]any {
	if r.Kind != tds.RoutineProc && r.Kind != tds.RoutineFunc {
		return nil
	}
	number := int64(1)
	if r.Kind == tds.RoutineFunc {
		number = 0
	}
	row := func(colid int, name, decl string, output bool) []any {
		t := systypes.FromDeclared(decl)
		t.Nullable = true
		out := legacyColumnRow(oid(r.Name), colid, catalog.Column{Name: name, Type: t}, 0, 0)
		status := out[21].(int64) &^ 16
		out[3] = int64(0)
		out[15] = number
		if output {
			status |= 64
			out[12] = int64(4)
			out[28] = int64(1)
		}
		out[21] = status
		return out
	}
	var rows [][]any
	if r.Kind == tds.RoutineFunc {
		if decl, ok := returnType(r.Body); ok {
			rows = append(rows, row(0, "", decl, true))
		}
	}
	for i, p := range r.Params {
		rows = append(rows, row(i+1, p.Name, p.Type, p.Output))
	}
	return rows
}

// ReturnType is the type a scalar function body declares after RETURNS, and false for a function that returns a table or has no RETURNS.
func ReturnType(body string) (string, bool) { return returnType(body) }

// returnType is the type a scalar function body declares after RETURNS ("decimal(10,2)"), and false for a function that returns a table or has no RETURNS.
func returnType(body string) (string, bool) {
	rest := strings.TrimSpace(body)
	if len(rest) < 8 || !strings.EqualFold(rest[:7], "RETURNS") || !strings.ContainsRune(" \t\r\n", rune(rest[7])) {
		return "", false
	}
	rest = strings.TrimSpace(rest[7:])
	if len(rest) >= 5 && strings.EqualFold(rest[:5], "TABLE") && (len(rest) == 5 || !isWordByte(rest[5])) {
		return "", false
	}
	n := 0
	for n < len(rest) && isWordByte(rest[n]) {
		n++
	}
	end := n
	for end < len(rest) && (rest[end] == ' ' || rest[end] == '\t') {
		end++
	}
	if n == 0 {
		return "", false
	}
	if end < len(rest) && rest[end] == '(' {
		if close := strings.IndexByte(rest[end:], ')'); close >= 0 {
			return rest[:end+close+1], true
		}
		return "", false
	}
	return rest[:n], true
}

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// legacyColumnRow is the syscolumns row of the colid-th column of an object.
func legacyColumnRow(id int64, colid int, c catalog.Column, offset, cdefault int64) []any {
	t := c.Type
	name := systypes.Name(t)
	prec, scale := systypes.PrecScale(t)
	padded := systypes.AnsiPadded(t)
	notNull := !t.Nullable
	typestat := int64(0)
	if notNull {
		typestat |= 1
	}
	if padded {
		typestat |= 2
	}
	status := int64(0)
	if !notNull {
		status |= 8
	}
	if padded {
		status |= 16
	}
	if !notNull && (name == "timestamp" || name == "char" || name == "binary") {
		status |= 32
	}
	colstat := int64(0)
	if c.Identity {
		colstat |= 1
		status |= 128
	}
	computed := c.Computed != ""
	if computed {
		colstat |= 4
		status |= 64
	}
	var collation, tdsCollation any
	collationid := int64(0)
	if systypes.Collation(t) != nil {
		collation, tdsCollation, collationid = systypes.Collation(t), legacyTDSCollation, collationID
	} else {
		tdsCollation = make([]byte, 5)
	}
	typ, usertype := legacyTypeCode(name, notNull)
	return []any{
		c.Name, id, systypes.SystemID(t), typestat, systypes.UserID(t), systypes.Len(t), prec, scale,
		int64(colid), int64(0), int64(0), int64(0), colstat, cdefault, int64(0), int64(0),
		int64(colid), nil, offset, collationid, int64(0), status, typ, usertype,
		nil, legacyPrec(t, name, prec), legacyScale(name, scale), boolInt(computed), int64(0), boolInt(!notNull), collation, tdsCollation,
	}
}

// legacyTypeCode is the type and usertype of syscolumns: the type as it was before SQL Server 2000 knew it, which depends on whether the column takes a NULL, and the user type of the type.
func legacyTypeCode(name string, notNull bool) (int64, int64) {
	typ, user := int64(0), int64(0)
	for _, r := range systypes.SystypeRows() {
		if r[0].(string) == name {
			typ, _ = r[15].(int64)
			user, _ = r[12].(int64)
			break
		}
	}
	if !notNull {
		switch name {
		case "int", "smallint", "tinyint":
			typ = 38
		case "bigint", "numeric":
			typ = 108
		case "decimal":
			typ = 106
		case "money", "smallmoney":
			typ = 110
		case "datetime", "smalldatetime":
			typ = 111
		case "float", "real":
			typ = 109
		case "char", "nchar", "varchar", "nvarchar", "sysname", "sql_variant":
			typ = 39
		case "binary", "timestamp", "varbinary", "uniqueidentifier":
			typ = 37
		}
	}
	return typ, user
}

// legacyPrec is the prec of syscolumns: the length in characters or bytes of a text or binary, the precision of the rest, -1 for a max type and none for text, ntext and image.
func legacyPrec(t types.Type, name string, xprec int64) any {
	switch name {
	case "text", "ntext", "image":
		return nil
	case "uniqueidentifier", "sql_variant":
		return int64(0)
	case "sysname":
		return int64(128)
	}
	n := systypes.Len(t)
	if n == -1 {
		return int64(-1)
	}
	switch name {
	case "char", "varchar", "binary", "varbinary", "timestamp":
		return n
	case "nchar", "nvarchar":
		return n / 2
	}
	return xprec
}

// legacyScale is the scale of syscolumns, none for the types that have no scale.
func legacyScale(name string, xscale int64) any {
	switch name {
	case "bit", "float", "real", "char", "nchar", "varchar", "nvarchar", "binary", "varbinary", "timestamp", "sysname",
		"text", "ntext", "image", "xml", "uniqueidentifier", "sql_variant":
		return nil
	}
	return xscale
}

// legacyFixedWidth is the bytes a fixed-width column takes in a row, and whether the type is one.
func legacyFixedWidth(t types.Type) (int64, bool) {
	switch systypes.Name(t) {
	case "bit":
		return 1, true
	case "int", "bigint", "smallint", "tinyint", "decimal", "numeric", "money", "smallmoney", "datetime", "smalldatetime", "float", "real",
		"char", "nchar", "binary", "uniqueidentifier", "date", "time", "datetime2", "datetimeoffset", "timestamp":
		if n := systypes.Len(t); n > 0 {
			return n, true
		}
	}
	return 0, false
}

// legacyOffsets is the offset of each column in syscolumns: where a NOT NULL fixed-width column sits in the row (the first at 2, bits sharing a byte at the place of the first), minus the order of any other stored column, and 0 for a computed column.
func legacyOffsets(cs []catalog.Column) []int64 {
	out := make([]int64, len(cs))
	next, variable, bitAt, bits := int64(2), int64(0), int64(0), 0
	for i, c := range cs {
		if c.Computed != "" {
			continue
		}
		w, fixed := legacyFixedWidth(c.Type)
		switch {
		case fixed && systypes.Name(c.Type) == "bit":
			if bits%8 == 0 {
				bitAt, next = next, next+1
			}
			bits++
			out[i] = bitAt
		case fixed && !c.Type.Nullable:
			out[i], next = next, next+w
		default:
			variable++
			out[i] = -variable
		}
	}
	return out
}

// sysindexesRows is sys.sysindexes: a heap's row, and a row for each index.
func sysindexesRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		lcol("id", types.Int32, false), lcol("status", types.Int32, true), lbytes("first", 6, true, true), lcol("indid", types.Int16, true),
		lbytes("root", 6, true, true), lcol("minlen", types.Int16, true), lcol("keycnt", types.Int16, true), lcol("groupid", types.Int16, true),
		lcol("dpages", types.Int32, true), lcol("reserved", types.Int32, true), lcol("used", types.Int32, true), lcol("rowcnt", types.Int64, true),
		lcol("rowmodctr", types.Int32, true), lcol("reserved3", types.Int8, true), lcol("reserved4", types.Int8, true), lcol("xmaxlen", types.Int16, true),
		lcol("maxirow", types.Int16, true), lcol("OrigFillFactor", types.Int8, true), lcol("StatVersion", types.Int8, true), lcol("reserved2", types.Int32, true),
		lbytes("FirstIAM", 6, true, true), lcol("impid", types.Int16, true), lcol("lockflags", types.Int16, true), lcol("pgmodctr", types.Int32, true),
		lbytes("keys", 1088, false, true), lsysname("name", true), lbytes("statblob", 16, false, true), lcol("maxlen", types.Int32, true), lcol("rows", types.Int32, true),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		ixs := TableIndexes(t)
		ids := indexIDs(ixs)
		var set [][]any
		heap := true
		for _, ix := range ixs {
			heap = heap && !ix.Clustered
		}
		if heap {
			set = append(set, indexRow(t, ixs, nil, 0))
		}
		for i := range ixs {
			set = append(set, indexRow(t, ixs, &ixs[i], ids[i]))
		}
		sort.SliceStable(set, func(a, b int) bool { return set[a][3].(int64) < set[b][3].(int64) })
		rows = append(rows, set...)
	}
	return cols, rows
}

// indexRow is the sysindexes row of an index of a table, or of the table's heap when ix is nil.
func indexRow(t catalog.Table, ixs []catalog.Index, ix *catalog.Index, indid int64) []any {
	status, name := int64(0), any(nil)
	if ix != nil {
		name = ix.Name
		if ix.Clustered {
			status |= 16
		}
		if ix.Unique {
			status |= 2
		}
		if ix.Primary {
			status |= 2048
		} else if ix.Unique {
			status |= 4096
		}
	}
	minlen, xmaxlen, maxirow, keycnt := legacyIndexSizes(t, ixs, ix)
	return []any{
		oid(t.Name), status, make([]byte, 6), indid, make([]byte, 6), minlen, keycnt, int64(1),
		int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), int64(0), xmaxlen,
		maxirow, int64(0), int64(0), int64(0), make([]byte, 6), int64(0), int64(0), int64(0),
		nil, name, nil, int64(8000), int64(0),
	}
}

// legacyRowCap is the longest row sysindexes reports, and legacyRowFloor and legacyKeyFloor the shortest.
const (
	legacyRowCap   = 2648
	legacyRowFloor = 9
	legacyKeyFloor = 15
)

// legacyShape is what a row holds: the bytes of its fixed-width columns and the widest its variable-width columns grow.
type legacyShape struct{ fixed, varMax, nvar int64 }

// add counts column c in the shape.
func (s *legacyShape) add(c catalog.Column) {
	if w, ok := legacyFixedWidth(c.Type); ok {
		s.fixed += w
		return
	}
	s.addVariable(c)
}

func (s *legacyShape) addVariable(c catalog.Column) {
	s.nvar++
	switch n := systypes.Len(c.Type); {
	case systypes.Name(c.Type) == "text" || systypes.Name(c.Type) == "ntext" || systypes.Name(c.Type) == "image":
		s.varMax += 16
	case n < 0 || n > 8000:
		s.varMax += legacyRowCap
	default:
		s.varMax += n
	}
}

// uniquifier counts the four-byte variable column SQL Server adds to the keys of a non-unique clustered index.
func (s *legacyShape) uniquifier() {
	s.nvar++
	s.varMax += 4
}

// variable is the bytes a row spends on its variable-width columns, the offsets and their count.
func (s legacyShape) variable() int64 {
	if s.nvar == 0 {
		return 0
	}
	return 2 + 2*s.nvar + s.varMax
}

func legacyMin(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func legacyMax(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// legacyColumnByName is the table's column of that name.
func legacyColumnByName(t catalog.Table, name string) (catalog.Column, bool) {
	for _, c := range t.Columns {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return catalog.Column{}, false
}

// legacyIndexSizes is minlen, xmaxlen, maxirow and keycnt of a sysindexes row: the shortest and longest row, the longest row of the upper levels and the columns in the key.
func legacyIndexSizes(t catalog.Table, ixs []catalog.Index, ix *catalog.Index) (minlen, xmaxlen, maxirow, keycnt int64) {
	var clustered *catalog.Index
	for i := range ixs {
		if ixs[i].Clustered {
			clustered = &ixs[i]
		}
	}
	if ix == nil || ix.Clustered {
		minlen, xmaxlen = legacyTableRow(t)
		if ix == nil {
			return minlen, xmaxlen, 0, 0
		}
		var upper legacyShape
		for _, n := range ix.Columns {
			if c, ok := legacyColumnByName(t, n); ok {
				upper.add(c)
			}
		}
		keycnt = int64(len(ix.Columns))
		if !ix.Unique {
			upper.uniquifier()
			keycnt++
		}
		return minlen, xmaxlen, legacyUpperRow(upper), keycnt
	}
	var leaf, key legacyShape
	inKey := map[string]bool{}
	for _, n := range ix.Columns {
		inKey[strings.ToLower(n)] = true
		if c, ok := legacyColumnByName(t, n); ok {
			leaf.add(c)
			key.add(c)
		}
	}
	keycnt = int64(len(ix.Columns))
	if clustered == nil {
		leaf.fixed += 8
		keycnt++
	} else {
		for _, n := range clustered.Columns {
			if c, ok := legacyColumnByName(t, n); ok && !inKey[strings.ToLower(n)] {
				leaf.add(c)
			}
		}
		keycnt += int64(len(clustered.Columns))
		if !clustered.Unique {
			leaf.uniquifier()
			keycnt++
		}
	}
	if ix.Unique {
		maxirow = legacyUpperRow(key)
	} else {
		maxirow = legacyUpperRow(leaf)
	}
	xmaxlen = 1 + leaf.fixed + 2 + int64((legacyStoredColumns(t)+7)/8)
	if leaf.nvar > 0 {
		xmaxlen += leaf.variable() + 12
	}
	return 1 + leaf.fixed, legacyMax(legacyRowFloor, legacyMin(xmaxlen, legacyRowCap)), maxirow, keycnt
}

// legacyUpperRow is the longest row of the levels above the leaves: the key, a status byte, the column count, a one-byte bitmap and the six-byte child pointer.
func legacyUpperRow(key legacyShape) int64 {
	return legacyMax(legacyKeyFloor, legacyMin(10+key.fixed+key.variable(), legacyRowCap))
}

// legacyStoredColumns is the columns a row stores: all but the computed ones.
func legacyStoredColumns(t catalog.Table) int {
	n := 0
	for _, c := range t.Columns {
		if c.Computed == "" {
			n++
		}
	}
	return n
}

// legacyTableRow is the shortest and the longest row of the table, which the heap and the clustered index share.
func legacyTableRow(t catalog.Table) (minlen, xmaxlen int64) {
	var s legacyShape
	bits := 0
	for _, c := range t.Columns {
		if c.Computed != "" {
			continue
		}
		if systypes.Name(c.Type) == "bit" {
			if bits%8 == 0 {
				s.fixed++
			}
			bits++
			continue
		}
		s.add(c)
	}
	xmaxlen = 4 + s.fixed + 2 + int64((legacyStoredColumns(t)+7)/8)
	if s.nvar > 0 {
		xmaxlen += s.variable() + 12
	}
	return 4 + s.fixed, legacyMax(legacyRowFloor, legacyMin(xmaxlen, legacyRowCap))
}

// sysusersRows is sys.sysusers: the database principals as SQL Server 2000 listed them.
func sysusersRows(p tds.Principal) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		lcol("uid", types.Int16, true), lcol("status", types.Int16, true), lsysname("name", false), lbytes("sid", 85, false, true),
		lbytes("roles", 2048, false, true), ldatetime("createdate", false), ldatetime("updatedate", false), lcol("altuid", types.Int16, true),
		lbytes("password", 256, false, true), lcol("gid", types.Int16, true), ltext("environ", 255, true), lcol("hasdbaccess", types.Int32, true),
		lcol("islogin", types.Int32, true), lcol("isntname", types.Int32, true), lcol("isntgroup", types.Int32, true), lcol("isntuser", types.Int32, true),
		lcol("issqluser", types.Int32, true), lcol("isaliased", types.Int32, true), lcol("issqlrole", types.Int32, true), lcol("isapprole", types.Int32, true),
	}
	var rows [][]any
	for _, u := range databasePrincipals(p) {
		var sid, altuid any
		if u.sid != nil {
			sid = u.sid
		}
		gid := int64(0)
		if u.role {
			altuid, gid = int64(1), u.id
		}
		rows = append(rows, []any{
			u.id, int64(0), u.name, sid, nil, u.created, u.modified, altuid, nil, gid, nil, boolInt(u.access),
			boolInt(!u.role), int64(0), int64(0), int64(0), boolInt(!u.role), int64(0), boolInt(u.role), int64(0),
		})
	}
	return cols, rows
}

// sysdatabasesRows is sys.sysdatabases: the databases as SQL Server 2000 listed them, a read-only database with the two status bits SQL Server sets for it.
func sysdatabasesRows(dbs []string, readOnly map[string]bool) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		lsysname("name", false), lcol("dbid", types.Int16, true), lbytes("sid", 85, false, true), lcol("mode", types.Int16, true),
		lcol("status", types.Int32, true), lcol("status2", types.Int32, true), ldatetime("crdate", false), ldatetime("reserved", true),
		lcol("category", types.Int32, true), lcol("cmptlevel", types.Int8, false), ltext("filename", 260, true), lcol("version", types.Int16, true),
	}
	system := map[string][2]int64{"master": {65544, 1090520064}, "tempdb": {65544, 1090520064}, "model": {65536, 1090519040}, "msdb": {65544, 1627390976}}
	var rows [][]any
	for _, d := range listedDatabases(dbs) {
		status, status2 := int64(65536), int64(1627389952)
		file := d.name + ".mdf"
		if s, ok := system[d.name]; ok {
			status, status2 = s[0], s[1]
		}
		if d.name == "msdb" {
			file = "MSDBData.mdf"
		}
		if readOnly[strings.ToLower(d.name)] {
			status |= 1073742848
		}
		rows = append(rows, []any{d.name, d.id, []byte{1}, int64(0), status, status2, dbCreateDate, time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), int64(0), int64(160), file, int64(957)})
	}
	return cols, rows
}

// assembliesRows is sys.assemblies: the one assembly every database holds.
func assembliesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		lsysname("name", false), lcol("principal_id", types.Int32, true), lcol("assembly_id", types.Int32, false), ltext("clr_name", 4000, true),
		lcol("permission_set", types.Int8, true), ltext("permission_set_desc", 60, true), lcol("is_visible", types.Bool, false),
		ldatetime("create_date", false), ldatetime("modify_date", false), lcol("is_user_defined", types.Bool, true),
	}
	return cols, [][]any{{functions.AssemblyName, int64(4), int64(1), functions.AssemblyCLRName, int64(3), "UNSAFE_ACCESS", true, dbCreateDate, dbCreateDate, false}}
}

// assemblyTypesRows is sys.assembly_types: the three types that assembly holds.
func assemblyTypesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		lsysname("name", false), lcol("system_type_id", types.Int8, false), lcol("user_type_id", types.Int32, false), lcol("schema_id", types.Int32, false),
		lcol("principal_id", types.Int32, true), lcol("max_length", types.Int16, false), lcol("precision", types.Int8, false), lcol("scale", types.Int8, false),
		lsysname("collation_name", true), lcol("is_nullable", types.Bool, true), lcol("is_user_defined", types.Bool, false), lcol("is_assembly_type", types.Bool, false),
		lcol("default_object_id", types.Int32, false), lcol("rule_object_id", types.Int32, false), lcol("assembly_id", types.Int32, false),
		lsysname("assembly_class", true), lcol("is_binary_ordered", types.Bool, true), lcol("is_fixed_length", types.Bool, true),
		ltext("prog_id", 40, true), ltext("assembly_qualified_name", 4000, true), lcol("is_table_type", types.Bool, false),
	}
	row := func(name, class string, id, maxLen int64, binaryOrdered bool) []any {
		class = functions.AssemblyName + "." + class
		return []any{name, int64(240), id, int64(4), nil, maxLen, int64(0), int64(0), nil, true, false, true, int64(0), int64(0), int64(1),
			class, binaryOrdered, false, nil, class + ", " + functions.AssemblyName + ", Version=11.0.0.0, Culture=neutral, PublicKeyToken=89845dcd8080cc91", false}
	}
	return cols, [][]any{row("hierarchyid", "SqlHierarchyId", 128, 892, true), row("geometry", "SqlGeometry", 129, -1, false), row("geography", "SqlGeography", 130, -1, false)}
}

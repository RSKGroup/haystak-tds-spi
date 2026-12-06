// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

type procFunc func(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error)

// procDispatch is the built-in sp_* dispatch table; its keys are the wired set SupportedProcs reports.
var procDispatch = map[string]procFunc{
	"sp_tables":            spTables,
	"sp_helptext":          spHelptext,
	"sp_help":              spHelp,
	"sp_pkeys":             spPkeys,
	"sp_fkeys":             spFkeys,
	"sp_helpindex":         spHelpindex,
	"sp_helpconstraint":    spHelpconstraint,
	"sp_helpdb":            spHelpdb,
	"sp_configure":         spConfigure,
	"sp_lock":              spLock,
	"sp_server_info":       spServerInfo,
	"sp_datatype_info":     spDatatypeInfo,
	"sp_datatype_info_100": spDatatypeInfo,
	"sp_helptrigger":       spHelptrigger,
	"sp_depends":           spDepends,
	"sp_who":               spWho,
}

// spWho lists every live session from the registry snapshot in ctx.
func spWho(ctx context.Context, _ tds.Backend, _ []procArg) (tds.Rows, bool, error) {
	cols := []catalog.Column{
		in16("spid"), in16("ecid"), sn("status"), sn("loginame"),
		sn("hostname"), sn("blk"), sn("dbname"), sn("cmd"),
	}
	var data [][]any
	for _, s := range sessionOf(ctx) {
		data = append(data, []any{
			int64(s.SessionID), int64(0), "running", s.LoginName,
			s.Host, "0", currentDB(ctx), "SELECT",
		})
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// Registered in init, not the literal, to break the cycle spExecuteSQL -> queryOne -> execProc -> procDispatch.
func init() {
	procDispatch["sp_executesql"] = spExecuteSQL
	procDispatch["sp_columns"] = spColumns
	procDispatch["sp_statistics"] = spStatistics
	procDispatch["sp_columns_90"] = spColumns90
	procDispatch["sp_columns_100"] = spColumns100
	procDispatch["sp_describe_first_result_set"] = spDescribeFirstResultSet
	procDispatch["sp_special_columns"] = spSpecialColumns
	procDispatch["sp_databases"] = spDatabases
	procDispatch["sp_stored_procedures"] = spStoredProcedures
	procDispatch["sp_sproc_columns"] = spSprocColumns
	procDispatch["sp_table_privileges"] = spTablePrivileges
	procDispatch["sp_column_privileges"] = spColumnPrivileges
	procDispatch["xp_msver"] = xpMsver
	// Registry reads: a missing key returns nothing in SQL Server, so a no-op lets SMO fall back to defaults.
	procDispatch["xp_instance_regread"] = xpRegreadNoop
	procDispatch["xp_regread"] = xpRegreadNoop
}

func xpRegreadNoop(ctx context.Context, b tds.Backend, _ []procArg) (tds.Rows, bool, error) {
	return nil, true, nil
}

func xpMsver(ctx context.Context, b tds.Backend, _ []procArg) (tds.Rows, bool, error) {
	cols := []catalog.Column{
		{Name: "Index", Type: types.Type{Kind: types.Int32}},
		{Name: "Name", Type: types.Type{Kind: types.String, MaxLen: 128}},
		{Name: "Internal_Value", Type: types.Type{Kind: types.Int32, Nullable: true}},
		{Name: "Character_Value", Type: types.Type{Kind: types.String, MaxLen: 512, Nullable: true}},
	}
	data := [][]any{
		{int64(1), "ProductName", nil, "Microsoft SQL Server"},
		{int64(2), "ProductVersion", int64(16), "16.0.1000.6"},
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// spExecuteSQL substitutes named params (@p = val) as literals into the statement and runs it.
func spExecuteSQL(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	if len(args) == 0 {
		return nil, true, nil
	}
	stmt, ok := args[0].val.(string)
	if !ok {
		return nil, true, fmt.Errorf("sp_executesql: @stmt must be a string")
	}
	type binding struct{ name, lit string }
	var subs []binding
	declared := paramTypes(arg(args, "@params", 1))
	for _, a := range args {
		if a.name != "" {
			subs = append(subs, binding{a.name, paramLiteral(a.val, declared[strings.ToLower(a.name)])})
		}
	}
	sort.Slice(subs, func(i, j int) bool { return len(subs[i].name) > len(subs[j].name) })
	for _, s := range subs {
		stmt = strings.ReplaceAll(stmt, s.name, s.lit)
	}
	rs, err := runDynamic(ctx, b, stmt)
	return rs, true, err
}

// paramTypes is the type each parameter of an sp_executesql declaration list is declared with, by lower-case name.
func paramTypes(decls string) map[string]string {
	out := map[string]string{}
	depth, start := 0, 0
	add := func(part string) {
		part = strings.TrimSpace(part)
		if i := strings.IndexAny(part, " \t\r\n"); i > 0 && strings.HasPrefix(part, "@") {
			typ := strings.TrimSpace(part[i:])
			if eq := strings.Index(typ, "="); eq >= 0 {
				typ = typ[:eq]
			}
			typ = strings.TrimSpace(typ)
			for _, suffix := range []string{" OUTPUT", " OUT"} {
				if len(typ) > len(suffix) && strings.EqualFold(typ[len(typ)-len(suffix):], suffix) {
					typ = strings.TrimSpace(typ[:len(typ)-len(suffix)])
				}
			}
			out[strings.ToLower(part[:i])] = typ
		}
	}
	for i := 0; i < len(decls); i++ {
		switch decls[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				add(decls[start:i])
				start = i + 1
			}
		}
	}
	add(decls[start:])
	return out
}

// paramLiteral is a parameter as a literal of its declared type where that type is a decimal, a float, a real or a money, so a number the batch spelled as text or as a whole number is read as the type it was declared with.
func paramLiteral(v any, declared string) string {
	switch v.(type) {
	case string, int64:
		base := strings.ToLower(declared)
		if i := strings.Index(base, "("); i >= 0 {
			base = strings.TrimSpace(base[:i])
		}
		switch base {
		case "float", "real", "decimal", "numeric", "money", "smallmoney":
			return "CAST(" + sqlLiteral(v) + " AS " + declared + ")"
		}
	}
	return sqlLiteral(v)
}

func sqlLiteral(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return fmt.Sprintf("%v", x)
	}
}

// SupportedProcs returns every wired built-in sp_* proc name, lower-cased and sorted (aliases included).
func SupportedProcs() []string {
	names := make([]string, 0, len(procDispatch))
	for name := range procDispatch {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// execProc answers the ODBC catalog procs (sp_databases/sp_tables/sp_columns); other sp_* no-op.
func execProc(ctx context.Context, b tds.Backend, sql string) (tds.Rows, bool, error) {
	if rows, handled, err := execDynamic(ctx, b, sql); handled {
		return rows, true, err
	}
	name, written, args, ok := parseProcCall(sql)
	if !ok {
		return nil, false, nil
	}
	args, err := evalArgs(ctx, b, args)
	if err != nil {
		return nil, true, err
	}
	if fn, ok := procDispatch[strings.ToLower(name)]; ok {
		return fn(ctx, b, args)
	}
	if sets, found, err := execStoredProc(ctx, b, name, args); found || err != nil {
		return joinSets(sets), true, err
	}
	if strings.HasPrefix(strings.ToLower(name), "sp_") {
		return nil, true, nil
	}
	return nil, true, &procError{number: 2812, state: 62, msg: "Could not find stored procedure '" + written + "'."}
}

type procArg struct {
	name string
	val  any
	expr string // the argument as written when it is an expression, which a variable of the batch becomes; evalArgs replaces it by its value
}

// dynamicBody is the text between the parentheses of EXEC[UTE] ( ... ).
func dynamicBody(sql string) (string, bool) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	up := strings.ToUpper(s)
	switch {
	case strings.HasPrefix(up, "EXECUTE"):
		s = strings.TrimSpace(s[len("EXECUTE"):])
	case strings.HasPrefix(up, "EXEC"):
		s = strings.TrimSpace(s[len("EXEC"):])
	default:
		return "", false
	}
	if !strings.HasPrefix(s, "(") || !strings.HasSuffix(s, ")") {
		return "", false
	}
	return strings.TrimSpace(s[1 : len(s)-1]), true
}

// execDynamic runs EXEC[UTE] ( text ) as a batch of its own: the text is the value of the expression, which is the literals, or what a variable of the batch became (a CAST of what it was set to), joined with +.
func execDynamic(ctx context.Context, b tds.Backend, sql string) (tds.Rows, bool, error) {
	inner, ok := dynamicBody(sql)
	if !ok {
		return nil, false, nil
	}
	v, err := scalarOf(ctx, b, inner)
	if err != nil || v == nil {
		return nil, true, err
	}
	rows, err := runDynamic(ctx, b, fmt.Sprint(v))
	return rows, true, err
}

// runDynamic runs the text of an EXEC as a batch of its own: it may be several statements and declare variables.
func runDynamic(ctx context.Context, b tds.Backend, text string) (tds.Rows, error) {
	ns := NewSession(b, currentDB(ctx))
	ns.ansiWarnOff, _ = ctx.Value(arithKey{}).(bool)
	res, _, err := ns.ExecBatch(ctx, text)
	if err != nil {
		return nil, err
	}
	var sets []tds.Rows
	for _, r := range res {
		if r.Rows != nil {
			sets = append(sets, r.Rows)
		}
	}
	return joinSets(sets), nil
}

// scalarOf is the value of an expression.
func scalarOf(ctx context.Context, b tds.Backend, expr string) (any, error) {
	rows, _, err := queryOne(ctx, b, "SELECT ("+expr+")")
	if err != nil || rows == nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	v, err := rows.Values()
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return v[0], nil
}

// evalArgs puts the value of each argument that is an expression in its place.
func evalArgs(ctx context.Context, b tds.Backend, args []procArg) ([]procArg, error) {
	for i := range args {
		if args[i].expr == "" {
			continue
		}
		v, err := scalarOf(ctx, b, args[i].expr)
		if err != nil {
			return nil, err
		}
		args[i].val = argValue(v)
	}
	return args, nil
}

func argValue(v any) any {
	switch x := v.(type) {
	case nil, string, int64:
		return v
	case int:
		return int64(x)
	case bool:
		if x {
			return int64(1)
		}
		return int64(0)
	case time.Time:
		return x.Format("2006-01-02 15:04:05.000")
	}
	return fmt.Sprint(v)
}

// isExpression is whether an argument as written is a call or a CAST, which is what a variable of the batch becomes.
func isExpression(s string) bool {
	inStr := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'':
			inStr = !inStr
		case inStr:
		case c == '(':
			return true
		}
	}
	return false
}

// parseProcCall recognizes `EXEC[UTE] proc args` and bare `sp_proc args`, answering the name, the name as written without its brackets, and the arguments; ok is false otherwise.
func parseProcCall(sql string) (string, string, []procArg, bool) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	up := strings.ToUpper(s)
	switch {
	case strings.HasPrefix(up, "EXECUTE "):
		s = strings.TrimSpace(s[len("EXECUTE "):])
	case strings.HasPrefix(up, "EXEC "):
		s = strings.TrimSpace(s[len("EXEC "):])
	case strings.HasPrefix(up, "SP_"):
	default:
		return "", "", nil, false
	}
	name, rest := splitName(s)
	written := strings.NewReplacer("[", "", "]", "", "\"", "").Replace(name)
	name = unqualifyProc(name)
	if name == "" {
		return "", "", nil, false
	}
	return name, written, parseArgs(rest), true
}

// splitName takes the proc name (first whitespace- or comma-delimited token) and the argument tail.
func splitName(s string) (string, string) {
	i := strings.IndexAny(s, " \t\r\n")
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimSpace(s[i+1:])
}

func unqualifyProc(name string) string {
	name = strings.Trim(name, "[]\"")
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = strings.Trim(name[i+1:], "[]\"")
	}
	return name
}

func parseArgs(s string) []procArg {
	var args []procArg
	for _, part := range splitArgs(s) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name := ""
		if strings.HasPrefix(part, "@") {
			if eq := strings.Index(part, "="); eq >= 0 {
				name = strings.TrimSpace(part[:eq])
				part = strings.TrimSpace(part[eq+1:])
			}
		}
		if isExpression(part) {
			args = append(args, procArg{name: name, expr: part})
			continue
		}
		args = append(args, procArg{name: name, val: parseLit(part)})
	}
	return args
}

// splitArgs splits on commas outside single-quoted strings and parentheses.
func splitArgs(s string) []string {
	var out []string
	var sb strings.Builder
	inStr := false
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			inStr = !inStr
			sb.WriteByte(c)
		case c == '(' && !inStr:
			depth++
			sb.WriteByte(c)
		case c == ')' && !inStr:
			depth--
			sb.WriteByte(c)
		case c == ',' && !inStr && depth == 0:
			out = append(out, sb.String())
			sb.Reset()
		default:
			sb.WriteByte(c)
		}
	}
	if strings.TrimSpace(sb.String()) != "" {
		out = append(out, sb.String())
	}
	return out
}

func parseLit(s string) any {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "NULL") {
		return nil
	}
	if (strings.HasPrefix(s, "N'") || strings.HasPrefix(s, "n'")) && strings.HasSuffix(s, "'") {
		s = s[1:]
	}
	if len(s) >= 2 && strings.HasPrefix(s, "'") && strings.HasSuffix(s, "'") {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	return s
}

// arg returns the proc argument by name (case-insensitive) or, failing that, by 0-based position.
func arg(args []procArg, name string, pos int) string {
	for _, a := range args {
		if a.name != "" && strings.EqualFold(a.name, name) {
			return str(a.val)
		}
	}
	named := 0
	for i, a := range args {
		if a.name != "" {
			named++
			continue
		}
		if i-named == pos {
			return str(a.val)
		}
	}
	return ""
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if n, ok := v.(int64); ok {
		return strconv.FormatInt(n, 10)
	}
	return ""
}

// spHelptext is the classic definition dump: one row per line of the object's reconstructed CREATE text.
func spHelptext(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	name := unqualifyProc(arg(args, "@objname", 0))
	cols := []catalog.Column{sn("Text")}
	var data [][]any
	if store, ok := b.(tds.RoutineStore); ok && name != "" {
		if r, found, err := store.GetRoutine(ctx, currentDB(ctx), name); err == nil && found {
			for _, line := range strings.Split(routines.ScriptDefinition(r), "\n") {
				data = append(data, []any{line})
			}
		}
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// spHelp summarizes one object (Name/Owner/Type), or with no argument lists every object in the database.
func spHelp(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	name := unqualifyProc(arg(args, "@objname", 0))
	if name == "" {
		return spHelpList(ctx, b)
	}
	cols := []catalog.Column{sn("Name"), sn("Owner"), sn("Type"), nstr("Created_datetime")}
	var data [][]any
	if store, ok := b.(tds.RoutineStore); ok {
		if r, found, _ := store.GetRoutine(ctx, currentDB(ctx), name); found {
			data = append(data, []any{r.Name, "dbo", routineTypeLabel(r.Kind), nil})
		}
	}
	if len(data) == 0 {
		if schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: currentDB(ctx)}); err == nil {
			for _, t := range schema.Tables {
				if strings.EqualFold(t.Name, name) {
					data = append(data, []any{t.Name, "dbo", "user table", nil})
					break
				}
			}
		}
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

func spHelpList(ctx context.Context, b tds.Backend) (tds.Rows, bool, error) {
	cols := []catalog.Column{sn("Name"), sn("Owner"), sn("Object_type")}
	var data [][]any
	if schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: currentDB(ctx)}); err == nil {
		for _, t := range schema.Tables {
			data = append(data, []any{t.Name, "dbo", "user table"})
		}
	}
	for _, r := range listRoutines(ctx, b, currentDB(ctx)) {
		data = append(data, []any{r.Name, "dbo", routineTypeLabel(r.Kind)})
	}
	rs, err := exec.Apply(cols, data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "Name"}}})
	return rs, true, err
}

func routineTypeLabel(k tds.RoutineKind) string {
	switch k {
	case tds.RoutineProc:
		return "stored procedure"
	case tds.RoutineFunc:
		return "scalar function"
	case tds.RoutineTrigger:
		return "trigger"
	default:
		return "view"
	}
}

// spHelpindex is the SSMS index summary: name, description, and key columns per index.
func spHelpindex(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	table := unqualifyProc(arg(args, "@objname", 0))
	qualifier := currentDB(ctx)
	cols := []catalog.Column{sn("index_name"), nstr("index_description"), nstr("index_keys")}
	var data [][]any
	if t, ok, err := findTable(ctx, b, qualifier, table); err != nil {
		return nil, true, err
	} else if ok {
		for _, ix := range sysviews.TableIndexes(t) {
			data = append(data, []any{ix.Name, indexDesc(ix), strings.Join(ix.Columns, ", ")})
		}
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// spHelpconstraint is the SSMS constraint summary: PK / FK / CHECK / DEFAULT on a table.
func spHelpconstraint(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	table := unqualifyProc(arg(args, "@objname", 0))
	qualifier := currentDB(ctx)
	cols := []catalog.Column{sn("constraint_type"), sn("constraint_name"), nstr("constraint_keys")}
	var data [][]any
	if t, ok, err := findTable(ctx, b, qualifier, table); err != nil {
		return nil, true, err
	} else if ok {
		if len(t.PrimaryKey) > 0 {
			data = append(data, []any{"PRIMARY KEY (clustered)", "PK_" + t.Name, strings.Join(t.PrimaryKey, ", ")})
		}
		for _, fk := range t.ForeignKeys {
			keys := strings.Join(fk.Columns, ", ") + " REFERENCES " + fk.RefTable + " (" + strings.Join(fk.RefColumns, ", ") + ")"
			data = append(data, []any{"FOREIGN KEY", "FK_" + t.Name + "_" + fk.RefTable, keys})
		}
		for _, ck := range t.Checks {
			data = append(data, []any{"CHECK", ck.Name, ck.Expression})
		}
		for _, c := range t.Columns {
			if c.Default != "" {
				data = append(data, []any{"DEFAULT on column " + c.Name, "DF_" + t.Name + "_" + c.Name, c.Default})
			}
		}
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// spServerInfo is the SQLGetInfo backing proc; @attribute_id narrows to one attribute.
func spServerInfo(_ context.Context, _ tds.Backend, args []procArg) (tds.Rows, bool, error) {
	want := arg(args, "@attribute_id", 0)
	cols := []catalog.Column{in32("attribute_id"), sn("attribute_name"), nstr("attribute_value")}
	var data [][]any
	for _, r := range serverInfoRows {
		if want != "" && strconv.FormatInt(r.id, 10) != want {
			continue
		}
		data = append(data, []any{r.id, r.name, r.value})
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

type serverInfoRow struct {
	id    int64
	name  string
	value string
}

var serverInfoRows = []serverInfoRow{
	{1, "DBMS_NAME", "Microsoft SQL Server"},
	{2, "DBMS_VER", "Microsoft SQL Server 2022 - 16.0.1000.6"},
	{10, "OWNER_TERM", "owner"},
	{11, "TABLE_TERM", "table"},
	{12, "MAX_OWNER_NAME_LENGTH", "128"},
	{13, "TABLE_LENGTH", "128"},
	{14, "MAX_QUAL_LENGTH", "128"},
	{15, "COLUMN_LENGTH", "128"},
	{16, "IDENTIFIER_CASE", "MIXED"},
	{17, "TX_ISOLATION", "2"},
	{18, "COLLATION_SEQ", "charset=iso_1 sort_order=nocase_iso"},
	{19, "SAVEPOINT_SUPPORT", "Y"},
	{20, "MULTI_RESULT_SETS", "Y"},
	{22, "ACCESSIBLE_TABLES", "Y"},
	{100, "USERID_LENGTH", "128"},
	{101, "QUALIFIER_TERM", "database"},
	{102, "NAMED_TRANSACTIONS", "Y"},
	{103, "SPROC_AS_LANGUAGE", "Y"},
	{104, "ACCESSIBLE_PROC", "Y"},
	{105, "MAX_INDEX_COLS", "16"},
	{106, "RENAME_TABLE", "Y"},
	{107, "RENAME_COLUMN", "Y"},
	{108, "DROP_COLUMN", "Y"},
	{111, "DATA_SOURCE_NAME", "haystak-tds-spi"},
}

// spDatatypeInfo is the SQLGetTypeInfo backing proc; @data_type narrows to one ODBC type code.
func spDatatypeInfo(_ context.Context, _ tds.Backend, args []procArg) (tds.Rows, bool, error) {
	want := arg(args, "@data_type", 0)
	cols := []catalog.Column{
		sn("TYPE_NAME"), in16("DATA_TYPE"), in32("PRECISION"), str32("LITERAL_PREFIX"), str32("LITERAL_SUFFIX"),
		str32("CREATE_PARAMS"), in16("NULLABLE"), in16("CASE_SENSITIVE"), in16("SEARCHABLE"), in16("UNSIGNED_ATTRIBUTE"),
		in16("MONEY"), in16("AUTO_INCREMENT"), sn("LOCAL_TYPE_NAME"), in16("MINIMUM_SCALE"), in16("MAXIMUM_SCALE"),
		in16("SQL_DATA_TYPE"), in16("SQL_DATETIME_SUB"), in32("NUM_PREC_RADIX"), in16("INTERVAL_PRECISION"), in16("USERTYPE"),
	}
	var data [][]any
	for _, r := range datatypeInfoRows {
		if want != "" && strconv.FormatInt(r.dataType, 10) != want {
			continue
		}
		data = append(data, r.row())
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

type datatypeRow struct {
	name     string
	dataType int64 // ODBC type code
	prec     int64
	prefix   string
	suffix   string
	params   string // CREATE_PARAMS
	money    int64
	numeric  bool // radix 10 + signed + identity-capable
	minScale any
	maxScale any
	userType int64 // sys.types xtype
}

func (d datatypeRow) row() []any {
	var radix, unsigned, autoInc any
	if d.numeric {
		radix, unsigned, autoInc = int64(10), int64(0), int64(0)
	}
	return []any{
		d.name, d.dataType, d.prec, nullStr(d.prefix), nullStr(d.suffix),
		nullStr(d.params), int64(1), int64(0), int64(3), unsigned,
		d.money, autoInc, d.name, d.minScale, d.maxScale,
		d.dataType, nil, radix, nil, d.userType,
	}
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

var datatypeInfoRows = []datatypeRow{
	{name: "bit", dataType: -7, prec: 1, money: 0, userType: 104},
	{name: "tinyint", dataType: -6, prec: 3, money: 0, numeric: true, minScale: int64(0), maxScale: int64(0), userType: 48},
	{name: "smallint", dataType: 5, prec: 5, money: 0, numeric: true, minScale: int64(0), maxScale: int64(0), userType: 52},
	{name: "int", dataType: 4, prec: 10, money: 0, numeric: true, minScale: int64(0), maxScale: int64(0), userType: 56},
	{name: "bigint", dataType: -5, prec: 19, money: 0, numeric: true, minScale: int64(0), maxScale: int64(0), userType: 127},
	{name: "real", dataType: 7, prec: 24, money: 0, numeric: true, userType: 59},
	{name: "float", dataType: 8, prec: 53, params: "length", money: 0, numeric: true, userType: 62},
	{name: "decimal", dataType: 3, prec: 38, params: "precision,scale", money: 0, numeric: true, minScale: int64(0), maxScale: int64(38), userType: 106},
	{name: "numeric", dataType: 2, prec: 38, params: "precision,scale", money: 0, numeric: true, minScale: int64(0), maxScale: int64(38), userType: 108},
	{name: "money", dataType: 3, prec: 19, prefix: "$", money: 1, numeric: true, minScale: int64(4), maxScale: int64(4), userType: 60},
	{name: "char", dataType: 1, prec: 8000, prefix: "'", suffix: "'", params: "length", money: 0, userType: 175},
	{name: "varchar", dataType: 12, prec: 8000, prefix: "'", suffix: "'", params: "max length", money: 0, userType: 167},
	{name: "nchar", dataType: -8, prec: 4000, prefix: "N'", suffix: "'", params: "length", money: 0, userType: 239},
	{name: "nvarchar", dataType: -9, prec: 4000, prefix: "N'", suffix: "'", params: "max length", money: 0, userType: 231},
	{name: "binary", dataType: -2, prec: 8000, prefix: "0x", params: "length", money: 0, userType: 173},
	{name: "varbinary", dataType: -3, prec: 8000, prefix: "0x", params: "max length", money: 0, userType: 165},
	{name: "uniqueidentifier", dataType: -11, prec: 36, prefix: "'", suffix: "'", money: 0, userType: 36},
	{name: "date", dataType: 91, prec: 10, prefix: "'", suffix: "'", money: 0, userType: 40},
	{name: "time", dataType: 92, prec: 16, prefix: "'", suffix: "'", params: "scale", money: 0, minScale: int64(0), maxScale: int64(7), userType: 41},
	{name: "datetime", dataType: 93, prec: 23, prefix: "'", suffix: "'", money: 0, minScale: int64(3), maxScale: int64(3), userType: 61},
	{name: "datetime2", dataType: 93, prec: 27, prefix: "'", suffix: "'", params: "scale", money: 0, minScale: int64(0), maxScale: int64(7), userType: 42},
}

// spConfigure lists server configuration options (no-argument form): name + min/max/config/run values.
func spConfigure(_ context.Context, _ tds.Backend, _ []procArg) (tds.Rows, bool, error) {
	cols := []catalog.Column{sn("name"), in32("minimum"), in32("maximum"), in32("config_value"), in32("run_value")}
	opts := []struct {
		name          string
		min, max, val int64
	}{
		{"cost threshold for parallelism", 0, 32767, 5},
		{"fill factor (%)", 0, 100, 0},
		{"max degree of parallelism", 0, 32767, 0},
		{"max server memory (MB)", 16, 2147483647, 2147483647},
		{"min server memory (MB)", 0, 2147483647, 0},
		{"optimize for ad hoc workloads", 0, 1, 0},
	}
	var data [][]any
	for _, o := range opts {
		data = append(data, []any{o.name, o.min, o.max, o.val, o.val})
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// spLock is the legacy lock report: empty, no lock manager exists.
func spLock(_ context.Context, _ tds.Backend, _ []procArg) (tds.Rows, bool, error) {
	cols := []catalog.Column{
		in16("spid"), in16("dbid"), in32("ObjId"), in16("IndId"), str32("Type"),
		nstr("Resource"), str32("Mode"), str32("Status"),
	}
	rs, err := exec.Apply(cols, nil, &tds.Query{})
	return rs, true, err
}

// spHelpdb lists the databases (no-argument form): name, size, owner, dbid, status, compat level.
func spHelpdb(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	_, dbs, err := introspectSchema(ctx, b, &tds.Query{})
	if err != nil {
		return nil, true, err
	}
	cols := []catalog.Column{
		sn("name"), str32("db_size"), sn("owner"), in16("dbid"), nstr("created"), nstr("status"), in16("compatibility_level"),
	}
	id := int64(0)
	row := func(name string) []any {
		id++
		return []any{name, "       16.00 MB", "sa", id, nil, "Status=ONLINE", int64(160)}
	}
	data := [][]any{row("master"), row("tempdb"), row("model"), row("msdb")}
	for _, db := range dbs {
		data = append(data, row(db))
	}
	rs, err := exec.Apply(cols, data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "name"}}})
	return rs, true, err
}

// findTable looks up one table by name in a database. introspectSchema returns an empty schema for a
// multi-db backend's non-existent database (e.g. master), and all tables for a single-db backend.
func findTable(ctx context.Context, b tds.Backend, qualifier, name string) (catalog.Table, bool, error) {
	if name == "" {
		return catalog.Table{}, false, nil
	}
	schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: qualifier})
	if err != nil {
		return catalog.Table{}, false, err
	}
	for _, t := range schema.Tables {
		if strings.EqualFold(t.Name, name) {
			return t, true, nil
		}
	}
	return catalog.Table{}, false, nil
}

func colDef(t catalog.Table, name string) (catalog.Column, bool) {
	for _, c := range t.Columns {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return catalog.Column{}, false
}

func indexDesc(ix catalog.Index) string {
	parts := []string{"nonclustered"}
	if ix.Clustered {
		parts[0] = "clustered"
	}
	if ix.Unique {
		parts = append(parts, "unique")
	}
	if ix.Primary {
		parts = append(parts, "primary key")
	}
	return strings.Join(parts, ", ") + " located on PRIMARY"
}

// defaultQualifier uses the explicit @table_qualifier if given, else the session's current database.
func defaultQualifier(ctx context.Context, explicit string) string {
	if explicit != "" {
		return explicit
	}
	return currentDB(ctx)
}

func isSystemDB(db string) bool {
	switch strings.ToLower(db) {
	case "master", "tempdb", "model", "msdb":
		return true
	}
	return false
}

func catOf(t catalog.Table, fallback string) any {
	if t.Catalog != "" {
		return t.Catalog
	}
	if fallback != "" {
		return fallback
	}
	return nil
}

func yesNo(nullable bool) string {
	if nullable {
		return "YES"
	}
	return "NO"
}

// spHelptrigger projects the trigger routines whose ON-table matches @tabname.
func spHelptrigger(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	table := unqualifyProc(arg(args, "@tabname", 0))
	cols := []catalog.Column{
		sn("trigger_name"), sn("trigger_owner"), in16("isupdate"), in16("isdelete"),
		in16("isinsert"), in16("isafter"), in16("isinsteadof"), nstr("trigger_schema"),
	}
	var data [][]any
	for _, r := range listRoutines(ctx, b, defaultQualifier(ctx, "")) {
		if r.Kind != tds.RoutineTrigger {
			continue
		}
		if table != "" && !strings.EqualFold(triggerOnTable(r.Body), table) {
			continue
		}
		data = append(data, []any{r.Name, "dbo", int64(1), int64(1), int64(1), int64(1), int64(0), "dbo"})
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// spDepends projects the objects the named routine references (its FROM/JOIN tables).
func spDepends(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	name := unqualifyProc(arg(args, "@objname", 0))
	cols := []catalog.Column{sn("name"), sn("type"), sn("updated"), sn("selected"), nstr("column")}
	var data [][]any
	for _, r := range listRoutines(ctx, b, defaultQualifier(ctx, "")) {
		if !strings.EqualFold(routines.Unqualify(r.Name), name) {
			continue
		}
		for _, ref := range routines.ReferencedNames(r.Body) {
			data = append(data, []any{ref, "user table", "no", "yes", nil})
		}
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

func triggerOnTable(body string) string {
	tokens := strings.Fields(body)
	for i := 0; i+1 < len(tokens); i++ {
		if strings.EqualFold(tokens[i], "ON") {
			return routines.Unqualify(tokens[i+1])
		}
	}
	return ""
}

func sn(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.String, MaxLen: 128}}
}
func nstr(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.String, Nullable: true}}
}
func str32(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.String, MaxLen: 32}}
}
func in16(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int32, Nullable: true}}
}
func in32(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int32, Nullable: true}}
}

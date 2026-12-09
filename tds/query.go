// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tds

import (
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Op is a predicate comparison or membership operator.
type Op int

const (
	OpEq Op = iota
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpIn   // Value is []any
	OpLike // Value is a string pattern (% _ [set]), or a *ValueExpr when the pattern is computed per row
	OpIsNull
	OpIsNotNull
	OpExists // Sub returns ≥1 row
	OpAny    // Cmp holds between the left side and at least one value of Sub (or of Value, a []any, once Sub is read); SOME is the same
	OpAll    // Cmp holds between the left side and every value of Sub (or of Value), and for none
)

// Predicate is one comparison in a WHERE expression: Column (or LeftExpr) Op Value.
type Predicate struct {
	Column   string
	LeftExpr *ValueExpr // optional: left side is an expression (nil → use Column)
	Op       Op
	Value    any
	Sub      *Query // IN (subquery): resolved to a value list before exec
	Cmp      Op     // OpAny, OpAll: the comparison made with each value
	Escape   rune   // OpLike: the ESCAPE character, 0 for none; such a pattern comes as a *ValueExpr, not pushable text

	// SubType is the type of the one column a sub-select of an OpIn, OpAny or OpAll answered, kept where the engine reads it into Value; nil where it is not known, as for a backend that builds a predicate itself, which is read as it was.
	SubType *types.Type

	// ValueNational[i] is true where member i of an OpIn Value, or the pattern of an OpLike (i is 0), was written N'...', an nvarchar where a bare text is a varchar; nil, as a backend that ignores it sees, reads every text as a varchar.
	ValueNational []bool

	// CaseSensitive is set by a _CS_ COLLATE. False means ASCII case-insensitive, which a pushing backend must match.
	CaseSensitive bool

	// Collate is the one COLLATE name written in this comparison, as the SQL text spells it; "" where it has none or names two.
	Collate string
}

// ColRef marks a Predicate value as a reference to another column (col = col).
type ColRef struct{ Name string }

// Expr is a boolean WHERE expression tree; exactly one field is set.
type Expr struct {
	And   []*Expr
	Or    []*Expr
	Not   *Expr // SQL NOT: UNKNOWN (a NULL operand) stays UNKNOWN, so the row never satisfies it
	Pred  *Predicate
	Const *bool // resolved constant (e.g. EXISTS folded before exec)
}

// AggFunc identifies an aggregate in a SelectItem (AggNone for a plain column).
type AggFunc int

const (
	AggNone AggFunc = iota
	AggCount
	AggSum
	AggAvg
	AggMin
	AggMax
	AggCountBig
	AggStdev
	AggStdevp
	AggVar
	AggVarp
	AggStringAgg
	AggChecksumAgg
	AggApproxCountDistinct
)

// SelectItem is one entry in the select list: a plain column, an aggregate, an expression, or a window.
type SelectItem struct {
	Column   string      // plain column reference
	Agg      AggFunc     // aggregate function (AggNone for a plain column)
	Arg      string      // aggregate argument column ("*" for COUNT(*))
	ArgExpr  *ValueExpr  // aggregate argument expression (e.g. MAX(CASE …)); nil for a plain column arg
	Sep      string      // STRING_AGG separator literal
	AggOrder []OrderItem // STRING_AGG ... WITHIN GROUP (ORDER BY ...): the order its values are joined in
	AggDist  bool        // aggregate over DISTINCT values (COUNT(DISTINCT col), SUM(DISTINCT col))
	Expr     *ValueExpr  // scalar expression (nil unless this item is computed)
	Window   *WindowSpec // window function over an OVER clause (nil otherwise)
	Alias    string      // output column name (optional)
}

// TableFunc is a table-valued function in a FROM clause: STRING_SPLIT(…), OPENJSON(…).
type TableFunc struct {
	Name string
	Args []*ValueExpr
}

// WindowSpec is a window function call: FUNC(args) OVER (PARTITION BY … ORDER BY …).
type WindowSpec struct {
	Func        string
	Args        []*ValueExpr
	PartitionBy []string
	// PartitionExprs holds at each index of PartitionBy that names no column, but an expression, that expression; nil when every term is a column.
	PartitionExprs []*ValueExpr
	OrderBy        []OrderItem
	WithinGroup    []OrderItem  // PERCENTILE_CONT/DISC ordered-set aggregate: WITHIN GROUP (ORDER BY …)
	Frame          *WindowFrame // the ROWS or RANGE clause of the OVER; nil is SQL Server's default frame
}

// WindowFrame is the ROWS or RANGE clause of an OVER: the rows of a partition a window aggregate reads, from Start to End.
type WindowFrame struct {
	Rows  bool       // ROWS (the physical rows); false is RANGE (the rows that tie with the bounds on the ORDER BY key)
	Start FrameBound // the first row of the frame
	End   FrameBound // the last row of the frame; CURRENT ROW where the clause names only a start
}

// FrameBound is one end of a window frame.
type FrameBound struct {
	Kind FrameBoundKind
	N    int64 // FramePreceding and FrameFollowing: the number of rows
}

// FrameBoundKind says where a frame bound lies.
type FrameBoundKind int

const (
	FrameUnboundedPreceding FrameBoundKind = iota // UNBOUNDED PRECEDING: the first row of the partition
	FramePreceding                                // N PRECEDING
	FrameCurrentRow                               // CURRENT ROW
	FrameFollowing                                // N FOLLOWING
	FrameUnboundedFollowing                       // UNBOUNDED FOLLOWING: the last row of the partition
)

// ValueKind tags the variant of a ValueExpr scalar expression.
type ValueKind int

const (
	ValCol ValueKind = iota
	ValLit
	ValBinary
	ValFunc
	ValCase
	ValCast
	ValSubquery
	ValWindow // a window function call inside an expression: Window holds the call and its OVER clause
)

// ValueExpr is a scalar select-list expression: column, literal, arithmetic, function,
// CASE, or CAST.
type ValueExpr struct {
	Kind      ValueKind
	Col       string
	Lit       any
	Op        string // ValBinary: + - * / %
	Left      *ValueExpr
	Right     *ValueExpr
	Func      string // ValFunc: UPPER, LEN, ISNULL, ...
	Args      []*ValueExpr
	Operand   *ValueExpr        // ValCase: simple-CASE operand (nil for searched CASE)
	Whens     []CaseWhen        // ValCase
	Else      *ValueExpr        // ValCase
	Dec       *sqlvalue.Decimal // ValLit: the exact value of a decimal literal such as 2.50, whose Lit is the nearest float64
	LitType   *types.Type       // ValLit: the SQL type of a value bound from a column or a sub-select, which a backend filter ignores
	Cast      string            // ValCast: target type name (INT, VARCHAR, ...)
	CastLen   int               // ValCast: string length (30 if not given, 0 for MAX), or time/datetime2/datetimeoffset scale; style is Args[0]
	CastPrec  int               // ValCast to DECIMAL or NUMERIC: the precision (18 if not given)
	CastScale int               // ValCast to DECIMAL or NUMERIC: the scale (0 if not given)
	Try       bool              // ValCast: TRY_CAST, TRY_CONVERT or TRY_PARSE, a value that does not convert is NULL where CAST and CONVERT raise
	Parse     bool              // ValCast: PARSE or TRY_PARSE, which read a text as .NET does and raise Msg 9819 where a CAST raises its own error
	National  bool              // ValLit: an N'...' text, an nvarchar where a plain text is a varchar
	Unary     bool              // ValBinary -: the unary minus of Right, which the parser writes as 0 - Right and which keeps the type of Right (a tinyint becomes a smallint)
	AggDist   bool              // ValFunc: an aggregate over DISTINCT values, as in COUNT(DISTINCT x) + 1
	AggOrder  []OrderItem       // ValFunc STRING_AGG: WITHIN GROUP (ORDER BY ...), the order its values are joined in
	Sub       *Query            // ValSubquery: scalar subquery, resolved to a literal before exec
	SubType   *types.Type       // ValSubquery: the type of the column its select list answers, read from the sub-query with its outer columns as typed NULLs
	Bound     bool              // ValLit: the value of a variable or of a column of an enclosing query, which is not a constant of the statement text
	Window    *WindowSpec       // ValWindow: the window function call, as in x * 100.0 / SUM(x) OVER ()
	Collate   string            // the collation a COLLATE after this operand names; the operand is then an entry of Query.Collated
}

// CaseWhen is one WHEN arm of a CASE expression.
type CaseWhen struct {
	Cond   *Expr      // searched CASE: boolean condition
	Match  *ValueExpr // simple CASE: value compared to the operand
	Result *ValueExpr
}

// OrderItem is one ORDER BY term: a column, a 1-based select-list ordinal, or an expression
// (e.g. an aggregate like COUNT(*)), ascending unless Desc.
type OrderItem struct {
	Column  string
	Ordinal int        // 1-based select-list position (ORDER BY n); 0 = use Column/Expr
	Expr    *ValueExpr // set when the term is an expression rather than a bare column
	Desc    bool

	// ValueNational[i] is true where member i of an OpIn Value was written N'...', an nvarchar where a bare text is a varchar; nil, as a backend that ignores it sees, reads every text as a varchar.
	ValueNational []bool

	// CaseSensitive is set by a _CS_ COLLATE. False means strings sort ASCII case-insensitively.
	CaseSensitive bool

	// Collate is the COLLATE name written on the column of this term, as the SQL text spells it; "" where the term has none or is no column.
	Collate string
}

// JoinType is the kind of join in a multi-table FROM.
type JoinType int

const (
	JoinInner JoinType = iota
	JoinLeft
	JoinRight
	JoinFull
	JoinCross
	JoinCrossApply // per-left-row lateral join, inner (drops left rows with no right rows)
	JoinOuterApply // per-left-row lateral join, left-outer (keeps left rows, right NULLs)
)

// Join is one joined table in a multi-table FROM.
type Join struct {
	Type       JoinType
	Database   string
	Schema     string
	Table      string
	Written    string        // the table name as the statement wrote it
	FromSub    *Query        // derived table on the right side: JOIN/APPLY (SELECT …) (Table empty when set)
	FromFunc   *TableFunc    // table-valued function on the right side: APPLY STRING_SPLIT(…)/OPENJSON(…)
	FromValues *ValuesClause // table-value constructor on the right side: APPLY (VALUES …) t(c1,c2)
	Alias      string
	On         *Expr // nil for CROSS JOIN / APPLY
}

// ValuesClause is a row-value-constructor source: (VALUES (…),(…)) alias(col1,col2,…).
type ValuesClause struct {
	Columns []string
	Rows    [][]*ValueExpr
}

// PivotSpec rotates rows to columns: PIVOT (Agg(ValueCol) FOR PivotCol IN (Values…)) AS Alias.
type PivotSpec struct {
	Agg      string // SUM, COUNT, MIN, MAX, …
	ValueCol string // aggregated column ("*" for COUNT(*))
	PivotCol string // column whose distinct values become output columns
	Values   []string
	Alias    string
}

// UnpivotSpec rotates columns to rows: UNPIVOT (ValueCol FOR NameCol IN (Columns…)) AS Alias.
type UnpivotSpec struct {
	ValueCol string // new column holding each source cell's value
	NameCol  string // new column holding the source column's name
	Columns  []string
	Alias    string
}

// SetOp is the junction between SELECTs in a UNION/INTERSECT/EXCEPT chain.
type SetOp int

const (
	SetUnion     SetOp = iota // UNION (distinct)
	SetUnionAll               // UNION ALL
	SetIntersect              // INTERSECT
	SetExcept                 // EXCEPT
)

// GroupExpr is one GROUP BY term that is an expression, such as DATEPART(week, d); Name is the synthetic column that stands for it in Query.GroupBy.
type GroupExpr struct {
	Name string
	Expr *ValueExpr
}

// Query is the logical request handed to a backend; M1's parser produces it from T-SQL.
type Query struct {
	Database     string // db qualifier from db.schema.table (empty = current/default)
	Schema       string
	Table        string
	Written      string     // the table name as the statement wrote it (dbo.t, db..t), which the errors about a name that is not there repeat
	FromSub      *Query     // derived table: FROM (SELECT …) (Table empty when set)
	FromFunc     *TableFunc // table-valued function: FROM STRING_SPLIT(…)/OPENJSON(…)
	Pivot        *PivotSpec // PIVOT crosstab over the FROM source (nil if none)
	Unpivot      *UnpivotSpec
	FromAlias    string
	AsName       string   // a WITH name or the alias of a derived table: the name this query is a source under, which the errors about its columns repeat
	ColNames     []string // the column list written after AsName, `c (a, b)`; empty keeps the names the query's own select list gives
	Joins        []Join
	FromClash    error    // Msg 1011, 1012 or 1013 for exposed names of the FROM clause that clash, which the engine raises once the tables are read; Sources() int, when the error has it, is how many sources that takes
	MaxRecursion int      // OPTION (MAXRECURSION n) on the statement: 0 when the clause names none, which is SQL Server's default of 100, and -1 for MAXRECURSION 0, which is no limit
	CTEOrder     []string // the names of the WITH clause in the order it wrote them, which a map of them does not keep
	Distinct     bool
	Select       []SelectItem // empty = all columns (*)
	Where        *Expr
	GroupBy      []string    // grouping-column universe (all columns across GroupingSets when those are set)
	GroupExprs   []GroupExpr // GROUP BY terms that are expressions, each named in GroupBy by its Name
	GroupingSets [][]string  // GROUP BY ROLLUP/CUBE/GROUPING SETS: aggregate once per set, union; nil = single GroupBy
	Having       *Expr
	OrderBy      []OrderItem
	Limit        int
	LimitPercent bool
	LimitTop     bool       // Limit came from TOP, which belongs to this SELECT; OFFSET ... FETCH limits a whole set operation
	LimitExpr    *ValueExpr // TOP (expression) that is not a whole number written out; the engine reads it into Limit before the query runs
	LimitPct     float64    // the percent of TOP (...) PERCENT when it is not a whole number; Limit is then its ceiling
	WithTies     bool       // TOP ... WITH TIES: the rows that tie the last one on the ORDER BY come too
	Offset       int
	Union        *Query            // next SELECT in a UNION/INTERSECT/EXCEPT chain (nil if none)
	SetOp        SetOp             // junction operation to Union
	CTEs         map[string]*Query // WITH-clause named queries, resolved at FROM

	// GroupByCaseSensitive lists GroupBy columns under a _CS_ COLLATE; the rest group ASCII case-insensitively.
	GroupByCaseSensitive []string

	// Collated holds every operand of this SELECT written with a COLLATE clause, each with its Collate set; SQL Server takes the clause on a text operand only.
	Collated []*ValueExpr

	// For is the FOR JSON or FOR XML clause that ends the statement (or the sub-select) and turns its rows into one document; nil where it has none. A set operation carries it on its first SELECT, for the whole result.
	For *ForClause
}

// ForClause is a FOR JSON or FOR XML clause as written.
type ForClause struct {
	XML  bool   // FOR XML; false is FOR JSON
	Mode string // PATH, AUTO or RAW, in capitals (JSON has PATH and AUTO only)

	Name    string // the row name of PATH('name') or RAW('name')
	NameSet bool   // the clause wrote a name, an empty one included (PATH('') leaves out the row element)

	Root    string // ROOT('name'); "root" where ROOT is written with no name
	RootSet bool

	IncludeNullValues   bool // FOR JSON: INCLUDE_NULL_VALUES
	WithoutArrayWrapper bool // FOR JSON: WITHOUT_ARRAY_WRAPPER

	Elements bool // FOR XML: ELEMENTS
	XSINil   bool // FOR XML: ELEMENTS XSINIL
	Type     bool // FOR XML: TYPE

	BinaryBase64 bool // FOR XML: BINARY BASE64
}

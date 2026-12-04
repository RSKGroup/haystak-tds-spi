# Changelog

## Unreleased

**A window aggregate takes a frame clause, and FIRST_VALUE and LAST_VALUE read their frame (1324).** `SUM(cash) OVER (ORDER BY Id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW)` stopped with `tsql: expected ')' after OVER clause, got "ROWS"`, so a running total over a non-unique ordering, a moving average (`AVG(x) OVER (ORDER BY d ROWS BETWEEN 2 PRECEDING AND CURRENT ROW)`) and a trailing or centred window had no form at all. `ROWS` and `RANGE` follow the ORDER BY of an OVER, as a start alone (`ROWS UNBOUNDED PRECEDING`, `ROWS 2 PRECEDING`, `ROWS CURRENT ROW`) or `BETWEEN` a start `AND` an end, with `UNBOUNDED PRECEDING`, `n PRECEDING`, `CURRENT ROW`, `n FOLLOWING` and `UNBOUNDED FOLLOWING`, for `SUM`, `AVG`, `COUNT`, `COUNT_BIG`, `MIN`, `MAX`, `FIRST_VALUE` and `LAST_VALUE`. A `ROWS` frame counts rows, a `RANGE` frame ends at the last row that ties with the current one on the ORDER BY key (`RANGE` takes `UNBOUNDED` and `CURRENT ROW` only); a frame whose start lies after its end, or that runs past the partition, holds no row and the aggregate is NULL (`COUNT` 0). With an ORDER BY and no frame clause the frame is `RANGE BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW`, as SQL Server's is, so `LAST_VALUE(x) OVER (ORDER BY id)` is the row's own value (it read the last row of the partition); with no ORDER BY the frame is the whole partition. SQL Server's refusals are raised before any row is read, with its numbers and texts: Msg 10752 (a frame on `ROW_NUMBER`, `RANK`, `DENSE_RANK`, `NTILE`, `PERCENT_RANK`, `CUME_DIST`, `LAG`, `LEAD`, `PERCENTILE_CONT` or `PERCENTILE_DISC`), Msg 4112 (`ROW_NUMBER`, the ranking functions, `LAG`, `LEAD`, `FIRST_VALUE` and `LAST_VALUE` with no ORDER BY, which answered a number or a value), Msg 10758 (an ORDER BY in the OVER of a percentile), Msg 10756 (a frame with no ORDER BY), Msg 4193 (`BETWEEN ... FOLLOWING AND ... PRECEDING`, `BETWEEN ... FOLLOWING AND CURRENT ROW`, `BETWEEN CURRENT ROW AND ... PRECEDING`), Msg 4194 (a `RANGE` frame with a number of rows), Msg 10759 (`DISTINCT` inside a window aggregate, which was read as if it were not there) and, for a frame the grammar does not take (`UNBOUNDED FOLLOWING` as a start, `-1`, `1.5`, a column, a number past an int, a missing `AND`), Msg 102 or Msg 156 with `Incorrect syntax near '<token>'.` or `Incorrect syntax near the keyword '<token>'.`. `tds.WindowSpec` has a new field `Frame` (a `*tds.WindowFrame` with `Rows`, `Start` and `End`, each a `tds.FrameBound` of a `tds.FrameBoundKind` and a row count `N`); a backend that reads a `WindowSpec` reads `Frame` nil as the default frame. The surface suite gains a running total, a moving average and a `LAST_VALUE` case.

**An expression in an IN list is read (1303).** `WHERE x IN (0 - 5, 3)`, `IN (ABS(-3))`, `IN (CAST(3 AS int), 4)`, `IN (1 + 2, 3)`, `IN (+3)`, a column or a scalar sub-select as a member and `IN (1 + 1, NULL)` stopped with `expected ')' after IN list` or `expected literal`; a member is now any expression, compared as SQL Server compares it (the list is an OR of equalities, so `NOT IN` with a NULL member still answers no row and an UNKNOWN stays UNKNOWN under NOT). A list of plain literals is the same single IN predicate as before, so a backend still pushes it. The answers and the refusals (Msg 8134 for a divide by zero in a member, 245, 8115) are SQL Server 2022's own.

**The ORDER BY of an aggregate query is checked before a backend answers it, and a column outside the GROUP BY is Msg 8127 (1323).** `SELECT COUNT(*) FROM t ORDER BY 2` and `ORDER BY 0` answered the count over a stored table (the backend's own count never read the ORDER BY) where SQL Server stops with Msg 108, and `SELECT COUNT(*) FROM t ORDER BY Id`, `SELECT SUM(x) FROM t ORDER BY Id` and `SELECT g, COUNT(*) FROM t GROUP BY g ORDER BY x` answered where SQL Server stops with Msg 8127 (`Column "t.Id" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause.`), Msg 207 for a name that is no column and Msg 209 for an ambiguous one. The engine now raises a position outside the select list before it offers the statement to a `tds.Aggregator`, and offers it only when the ORDER BY holds nothing but positions, select-list names and GROUP BY columns; any other term (an expression, a column outside the GROUP BY, an unknown name) goes to the executor, which raises SQL Server's error for it. A whole-table `COUNT(*)` with no ORDER BY, or with a position, an alias or a GROUP BY column, is still answered by the backend; one that orders by an aggregate (`ORDER BY COUNT(*)`) is answered by the engine over the scan. The public API is unchanged.

**An ORDER BY term is read as SQL Server reads it: a signed or parenthesized whole number is a position, an expression of constants is Msg 408, and an unknown name is Msg 207 (1320).** `SELECT id FROM t ORDER BY -1` and `ORDER BY +1 DESC` read the sign as arithmetic and sorted by a constant (the rows came back in no order), where SQL Server reads `+1` as position 1 and stops on `-1` with Msg 108 (`The ORDER BY position number -1 is out of range of the number of items in the select list.`); `ORDER BY 1 + 1`, `2 - 1`, `1 + id` and `1.5` stopped with `tsql: unexpected "+" after query` or `bad ORDER BY ordinal`, `ORDER BY (1 + 1)`, `'a'`, `NULL`, `CAST(1 AS int)` and `ABS(-1)` answered the rows unsorted, where SQL Server stops with Msg 408 (`A constant expression was encountered in the ORDER BY list, position 1.`, the place of the term in the list) for an expression of literals joined by operators, casts, CASE and the functions it folds (not `UPPER`, `ISNULL`, `GETDATE`, a variable or a sub-query, and not an expression that fails when it is folded, `1/0`, which stops with its own error when a row is read); `1 + id` and `-id` sort by the expression, as they always did. An unknown ORDER BY name, over a plain query, a UNION (`SELECT 1 AS x UNION SELECT 2 AS y ORDER BY y`, where the result carries the first arm's names) and an expression (`ORDER BY nosuch + 1`, `ORDER BY n + 1` for the alias `n`), stopped with `exec: unknown column ... in ORDER BY` as Msg 0 and now stops with Msg 207 (`Invalid column name 'nosuch'.`); an unknown column anywhere else in an expression is Msg 207 too. The terms are checked in the order they are written, so the first wrong term is the error (`ORDER BY nosuch, 0` is Msg 207, `ORDER BY 0, nosuch` Msg 108, `ORDER BY 1 + 1, nosuch` Msg 408), for a plain, a grouped and a UNION query alike. `ORDER BY 1 COLLATE ...` is Msg 447. The terms of an OVER or WITHIN GROUP list are read as before. Not changed: SQL Server sends a second message after Msg 108, 207 or 408 over a UNION, a SELECT DISTINCT or a list with a second wrong term (Msg 104, 145, 207 or 108), and the gateway sends the first only; `ORDER BY` a variable reads the variable's value as a number (SQL Server raises Msg 1008 for `@v` and sorts by `@v + 1`), because a variable is replaced by its value before the statement is read.

**An unnamed select item carries no name, in the result set and on the wire (1325).** `SELECT COUNT(*)`, `SELECT MAX(x) + 1`, `SELECT SUM(x) / COUNT(*)` and `SELECT g, COUNT(*)` named the unnamed item `agg` or `count` where SQL Server sends an empty name (a client shows its own, `(No column name)` in SSMS), so a BI client that maps the columns by name read a field called `count` that is not in the query. The item has no name now, for a stored table and for the in-memory backend. A name the statement gave (`AS c`, a plain column, `g` beside `COUNT(*)`) is unchanged. Held by 4 cases in the shared surface table and the column names of 58 statements read from SQL Server 2022.

**An ORDER BY sends every error it binds, and a UNION's or a SELECT DISTINCT's adds the second message SQL Server sends (1325).** `SELECT g FROM t UNION SELECT g FROM t ORDER BY 5` stopped with Msg 108 alone where SQL Server sends Msg 108 and then Msg 104 (`ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator.`), as one result of two errors on the wire; `ORDER BY nosuch1, nosuch2` stopped on the first name where SQL Server names both; `SELECT DISTINCT g FROM t ORDER BY id` answered the rows where SQL Server stops with Msg 145 (`ORDER BY items must appear in the select list if SELECT DISTINCT is specified.`). Every bad term raises its own error in the order written, over a set each is followed by Msg 104, under DISTINCT Msg 145 comes once at the end, a column outside the GROUP BY (Msg 8127) is raised only while no term before it failed, and a constant expression (Msg 408) only when no term before it failed and then ends the list; the server writes one error token for each, then one DONE. A statement with one error is unchanged. Held by 79 statements read from SQL Server 2022 (59 error sequences and 20 answers) and by the wire and server tests of the error tokens.

**A statement SQL Server cannot read is Msg 102, or Msg 156 at a reserved word, near the token it stopped at (1325).** `SELECT 1 2`, `SELECT id FROM t WHERE`, `ORDER id`, `SELECT id, FROM t`, a missing `)` and every other shape the parser refused came back as Msg 0 with a Go text (`tsql: expected BY, got "id"`, `tsql: unexpected "" in expression`); a client now reads `Incorrect syntax near 'id'.` (Msg 102), `Incorrect syntax near the keyword 'FROM'.` (Msg 156, where the token is a reserved word) and, where the text ends too soon, the last token as Msg 102. The same for INSERT, UPDATE and DELETE. Text with no closing quote (`SELECT 'abc`, `[abc`, `"abc`) is Msg 105 (`Unclosed quotation mark after the character string 'abc'.`) and then Msg 102 near it, in the other order where the statement fails before the quote, and an unclosed `/*` is Msg 113; an aggregate with the wrong number of arguments (`COUNT(1, 2)`, `COUNT()`, `STRING_AGG(g)`) is Msg 174, `TOP 1.5` is Msg 1060, a word that is no join hint (`INNER b JOIN`) is Msg 155 and `ESCAPE 'ab'` is Msg 506. `x != 20`, `x !< 20` and `x !> 20` stopped with `unexpected character "!"` and compare now. A derived table or VALUES table with no alias, a column list left open (`t(a`), `AS` with no name, `FETCH 1 ROWS ONLY` with no NEXT or FIRST, `COUNT(DISTINCT *)`, `a.` with no name after the point and `1.2.3` were accepted or stopped with a Go text, and are Msg 102 or 156; `LOOP`, `HASH`, `MERGE` and `REMOTE` are read as join hints. A trailing comma before FROM (`SELECT id, FROM (SELECT ...) d`) is Msg 156 at FROM, where FROM(...) was read as a function. Held by 298 statements read from SQL Server 2022, with their Msg numbers and texts, and 5 cases in the shared surface table. Not changed: a shape SQL Server accepts that this parser does not (a column list on a CTE, an expression in `TOP (...)`, `ANY`/`ALL`, a string as an alias without AS) still stops with its own text.

## v1.19.0 - 2026-12-04

**An `ORDER BY` position over a UNION, INTERSECT or EXCEPT is the column at that place of the result, and a position outside the select list is Msg 108.** `SELECT cash FROM t UNION ALL SELECT petty FROM t ORDER BY 1` and `SELECT 1 AS n UNION ALL SELECT 2 AS m ORDER BY 1 DESC` stopped with `exec: unknown column "petty" in ORDER BY` (the parser read the position as the last arm's column name, and the result carries the first arm's names), `SELECT Id, n FROM t UNION ALL SELECT n, Id FROM t ORDER BY 2, 1` sorted by the other column (the last arm's names are also the result's), and `SELECT t.*, 'k' AS c FROM t ORDER BY 2` sorted by the constant, where SQL Server sorts by the second column of the result; a position past the select list (`ORDER BY 2` over one column, `ORDER BY 0`) stopped with `exec: unknown column "" in ORDER BY` as Msg 0, and over a grouped query it was ignored and the rows answered unsorted, where SQL Server raises Msg 108 (`The ORDER BY position number 2 is out of range of the number of items in the select list.`, level 16, state 1), for a grouped query and a UNION as well. A position over an arm's own name (`ORDER BY n`), a derived table over a UNION, a join and a grouped query with a position in range are read as before. Not changed: `ORDER BY m` over a UNION whose last arm names the column `m` stops as Msg 0 (SQL Server raises Msg 207), and SQL Server's second message after Msg 108 over a UNION or DISTINCT (Msg 104 or 145) is not raised.

**An `ORDER BY` position names the item at that position of the select list, whatever the item is.** `SELECT UPPER(name) FROM t ORDER BY 1`, `SELECT CAST(n AS varchar(10)) FROM t ORDER BY 1`, `SELECT n + 1, name FROM t ORDER BY 1`, `SELECT 'k', name FROM t ORDER BY 1, 2`, `SELECT ROW_NUMBER() OVER (ORDER BY name), name FROM t ORDER BY 1`, `SELECT * FROM t ORDER BY 2` and the same with `DISTINCT`, `TOP`, `OFFSET ... FETCH` or a join stopped with `exec: unknown column "" in ORDER BY` where SQL Server sorts by the item, because the parser turns a position into the item's column or alias and an expression, a window, a constant or a star has neither; the position is now the column at that place of the projection (`resolveOrdinals` in `internal/exec/exec.go`), after the expressions and windows are materialized. A position over a plain column, an aliased item or a grouped query is read as before.

**A hex literal is a varbinary of its bytes, not a number (1281).** `SELECT 0x4142` reached a client as an INT (`16706`), `CONVERT(varchar(10), 0x10, 1)` answered `16`, `0x10 + 0x20` answered `48` and `CAST(0x00000000000186A0 AS money)` `100000.0000` where SQL Server answers a VARBINARY (`0x4142`), the text `0x10`, the bytes `0x1020` and `10.0000`; a hex literal is now a `types.Type` of `Kind: types.Bytes`, `Name` `varbinary`, `MaxLen` the bytes it spells (at least 1, `0x` is one empty byte, an odd count of digits has a 0 in front), the value a `[]byte`, and the TDS wire writes BIGVARBINARY (BIGBINARY for a `binary(n)`, the PLP form for a `varbinary(max)`) with the length it has. Beside a number a binary is read as that number right-aligned (a tinyint unsigned, the others in two's complement, a bigint zero-extended from fewer bytes), so `x + 0x10` and `0 - 0x10` (`-16`) are numbers and `-0x10` is Msg 403 (`Invalid operator for data type. Operator equals minus, type equals varbinary.`); `+` of two binaries joins their bytes (a `binary` only when both are, as long as the two together, `max` where either is); `= <> < > <= >= IN BETWEEN` compare a binary with another by its bytes (the shorter read with zero bytes after it), with a whole number as that number of the number's own type (a smallint column reads 2 bytes, a bigint 8), with a bit as a bit and with a text as the text its bytes spell; `GROUP BY`, `DISTINCT`, `PARTITION BY`, `UNION` and `EXCEPT` treat 0x10 and 0x1000 as one value. `CAST`, `CONVERT` and `TRY_CAST` take a binary to a whole number or a bit (its last bytes), a money (its last 8 bytes as units of 0.0001), a datetime or smalldatetime (its days and ticks), a uniqueidentifier and a text (style 0 the bytes it spells, 1 `0x` and the hex digits, 2 the hex digits, any other style Msg 9809), and to a decimal Msg 8114, to a float Msg 529 and to a date, time, datetime2 or datetimeoffset Msg 241, as SQL Server does; any other value is a binary of the bytes of its type, cut or padded to the length named (a number right-aligned, so `binary(n)` pads it on the left; a text, a decimal, a uniqueidentifier and a date or time left-aligned). `LEN`, `DATALENGTH` (new, the bytes a value of its type takes), `SUBSTRING` (Msg 536 for a negative length), `NULLIF`, `ISNULL`, `COALESCE`, `CASE`, `VALUES` and `UNION` take and type a binary. A binary where SQL Server takes none is the error it raises before any row is read: Msg 8114 beside a decimal or numeric (`Error converting data type varbinary to numeric.`), 206 beside a float or in a float function, 402 beside a date, and 8116 as the argument of a function that takes a whole number or text. The shared table gains 1308 cases (`hex: ...`), 31 of them written down as gateway drift with their reasons, and the surface suite 29, each read from SQL Server 2022. A backend returns a `[]byte` for a binary column of a `types.Type` named `binary` or `varbinary` with the length the source gave (none means 8000); a hex literal in a WHERE or an IN list reaches the backend as a `[]byte` literal, which no backend pushes down and exec filters. Not yet read, and left as they were: a binary beside a money, a datetime or an nvarchar in a comparison (read by value), a binary joined by ON to a whole-number column of another width (read by value), a `CASE` of a binary beside a bit, a decimal or a float, the date functions on a binary argument, the unary minus of a binary column (Msg 8117) and the `~` operator.

**Money and smallmoney are their own kinds, so a BI client reads MONEY and SMALLMONEY with four decimals (1280).** `SELECT CAST(5 AS money)` and a stored money column reached a client as a FLOAT (`5`), `cash + 1` as a FLOAT with the digits of a double (`24.990099999999998` for `cash + petty` over 19.99 and 5.0001), `AVG(petty)` as `2.75005` and `CAST(cash AS int)` of 19.99 as `19`; a money now reads as SQL Server's: MONEY `5.0000`, `24.9901`, `2.7500` and `20`. A money is a `types.Type` of `Kind: types.Decimal` with scale 4 and the `Name` `money` (precision 19) or `smallmoney` (precision 10), the value a `sqlvalue.Decimal` of scale 4, and the catalog reports it as `money` (system type 60, precision 19, scale 4) and `smallmoney` (122, 10, 4); the TDS wire writes MONEYN (length 8, or 4 for a smallmoney). The kind ranks above the whole numbers and a bit and below a decimal and a float: a money beside an int, a bit or a text is a money (a smallmoney beside them a smallmoney, beside a money a money), beside a decimal the decimal (money counts as decimal(19,4), smallmoney as decimal(10,4)), beside a float or a real a float. `+ - * / %` and unary minus keep four places and stop where SQL Server stops (`Arithmetic overflow error converting expression to data type money.`, Msg 8115, for a result past the type, 8134 for a zero divisor); `CASE`, `COALESCE`, `ISNULL`, `IIF`, `CHOOSE`, `UNION` and `VALUES` type a money by the same precedence (an int past a smallmoney is Msg 220, a bigint 8115, a text 235, 293 or 294); `SUM` and `AVG` of a money or a smallmoney are a MONEY (an `AVG` cut to four places), `MIN` and `MAX` keep the type, and a window follows; `ABS`, `ROUND`, `FLOOR`, `CEILING`, `SIGN`, `POWER`, `DEGREES` and `RADIANS` of one are a MONEY (`POWER` is worked in a float and stops with Msg 232 past the type) and `SQRT` and `SQUARE` a FLOAT. A money cast to a whole number rounds half away from zero (Msg 237, 232 and 220 past the type), to text writes two decimals with no commas (`19.99`; `CONVERT` style 1 adds commas, style 2 writes four decimals, and a `char` is right-justified, Msg 234 when it is too short), `FORMAT` and `STR` read the exact amount, a string function reads a money as that text, and `TRIM`, `SUBSTRING`, `CHARINDEX` (argument 1), `PATINDEX` (argument 2) and `STRING_ESCAPE` refuse it with Msg 8116. A backend declares a money column with the type above (a float64 cell of such a column is read as the amount of its shortest text), and `CREATE TABLE` and `DECLARE` take `money` and `smallmoney` as these kinds. A column declared a money with no precision stays a float.

**A float function and the FLOOR, CEILING, ROUND, SIGN, POWER, DEGREES and RADIANS of a float are FLOAT columns.** `SELECT SQRT(4)` and `SELECT PI()` reached a client as an NVARCHAR (`2`, `3.141592653589793`), and `SQRT(4) * CAST(2 AS decimal(19,4))`, `CAST(2 AS decimal(19,4)) * FLOOR(2.5e0)` and `LOG(10) + CAST(2 AS decimal(19,4))` as a DECIMAL(38,7) (`4.0000000`) or a DECIMAL(20,4) (`4.3026`), because a function that had no type of its own was read as text and a text beside a decimal as a decimal; `SQRT`, `SQUARE`, `EXP`, `LOG`, `LOG10`, `SIN`, `COS`, `TAN`, `ASIN`, `ACOS`, `ATAN`, `ATN2`, `COT`, `PI` and `RAND` are now a FLOAT, and the six functions above take the type of a float argument, so a client reads FLOAT `2`, `4` and `4.302585092994046` as SQL Server does.

**A window function is a value, and a window reads the aggregates of its GROUP BY.** `x * 100.0 / SUM(x) OVER ()`, `SUM(x) OVER () - x`, `CAST(MAX(d) OVER () AS varchar(30))`, `CASE WHEN SUM(x) OVER () > 50 THEN ... END` and `ROUND(x * 100.0 / SUM(x) OVER (), 2)` stopped with `tsql: unexpected "-" after query` (or `expected AS, got "OVER"`), because a window function was read only as a whole select item, and `SUM(SUM(x)) OVER ()` over a GROUP BY stopped with `exec: unknown column "" in SELECT`; SQL Server reads and answers all of them, and the percent-of-total shape `x * 100.0 / SUM(x) OVER ()` is the one every BI client writes. A window function is now read wherever a value is read (the select list and the ORDER BY; anywhere else it is Msg 4108, a window inside a window or an aggregate Msg 4109, both before any row is read), so arithmetic, CAST, CASE and the functions wrap it, and a window runs over the grouped rows of its own query: `SUM(x) * 100.0 / SUM(SUM(x)) OVER ()`, `RANK() OVER (ORDER BY SUM(x) DESC)` and `SUM(COUNT(*)) OVER ()` with a GROUP BY, a HAVING (the window sees the groups that survive it) and an ORDER BY or TOP after it. `tds.ValWindow` is a new `ValueKind` and `ValueExpr.Window` a new field (the window function call of a `ValWindow`): a window that is the whole select item stays the item's `Window`, as before, and one inside an expression is a `ValWindow` node, so a backend that walks a `ValueExpr` for the columns it reads (a scan that fetches only what the query references) reads `ValueExpr.Window` as it reads `SelectItem.Window`. The surface suite gains four cases (percent of total, a total minus the row, a CAST of a window, and percent of total over a GROUP BY).

**A window's ORDER BY sorts a NULL key first, and two NULL keys are peers.** `ROW_NUMBER() OVER (ORDER BY x)` over a decimal `x` holding 1.10, 2.25, NULL, 0.05, 2.25 answered `1, 2, 3, 4, 5` (the input order) and a running `SUM(n) OVER (ORDER BY x)` the sums of the input order, because the window's sort read a NULL key as equal to every value; SQL Server puts a NULL first for an ascending key and last for a descending one, as this engine's ORDER BY does, and answers `3, 5, 1, 2, 4`. A NULL key is first (ascending) or last (descending) in `ROW_NUMBER`, `RANK`, `DENSE_RANK`, `NTILE`, `PERCENT_RANK`, `CUME_DIST`, `LAG`, `LEAD`, `FIRST_VALUE` and the running aggregates, and two NULL keys are peers (`RANK` gives both the same rank, a running `SUM` counts them together). `ORDER BY ROW_NUMBER() OVER (ORDER BY x DESC), id` is `4, 2, 1, 5, 3` over a column holding a NULL, as in SQL Server.

**The bare keyword `CURRENT_TIMESTAMP` is `GETDATE()` wherever a value is read, and is a datetime.** `SELECT CONVERT(varchar(30), CURRENT_TIMESTAMP, 121)` stopped with `exec: unknown column "CURRENT_TIMESTAMP" in expression`, as did `WHERE d < CURRENT_TIMESTAMP`, `DATEDIFF(day, d, CURRENT_TIMESTAMP)`, `COALESCE(d, CURRENT_TIMESTAMP)` and `ORDER BY CURRENT_TIMESTAMP`; only a bare `SELECT CURRENT_TIMESTAMP` worked, through the connection probe, which typed it an unnamed time (a DATETIME2(7) on the wire) and dropped an alias (`SELECT CURRENT_TIMESTAMP AS now` answered a column with no name). The lexer reads the word as a keyword, as SQL Server reserves it, and the parser reads it as the `GETDATE` call; the probe no longer answers it, so `SELECT CURRENT_TIMESTAMP` is a `datetime` (a DATETIME on the wire, as `GETDATE()` is) and keeps its alias. A column written in brackets (`[CURRENT_TIMESTAMP]`) is still a column.

**A date, time, datetime2 or datetimeoffset beside a bit, a text, a uniqueidentifier, another date or a datetime under + or - is the error SQL Server raises, and a datetime beside a datetime and a number minus a datetime are answered.** `CAST(d AS date) + CAST(1 AS bit)` and `CAST(d AS date) + 'a'` answered NULL where SQL Server stops with Msg 402 (`The data types date and bit are incompatible in the add operator.`, `... date and varchar ...`, the two names in the order of the operands, the text type named varchar, nvarchar or char as the operand declares it); a date, time, datetime2 or datetimeoffset beside another of those (`d1 - d2`) is Msg 8117 (`Operand data type date is invalid for subtract operator.`), beside a datetime or smalldatetime Msg 402, and beside a uniqueidentifier Msg 8117 naming the left operand. Each is found from the operand types before any row is read (a statement over no row stops too), and an operand inside an expression is checked before the operator around it, as SQL Server binds it (`1 + CAST(d AS datetime2) + 'a'` is Msg 206, the `1 +`). `MAX(date) - MIN(date)` is typed from its operand so it stops as well. A datetime or smalldatetime beside another one (`end_time - start_time`) answered NULL and is the datetime that many days from 1900-01-01 (a smalldatetime where both sides are one, a datetime otherwise), and `1 - <datetime>` answered NULL and is a datetime: 1900-01-02 minus the datetime, `1773-11-02 13:39:30.000` for 2026-03-01 10:20:30; a result outside the type, or a number that is no datetime, is Msg 8115 (`Arithmetic overflow error converting expression to data type datetime.`). The column is a `datetime` (a `smalldatetime` for two of them) on the wire where `1 - datetime` was an INT. The shared table `tds/sqlvalue/sqlvaluetest` gains 21 cases for these, each read from SQL Server 2022.

**`ABS` of the minimum of an int or a bigint is Msg 8115, and `0 - n` written out counts the digits of n plus one.** `ABS(CAST(-2147483648 AS int))` answered `2147483648` and `ABS(CAST(-9223372036854775808 AS bigint))` answered `-9223372036854775808` where SQL Server stops with Msg 8115 (`Arithmetic overflow error converting expression to data type int.`, `... bigint.`); the unary minus of the same minimums was already checked (1261) and is held by tests now. The parser wrote the minus of a number as `0 - n` and the evaluator could not tell it from a `0 - n` the report wrote out, so `0 - 5000000000` was typed `numeric(10,0)` (SQL Server: `numeric(11,0)`, a subtraction counts one digit more), as were `0 - 2147483648`, `0 - 9223372036854775807` and `0 - -5000000000`; the parser now reads the minus of an int literal as the negative literal it names, as SQL Server does (`-5` is a constant and `1.5 + -5` is `numeric(3,1)`), and a written `0 - n` is the subtraction it is (`1.5 + (0 - 5)` is `numeric(12,1)`). A smallint and a tinyint widen to an int under ABS, so only an int or a bigint overflows. The int SUM past its range is the aggregate typing of 1275.

**A decimal beside a whole-number expression is a decimal.** `price * (qty + 1)`, `price + (qty * 2)` and `1.5 + (CAST(5 AS int) + 1)` answered the right value in the engine but were typed bigint, so the TDS wire wrote the decimal as a whole number: `price * (qty + 1)` with price 19.99 and qty 5 reached a client as `119` where SQL Server answers `119.94` (`decimal(21,2)`). A whole-number expression is now read beside a decimal with the width of its type (an int is 10 digits, a bigint 19), the same as a column of that type, so the column is `decimal(21,2)` and the divisor of `price / (CAST(n AS bigint) + 1)` is read as a bigint (scale 22, as SQL Server). The same typing holds for ABS, LEN and the other functions of a whole result beside a decimal; LEN, DATALENGTH, YEAR, MONTH and DAY are still typed bigint where SQL Server types an int, so the decimal beside them is a few digits wider than SQL Server's.

**A negative number is a literal in an IN list, an INSERT row and an UPDATE assignment.** `x IN (-5, 3)`, `x NOT IN (-1, 0)`, `CASE WHEN 1 IN (-1, 1) THEN 1 ELSE 0 END`, `INSERT INTO t (a) VALUES (-5)` and `UPDATE t SET a = -1.5` stopped with `tsql: expected literal, got "-"` where SQL Server reads the minus as part of the number; the literal reader now takes a minus before a number (an int, a number past an int, a decimal, a float, with or without a space), so a categorical filter of integers that include a negative one reaches the engine and a backend as a list. An expression in an IN list (`IN (0 - 5, 3)`, `IN (ABS(-3))`) is still refused.

**`SUM` and `AVG` of whole numbers are typed as SQL Server types them, and `COUNT` is an int.** `SUM` of a tinyint, a smallint or an int column answered a float, a bigint column too, and `AVG` of one a float (`AVG` of 5 and 8 answered `6.5`), where SQL Server answers an int for the first three (a bigint for a bigint) and cuts an `AVG` of them toward zero to the same type (`6`); a count-like field reached a BI client as a FLOAT, and `COUNT(*)` as a BIGINT where SQL Server answers an int (`COUNT_BIG` is the bigint). They are typed and answered as SQL Server answers them in the plain aggregate (with GROUP BY and HAVING, and with no FROM), in a window (`SUM(n) OVER ()`, a running `SUM(n) OVER (ORDER BY id)`, `AVG(n) OVER (PARTITION BY g)`), in a PIVOT, and in the expression around them: `SUM(n) / COUNT(*)` divides whole numbers, `SUM(n) * 1.5` is `decimal(13,1)`, `COUNT(*) * 1.0 / SUM(COUNT(*)) OVER ()` is `decimal(24,12)` and `x / COUNT(*) OVER ()` over a `decimal(10,2)` is `decimal(21,13)`. A sum that leaves its type stops with Msg 8115 (`Arithmetic overflow error converting expression to data type int.`, or `bigint`) in the order the rows are read, so the sum of 2147483647, 1 and -5 stops and the sum of 2147483647, -5 and 1 does not, as in SQL Server; so does `SUM(n) * 1000000000` over an int `n`, and a `COUNT` past 2147483647. `COUNT_BIG(*) OVER ()` was refused (`exec: unsupported window function "COUNT_BIG"`) and is a window function now. `CHECKSUM_AGG` is an int (it was a bigint) and `APPROX_COUNT_DISTINCT` a bigint, also inside an expression. A SUM of a float, a decimal or a bit is unchanged (a bit stays a float where SQL Server stops with Msg 8117). Held by 94 statements from SQL Server 2022 with their column types, 15 shared-table cases and 21 surface cases.

**FORMAT of a number keeps every digit, rounds half away from zero and writes the .NET patterns.** `FORMAT(12345678901234567890, 'N0')` answered `12,345,678,901,234,567,168` (the digits of a double) where SQL Server answers `12,345,678,901,234,567,890`; `FORMAT(1.005, 'N2')` answered `1.00` (SQL Server `1.01`), `FORMAT(2.5, 'N0')` `2` (`3`), `FORMAT(0.1234, 'P2')` `12.34 %` (`12.34%`), `FORMAT(-1234.5, 'C')` `$-1,234.50` (`($1,234.50)`), `FORMAT(CAST(255 AS bigint), 'X4')` `FF` (`00FF`), and `FORMAT(12345.5, 'D')` a digit string where SQL Server answers NULL. FORMAT now reads the number as its exact digits (a whole number, a decimal of up to 38 digits, a double at 15 significant digits, a real at 7), rounds half away from zero, and writes the standard specifiers N, F, C, P, D, X, E, G and R and the custom patterns (`0`, `#`, `,`, `.`, `%`, a trailing comma that scales by a thousand, and the `;` sections for positive, negative and zero) as SQL Server 2022 does. Not yet read: a custom pattern whose digit placeholders are separated by text (`(###) ###-####` answers NULL) and the culture argument.

**A number with a decimal point of more than 38 digits is error 1007.** `SELECT 1234567890123456789012345678901234567890.5`, `SELECT 1.23456789012345678901234567890123456789` (39 digits), `SELECT 0.000000000000000000000000000000000000001` (39 decimals) and `WHERE x = 12345678901234567890123456789012345678.50` answered a float (`1.2345678901234568e+39`, `1.2345678901234567`, `1e-39`) where SQL Server stops at compile with Msg 1007 (`The number '...' is out of the range for numeric representation (maximum precision 38).`, the text as written without its sign); a number of exactly 38 digits is still read exactly.

**An integer literal written in more than 11 characters is a numeric of the digits after its zeros.** `SELECT 000000000001 / 3` answered `0` (an int divided by an int) and `SELECT 000000000001 + 2147483647` stopped with Msg 8115 where SQL Server reads `000000000001` as numeric(1,0) and answers `0.333333` and `2147483648`; `0002147483647 + 1` and `-000000000001 / 3` were wrong the same way, a literal of 11 characters or fewer (`00000000001`) stays an int, and the text of Msg 1007 for a whole number past 38 digits now keeps the zeros it was written with (`The number '0001234567890123456789012345678901234567890' is out of the range ...`).

**A float modulo is a type error, a float result past a double is Msg 8115, and a float divided by zero is Msg 8134.** `SELECT 1e3 % 7` answered NULL where SQL Server stops with Msg 402 (`The data types float and int are incompatible in the modulo operator.`), `1e3 % 7e0` with Msg 8117 (`Operand data type float is invalid for modulo operator.`), and the same for a real, a float column and a float function (`SQRT(4) % 2`), beside an int, a bigint, a decimal, a bit, a text or a NULL; `1e308 * 10`, `1e308 + 1e308`, `EXP(1000)`, `POWER(1e308, 2)`, `SQUARE(1e200)` and a `SUM` or `AVG` of floats past a double answered an infinity (a real past a real stops naming real) where SQL Server stops with Msg 8115 (`Arithmetic overflow error converting expression to data type float.`); `1e3 / 0` answered NULL where it stops with Msg 8134, and `SQRT(-4)`, `LOG(0)`, `ACOS(2)` and `COT(0)` answered a NaN or an infinity where it stops with Msg 3623 (`An invalid floating point operation occurred.`).

**A number that starts with a point is read.** `SELECT .5` stopped with `tsql: unexpected character "."` (and `x * .25`, `WHERE x > .5` and `.5e1` too) where SQL Server reads a number, `.5` as numeric(1,1) and `.5e1` as a float; a point that follows a name (`t.x`) is still a qualifier, and a leading-point number of more than 38 digits is Msg 1007.

**A value bound from an outer column or a sub-select keeps its type.** A bigint read from an outer row in a correlated sub-select (`(SELECT o.amount * 20000000)`), in a `CROSS APPLY` or `OUTER APPLY`, in `EXISTS` or `IN`, or the result of a scalar sub-select (`(SELECT MAX(amount) FROM orders) * 20000000`) was bound into the statement as a bare literal, and a literal is read by its value: a small bigint was an int, so the product stopped with Msg 8115 (`Arithmetic overflow error converting expression to data type int.`) where SQL Server keeps the bigint and answers `4000000000`; `CAST((SELECT MAX(d) FROM t) AS varchar(30))` over a date, a datetime2, a datetimeoffset or a time answered `Jan  1 2026 12:00AM` where SQL Server answers `2026-01-01`, `2026-01-01 04:25:13.50`, `2026-01-01 04:25:13.50 +05:00` and `04:25:13.12`; `i * 100.0 / (SELECT SUM(i) FROM r)` read the sum as one digit and answered `16.666666` as a `decimal(20,6)` where SQL Server answers `16.666666666666` as a `decimal(26,12)`; `(SELECT MAX(price) FROM items) % 2` over a decimal answered the whole number 1 where SQL Server answers `1.99`; and a clash named the wrong type (`CAST('2026-01-01' AS date) + (SELECT MAX(b) FROM t)` named `int` for a bigint) or was no error at all (`CAST(2.5 AS float) % (SELECT MAX(price) FROM t)` answered NULL where SQL Server stops with Msg 402). `tds.ValueExpr` has a new field `LitType`, the SQL type of a value bound from a column or a sub-select: the engine, the arithmetic, the clash errors and a CAST read it, and a backend that filters on the literal reads `Lit` as before and ignores it, so the filter is still offered to the backend. A scalar sub-select in a select list is typed as its result (`SELECT (SELECT MAX(d) FROM t)` is a date, not a text). A value bound from an int stays an int (`(SELECT MAX(n) FROM t) * 1000000000` over an int is still Msg 8115). Not changed: a correlated scalar sub-select in a select list is still typed as a text, and a cast of it reads the datetime text.

**A text beside a number in a CASE, COALESCE, ISNULL, IIF or CHOOSE is read as the number, and CHOOSE is typed by its choices.** `CASE WHEN 1 = 1 THEN 'a' ELSE 1 END` answered `a`; SQL Server types the answer as the number, so it reads the text as one: `'5'` and `' 5 '` are 5, `''` is 0, and a text that is no number stops the statement with SQL Server's error for the type: Msg 245 for an int (`Conversion failed when converting the varchar value 'a' to data type int.`) and a bit, 8114 for a bigint, float and numeric (`Error converting data type varchar to bigint.`), 248 for a text past an int (`The conversion of the varchar value '99999999999' overflowed an int column.`), 8115 for a text past a numeric or a bigint; `'2.5'` is 245 beside an int and 2.5 beside a float or numeric, `'1e2'` reads beside a float, and `'true'` and `'false'` beside a bit. A text that is not chosen is never read (`CASE WHEN 1 = 0 THEN 'a' ELSE 1 END` is 1), `ISNULL(CAST(NULL AS int), 'a')` is 245 where it answered `a`, and a text beside a text or a function the engine only guesses the type of is left as it was. A column named `nvarchar` makes the message say `nvarchar`. `CHOOSE(1, 1, 2.5)` is `1.0` (a numeric(2,1)), `CHOOSE(1, CAST(1 AS decimal(5,2)), CAST(2 AS decimal(10,4)))` is `1.0000`, `CHOOSE(2, CAST(1 AS decimal(5,2)), 7)` is `7.00`, `CHOOSE(1, 2147483647, 5) + 1` is Msg 8115 for an int, and a bigint choice makes it a bigint, where each answered the choice as it was; the index is not one of the choices. The index of a CHOOSE is read as an int: `CHOOSE('2', 10, 20)` is 20, `CHOOSE('x', 1, 2)` is 245, `CHOOSE(5000000000, 1, 2)` is 8115, `CHOOSE(1e10, 1, 2)` is 232, `CHOOSE(2.9, 1, 2)` is 2, a bit and a bigint are read, and a date, time, datetime2 or datetimeoffset index is the type clash of error 206 (a datetime error 257); each answered NULL. `CAST(CAST(1 AS bit) AS varchar(5))` is `1` where it was `true`. The text reader is `internal/textnum`. Not changed: a CASE of nothing but NULL (`COALESCE(NULL, NULL)` is error 4127 and `CASE WHEN 1 = 1 THEN NULL END` 8133 in SQL Server) answers NULL, because a NULL variable is substituted as the NULL constant; a text beside a smallint or tinyint is read as an int (CAST AS smallint and tinyint are typed int).

**The column of a UNION, UNION ALL, EXCEPT, INTERSECT and VALUES is typed by SQL Server's data type precedence.** `SELECT CAST(1 AS decimal(10,2)) UNION ALL SELECT 1.5e0` and `SELECT x FROM (VALUES (CAST(1 AS decimal(5,2))), (1.5e0)) t(x)` were a decimal(10,2) (and `1.50` in the VALUES column with the float first, a DECIMAL cell in a FLOAT column) where SQL Server types a float; `SELECT 1 UNION ALL SELECT 2.5e0` was an INT column holding 2.5, and `SELECT 1 UNION ALL SELECT CAST(2 AS bigint)` an INT column that could hold a bigint; arms past 38 digits kept the larger scale (`decimal(38,10)` beside `decimal(38,2)` was `decimal(38,10)`, SQL Server's is `decimal(38,2)`; `decimal(30,20)` beside `decimal(30,2)` is `decimal(38,10)`, `decimal(36,30)` beside `decimal(36,2)` `decimal(38,4)`, `decimal(38,4)` beside `decimal(38,0)` `decimal(38,0)`). A float beats a decimal, a decimal beats the whole numbers, the widest whole number beats the narrower, a bit beside a decimal is the decimal (it was the bit, with a decimal cell), and past 38 digits the digits before the point are kept and the scale gives way. A text beside a number is read as the number and is the error of that conversion where it is no number (`SELECT x FROM (VALUES ('a'), (1)) t(x)` is Msg 245; it answered `a` and `1`). The 120 pairs of money, bit, int, bigint, decimal, float, NULL and literals agree with SQL Server except those with a money arm, which the engine reads as a float. `exec.UnionDecimals` answers an error as well as the columns.

**CAST, CONVERT and TRY_CAST to a whole number raise SQL Server's errors, target by target (1276).** `CAST('abc' AS int)` answered NULL; it is Msg 245 (`Conversion failed when converting the varchar value 'abc' to data type int.`), `CAST('12.7' AS int)` and `CAST('1e2' AS int)` are 245 where they answered NULL, `CAST('' AS int)` is 0 where it answered NULL, `CAST('99999999999' AS int)` is Msg 248 (`The conversion of the varchar value '99999999999' overflowed an int column.`), `CAST(3000000000 AS int)` and a bigint or decimal past an int are Msg 8115 (`Arithmetic overflow error converting expression to data type int.`) where they passed through unchanged, and a float past an int is Msg 232 (`Arithmetic overflow error for type int, value = 10000000000.000000.`); a decimal and a float are cut toward zero (`CAST(2.9 AS int)` is 2). `TRY_CAST` and `TRY_CONVERT` keep answering NULL for each. The text is read by `internal/textnum`, the reader the CASE and UNION conversions use. The int, smallint, tinyint, bigint, bit, float, real, the date and time types, uniqueidentifier, money, smallmoney and PARSE are done.

**CAST, CONVERT and TRY_CAST to smallint and tinyint (1276).** `CAST(300 AS tinyint)` answered 300; it is Msg 220 (`Arithmetic overflow error for data type tinyint, value = 300.`), as are `CAST(-1 AS tinyint)` and `CAST(70000 AS smallint)` of an int, a smallint or a tinyint, while a bigint, a decimal or a numeric literal past the type is Msg 8115 (`Arithmetic overflow error converting expression to data type smallint.`) and a float is Msg 232 (`Arithmetic overflow error for type tinyint, value = 300.500000.`). A text that is no number is Msg 245 where it answered NULL, a text past the type is Msg 244 (`The conversion of the varchar value '300' overflowed an INT1 column. Use a larger integer column.`, INT2 for a smallint), and `''` is 0. `TRY_CAST` and `TRY_CONVERT` keep answering NULL for each. The result of a CAST to smallint or tinyint is a smallint or tinyint column, where it was an int, so a client that reads the column type sees `smallint` or `tinyint` as it does from SQL Server; `ABS` of one is an int, as in SQL Server. An ISNULL over a smallint or tinyint whose replacement does not fit the type stops the same way, Msg 220 for an int replacement and 8115 or 232 for the others, where it answered the replacement.

**CAST, CONVERT and TRY_CAST to bigint (1276).** `CAST('abc' AS bigint)` answered NULL; it is Msg 8114 (`Error converting data type varchar to bigint.`, nvarchar for an nvarchar column), as are `'12.5'` and `'1e2'`; a text, a decimal or a numeric literal past a bigint is Msg 8115 (`Arithmetic overflow error converting expression to data type bigint.`) where it answered NULL or the nearest bigint, and so is a float past a bigint (`CAST(1e19 AS bigint)` answered 9223372036854775807; SQL Server raises 8115 for a float here, not the 232 it raises for the other whole types). A text of `''` or a sign alone is 0. An ISNULL over a bigint whose replacement is a float past the range stops with 8115 where it stopped with 232. `TRY_CAST` and `TRY_CONVERT` keep answering NULL for each.

**CAST, CONVERT and TRY_CAST to bit (1276).** `CAST('abc' AS bit)` answered 1 (any text but `''`, `0` and `false` was true); it is Msg 245 (`Conversion failed when converting the varchar value 'abc' to data type bit.`), as are `'0.5'`, `'1e0'` and `'t'`. A text is read as a number (`'2'` and `'-1'` are 1, a number of any length is read, `'0'` and `'000'` are 0) or as `true` or `false` in any case, and `''`, a space and a sign alone are 0 where `''` answered NULL and a space answered 1. A decimal under one is 1 where it answered 0 (`CAST(0.5 AS bit)`, `CAST(CAST(0.0001 AS decimal(10,4)) AS bit)`, `CAST(1e-300 AS bit)`): every value but zero is 1, whatever its size, and a numeric literal past a bigint is 1 where it answered NULL. `TRY_CAST` and `TRY_CONVERT` answer NULL for a text that is no number where they answered true.

**CAST, CONVERT and TRY_CAST to float and real (1276).** `CAST('abc' AS float)` answered NULL; it is Msg 8114 (`Error converting data type varchar to float.`, `real` for a real, `nvarchar` for an nvarchar column), as are `'-'`, `'.'`, `'inf'`, `'nan'`, `'1,5'`, `'0x10'` and `'1.5.5'` (a text that Go would read and SQL Server does not); `''` and a space are 0 where they answered NULL, `'1d2'` is 100 (d is an exponent mark), and a text past a double is Msg 8115 (`Arithmetic overflow error converting expression to data type float.`). A text smaller than the smallest normal double (`'1e-310'`) is 0, as in SQL Server. A text past a real (`'3.5e38'`) is Msg 8115 for real, a number past a real (`CAST(1e39 AS real)`) is Msg 232 (`Arithmetic overflow error for type real, value = 999999999999999940000000000000000000000.000000.`) and one too small for a real is 0; both passed through unchanged. A bit casts to 1 or 0 where it answered NULL. The value of Msg 232 is written as SQL Server writes it, 17 significant digits then zeros (`CAST(1e23 AS int)` is `99999999999999992000000.000000`), where it wrote the exact digits of the double (`99999999999999991611392.000000`); this covers the 232 of every whole-number target. An ISNULL, COALESCE or CASE of a real beside a text that is no number names `real` in its Msg 8114, and the result of a CAST AS real carries the type name `real`. Not changed: a real is still carried and sent as a double, so `CAST(0.1 AS real)` keeps its 15 digits and `CAST(16777217 AS real)` is 16777217 where SQL Server rounds to 24 bits. `TRY_CAST` and `TRY_CONVERT` keep answering NULL for each.

**CAST, CONVERT and TRY_CAST to the date and time types (1276).** `CAST('abc' AS date)` answered NULL; it is Msg 241 (`Conversion failed when converting date and/or time from character string.`) for date, time, datetime2 and datetimeoffset, as is any text that is no date (`'2026-02-30'`, `'2026-13-01'`, `'25:00:00'`, `'x2026-03-06'`, year 0). For a datetime a text that has the shape of a date or a time and is not one (`'2026-02-30'`, `'25:00:00'`) is Msg 242 (`The conversion of a varchar data type to a datetime data type resulted in an out-of-range value.`, nvarchar for an nvarchar column) and any other text is 241; a smalldatetime says 242 the same way and Msg 295 (`Conversion failed when converting character string to smalldatetime data type.`) for the rest; a datetime or smalldatetime text with more than three fraction digits is 241 or 295. A datetime before 1753 or past 9999 (`'1752-12-31'`, `'9999-12-31 23:59:59.999'`, which rounds past the year), and a smalldatetime outside 1900-01-01 to 2079-06-06 23:59 after its rounding to the minute, are Msg 242 naming the type the value came from (varchar, date, datetime2); they passed through as the date they read. A number cast to a datetime or smalldatetime is the days since 1900-01-01 with the fraction of the day (`CAST(5.5 AS datetime)` is `1900-01-06 12:00:00.000`, where only an int was read and a float, a decimal and a bit answered NULL) and one past the type is Msg 8115 (`Arithmetic overflow error converting expression to data type datetime.`); a number cast to a date, time, datetime2 or datetimeoffset is Msg 529 (`Explicit conversion from data type int to date is not allowed.`, naming int, smallint, tinyint, bigint, decimal, float, real or bit), as is a date cast to a time and a time to a date, and `TRY_CAST` does not turn a 529 into NULL, as in SQL Server. The empty text and a space read 1900-01-01, as before. `TRY_CAST` and `TRY_CONVERT` answer NULL for every other error above.

**CAST, CONVERT and TRY_CAST to uniqueidentifier (1276).** `CAST('abc' AS uniqueidentifier)` answered NULL; it is Msg 8169 (`Conversion failed when converting from a character string to uniqueidentifier.`), as are an empty text, a text with no dashes, a character that is no hex digit, a short text, a text padded with spaces and an unclosed brace; a text of 36 characters with anything after it (or in braces) is read, as before. A number (`CAST(5 AS uniqueidentifier)`) or a date is Msg 529 (`Explicit conversion from data type int to uniqueidentifier is not allowed.`, naming int, bigint, numeric for a literal with a point, decimal, float, bit or the date type), which TRY_CAST does not turn into NULL; `TRY_CAST` and `TRY_CONVERT` of a text no GUID reads answer NULL. A cast of a number to a date, time, datetime2 or datetimeoffset names a literal with a point `numeric` in its Msg 529, as SQL Server does. Not changed: the result of a CAST to uniqueidentifier is still typed as text (a client reads a varchar column), and a uniqueidentifier cast to a number reads its text where SQL Server stops with 529.

**CAST, CONVERT and TRY_CAST to money and smallmoney (1276).** `CAST('abc' AS money)` answered NULL; it is Msg 235 (`Cannot convert a char value to money. The char value has incorrect syntax.`) and, for a smallmoney, Msg 293 (`Cannot convert char value to smallmoney. The char value has incorrect syntax.`), as are `'1e2'`, `'1.2.3'`, `'12 34'` and `'5$'`. A text is read as SQL Server reads an amount: spaces, a sign and a `$` in either order, commas anywhere among the digits, one point, and `''`, a space, `-` and `$` alone are 0 (`'$1,234.5'` is 1234.5, `'-$5'` is -5, `'1,,2'` is 12); an amount is rounded to 4 decimals half away from zero (`'1.23455'` is 1.2346), and a float by its binary value (`CAST(1.00005e0 AS money)` is 1.0001, `CAST(2.00005e0 AS money)` is 2). A text past a money is Msg 8115 (`Arithmetic overflow error converting expression to data type money.`), past a smallmoney Msg 294 (`The conversion from char data type to smallmoney data type resulted in a smallmoney overflow error.`); a numeric literal or a decimal past either is Msg 8115 naming numeric, a float is Msg 232 (`Arithmetic overflow error for type smallmoney, value = 300000.000000.`), an int past a smallmoney Msg 220, a bigint 8115 and a money past a smallmoney Msg 237; a date, time or datetime2 is Msg 529, which TRY_CAST does not turn into NULL, and a money or smallmoney cast to a date or a uniqueidentifier is Msg 529 naming money or smallmoney. `TRY_CAST` and `TRY_CONVERT` answer NULL for every other error above. A CAST to money or smallmoney carries the type name `money` or `smallmoney`. The value of Msg 232 is now written as SQL Server writes it for a float with digits after the point: 17 significant digits (a tie in the 17th goes down) cut to 6 decimals (a tie goes up), so `CAST(922337203685477.6e0 AS money)` says `922337203685477.620000` where it wrote `922337203685477.625000`. Not changed: a money is still carried as a float, so it prints without its four decimals (`5` where SQL Server prints `5.0000`) and a value past 2^53 units loses digits, a money as the source of another conversion (`CAST(2.5 AS money)` to int, which SQL Server rounds) is as before, and a datetime or smalldatetime cast to money answers NULL where SQL Server answers its days.

**PARSE and TRY_PARSE raise SQL Server's errors, and `tds.ValueExpr` has a `Parse` field (1276).** `PARSE('abc' AS int)` answered NULL, as `TRY_PARSE` does; it is Msg 9819 (`Error converting string value 'abc' into data type int using culture ''.`, `numeric` for a decimal), as is any text that does not read (`'12.5'`, `'1e2'`, `''`, a text past the type, `'31/12/2026'` for a date). `TRY_PARSE` keeps answering NULL. A text is read as .NET reads it for en-US: a whole number takes commas (`'1,234'` is 1234, `'1,,2'` is 12), a trailing sign (`'5-'` is -5) and a point with only zeros after it (`'5.0'` is 5), a decimal takes commas and a leading point, a float does not take a `d` exponent or commas, and a date is read as `CAST` reads it. Any value that is not a text is Msg 8116 (`Argument data type int is invalid for argument 1 of parse function.`, `NULL` for a NULL literal; TRY_PARSE does not turn it into NULL), and a target PARSE does not read (`bit`, `uniqueidentifier`, `varchar`) is Msg 10761 (`Invalid data type bit in function PARSE.`, `TRY_PARSE` for the other), raised before any row. The parser sets the new public field `Parse` on the `ValCast` of PARSE and TRY_PARSE and `Try` only for TRY_PARSE; a caller that reads `Try` alone for TRY_PARSE keeps what it read. Not changed: the `USING 'culture'` clause is not parsed (the statement is a syntax error, as before), a date is read by CAST's grammar so `PARSE('Mar 2026' AS date)` is an error where SQL Server reads it, and the culture is always en-US.

## v1.18.0 - 2026-12-03

**A time column the source gave a scale of 0 is a datetime2(0).** A time with no name and a scale of 0 was written as a datetime2(7), because the type had no way to say the 0 was declared: a PostgreSQL `timestamp(0)` reached a client with seven digits of fraction it does not hold. `types.Type` gains `ScaleDeclared`: where a backend sets it, the wire writes the column as a datetime2 of its `Scale`, 0 included, `CAST(x AS varchar)` of it writes a datetime2 with that many digits (none for 0) where an unnamed column writes the datetime text, and a column that says nothing stays the datetime2(7) a store's nanosecond needs. A named `datetime2`, `time` or `datetimeoffset` of scale 0 was already written at 0; `ScaleDeclared` changes nothing for it, a `date`, a `smalldatetime` or a `datetime`. A backend that does not set it is as before.

**A number with an exponent is a float literal.** `SELECT 1.5e0` answered `1.5` named `e0` and `SELECT 1e3 AS a` stopped with `unexpected "AS"`, because the lexer read a number as digits and points and an `e` after it as the start of a name. `<digits>[.<digits>]e[+-]<digits>` (`1.5e0`, `1e3`, `1E-2`, `2e+2`, `1.e3`) is one number, a float (`1e3 + 1` is `1001`, `CAST(1e3 AS int)` is `1000`, `CAST(1.5e0 AS decimal(5,2))` is `1.50`); an `e` that no digits follow stays a name (`SELECT 1 e` and `SELECT 1e` name the column `e`, `SELECT 1e3e` is 1000 named `e`), a hex literal keeps its own digits (`0x1e3` is 483), and a literal past a double is error 168 (`The floating point value '1e309' is out of the range of computer representation (8 bytes).`; one too small to hold is 0, as SQL Server reads it). A Tableau or Power BI calculation that writes a float constant in scientific notation (`1e6`, `2.5E-3`) now reads it.

**`MIN` and `MAX` of a date or time column keep its type through a CAST or a CONVERT.** `CAST(MAX(d) AS varchar(30))` over a `date` column answered `Mar  6 2026 12:00AM` where SQL Server answers `2026-03-06`, and the same for `MIN`, a `datetimeoffset` (the offset was lost), a `time`, a `datetime2(n)` (the digits of its scale) and a `smalldatetime`; the aggregate was replaced by its value before the CAST asked for its type, so the column's type was gone, although the aggregate's own output column kept it. The value that stands in for the aggregate is now typed with the column's type, so `CAST`, `CONVERT` (every style), `CONCAT`, `LEFT` and `DATEADD` over `MAX(d)` or `MIN(d)` read a `date` as a date. A bare `MAX(d)` was right and is unchanged.

**A date, time, datetime2 or datetimeoffset beside a number or a NULL stops from the types of its operands.** The type clash of v1.17.0 (error 206) was raised for each row that reached the operator and only for a value, so `CAST(NULL AS date) + 1`, `d + CAST(NULL AS int)` over a NULL, a NULL row and a statement over no row all answered NULL or nothing, where SQL Server stops at compile. The check now reads the types of the operands once, before any row is read: `date + 1`, `1 + date`, `date - 1`, `1 - date` (and `time`, `datetime2` and `datetimeoffset`) are error 206 whatever the values, `date + NULL`, `NULL + date` and `datetime2 - NULL` with a NULL that has no type are error 402 (`The data types date and NULL are incompatible in the add operator.`, `subtract` for a minus), a statement with a WHERE that keeps no row, a GROUP BY or an ORDER BY term, a derived table or a HAVING reads them all. A `datetime` or a `smalldatetime` beside a NULL or a NULL number is NULL, as in SQL Server, and `1 - datetime` is still NULL (SQL Server answers a date: not changed). A BI client that sent `[date] + 1` over a table that holds no row, or over a column that is all NULL, now gets the error it gets against SQL Server where it got an empty result or NULLs.

**An integer literal past an int64 is a numeric, and past 38 digits it is error 1007.** `SELECT 12345678901234567890` stopped with `strconv.ParseInt: value out of range`, where SQL Server reads it as `numeric(20,0)`; it is a `numeric(p,0)` of its digits (`99999999999999999999999999999999999999` is `numeric(38,0)`), so `12345678901234567890 + 1` is `12345678901234567891`, `12345678901234567890 / 10` is `1234567890123456789.000000`, `ABS`, `ROUND`, `SIGN`, `LEN`, `CONCAT` and `CAST(... AS decimal(38,0))` of it keep every digit, and a comparison or a filter against a bigint column is exact. A result past 38 digits is error 8115 (`99999999999999999999999999999999999999 + 1`). A literal of more than 38 digits is error 1007 at parse (`The number '999999999999999999999999999999999999999' is out of the range for numeric representation (maximum precision 38).`, the digits as written without the sign), as SQL Server stops. `toInt` of a decimal that does not fit an int64 is no longer a float's saturated value: a CAST of one to a whole type answers NULL, as the engine's other casts do. `FORMAT` of a number past 2^53 still reads it as a float.

**A CAST or CONVERT to a decimal that does not fit is error 8115, and a text that is no number is 8114.** `CAST(12.345 AS decimal(3,2))` answered NULL; it stops with `Arithmetic overflow error converting numeric to data type numeric.` as SQL Server does, named for the type of its source (`int`, `bigint`, `float`, `varchar`, `tinyint` for a bit, `numeric`), and `CAST('abc' AS decimal(3,2))` with `Error converting data type varchar to numeric.` (8114). A NULL stays NULL, a value that fits is rounded half away from zero as before, and `TRY_CAST`, `TRY_CONVERT` and `TRY_PARSE` keep answering NULL for what CAST raises: `tds.ValueExpr` gains `Try`, set by the parser for those three and for `PARSE`, which keeps its answer (SQL Server raises its own 9819 there; not built). A statement that reads a report column through a CAST to a decimal now stops on the first row that does not fit, as it does against SQL Server; the conversions to every other type answer as before (a bad text is NULL, a value past a whole-number type passes through). The shared table of expressions gains the first cases that stop: a `Want` that starts with `ERROR ` is the text of the error SQL Server raises.

**Whole-number arithmetic stops where SQL Server stops.** `2147483647 + 1` answered `2147483648`, `65536 * 65536` answered `4294967296`, `CAST(9223372036854775807 AS bigint) + 1` wrapped to `-9223372036854775808` and `1 / 0` answered NULL; they are error 8115 (`Arithmetic overflow error converting expression to data type int.`, `bigint`, `tinyint` or `smallint` for the type of the result) and error 8134 (`Divide by zero error encountered.`), as the decimal arithmetic has raised since v1.17.0. Two whole numbers operate in the wider of their types (an int and a bigint give a bigint, so `CAST(2147483647 AS int) + CAST(1 AS bigint)` is `2147483648`), a column a backend declares `tinyint` or `smallint` is checked in its own range, and the type of the result follows (a tinyint and a smallint give a smallint, an int and an int an int). A NULL operand answers NULL, as before. An integer literal that does not fit an int is the numeric SQL Server reads it as, `numeric(10,0)` and wider: `SELECT 5000000000` is a DECIMAL(10,0) column (it was a BIGINT), `2147483648 + 1` is `2147483649`, `9223372036854775807 + 1` is `9223372036854775808` where it wrapped, and `5000000000 / 3` is `1666666666.666666`; `-2147483648` is an int, as SQL Server reads it. A bigint aggregate keeps its type when its value is small (`MAX(id) * 1000` over ids of 5,000,000 is `5000000000`, not an int overflow). A client that built a field on `[int] + 1` over a column holding 2147483647 now gets the error SQL Server gives; the aggregate of an int column (`COUNT(*)` is an int, as in SQL Server) times a constant that does not fit an int stops too. `CAST(... AS smallint)` and `AS tinyint` are still read as int, so only a column a backend declares tinyint or smallint is checked in that range. `toInt` of a decimal no longer goes through a float.

**A window aggregate over a decimal keeps the decimal.** `SUM(price) OVER (...)`, `AVG`, `MIN` and `MAX` over a `decimal(10,2)` column reduced with floats and wrote the sum as a FLOAT column: `SUM` printed `5.6` where SQL Server prints `5.60`, `AVG` `1.8666666666666665` where it prints `1.866666`. A `SUM` over a decimal is now `numeric(38,s)` and an `AVG` `numeric(38,max(6,s))` cut toward zero, as the plain aggregates are (the same sum, `decSum`, serves both), over the frame of each row (the whole partition, or from the first row to the last peer of an `ORDER BY`), a frame with no value is NULL and a sum past 38 digits is error 8115; `MIN` and `MAX` already kept the cell and its type. A `SUM` or `AVG` over anything that is not a decimal column (a whole number, a float, a partition that mixes cells) is a float as before. A Tableau or Power BI running total or percent-of-total denominator over a decimal column now reads a DECIMAL(38,s) with its scale.

**`CASE`, `IIF`, `COALESCE` and `ISNULL` give the chosen branch the type SQL Server gives it.** The type of a `CASE` was its first branch's and the value the chosen branch's, so `CASE WHEN c THEN price ELSE 0 END` over a `decimal(10,2)` answered `0` (an int) where SQL Server answers `0.00`, `ISNULL(mn, 0)` over a `decimal(10,3)` answered `0` where it answers `0.000`, and `SUM(CASE WHEN c THEN price ELSE 0 END)`, the shape every BI client writes, summed a mix of decimals and ints as floats. A `CASE`, `IIF` or `COALESCE` over numbers now answers the highest type of its branches by data type precedence (float, then decimal, then bigint, int, smallint, tinyint, bit) and converts the chosen branch to it: a decimal beside a whole number or another decimal takes the larger scale and the larger count of digits before the point (a whole number counts with the digits of its literal or the width of its type: `CASE WHEN c THEN 1 ELSE 2.5 END` is `numeric(2,1)`, `1.0`), and past 38 digits keeps the digits before the point and gives up scale (`decimal(38,10)` beside `decimal(38,2)` is `decimal(38,2)`). An `ISNULL` answers the type of its first argument and converts the replacement to it, rounding half away from zero and cutting toward zero (`ISNULL(mn, 0)` is `0.000`, `ISNULL(CAST(NULL AS int), -2.9)` is `-2`), and raises 8115 where the replacement does not fit (`Arithmetic overflow error converting int to data type numeric.`) and 8114 for a text that is no number. `NULLIF` answers the type of its first argument. A bit beside a decimal, a text beside a number and a money (which the engine reads as a float) are left as they were. The aggregates over such a column follow: `SUM` of the `CASE` above is `numeric(38,2)`, `AVG` `numeric(38,6)`.

**`GETDATE`, `SYSDATETIME`, `CURRENT_TIMESTAMP` and `SYSDATETIMEOFFSET` answer the host's local time.** All of them read the clock in UTC, so a gateway on a host at Eastern time answered `14:15` at 9:15 AM; SQL Server answers the host's local time for these four and UTC only for `GETUTCDATE` and `SYSUTCDATETIME`, which stay UTC. `GETDATE`, `SYSDATETIME` and `CURRENT_TIMESTAMP` hold the local wall clock (a datetime has no zone, so it is a time in UTC that holds the local fields, as a stored datetime is), and `SYSDATETIMEOFFSET` carries the host's offset (`2026-12-03 09:15:30.5000000 -05:00`, `DATEPART(tzoffset, SYSDATETIMEOFFSET())` is -300). A calculated field a BI client built on `GETDATE()` (an age, "today", a rolling window, `DATEDIFF(day, d, GETDATE())`) now counts from the local day, as against SQL Server; on a host at UTC nothing changes. The report evaluator's own `GETDATE` already answered the local wall clock with its offset, so the two now agree. The surface suite gains a case for each of the three reads (`GETDATE/is-local-time`, `SYSDATETIME/is-local-time`, `SYSDATETIMEOFFSET/carries-the-host-offset`: they compare with the host's own offset, so they prove the rule on a host not at UTC).

## v1.17.0 - 2026-12-02

**A text function over a NULL answers NULL.** `UPPER`, `LOWER`, `SUBSTRING`, `LEFT`, `RIGHT`, `REPLICATE`, `STUFF`, `QUOTENAME`, `PATINDEX`, `CHARINDEX` with a NULL start, `TRANSLATE`, `STR` with a NULL length, `SOUNDEX` and `DIFFERENCE` answered the empty text (or a number computed from it) for a NULL, so `GROUP BY LOWER(s)` put the NULL rows and the empty-text rows in one group and a client read `''` where SQL Server answers NULL. `CONCAT` and `CONCAT_WS` still skip a NULL, as SQL Server does. The same functions read a number as its text (`UPPER(12)` is `12`, `CONCAT(1, 'x', 2.50)` is `1x2.50`, `LEFT(12345, 2)` is `12`) where they read it as the empty text, `QUOTENAME` takes the quote characters SQL Server takes (`(`, `<`, `{`, a backtick, and NULL for any other or for a text over 128 characters), `REPLICATE` and `SPACE` of a negative count answer NULL, `TRANSLATE` reads letters in either case and takes the first of a repeated character, and `SOUNDEX` answers `0000` for a text that does not start with a letter and treats H and W as vowels (`Ashcraft` is `A226`).

**`DATETIMEFROMPARTS`, `TODATETIMEOFFSET`, `SWITCHOFFSET` and `SYSDATETIMEOFFSET` are dates to the client.** They answered a time in a text column (Go's time text over a client's wire), as `DATEADD` and the others did until 1240. `DATETIMEFROMPARTS` is a `datetime` and the other three are a `datetimeoffset`, so a tool that reads the column type sees a date where it saw text, and a derived table or CTE that holds the column passes its type on (`CAST(x AS varchar(40))` over a computed `datetimeoffset` writes its offset: `2024-01-02 03:04:05.0000000 +05:00`). `TODATETIMEOFFSET` and `SWITCHOFFSET` also read a text as the date it names (a text that ends in an offset keeps it; none reads as UTC), where a text answered NULL. The surface suite gains a type case for each of the four functions and a text case for the two.

**A datetime plus a fraction of a day counts in ticks.** `datetime + 0.3333` answered `07:59:57` (whole seconds) where SQL Server counts the fraction in the 1/300 s ticks a datetime holds, `round(n * 86400 * 300)`, and answers `07:59:57.120`; `d + 0.00001` is 259 ticks (`.863` from midnight), `d - 0.000001` is 26 ticks back. The rule is `sqlvalue.AddDays(t, n)`, which the gateway and the report evaluator both call; `PlusDays` (v1.16.0) is deprecated, as it counts in whole seconds. `RoundTime(t, "datetime", _)` holds a datetime to its tick (`CAST('...13.125' AS datetime)` is `.127`, `23:59:59.999` is the next midnight), and a smalldatetime plus a number stays on its minute (`CAST('10:00' AS smalldatetime) + 0.3333` is `18:00:00`).

**A date, time, datetime2 or datetimeoffset plus a number is a type clash, as in SQL Server.** `CAST('2026-03-06' AS date) + 1` answered the next day; it stops with error 206, `Operand type clash: date is incompatible with int` (`numeric`, `float`, `bigint`, `tinyint`, `smallint`, `decimal`, `real` or `money` for the type of the number), for the four types, a column of one, a derived table or CTE that holds it and the date functions that return one (`DATEFROMPARTS`, `EOMONTH`, `DATEADD` over a date, `TODATETIMEOFFSET`). A datetime and a smalldatetime take a number, as before. A BI client that sent `date + 1` now gets the error where it got the next day: write `CAST(d AS datetime) + 1` or `DATEADD(day, 1, d)`. The error is raised for each row that reaches the operator (SQL Server stops at compile time), and a NULL date or a NULL number is not checked, so it still answers NULL. The surface suite gains `Case.WantError` and seven cases for the rule.

**A decimal column keeps its scale and its exactness through the engine.** A column that declares its precision and scale as a decimal (`types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}`) now reaches every expression as a `sqlvalue.Decimal` at that scale, whatever a backend answers for it (a float64, a whole number or a text; the backend's own rows are not written): `price * 2.00` is `39.9800` where it was a float, `CAST(price AS varchar(10))` and `CONVERT` write `19.99`, `SUM(price)` is `25.50` (numeric(38, s)), `AVG(price)` is `8.500000` (numeric(38, max(6, s)), cut toward zero as SQL Server cuts it: `0.006666`), `MIN` and `MAX` keep the scale, and a SUM or AVG of nothing is NULL where `SUM` answered 0. A SUM past 38 digits is error 8115. A `VALUES` constructor and a UNION whose column holds decimals (and whole numbers, which count with the digits of their literal) give the column one type: `VALUES (2.5), (10.25)` is `2.50` and `10.25`, `VALUES (1), (2.5)` is `1.0` and `2.5`. A text beside a decimal is read as a number of the decimal's own type (`2.5 + '1'` is `3.5`, `2.50 + '1.234'` is `3.73`; error 8114 for a text that is no number, 8115 for one that does not fit). The wire type of a decimal column was already `decimal(p,s)`; a client now reads the exact value at that scale (a Tableau or Power BI field built on a decimal column sees `19.99` and `39.9800` as numbers with their digits, where it saw a float). A decimal column that declares no precision stays a float64, as before.

**Decimal arithmetic raises SQL Server's errors.** `ROUND(9.99, 1)`, a decimal product past 38 digits and a sum past them are error 8115 (`Arithmetic overflow error converting expression to data type numeric.`), `POWER(99999999.9, 9)` is 8115 (`converting float to data type numeric.`), and `5.5 / 0.0`, `5.5 % 0.0` and a decimal divided by a zero decimal or whole number are error 8134 (`Divide by zero error encountered.`); they answered NULL. `sqlvalue.ErrDecimalOverflow` and `ErrDivideByZero` carry their number (`SQLNumber() int`). A NULL operand still answers NULL before any error. Not changed: a CAST to a decimal that does not fit answers NULL (SQL Server raises 8115), and a whole number divided by zero answers NULL (SQL Server raises 8134).

**A date or time column is written as its own type, with its own fraction of a second.** The wire wrote every date and time as DATETIME2(0), so a millisecond never reached a client, a `date` arrived with a clock, a `time` and a `datetimeoffset` arrived as a datetime2 and a datetimeoffset lost its offset (a client read the instant in UTC). A column now follows its type name and scale: `date` is DATEN, `time(n)` TIMEN, `datetime2(n)` DATETIME2N, `datetimeoffset(n)` DATETIMEOFFSETN (the time and date in UTC and the offset in minutes, as SQL Server sends it), `datetime` DATETIMN of 8 bytes (days and 1/300 s ticks, so `.125` is `.127`) and `smalldatetime` DATETIMN of 4; a time with no name is a datetime2 at its scale or at 7, which holds what a store gives. The value is held to the type's precision and written as the wall clock of the value, or, for a datetimeoffset, as UTC with its offset. The scale is carried in `types.Type.Scale` for a time, datetime2 and datetimeoffset: `CAST(x AS datetime2(3))` is 3 (7 with no digits, as SQL Server), `GETDATE()` is a `datetime`, `SYSDATETIME()` a `datetime2(7)`, `TODATETIMEOFFSET` and `SWITCHOFFSET` have the scale of their argument (`TODATETIMEOFFSET(DATETIMEFROMPARTS(...), '+05:00')` is `.123 +05:00`, 3 digits, as SQL Server writes it, where the text had 7). A backend that names a time type and gives no scale for it is written at scale 0; one that names none is written at 7. A client that read `datetime2(0)` reads the true type, so a Tableau, Power BI or SSMS field built on a date column changes its data type; the surface suite gains a case for each type (`wantTime`).

## v1.16.0 - 2026-12-02

**A datetime plus or minus a number answers the date.** `d + 1`, `1 + d` and `d - 1` answered NULL, where SQL Server adds the days; a fraction of a day adds seconds (`d + 0.5` is twelve hours later), a NULL or a result outside years 1 to 9999 answers NULL, and the column keeps the date's own type. The rule is `sqlvalue.PlusDays(n)`, the DATEADD that `datetime + n` is, for any evaluator that wants the same rule. A date, time, datetime2 or datetimeoffset value is also answered where SQL Server stops with error 206, because the gateway does not know a value's SQL type at the operator; `n - d` stays NULL (SQL Server answers a date).

**`iso_week` is a datepart.** `DATEPART(iso_week, d)` (also `isowk` and `isoww`), `DATENAME(iso_week, d)` and `DATETRUNC(iso_week, d)` (the Monday of the ISO week) answered NULL; they answer as SQL Server does (`'2026-03-06'` is week 10, `'2024-12-29'` is 52, `'2021-01-03'` is 53). `DATEADD` and `DATEDIFF` do not take it, as in SQL Server, and answer NULL. `sqlvalue.DatePartName` knows the three spellings, `sqlvalue.DatePart` counts the week, and `sqlvalue.DateAdd` and `sqlvalue.DateDiff` refuse it with `ErrDatePart`.

**GROUP BY takes an expression.** `GROUP BY DATEPART(week, d)`, `GROUP BY YEAR(d), MONTH(d)`, `GROUP BY n % 2` and `GROUP BY CASE ... END` were refused with `tsql: unexpected "(" after query`, because a GROUP BY term had to be a column. A term that is an expression is computed for each row and grouped on; `tds.Query` gains `GroupExprs`, and each expression is named in `GroupBy` by a synthetic column (`__grp0`, ...). A backend that pushes a GROUP BY down (`tds.Aggregator`) is not offered a query with `GroupExprs`: the engine aggregates it over the scan. An ORDER BY or HAVING expression may now read a column of the group that the select list leaves out (`ORDER BY DATEPART(week, d)` beside `SELECT COUNT(*)`), which was refused with `unknown column`. A backend that projects the columns it fetches must read `GroupExprs` (and an ORDER BY term's `Expr`) as well as `GroupBy`.

**A computed date is a date to the client, and DATEPART and DATEDIFF are numbers.** The type of a computed column came from its function name, and every function but a short list was text, so `DATEADD(month, 1, d)` over a stored datetime reached a client as `2026-04-06 16:25:13.123 +0000 UTC` in a text column. `DATEADD` and `DATETRUNC` now have the type of their date argument (a text argument is a datetime for DATEADD and a datetime2 for DATETRUNC, as in SQL Server), `EOMONTH` and `DATEFROMPARTS` are dates, `DATEPART` is an int and `DATEDIFF` and `DATEDIFF_BIG` are bigints (SQL Server types DATEDIFF as int and stops past it with error 535; the gateway keeps its larger answer and the wider type). A tool that reads the column type sees a date or an integer where it saw text, so a Tableau or Power BI field built on one of them changes from a text field to a date or number field; every client already reads a stored datetime column this way, and the wire type is the same one. A derived table or CTE that holds the column passes its type on, so `CONVERT(varchar, x, 121)` over a computed `date` writes `2026-03-07`, as SQL Server does. The surface suite (`tdstest.RunSurface`) gains a case for the type of each of the seven functions.

**A decimal keeps its scale and its rounding.** The gateway held a decimal as a float64, so `ROUND(2.675, 2)` printed `2.68`, `ROUND(2.5, 0)` `3`, `ABS(-2.50)` `2.5`, `SIGN(2.50)` `1`, `POWER(2.5, 2)` `6.25`, `5 / 2.0` `2.5` and `CAST(2.345 AS decimal(10,2))` `2.345`; they answer `2.680`, `3.0`, `2.50`, `1.00`, `6.3`, `2.500000` and `2.35`, as SQL Server does, and the eleven cases the shared table listed as drift are gone from it. A decimal literal (`2.50`), a CAST or CONVERT to decimal or numeric (`decimal(10,2)`; `decimal` alone is `decimal(18,0)`, so `CAST(2.5 AS decimal)` is `3`) and what `+`, `-`, `*`, `/` and `%` make of them, with ROUND, ABS, SIGN and POWER, are now held exactly as `sqlvalue.Decimal` (new, exported, additive) with SQL Server's result precision and scale (`10 * 2.50` is `25.00`, `5 / 2.0` is `2.500000`), and reach a client as a `decimal(p,s)` column written with its own digits. `tds.ValueExpr` gains `Dec` (the exact value of a decimal literal; `Lit` still holds the float64, so a backend that reads `Lit` is unchanged), `CastPrec` and `CastScale`. A decimal beside a float, a text or a number a backend returned (a decimal column arrives as a float64) is still a float64, and an aggregate over a decimal expression answers as a float, so `SUM(d * 1.50)` prints `16.75` where SQL Server prints `16.7500`; what SQL Server stops with error 8115 or 8134 for (`ROUND(9.99, 1)`, `5.5 / 0.0`, a result that does not fit) answers NULL, as a division of whole numbers by zero does here. `tds.Rows` consumers see a `sqlvalue.Decimal` where a float64 was: it prints with `%v`, `sqlvalue.Decimal.Float64()` is the float, and a backend that wants to answer a decimal exactly may return one.

**`tzoffset` is a datepart.** `DATEPART(tzoffset, x)` (also `tz`) answers the minutes of the UTC offset a datetimeoffset cast or a text with an offset carries (`'2026-03-06 10:00 +01:00'` is 60, `-05:30` is -330), and `DATENAME(tzoffset, x)` writes it as `+01:00`; `DATEADD` and `DATEDIFF` do not take it, as in SQL Server. A time read from a stored column holds UTC, not the offset its source stored, so `DATEPART(tzoffset, col)` over anything that reads a column is refused with that reason (an answer of 0 would be wrong against a source that stores an offset); a date, time or datetime value that is no datetimeoffset answers 0 where SQL Server stops with error 9810, as the gateway cannot tell the types apart at the call. `sqlvalue.DatePartName` knows both spellings, `DatePart` reads the zone, `OffsetText` writes the DATENAME form and `ParseDateWithOffset` reads a text that ends in an offset.

## v1.15.0 - 2026-12-02

**A new exported package, `tds/sqlvalue`, holds the functions of values that follow SQL Server's rules.** It reads and writes date text by CONVERT style (`ParseDate`, `FormatDate`, `FormatDateAs` with the Hijri styles, `HijriToGregorian`), counts dateparts (`DatePartName`, `DatePart`, `DateAdd`, `DateDiff`), rounds a time, datetime2, datetimeoffset or smalldatetime (`RoundTime`) and holds LEN, LTRIM, RTRIM, TRIM, REPLACE, REVERSE, CHARINDEX and CHAR (`Len`, `LTrim`, `RTrim`, `Trim`, `Replace`, `Reverse`, `CharIndex`, `Char`). Another evaluator of T-SQL can call them and get the answers the gateway gives. `tds/sqlvalue/sqlvaluetest` is a table of 367 expressions with the text SQL Server 2022 prints for each, for the suite of any evaluator that uses the package. No dependency is added and no exported name is removed.

**Some answers change, each from a wrong answer to SQL Server's.** `DATEPART(week, d)` was the ISO week and is the week of DATEFIRST 7 (`'2023-01-01'` is week 1, `'2024-12-29'` is 53); `DATEDIFF(week, a, b)` was the whole days divided by 7 and counts the Sundays crossed (`'2026-12-05'` to `'2026-12-06'` is 1); `DATEPART` and `DATEADD` of a microsecond or a nanosecond were NULL and answer; `TRIM` removed every white space and removes spaces only (`TRIM(CHAR(9) + ' a ')` keeps the tab); `CHAR(128)` to `CHAR(255)` were one raw byte and are the character of code page 1252 (`CHAR(128)` is the euro sign); `LEN`, `LTRIM`, `RTRIM`, `TRIM`, `REPLACE`, `REVERSE` and `CHARINDEX` of a NULL are NULL where they answered 0 or empty text, and of a number read the number's text (`LEN(12345)` is 5, `REVERSE(12345)` is `54321`).

**CONVERT to text writes every style, by the type of its source.** Styles 26 to 35, 115, 130 and 131 were not written, and style 127 ended in Z for every type where only a datetimeoffset has the Z. A date, time, datetime2, datetimeoffset or smalldatetime now writes the form of its own type, with the fraction digits of its scale (`CONVERT(varchar, CAST('2026-03-06' AS date), 121)` is `2026-03-06`), and a CAST to smalldatetime rounds to the minute and a CAST to time, datetime2 or datetimeoffset to its scale.

Still different from SQL Server, and listed in `internal/engine/sqlvalue_table_test.go`: a decimal is held as a float64, so `ROUND(2.675, 2)` prints `2.68` where SQL Server prints `2.680`, `ABS(-2.50)` prints `2.5`, `CAST(2.345 AS decimal(10,2))` is not rounded to its scale, and `5 / 2.0` prints `2.5` where SQL Server prints `2.500000`; `datetime + 1` is NULL.

## v1.14.0 - 2026-11-26

**A uniqueidentifier is compared, tested, ordered and cast as SQL Server does.** A comparison, IN or BETWEEN with a uniqueidentifier column compared its text with the other side's text, so a GUID written in braces (`'{F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE}'`) or followed by more text (`'...6AFEXX'`) found nothing where SQL Server finds the row, and a text that is no GUID (`'xyz'`, no dashes, a moved dash, a `G`, a leading space, an empty text, one brace) found nothing or the other members where SQL Server stops with error 8169. The other side is now read as SQL Server reads it (8-4-4-4-12 hex digits, in braces or not, the characters after the 36 ignored, either case), every member of an IN list is read before the first is compared, and a number beside a GUID is error 206 (`Operand type clash: uniqueidentifier is incompatible with tinyint`). `<`, `>`, `<=`, `>=`, ORDER BY, MIN and MAX order a uniqueidentifier by its bytes as they lie in memory, the last group first, as SQL Server does, where they ordered the text. `TRY_CAST(x AS uniqueidentifier)` answers the GUID, in upper case, for a text SQL Server reads and NULL for any other, where it answered the text as written.

**NULL sorts first.** ORDER BY and the sort after a GROUP BY treated a NULL as equal to every value, so a NULL could stand anywhere among the others and the order of the rest depended on where it was; NULL now sorts before every value in an ascending sort and after every value in a descending one, as SQL Server does.

**An error can carry its number.** An error that has an `SQLNumber() int` method is sent to the client under that number (8169 and 206 above, as `Msg 8169`), where every error was number 0; `wire.BuildErrorNumber` writes the ERROR token with a number, and `wire.BuildError` is unchanged.

Not changed, and still different from SQL Server: `g + 'x'` (error 402), `CAST(g AS varchar(10))` (error 8170), `ISNULL(g, 'xyz')` and a UNION of a uniqueidentifier with a text (error 8169) answer a value, and a CAST of a text that is no GUID answers NULL where SQL Server raises error 8169 (as every CAST does in this engine). A type clash is raised for each row that reaches the comparison, not before any row is read.

## v1.13.0 - 2026-11-04

**Read this before upgrading: some queries now answer differently, and all of them were wrong before.** No exported API was removed; `tds.ValueExpr` gains `CastLen`, and the comment on `OpLike` says its value may be an expression. A query copied from SQL Server Management Studio now runs where it was refused. A few queries change what they return, each from a wrong answer to the right one.

**Comments never split a batch.** A `;` inside a `/* */` or `--` comment ended the statement, and a statement that began with a comment was not recognised as a DECLARE. The batch splitter now reads comments, strings and `[names]`, block comments nest as in T-SQL, and each statement's leading comments are dropped before it is read.

**Any word T-SQL does not reserve is an alias.** `SELECT x AS first` was refused, because after AS only a plain identifier was accepted. Any non-reserved word now names a column or a table, in the `name = expr` form and in a VALUES column list too.

**Set operations work in every subquery.** UNION, INTERSECT and EXCEPT were read only at the top level and in CTE bodies. They now work in derived tables, JOIN and APPLY bodies, scalar subqueries, EXISTS and IN. Also: `COUNT(*) + 1` and `MIN(x) + 'x'` are expressions, and `FROM (VALUES ...) v(x)` works.

**A correlated subquery sees the outer row everywhere.** Outer values were bound into a subquery's WHERE only, so a FROM-less APPLY body could not read the outer row.
- They now bind in the select list, CASE, nested derived tables, set-operation arms, table-function arguments and nested subqueries. A name the subquery defines itself wins, as in SQL Server.
- Wrong answers fixed along the way: correlation was checked against the FROM alias only. A subquery that read a joined table ran once up front and answered from the wrong column. Correlated counts came back 0, and correlated subqueries over a derived table returned NULL.
- A table function used as the FROM now honours its joins, and `alias.*` on a single table, derived table or table function expands to its columns instead of an empty row.

**LIKE takes an expression.** `LIKE col`, `LIKE 'Smi' + '%'` and `LIKE @x + '%'` were refused. Any expression is now the pattern: one built from constants is folded before the backend sees it, and one that reads the row is evaluated per row. BETWEEN bounds are expressions too. LIKE now has its own matcher, so `[ -]` sets match, and NULL on either side never matches.

**CONVERT to a date keeps its style.** `CONVERT(date, '05/01/1980', 101)` and TRY_CONVERT returned the text unchanged. The parser now keeps the style and the declared length. DATE, DATETIME, DATETIME2 and SMALLDATETIME conversions return dates read per style, and a datetime converted to text is formatted per style. A datetime compared with text such as `'01/01/2025'` compares as dates, and DATEADD and YEAR take text.

**NULL comparisons follow three-valued logic.** A comparison with NULL was FALSE, so `NOT (col = 'x')` returned the NULL rows, as did NOT IN, NOT BETWEEN, NOT LIKE and NOT over AND or OR. UNKNOWN now stays UNKNOWN through NOT, AND and OR in WHERE, ON, HAVING and CASE WHEN. A WHERE conjunct is no longer pushed to the NULL-supplying side of an outer join, so `LEFT JOIN ... WHERE r.id IS NULL` returns the unmatched rows.

**Trailing spaces do not count in a comparison.** `'ab' = 'ab   '` was false. Comparison, GROUP BY, DISTINCT, NULLIF and set operations now ignore trailing spaces, as SQL Server does, and `CHAR(n)` and `NCHAR(n)` pad to n. LIKE ignores the value's trailing spaces but not the pattern's.

**A statement ends where the next one starts.** Only `;` ended a statement, so a DECLARE took the rest of the batch, `SET NOCOUNT ON` followed by a query dropped the query, and `SELECT 1 SELECT 2` failed. A statement now ends at a word that can only start another. UPDATE, DELETE and MERGE end at a SET that is not their own.

**More of T-SQL is accepted.** `COUNT(DISTINCT x) + 1`, through the additive field `tds.ValueExpr.AggDist`. `LIKE ... ESCAPE`, through the additive field `tds.Predicate.Escape`; a pattern with ESCAPE reaches a backend only as an expression, never as pattern text. And `GROUP BY` on a qualified column such as `u.name`.

**Dates and text convert as SQL Server converts them.**
- TIME keeps the clock on 1900-01-01, and DATETIMEOFFSET keeps its offset. Both, and datetime2, round to their declared precision.
- A date converted to text with no style reads as SQL Server writes it for its type.
- CONCAT and every string function given a date use that text; before, CONCAT dropped the date and `LEFT(<date>, 3)` was empty.
- `CAST` and `CONVERT` to char or varchar with no length cut at 30, and a variable declared with no length holds 1.


## v1.12.0 - 2026-10-20

**`Server.CloseSessions` ends live sessions.** A host can end every session a predicate selects, as
`KILL` does, for example when the login behind them is disabled or its password changes. The
predicate sees each session's `SessionInfo` and the `Principal` it signed in as, and runs outside the
registry lock, so it may consult a backend. The session's connection closes; its logout is audited
as usual.

## v1.11.0 - 2026-09-21

**Read this before upgrading: query results may change.** No exported API moved - every change is
in `internal/` - so this is a minor release only to signal that. Three of the fixes alter what a
query returns or how it behaves, and all three change a wrong answer into a right one.

These close the four root causes of a multi-agent probe of the gateway (48 agents, 21 confirmed
findings). Three of the four returned a clean, plausible, WRONG or EMPTY result with no error,
which is worse than a failure: nothing tells you to look.

**A comparison across types converts instead of comparing text.** `compareCS` fell through to
`fmt.Sprintf("%v")` on any type pair it did not model and returned a CONFIDENT answer. As text
`"99.50"` sorts after `"100"`, so `amount > 100` matched a row holding 99.50; `WHERE name > 1`
matched 2 of 2 named rows. Mixed types now convert the way SQL Server converts them - the text side
becomes the number or the datetime - and a pair that genuinely cannot be ordered reports that
instead of inventing an order. WHERE reads it as UNKNOWN and drops the row, ORDER BY treats it as a
tie: the handling NULL already had.

*Limit:* SQL Server RAISES on an impossible conversion. This returns UNKNOWN, which drops the row
silently. Better than a confident wrong answer, still not the real behaviour.

**A cancelled caller stops the query.** `internal/exec`, `internal/engine` and `internal/tsql` held
zero `ctx.Done()`/`ctx.Err()` checks between them, so an abandoned statement ran to completion -
25m24s on one join with the client long gone. The per-join and per-outer-row loops now check, and
report the cause (`query cancelled at join <table>: context canceled`) rather than a bare failure.
A query that is cancelled now returns an error where it previously returned rows.

**An unqualified WHERE column reaches the scan.** A bare column - legal T-SQL, and what a
hand-written correlated subquery usually contains - was dropped from the pushdown because the
filter was kept only when every column carried an `alias.` prefix, so each join side was scanned
whole. A bare column is now resolved to its owning side when exactly one table in scope holds that
name. Ambiguous and unknown names are left alone and ambiguity stays refused, as SQL Server refuses
it: attributing a column to the wrong side would drop rows that belong in the answer.

**Formatting and lint.** gofmt under Go 1.26, De Morgan's law in two comment scanners, and a `Db`
initialism. No behaviour.

*A fourth root cause - pushdown emitting the client's text against a different stored encoding -
lives in the backend, not here, and is fixed in haystak-tds-eav.*

## v1.10.0 - 2026-09-21

**Setting `TLSConfig` now REQUIRES encryption.** It previously only offered it: the client's
PRELOGIN byte decided, so a client advertising `ENCRYPT_NOT_SUP` - or an on-path attacker flipping
that one byte - downgraded the session to cleartext and the TDS login password crossed the wire
recoverable by inspection. It is obfuscated (XOR 0xA5 plus a nibble swap), not encrypted. An
operator who set `TLSConfig` saw "TLS enabled" logged and had no setting that would refuse the
downgrade.

A refused client is now answered `ENCRYPT_REQ` (0x03) before the close, so it can report why it
failed. That constant was declared and sent by no code path until now.

An unparseable PRELOGIN also fails closed when encryption is required; it previously fell through
to plaintext silently, which made a malformed packet a downgrade primitive.

**`Server.AllowPlaintext`** opts back into the old behaviour for a deployment that cannot move yet.
The field is inverted deliberately so Go's zero value is the safe one: a `Server` literal that sets
only `TLSConfig` requires encryption. A `RequireTLS bool` would have made the dangerous behaviour
the default again.

A listener with no `TLSConfig` is unchanged: plaintext, promising nothing.

**Upgrading.** This is a behaviour change, not a patch. If you run a TLS-configured listener that
real clients reach with `Encrypt=no`, either fix those clients or set `AllowPlaintext: true`
knowingly.

## v1.9.1 - 2026-09-17

Several queries returned wrong results with no error, and valid CTE queries were refused.

**A set operation inside a CTE kept only its first arm.** `UNION`, `UNION ALL`, `INTERSECT` and
`EXCEPT` were applied only at the top level of a statement. Inside a `WITH` body every arm after the
first was dropped, so `WITH v AS (SELECT 1 x UNION ALL SELECT 2) SELECT COUNT(*) FROM v` returned 1.
Set operations now run wherever a query runs, and an arm after the first can read the `WITH` list
(`WITH v AS (...) SELECT x FROM v UNION ALL SELECT x FROM v` previously failed to find `v`).

**An aggregate inside a scalar expression was evaluated per row.** `SELECT UPPER(MIN(name)) FROM t`
returned one empty row per table row instead of one value. Aggregates nested in functions, `CASE`,
`CAST` and arithmetic now evaluate over the group, in the select list and in `HAVING`, and an
aggregate may take an expression argument inside them (`UPPER(MIN(LOWER(name)))`). Expressions in a
grouped select list, such as `SELECT UPPER(city), COUNT(*) FROM t GROUP BY city`, were refused with
`unknown column ""` and are now supported, including `ORDER BY` a grouped column the select list
leaves out.

**String functions counted bytes, not characters.** `LEN`, `LEFT`, `RIGHT`, `SUBSTRING`, `STUFF`,
`CHARINDEX` and `PATINDEX` measured and cut UTF-8 bytes, so accented or non-Latin text read long
(`LEN(N'Émile')` was 6) and could be split mid-character. They now count characters, and `LEN` ignores
trailing spaces as SQL Server does (`LEN(SPACE(3))` is 0).

**Set operations followed neither SQL Server's precedence nor its duplicate rules.** A `TOP` in one
`SELECT` of a `UNION` limited the whole result; it now limits its own `SELECT`, and only a trailing
`OFFSET ... FETCH` pages the combined rows (a new `tds.Query.LimitTop` field tells them apart).
`INTERSECT` now binds before `UNION` and `EXCEPT`, and each operator removes duplicates from its own step,
so `SELECT 1 UNION SELECT 1 UNION ALL SELECT 1` returns two rows and `SELECT 1 UNION ALL SELECT 2 INTERSECT
SELECT 2` returns `1, 2`.

**A CTE was not visible inside a derived table or subquery.** `WITH v AS (...) SELECT ... FROM (SELECT ...
FROM v) x`, `IN (SELECT ... FROM v)`, `EXISTS` and scalar subqueries over a CTE failed with "table not
found". The `WITH` names are now in scope throughout the statement.

**A CTE over a table failed without a qualified database.** The session database (`USE`, or the login's
default) was applied to the statement but not to `WITH` bodies, so `WITH v AS (SELECT x FROM t) ...`
failed with "no database selected" unless every table was written `[db].t`.

## v1.9.0 - 2026-09-17

**String comparison is case-insensitive by default, matching SQL Server's default collation.**

The server has always advertised `SQL_Latin1_General_CP1_CI_AS`, while the executor compared strings
byte for byte, so `WHERE name = 'smith'` did not match `Smith`. Every string value comparison now
folds ASCII letters (A-Z equals a-z). Characters outside ASCII still compare exactly, so `'Émile'`
does not equal `'émile'`.

Applies to `=`, `<>`, `<`, `<=`, `>`, `>=`, `BETWEEN`, `IN` (lists and subqueries), `LIKE`, simple
`CASE`, `NULLIF`, `JOIN ON`, `HAVING`, `ORDER BY` (including window `ORDER BY` and rank ties),
`GROUP BY` (including `ROLLUP`, `CUBE`, `GROUPING SETS` and `PIVOT`), `DISTINCT`, `COUNT(DISTINCT)`,
`APPROX_COUNT_DISTINCT`, `UNION`, `INTERSECT`, `EXCEPT`, `PARTITION BY`, `MIN`, `MAX`, `REPLACE`,
`CHARINDEX` and `PATINDEX`. Where rows that differ only in case form one group or one distinct row,
the first row's spelling is returned.

**Opt-out.** `COLLATE <name>` with `_CS_` in the name makes that comparison, sort key or grouping
exact, for example `WHERE code COLLATE Latin1_General_CS_AS = 'ABC'`. It is accepted in `WHERE`,
`HAVING`, `JOIN ON`, searched `CASE`/`IIF` conditions, `UPDATE`/`DELETE` predicates, `ORDER BY` and
`GROUP BY`. Any other collation name keeps the case-insensitive default.

**Backends that push predicates must match.** New exported fields tell a backend when a comparison
is exact: `tds.Predicate.CaseSensitive`, `tds.OrderItem.CaseSensitive` and
`tds.Query.GroupByCaseSensitive`. When false, a pushed predicate must match ASCII case-insensitively,
or it will drop rows the engine would keep. The in-memory example backend implements this.

## v1.8.0 — 2026-09-07

**Security fix. A `DELETE` or `UPDATE` could destroy or rewrite an entire table.**

If any clause the write parser did not recognise appeared after the table name, the `WHERE` was
never parsed. `tds/dml.go` documents an empty `Where` as *"all rows"*, so the statement ran against
the whole table, returned no error, and reported a rows-affected count that matched the destruction.

Affected forms included a plain table alias — ordinary T-SQL, nowhere documented as unsupported:

```sql
DELETE FROM orders o WHERE o.id = 10             -- deleted every row
DELETE FROM orders WITH (ROWLOCK) WHERE id = 10  -- deleted every row
DELETE FROM orders WHERE id = 1 OR id = 2        -- deleted only id = 1
```

**Fixed two ways, both bringing writes in line with what the query path already did:**

- `UPDATE` and `DELETE` now consume table hints, so `WITH (ROWLOCK)` no longer hides the `WHERE`.
  These statements now apply their predicate correctly.
- The write parser now requires the whole statement to be consumed. A form it cannot fully parse is
  **refused with an error** instead of running as a wider write.

**Breaking, deliberately.** Statements that previously appeared to succeed now return an error:
table aliases and `AS` aliases on a write, `OUTPUT`, the `UPDATE … FROM` join form, and a top-level
`OR` in a write's `WHERE`. Each of those previously did something other than what was asked. A
deliberate whole-table `DELETE FROM t` is unchanged and still permitted.

Anyone running a write-capable backend should review any automation that issued these forms: it did
not do what it appeared to do.

## v1.6.1 — 2026-06-17

- Windowed aggregates: `SUM` / `AVG` / `COUNT` / `MIN` / `MAX (col) OVER (…)` now parse and evaluate —
  whole-partition with `PARTITION BY`, running (cumulative to the ORDER BY peer group) with `ORDER BY`.
  Previously only ranking/offset window functions were recognized; aggregate `OVER` raised
  `tsql: unexpected "OVER"`. Running totals and moving averages now work.

## v1.6.0 — 2026-06-17

Read-surface additions, additive and non-breaking.

Queries:

- `TOP (n)` / `TOP (n) PERCENT` with a parenthesized count, as Power BI / Tableau / ODBC drivers emit by default.
- `JOIN` of derived tables on either side: `FROM (SELECT …) a JOIN (SELECT …) b ON …`. Also fixes a silent wrong result where a derived `FROM` combined with joins dropped the joins.
- `CROSS APPLY` / `OUTER APPLY` (lateral join): the right side — a correlated derived table or a table-valued function (`STRING_SPLIT`, `OPENJSON`) — is evaluated once per left row. `CROSS APPLY` drops a left row with no right rows; `OUTER APPLY` keeps it with right `NULL`s.
- `GROUP BY ROLLUP` / `CUBE` / `GROUPING SETS` (multi-grouping aggregation): subtotal and grand-total rows, with rolled-up columns reported as `NULL`. Unlocks `GROUPING(col)` and `GROUPING_ID(c1, …)` to tell a subtotal `NULL` from a data `NULL`.
- `PIVOT` / `UNPIVOT` (crosstabs): `PIVOT` rotates a column's values into columns, aggregating per cell; `UNPIVOT` rotates columns back into `(name, value)` rows, dropping `NULL` cells.
- Table hints (`WITH (NOLOCK)`, `WITH (INDEX(…))`), `TABLESAMPLE`, and trailing `OPTION (…)` query hints now parse (honored as no-ops) instead of failing the query — drivers, ORMs, and SSMS emit these constantly.

Procedures:

- `sp_executesql` (dynamic SQL): runs a parameterized statement string, substituting named params (`@p = value`) as literals before executing. Drivers emit this for nearly every parameterized query.

Catalog:

- Live-session management: the server now keeps a concurrency-safe session registry (spid assigned at LOGIN7, login/host/app/time captured, removed on disconnect) and audits each login (success or rejected, via `SessionEvent.Succeeded`) and logout through the `Server.Audit` hook (fired only when the hook is set). Runtime DMVs `sys.dm_exec_sessions` / `dm_exec_connections` / `dm_exec_requests` / `dm_exec_query_stats`, `sys.dm_os_waiting_tasks`, and `sp_who` enumerate live sessions from that registry; with no server (e.g. direct engine use) they return the correct empty shape.
- `Server.SessionVisibility func(ctx, Principal) bool` gates cross-session enumeration like SQL Server's `VIEW SERVER STATE`: it is consulted once per connection, and a principal it rejects — or, by default, when the hook is nil — sees only its own session in those DMVs / `sp_who`. Set it to a backend privilege check to let admins see every session.
- Fix: unqualified tables inside `WHERE`/`HAVING`/`SELECT` subqueries and derived tables now inherit the session database (previously a multi-db backend rejected them).
- `@@SPID` returns the connection's real session id (from the registry), in bare selects and in expressions such as `WHERE session_id = @@SPID`; it falls back to `1` when there is no session. The `@@`-global family now also parses inside expressions.
- `INFORMATION_SCHEMA.VIEW_COLUMN_USAGE`: the base-table columns each view references (column-level; `VIEW_TABLE_USAGE` already gave table-level).
- `SET ROWCOUNT n` now caps the rows returned by later statements in the batch (`SET ROWCOUNT 0` resets). Other `SET` options (`ANSI_NULLS`, `QUOTED_IDENTIFIER`) are accepted as no-ops.

Functions:

- `JSON_OBJECT('key':value, …)`: builds a JSON object string, preserving key order and omitting `NULL` values (ABSENT ON NULL).
- `COUNT(DISTINCT col)` (and `SUM`/`AVG(DISTINCT)`): aggregate over distinct values; never pushed to a backend aggregator that can't honor DISTINCT.
- `PERCENTILE_CONT` / `PERCENTILE_DISC` (ordered-set aggregates): `FUNC(p) WITHIN GROUP (ORDER BY col) OVER (PARTITION BY …)` — `CONT` interpolates between the two nearest values, `DISC` returns an actual value.

Types:

- `types.Type.Name` (public, optional): the declared T-SQL type (`varchar`, `money`, `date`, `smallint`, …). When set, the catalog reporters — `INFORMATION_SCHEMA.COLUMNS`, `sys.columns`, the `sys.types` join, and the ODBC `sp_columns` proc — report that exact type, its system type id, ODBC code, and byte length instead of the broader Kind default. Backends that do not set `Name` are unchanged.

Connect-time metadata:

- `DATABASEPROPERTYEX(db, property)` answers per property (`Status` -> `ONLINE`, `Updateability` -> `READ_WRITE`, `UserAccess` -> `MULTI_USER`, `Recovery` -> `SIMPLE`, `Collation`, `LCID`, the `Is*` flags, …) instead of returning `ON` for every property.

Known limitations:

- **Parsed-but-no-op hints.** `TABLESAMPLE`, table hints (`WITH (NOLOCK)`, `WITH (INDEX(…))`), trailing `OPTION (…)`, and the `ANSI_NULLS` / `QUOTED_IDENTIFIER` SET options parse and are accepted so real-world drivers/ORMs/SSMS don't fail — but they do not change results (no sampling, no locking-hint semantics, no isolation change).
- **New AST shapes are engine-evaluated for Scanner-only backends.** `PIVOT`/`UNPIVOT`, `GROUPING SETS`/`ROLLUP`/`CUBE`, `CROSS`/`OUTER APPLY`, and `COUNT(DISTINCT)` are additive `tds.Query` fields; a backend that only implements `Scanner` keeps compiling and gets these evaluated in-engine over the materialized scan. It does not need to implement them, but it also cannot push them down — they cost a full scan.
- **`VIEW_COLUMN_USAGE` over star-views.** A view defined as `SELECT *` reports no column-level usage rows (the base columns aren't enumerated in the view text); `VIEW_TABLE_USAGE` still reports the table-level dependency.
- **`SessionEvent.Kind`** is one of `"login"` or `"logout"`; `Succeeded` is meaningful only for `"login"` (a rejected login fires `Kind:"login", Succeeded:false`).
- **Deferred (not yet parsed):** `GOTO`/labels and `DECLARE @t TABLE` table variables in the procedural interpreter; DMV columns beyond the enumerated set.

## v1.5.0

A broad SQL Server surface expansion — additive, no breaking changes. The one public API addition is
`catalog.Schema.TableTypes` (with `catalog.TableType`), so a backend can declare user-defined table types.

Functions:

- Aggregate: `COUNT_BIG`, `STDEV`, `STDEVP`, `VAR`, `VARP`, `STRING_AGG`, `CHECKSUM_AGG`, `APPROX_COUNT_DISTINCT` (with separator; `WITHIN GROUP` ordering not yet supported).
- String: `CHARINDEX`, `PATINDEX`, `LEFT`, `RIGHT`, `REPLICATE`, `STUFF`, `REVERSE`, `SPACE`, `ASCII`, `CHAR`, `UNICODE`, `NCHAR`, `CONCAT_WS`, `TRANSLATE`, `STR`, `STRING_ESCAPE`.
- Date & time: `DATEADD`, `DATEDIFF`, `DATEDIFF_BIG`, `DATEPART`, `DATENAME`, `DATETRUNC`, `EOMONTH`, `DATEFROMPARTS`, `DATETIMEFROMPARTS`, `ISDATE`, `CURRENT_TIMESTAMP`, `SYSDATETIMEOFFSET` (month-end clamping on date math).
- Mathematical: `CEILING`, `FLOOR`, `ROUND`, `POWER`, `SQRT`, `SQUARE`, `EXP`, `LOG`, `LOG10`, `SIN`, `COS`, `TAN`, `COT`, `ASIN`, `ACOS`, `ATAN`, `ATN2`, `PI`, `RAND`, `SIGN`, `DEGREES`, `RADIANS`.
- Logical: `IIF`, `CHOOSE`.
- Conversion: `TRY_CAST`, `TRY_CONVERT`, `PARSE`, `TRY_PARSE`.
- JSON: `ISJSON`, `JSON_VALUE`, `JSON_QUERY`.
- Cryptographic: `HASHBYTES`, `CHECKSUM`, `BINARY_CHECKSUM`.
- Metadata: `TYPE_ID`, `COL_NAME`, `COL_LENGTH`, `OBJECTPROPERTY`, `OBJECTPROPERTYEX`, `COLUMNPROPERTY`, `OBJECT_DEFINITION`, `STATS_DATE`.
- Security: `USER_ID`, `SUSER_ID`, `IS_MEMBER`, `IS_SRVROLEMEMBER`, `IS_ROLEMEMBER`, `ORIGINAL_LOGIN`.
- System: `NEWID`, `SCOPE_IDENTITY`, `IDENT_CURRENT`, `ERROR_MESSAGE`/`ERROR_NUMBER`/`ERROR_SEVERITY`/`ERROR_STATE`/`ERROR_LINE`/`ERROR_PROCEDURE`.
- Configuration (`@@`): `@@IDENTITY`, `@@PROCID`, `@@SERVICENAME`, `@@NESTLEVEL`, `@@CURSOR_ROWS`, `@@MAX_PRECISION`, `@@DATEFIRST`, `@@LOCK_TIMEOUT`, `@@OPTIONS`.

Catalog:

- Catalog views (`sys.*`): `indexes`, `index_columns`, `key_constraints`, `foreign_key_columns`, `check_constraints`, `default_constraints`, `identity_columns`, `computed_columns`, `sql_expression_dependencies`, `triggers`, `extended_properties`, `all_objects`, `all_columns`, `sequences`, `synonyms`, `table_types`, `database_principals`, `server_principals`, `database_role_members`, `database_permissions`, `server_permissions`; compatibility views `sysobjects`, `syscolumns`, `systypes`, `sysindexes`, `sysusers`.
- INFORMATION_SCHEMA: `SCHEMATA`, `CHECK_CONSTRAINTS`, `CONSTRAINT_COLUMN_USAGE`, `CONSTRAINT_TABLE_USAGE`, `VIEW_TABLE_USAGE`, `ROUTINE_COLUMNS`, `DOMAINS`.
- System stored procedures: `sp_pkeys`, `sp_fkeys`, `sp_statistics`, `sp_special_columns`, `sp_stored_procedures`, `sp_sproc_columns`, `sp_server_info`, `sp_datatype_info`, `sp_helpindex`, `sp_helpconstraint`, `sp_helpdb`, `sp_configure`, `sp_lock`.

Other:

- Parser: reserved-keyword function names (`LEFT`/`RIGHT`), datepart keywords (`DATEADD`/`DATEPART`/…), `IIF` (desugars to `CASE`), and `TRY_CAST`/`TRY_CONVERT`/`PARSE`.
- Seam-first catalog: views are projections over SPI seams — `sys.table_types` over `catalog.Schema.TableTypes`, the security catalog over the authenticated `tds.Principal` — populating when the backend/identity supplies data and degrading to the correct empty shape otherwise.
- Catalog scalars (`OBJECT_NAME`/`COL_*`/`*PROPERTY`/`OBJECT_DEFINITION`) resolve in every clause: SELECT, ORDER BY, WHERE, HAVING, JOIN-ON, and searched-CASE WHEN conditions (the evaluators thread the catalog env, not just SubFn).
- Recursive CTEs (`WITH cte AS (anchor UNION ALL recursive)`) support the recursive arm joining real tables against the CTE, so hierarchy walks (org charts, category trees, BOM) traverse fully, not just self-contained recursion.
- Window functions `ROW_NUMBER`, `RANK`, `DENSE_RANK`, `NTILE`, `PERCENT_RANK`, `CUME_DIST`, `LAG`, `LEAD`, `FIRST_VALUE`, `LAST_VALUE` with `OVER (PARTITION BY … ORDER BY …)`. (`FIRST_VALUE`/`LAST_VALUE` use the whole partition as the frame; aggregate windows like `SUM(x) OVER (…)` and explicit frames are not yet supported.)
- Table-valued functions in `FROM`: `STRING_SPLIT(string, separator)` (one `value` row per part) and `OPENJSON(json [, path])` (`key`/`value`/`type` rows over an array or object).
- `FORMAT(value, format)`: standard numeric specifiers (`N`/`F`/`D`/`C`/`P`/`X`) and simple custom patterns, plus datetime token mapping (`yyyy`/`MM`/`dd`/`HH`/`mm`/`ss`/`MMMM`/…).
- `JSON_MODIFY(json, path, value)`: set, insert, delete (NULL value), and `append` at a JSON path.
- `JSON_PATH_EXISTS`, `JSON_ARRAY`; string `SOUNDEX`, `DIFFERENCE`, `FORMATMESSAGE`.
- System/security scalars: `NEWSEQUENTIALID`, `XACT_STATE`, `CURSOR_STATUS`, `CONNECTIONPROPERTY`, `CONTEXT_INFO`, `SESSION_CONTEXT`, `HAS_PERMS_BY_NAME`; crypto `COMPRESS`/`DECOMPRESS` (gzip) and `PWDENCRYPT`/`PWDCOMPARE` (SHA-256).
- `INDEXPROPERTY`, `INDEXKEY_PROPERTY` (catalog index metadata); `SWITCHOFFSET`, `TODATETIMEOFFSET` (datetimeoffset).
- More catalog: `sys.partitions` (one per table), `sys.database_files`/`sys.filegroups` (single-DB topology), `sys.system_objects`/`sys.stats`/`sys.stats_columns` (empty-shaped); `sp_helptrigger`/`sp_depends` (project routine data), `sp_table_privileges`/`sp_column_privileges` (empty).
- Control-of-flow: a procedural interpreter runs `IF…ELSE`, `WHILE`, `BEGIN…END`, `BREAK`, `CONTINUE`, `RETURN`, `PRINT`, `TRY…CATCH`, `THROW`, `RAISERROR`, with runtime `DECLARE`/`SET` variables. A caught error populates the `ERROR_*` family (`ERROR_MESSAGE`/`ERROR_NUMBER`/`ERROR_SEVERITY`/`ERROR_STATE`/`ERROR_LINE`/`ERROR_PROCEDURE`) inside the `CATCH` block. `SELECT @v = col` assigns a variable from a query (last row), and `WAITFOR DELAY` delays (capped). Opt-in: the engine routes a batch here only when it leads with a control statement or an assignment-select; plain batches keep the flat path unchanged. (`GOTO` and `DECLARE @t TABLE` are deferred: GOTO is non-structured flow; table variables need a Scanner+Writer overlay backend.)

## v1.4.0

Stored routines are now visible and scriptable through the standard catalog — additive, no breaking changes.

- **Routine catalog surface** — `sys.sql_modules` (reconstructed CREATE text), `sys.views`,
  `sys.procedures`, `sys.parameters`, and `sys.objects` widened to span tables, views, procedures,
  functions, and triggers (`U`/`V`/`P`/`FN`/`TR`); `INFORMATION_SCHEMA.VIEWS` / `ROUTINES` /
  `PARAMETERS`; and `sp_helptext` / `sp_help`. A client's *Script as -> CREATE* and object tree now read
  stored views, procedures, functions, and triggers.
- **Catalog scalar functions** — `OBJECT_NAME`, `DB_NAME`, `OBJECT_SCHEMA_NAME`, `TYPE_NAME`, backed by a
  single unified `object_id` / `database_id` scheme so `OBJECT_ID('x')` joins the catalog views and
  `OBJECT_NAME` reverses it.
- **API additions** — `tds.RoutineFunc` / `tds.RoutineTrigger` routine kinds; `catalog.Index`,
  `catalog.Check`, and `catalog.Column.Identity` / `.Computed`, so a backend can declare indexes, check
  constraints, identity, and computed columns.
- **Conformance** — `tdstest.RunConformance` now checks `Caps.Routines` <-> `RoutineStore` and that a
  written routine of each kind surfaces through the catalog views.

## v1.3.0

Extension surface foundation — additive, no breaking changes.

- **`internal/extensions` package layout** — `catalog/` (scalar functions), `views/`, `procedures/`,
  `routines/` (the shared base plus the `Runner` engine seam), and `batch/`.
- **`RoutineStore`** — persist `CREATE VIEW` / `PROCEDURE`, with read-time view expansion (FROM-a-view ->
  derived table, body qualified to the view's database).
- **Batch variables** — `DECLARE @v = …` / `SET @v = …` bound and substituted before parse, so the core
  lexer never sees a `@`.
- **Query** — `NOT IN` and aggregate-over-expression (`MAX(CASE …)`).

## v1.2.4

GUI/driver compatibility — additive, no API changes.

- **Catalog scalar functions** — `HAS_DBACCESS`, `DB_ID`, `SCHEMA_NAME`, `SCHEMA_ID`, `OBJECT_ID`,
  and `QUOTENAME` now return real values. After v1.2.3 advertised a SQL Server build, native GUIs
  (SQLPro Studio, SSMS, Power BI) gate the database/object tree on `HAS_DBACCESS(...) = 1`; the
  evaluator previously had no answer and the tree came up empty. Clients now browse databases,
  schemas, and objects.

## v1.2.3

GUI/driver compatibility — additive, no API changes.

- **Handshake reports a real server version** — PRELOGIN and LOGINACK now advertise a SQL Server
  build (`16.0.1000.6`) instead of `0.0.0.0`. Microsoft's native stack (ODBC Driver 18, OLE DB,
  .NET SqlClient — and therefore SSMS, Power BI, Excel) reads the PRELOGIN version and rejects
  anything it reads as "SQL Server 2000 or earlier" *before* login; go-mssqldb and FreeTDS were
  lenient and connected regardless. Native-driver clients now connect.

## v1.2.2

Docs only — no code or API changes.

- **"Where it fits"** — a README positioning section describing, by category, how this SPI differs
  from single-store SQL features, single-database wire shims, proprietary multi-connector gateways,
  data-virtualization platforms, and distributed query engines.

## v1.2.1

GUI/driver compatibility — additive, no breaking API changes.

- **LOGINACK TDS version** — the server reports TDS 7.4 with the on-the-wire bytes real SQL Server
  sends (`74 00 00 04`), so strict clients (FreeTDS — SQLPro Studio, DBeaver/jTDS, pyodbc/pymssql)
  accept the login instead of dropping it, while go-mssqldb / .NET read the full 7.4 feature level.
- **Catalog stored procedures** — `sp_databases`, `sp_tables`, and `sp_columns` are answered both as a
  batch (`EXEC sp_tables`) and as a by-name RPC, and an RPC for any other procedure is no longer
  silently dropped, so ODBC/GUI clients can enumerate databases, tables, and columns.
- **TDS-in-TLS handshake pinned to TLS 1.2** — the PRELOGIN-wrapped handshake completes with FreeTDS
  and other clients that do not expect a TLS 1.3 flight.
- **Session current database** — `USE [db]` updates the connection's current database (with an
  `ENVCHANGE`), an unqualified query resolves against it, and `DB_NAME()` reflects it.
- **Per-database catalog scoping** — `sys.tables` / `sys.columns` / `INFORMATION_SCHEMA` report the
  current database's objects so a GUI's per-node table list is correct; `sys.databases` stays
  server-wide, and an unknown or system database resolves to an empty catalog rather than an error.

## v1.2.0

Additive — no breaking API changes.

- **Multi-database catalog views** — `sys.databases` lists a `Databaser` backend's databases, and
  `INFORMATION_SCHEMA` / `sys.*` aggregate every database's tables (each tagged with its catalog) so
  GUI/BI tools can browse the whole server; a database-qualified query (`[db].INFORMATION_SCHEMA.…`)
  narrows to that database. `catalog.Table` gains a `Catalog` field.
- **`nvarchar(max)` / PLP** — string columns that are unbounded or longer than 4000 characters are
  declared `nvarchar(max)` and their values PLP-encoded, so a value larger than 8000 bytes (e.g. a full
  document's text) no longer overflows the client reader.
- **Aggregation pushdown** — an optional `Aggregator` interface (gated by `Caps.Aggregate`) lets a
  backend answer a pure aggregation in its own engine; returning `ErrAggregateUnsupported` falls back to
  the scan path.
- **Writable multi-database routing** — `tds.Insert` / `Update` / `Delete` carry the `Database` /
  `Schema` qualifier so a written `[db].table` routes to the intended database.
- **`NULL` literal** — `NULL` parses as a literal, so `SET col = NULL` and `INSERT … VALUES (NULL)` work.
- **Non-reserved keywords as identifiers** — a column or table named like a clause keyword (`first`,
  `next`, `rows`, `value`, …) parses unquoted; keyword matching is case-insensitive and identifier case
  is preserved.

## v1.1.0

Engine and examples, additive — no breaking API changes.

- **Join pushdown** — for an equi-`JOIN … ON`, the engine scans the right table only for rows whose
  join key matches a left-side key (a semi-join pushed as a right-side `IN` filter), for INNER/LEFT
  joins. The database qualifier of a joined table is now threaded through the parser and executor, so
  cross-database joins (`… JOIN otherdb.schema.t …`) resolve against the intended database.
- **Aggregates in HAVING and ORDER BY** — `COUNT(*)` parses as a function argument anywhere an
  expression is allowed, so `HAVING COUNT(*) > 1` works; `ORDER BY` accepts expressions and aggregates
  (`ORDER BY COUNT(*) DESC`); and aggregate calls in HAVING/ORDER BY evaluate over the group rather than
  the already-aggregated output row. `tds.OrderItem` gains an `Expr` field.
- **Elasticsearch and OpenSearch example backends** — `examples/elasticsearch-community` and
  `examples/opensearch-community` (inferred catalog, fields sampled from `_source`) plus their `-2`
  variants (declared catalog: columns from the native `_mapping`, primary/foreign keys from a reserved
  `haystak_catalog` index). Each takes `--host <url:port>` and `--db <name>`; the MongoDB examples gain
  the same flags.

## v1.0.1

Documentation only, no API or behavior changes: a doc comment on every exported symbol,
package overviews on all public packages, and runnable `Example` functions (package
example, `ExampleAuthFunc`, `ExampleServer`, `ExampleStaticAuth`) — so the full reference
renders on pkg.go.dev. README gains Install, Documentation, and a Go Reference badge.

## v1.0.0

Initial release — a pure-Go TDS (SQL Server wire) gateway shipped as an importable SPI,
Apache-2.0 licensed. No binary: consumers `go get` the module and implement a backend.

- **Read engine** — full T-SQL read subset: projection / DISTINCT / TOP[/PERCENT] / aliases; JOINs
  (INNER/LEFT/RIGHT/FULL/CROSS); GROUP BY / HAVING / aggregates; ORDER BY (incl. ordinals);
  OFFSET/FETCH; UNION/ALL/INTERSECT/EXCEPT; subqueries (IN/EXISTS/scalar/derived/correlated);
  CTEs (incl. recursive); expressions (arithmetic/CASE/CAST/string+date funcs) in SELECT and WHERE;
  no-FROM scalar SELECT.
- **Write dispatch** — INSERT/UPDATE/DELETE + CREATE/DROP TABLE/DATABASE routed to the backend's
  Writer / DDL / DatabaseDDL (fail-closed when unsupported).
- **Catalog** — INFORMATION_SCHEMA + sys.* including foreign-key views.
- **Wire** — PRELOGIN / LOGIN7 / TLS-in-TDS / SQL_BATCH / RPC sp_executesql / token streams; typed
  encodings (int/bit/float/decimal/datetime2/uniqueidentifier/varbinary/nvarchar).
- **SPI** — `Backend` (+ `Scanner` thin / `QueryExecutor` thick), `Writer` / `DDL` / `DatabaseDDL` /
  `Databaser` / `Tx`, `Authenticator` (backend-owned login go/no-go + per-user `Principal` in
  context); `Caps` capability model; `tds/tdstest` conformance harness.
- **Examples** — `inmem` (reference), `gateway` (runnable), and three `mongodb-community` variants
  (inferred / declared / hardcoded catalog) showing the catalog models against real MongoDB, each
  its own module so the core stays dependency-free.

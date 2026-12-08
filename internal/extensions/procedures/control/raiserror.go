// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// argKind is what RAISERROR makes of a substitution argument by its type.
type argKind int

const (
	argInt     argKind = iota // tinyint, smallint, int
	argBig                    // bigint
	argBinary                 // binary, varbinary: read as a number by the whole conversions
	argText                   // char, varchar, nchar, nvarchar
	argNumber                 // numeric: no conversion takes it
	argRefused                // a type RAISERROR does not take (Msg 2748)
)

// raiseArg is a substitution argument: its type, its value and whether it is NULL, which prints as (null) under any conversion.
type raiseArg struct {
	kind  argKind
	small bool   // tinyint or smallint, which %hd takes
	null  bool   //
	n     int64  // argInt, argBig, argBinary
	s     string // argText
	name  string // argRefused: the type as Msg 2748 names it
}

// declaredArg is the argument type of a declared type text.
func declaredArg(typ string) raiseArg {
	t := strings.ToLower(strings.ReplaceAll(typ, " ", ""))
	base, size, _ := strings.Cut(t, "(")
	size = strings.TrimSuffix(size, ")")
	switch base {
	case "tinyint", "smallint":
		return raiseArg{kind: argInt, small: true}
	case "int":
		return raiseArg{kind: argInt}
	case "bigint":
		return raiseArg{kind: argBig}
	case "binary", "varbinary":
		return raiseArg{kind: argBinary}
	case "char", "varchar", "nchar", "nvarchar", "sysname":
		return raiseArg{kind: argText}
	case "numeric":
		return raiseArg{kind: argNumber}
	case "decimal", "dec":
		if size == "" {
			size = "18,0"
		} else if !strings.Contains(size, ",") {
			size += ",0"
		}
		return raiseArg{kind: argRefused, name: "decimal(" + size + ")"}
	case "float":
		return raiseArg{kind: argRefused, name: "float"}
	case "time", "datetime2", "datetimeoffset":
		if size == "" {
			size = "7"
		}
		return raiseArg{kind: argRefused, name: base + "(" + size + ")"}
	}
	return raiseArg{kind: argRefused, name: base}
}

// columnArg is the argument type of a value of a column type.
func columnArg(t types.Type) raiseArg {
	switch t.Kind {
	case types.Int8, types.Int16:
		return raiseArg{kind: argInt, small: true}
	case types.Int32:
		return raiseArg{kind: argInt}
	case types.Int64:
		return raiseArg{kind: argBig}
	case types.String:
		return raiseArg{kind: argText}
	case types.Bytes:
		return raiseArg{kind: argBinary}
	case types.Bool:
		return raiseArg{kind: argRefused, name: "bit"}
	case types.UUID:
		return raiseArg{kind: argRefused, name: "uniqueidentifier"}
	case types.Float64:
		if n := strings.ToLower(t.Name); n != "" {
			return raiseArg{kind: argRefused, name: n}
		}
		return raiseArg{kind: argRefused, name: "float"}
	case types.Decimal:
		if n := strings.ToLower(t.Name); n == "money" || n == "smallmoney" {
			return raiseArg{kind: argRefused, name: n}
		}
		return raiseArg{kind: argNumber}
	case types.Time:
		n := strings.ToLower(t.Name)
		if n == "" {
			n = "datetime2"
		}
		if n == "time" || n == "datetime2" || n == "datetimeoffset" {
			s := t.Scale
			if s == 0 && !t.ScaleDeclared {
				s = 7
			}
			n += "(" + strconv.Itoa(s) + ")"
		}
		return raiseArg{kind: argRefused, name: n}
	}
	return raiseArg{kind: argRefused, name: strings.ToLower(t.Name)}
}

// loneVariable is whether expr is a single variable.
func loneVariable(expr string) bool {
	if !strings.HasPrefix(expr, "@") || len(expr) < 2 {
		return false
	}
	for i := 1; i < len(expr); i++ {
		if !isNamePart(expr[i]) && expr[i] != '@' && expr[i] != '#' {
			return false
		}
	}
	return true
}

// evalRaiseArgs reads the arguments of a RAISERROR in one query, so that each of them sees the @@ROWCOUNT of the statement before it: the type of each (a variable's is the one it was declared with) and its value.
func evalRaiseArgs(ctx context.Context, run routines.Runner, parts []string, sc *scope) ([]raiseArg, error) {
	list := make([]string, len(parts))
	decl := make([]*raiseArg, len(parts))
	for i, p := range parts {
		e, typ := typedExpr(p, sc)
		list[i] = "(" + e + ")"
		if typ != "" {
			d := declaredArg(typ)
			decl[i] = &d
		}
	}
	rows, err := run.Exec(ctx, "SELECT "+strings.Join(list, ", "))
	if err != nil {
		return nil, err
	}
	out := make([]raiseArg, len(parts))
	if rows == nil {
		for i := range out {
			out[i].null = true
		}
		return out, nil
	}
	defer rows.Close()
	cols := rows.Columns()
	var vals []any
	if rows.Next() {
		if vals, err = rows.Values(); err != nil {
			return nil, err
		}
	}
	for i := range out {
		var a raiseArg
		switch {
		case decl[i] != nil:
			a = *decl[i]
		case i < len(cols):
			a = columnArg(cols[i].Type)
		}
		var v any
		if i < len(vals) {
			v = vals[i]
		}
		switch x := v.(type) {
		case nil:
			a.null = true
			if a.kind == argRefused && a.name == "" { // a NULL with no type
				a = raiseArg{null: true}
			}
		case []byte:
			for _, c := range x { // the number the bytes make, of which the conversions keep the last four
				a.n = a.n<<8 | int64(c)
			}
			a.s = string(x)
		case string:
			a.s = x
		default:
			a.n = toInt(v)
			a.s = fmt.Sprint(v)
		}
		out[i] = a
	}
	return out, nil
}

// raisedAs is an error a RAISERROR raises: it ends its statement, and SET XACT_ABORT leaves it alone.
func raisedAs(number int, class int64, msg string) error {
	return &ctrlError{info: &tds.ErrorInfo{Number: int64(number), Severity: class, State: 1, Message: msg}, raised: true}
}

// refusedArg is the error of the first argument of a type RAISERROR does not take: Msg 2748.
func refusedArg(args []raiseArg) error {
	for i, a := range args {
		if a.kind == argRefused {
			return raisedAs(2748, 16, fmt.Sprintf("Cannot specify %s data type (parameter %d) as a substitution parameter.", a.name, i+4))
		}
	}
	return nil
}

// spec is one conversion of a message: %[flags][width][.precision][h|l|I64]conversion.
type spec struct {
	minus, plus, space, hash, zero bool
	width, prec                    int // -1 for none
	star, precStar                 bool
	mod                            string
	conv                           byte
}

// readSpec reads the conversion that starts at msg[i] (a %); n is its length, ok false says it is none SQL Server knows.
func readSpec(msg string, i int) (sp spec, n int, ok bool) {
	sp.width, sp.prec = -1, -1
	j := i + 1
	seen := map[byte]bool{}
	for ; j < len(msg) && strings.IndexByte("-+ #0", msg[j]) >= 0; j++ {
		if seen[msg[j]] {
			return sp, 0, false
		}
		seen[msg[j]] = true
	}
	sp.minus, sp.plus, sp.space, sp.hash, sp.zero = seen['-'], seen['+'], seen[' '], seen['#'], seen['0']
	digits := func() (int, bool) {
		k := j
		for k < len(msg) && msg[k] >= '0' && msg[k] <= '9' {
			k++
		}
		if k == j {
			return 0, false
		}
		v, _ := strconv.Atoi(msg[j:k])
		j = k
		return v, true
	}
	if j < len(msg) && msg[j] == '*' {
		sp.star = true
		j++
	} else if w, has := digits(); has {
		sp.width = w
	}
	if j < len(msg) && msg[j] == '.' {
		j++
		if j < len(msg) && msg[j] == '*' {
			sp.precStar = true
			j++
		} else if p, has := digits(); has {
			sp.prec = p
		} else {
			return sp, 0, false
		}
	}
	switch {
	case strings.HasPrefix(msg[j:], "I64"):
		sp.mod, j = "I64", j+3
	case j < len(msg) && (msg[j] == 'h' || msg[j] == 'l'):
		sp.mod, j = msg[j:j+1], j+1
	}
	if j >= len(msg) || strings.IndexByte("diuxXos", msg[j]) < 0 {
		return sp, 0, false
	}
	sp.conv = msg[j]
	if sp.conv == 's' && (sp.mod == "h" || sp.mod == "I64") {
		return sp, 0, false
	}
	return sp, j + 1 - i, true
}

// formatMessage is msg with its conversions replaced by the arguments, as SQL Server's RAISERROR does it: a conversion with no argument, or with a NULL, prints (null).
func formatMessage(msg string, args []raiseArg) (string, error) {
	var b strings.Builder
	next := 0
	take := func() (raiseArg, int, bool) {
		if next >= len(args) {
			return raiseArg{}, next + 1, false
		}
		next++
		return args[next-1], next, true
	}
	mismatch := func(at int) error {
		return raisedAs(2786, 16, fmt.Sprintf("The data type of substitution parameter %d does not match the expected type of the format specification.", at))
	}
	// star is the number a * takes from the arguments, nil where there is none to take
	star := func() (*int64, error) {
		a, at, have := take()
		if !have {
			return nil, nil
		}
		if a.kind != argInt || a.null {
			return nil, mismatch(at)
		}
		return &a.n, nil
	}
	for i := 0; i < len(msg); {
		if msg[i] != '%' {
			b.WriteByte(msg[i])
			i++
			continue
		}
		if i+1 < len(msg) && msg[i+1] == '%' {
			b.WriteByte('%')
			i += 2
			continue
		}
		sp, n, ok := readSpec(msg, i)
		if !ok {
			return "", raisedAs(2787, 16, "Invalid format specification: '"+msg[i:]+"'.")
		}
		i += n
		if sp.star {
			n, err := star()
			if err != nil {
				return "", err
			}
			if n != nil {
				sp.width = int(*n) // a negative width is no width
			}
		}
		if sp.precStar {
			n, err := star()
			if err != nil {
				return "", err
			}
			if n != nil {
				sp.prec = int(*n) // and a negative precision is none
			}
		}
		a, at, have := take()
		if !have || a.null {
			b.WriteString("(null)")
			continue
		}
		var text string
		if sp.conv == 's' {
			if a.kind != argText {
				return "", mismatch(at)
			}
			text = padText(sp, truncRunes(a.s, sp.prec))
		} else {
			ok := false
			switch {
			case sp.mod == "I64":
				ok = a.kind == argBig
			case sp.mod == "h":
				ok = a.kind == argInt && a.small
			default:
				ok = a.kind == argInt || a.kind == argBinary
			}
			if !ok {
				return "", mismatch(at)
			}
			text = formatInt(sp, a.n)
		}
		b.WriteString(text)
	}
	return b.String(), nil
}

func truncRunes(s string, n int) string {
	if n < 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

// padText fills s to the width of the conversion: with spaces, or with zeros where the 0 flag says so, on the left unless the - flag says right.
func padText(sp spec, s string) string {
	pad := sp.width - utf8.RuneCountInString(s)
	if pad <= 0 {
		return s
	}
	switch {
	case sp.minus:
		return s + strings.Repeat(" ", pad)
	case sp.zero:
		return strings.Repeat("0", pad) + s
	}
	return strings.Repeat(" ", pad) + s
}

// formatInt is the whole number v under d, i, u, x, X or o: the signed ones as a 32-bit number (64 under I64), the others as unsigned.
func formatInt(sp spec, v int64) string {
	big := sp.mod == "I64"
	var digits, sign, prefix string
	switch sp.conv {
	case 'd', 'i':
		if !big {
			v = int64(int32(v))
		}
		switch {
		case v < 0:
			sign = "-"
			digits = strconv.FormatUint(uint64(-v), 10)
			if v == -1<<63 {
				digits = "9223372036854775808"
			}
		case sp.plus:
			sign, digits = "+", strconv.FormatInt(v, 10)
		case sp.space:
			sign, digits = " ", strconv.FormatInt(v, 10)
		default:
			digits = strconv.FormatInt(v, 10)
		}
	default:
		u := uint64(v)
		if !big {
			u = uint64(uint32(v))
		}
		base := 10
		switch sp.conv {
		case 'x', 'X':
			base = 16
		case 'o':
			base = 8
		}
		digits = strconv.FormatUint(u, base)
		if sp.conv == 'X' {
			digits = strings.ToUpper(digits)
		}
		if sp.hash && u != 0 {
			switch sp.conv {
			case 'x':
				prefix = "0x"
			case 'X':
				prefix = "0X"
			}
		}
	}
	if sp.prec >= 0 {
		if sp.prec == 0 && digits == "0" {
			digits = ""
		}
		if len(digits) < sp.prec {
			digits = strings.Repeat("0", sp.prec-len(digits)) + digits
		}
	}
	if sp.conv == 'o' && sp.hash && !strings.HasPrefix(digits, "0") {
		digits = "0" + digits
	}
	head := sign + prefix
	pad := sp.width - len(head) - len(digits)
	switch {
	case pad <= 0:
		return head + digits
	case sp.minus:
		return head + digits + strings.Repeat(" ", pad)
	case sp.zero && sp.prec < 0:
		return head + strings.Repeat("0", pad) + digits
	}
	return strings.Repeat(" ", pad) + head + digits
}

// clipMessage is the text of a message as SQL Server keeps it: no more than 2047 characters, the 2044 first and three dots after them where there are more.
func clipMessage(s string) string {
	if utf8.RuneCountInString(s) <= 2047 {
		return s
	}
	return string([]rune(s)[:2044]) + "..."
}

// raiserror runs a RAISERROR(message, severity, state [, argument ...]) [WITH ...]: below severity 11 it is a message of the batch, from 11 to 18 an error of its statement.
func raiserror(ctx context.Context, n *Raiserror, sc *scope, run routines.Runner, st *state) error {
	parts := splitTopCommas(n.Args)
	if len(parts) < 3 || strings.TrimSpace(n.Args) == "" {
		return &ctrlError{info: &tds.ErrorInfo{Number: 102, Severity: 15, State: 1, Message: "Incorrect syntax near ')'."}}
	}
	all, err := evalRaiseArgs(ctx, run, parts, sc)
	if err != nil {
		return st.failed(ctx, run, err)
	}
	first, sev, stateNo, args := all[0], all[1].n, all[2].n, all[3:]
	if err := refusedArg(args); err != nil {
		return st.failed(ctx, run, err)
	}
	if stateNo < 0 {
		stateNo = 1
	}
	if first.kind == argInt || first.kind == argBig { // a message number, which a NULL one is 0, which no message of this server has
		if first.n < 13000 || first.n == 50000 {
			return st.failed(ctx, run, raisedAs(2732, 16, fmt.Sprintf("Error number %d is invalid. The number must be from 13000 through 2147483647 and it cannot be 50000.", first.n)))
		}
		return st.failed(ctx, run, raisedAs(18054, 16, fmt.Sprintf("Error %d, severity %d, state %d was raised, but no message with that error number was found in sys.messages. If error is larger than 50000, make sure the user-defined message is added using sp_addmessage.", first.n, sev, stateNo)))
	}
	if sev > 18 {
		return st.failed(ctx, run, raisedAs(2754, 16, "Error severity levels greater than 18 can only be specified by members of the sysadmin role, using the WITH LOG option."))
	}
	text, err := formatMessage(first.s, args)
	if err != nil {
		return st.failed(ctx, run, err)
	}
	text = clipMessage(blankIfEmpty(text))
	if sev >= 11 {
		return st.failed(ctx, run, &ctrlError{info: &tds.ErrorInfo{Number: 50000, Severity: sev, State: stateNo, Message: text}, raised: true})
	}
	class := uint8(max(sev, 0))
	if class == 10 {
		class = 0
	}
	st.message(ctx, run, routines.Message{Number: 50000, State: uint8(stateNo), Class: class, Text: text, Command: routines.CmdRaiserror, SetError: n.SetError})
	readDone(ctx, run)
	return nil
}

// blankIfEmpty is the text of a message that has none: SQL Server sends a space.
func blankIfEmpty(s string) string {
	if s == "" {
		return " "
	}
	return s
}

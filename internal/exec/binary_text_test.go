// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func nLit(s string) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValLit, Lit: s, National: true}
}

func binLit(b ...byte) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: b} }

func binaryTextEnv() *Env {
	cols := []catalog.Column{
		{Name: "nv", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 10}},
		{Name: "vc", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 10}},
		{Name: "vb", Type: types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 10}},
	}
	return typingEnv(cols, indexCols(cols))
}

func TestTheUTF16TextOfABinary(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"two bytes a character", []byte{0x48, 0, 0x69, 0}, "Hi"},
		{"an odd last byte has a zero byte after it", []byte{0x48, 0, 0x69}, "Hi"},
		{"a single byte", []byte{0x41}, "A"},
		{"a zero unit is left out", []byte{0x41, 0, 0, 0, 0x42, 0}, "AB"},
		{"a zero last byte is left out", []byte{0x41, 0, 0}, "A"},
		{"a character past 255", []byte{0xE9, 0x00, 0xAC, 0x20}, "é€"},
		{"a surrogate pair", []byte{0x3D, 0xD8, 0x00, 0xDE}, "\U0001F600"},
		{"nothing", nil, ""},
	}
	for _, c := range cases {
		if got := utf16Text(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestABinaryBesideAnNvarcharValueIsReadAsText(t *testing.T) {
	a := []byte{0x41, 0}
	cases := []struct {
		name         string
		l, r         any
		lNat, rNat   bool
		wantL, wantR any
	}{
		{"binary then nvarchar", a, "A", false, true, "A", "A"},
		{"nvarchar then binary", "A", a, true, false, "A", "A"},
		{"binary then varchar", a, "A", false, false, a, "A"},
		{"varchar then binary", "A", a, false, false, "A", a},
		{"the nvarchar side is not the one beside the binary", a, "A", true, false, a, "A"},
		{"two texts", "A", "A", true, true, "A", "A"},
		{"a NULL", a, nil, false, true, a, nil},
		{"a NULL on the left", nil, a, true, false, nil, a},
		{"a number", a, int64(1), false, true, a, int64(1)},
	}
	for _, c := range cases {
		l, r := binaryNationalValues(c.l, c.r, c.lNat, c.rNat)
		if !sameBytesOrValue(l, c.wantL) || !sameBytesOrValue(r, c.wantR) {
			t.Errorf("%s: got %v, %v; want %v, %v", c.name, l, r, c.wantL, c.wantR)
		}
	}
}

func sameBytesOrValue(a, b any) bool {
	ab, aok := a.([]byte)
	bb, bok := b.([]byte)
	if aok || bok {
		return aok && bok && string(ab) == string(bb)
	}
	return a == b
}

func TestABinaryBesideAnNvarcharPredicateIsReadAsText(t *testing.T) {
	env := binaryTextEnv()
	a := []byte{0x41, 0}
	cases := []struct {
		name string
		p    *tds.Predicate
		l, r any
		want bool
	}{
		{"an N literal", &tds.Predicate{LeftExpr: binLit(0x41, 0), Op: tds.OpEq, Value: nLit("A")}, a, "A", true},
		{"a plain literal", &tds.Predicate{LeftExpr: binLit(0x41, 0), Op: tds.OpEq, Value: &tds.ValueExpr{Kind: tds.ValLit, Lit: "A"}}, a, "A", false},
		{"an nvarchar column", &tds.Predicate{LeftExpr: binLit(0x41, 0), Op: tds.OpEq, Value: tds.ColRef{Name: "nv"}}, a, "A", true},
		{"a varchar column", &tds.Predicate{LeftExpr: binLit(0x41, 0), Op: tds.OpEq, Value: tds.ColRef{Name: "vc"}}, a, "A", false},
		{"an nvarchar column on the left", &tds.Predicate{Column: "nv", Op: tds.OpEq, Value: binLit(0x41, 0)}, "A", a, true},
		{"a varchar column on the left", &tds.Predicate{Column: "vc", Op: tds.OpEq, Value: binLit(0x41, 0)}, "A", a, false},
		{"a text a predicate holds as it is", &tds.Predicate{LeftExpr: binLit(0x41, 0), Op: tds.OpEq, Value: "A"}, a, "A", false},
		{"a cast to nvarchar", &tds.Predicate{LeftExpr: binLit(0x41, 0), Op: tds.OpEq, Value: &tds.ValueExpr{Kind: tds.ValCast, Cast: "NVARCHAR", CastLen: 5, Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: "A"}}}, a, "A", true},
		{"a binary column", &tds.Predicate{Column: "vb", Op: tds.OpEq, Value: nLit("A")}, a, "A", true},
	}
	for _, c := range cases {
		l, r := binaryNationalOperands(env, c.p, c.l, c.r)
		_, lBin := l.([]byte)
		_, rBin := r.([]byte)
		if converted := !lBin && !rBin; converted != c.want {
			t.Errorf("%s: read as text %v, want %v (%v, %v)", c.name, converted, c.want, l, r)
		}
	}
}

func TestNULLIFAndASimpleCASEOfABinaryAndAnNvarcharReadTheBinaryAsText(t *testing.T) {
	env := binaryTextEnv()
	isNull := func(ve *tds.ValueExpr) bool {
		v, err := evalValue(map[string]int{}, nil, ve, env)
		return err == nil && v == nil
	}
	if !isNull(funcOf("NULLIF", binLit(0x41, 0), nLit("A"))) {
		t.Error("NULLIF(0x4100, N'A') is not NULL")
	}
	if !isNull(funcOf("NULLIF", nLit("A"), binLit(0x41, 0))) {
		t.Error("NULLIF(N'A', 0x4100) is not NULL")
	}
	if isNull(funcOf("NULLIF", binLit(0x41, 0), nLit("B"))) {
		t.Error("NULLIF(0x4100, N'B') is NULL")
	}
	if isNull(funcOf("NULLIF", binLit(0x41, 0), &tds.ValueExpr{Kind: tds.ValLit, Lit: "A"})) {
		t.Error("NULLIF(0x4100, 'A') is NULL")
	}
	pick := func(match *tds.ValueExpr) any {
		ve := &tds.ValueExpr{Kind: tds.ValCase, Operand: binLit(0x41, 0), Whens: []tds.CaseWhen{{Match: match, Result: &tds.ValueExpr{Kind: tds.ValLit, Lit: "y"}}}, Else: &tds.ValueExpr{Kind: tds.ValLit, Lit: "n"}}
		v, err := evalValue(map[string]int{}, nil, ve, env)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if got := pick(nLit("A")); got != "y" {
		t.Errorf("CASE 0x4100 WHEN N'A': %v", got)
	}
	if got := pick(&tds.ValueExpr{Kind: tds.ValLit, Lit: "A"}); got != "n" {
		t.Errorf("CASE 0x4100 WHEN 'A': %v", got)
	}
}

func TestAnInListOfBinaryAndNvarcharIsReadMemberByMember(t *testing.T) {
	env := binaryTextEnv()
	a := []byte{0x41, 0}
	in := func(left *tds.ValueExpr, col string, nat []bool, list ...any) *tds.Predicate {
		return &tds.Predicate{LeftExpr: left, Column: col, Op: tds.OpIn, Value: list, ValueNational: nat}
	}
	cases := []struct {
		name   string
		p      *tds.Predicate
		v      any
		want   truth
		handle bool
	}{
		{"an N member", in(binLit(0x41, 0), "", []bool{true}, "A"), a, truthTrue, true},
		{"a plain member is left to the plain IN", in(binLit(0x41, 0), "", nil, "A"), a, truthFalse, false},
		{"a plain then an N member", in(binLit(0x41, 0), "", []bool{false, true}, "B", "A"), a, truthTrue, true},
		{"an N then a plain member", in(binLit(0x41, 0), "", []bool{true, false}, "B", "A"), a, truthFalse, true},
		{"an N member and a NULL", in(binLit(0x41, 0), "", []bool{true, false}, "B", nil), a, truthUnknown, true},
		{"an N member and a number", in(binLit(0x41, 0), "", []bool{true, false}, "B", int64(1)), a, truthFalse, true},
		{"a binary member beside an nvarchar column", in(nil, "nv", nil, a), "A", truthTrue, true},
		{"a binary member beside a varchar column", in(nil, "vc", nil, a), "A", truthFalse, false},
		{"a binary member beside an nvarchar column is compared in the national order", in(nil, "nv", nil, []byte{0xC6, 0, 's', 0, 'o', 0, 'p', 0}), "aesop", truthTrue, true},
		{"an N member beside a binary is compared in the national order", in(binLit(0xC6, 0), "", []bool{true}, "ae"), []byte{0xC6, 0}, truthTrue, true},
		{"no binary", in(nil, "vc", []bool{true}, "A"), "A", truthFalse, false},
		{"no N member", in(binLit(0x41, 0), "", nil), a, truthFalse, false},
	}
	for _, c := range cases {
		got, ok := binaryNationalIn(env, c.p, c.v, c.p.Value.([]any))
		if ok != c.handle || ok && got != c.want {
			t.Errorf("%s: got %v, %v; want %v, %v", c.name, got, ok, c.want, c.handle)
		}
	}
	cs := in(binLit(0x61, 0), "", []bool{true}, "A")
	if got, _ := binaryNationalIn(env, cs, []byte{0x61, 0}, cs.Value.([]any)); got != truthTrue {
		t.Errorf("a binary beside an N member of another case: %v", got)
	}
	cs.CaseSensitive = true
	if got, _ := binaryNationalIn(env, cs, []byte{0x61, 0}, cs.Value.([]any)); got != truthFalse {
		t.Errorf("a binary beside an N member of another case, case sensitive: %v", got)
	}
}

func TestATextOfAnInListIsNamedByItsOwnType(t *testing.T) {
	cols := []catalog.Column{{Name: "n", Type: types.Type{Kind: types.Int32}}, {Name: "m", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}}}
	env := typingEnv(cols, indexCols(cols))
	cases := []struct {
		name string
		p    *tds.Predicate
		want string
	}{
		{"an N member of an int", &tds.Predicate{Column: "n", Op: tds.OpIn, Value: []any{"abc"}, ValueNational: []bool{true}}, "Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"a plain member of an int", &tds.Predicate{Column: "n", Op: tds.OpIn, Value: []any{"abc"}}, "Conversion failed when converting the varchar value 'abc' to data type int."},
		{"the N member that fails", &tds.Predicate{Column: "n", Op: tds.OpIn, Value: []any{"1", "abc"}, ValueNational: []bool{false, true}}, "Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"the plain member that fails", &tds.Predicate{Column: "n", Op: tds.OpIn, Value: []any{"1", "abc"}, ValueNational: []bool{true, false}}, "Conversion failed when converting the varchar value 'abc' to data type int."},
		{"an N member of a decimal", &tds.Predicate{Column: "m", Op: tds.OpIn, Value: []any{"abc"}, ValueNational: []bool{true}}, "Error converting data type nvarchar to numeric."},
		{"a plain member of a decimal", &tds.Predicate{Column: "m", Op: tds.OpIn, Value: []any{"abc"}}, "Error converting data type varchar to numeric."},
	}
	for _, c := range cases {
		for step, run := range []func() error{
			func() error { return textLiteralClash(c.p, env) },
			func() error { _, _, err := numberTextIn(env, c.p, int64(1), c.p.Value.([]any)); return err },
		} {
			err := run()
			if err == nil || err.Error() != c.want {
				t.Errorf("%s (step %d): got %v, want %q", c.name, step, err, c.want)
			}
		}
	}
	if listNational(&tds.Predicate{ValueNational: []bool{true}}, 3) {
		t.Error("a member past the marks is read as national")
	}
}

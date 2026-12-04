package engine_test

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestZZScratch(t *testing.T) {
	f, err := os.Open(os.Getenv("SCRATCH_STMTS"))
	if err != nil {
		t.Skip()
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		s := sc.Text()
		if s == "" {
			continue
		}
		rs, err := queryText(s)
		var out string
		if err != nil {
			out = "ERR " + err.Error()
		} else {
			cols := rs.Columns()
			rows, cerr := func() (r string, e error) {
				defer func() {
					if x := recover(); x != nil {
						e = fmt.Errorf("%v", x)
					}
				}()
				return rowText(collect(t, rs)), nil
			}()
			if cerr != nil {
				out = "PANIC " + cerr.Error()
			} else {
				ty := ""
				for _, c := range cols {
					ty += fmt.Sprintf("%v(%d,%d) ", c.Type.Kind, c.Type.Precision, c.Type.Scale)
				}
				out = rows + "   [" + ty + "]"
			}
		}
		var num interface{ SQLNumber() int }
		if err != nil && errors.As(err, &num) {
			out = fmt.Sprintf("Msg %d: %s", num.SQLNumber(), err.Error())
		}
		fmt.Printf("%s\n   => %s\n", s, out)
	}
}

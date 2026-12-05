// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

const percentileRows = "(VALUES (1,'a',10),(2,'a',20),(3,'b',5),(4,'b',NULL),(5,'b',15)) AS W(id,g,x)"

const percentileNullRows = "(VALUES (1,'a',CAST(NULL AS int)),(2,'a',CAST(NULL AS int)),(3,'b',5),(4,'c',CAST(NULL AS int)),(5,'c',8)) AS N(id,g,x)"

// Each number, class, state and message is the one SQL Server 2022 sent for the same statement.
var percentileErrors = []struct {
	sql          string
	number       uint32
	class, state uint8
	msg          string
}{
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(5) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(1.0000001) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_DISC(NULL) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT('5') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"DECLARE @f float = 5; SELECT id, PERCENTILE_CONT(@f) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY x) OVER (PARTITION BY g) AS p FROM N ORDER BY id", 8727, 16, 1, "Input parameter of percentile function is outside of range [0, 1]."},
	{"SELECT id, PERCENTILE_CONT(x) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, 16, 1, "Input parameter of PERCENTILE_CONT function must be a constant."},
	{"SELECT id, PERCENTILE_DISC(ABS(x)) WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8726, 16, 1, "Input parameter of PERCENTILE_DISC function must be a constant."},
	{"SELECT id, PERCENTILE_CONT('abc') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, 16, 5, "Error converting data type varchar to float."},
	{"SELECT id, PERCENTILE_CONT(N'abc') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8114, 16, 5, "Error converting data type nvarchar to float."},
	{"SELECT id, PERCENTILE_CONT('1e999') WITHIN GROUP (ORDER BY x) OVER () AS p FROM W ORDER BY id", 8115, 16, 2, "Arithmetic overflow error converting expression to data type float."},
}

func percentileFailure(b tds.Backend, sql string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	rs, err := engine.Query(context.Background(), b, sql)
	if err != nil {
		return err
	}
	defer rs.Close()
	for rs.Next() {
	}
	return rs.Err()
}

func TestAPercentileFractionErrorGoesOutUnderTheNumberClassAndStateSQLServerGivesIt(t *testing.T) {
	b := inmem.New()
	for _, c := range percentileErrors {
		sql := strings.ReplaceAll(strings.ReplaceAll(c.sql, "FROM W", "FROM "+percentileRows), "FROM N", "FROM "+percentileNullRows)
		err := percentileFailure(b, sql)
		if err == nil {
			t.Errorf("%s: no error, want Msg %d", c.sql, c.number)
			continue
		}
		tok := errorToken(err)
		if tok.Number != c.number || tok.Class != c.class || tok.State != c.state || tok.Msg != c.msg {
			t.Errorf("%s\n got Msg %d class %d state %d %q\nwant Msg %d class %d state %d %q", c.sql, tok.Number, tok.Class, tok.State, tok.Msg, c.number, c.class, c.state, c.msg)
		}
	}
}

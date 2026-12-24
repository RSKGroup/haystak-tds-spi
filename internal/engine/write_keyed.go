// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// keyedWrite runs an UPDATE or DELETE for a backend that takes keys: the backend names the key column of the table, the engine reads the keys of the records the WHERE reaches as a SELECT would, and the backend applies the write to them.
func keyedWrite(ctx context.Context, b tds.Backend, kw tds.KeyedWriter, sql, database, schema, table string, apply func(keys tds.Rows) (tds.Result, error)) (tds.Result, error) {
	key, err := kw.WriteKey(ctx, database, schema, table)
	if err != nil {
		return tds.Result{}, err
	}
	q, err := tsql.MatchQuery(sql, key)
	if err != nil || q == nil {
		return tds.Result{}, err
	}
	keys, err := runMatch(ctx, b, q, func() *tds.Query {
		again, perr := tsql.MatchQuery(sql, key)
		if perr != nil {
			return nil
		}
		return again
	})
	if err != nil {
		return tds.Result{}, err
	}
	defer keys.Close()
	return apply(keys)
}

// answerWrite is what a write answers once the backend has: the count it affected, noted against the open transaction, and any messages and OUTPUT rows as the result sets that go before the count.
func answerWrite(ctx context.Context, b tds.Backend, sql string, res tds.Result, err error, sets *tds.Rows) (int64, bool, error) {
	if res.RowsAffected > 0 && b.Capabilities().Tx == tds.TxNone {
		if st := stateFrom(ctx); st != nil {
			st.tx.noteLive(res.RowsAffected)
		}
	}
	if err != nil {
		tellWatcher(ctx, err)
		if res.Output != nil {
			res.Output.Close()
		}
		return 0, true, err
	}
	if sets == nil || (len(res.Notices) == 0 && res.Output == nil) {
		return res.RowsAffected, true, nil
	}
	var all []tds.Rows
	for _, m := range res.Notices {
		all = append(all, infoRows{Info{State: 1, Message: m}})
	}
	if res.Output != nil {
		all = append(all, res.Output)
	} else {
		all = append(all, affectedRows{res.RowsAffected, doneCommand(sql)})
	}
	*sets = joinSets(all)
	return res.RowsAffected, true, nil
}

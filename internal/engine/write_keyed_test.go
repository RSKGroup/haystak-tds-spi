// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// keyedBackend takes its UPDATEs and DELETEs by key, as a backend with no WHERE of its own does, and keeps what it was handed.
type keyedBackend struct {
	*inmem.Backend
	tx       tds.TxModel
	keyErr   error
	keyCol   string
	updated  []string
	deleted  []string
	assigned []tds.Assignment
	notices  []string
	output   [][]any
	outCols  []string
	inserts  int
	seenDB   []string
	failAt   int64
	failWith error
}

func (k *keyedBackend) Capabilities() tds.Caps {
	c := k.Backend.Capabilities()
	c.Tx = k.tx
	return c
}

func (k *keyedBackend) WriteKey(_ context.Context, db, _, table string) (string, error) {
	k.seenDB = append(k.seenDB, "key:"+db)
	if k.keyErr != nil {
		return "", k.keyErr
	}
	if k.keyCol != "" {
		return k.keyCol, nil
	}
	return "id", nil
}

func keysOf(rs tds.Rows) ([]string, error) {
	var out []string
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprint(v[0]))
	}
	sort.Strings(out)
	return out, rs.Err()
}

func (k *keyedBackend) UpdateKeys(_ context.Context, up *tds.Update, keys tds.Rows) (tds.Result, error) {
	k.seenDB = append(k.seenDB, "update:"+up.Database)
	got, err := keysOf(keys)
	k.updated, k.assigned = got, up.Assignments
	if k.failWith != nil {
		return tds.Result{RowsAffected: k.failAt}, k.failWith
	}
	return tds.Result{RowsAffected: int64(len(got)), Notices: k.notices}, err
}

func (k *keyedBackend) DeleteKeys(_ context.Context, del *tds.Delete, keys tds.Rows) (tds.Result, error) {
	k.seenDB = append(k.seenDB, "delete:"+del.Database)
	got, err := keysOf(keys)
	k.deleted = got
	return tds.Result{RowsAffected: int64(len(got))}, err
}

func (k *keyedBackend) Insert(ctx context.Context, in *tds.Insert) (tds.Result, error) {
	k.inserts++
	k.seenDB = append(k.seenDB, "insert:"+in.Database)
	res := tds.Result{RowsAffected: int64(len(in.Rows)), Notices: k.notices}
	if len(in.Output) > 0 {
		k.outCols = in.Output
		res.Output = &sliceRows{cols: []catalog.Column{{Name: "id", Type: types.Type{Kind: types.String}}}, rows: k.output}
	}
	return res, nil
}

type sliceRows struct {
	cols []catalog.Column
	rows [][]any
	at   int
}

func (s *sliceRows) Columns() []catalog.Column { return s.cols }
func (s *sliceRows) Next() bool                { s.at++; return s.at <= len(s.rows) }
func (s *sliceRows) Values() ([]any, error)    { return s.rows[s.at-1], nil }
func (s *sliceRows) Err() error                { return nil }
func (s *sliceRows) Close() error              { return nil }

func runKeyed(t *testing.T, b tds.Backend, sql string) ([]engine.Result, error) {
	t.Helper()
	res, _, err := engine.NewSession(b, "").ExecBatch(context.Background(), sql)
	return res, err
}

func TestAnUpdateAndADeleteHandTheBackendTheKeysOfTheWholeWhere(t *testing.T) {
	cases := []struct {
		sql  string
		want string
	}{
		{"id = 1", "[1]"},
		{"id <> 1", "[2]"},
		{"id > 0 AND name = 'alan'", "[2]"},
		{"id = 1 OR name = 'alan'", "[1 2]"},
		{"id IN (2, 7)", "[2]"},
		{"name LIKE 'a%'", "[1 2]"},
		{"name LIKE '%n'", "[2]"},
		{"id BETWEEN 2 AND 9", "[2]"},
		{"id NOT BETWEEN 2 AND 9", "[1]"},
		{"name IS NULL", "[]"},
		{"name IS NOT NULL", "[1 2]"},
		{"NOT (id = 1 OR id = 5)", "[2]"},
		{"(id = 1 OR id = 2) AND name <> 'ada'", "[2]"},
		{"id <= 1", "[1]"},
		{"id >= 2", "[2]"},
		{"id < 1", "[]"},
		{"id IN (SELECT user_id FROM orders WHERE amount > 150)", "[2]"},
	}
	for _, c := range cases {
		for _, kind := range []string{"UPDATE", "DELETE"} {
			k := &keyedBackend{Backend: inmem.New()}
			sql := "DELETE FROM users WHERE " + c.sql
			if kind == "UPDATE" {
				sql = "UPDATE users SET name = 'x' WHERE " + c.sql
			}
			if _, err := runKeyed(t, k, sql); err != nil {
				t.Errorf("%s: %v", sql, err)
				continue
			}
			got := k.deleted
			if kind == "UPDATE" {
				got = k.updated
			}
			if fmt.Sprint(got) != c.want {
				t.Errorf("%s\n  keys %v, want %s", sql, got, c.want)
			}
		}
	}
}

func TestAWriteWithNoWhereReachesEveryKeyAndTheAssignmentsAreHandedOver(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	if _, err := runKeyed(t, k, "UPDATE users SET name = 'x', id = 9"); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(k.updated) != "[1 2]" || len(k.assigned) != 2 || k.assigned[0].Column != "name" || k.assigned[1].Value != int64(9) {
		t.Errorf("keys %v, assignments %v", k.updated, k.assigned)
	}
}

func TestACountAndARowCountFollowTheKeysTheWriteReached(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	res, err := runKeyed(t, k, "UPDATE users SET name = 'x' WHERE id = 1 OR id = 2; SELECT @@ROWCOUNT")
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Affected != 2 {
		t.Fatalf("results %+v, want the count 2 and the SELECT", res)
	}
	if got := fmt.Sprint(collectRows(t, res[1].Rows)); got != "[[2]]" {
		t.Errorf("@@ROWCOUNT = %s, want 2", got)
	}
	res, err = runKeyed(t, k, "DELETE FROM users WHERE id = 99; SELECT @@ROWCOUNT")
	if err != nil || res[0].Affected != 0 {
		t.Fatalf("a write that reaches nothing: %+v, %v", res, err)
	}
	if got := fmt.Sprint(collectRows(t, res[1].Rows)); got != "[[0]]" {
		t.Errorf("@@ROWCOUNT = %s, want 0", got)
	}
}

func collectRows(t *testing.T, rs tds.Rows) [][]any {
	t.Helper()
	defer rs.Close()
	var out [][]any
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func TestABackendThatRefusesTheTableIsAskedBeforeAnyKeyIsRead(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New(), keyErr: errors.New("no writes to this table")}
	for _, sql := range []string{"UPDATE users SET name = 'x' WHERE id = 1", "DELETE FROM users WHERE id = 1"} {
		if _, err := runKeyed(t, k, sql); err == nil || !strings.Contains(err.Error(), "no writes to this table") {
			t.Errorf("%s: err = %v", sql, err)
		}
	}
	if k.updated != nil || k.deleted != nil {
		t.Errorf("a refused table was handed keys: %v %v", k.updated, k.deleted)
	}
}

func TestAWhereThatNamesNoColumnIsAnErrorAndWritesNothing(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	for _, sql := range []string{"UPDATE users SET name = 'x' WHERE nosuch = 1", "DELETE FROM users WHERE nosuch = 1 OR id = 1"} {
		if _, err := runKeyed(t, k, sql); err == nil || !strings.Contains(err.Error(), "nosuch") {
			t.Errorf("%s: err = %v, want Msg 207 naming the column", sql, err)
		}
	}
	if k.updated != nil || k.deleted != nil {
		t.Errorf("keys were handed over: %v %v", k.updated, k.deleted)
	}
}

func TestABackendWithoutKeysStillRefusesAWhereItCannotEvaluate(t *testing.T) {
	_, err := runKeyed(t, inmem.New(), "DELETE FROM users WHERE id = 1 OR id = 2")
	if err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Errorf("err = %v, want the refusal a plain backend always gave", err)
	}
}

func TestAnInsertWithOutputHandsTheBackendItsColumnsAndSendsTheRowsItAnswers(t *testing.T) {
	for sql, want := range map[string]string{
		"INSERT INTO users (id, name) OUTPUT inserted.id VALUES (3, 'x')":                    "[id]",
		"INSERT INTO users (id, name) OUTPUT [inserted].[id], INSERTED.name VALUES (3, 'x')": "[id name]",
		"INSERT INTO users (id, name) OUTPUT inserted.* VALUES (3, 'x')":                     "[*]",
		"INSERT INTO users OUTPUT inserted.id VALUES (3, 'x')":                               "[id]",
		"INSERT users (id, name) output inserted.id VALUES (3, 'x'), (4, 'y')":               "[id]",
	} {
		k := &keyedBackend{Backend: inmem.New(), output: [][]any{{"k1"}}}
		res, err := runKeyed(t, k, sql+"; SELECT @@ROWCOUNT")
		if err != nil {
			t.Errorf("%s: %v", sql, err)
			continue
		}
		if fmt.Sprint(k.outCols) != want {
			t.Errorf("%s: columns %v, want %s", sql, k.outCols, want)
		}
		if len(res) != 2 || res[0].Rows == nil {
			t.Errorf("%s: results %+v, want the OUTPUT rows and the SELECT", sql, res)
			continue
		}
		if got := fmt.Sprint(collectRows(t, res[0].Rows)); got != "[[k1]]" {
			t.Errorf("%s: rows %s", sql, got)
		}
		wantCount := "[[2]]"
		if !strings.Contains(sql, "(4, 'y')") {
			wantCount = "[[1]]"
		}
		if got := fmt.Sprint(collectRows(t, res[1].Rows)); got != wantCount {
			t.Errorf("%s: @@ROWCOUNT %s, want %s", sql, got, wantCount)
		}
	}
}

func TestAnOutputClauseThatIsNotWrittenWhole(t *testing.T) {
	for _, sql := range []string{
		"INSERT INTO users (id) OUTPUT VALUES (1)",
		"INSERT INTO users (id) OUTPUT inserted VALUES (1)",
		"INSERT INTO users (id) OUTPUT deleted.id VALUES (1)",
		"INSERT INTO users (id) OUTPUT inserted.id, VALUES (1)",
	} {
		k := &keyedBackend{Backend: inmem.New()}
		if _, err := runKeyed(t, k, sql); err == nil || k.inserts != 0 {
			t.Errorf("%s: err = %v, inserts %d; want a syntax error and no insert", sql, err, k.inserts)
		}
	}
}

func TestANoticeOfTheBackendReachesTheClientBeforeTheCountAndIsNoError(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New(), notices: []string{"the key already existed"}}
	res, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (3, 'x'); SELECT @@ROWCOUNT")
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 || res[0].Info == nil || res[0].Info.Message != "the key already existed" || res[0].Info.Class != 0 {
		t.Fatalf("results %+v, want the message, the count and the SELECT", res)
	}
	if res[1].Affected != 1 || res[1].Command == 0 {
		t.Errorf("count %+v, want 1 with the INSERT command", res[1])
	}
	if got := fmt.Sprint(collectRows(t, res[2].Rows)); got != "[[1]]" {
		t.Errorf("@@ROWCOUNT = %s, want 1", got)
	}
}

func rollbackError(t *testing.T, b tds.Backend, batch string) (error, string) {
	t.Helper()
	s := engine.NewSession(b, "")
	res, _, err := s.ExecBatch(context.Background(), batch)
	if err != nil {
		return err, ""
	}
	for _, r := range res {
		if r.Err != nil {
			return r.Err, ""
		}
	}
	return nil, ""
}

func TestARollbackAfterWritesToABackendWithNoTransactionsSaysTheChangesStay(t *testing.T) {
	cases := map[string]struct {
		batch string
		want  string
	}{
		"an update": {"BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 1; ROLLBACK", "not undone: 1 record change."},
		"a delete":  {"BEGIN TRAN; DELETE FROM users; ROLLBACK TRAN", "not undone: 2 record changes."},
		"an insert": {"BEGIN TRANSACTION; INSERT INTO users (id, name) VALUES (3, 'x'); ROLLBACK TRANSACTION", "not undone: 1 record change."},
		"two writes": {"BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 1; DELETE FROM users WHERE id = 2; ROLLBACK",
			"not undone: 2 record changes."},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			k := &keyedBackend{Backend: inmem.New()}
			err, _ := rollbackError(t, k, c.batch)
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "not undone") {
				t.Fatalf("err = %v, want it to say %q and that the changes are not undone", err, c.want)
			}
			if engine.RolledBack(err) == 0 {
				t.Errorf("the client is not told the transaction ended")
			}
		})
	}
}

func TestARollbackThatHadNoWriteToTheBackendIsPlain(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	for _, batch := range []string{
		"BEGIN TRAN; SELECT 1; ROLLBACK",
		"BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 99; ROLLBACK",
		"BEGIN TRAN; COMMIT; BEGIN TRAN; ROLLBACK",
		"UPDATE users SET name = 'x' WHERE id = 1; BEGIN TRAN; ROLLBACK",
	} {
		if err, _ := rollbackError(t, k, batch); err != nil {
			t.Errorf("%s: %v", batch, err)
		}
	}
}

func TestACommitAfterWritesAndAWriteOutsideATransactionSayNothing(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	if err, _ := rollbackError(t, k, "BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 1; COMMIT; BEGIN TRAN; ROLLBACK"); err != nil {
		t.Errorf("a rollback after a commit: %v", err)
	}
}

func TestARollbackToASavepointCountsOnlyWhatCameAfterIt(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	err, _ := rollbackError(t, k, "BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 1; SAVE TRAN a; ROLLBACK TRAN a")
	if err != nil {
		t.Errorf("nothing was written after the savepoint, yet: %v", err)
	}
	k = &keyedBackend{Backend: inmem.New()}
	err, _ = rollbackError(t, k, "BEGIN TRAN; SAVE TRAN a; UPDATE users SET name = 'x' WHERE id = 1; ROLLBACK TRAN a")
	if err == nil || !strings.Contains(err.Error(), "not undone") {
		t.Errorf("err = %v, want the changes after the savepoint named", err)
	}
	if engine.RolledBack(err) != 0 {
		t.Errorf("a rollback to a savepoint leaves the transaction open")
	}
	k = &keyedBackend{Backend: inmem.New()}
	err, _ = rollbackError(t, k, "BEGIN TRAN; SAVE TRAN a; UPDATE users SET name = 'x' WHERE id = 1; ROLLBACK TRAN a; ROLLBACK")
	if err == nil {
		t.Errorf("the changes after the savepoint are still applied when the whole transaction is rolled back")
	}
}

func TestABackendWithTransactionsOfItsOwnIsLeftAlone(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New(), tx: tds.TxFull}
	if err, _ := rollbackError(t, k, "BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 1; ROLLBACK"); err != nil {
		t.Errorf("a backend that undoes its own writes was told the changes stay: %v", err)
	}
}

func TestATransactionRequestRollbackAfterWritesSaysTheChangesStay(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	s := engine.NewSession(k, "")
	ctx := context.Background()
	if _, err := s.Transact(ctx, engine.TxBegin, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ExecBatch(ctx, "UPDATE users SET name = 'x' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	_, err := s.Transact(ctx, engine.TxRollback, "")
	if err == nil || !strings.Contains(err.Error(), "not undone") || engine.RolledBack(err) == 0 {
		t.Fatalf("err = %v, rolled back %d", err, engine.RolledBack(err))
	}
	if _, err := s.Transact(ctx, engine.TxBegin, ""); err != nil {
		t.Errorf("the next transaction does not begin: %v", err)
	}
	if _, err := s.Transact(ctx, engine.TxRollback, ""); err != nil {
		t.Errorf("a fresh transaction remembered the old writes: %v", err)
	}
}

func TestAnOutputClauseIsRefusedBeforeAnyWriteByABackendThatCannotAnswerIt(t *testing.T) {
	b := inmem.New()
	if _, err := runKeyed(t, b, "INSERT INTO users (id, name) OUTPUT inserted.id VALUES (3, 'x')"); err == nil || !errors.Is(err, tds.ErrUnsupported) {
		t.Fatalf("err = %v, want tds.ErrUnsupported", err)
	}
	rs, err := engine.Query(context.Background(), b, "SELECT id FROM users WHERE id = 3")
	if err != nil {
		t.Fatal(err)
	}
	if got := collectRows(t, rs); len(got) != 0 {
		t.Errorf("the refused INSERT wrote %v", got)
	}
}

func TestTheKeysAreTheColumnTheBackendNamesWhateverItsPlaceInTheTable(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New(), keyCol: "name"}
	if _, err := runKeyed(t, k, "DELETE FROM users WHERE id = 1 OR id = 2"); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(k.deleted) != "[ada alan]" {
		t.Errorf("keys %v, want the names", k.deleted)
	}
}

func TestTheErrorOfARollbackThatLeavesChangesDoesNotEndTheBatch(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	res, _, err := engine.NewSession(k, "").ExecBatch(context.Background(), "BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 1; ROLLBACK; SELECT 7 AS n")
	if err != nil {
		t.Fatalf("the error ended the batch: %v", err)
	}
	var sawError, sawSelect bool
	for _, r := range res {
		sawError = sawError || r.Err != nil
		sawSelect = sawSelect || (r.Rows != nil && fmt.Sprint(collectRows(t, r.Rows)) == "[[7]]")
	}
	if !sawError || !sawSelect {
		t.Errorf("error seen %v, the SELECT after it seen %v", sawError, sawSelect)
	}
}

func TestAKeyedWriteNamesTheDatabaseTheSessionIsIn(t *testing.T) {
	for sql, want := range map[string]string{
		"INSERT INTO users (id) VALUES (9)":           "insert:appdb",
		"UPDATE users SET name = 'x' WHERE id = 1":    "key:appdb update:appdb",
		"DELETE FROM users WHERE id = 1":              "key:appdb delete:appdb",
		"INSERT INTO other.dbo.users (id) VALUES (9)": "insert:other",
		"DELETE FROM other.dbo.users WHERE id = 1":    "key:other delete:other",
	} {
		k := &keyedBackend{Backend: inmem.New()}
		if _, _, err := engine.NewSession(k, "appdb").ExecBatch(context.Background(), sql); err != nil {
			t.Errorf("%s: %v", sql, err)
			continue
		}
		if got := strings.Join(k.seenDB, " "); got != want {
			t.Errorf("%s: the backend saw %q, want %q", sql, got, want)
		}
	}
}

func TestAWriteThatFailsAfterChangingSomeRecordsStillCountsThemForARollback(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New(), failAt: 1, failWith: errors.New("the write stopped after 1 record")}
	s := engine.NewSession(k, "")
	ctx := context.Background()
	if _, err := s.Transact(ctx, engine.TxBegin, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ExecBatch(ctx, "UPDATE users SET name = 'x'"); err == nil {
		t.Fatal("the failing write answered no error")
	}
	_, err := s.Transact(ctx, engine.TxRollback, "")
	if err == nil || !strings.Contains(err.Error(), "was already applied and is not undone: 1 record change.") {
		t.Fatalf("the rollback says %v, want the one change that landed before the failure", err)
	}
}

func TestAWriteThatFailsBeforeChangingAnythingLeavesARollbackPlain(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New(), failWith: errors.New("refused")}
	s := engine.NewSession(k, "")
	ctx := context.Background()
	if _, err := s.Transact(ctx, engine.TxBegin, ""); err != nil {
		t.Fatal(err)
	}
	_, _, _ = s.ExecBatch(ctx, "UPDATE users SET name = 'x'")
	if _, err := s.Transact(ctx, engine.TxRollback, ""); err != nil {
		t.Errorf("a write that changed nothing left a rollback that says %v", err)
	}
}

func trancount(t *testing.T, s *engine.Session) any {
	t.Helper()
	res, _, err := s.ExecBatch(context.Background(), "SELECT @@TRANCOUNT")
	if err != nil {
		t.Fatal(err)
	}
	return collectRows(t, res[len(res)-1].Rows)[0][0]
}

func TestAWriteUnderImplicitTransactionsOpensOneAndItsRollbackSaysTheChangesStay(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	s := engine.NewSession(k, "")
	ctx := context.Background()
	if _, _, err := s.ExecBatch(ctx, "SET IMPLICIT_TRANSACTIONS ON"); err != nil {
		t.Fatal(err)
	}
	if got := trancount(t, s); fmt.Sprint(got) != "0" {
		t.Fatalf("a transaction was open before any write: %v", got)
	}
	res, _, err := s.ExecBatch(ctx, "UPDATE users SET name = 'x' WHERE id = 1")
	if err != nil {
		t.Fatal(err)
	}
	var began bool
	for _, r := range res {
		began = began || (r.Tx != nil && r.Tx.Kind == engine.TxBegin && r.Tx.Edge)
	}
	if !began {
		t.Error("the client was not told a transaction began")
	}
	if got := trancount(t, s); fmt.Sprint(got) != "1" {
		t.Fatalf("@@TRANCOUNT = %v after a write, want 1", got)
	}
	res, _, err = s.ExecBatch(ctx, "IF @@TRANCOUNT > 0 ROLLBACK TRAN")
	var rerr error
	if err != nil {
		rerr = err
	}
	for _, r := range res {
		if r.Err != nil {
			rerr = r.Err
		}
	}
	if rerr == nil || !strings.Contains(rerr.Error(), "not undone: 1 record change.") {
		t.Fatalf("the rollback said %v, want the one change that stays", rerr)
	}
	if got := trancount(t, s); fmt.Sprint(got) != "0" {
		t.Errorf("@@TRANCOUNT = %v after the rollback", got)
	}
}

func TestACommitUnderImplicitTransactionsEndsItAndSaysNothing(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	s := engine.NewSession(k, "")
	ctx := context.Background()
	for _, sql := range []string{"SET IMPLICIT_TRANSACTIONS ON", "DELETE FROM users WHERE id = 1", "IF @@TRANCOUNT > 0 COMMIT TRAN"} {
		res, _, err := s.ExecBatch(ctx, sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		for _, r := range res {
			if r.Err != nil {
				t.Fatalf("%s: %v", sql, r.Err)
			}
		}
	}
	if got := trancount(t, s); fmt.Sprint(got) != "0" {
		t.Errorf("@@TRANCOUNT = %v after the commit", got)
	}
}

func TestWithImplicitTransactionsOffAWriteOpensNoTransaction(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	s := engine.NewSession(k, "")
	ctx := context.Background()
	for _, sql := range []string{"SET IMPLICIT_TRANSACTIONS ON", "SET IMPLICIT_TRANSACTIONS OFF", "DELETE FROM users WHERE id = 1"} {
		if _, _, err := s.ExecBatch(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if got := trancount(t, s); fmt.Sprint(got) != "0" {
		t.Errorf("@@TRANCOUNT = %v with implicit transactions off", got)
	}
}

func TestAWriteToASessionTableUnderImplicitTransactionsIsUndoneByTheRollback(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	s := engine.NewSession(k, "")
	ctx := context.Background()
	for _, sql := range []string{"CREATE TABLE #t (a int)", "SET IMPLICIT_TRANSACTIONS ON", "INSERT INTO #t (a) VALUES (1)", "IF @@TRANCOUNT > 0 ROLLBACK TRAN"} {
		if _, _, err := s.ExecBatch(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	res, _, err := s.ExecBatch(ctx, "SELECT COUNT(*) FROM #t")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(collectRows(t, res[len(res)-1].Rows)); got != "[[0]]" {
		t.Errorf("the session table holds %s after the rollback, want it empty", got)
	}
}

func TestTwoWritesUnderImplicitTransactionsAreOneTransaction(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	s := engine.NewSession(k, "")
	for _, sql := range []string{"SET IMPLICIT_TRANSACTIONS ON", "UPDATE users SET name = 'x' WHERE id = 1", "DELETE FROM users WHERE id = 2"} {
		if _, _, err := s.ExecBatch(context.Background(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if got := trancount(t, s); fmt.Sprint(got) != "1" {
		t.Errorf("@@TRANCOUNT = %v after two writes, want the one transaction", got)
	}
}

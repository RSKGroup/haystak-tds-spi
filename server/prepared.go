// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// maxPrepared is how many statements one connection may hold prepared at once.
var maxPrepared = 10000

type prepStmt struct{ decls, text string }

// prepared is the statements a connection has prepared, by the handle the client holds.
type prepared struct {
	stmts map[int32]prepStmt
	next  int32
}

func newPrepared() *prepared { return &prepared{stmts: map[int32]prepStmt{}} }

func (p *prepared) add(decls, text string) int32 {
	p.next++
	p.stmts[p.next] = prepStmt{decls, text}
	return p.next
}

func (p *prepared) drop(h int32) bool {
	_, ok := p.stmts[h]
	delete(p.stmts, h)
	return ok
}

func (p *prepared) reset() { clear(p.stmts) }

// A compile-time error of a statement that is prepared is followed by Msg 8180, as SQL Server does.
var compileErrors = map[int]bool{102: true, 105: true, 137: true, 156: true, 170: true, 207: true, 208: true, 209: true}

func errNumber(err error) int {
	var numbered interface{ SQLNumber() int }
	if errors.As(err, &numbered) {
		return numbered.SQLNumber()
	}
	return 0
}

// procError is the answer to a call of sp_prepare, sp_prepexec, sp_execute or sp_unprepare that failed before a statement ran: the error, the number as the return status, the handle if the call returns one, and the DONEPROC that ends the call.
func procError(errs []wire.ErrorToken, returnsHandle bool) []byte {
	out := wire.BuildErrors(errs)
	out = out[:len(out)-13] // the DONE of an error is the DONEPROC of the call here
	status := int32(1)
	if n := errs[len(errs)-1].Number; n > 0 {
		status = int32(n)
	}
	out = append(out, wire.ReturnStatus(status)...)
	if returnsHandle {
		out = append(out, wire.ReturnIntValue("", nil)...)
	}
	return append(out, wire.DoneProc(0x0002)...)
}

// numberedError is an error that has the number SQL Server gives it.
type numberedError struct {
	number int
	msg    string
	proc   string
}

func (e numberedError) Error() string   { return e.msg }
func (e numberedError) SQLNumber() int  { return e.number }
func (e numberedError) SQLProc() string { return e.proc }

// chained is an error that SQL Server follows with another.
type chained struct{ err, then error }

func (c chained) Error() string { return c.err.Error() }
func (c chained) Unwrap() error { return c.err }
func (c chained) Following() []error {
	var inner interface{ Following() []error }
	if errors.As(c.err, &inner) {
		return append(inner.Following(), c.then)
	}
	return []error{c.then}
}

// sqlError is an error of class 16 that names the procedure it came from, or none.
func sqlError(proc string, number uint32, state uint8, msg string) wire.ErrorToken {
	return wire.ErrorToken{Number: number, Msg: msg, Class: 16, State: state, Proc: proc}
}

// notSupplied is Msg 201 for a parameter of the procedure the call left out.
func notSupplied(proc, named, param string, state uint8) wire.ErrorToken {
	return sqlError(proc, 201, state, fmt.Sprintf("Procedure or function '%s' expects parameter '%s', which was not supplied.", named, param))
}

func handleArg(p wire.RPCParam) (int32, bool) {
	n, ok := p.Value.(int64)
	return int32(n), ok
}

func preparedProc(call wire.RPCCall) bool {
	switch call.ProcID {
	case wire.ProcPrepare, wire.ProcPrepExec, wire.ProcExecute, wire.ProcUnprepare:
		return true
	}
	return false
}

func notSupportedRPC(call wire.RPCCall) string {
	return "The remote procedure call " + call.Proc + " is not supported by this server."
}

// procRefused is the answer to an RPC the server cannot run: an error and the DONEPROC that ends the call, never the empty success a client would read as no rows.
func procRefused(msg string) []byte {
	return procError([]wire.ErrorToken{{Msg: msg, Class: 16, State: 1}}, false)
}

// rpcCalls answers the calls of one message in order, each as a call of a procedure; all but the last say that more follow.
func (s *Server) rpcCalls(ctx context.Context, sess *engine.Session, prep *prepared, info tds.SessionInfo, seeAll bool, calls []wire.RPCCall) []byte {
	var out []byte
	for i, call := range calls {
		var resp []byte
		switch {
		case call.Err != "":
			s.logf("rpc parameters declined: %s: %s", call.Proc, call.Err)
			resp = procRefused(call.Err)
		case preparedProc(call):
			resp = s.preparedRPC(ctx, sess, prep, info, seeAll, call)
		default:
			sql, ok := call.SQL()
			if !ok {
				resp = procRefused(notSupportedRPC(call))
				break
			}
			results, envDB, err := s.execBatch(ctx, sess, info, seeAll, sql)
			resp = procAnswer(results, envDB, err, nil, false, false)
		}
		if i < len(calls)-1 {
			resp = wire.InRPCBatch(resp)
		}
		out = append(out, resp...)
	}
	return out
}

// preparedRPC answers sp_prepare, sp_prepexec, sp_execute and sp_unprepare, the calls a driver makes for a statement it sends more than once or with values.
func (s *Server) preparedRPC(ctx context.Context, sess *engine.Session, prep *prepared, info tds.SessionInfo, seeAll bool, call wire.RPCCall) []byte {
	switch call.ProcID {
	case wire.ProcPrepare, wire.ProcPrepExec:
		return s.prepare(ctx, sess, prep, info, seeAll, call)
	case wire.ProcExecute:
		return s.executePrepared(ctx, sess, prep, info, seeAll, call)
	}
	if len(call.Params) < 1 {
		return procError([]wire.ErrorToken{notSupplied("sp_unprepare", "sp_unprepare/sp_cursorunprepare", "@handle", 13)}, false)
	}
	h, _ := handleArg(call.Params[0])
	if !prep.drop(h) {
		return procError([]wire.ErrorToken{sqlError("sp_unprepare", 8179, 8, fmt.Sprintf("Could not find prepared statement with handle %d.", h))}, false)
	}
	return append(wire.ReturnStatus(0), wire.DoneProc(0)...)
}

// procAnswer is what a call that ran a statement answers: the tokens of the statement, the return status, the handle when the call returns one, and the DONEPROC.
func procAnswer(results []engine.Result, envDB string, err error, handle *int32, hasHandle bool, compile bool) []byte {
	body, rerr := buildProcResponse(results, envDB, err)
	if compile {
		body = body[:len(body)-13] // SQL Server does not end the errors of a statement that does not compile with a DONEINPROC
	}
	if rerr != nil { // a set failed as it was read: the sets before it go out, then its error
		body = append(body, wire.EndInProc(wire.BuildErrorsMore(errorTokens(rerr), true))...)
		err = rerr
	}
	status, done := int32(0), uint16(0)
	if err != nil {
		status = 1
		if n := errNumber(err); n > 0 {
			status = int32(n)
		}
	}
	if compile {
		status, done = 8180, 0x0002
	}
	out := append(body, wire.ReturnStatus(status)...)
	if hasHandle {
		out = append(out, wire.ReturnIntValue("", handle)...)
	}
	return append(out, wire.DoneProc(done)...)
}

// prepare answers sp_prepare (the statement is kept and not run) and sp_prepexec (it is kept and run with the values the call gives); the handle goes back as the output parameter.
func (s *Server) prepare(ctx context.Context, sess *engine.Session, prep *prepared, info tds.SessionInfo, seeAll bool, call wire.RPCCall) []byte {
	proc, run := "sp_prepare", call.ProcID == wire.ProcPrepExec
	if run {
		proc = "sp_prepexec"
	}
	for i, name := range []string{"@handle", "@params", "@stmt"} {
		if len(call.Params) <= i {
			return procError([]wire.ErrorToken{notSupplied(proc, proc, name, 11)}, false)
		}
	}
	decls, _ := call.Params[1].Value.(string)
	text, ok := call.Params[2].Value.(string)
	if !ok {
		return procError([]wire.ErrorToken{sqlError(proc, 214, 2, "Procedure expects parameter '@statement' of type 'ntext/nchar/nvarchar'.")}, false)
	}
	if h, ok := handleArg(call.Params[0]); ok {
		prep.drop(h) // a call that passes a handle it holds prepares again in its place
	}
	if len(prep.stmts) >= maxPrepared {
		return procError([]wire.ErrorToken{sqlError(proc, 8180, 1, "Statement(s) could not be prepared: this connection already holds too many prepared statements.")}, true)
	}
	var sql string
	if run {
		var missing string
		var extra bool
		sql, missing, extra = wire.BindParams(text, decls, call.Params[3:])
		if bad := bindError(decls, text, missing, extra); bad != nil {
			return procError([]wire.ErrorToken{*bad}, true)
		}
	}
	var (
		results []engine.Result
		envDB   string
		err     error
	)
	switch {
	case run:
		results, envDB, err = s.execBatch(ctx, sess, info, seeAll, sql)
	case len(call.Params) > 3 && optionsReturnMetadata(call.Params[3]):
		if _, _, err = s.execBatch(ctx, sess, info, seeAll, "SET FMTONLY ON"); err == nil {
			defer func() { _, _, _ = s.execBatch(ctx, sess, info, seeAll, "SET FMTONLY OFF") }()
			cols, _, _ := wire.BindParams(text, decls, wire.NullValues(decls))
			results, envDB, err = s.execBatch(ctx, sess, info, seeAll, cols)
		}
	}
	compile := err != nil && compileErrors[errNumber(err)]
	if compile {
		err = chained{err, numberedError{8180, "Statement(s) could not be prepared.", proc}}
	}
	var handle *int32
	if !compile {
		h := prep.add(decls, text)
		handle = &h
	}
	return procAnswer(results, envDB, err, handle, true, compile)
}

// optionsReturnMetadata is the @options bit of sp_prepare that asks for the columns of the statement.
func optionsReturnMetadata(p wire.RPCParam) bool {
	n, _ := p.Value.(int64)
	return n&1 != 0
}

// bindError is the error SQL Server answers when a value has no parameter or a parameter has no value.
func bindError(decls, text, missing string, extra bool) *wire.ErrorToken {
	switch {
	case missing != "":
		e := sqlError("", 8178, 1, fmt.Sprintf("The parameterized query '(%s)%s' expects the parameter '%s', which was not supplied.", decls, text, missing))
		return &e
	case extra:
		e := sqlError("", 8144, 2, "Procedure or function  has too many arguments specified.")
		return &e
	}
	return nil
}

// executePrepared answers sp_execute: the statement held under the handle, run with the values the call gives.
func (s *Server) executePrepared(ctx context.Context, sess *engine.Session, prep *prepared, info tds.SessionInfo, seeAll bool, call wire.RPCCall) []byte {
	if len(call.Params) < 1 {
		return procError([]wire.ErrorToken{notSupplied("sp_execute", "sp_execute", "@handle", 12)}, false)
	}
	h, _ := handleArg(call.Params[0])
	st, ok := prep.stmts[h]
	if !ok {
		return procError([]wire.ErrorToken{sqlError("sp_execute", 8179, 4, fmt.Sprintf("Could not find prepared statement with handle %d.", h))}, false)
	}
	sql, missing, extra := wire.BindParams(st.text, st.decls, call.Params[1:])
	if bad := bindError(st.decls, st.text, missing, extra); bad != nil {
		return procError([]wire.ErrorToken{*bad}, false)
	}
	results, envDB, err := s.execBatch(ctx, sess, info, seeAll, sql)
	return procAnswer(results, envDB, err, nil, false, false)
}

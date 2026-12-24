// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package server runs the TDS wire protocol (PRELOGIN/LOGIN7, TLS-in-TDS, SQL_BATCH, RPC) on a tds.Backend.
// ListenAndServe is the one-liner; Server adds TLS, authentication, and server/database naming.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime/debug"
	"sync"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// Server serves a tds.Backend over the TDS wire. The zero value needs only Backend set; the rest is optional.
type Server struct {
	Backend    tds.Backend
	Auth       tds.Authenticator // optional; falls back to a Backend that implements Authenticator
	ServerName string            // reported as @@SERVERNAME (default "haystak")
	Database   string            // reported as the current database (default "master")
	TLSConfig  *tls.Config       // non-nil enables TLS-in-TDS
	// AllowPlaintext lets a client that advertises ENCRYPT_NOT_SUP downgrade a TLS-configured
	// listener to cleartext. The zero value refuses it: the LOGIN7 password is only obfuscated.
	AllowPlaintext bool
	Logf           func(string, ...any)
	Audit          func(tds.SessionEvent) // optional: called on each login and logout
	// SessionVisibility decides whether a principal may enumerate every live session via the runtime
	// DMVs / sp_who (SQL Server's VIEW SERVER STATE gate). nil ⇒ a caller sees only its own session.
	SessionVisibility func(context.Context, tds.Principal) bool

	regOnce sync.Once
	reg     *sessionRegistry

	tempOnce sync.Once
	temps    *engine.TempGlobals // the ## tables of the server, which all its sessions share
}

func (s *Server) tempTables() *engine.TempGlobals {
	s.tempOnce.Do(func() { s.temps = engine.NewTempGlobals() })
	return s.temps
}

func (s *Server) registry() *sessionRegistry {
	s.regOnce.Do(func() { s.reg = newSessionRegistry() })
	return s.reg
}

func (s *Server) audit(kind string, ok bool, info tds.SessionInfo, at time.Time) {
	s.logf("audit: %s ok=%v spid=%d user=%q host=%q app=%q", kind, ok, info.SessionID, info.LoginName, info.Host, info.Program)
	if s.Audit != nil {
		s.Audit(tds.SessionEvent{Kind: kind, Succeeded: ok, Session: info, At: at})
	}
}

// CloseSessions ends every live session for which match reports true, as KILL does, and returns
// the sessions it ended. match runs outside the registry lock, so it may consult a backend.
func (s *Server) CloseSessions(match func(tds.SessionInfo, tds.Principal) bool) []tds.SessionInfo {
	var ended []tds.SessionInfo
	for _, l := range s.registry().live() {
		if match(l.info, l.princ) {
			_ = l.conn.Close()
			ended = append(ended, l.info)
		}
	}
	return ended
}

// ListenAndServe serves b on addr (host:port) with default settings: no TLS, anonymous auth.
func ListenAndServe(addr string, b tds.Backend) error {
	return (&Server{Backend: b}).ListenAndServe(addr)
}

// ListenAndServe listens on addr (host:port) and serves until the listener fails.
func (s *Server) ListenAndServe(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	return s.Serve(ln)
}

// Serve accepts connections on ln and serves each in its own goroutine until Accept fails.
func (s *Server) Serve(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.handle(conn)
	}
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()
	defer func() {
		if r := recover(); r != nil {
			s.logf("PANIC in connection: %v\n%s", r, debug.Stack())
		}
	}()
	s.logf("conn from %s", conn.RemoteAddr())
	sess, princ, db, info, err := s.handshake(conn)
	if err != nil {
		s.logf("handshake error: %v", err)
		return
	}
	defer func() {
		s.registry().remove(info.SessionID)
		s.audit("logout", true, info, time.Now())
	}()
	s.logf("handshake complete (user=%q db=%q spid=%d)", princ.Username, db, info.SessionID)
	s.serve(sess, princ, db, info)
}

// negotiateEncryption decides the PRELOGIN encryption answer. A TLS-configured listener refuses a
// cleartext session unless allowPlaintext is set; an unparseable PRELOGIN fails closed the same way.
func negotiateEncryption(tlsConfigured, allowPlaintext bool, payload []byte) (wire.Encryption, bool, error) {
	if !tlsConfigured {
		return wire.EncryptNotSup, false, nil
	}
	required := !allowPlaintext
	pl, perr := wire.ParsePrelogin(payload)
	if perr != nil {
		if required {
			return wire.EncryptReq, false, fmt.Errorf("server: PRELOGIN unreadable and encryption is required: %w", perr)
		}
		return wire.EncryptNotSup, false, nil
	}
	enc, ok := pl.Encryption()
	wantsTLS := ok && enc != wire.EncryptNotSup
	if wantsTLS {
		if required {
			return wire.EncryptReq, true, nil
		}
		return wire.EncryptOn, true, nil
	}
	if required {
		return wire.EncryptReq, false, errors.New("server: client advertised ENCRYPT_NOT_SUP but this listener requires encryption")
	}
	return wire.EncryptNotSup, false, nil
}

func (s *Server) handshake(conn net.Conn) (net.Conn, tds.Principal, string, tds.SessionInfo, error) {
	var none tds.Principal
	var nosess tds.SessionInfo
	pre, err := wire.ReadMessage(conn)
	if err != nil {
		return nil, none, "", nosess, err
	}
	s.logf("recv PRELOGIN type=0x%02X len=%d", byte(pre.Type), len(pre.Payload))
	if pre.Type != wire.PacketPreLogin {
		return nil, none, "", nosess, errors.New("server: expected PRELOGIN")
	}

	respEnc, useTLS, negErr := negotiateEncryption(s.TLSConfig != nil, s.AllowPlaintext, pre.Payload)
	// Answer even when refusing: MS-TDS expects ENCRYPT_REQ back so the client reports why it failed.
	if err := s.send(conn, wire.ServerPreloginResponse(respEnc)); err != nil {
		return nil, none, "", nosess, err
	}
	s.logf("sent PRELOGIN response (enc=%d)", respEnc)
	if negErr != nil {
		return nil, none, "", nosess, negErr
	}

	if useTLS {
		tlsConn, terr := wire.ServerTLS(conn, s.TLSConfig)
		if terr != nil {
			return nil, none, "", nosess, fmt.Errorf("server: tls handshake: %w", terr)
		}
		s.logf("TLS established")
		conn = tlsConn
	}

	login, err := wire.ReadMessage(conn)
	if err != nil {
		return nil, none, "", nosess, err
	}
	s.logf("recv LOGIN7 type=0x%02X len=%d", byte(login.Type), len(login.Payload))
	if login.Type != wire.PacketLogin7 {
		return nil, none, "", nosess, errors.New("server: expected LOGIN7")
	}
	l, err := wire.ParseLogin7(login.Payload)
	if err != nil {
		return nil, none, "", nosess, err
	}
	s.logf("login user=%q db=%q app=%q tls=%v", l.UserName, l.Database, l.AppName, useTLS)

	princ, autherr := s.authenticate(context.Background(), tds.Login{
		Username: l.UserName, Password: l.Password, Database: l.Database,
		AppName: l.AppName, Host: l.HostName,
	})
	if autherr != nil {
		s.logf("auth rejected user=%q: %v", l.UserName, autherr)
		s.audit("login", false, tds.SessionInfo{LoginName: l.UserName, Host: l.HostName, Program: l.AppName, LoginTime: time.Now()}, time.Now())
		_ = s.send(conn, wire.LoginError("Login failed for user '"+l.UserName+"'."))
		return nil, none, "", nosess, autherr
	}

	loginDB := s.database()
	if l.Database != "" {
		loginDB = l.Database
	}
	if err := s.send(conn, wire.BuildLoginResponse(s.serverName(), loginDB)); err != nil {
		return nil, none, "", nosess, err
	}
	s.logf("sent LOGIN response")
	info := s.registry().add(l.UserName, l.HostName, l.AppName, time.Now())
	s.registry().attach(info, conn, princ)
	s.audit("login", true, info, info.LoginTime)
	return conn, princ, loginDB, info, nil
}

// authenticate runs the configured Authenticator, else a Backend that implements one; with neither
// configured it allows the connection anonymously (trusting the presented username).
func (s *Server) authenticate(ctx context.Context, l tds.Login) (tds.Principal, error) {
	a := s.Auth
	if a == nil {
		if ba, ok := s.Backend.(tds.Authenticator); ok {
			a = ba
		}
	}
	if a == nil {
		return tds.Principal{Username: l.Username}, nil
	}
	return a.Authenticate(ctx, l)
}

// StaticAuth is a convenience Authenticator backed by a username→password map (for demos/tests).
func StaticAuth(creds map[string]string) tds.Authenticator {
	return tds.AuthFunc(func(ctx context.Context, l tds.Login) (tds.Principal, error) {
		if pw, ok := creds[l.Username]; ok && pw == l.Password {
			return tds.Principal{Username: l.Username}, nil
		}
		return tds.Principal{}, fmt.Errorf("login failed for user %q", l.Username)
	})
}

func (s *Server) serve(conn net.Conn, princ tds.Principal, initialDB string, info tds.SessionInfo) {
	ctx := tds.WithCurrentSession(tds.WithPrincipal(context.Background(), princ), info)
	seeAll := s.SessionVisibility != nil && s.SessionVisibility(ctx, princ)
	sess := engine.NewSession(s.Backend, initialDB)
	sess.ShareTempGlobals(s.tempTables())
	sess.StreamRows()
	defer sess.Close()
	prep := newPrepared()
	var held []wire.Message
	for {
		var msg wire.Message
		if len(held) > 0 {
			msg, held = held[0], held[1:]
		} else {
			var err error
			if msg, err = wire.ReadMessage(conn); err != nil {
				if !errors.Is(err, io.EOF) {
					s.logf("read error: %v", err)
				}
				return
			}
		}
		watch := newConnWatch(conn)
		keep := s.handleMessage(conn, sess, prep, engine.WithWatcher(ctx, watch), info, seeAll, msg)
		attention, heard, gone := watch.finish()
		held = append(held, heard...)
		if !keep {
			return
		}
		if attention && !watch.acknowledged() && s.send(conn, wire.AttentionAck()) != nil {
			return
		}
		if gone != nil {
			if !errors.Is(gone, io.EOF) {
				s.logf("read error: %v", gone)
			}
			return
		}
	}
}

// handleMessage processes one client message (false ⇒ close the connection); a panic is recovered and returned as a SQL error.
func (s *Server) handleMessage(conn net.Conn, sess *engine.Session, prep *prepared, ctx context.Context, info tds.SessionInfo, seeAll bool, msg wire.Message) (keepGoing bool) {
	defer func() {
		if r := recover(); r != nil {
			s.logf("PANIC handling message: %v\n%s", r, debug.Stack())
			_ = s.send(conn, wire.BuildError(fmt.Sprintf("internal error: %v", r)))
			keepGoing = true
		}
	}()
	s.logf("recv type=0x%02X len=%d", byte(msg.Type), len(msg.Payload))
	answer := func(p []byte) []byte { return p }
	if msg.Reset && (msg.Type == wire.PacketSQLBatch || msg.Type == wire.PacketRPC) {
		sess.Reset()
		prep.reset()
		answer = func(p []byte) []byte { return append(wire.EnvChangeResetAck(), p...) } // the token that says the reset was done leads the answer
	}
	var sql string
	switch msg.Type {
	case wire.PacketSQLBatch:
		sql = wire.DecodeSQLBatch(msg.Payload)
	case wire.PacketRPC:
		calls, ok := wire.ParseRPCs(msg.Payload)
		if !ok {
			s.logf("rpc decode declined: %s", wire.RPCDiag(msg.Payload))
			return s.respond(conn, ctx, answer(procRefused("The incoming tabular data stream (TDS) remote procedure call (RPC) protocol stream is incorrect."))) == nil
		}
		if len(calls) > 1 || calls[0].Err != "" || preparedProc(calls[0]) {
			return s.respond(conn, ctx, answer(s.rpcCalls(ctx, sess, prep, info, seeAll, calls))) == nil
		}
		expanded, ok := calls[0].SQL()
		if !ok {
			s.logf("rpc declined: %s", wire.RPCDiag(msg.Payload))
			return s.respond(conn, ctx, answer(procRefused(notSupportedRPC(calls[0])))) == nil
		}
		sql = expanded
	case wire.PacketAttention:
		_ = s.send(conn, wire.AttentionAck()) // ack the cancel so the client doesn't wait forever
		return true
	case wire.PacketTransactionManager:
		return s.respond(conn, ctx, answer(s.transactionResponse(ctx, sess, msg.Payload))) == nil
	default:
		return true
	}
	s.logf("stmt: %q", sql)
	results, envDB, err := s.execBatch(ctx, sess, info, seeAll, sql)
	if err != nil {
		s.logf("query error: %v", err)
	}
	resp, rerr := buildBatchResponse(results, envDB, err)
	if rerr != nil { // a set failed as it was read: the sets before it go out, then its error
		s.logf("response error: %v", rerr)
		_ = s.respond(conn, ctx, answer(append(resp, errorResponse(rerr)...)))
		return true
	}
	return s.respond(conn, ctx, answer(resp)) == nil
}

// execBatch runs one batch for a client, which sees the sessions of its own login or all of them as the host allows.
func (s *Server) execBatch(ctx context.Context, sess *engine.Session, info tds.SessionInfo, seeAll bool, sql string) ([]engine.Result, string, error) {
	visible := s.registry().snapshot()
	if !seeAll {
		visible = ownSession(info, visible)
	}
	return sess.ExecBatch(tds.WithSessions(ctx, visible), sql)
}

// transactionResponse answers a transaction manager request, which a driver sends in place of a batch to begin, commit or roll back a transaction or to save a point in it.
func (s *Server) transactionResponse(ctx context.Context, sess *engine.Session, payload []byte) []byte {
	req, _ := wire.DecodeTMRequest(payload) // a request that does not decode is the zero request, which is of no known type
	kinds := map[uint16]engine.TxKind{wire.TMBegin: engine.TxBegin, wire.TMCommit: engine.TxCommit, wire.TMRollback: engine.TxRollback, wire.TMSave: engine.TxSave}
	kind, known := kinds[req.Type]
	if !known {
		s.logf("transaction manager request declined: type %d", req.Type)
		return wire.BuildErrorNumber(0, "The transaction manager request is not supported.")
	}
	ev, err := sess.Transact(ctx, kind, req.Name)
	if err != nil {
		s.logf("transaction manager error: %v", err)
		return errorResponse(err)
	}
	return append(txEnvChange(ev), wire.DoneCommand(wire.CmdTM, false)...)
}

// txEnvChange is the ENVCHANGE that tells the client a transaction began or ended; none for a statement that did neither.
func txEnvChange(ev engine.TxEvent) []byte {
	if !ev.Edge {
		return nil
	}
	d := wire.TxDescriptor(ev.Number)
	switch ev.Kind {
	case engine.TxBegin:
		return wire.EnvChangeBeginTran(d)
	case engine.TxCommit:
		return wire.EnvChangeCommitTran(d)
	}
	return wire.EnvChangeRollbackTran(d)
}

// txCommand is the command SQL Server names a transaction statement by in its DONE.
func txCommand(k engine.TxKind) uint16 {
	switch k {
	case engine.TxBegin:
		return wire.CmdBegin
	case engine.TxCommit:
		return wire.CmdCommit
	case engine.TxRollback:
		return wire.CmdRollback
	}
	return wire.CmdSave
}

// buildResponse renders every result set in order (DONE_MORE between them), led by an ENVCHANGE on USE.
func buildResponse(results []engine.Result, envDB string) ([]byte, error) {
	return buildBatchResponse(results, envDB, nil)
}

// buildBatchResponse is buildResponse for a batch an error ended: it follows the result sets before it, and the error of a statement the batch went on after takes its place among them; a set that fails as it is read comes back as the error with the bytes before it.
func buildBatchResponse(results []engine.Result, envDB string, final error) ([]byte, error) {
	return buildTokens(results, envDB, final, false)
}

// buildProcResponse is buildBatchResponse for the statement inside a procedure a client calls by RPC: each statement ends in DONEINPROC, and the DONEPROC that ends the call follows.
func buildProcResponse(results []engine.Result, envDB string, final error) ([]byte, error) {
	return buildTokens(results, envDB, final, true)
}

func buildTokens(results []engine.Result, envDB string, final error, inProc bool) ([]byte, error) {
	var out []byte
	if envDB != "" {
		out = wire.EnvChangeDatabase(envDB)
	}
	if len(results) == 0 && final == nil {
		if inProc {
			return out, nil
		}
		return append(out, wire.EmptyDone()...), nil
	}
	endsInMessage := false
	for i, r := range results {
		more := i < len(results)-1 || final != nil || inProc
		endsInMessage = r.Info != nil && r.Info.Command == 0
		start := len(out)
		endsInDone := true
		if r.Info != nil {
			out = append(out, wire.BuildInfo(wire.InfoToken{Number: uint32(r.Info.Number), Msg: r.Info.Message, Class: r.Info.Class, State: r.Info.State})...)
			if r.Info.Command != 0 { // a PRINT or a RAISERROR is a statement of its own, which its DONE closes
				out = append(out, wire.DoneCommand(r.Info.Command, more)...)
			} else {
				endsInDone = false
			}
		} else if r.Err != nil {
			out = append(out, wire.BuildErrorsMore(errorTokens(r.Err), more)...)
		} else if r.Tx != nil {
			out = append(out, txEnvChange(*r.Tx)...)
			out = append(out, wire.DoneCommand(txCommand(r.Tx.Kind), more)...)
		} else if r.Rows == nil {
			n := uint64(0)
			if r.Affected > 0 {
				n = uint64(r.Affected)
			}
			out = append(out, wire.DoneRows(n, r.Command, more)...)
		} else {
			cols := r.Rows.Columns()
			var data [][]any
			for r.Rows.Next() {
				v, err := r.Rows.Values()
				if err != nil {
					r.Rows.Close()
					return out, err
				}
				data = append(data, v)
			}
			err := r.Rows.Err()
			r.Rows.Close()
			if err != nil && exec.IsAfterRows(err) {
				out = append(out, rolledBefore(wire.BuildRowsThenErrorsMore(cols, data, errorTokens(err), more), r.Rolled)...)
			} else if err != nil {
				return out, engine.MarkRolledBack(err, r.Rolled)
			} else {
				out = append(out, wire.BuildResultSetCount(cols, data, more, !r.NoCount)...)
			}
		}
		if inProc && endsInDone {
			wire.EndInProc(out[start:])
		}
	}
	if final != nil {
		if inProc {
			return append(out, wire.EndInProc(rolledBefore(wire.BuildErrorsMore(errorTokens(final), true), engine.RolledBack(final)))...), nil
		}
		return append(out, errorResponse(final)...), nil
	}
	if endsInMessage && !inProc {
		out = append(out, wire.EmptyDone()...) // the DONE that closes the batch follows a message
	}
	return out, nil
}

// respond sends the answer to a message. A client that canceled while the statement ran is answered as SQL Server answers it: the end of the statement with no error of its own, then the acknowledgement of the cancel. What the write said when it stopped, such as how many records it had written, goes before the end as an informational message.
func (s *Server) respond(conn net.Conn, ctx context.Context, payload []byte) error {
	if w, ok := engine.WatcherFrom(ctx).(*connWatch); ok && w.canceled() {
		var ended []byte
		if msg := w.report(); msg != "" {
			ended = wire.BuildInfo(wire.InfoToken{Msg: msg, State: 1})
		}
		if err := s.send(conn, append(ended, wire.CancelDone()...)); err != nil {
			return err
		}
		return s.send(conn, wire.AttentionAck())
	}
	return s.send(conn, payload)
}

func (s *Server) send(conn net.Conn, payload []byte) error {
	return wire.WriteMessage(conn, wire.Message{Type: wire.PacketResponse, Payload: payload}, wire.DefaultPacketSize)
}

func (s *Server) serverName() string {
	if s.ServerName != "" {
		return s.ServerName
	}
	return "haystak"
}

func (s *Server) database() string {
	if s.Database != "" {
		return s.Database
	}
	return "master"
}

// errorResponse is the ERROR token for a failed statement, carrying the number SQL Server gives it when the error names one, and one more token for each error that follows it (SQL Server sends two for some statements).
func errorResponse(err error) []byte {
	return rolledBefore(wire.BuildErrors(errorTokens(err)), engine.RolledBack(err))
}

// rolledBefore puts the ENVCHANGE that tells the client its transaction number n was rolled back before the DONE that ends resp.
func rolledBefore(resp []byte, n uint64) []byte {
	if n == 0 {
		return resp
	}
	at := len(resp) - 13
	out := append([]byte(nil), resp[:at]...)
	out = append(out, wire.EnvChangeRollbackTran(wire.TxDescriptor(n))...)
	return append(out, resp[at:]...)
}

func errorTokens(err error) []wire.ErrorToken {
	toks := []wire.ErrorToken{errorToken(err)}
	var more interface{ Following() []error }
	if errors.As(err, &more) {
		for _, f := range more.Following() {
			toks = append(toks, errorToken(f))
		}
	}
	return toks
}

func errorToken(err error) wire.ErrorToken {
	var numbered interface{ SQLNumber() int }
	msg := err.Error()
	if errors.As(err, &numbered) && numbered.SQLNumber() > 0 {
		class, state := sqlerr.ClassState(err, numbered.SQLNumber(), msg)
		tok := wire.ErrorToken{Number: uint32(numbered.SQLNumber()), Msg: msg, Class: class, State: state}
		var named interface{ SQLProc() string }
		if errors.As(err, &named) {
			tok.Proc = named.SQLProc()
		}
		return tok
	}
	return wire.ErrorToken{Msg: msg}
}

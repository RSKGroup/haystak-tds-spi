// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// startAudited starts a server whose logouts arrive on the channel, each after the session it ended has been let go.
func startAudited(t *testing.T) (string, chan tds.SessionEvent) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	logouts := make(chan tds.SessionEvent, 8)
	s := &Server{Backend: inmem.New(), Audit: func(ev tds.SessionEvent) {
		if ev.Kind == "logout" {
			logouts <- ev
		}
	}}
	go func() { _ = s.Serve(ln) }()
	return ln.Addr().String(), logouts
}

// A ## table made on one connection is read, written and dropped on another, and is gone when the connection that made it ends.
func TestAGlobalTempTableIsSharedByTheConnectionsOfAServer(t *testing.T) {
	addr, logouts := startAudited(t)
	one := signIn(t, addr, "ada", "pw")
	two := signIn(t, addr, "alan", "pw")
	defer two.Close()
	if n, _ := answerOf(t, one, "CREATE TABLE ##shared (a int); INSERT ##shared VALUES (1), (2)", false); n != 0 {
		t.Fatalf("CREATE TABLE ##shared answered Msg %d", n)
	}
	if n, v := answerOf(t, two, "SELECT COUNT(*) FROM ##shared", false); n != 0 || v != 2 {
		t.Errorf("the other connection read Msg %d, count %d; want the 2 rows", n, v)
	}
	if n, _ := answerOf(t, two, "INSERT ##shared VALUES (3)", false); n != 0 {
		t.Errorf("the other connection's INSERT answered Msg %d", n)
	}
	if _, v := answerOf(t, one, "SELECT COUNT(*) FROM ##shared", false); v != 3 {
		t.Errorf("the maker reads %d rows after the other's insert, want 3", v)
	}
	if n, _ := answerOf(t, two, "CREATE TABLE ##shared (a int)", false); n != 2714 {
		t.Errorf("a second CREATE TABLE ##shared answered Msg %d, want 2714", n)
	}
	one.Close()
	<-logouts
	if n, _ := answerOf(t, two, "SELECT COUNT(*) FROM ##shared", false); n != 208 {
		t.Errorf("after the maker ended, the other connection read Msg %d; want Msg 208", n)
	}
}

// A ## table whose maker has ended stays for the open transaction of another connection that has written it, and goes when that transaction ends.
func TestAGlobalTempTableStaysForAnOpenTransactionThatWroteIt(t *testing.T) {
	addr, logouts := startAudited(t)
	one := signIn(t, addr, "ada", "pw")
	two := signIn(t, addr, "alan", "pw")
	defer two.Close()
	if n, _ := answerOf(t, one, "CREATE TABLE ##held (a int); INSERT ##held VALUES (1)", false); n != 0 {
		t.Fatalf("CREATE TABLE ##held answered Msg %d", n)
	}
	if n, _ := answerOf(t, two, "BEGIN TRAN; INSERT ##held VALUES (2)", false); n != 0 {
		t.Fatalf("the other connection's INSERT answered Msg %d", n)
	}
	one.Close()
	<-logouts
	if n, v := answerOf(t, two, "SELECT COUNT(*) FROM ##held", false); n != 0 || v != 2 {
		t.Errorf("inside the transaction the table read Msg %d, count %d; want its 2 rows", n, v)
	}
	if n, _ := answerOf(t, two, "COMMIT", false); n != 0 {
		t.Fatalf("COMMIT answered Msg %d", n)
	}
	if n, _ := answerOf(t, two, "SELECT COUNT(*) FROM ##held", false); n != 208 {
		t.Errorf("after the transaction the table read Msg %d; want Msg 208", n)
	}
}

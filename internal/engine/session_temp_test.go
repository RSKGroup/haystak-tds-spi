// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

type sessionStep struct{ conn, sql, want string }

type sessionCase struct {
	name  string
	steps []sessionStep
}

func runSessionCases(t *testing.T, cases []sessionCase) {
	t.Helper()
	for _, c := range cases {
		b := storedFixture(t)
		conns := map[string]*engine.Session{}
		shared := engine.NewTempGlobals()
		for i, st := range c.steps {
			sess := conns[st.conn]
			if sess == nil {
				sess = engine.NewSession(b, "t407db")
				sess.ShareTempGlobals(shared)
				sess.StreamRows()
				conns[st.conn] = sess
			}
			if st.sql == "--CLOSE" {
				sess.Close()
				delete(conns, st.conn)
				continue
			}
			if st.sql == "--RESET" {
				sess.Reset()
				continue
			}
			got := keyNameHex.ReplaceAllString(batchAnswer(t, sess, st.sql), "${1}<h>'")
			got = constraintTab.ReplaceAllString(got, "<id>'")
			if got != st.want {
				t.Errorf("%s step %d (connection %s)\n%s\n got %s\nwant %s", c.name, i+1, st.conn, st.sql, got, st.want)
			}
		}
	}
}

func TestATemporaryTableLivesForTheConnectionAndTheScopeThatMadeIt(t *testing.T) {
	runSessionCases(t, sessionTempCases)
}

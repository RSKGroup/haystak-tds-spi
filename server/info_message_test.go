// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

// A message sits among the result sets where SQL Server sends it, and a response that ends in a message ends in the DONE of the batch (1540).
func TestAMessageIsSentBetweenTheResultSetsAndTheLastDoneFollowsIt(t *testing.T) {
	one := func() *rowsThenFail { return &rowsThenFail{rows: [][]any{{int32(7)}}} }
	cols := one().Columns()
	set := func(more bool) []byte { return wire.BuildResultSet(cols, [][]any{{int32(7)}}, more) }
	blank := engine.Info{State: 1, Message: " "}
	sentence := engine.Info{Number: 15470, State: 1, Class: 10, Message: "No foreign keys reference table 't', or you do not have permissions on referencing tables."}
	token := func(i engine.Info) []byte {
		return wire.BuildInfo(wire.InfoToken{Number: uint32(i.Number), Msg: i.Message, Class: i.Class, State: i.State})
	}
	cases := []struct {
		name    string
		results []engine.Result
		want    []byte
	}{
		{"a message after the last set", []engine.Result{{Rows: one()}, {Info: &blank}, {Rows: one()}, {Info: &sentence}},
			bytes.Join([][]byte{set(true), token(blank), set(true), token(sentence), wire.EmptyDone()}, nil)},
		{"a message before the only set", []engine.Result{{Info: &blank}, {Rows: one()}},
			bytes.Join([][]byte{token(blank), set(false)}, nil)},
		{"messages alone", []engine.Result{{Info: &blank}, {Info: &sentence}},
			bytes.Join([][]byte{token(blank), token(sentence), wire.EmptyDone()}, nil)},
		{"no message", []engine.Result{{Rows: one()}, {Rows: one()}},
			bytes.Join([][]byte{set(true), set(false)}, nil)},
	}
	for _, c := range cases {
		got, err := buildResponse(c.results, "")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !bytes.Equal(got, c.want) {
			t.Errorf("%s: the response is\n% x\nwant\n% x", c.name, got, c.want)
		}
	}
}

// The INFO token carries the number, state and class of the message, as the ERROR token carries an error's, and ParseTokens reads it back (1540).
func TestTheInfoTokenCarriesTheMessage(t *testing.T) {
	out := wire.BuildInfo(wire.InfoToken{Number: 15469, Msg: "No constraints", Class: 10, State: 1})
	toks, err := wire.ParseTokens(out)
	if err != nil || len(toks) != 1 || toks[0].Type != 0xAB {
		t.Fatalf("tokens %v, %v; want one INFO token", toks, err)
	}
	b := toks[0].Data
	if n := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24; n != 15469 || b[4] != 1 || b[5] != 10 {
		t.Errorf("number %d state %d class %d, want 15469 1 10", n, b[4], b[5])
	}
}

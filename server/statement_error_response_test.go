// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// The result sets before a batch-ending error are sent with it, and the error of a statement takes its place among them (1563).
func TestTheErrorThatEndsABatchFollowsTheSetsBeforeIt(t *testing.T) {
	one := func() *rowsThenFail { return &rowsThenFail{rows: [][]any{{int32(7)}}} }
	set, failed := engine.Result{Rows: one()}, engine.Result{Affected: -1, Err: numbered{n: 8134}}
	out, err := buildBatchResponse([]engine.Result{set, failed, {Rows: one()}}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"COLMETADATA", "ROW", "DONE 0x0011", "ERROR 8134", "DONE 0x0003", "COLMETADATA", "ROW", "DONE 0x0010"}
	if got := tokenKinds(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("a statement's error among the sets: got %v, want %v", got, want)
	}
	set = engine.Result{Rows: one()}
	out, err = buildBatchResponse([]engine.Result{set}, "", numbered{n: 245})
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"COLMETADATA", "ROW", "DONE 0x0011", "ERROR 245", "DONE 0x0002"}
	if got := tokenKinds(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("the error that ended the batch: got %v, want %v", got, want)
	}
	out, err = buildBatchResponse(nil, "", numbered{n: 245})
	if err != nil || !reflect.DeepEqual(tokenKinds(t, out), []string{"ERROR 245", "DONE 0x0002"}) {
		t.Errorf("an error with no set before it: %v %v", tokenKinds(t, out), err)
	}
}

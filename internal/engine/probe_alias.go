// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"reflect"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// bareSelectItem says whether q is a SELECT of one item and nothing else: no source, no clause, no set operation.
func bareSelectItem(q *tds.Query) bool {
	return len(q.Select) == 1 && reflect.DeepEqual(q, &tds.Query{Select: q.Select})
}

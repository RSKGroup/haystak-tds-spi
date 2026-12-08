// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"github.com/RSKGroup/haystak-tds-spi/internal/collate"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// derivedLabels is for each column a derived table or a WITH name answered the COLLATE it carries, "" where none, nil where no column does.
func derivedLabels(sub *tds.Query, cols []catalog.Column) []string {
	carried := collate.Carried(sub)
	var out []string
	for i, c := range cols {
		if label := collate.ColumnOf(carried, c.Name); label != "" {
			if out == nil {
				out = make([]string, len(cols))
			}
			out[i] = label
		}
	}
	return out
}

// joinedLabels is the COLLATE each column of the left source and then of the right one carries, nl and nr the columns of each; nil where none carries one.
func joinedLabels(left []string, nl int, right []string, nr int) []string {
	if left == nil && right == nil {
		return nil
	}
	out := make([]string, nl+nr)
	copy(out, left)
	copy(out[nl:], right)
	return out
}

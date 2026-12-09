// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "github.com/RSKGroup/haystak-tds-spi/internal/exec"

// exec reads the expression of a computed column with this parser (ColumnNullable); it cannot import this package, which reads collations through it.
func init() { exec.ParseSelect = Parse }

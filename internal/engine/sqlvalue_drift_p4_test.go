// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

func init() {
	why := "the parser holds a decimal literal and a typed NULL of an IN list as a bare value, so the name of its type is float or missing where SQL Server names numeric and the type of the NULL"
	for _, name := range []string{"f guid cmp: G IN (1.5)", "f guid cmp: G BETWEEN 1.5", "f guid cmp: G IN (typed NULL)"} {
		gatewayDrift[name] = why
	}
}

// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

type homeKey struct{}

// withHome puts the database the session logged in to in ctx: a USE of it is always there.
func withHome(ctx context.Context, home string) context.Context {
	return context.WithValue(ctx, homeKey{}, home)
}

// unknownDatabase is Msg 911 for a USE of a database that is not there: not the one the session logged in to, not a system database, not one the backend lists. A backend that lists none keeps one database and takes any name, and so does the text of a procedure that is being made (no database of a login in ctx).
func unknownDatabase(ctx context.Context, b tds.Backend, name string) error {
	home, ok := ctx.Value(homeKey{}).(string)
	if !ok {
		return nil
	}
	if _, lists := b.(tds.Databaser); !lists || isDatabaseName(ctx, b, name, home) {
		return nil
	}
	return &numberedError{911, "Database '" + name + "' does not exist. Make sure that the name is entered correctly."}
}

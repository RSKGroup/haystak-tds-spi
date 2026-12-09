// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"sort"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigHelprole = procSig{name: "sp_helprole", params: []string{"@rolename"}}
	sigHelpuser = procSig{name: "sp_helpuser", params: []string{"@name_in_db"}}
)

func init() {
	procDispatch["sp_helprole"] = spHelprole
	procDispatch["sp_helpuser"] = spHelpuser
}

// spHelprole is sp_helprole: the roles of the database, or the one a name names (Msg 15409 for a name that is no role).
func spHelprole(ctx context.Context, _ tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigHelprole, args)
	if err != nil {
		return nil, true, err
	}
	name, null := a.text("@rolename")
	var data [][]any
	for _, r := range sysviews.HelpRoles(principalOf(ctx)) {
		if null || nameMatches(r.Name, name, false) {
			data = append(data, []any{r.Name, r.ID, boolNum(r.App)})
		}
	}
	if !null && len(data) == 0 {
		return nil, true, &procError{15409, 1, fmt.Sprintf("'%s' is not a role.", name)}
	}
	cols := []catalog.Column{sn("RoleName"), shapeCol("RoleId", types.Int32, false), shapeCol("IsAppRole", types.Int32, false)}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

func boolNum(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// spHelpuser is sp_helpuser: the users of the database with the role each holds, the one user a name names, or the members of the role a name names (Msg 15198 for a name that is none).
func spHelpuser(ctx context.Context, _ tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigHelpuser, args)
	if err != nil {
		return nil, true, err
	}
	name, null := a.text("@name_in_db")
	p := principalOf(ctx)
	if users := sysviews.HelpUsers(p, name, !null); len(users) > 0 {
		sort.SliceStable(users, func(i, j int) bool { return fold.Compare(users[i].User, users[j].User) < 0 })
		rs, err := helpUserRows(users)
		return rs, true, err
	}
	if !null {
		if members, ok := sysviews.HelpRoleMembers(p, name); ok {
			rs, err := helpRoleMemberRows(members)
			return rs, true, err
		}
		return nil, true, &procError{15198, 1, fmt.Sprintf("The name supplied (%s) is not a user, role, or aliased login.", name)}
	}
	rs, err := helpUserRows(nil)
	return rs, true, err
}

// bytesOf is the datalength of a text as SQL Server stores it, which is what the procedure reads the width of a column from.
func bytesOf(s string) int { return 2 * len(utf16.Encode([]rune(s))) }

// helpWidth is the width sp_helpuser gives a column of text: the longest value in bytes, def where none holds a value.
func helpWidth(rows []sysviews.HelpUserRow, def int, cell func(sysviews.HelpUserRow) any) int {
	w := 0
	for _, r := range rows {
		if s, ok := cell(r).(string); ok && bytesOf(s) > w {
			w = bytesOf(s)
		}
	}
	if w == 0 {
		return def
	}
	return w
}

func helpUserRows(users []sysviews.HelpUserRow) (tds.Rows, error) {
	wu := helpWidth(users, 8, func(r sysviews.HelpUserRow) any { return r.User })
	wr := helpWidth(users, 9, func(r sysviews.HelpUserRow) any { return r.Role })
	wl := helpWidth(users, 9, func(r sysviews.HelpUserRow) any { return r.Login })
	wd := helpWidth(users, 9, func(r sysviews.HelpUserRow) any { return r.DefDB })
	ws := helpWidth(users, 9, func(r sysviews.HelpUserRow) any { return r.DefSchema })
	cols := []catalog.Column{
		helpCol("UserName", wu, true), helpCol("RoleName", wr, true), helpCol("LoginName", wl, true), helpCol("DefDBName", wd, true), helpCol("DefSchemaName", ws, true),
		helpCol("UserID", 10, true), {Name: "SID", Type: types.Type{Kind: types.Bytes, MaxLen: 85, Nullable: true}},
	}
	var data [][]any
	for _, u := range users {
		data = append(data, []any{u.User, u.Role, u.Login, u.DefDB, u.DefSchema, fmt.Sprintf("%-10d", u.ID), u.SID})
	}
	return exec.Apply(cols, data, &tds.Query{})
}

// helpRoleMemberRows is the answer for a role: its name and id, and each member's name and id, the names cut at 25 characters as the procedure cuts them.
func helpRoleMemberRows(members []sysviews.HelpRoleMember) (tds.Rows, error) {
	cols := []catalog.Column{
		helpCol("Role_name", 25, true), shapeCol("Role_id", types.Int32, false), helpCol("Users_in_role", 25, true), shapeCol("Userid", types.Int32, false),
	}
	var data [][]any
	for _, m := range members {
		data = append(data, []any{cut(m.Role, 25), m.RoleID, cut(m.User, 25), m.UserID})
	}
	return exec.Apply(cols, data, &tds.Query{})
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

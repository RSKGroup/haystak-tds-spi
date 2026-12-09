// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"sort"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// PrincipalID is DATABASE_PRINCIPAL_ID: the id of the database principal a name names, the caller's for the empty name (and for a call with no name); ok is false where SQL Server answers NULL (a name that is none, which does not count the blanks that follow it).
func PrincipalID(p tds.Principal, name string) (int64, bool) {
	if name == "" {
		return userPrincipalID(p), true
	}
	name = strings.TrimRight(name, " ")
	for _, d := range databasePrincipals(p) {
		if strings.EqualFold(d.name, name) {
			return d.id, true
		}
	}
	return 0, false
}

// HelpRole is a role as sp_helprole lists it: its name, id and whether it is an application role (the gateway holds none).
type HelpRole struct {
	Name string
	ID   int64
	App  bool
}

// HelpRoles are the roles of the database, ordered by principal id as SQL Server lists them.
func HelpRoles(p tds.Principal) []HelpRole {
	var out []HelpRole
	for _, d := range databasePrincipals(p) {
		if d.role {
			out = append(out, HelpRole{Name: d.name, ID: d.id})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// HelpUserRow is a line of sp_helpuser for a user and one role that holds it ("public" where it holds none).
type HelpUserRow struct {
	User, Role string
	Login      any // the login the user's sid belongs to, NULL where none
	DefDB      any
	DefSchema  any
	ID         int64
	SID        any // varbinary, NULL where the user has none
}

// HelpUsers are the lines of sp_helpuser for the users of the database (every principal that is not a role), or for the one user a name names; ordered by user id and then role id.
func HelpUsers(p tds.Principal, name string, named bool) []HelpUserRow {
	roles := map[int64]string{}
	for _, d := range databasePrincipals(p) {
		if d.role {
			roles[d.id] = d.name
		}
	}
	var out []HelpUserRow
	for _, d := range databasePrincipals(p) {
		if d.role || named && !strings.EqualFold(d.name, strings.TrimRight(name, " ")) {
			continue
		}
		row := HelpUserRow{User: d.name, ID: d.id}
		if d.sid != nil {
			row.SID = d.sid
		}
		if d.schema != nil {
			row.DefSchema = d.schema
		}
		switch {
		case d.id == 1:
			row.Login, row.DefDB = "sa", "master"
		case d.instance:
			row.Login, row.DefDB = d.name, "master"
		}
		var held []int64
		for _, m := range roleMembers(p) {
			if m[1] == d.id {
				held = append(held, m[0])
			}
		}
		if len(held) == 0 {
			out = append(out, withRole(row, "public"))
		}
		for _, id := range held {
			out = append(out, withRole(row, roles[id]))
		}
	}
	return out
}

func withRole(r HelpUserRow, role string) HelpUserRow {
	r.Role = role
	return r
}

// HelpRoleMember is a user that holds a role, as sp_helpuser lists the members of a role it is given.
type HelpRoleMember struct {
	Role   string
	RoleID int64
	User   string
	UserID int64
}

// HelpRoleMembers are the members of the role a name names, ordered by user id; ok is false where the name is no role.
func HelpRoleMembers(p tds.Principal, name string) (members []HelpRoleMember, ok bool) {
	var role principal
	for _, d := range databasePrincipals(p) {
		if d.role && strings.EqualFold(d.name, strings.TrimRight(name, " ")) {
			role, ok = d, true
			break
		}
	}
	if !ok {
		return nil, false
	}
	names := map[int64]string{}
	for _, d := range databasePrincipals(p) {
		names[d.id] = d.name
	}
	for _, m := range roleMembers(p) {
		if m[0] == role.id {
			members = append(members, HelpRoleMember{Role: role.name, RoleID: role.id, User: names[m[1]], UserID: m[1]})
		}
	}
	sort.SliceStable(members, func(i, j int) bool { return members[i].UserID < members[j].UserID })
	return members, true
}

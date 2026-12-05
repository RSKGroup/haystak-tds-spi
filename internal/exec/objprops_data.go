// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

// staticObjectProps is what OBJECTPROPERTY answers for every object of a kind in SQL Server 2022; a property a kind leaves out is NULL for it.
var staticObjectProps = map[string]map[string]int64{
	"U": {
		"hasaftertrigger": 0, "hasinserttrigger": 0, "isansinullson": 1, "ischeckcnst": 0, "isconstraint": 0, "isdefault": 0, "isdefaultcnst": 0,
		"isexecuted": 0, "isforeignkey": 0, "isinlinefunction": 0, "ismsshipped": 0, "isprimarykey": 0, "isprocedure": 0, "isqueue": 0,
		"isquotedidenton": 1, "isrule": 0, "isscalarfunction": 0, "issystemtable": 0, "istable": 1, "istablefunction": 0, "istrigger": 0,
		"isuniquecnst": 0, "isusertable": 1, "isview": 0, "ownerid": 1, "tablefulltextcatalogid": 0, "tablehasactivefulltextindex": 0,
		"tablehasvardecimalstorageformat": 0, "tableisfake": 0, "tableispinned": 0, "tabletemporaltype": 0, "tabletextinrowlimit": 0,
	},
	"V": {
		"execisansinullson": 1, "execisdeletetrigger": 0, "execisinserttrigger": 0, "execisquotedidenton": 1, "execisstartup": 0,
		"execistriggerdisabled": 0, "execisupdatetrigger": 0, "execiswithnativecompilation": 0, "hasaftertrigger": 0, "hasinserttrigger": 0,
		"isansinullson": 1, "ischeckcnst": 0, "isconstraint": 0, "isdefault": 0, "isdefaultcnst": 0, "isdeterministic": 0, "isencrypted": 0,
		"isexecuted": 1, "isforeignkey": 0, "isindexable": 0, "isindexed": 0, "isinlinefunction": 0, "ismsshipped": 0, "isprecise": 0, "isprimarykey": 0,
		"isprocedure": 0, "isqueue": 0, "isquotedidenton": 1, "isrule": 0, "isscalarfunction": 0, "isschemabound": 0, "issystemtable": 0,
		"issystemverified": 0, "istable": 0, "istablefunction": 0, "istrigger": 0, "isuniquecnst": 0, "isusertable": 0, "isview": 1, "ownerid": 1,
	},
	"P": {
		"execisansinullson": 1, "execisdeletetrigger": 0, "execisinserttrigger": 0, "execisquotedidenton": 1, "execisstartup": 0,
		"execistriggerdisabled": 0, "execisupdatetrigger": 0, "execiswithnativecompilation": 0, "isansinullson": 1, "ischeckcnst": 0, "isconstraint": 0,
		"isdefault": 0, "isdefaultcnst": 0, "isencrypted": 0, "isexecuted": 1, "isforeignkey": 0, "isinlinefunction": 0, "ismsshipped": 0,
		"isprimarykey": 0, "isprocedure": 1, "isqueue": 0, "isquotedidenton": 1, "isrule": 0, "isscalarfunction": 0, "isschemabound": 0,
		"issystemtable": 0, "istable": 0, "istablefunction": 0, "istrigger": 0, "isuniquecnst": 0, "isusertable": 0, "isview": 0, "ownerid": 1,
	},
	"FN": {
		"execisansinullson": 1, "execisdeletetrigger": 0, "execisinserttrigger": 0, "execisquotedidenton": 1, "execisstartup": 0,
		"execistriggerdisabled": 0, "execisupdatetrigger": 0, "execiswithnativecompilation": 0, "isansinullson": 1, "ischeckcnst": 0, "isconstraint": 0,
		"isdefault": 0, "isdefaultcnst": 0, "isdeterministic": 0, "isencrypted": 0, "isexecuted": 1, "isforeignkey": 0, "isinlinefunction": 0,
		"ismsshipped": 0, "isprecise": 0, "isprimarykey": 0, "isprocedure": 0, "isqueue": 0, "isquotedidenton": 1, "isrule": 0, "isscalarfunction": 1,
		"isschemabound": 0, "issystemtable": 0, "issystemverified": 0, "istable": 0, "istablefunction": 0, "istrigger": 0, "isuniquecnst": 0,
		"isusertable": 0, "isview": 0, "ownerid": 1,
	},
	"PK": {
		"cnstiscolumn": 0, "cnstisdisabled": 0, "cnstisnotrepl": 0, "cnstisnottrusted": 0, "ischeckcnst": 0, "isconstraint": 1, "isdefault": 0,
		"isdefaultcnst": 0, "isexecuted": 0, "isforeignkey": 0, "isinlinefunction": 0, "ismsshipped": 0, "isprimarykey": 1, "isprocedure": 0, "isqueue": 0,
		"isrule": 0, "isscalarfunction": 0, "issystemtable": 0, "istable": 0, "istablefunction": 0, "istrigger": 0, "isuniquecnst": 0, "isusertable": 0,
		"isview": 0, "ownerid": 1,
	},
	"UQ": {
		"cnstiscolumn": 0, "cnstisdisabled": 0, "cnstisnotrepl": 0, "cnstisnottrusted": 0, "ischeckcnst": 0, "isconstraint": 1, "isdefault": 0,
		"isdefaultcnst": 0, "isexecuted": 0, "isforeignkey": 0, "isinlinefunction": 0, "ismsshipped": 0, "isprimarykey": 0, "isprocedure": 0, "isqueue": 0,
		"isrule": 0, "isscalarfunction": 0, "issystemtable": 0, "istable": 0, "istablefunction": 0, "istrigger": 0, "isuniquecnst": 1, "isusertable": 0,
		"isview": 0, "ownerid": 1,
	},
	"F": {
		"cnstisclustkey": 0, "cnstisdisabled": 0, "cnstisnonclustkey": 0, "cnstisnotrepl": 0, "cnstisnottrusted": 0, "ischeckcnst": 0, "isconstraint": 1,
		"isdefault": 0, "isdefaultcnst": 0, "isexecuted": 0, "isforeignkey": 1, "isinlinefunction": 0, "ismsshipped": 0, "isprimarykey": 0,
		"isprocedure": 0, "isqueue": 0, "isrule": 0, "isscalarfunction": 0, "issystemtable": 0, "istable": 0, "istablefunction": 0, "istrigger": 0,
		"isuniquecnst": 0, "isusertable": 0, "isview": 0, "ownerid": 1,
	},
	"C": {
		"cnstisclustkey": 0, "cnstisdisabled": 0, "cnstisnonclustkey": 0, "cnstisnotrepl": 0, "cnstisnottrusted": 0, "ischeckcnst": 1, "isconstraint": 1,
		"isdefault": 0, "isdefaultcnst": 0, "isencrypted": 0, "isexecuted": 0, "isforeignkey": 0, "isinlinefunction": 0, "ismsshipped": 0,
		"isprimarykey": 0, "isprocedure": 0, "isqueue": 0, "isquotedidenton": 0, "isrule": 0, "isscalarfunction": 0, "issystemtable": 0, "istable": 0,
		"istablefunction": 0, "istrigger": 0, "isuniquecnst": 0, "isusertable": 0, "isview": 0, "ownerid": 1,
	},
	"D": {
		"cnstisclustkey": 0, "cnstiscolumn": 1, "cnstisdisabled": 0, "cnstisnonclustkey": 0, "cnstisnotrepl": 0, "cnstisnottrusted": 0, "ischeckcnst": 0,
		"isconstraint": 1, "isdefault": 0, "isdefaultcnst": 1, "isencrypted": 0, "isexecuted": 0, "isforeignkey": 0, "isinlinefunction": 0,
		"ismsshipped": 0, "isprimarykey": 0, "isprocedure": 0, "isqueue": 0, "isquotedidenton": 0, "isrule": 0, "isscalarfunction": 0, "issystemtable": 0,
		"istable": 0, "istablefunction": 0, "istrigger": 0, "isuniquecnst": 0, "isusertable": 0, "isview": 0, "ownerid": 1,
	},
	"TR": {"istrigger": 1},
}

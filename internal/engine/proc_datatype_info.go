// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigDatatypeInfo    = procSig{name: "sp_datatype_info", params: []string{"@data_type", "@ODBCVer"}}
	sigDatatypeInfo100 = procSig{name: "sp_datatype_info_100", params: sigDatatypeInfo.params}
)

func spDatatypeInfo(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return datatypeInfoProc(args, sigDatatypeInfo)
}

// spDatatypeInfo100 is sp_datatype_info_100: the types as the newer drivers read them, with the date and time types as the ODBC date and time structs.
func spDatatypeInfo100(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return datatypeInfoProc(args, sigDatatypeInfo100)
}

// datatypeInfoColumns are the columns SQL Server declares for the types a driver can use; DATA_TYPE and SQL_DATA_TYPE may be NULL in sp_datatype_info and are not in sp_datatype_info_100.
func datatypeInfoColumns(v100 bool) []catalog.Column {
	nv := func(name string) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 128, Nullable: true}}
	}
	vc := func(name string) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 32, Nullable: true}}
	}
	return []catalog.Column{
		nv("TYPE_NAME"), shapeCol("DATA_TYPE", types.Int16, !v100), shapeCol("PRECISION", types.Int32, true),
		vc("LITERAL_PREFIX"), vc("LITERAL_SUFFIX"), vc("CREATE_PARAMS"),
		shapeCol("NULLABLE", types.Int16, true), shapeCol("CASE_SENSITIVE", types.Int16, true), shapeCol("SEARCHABLE", types.Int16, false),
		shapeCol("UNSIGNED_ATTRIBUTE", types.Int16, true), shapeCol("MONEY", types.Int16, false), shapeCol("AUTO_INCREMENT", types.Int16, true),
		nv("LOCAL_TYPE_NAME"), shapeCol("MINIMUM_SCALE", types.Int16, true), shapeCol("MAXIMUM_SCALE", types.Int16, true),
		shapeCol("SQL_DATA_TYPE", types.Int16, !v100), shapeCol("SQL_DATETIME_SUB", types.Int16, true), shapeCol("NUM_PREC_RADIX", types.Int32, true),
		shapeCol("INTERVAL_PRECISION", types.Int16, true), shapeCol("USERTYPE", types.Int16, true),
	}
}

// datatypeInfoRows are the rows of each of the four lists, as typed values: the columns 0, 3, 4, 5 and 12 are text and the others numbers.
var datatypeInfoRows = sync.OnceValue(func() map[[2]bool][][]any {
	read := func(text string) [][]any {
		var rows [][]any
		for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
			cells := strings.Split(line, "|")
			row := make([]any, len(cells))
			for i, c := range cells {
				switch {
				case c == "NULL":
				case i == 0 || i == 3 || i == 4 || i == 5 || i == 12:
					row[i] = c
				default:
					n, _ := strconv.ParseInt(c, 10, 64)
					row[i] = n
				}
			}
			rows = append(rows, row)
		}
		return rows
	}
	return map[[2]bool][][]any{
		{false, false}: read(datatypeInfoV2), {false, true}: read(datatypeInfoV3),
		{true, false}: read(datatypeInfo100V2), {true, true}: read(datatypeInfo100V3),
	}
})

// datatypeInfoProc is the SQLGetTypeInfo backing proc: the types of the list for the driver version, or the ones whose ODBC code is @data_type (0, the default, is all of them, NULL is none).
func datatypeInfoProc(args []procArg, sig procSig) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sig, args)
	if err != nil {
		return nil, true, err
	}
	code, codeNull, err := a.convertInt("@data_type", 0, "int", math.MinInt32, math.MaxInt32)
	if err != nil {
		return nil, true, err
	}
	ver, verNull, err := a.convertInt("@ODBCVer", 2, "tinyint", 0, 255)
	if err != nil {
		return nil, true, err
	}
	v100 := sig.name == sigDatatypeInfo100.name
	var data [][]any
	if !codeNull {
		for _, r := range datatypeInfoRows()[[2]bool{v100, !verNull && ver >= 3}] {
			if code == 0 || r[1] == code {
				data = append(data, r)
			}
		}
	}
	rs, err := exec.Apply(datatypeInfoColumns(v100), data, &tds.Query{})
	return rs, true, err
}

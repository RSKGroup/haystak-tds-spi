// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// An error of a catalog procedure goes out under the number and the state SQL Server 2022 raised it with.
func TestTheOdbcProcedureErrorsCarrySqlServersState(t *testing.T) {
	b := newOdbcBackend(t)
	ctx := engine.WithDatabase(context.Background(), "testdb")
	for _, c := range []struct {
		sql    string
		number int
		state  uint8
	}{
		{`EXEC sp_tables @fUsePattern = N'x', @table_name = N'tc'`, 8114, 5},
		{`EXEC sp_tables @table_name = N'tc', @nosuch = 1`, 8145, 1},
		{`EXEC sp_tables @table_name = N'tc', @table_name = N'tc'`, 8143, 1},
		{`EXEC sp_tables @table_name = N'tc', @table_qualifier = N'master'`, 15250, 1},
		{`EXEC sp_tables @table_name = N'tc', N'dbo'`, 119, 1},
		{`EXEC sp_columns`, 201, 4},
		{`EXEC sp_columns N'tc', N'dbo', N'testdb', N'%', 3, 1`, 8144, 2},
		{`EXEC sp_columns @table_name = N'tc', @ODBCVer = N'x'`, 8114, 5},
		{`EXEC sp_fkeys`, 15252, 1},
		{`EXEC sp_statistics @table_name = N'sa', @accuracy = N'X'`, 15251, 1},
		{`EXEC sp_special_columns @table_name = N'tp', @table_qualifier = N'master'`, 15250, 1},
		{`EXEC sp_special_columns @table_name = N'tp', @col_type = N'X'`, 15251, 1},
		{`EXEC sp_special_columns @table_name = N'tp', @ODBCVer = N'x'`, 8114, 5},
		{`EXEC sp_special_columns`, 201, 4},
		{`EXEC sp_special_columns N'tp', N'dbo', N'testdb', N'R', N'T', N'U', 2, 1`, 8144, 2},
		{`EXEC sp_table_privileges`, 201, 4},
		{`EXEC sp_table_privileges @table_name = N'tp', @fUsePattern = N'x'`, 8114, 5},
		{`EXEC sp_column_privileges @table_name = N'tp', @table_qualifier = N'master'`, 15250, 1},
		{`EXEC sp_column_privileges`, 201, 4},
		{`EXEC sp_stored_procedures @sp_name = N'pq', @fUsePattern = N'x'`, 8114, 5},
		{`EXEC sp_stored_procedures @sp_name = N'pq', @sp_qualifier = N'master'`, 15250, 1},
		{`EXEC sp_stored_procedures @sp_name = N'pq', @nosuch = 1`, 8145, 1},
		{`EXEC sp_sproc_columns @procedure_name = N'pq;x'`, 245, 1},
		{`EXEC sp_sproc_columns @procedure_name = N'pq', @ODBCVer = N'x'`, 8114, 5},
		{`EXEC sp_sproc_columns @procedure_name = N'pq', @procedure_qualifier = N'master'`, 15250, 1},
		{`EXEC sp_databases @x = 1`, 8146, 2},
		{`EXEC sp_databases 1`, 8146, 2},
	} {
		_, err := engine.Query(ctx, b, c.sql)
		if err == nil {
			t.Errorf("%s: no error", c.sql)
			continue
		}
		var num interface{ SQLNumber() int }
		var st interface{ SQLState() uint8 }
		if !errors.As(err, &num) || !errors.As(err, &st) || num.SQLNumber() != c.number || st.SQLState() != c.state {
			t.Errorf("%s: got %v, want number %d state %d", c.sql, err, c.number, c.state)
		}
	}
}

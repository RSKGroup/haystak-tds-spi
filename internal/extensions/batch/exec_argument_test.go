// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "testing"

// The name of an argument of an EXEC is no variable to read, so a call that passes a variable on under its own name (EXEC sp_executesql N'..', N'@Name int', @Name=@Name, which is how ADO.NET's GetSchema calls the database) keeps the name and gets the value.
func TestTheNameOfAnExecArgumentIsNotReadAsAVariable(t *testing.T) {
	vars := map[string]string{"name": "NULL", "v": "5"}
	for _, k := range []struct{ name, in, want string }{
		{"after a comma", "EXEC sp_executesql N'select @Name', N'@Name int', @Name=@Name", "EXEC sp_executesql N'select @Name', N'@Name int', @Name=NULL"},
		{"with spaces around the equals sign", "EXEC sp_executesql N'select @Name', N'@Name int', @Name = @Name", "EXEC sp_executesql N'select @Name', N'@Name int', @Name = NULL"},
		{"another variable on the right", "EXEC sp_executesql N'select @Name', N'@Name int', @Name=@v", "EXEC sp_executesql N'select @Name', N'@Name int', @Name=5"},
		{"a newline before the comma", "EXEC p @a = 1\n,\n@Name = @Name", "EXEC p @a = 1\n,\n@Name = NULL"},
		{"the first argument", "EXEC p @Name = @Name", "EXEC p @Name = NULL"},
		{"the first argument of a dotted name", "EXEC dbo.p @Name=@v", "EXEC dbo.p @Name=5"},
		{"the first argument of a bracketed name", "execute [dbo].[p] @Name = @v", "execute [dbo].[p] @Name = 5"},
		{"the first argument in lower case", "exec p @name=@name", "exec p @name=NULL"},
		{"in a branch", "IF 1 = 1 EXEC p N'x', @Name=@Name ELSE EXEC p N'y', @Name=@Name", "IF 1 = 1 EXEC p N'x', @Name=NULL ELSE EXEC p N'y', @Name=NULL"},
		{"a variable that is read", "SELECT @Name", "SELECT NULL"},
		{"a variable compared", "SELECT 1 WHERE a = @Name OR @Name = a", "SELECT 1 WHERE a = NULL OR NULL = a"},
		{"a variable compared after a comma-free word", "SELECT 1 WHERE b AND @Name = a", "SELECT 1 WHERE b AND NULL = a"},
		{"a variable compared with something other than the equals sign", "SELECT 1 WHERE a, @Name >= 1", "SELECT 1 WHERE a, NULL >= 1"},
		{"a variable in the list of a call", "SELECT ISNULL(a, @Name)", "SELECT ISNULL(a, NULL)"},
		{"a variable after a word that only ends in exec", "SELECT 1 FROM t_exec @Name = 1", "SELECT 1 FROM t_exec NULL = 1"},
	} {
		if got := Substitute(k.in, vars); got != k.want {
			t.Errorf("%s: %s\n got %s\nwant %s", k.name, k.in, got, k.want)
		}
	}
}

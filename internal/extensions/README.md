# SQL Server surface -- command-level checklist

What it takes to "be SQL Server," one command per line, grouped by SQL Server's own categories.
`Y` = implemented (verified against the code), `-` = not yet. This is a checklist, not a design doc --
the design lives in [ARCHITECTURE.md](../../ARCHITECTURE.md) and [CONTRIBUTING.md](../../CONTRIBUTING.md).

---

## Functions

### Aggregate

| Element | File | Status |
| --- | --- | --- |
| `COUNT` | `internal/exec/aggregate.go` | Y |
| `SUM` | `internal/exec/aggregate.go` | Y |
| `MIN` | `internal/exec/aggregate.go` | Y |
| `MAX` | `internal/exec/aggregate.go` | Y |
| `AVG` | `internal/exec/aggregate.go` | Y |
| `COUNT_BIG` | `internal/exec/aggregate.go` | Y |
| `STDEV` | `internal/exec/aggregate.go` | Y |
| `STDEVP` | `internal/exec/aggregate.go` | Y |
| `VAR` | `internal/exec/aggregate.go` | Y |
| `VARP` | `internal/exec/aggregate.go` | Y |
| `GROUPING` | `internal/exec/aggregate.go` | Y |
| `GROUPING_ID` | `internal/exec/aggregate.go` | Y |
| `CHECKSUM_AGG` | `internal/exec/aggregate.go` | Y |
| `STRING_AGG` | `internal/exec/aggregate.go` | Y |
| `APPROX_COUNT_DISTINCT` | `internal/exec/aggregate.go` | Y |

### String

| Element | File | Status |
| --- | --- | --- |
| `LEN` | `internal/extensions/functions/string.go` | Y |
| `DATALEN` | `internal/extensions/functions/string.go` | Y |
| `DATALENGTH` | `internal/extensions/functions/string.go` | Y |
| `UPPER` | `internal/extensions/functions/string.go` | Y |
| `LOWER` | `internal/extensions/functions/string.go` | Y |
| `LTRIM` | `internal/extensions/functions/string.go` | Y |
| `RTRIM` | `internal/extensions/functions/string.go` | Y |
| `TRIM` | `internal/extensions/functions/string.go` | Y |
| `SUBSTRING` | `internal/extensions/functions/string.go` | Y |
| `REPLACE` | `internal/extensions/functions/string.go` | Y |
| `CONCAT` | `internal/extensions/functions/string.go` | Y |
| `QUOTENAME` | `internal/extensions/functions/string.go` | Y |
| `CHARINDEX` | `internal/extensions/functions/string.go` | Y |
| `PATINDEX` | `internal/extensions/functions/string.go` | Y |
| `STUFF` | `internal/extensions/functions/string.go` | Y |
| `LEFT` | `internal/extensions/functions/string.go` | Y |
| `RIGHT` | `internal/extensions/functions/string.go` | Y |
| `REPLICATE` | `internal/extensions/functions/string.go` | Y |
| `SPACE` | `internal/extensions/functions/string.go` | Y |
| `REVERSE` | `internal/extensions/functions/string.go` | Y |
| `CONCAT_WS` | `internal/extensions/functions/string.go` | Y |
| `STRING_ESCAPE` | `internal/extensions/functions/string.go` | Y |
| `STRING_SPLIT` | `internal/exec/tablefunc.go` | Y |
| `TRANSLATE` | `internal/extensions/functions/string.go` | Y |
| `FORMATMESSAGE` | `internal/extensions/functions/string.go` | Y |
| `UNICODE` | `internal/extensions/functions/string.go` | Y |
| `NCHAR` | `internal/extensions/functions/string.go` | Y |
| `CHAR` | `internal/extensions/functions/string.go` | Y |
| `ASCII` | `internal/extensions/functions/string.go` | Y |
| `SOUNDEX` | `internal/extensions/functions/string.go` | Y |
| `DIFFERENCE` | `internal/extensions/functions/string.go` | Y |
| `STR` | `internal/extensions/functions/string.go` | Y |

### Date & time

| Element | File | Status |
| --- | --- | --- |
| `GETDATE` | `internal/extensions/functions/datetime.go` | Y |
| `GETUTCDATE` | `internal/extensions/functions/datetime.go` | Y |
| `SYSDATETIME` | `internal/extensions/functions/datetime.go` | Y |
| `SYSUTCDATETIME` | `internal/extensions/functions/datetime.go` | Y |
| `YEAR` | `internal/extensions/functions/datetime.go` | Y |
| `MONTH` | `internal/extensions/functions/datetime.go` | Y |
| `DAY` | `internal/extensions/functions/datetime.go` | Y |
| `SYSDATETIMEOFFSET` | `internal/extensions/functions/datetime.go` | Y |
| `CURRENT_TIMESTAMP` | `internal/extensions/functions/datetime.go` | Y |
| `DATEADD` | `internal/extensions/functions/datetime.go` | Y |
| `DATEDIFF` | `internal/extensions/functions/datetime.go` | Y |
| `DATEDIFF_BIG` | `internal/extensions/functions/datetime.go` | Y |
| `DATEPART` | `internal/extensions/functions/datetime.go` | Y |
| `DATENAME` | `internal/extensions/functions/datetime.go` | Y |
| `DATEFROMPARTS` | `internal/extensions/functions/dateparts_build.go` | Y |
| `DATETIMEFROMPARTS` | `internal/extensions/functions/dateparts_build.go` | Y |
| `DATETIME2FROMPARTS` | `internal/extensions/functions/dateparts_build.go` | Y |
| `SMALLDATETIMEFROMPARTS` | `internal/extensions/functions/dateparts_build.go` | Y |
| `DATETIMEOFFSETFROMPARTS` | `internal/extensions/functions/dateparts_build.go` | Y |
| `TIMEFROMPARTS` | `internal/extensions/functions/dateparts_build.go` | Y |
| `EOMONTH` | `internal/extensions/functions/datetime.go` | Y |
| `SWITCHOFFSET` | `internal/extensions/functions/datetime.go` | Y |
| `TODATETIMEOFFSET` | `internal/extensions/functions/datetime.go` | Y |
| `ISDATE` | `internal/extensions/functions/datetime.go` | Y |
| `DATETRUNC` | `internal/extensions/functions/datetime.go` | Y |

### Mathematical

| Element | File | Status |
| --- | --- | --- |
| `ABS` | `internal/extensions/functions/math.go` | Y |
| `CEILING` | `internal/extensions/functions/math.go` | Y |
| `FLOOR` | `internal/extensions/functions/math.go` | Y |
| `ROUND` | `internal/extensions/functions/math.go` | Y |
| `POWER` | `internal/extensions/functions/math.go` | Y |
| `SQRT` | `internal/extensions/functions/math.go` | Y |
| `SQUARE` | `internal/extensions/functions/math.go` | Y |
| `EXP` | `internal/extensions/functions/math.go` | Y |
| `LOG` | `internal/extensions/functions/math.go` | Y |
| `LOG10` | `internal/extensions/functions/math.go` | Y |
| `SIN` | `internal/extensions/functions/math.go` | Y |
| `COS` | `internal/extensions/functions/math.go` | Y |
| `TAN` | `internal/extensions/functions/math.go` | Y |
| `COT` | `internal/extensions/functions/math.go` | Y |
| `ASIN` | `internal/extensions/functions/math.go` | Y |
| `ACOS` | `internal/extensions/functions/math.go` | Y |
| `ATAN` | `internal/extensions/functions/math.go` | Y |
| `ATN2` | `internal/extensions/functions/math.go` | Y |
| `PI` | `internal/extensions/functions/math.go` | Y |
| `RAND` | `internal/extensions/functions/math.go` | Y |
| `SIGN` | `internal/extensions/functions/math.go` | Y |
| `DEGREES` | `internal/extensions/functions/math.go` | Y |
| `RADIANS` | `internal/extensions/functions/math.go` | Y |

### Conversion

| Element | File | Status |
| --- | --- | --- |
| `CAST` | `internal/tsql/parser.go` | Y |
| `CONVERT` | `internal/tsql/parser.go` | Y |
| `TRY_CAST` | `internal/tsql/parser.go` | Y |
| `TRY_CONVERT` | `internal/tsql/parser.go` | Y |
| `PARSE` | `internal/tsql/parser.go` | Y |
| `TRY_PARSE` | `internal/tsql/parser.go` | Y |
| `FORMAT` | `internal/extensions/functions/format.go` | Y |

### Logical

| Element | File | Status |
| --- | --- | --- |
| `ISNULL` | `internal/extensions/functions/logical.go` | Y |
| `COALESCE` | `internal/extensions/functions/logical.go` | Y |
| `NULLIF` | `internal/extensions/functions/logical.go` | Y |
| `CASE` | `internal/exec/value.go` | Y |
| `IIF` | `internal/tsql/parser.go` | Y |
| `CHOOSE` | `internal/extensions/functions/logical.go` | Y |

### Metadata

| Element | File | Status |
| --- | --- | --- |
| `DB_ID` | `internal/extensions/functions/metadata.go` | Y |
| `DB_NAME` | `internal/exec/value.go` | Y |
| `OBJECT_ID` | `internal/extensions/functions/metadata.go` | Y |
| `OBJECT_NAME` | `internal/exec/value.go` | Y |
| `OBJECT_SCHEMA_NAME` | `internal/extensions/functions/metadata.go` | Y |
| `SCHEMA_ID` | `internal/extensions/functions/metadata.go` | Y |
| `SCHEMA_NAME` | `internal/extensions/functions/metadata.go` | Y |
| `TYPE_NAME` | `internal/extensions/functions/metadata.go` | Y |
| `HAS_DBACCESS` | `internal/extensions/functions/metadata.go` | Y |
| `COL_NAME` | `internal/exec/value.go` | Y |
| `COL_LENGTH` | `internal/exec/value.go` | Y |
| `TYPE_ID` | `internal/extensions/functions/metadata.go` | Y |
| `OBJECT_DEFINITION` | `internal/exec/value.go` | Y |
| `OBJECTPROPERTY` | `internal/exec/objprops.go` | Y |
| `OBJECTPROPERTYEX` | `internal/exec/objprops.go` | Y |
| `COLUMNPROPERTY` | `internal/exec/value.go` | Y |
| `INDEXPROPERTY` | `internal/exec/value.go` | Y |
| `INDEXKEY_PROPERTY` | `internal/exec/value.go` | Y |
| `STATS_DATE` | `internal/extensions/functions/metadata.go` | Y |

### Configuration (`@@`)

| Element | File | Status |
| --- | --- | --- |
| `@@VERSION` | `internal/extensions/functions/configuration.go` | Y |
| `@@SERVERNAME` | `internal/extensions/functions/configuration.go` | Y |
| `@@SPID` | `internal/extensions/functions/configuration.go` | Y |
| `@@LANGUAGE` | `internal/extensions/functions/configuration.go` | Y |
| `@@ROWCOUNT` | `internal/extensions/functions/configuration.go` | Y |
| `@@ERROR` | `internal/extensions/functions/configuration.go` | Y |
| `@@TRANCOUNT` | `internal/extensions/functions/configuration.go` | Y |
| `@@FETCH_STATUS` | `internal/extensions/functions/configuration.go` | Y |
| `@@IDENTITY` | `internal/extensions/functions/configuration.go` | Y |
| `@@SERVICENAME` | `internal/extensions/functions/configuration.go` | Y |
| `@@NESTLEVEL` | `internal/extensions/functions/configuration.go` | Y |
| `@@MAX_PRECISION` | `internal/extensions/functions/configuration.go` | Y |
| `@@OPTIONS` | `internal/extensions/functions/configuration.go` | Y |
| `@@DATEFIRST` | `internal/extensions/functions/configuration.go` | Y |
| `@@LOCK_TIMEOUT` | `internal/extensions/functions/configuration.go` | Y |
| `@@CURSOR_ROWS` | `internal/extensions/functions/configuration.go` | Y |
| `@@PROCID` | `internal/extensions/functions/configuration.go` | Y |

### Security

| Element | File | Status |
| --- | --- | --- |
| `SYSTEM_USER` | `internal/extensions/functions/security.go` | Y |
| `CURRENT_USER` | `internal/extensions/functions/security.go` | Y |
| `SESSION_USER` | `internal/extensions/functions/security.go` | Y |
| `USER` | `internal/extensions/functions/security.go` | Y |
| `USER_NAME` | `internal/extensions/functions/security.go` | Y |
| `SUSER_NAME` | `internal/extensions/functions/security.go` | Y |
| `SUSER_SNAME` | `internal/extensions/functions/security.go` | Y |
| `HOST_NAME` | `internal/extensions/functions/security.go` | Y |
| `APP_NAME` | `internal/extensions/functions/security.go` | Y |
| `ORIGINAL_DB_NAME` | `internal/engine/engine.go` | Y |
| `USER_ID` | `internal/extensions/functions/security.go` | Y |
| `SUSER_ID` | `internal/extensions/functions/security.go` | Y |
| `IS_MEMBER` | `internal/extensions/functions/security.go` | Y |
| `IS_SRVROLEMEMBER` | `internal/extensions/functions/security.go` | Y |
| `IS_ROLEMEMBER` | `internal/extensions/functions/security.go` | Y |
| `PERMISSIONS` |  | - |
| `HAS_PERMS_BY_NAME` | `internal/extensions/functions/security.go` | Y |
| `ORIGINAL_LOGIN` | `internal/extensions/functions/security.go` | Y |
| `CONTEXT_INFO` | `internal/extensions/functions/security.go` | Y |
| `SESSION_CONTEXT` | `internal/extensions/functions/security.go` | Y |

### System / server

| Element | File | Status |
| --- | --- | --- |
| `SERVERPROPERTY` | `internal/extensions/functions/system.go` | Y |
| `ASSEMBLYPROPERTY` | `internal/extensions/functions/system.go` | Y |
| `DATABASEPROPERTYEX` | `internal/extensions/functions/system.go` | Y |
| `CONNECTIONPROPERTY` | `internal/extensions/functions/system.go` | Y |
| `NEWID` | `internal/extensions/functions/system.go` | Y |
| `NEWSEQUENTIALID` | `internal/extensions/functions/system.go` | Y |
| `SCOPE_IDENTITY` | `internal/extensions/functions/system.go` | Y |
| `IDENT_CURRENT` | `internal/extensions/functions/system.go` | Y |
| `XACT_STATE` | `internal/extensions/functions/system.go` | Y |
| `ERROR_MESSAGE` | `internal/extensions/functions/system.go` | Y |
| `ERROR_NUMBER` | `internal/extensions/functions/system.go` | Y |
| `ERROR_SEVERITY` | `internal/extensions/functions/system.go` | Y |
| `ERROR_STATE` | `internal/extensions/functions/system.go` | Y |
| `ERROR_LINE` | `internal/extensions/functions/system.go` | Y |
| `ERROR_PROCEDURE` | `internal/extensions/functions/system.go` | Y |

### Ranking & window

| Element | File | Status |
| --- | --- | --- |
| `ROW_NUMBER` | `internal/exec/window.go` | Y |
| `RANK` | `internal/exec/window.go` | Y |
| `DENSE_RANK` | `internal/exec/window.go` | Y |
| `NTILE` | `internal/exec/window.go` | Y |
| `LAG` | `internal/exec/window.go` | Y |
| `LEAD` | `internal/exec/window.go` | Y |
| `FIRST_VALUE` | `internal/exec/window.go` | Y |
| `LAST_VALUE` | `internal/exec/window.go` | Y |
| `PERCENT_RANK` | `internal/exec/window.go` | Y |
| `CUME_DIST` | `internal/exec/window.go` | Y |
| `PERCENTILE_CONT` | `internal/exec/window.go` | Y |
| `PERCENTILE_DISC` | `internal/exec/window.go` | Y |

### JSON

| Element | File | Status |
| --- | --- | --- |
| `ISJSON` | `internal/extensions/functions/json.go` | Y |
| `JSON_VALUE` | `internal/extensions/functions/json.go` | Y |
| `JSON_QUERY` | `internal/extensions/functions/json.go` | Y |
| `JSON_MODIFY` | `internal/extensions/functions/json.go` | Y |
| `JSON_PATH_EXISTS` | `internal/extensions/functions/json.go` | Y |
| `JSON_OBJECT` | `internal/extensions/functions/json.go` | Y |
| `JSON_ARRAY` | `internal/extensions/functions/json.go` | Y |
| `OPENJSON` | `internal/exec/tablefunc.go` | Y |

### Cryptographic

| Element | File | Status |
| --- | --- | --- |
| `HASHBYTES` | `internal/extensions/functions/crypto.go` | Y |
| `CHECKSUM` | `internal/extensions/functions/crypto.go` | Y |
| `BINARY_CHECKSUM` | `internal/extensions/functions/crypto.go` | Y |
| `COMPRESS` | `internal/extensions/functions/crypto.go` | Y |
| `DECOMPRESS` | `internal/extensions/functions/crypto.go` | Y |
| `PWDENCRYPT` | `internal/extensions/functions/crypto.go` | Y |
| `PWDCOMPARE` | `internal/extensions/functions/crypto.go` | Y |

### Cursor

| Element | File | Status |
| --- | --- | --- |
| `CURSOR_STATUS` | `internal/extensions/functions/system.go` | Y |

---

## Catalog views (`sys.*`)

### Objects & modules

| Element | File | Status |
| --- | --- | --- |
| `sys.objects` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.tables` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.views` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.all_views` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.procedures` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.sql_modules` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.all_sql_modules` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.parameters` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.all_parameters` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.triggers` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.all_objects` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.system_objects` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.sequences` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.synonyms` | `internal/extensions/sysviews/sysviews.go` | Y |

### Columns & types

| Element | File | Status |
| --- | --- | --- |
| `sys.columns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.types` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.assemblies` | `internal/extensions/sysviews/legacy_views.go` | Y |
| `sys.assembly_types` | `internal/extensions/sysviews/legacy_views.go` | Y |
| `sys.identity_columns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.computed_columns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.all_columns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.table_types` | `internal/extensions/sysviews/sysviews.go` | Y |

### Indexes & keys

| Element | File | Status |
| --- | --- | --- |
| `sys.indexes` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.index_columns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.key_constraints` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.foreign_keys` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.foreign_key_columns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.stats` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.stats_columns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.partitions` | `internal/extensions/sysviews/sysviews.go` | Y |

### Constraints

| Element | File | Status |
| --- | --- | --- |
| `sys.check_constraints` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.default_constraints` | `internal/extensions/sysviews/sysviews.go` | Y |

### Databases & schemas

| Element | File | Status |
| --- | --- | --- |
| `sys.databases` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.schemas` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.database_files` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.filegroups` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.extended_properties` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.sql_expression_dependencies` | `internal/extensions/sysviews/sysviews.go` | Y |

### Security

| Element | File | Status |
| --- | --- | --- |
| `sys.database_principals` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.server_principals` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.database_permissions` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.server_permissions` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.database_role_members` | `internal/extensions/sysviews/sysviews.go` | Y |

### Dynamic management views

| Element | File | Status |
| --- | --- | --- |
| `sys.dm_exec_sessions` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.dm_exec_connections` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.dm_exec_requests` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.dm_exec_query_stats` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.dm_os_waiting_tasks` | `internal/extensions/sysviews/sysviews.go` | Y |

### Compatibility views

| Element | File | Status |
| --- | --- | --- |
| `sys.sysobjects` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.syscolumns` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.systypes` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.sysindexes` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.sysusers` | `internal/extensions/sysviews/sysviews.go` | Y |
| `sys.sysdatabases` | `internal/extensions/sysviews/sysviews.go` | Y |

---

## Information schema views

| Element | File | Status |
| --- | --- | --- |
| `INFORMATION_SCHEMA.TABLES` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.COLUMNS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.VIEWS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.ROUTINES` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.PARAMETERS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.TABLE_CONSTRAINTS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.KEY_COLUMN_USAGE` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.CHECK_CONSTRAINTS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.CONSTRAINT_COLUMN_USAGE` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.CONSTRAINT_TABLE_USAGE` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.SCHEMATA` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.DOMAINS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.ROUTINE_COLUMNS` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.VIEW_TABLE_USAGE` | `internal/extensions/infoschema/infoschema.go` | Y |
| `INFORMATION_SCHEMA.VIEW_COLUMN_USAGE` | `internal/extensions/infoschema/infoschema.go` | Y |

---

## System stored procedures (`sp_*`)

### Catalog / ODBC driver metadata

| Element | File | Status |
| --- | --- | --- |
| `sp_databases` | `internal/engine/proc_routines.go` | Y |
| `sp_tables` | `internal/engine/proc_tables.go` | Y |
| `sp_columns` | `internal/engine/proc_columns.go` | Y |
| `sp_columns_90` | `internal/engine/proc_columns.go` | Y |
| `sp_pkeys` | `internal/engine/proc_keys.go` | Y |
| `sp_fkeys` | `internal/engine/proc_keys.go` | Y |
| `sp_statistics` | `internal/engine/proc_statistics.go` | Y |
| `sp_special_columns` | `internal/engine/proc_special.go` | Y |
| `sp_stored_procedures` | `internal/engine/proc_routines.go` | Y |
| `sp_sproc_columns` | `internal/engine/proc_routines.go` | Y |
| `sp_sproc_columns_100` | `internal/engine/proc_routines.go` | Y |
| `sp_server_info` | `internal/engine/proc.go` | Y |
| `sp_datatype_info` | `internal/engine/proc.go` | Y |
| `sp_table_privileges` | `internal/engine/proc_privileges.go` | Y |
| `sp_column_privileges` | `internal/engine/proc_privileges.go` | Y |

### Help & scripting

| Element | File | Status |
| --- | --- | --- |
| `sp_help` | `internal/engine/proc.go` | Y |
| `sp_helptext` | `internal/engine/proc.go` | Y |
| `sp_helpindex` | `internal/engine/proc.go` | Y |
| `sp_helpconstraint` | `internal/engine/proc.go` | Y |
| `sp_helpdb` | `internal/engine/proc.go` | Y |
| `sp_helptrigger` | `internal/engine/proc.go` | Y |
| `sp_depends` | `internal/engine/proc.go` | Y |

### Administration

| Element | File | Status |
| --- | --- | --- |
| `sp_executesql` | `internal/engine/proc.go` | Y |
| `sp_rename` |  | - |
| `sp_addextendedproperty` |  | - |
| `sp_who` | `internal/engine/proc.go` | Y |
| `sp_lock` | `internal/engine/proc.go` | Y |
| `sp_configure` | `internal/engine/proc.go` | Y |

---

## Language & statements

### Queries

| Element | File | Status |
| --- | --- | --- |
| `SELECT` | `internal/tsql/parser.go + internal/exec` | Y |
| `WHERE` | `internal/tsql/parser.go + internal/exec` | Y |
| `INNER JOIN` | `internal/tsql/parser.go + internal/exec` | Y |
| `LEFT JOIN` | `internal/tsql/parser.go + internal/exec` | Y |
| `RIGHT JOIN` | `internal/tsql/parser.go + internal/exec` | Y |
| `FULL JOIN` | `internal/tsql/parser.go + internal/exec` | Y |
| `CROSS JOIN` | `internal/tsql/parser.go + internal/exec` | Y |
| `GROUP BY` | `internal/tsql/parser.go + internal/exec` | Y |
| `HAVING` | `internal/tsql/parser.go + internal/exec` | Y |
| `ORDER BY` | `internal/tsql/parser.go + internal/exec` | Y |
| `DISTINCT` | `internal/tsql/parser.go + internal/exec` | Y |
| `TOP` | `internal/tsql/parser.go + internal/exec` | Y |
| `OFFSET / FETCH` | `internal/tsql/parser.go + internal/exec` | Y |
| `UNION` | `internal/tsql/parser.go + internal/exec` | Y |
| `UNION ALL` | `internal/tsql/parser.go + internal/exec` | Y |
| `INTERSECT` | `internal/tsql/parser.go + internal/exec` | Y |
| `EXCEPT` | `internal/tsql/parser.go + internal/exec` | Y |
| `IN` | `internal/tsql/parser.go + internal/exec` | Y |
| `NOT IN` | `internal/tsql/parser.go + internal/exec` | Y |
| `EXISTS` | `internal/tsql/parser.go + internal/exec` | Y |
| `LIKE` | `internal/tsql/parser.go + internal/exec` | Y |
| `BETWEEN` | `internal/tsql/parser.go + internal/exec` | Y |
| `IS NULL` | `internal/tsql/parser.go + internal/exec` | Y |
| common table expression (`WITH`) | `internal/tsql/parser.go + internal/exec` | Y |
| subquery (scalar / `IN` / `EXISTS`) | `internal/tsql/parser.go + internal/exec` | Y |
| recursive CTE (at depth) | `internal/engine/engine.go` | Y |
| `PIVOT` / `UNPIVOT` | `internal/tsql/parser.go + internal/exec/pivot.go` | Y |
| `CROSS APPLY` / `OUTER APPLY` | `internal/tsql/parser.go + internal/engine/engine.go` | Y |
| table value constructor (`FROM (VALUES ...) t(c, ...)`) | `internal/tsql/parser.go` | Y |
| `GROUPING SETS` / `ROLLUP` / `CUBE` | `internal/tsql/parser.go + internal/exec/aggregate.go` | Y |
| `OVER` (window clause) | `internal/exec/window.go` | Y |
| `TABLESAMPLE` | `internal/tsql/parser.go` | Y |
| query hints (`OPTION`, `WITH (NOLOCK)`) | `internal/tsql/parser.go` | Y |
| table hint in brackets (`FROM t (NOLOCK)`) | `internal/tsql/parser.go` | Y |
| `OVER (PARTITION BY expression)` | `internal/tsql/parser.go + internal/exec/window.go` | Y |
| bitwise not (`~`) | `internal/tsql/parser.go + internal/exec/mathfunc.go` | Y |
| money literal (`$5`, `£5`) | `internal/tsql/lexer.go + internal/tsql/parser.go` | Y |

### DML

| Element | File | Status |
| --- | --- | --- |
| `INSERT` | `internal/engine/engine.go` | Y |
| `UPDATE` | `internal/engine/engine.go` | Y |
| `DELETE` | `internal/engine/engine.go` | Y |
| `MERGE` |  | - |
| `SELECT ... INTO` |  | - |
| `INSERT ... OUTPUT` |  | - |
| `UPDATE ... FROM` |  | - |
| `DELETE ... FROM` |  | - |
| `TRUNCATE TABLE` |  | - |
| `BULK INSERT` |  | - |

### DDL

| Element | File | Status |
| --- | --- | --- |
| `CREATE TABLE` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `ALTER TABLE` (add / drop column) | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `DROP TABLE` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `CREATE VIEW` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `ALTER VIEW` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `DROP VIEW` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `CREATE PROCEDURE` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `ALTER PROCEDURE` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `DROP PROCEDURE` | `internal/tsql + internal/extensions/{views,procedures}` | Y |
| `CREATE / ALTER / DROP FUNCTION` |  | - |
| `CREATE / ALTER / DROP TRIGGER` |  | - |
| `CREATE / DROP INDEX` |  | - |
| `CREATE / ALTER / DROP SEQUENCE` |  | - |
| `CREATE / DROP SYNONYM` |  | - |
| `CREATE / ALTER / DROP SCHEMA` |  | - |
| `CREATE / DROP TYPE` |  | - |
| `CREATE OR ALTER` |  | - |
| table constraints (PK / FK / UNIQUE / CHECK / DEFAULT) in DDL |  | - |
| `IDENTITY` / computed columns in DDL |  | - |

### Control-of-flow

| Element | File | Status |
| --- | --- | --- |
| `IF ... ELSE` | `internal/extensions/procedures/control/` | Y |
| `WHILE` | `internal/extensions/procedures/control/` | Y |
| `BEGIN ... END` | `internal/extensions/procedures/control/` | Y |
| `BREAK` | `internal/extensions/procedures/control/` | Y |
| `CONTINUE` | `internal/extensions/procedures/control/` | Y |
| `RETURN` | `internal/extensions/procedures/control/` | Y |
| `GOTO` |  | - |
| `WAITFOR` | `internal/extensions/procedures/control/` | Y |
| `TRY ... CATCH` | `internal/extensions/procedures/control/` | Y |
| `THROW` | `internal/extensions/procedures/control/` | Y |
| `RAISERROR` | `internal/extensions/procedures/control/` | Y |
| `PRINT` | `internal/extensions/procedures/control/` | Y |

### Variables & batch

| Element | File | Status |
| --- | --- | --- |
| `DECLARE @v = ...` | `internal/extensions/batch/batch.go` | Y |
| `SET @v = ...` | `internal/extensions/batch/batch.go` | Y |
| `USE` | `internal/extensions/batch/batch.go` | Y |
| `EXEC` / `EXECUTE` (stored procedure) | `internal/extensions/batch/batch.go` | Y |
| `SELECT @v = col` | `internal/extensions/procedures/control/` | Y |
| `DECLARE @t TABLE (...)` |  | - |
| `sp_executesql` / dynamic SQL | `internal/engine/proc.go` | Y |
| `--` and nested `/* */` comments, anywhere in a batch | `internal/extensions/batch/batch.go` | Y |
| `SET` options (`ROWCOUNT` capped; `ARITHABORT` and `ANSI_WARNINGS` kept, both OFF makes a divide by zero and an overflow NULL; `ANSI_NULLS` / `QUOTED_IDENTIFIER` accepted) | `internal/engine/session.go` | Y |

### Transactions

| Element | File | Status |
| --- | --- | --- |
| `BEGIN TRANSACTION` |  | - |
| `COMMIT` |  | - |
| `ROLLBACK` |  | - |
| `SAVE TRANSACTION` |  | - |
| `SET XACT_ABORT` |  | - |
| `SET TRANSACTION ISOLATION LEVEL` |  | - |

### Cursors

| Element | File | Status |
| --- | --- | --- |
| `DECLARE ... CURSOR` |  | - |
| `OPEN` |  | - |
| `FETCH` |  | - |
| `CLOSE` |  | - |
| `DEALLOCATE` |  | - |

### Security

| Element | File | Status |
| --- | --- | --- |
| `GRANT` |  | - |
| `REVOKE` |  | - |
| `DENY` |  | - |
| `CREATE / ALTER / DROP USER` |  | - |
| `CREATE / ALTER / DROP LOGIN` |  | - |
| `CREATE / ALTER / DROP ROLE` |  | - |
| `EXECUTE AS` / `REVERT` |  | - |

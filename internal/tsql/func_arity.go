// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"math/bits"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
)

// callError is an error SQL Server raises under its own number.
type callError struct {
	num  int
	text string
}

// funcRule is the argument counts a built-in function of SQL Server 2022 takes, from asking it: bit k of allow is set where k arguments are accepted (a count of 12 or more is read as 12), and few and many are the errors for a count below and above them.
type funcRule struct {
	allow     uint16
	few, many callError
}

var funcRules = map[string]funcRule{
	"ABS":                     {0x0002, callError{174, "The abs function requires 1 argument(s)."}, callError{174, "The abs function requires 1 argument(s)."}},
	"ACOS":                    {0x0002, callError{174, "The acos function requires 1 argument(s)."}, callError{174, "The acos function requires 1 argument(s)."}},
	"APPLOCK_MODE":            {0x000c, callError{189, "The applock_mode function requires 2 to 3 arguments."}, callError{189, "The applock_mode function requires 2 to 3 arguments."}},
	"APPLOCK_TEST":            {0x0018, callError{189, "The applock_test function requires 3 to 4 arguments."}, callError{189, "The applock_test function requires 3 to 4 arguments."}},
	"APPROX_COUNT_DISTINCT":   {0x0002, callError{174, "The APPROX_COUNT_DISTINCT function requires 1 argument(s)."}, callError{174, "The APPROX_COUNT_DISTINCT function requires 1 argument(s)."}},
	"APP_NAME":                {0x0001, callError{}, callError{174, "The app_name function requires 0 argument(s)."}},
	"ASCII":                   {0x0002, callError{174, "The ascii function requires 1 argument(s)."}, callError{174, "The ascii function requires 1 argument(s)."}},
	"ASIN":                    {0x0002, callError{174, "The asin function requires 1 argument(s)."}, callError{174, "The asin function requires 1 argument(s)."}},
	"ASSEMBLYPROPERTY":        {0x0004, callError{174, "The assemblyproperty function requires 2 argument(s)."}, callError{174, "The assemblyproperty function requires 2 argument(s)."}},
	"ATAN":                    {0x0002, callError{174, "The atan function requires 1 argument(s)."}, callError{174, "The atan function requires 1 argument(s)."}},
	"ATN2":                    {0x0004, callError{174, "The atn2 function requires 2 argument(s)."}, callError{174, "The atn2 function requires 2 argument(s)."}},
	"AVG":                     {0x0002, callError{174, "The AVG function requires 1 argument(s)."}, callError{174, "The AVG function requires 1 argument(s)."}},
	"BINARY_CHECKSUM":         {0x1ffe, callError{1076, "Function 'binary_checksum' requires at least 1 argument(s)."}, callError{}},
	"BIT_COUNT":               {0x0002, callError{174, "The bit_count function requires 1 argument(s)."}, callError{174, "The bit_count function requires 1 argument(s)."}},
	"CEILING":                 {0x0002, callError{174, "The ceiling function requires 1 argument(s)."}, callError{174, "The ceiling function requires 1 argument(s)."}},
	"CERTENCODED":             {0x0002, callError{174, "The CertEncoded function requires 1 argument(s)."}, callError{174, "The CertEncoded function requires 1 argument(s)."}},
	"CHAR":                    {0x0002, callError{174, "The char function requires 1 argument(s)."}, callError{174, "The char function requires 1 argument(s)."}},
	"CHARINDEX":               {0x000c, callError{189, "The charindex function requires 2 to 3 arguments."}, callError{189, "The charindex function requires 2 to 3 arguments."}},
	"CHECKSUM":                {0x1ffe, callError{1076, "Function 'checksum' requires at least 1 argument(s)."}, callError{}},
	"CHECKSUM_AGG":            {0x0002, callError{174, "The CHECKSUM_AGG function requires 1 argument(s)."}, callError{174, "The CHECKSUM_AGG function requires 1 argument(s)."}},
	"CHOOSE":                  {0x1ffc, callError{1076, "Function 'choose' requires at least 2 argument(s)."}, callError{}},
	"COLLATIONPROPERTY":       {0x0004, callError{174, "The collationproperty function requires 2 argument(s)."}, callError{174, "The collationproperty function requires 2 argument(s)."}},
	"COLUMNPROPERTY":          {0x0008, callError{174, "The columnproperty function requires 3 argument(s)."}, callError{174, "The columnproperty function requires 3 argument(s)."}},
	"COL_LENGTH":              {0x0004, callError{174, "The col_length function requires 2 argument(s)."}, callError{174, "The col_length function requires 2 argument(s)."}},
	"COL_NAME":                {0x0004, callError{174, "The col_name function requires 2 argument(s)."}, callError{174, "The col_name function requires 2 argument(s)."}},
	"COMPRESS":                {0x0002, callError{174, "The Compress function requires 1 argument(s)."}, callError{174, "The Compress function requires 1 argument(s)."}},
	"CONCAT":                  {0x1ffc, callError{189, "The concat function requires 2 to 254 arguments."}, callError{}},
	"CONCAT_WS":               {0x1ff8, callError{189, "The concat_ws function requires 3 to 254 arguments."}, callError{}},
	"CONNECTIONPROPERTY":      {0x0002, callError{174, "The connectionproperty function requires 1 argument(s)."}, callError{174, "The connectionproperty function requires 1 argument(s)."}},
	"CONTEXT_INFO":            {0x0001, callError{}, callError{174, "The context_info function requires 0 argument(s)."}},
	"COS":                     {0x0002, callError{174, "The cos function requires 1 argument(s)."}, callError{174, "The cos function requires 1 argument(s)."}},
	"COT":                     {0x0002, callError{174, "The cot function requires 1 argument(s)."}, callError{174, "The cot function requires 1 argument(s)."}},
	"COUNT":                   {0x0002, callError{174, "The COUNT function requires 1 argument(s)."}, callError{174, "The COUNT function requires 1 argument(s)."}},
	"COUNT_BIG":               {0x0002, callError{174, "The COUNT_BIG function requires 1 argument(s)."}, callError{174, "The COUNT_BIG function requires 1 argument(s)."}},
	"CURSOR_STATUS":           {0x0004, callError{174, "The cursor_status function requires 2 argument(s)."}, callError{174, "The cursor_status function requires 2 argument(s)."}},
	"DATABASE_PRINCIPAL_ID":   {0x0003, callError{}, callError{189, "The database_principal_id function requires 0 to 1 arguments."}},
	"DATABASEPROPERTYEX":      {0x0004, callError{174, "The databasepropertyex function requires 2 argument(s)."}, callError{174, "The databasepropertyex function requires 2 argument(s)."}},
	"DATALENGTH":              {0x0002, callError{174, "The datalength function requires 1 argument(s)."}, callError{174, "The datalength function requires 1 argument(s)."}},
	"DATEADD":                 {0x0008, callError{174, "The dateadd function requires 3 argument(s)."}, callError{174, "The dateadd function requires 3 argument(s)."}},
	"DATEDIFF":                {0x0008, callError{174, "The datediff function requires 3 argument(s)."}, callError{174, "The datediff function requires 3 argument(s)."}},
	"DATEDIFF_BIG":            {0x0008, callError{174, "The datediff_big function requires 3 argument(s)."}, callError{174, "The datediff_big function requires 3 argument(s)."}},
	"DATEFROMPARTS":           {0x0008, callError{174, "The datefromparts function requires 3 argument(s)."}, callError{174, "The datefromparts function requires 3 argument(s)."}},
	"DATENAME":                {0x0004, callError{174, "The datename function requires 2 argument(s)."}, callError{174, "The datename function requires 2 argument(s)."}},
	"DATEPART":                {0x0004, callError{174, "The datepart function requires 2 argument(s)."}, callError{174, "The datepart function requires 2 argument(s)."}},
	"DATETIME2FROMPARTS":      {0x0100, callError{174, "The datetime2fromparts function requires 8 argument(s)."}, callError{174, "The datetime2fromparts function requires 8 argument(s)."}},
	"DATETIMEFROMPARTS":       {0x0080, callError{174, "The datetimefromparts function requires 7 argument(s)."}, callError{174, "The datetimefromparts function requires 7 argument(s)."}},
	"DATETIMEOFFSETFROMPARTS": {0x0400, callError{174, "The datetimeoffsetfromparts function requires 10 argument(s)."}, callError{174, "The datetimeoffsetfromparts function requires 10 argument(s)."}},
	"DATETRUNC":               {0x0004, callError{174, "The datetrunc function requires 2 argument(s)."}, callError{174, "The datetrunc function requires 2 argument(s)."}},
	"DATE_BUCKET":             {0x0018, callError{189, "The Date_Bucket function requires 3 to 4 arguments."}, callError{189, "The Date_Bucket function requires 3 to 4 arguments."}},
	"DAY":                     {0x0002, callError{174, "The day function requires 1 argument(s)."}, callError{174, "The day function requires 1 argument(s)."}},
	"DB_ID":                   {0x0003, callError{}, callError{189, "The db_id function requires 0 to 1 arguments."}},
	"DB_NAME":                 {0x0003, callError{}, callError{189, "The db_name function requires 0 to 1 arguments."}},
	"DECOMPRESS":              {0x0002, callError{174, "The Decompress function requires 1 argument(s)."}, callError{174, "The Decompress function requires 1 argument(s)."}},
	"DECRYPTBYPASSPHRASE":     {0x001c, callError{189, "The DecryptByPassPhrase function requires 2 to 4 arguments."}, callError{189, "The DecryptByPassPhrase function requires 2 to 4 arguments."}},
	"DEGREES":                 {0x0002, callError{174, "The degrees function requires 1 argument(s)."}, callError{174, "The degrees function requires 1 argument(s)."}},
	"DIFFERENCE":              {0x0004, callError{174, "The difference function requires 2 argument(s)."}, callError{174, "The difference function requires 2 argument(s)."}},
	"ENCRYPTBYPASSPHRASE":     {0x001c, callError{189, "The EncryptByPassPhrase function requires 2 to 4 arguments."}, callError{189, "The EncryptByPassPhrase function requires 2 to 4 arguments."}},
	"EOMONTH":                 {0x0006, callError{189, "The eomonth function requires 1 to 2 arguments."}, callError{189, "The eomonth function requires 1 to 2 arguments."}},
	"ERROR_LINE":              {0x0001, callError{}, callError{174, "The error_line function requires 0 argument(s)."}},
	"ERROR_MESSAGE":           {0x0001, callError{}, callError{174, "The error_message function requires 0 argument(s)."}},
	"ERROR_NUMBER":            {0x0001, callError{}, callError{174, "The error_number function requires 0 argument(s)."}},
	"ERROR_PROCEDURE":         {0x0001, callError{}, callError{174, "The error_procedure function requires 0 argument(s)."}},
	"ERROR_SEVERITY":          {0x0001, callError{}, callError{174, "The error_severity function requires 0 argument(s)."}},
	"ERROR_STATE":             {0x0001, callError{}, callError{174, "The error_state function requires 0 argument(s)."}},
	"EXP":                     {0x0002, callError{174, "The exp function requires 1 argument(s)."}, callError{174, "The exp function requires 1 argument(s)."}},
	"FILEPROPERTY":            {0x0004, callError{174, "The fileproperty function requires 2 argument(s)."}, callError{174, "The fileproperty function requires 2 argument(s)."}},
	"FILE_NAME":               {0x0002, callError{174, "The file_name function requires 1 argument(s)."}, callError{174, "The file_name function requires 1 argument(s)."}},
	"FLOOR":                   {0x0002, callError{174, "The floor function requires 1 argument(s)."}, callError{174, "The floor function requires 1 argument(s)."}},
	"FORMAT":                  {0x000c, callError{189, "The format function requires 2 to 3 arguments."}, callError{189, "The format function requires 2 to 3 arguments."}},
	"FORMATMESSAGE":           {0x1ffe, callError{189, "The formatmessage function requires 1 to 21 arguments."}, callError{}},
	"FULLTEXTSERVICEPROPERTY": {0x0002, callError{174, "The fulltextserviceproperty function requires 1 argument(s)."}, callError{174, "The fulltextserviceproperty function requires 1 argument(s)."}},
	"GETANSINULL":             {0x0003, callError{}, callError{189, "The getansinull function requires 0 to 1 arguments."}},
	"GETDATE":                 {0x0001, callError{}, callError{174, "The getdate function requires 0 argument(s)."}},
	"GETUTCDATE":              {0x0001, callError{}, callError{174, "The getutcdate function requires 0 argument(s)."}},
	"GET_BIT":                 {0x0004, callError{174, "The get_bit function requires 2 argument(s)."}, callError{174, "The get_bit function requires 2 argument(s)."}},
	"GREATEST":                {0x1ffe, callError{189, "The greatest function requires 1 to 254 arguments."}, callError{}},
	"GROUPING":                {0x0002, callError{174, "The GROUPING function requires 1 argument(s)."}, callError{174, "The GROUPING function requires 1 argument(s)."}},
	"HASHBYTES":               {0x0004, callError{174, "The hashbytes function requires 2 argument(s)."}, callError{174, "The hashbytes function requires 2 argument(s)."}},
	"HAS_DBACCESS":            {0x0002, callError{174, "The has_dbaccess function requires 1 argument(s)."}, callError{174, "The has_dbaccess function requires 1 argument(s)."}},
	"HAS_PERMS_BY_NAME":       {0x0038, callError{189, "The has_perms_by_name function requires 3 to 5 arguments."}, callError{189, "The has_perms_by_name function requires 3 to 5 arguments."}},
	"HOST_ID":                 {0x0001, callError{}, callError{174, "The host_id function requires 0 argument(s)."}},
	"HOST_NAME":               {0x0001, callError{}, callError{174, "The host_name function requires 0 argument(s)."}},
	"IDENT_CURRENT":           {0x0002, callError{174, "The ident_current function requires 1 argument(s)."}, callError{174, "The ident_current function requires 1 argument(s)."}},
	"IDENT_INCR":              {0x0002, callError{174, "The ident_incr function requires 1 argument(s)."}, callError{174, "The ident_incr function requires 1 argument(s)."}},
	"IDENT_SEED":              {0x0002, callError{174, "The ident_seed function requires 1 argument(s)."}, callError{174, "The ident_seed function requires 1 argument(s)."}},
	"INDEXKEY_PROPERTY":       {0x0010, callError{174, "The indexkey_property function requires 4 argument(s)."}, callError{174, "The indexkey_property function requires 4 argument(s)."}},
	"INDEXPROPERTY":           {0x0008, callError{174, "The indexproperty function requires 3 argument(s)."}, callError{174, "The indexproperty function requires 3 argument(s)."}},
	"INDEX_COL":               {0x0008, callError{174, "The index_col function requires 3 argument(s)."}, callError{174, "The index_col function requires 3 argument(s)."}},
	"ISDATE":                  {0x0002, callError{174, "The isdate function requires 1 argument(s)."}, callError{174, "The isdate function requires 1 argument(s)."}},
	"ISJSON":                  {0x0006, callError{189, "The isjson function requires 1 to 2 arguments."}, callError{189, "The isjson function requires 1 to 2 arguments."}},
	"ISNULL":                  {0x0004, callError{174, "The isnull function requires 2 argument(s)."}, callError{174, "The isnull function requires 2 argument(s)."}},
	"ISNUMERIC":               {0x0002, callError{174, "The isnumeric function requires 1 argument(s)."}, callError{174, "The isnumeric function requires 1 argument(s)."}},
	"IS_MEMBER":               {0x0002, callError{174, "The is_member function requires 1 argument(s)."}, callError{174, "The is_member function requires 1 argument(s)."}},
	"IS_ROLEMEMBER":           {0x0006, callError{189, "The is_rolemember function requires 1 to 2 arguments."}, callError{189, "The is_rolemember function requires 1 to 2 arguments."}},
	"IS_SRVROLEMEMBER":        {0x0006, callError{189, "The is_srvrolemember function requires 1 to 2 arguments."}, callError{189, "The is_srvrolemember function requires 1 to 2 arguments."}},
	"JSON_MODIFY":             {0x0008, callError{174, "The json_modify function requires 3 argument(s)."}, callError{174, "The json_modify function requires 3 argument(s)."}},
	"JSON_PATH_EXISTS":        {0x0004, callError{174, "The json_path_exists function requires 2 argument(s)."}, callError{174, "The json_path_exists function requires 2 argument(s)."}},
	"JSON_QUERY":              {0x0006, callError{189, "The json_query function requires 1 to 2 arguments."}, callError{189, "The json_query function requires 1 to 2 arguments."}},
	"JSON_VALUE":              {0x0004, callError{174, "The json_value function requires 2 argument(s)."}, callError{174, "The json_value function requires 2 argument(s)."}},
	"LEAST":                   {0x1ffe, callError{189, "The least function requires 1 to 254 arguments."}, callError{}},
	"LEFT":                    {0x0004, callError{174, "The left function requires 2 argument(s)."}, callError{174, "The left function requires 2 argument(s)."}},
	"LEFT_SHIFT":              {0x0004, callError{174, "The left_shift function requires 2 argument(s)."}, callError{174, "The left_shift function requires 2 argument(s)."}},
	"LEN":                     {0x0002, callError{174, "The len function requires 1 argument(s)."}, callError{174, "The len function requires 1 argument(s)."}},
	"LOG":                     {0x0006, callError{189, "The log function requires 1 to 2 arguments."}, callError{189, "The log function requires 1 to 2 arguments."}},
	"LOG10":                   {0x0002, callError{174, "The log10 function requires 1 argument(s)."}, callError{174, "The log10 function requires 1 argument(s)."}},
	"LOWER":                   {0x0002, callError{174, "The lower function requires 1 argument(s)."}, callError{174, "The lower function requires 1 argument(s)."}},
	"LTRIM":                   {0x0006, callError{189, "The ltrim function requires 1 to 2 arguments."}, callError{189, "The ltrim function requires 1 to 2 arguments."}},
	"MAX":                     {0x0002, callError{174, "The MAX function requires 1 argument(s)."}, callError{174, "The MAX function requires 1 argument(s)."}},
	"MIN":                     {0x0002, callError{174, "The MIN function requires 1 argument(s)."}, callError{174, "The MIN function requires 1 argument(s)."}},
	"MONTH":                   {0x0002, callError{174, "The month function requires 1 argument(s)."}, callError{174, "The month function requires 1 argument(s)."}},
	"NCHAR":                   {0x0002, callError{174, "The nchar function requires 1 argument(s)."}, callError{174, "The nchar function requires 1 argument(s)."}},
	"NEWID":                   {0x0001, callError{}, callError{174, "The newid function requires 0 argument(s)."}},
	"NEWSEQUENTIALID":         {0x0001, callError{}, callError{174, "The newsequentialid function requires 0 argument(s)."}},
	"OBJECTPROPERTY":          {0x0004, callError{174, "The objectproperty function requires 2 argument(s)."}, callError{174, "The objectproperty function requires 2 argument(s)."}},
	"OBJECTPROPERTYEX":        {0x0004, callError{174, "The objectpropertyex function requires 2 argument(s)."}, callError{174, "The objectpropertyex function requires 2 argument(s)."}},
	"OBJECT_DEFINITION":       {0x0006, callError{189, "The object_definition function requires 1 to 3 arguments."}, callError{174, "The OBJECT_DEFINITION function requires 1 argument(s)."}},
	"OBJECT_ID":               {0x0006, callError{189, "The object_id function requires 1 to 2 arguments."}, callError{189, "The object_id function requires 1 to 2 arguments."}},
	"OBJECT_NAME":             {0x0006, callError{189, "The object_name function requires 1 to 2 arguments."}, callError{189, "The object_name function requires 1 to 2 arguments."}},
	"OBJECT_SCHEMA_NAME":      {0x0006, callError{189, "The object_schema_name function requires 1 to 2 arguments."}, callError{189, "The object_schema_name function requires 1 to 2 arguments."}},
	"ORIGINAL_DB_NAME":        {0x0001, callError{}, callError{174, "The original_db_name function requires 0 argument(s)."}},
	"ORIGINAL_LOGIN":          {0x0001, callError{}, callError{174, "The original_login function requires 0 argument(s)."}},
	"PARSENAME":               {0x0004, callError{174, "The parsename function requires 2 argument(s)."}, callError{174, "The parsename function requires 2 argument(s)."}},
	"PATINDEX":                {0x0004, callError{174, "The patindex function requires 2 argument(s)."}, callError{174, "The patindex function requires 2 argument(s)."}},
	"PERCENTILE_CONT":         {0x0002, callError{174, "The PERCENTILE_CONT function requires 1 argument(s)."}, callError{174, "The PERCENTILE_CONT function requires 1 argument(s)."}},
	"PERCENTILE_DISC":         {0x0002, callError{174, "The PERCENTILE_DISC function requires 1 argument(s)."}, callError{174, "The PERCENTILE_DISC function requires 1 argument(s)."}},
	"PERMISSIONS":             {0x0007, callError{}, callError{189, "The permissions function requires 0 to 2 arguments."}},
	"PI":                      {0x0001, callError{}, callError{174, "The pi function requires 0 argument(s)."}},
	"POWER":                   {0x0004, callError{174, "The power function requires 2 argument(s)."}, callError{174, "The power function requires 2 argument(s)."}},
	"PWDCOMPARE":              {0x000c, callError{189, "The pwdcompare function requires 2 to 3 arguments."}, callError{189, "The pwdcompare function requires 2 to 3 arguments."}},
	"PWDENCRYPT":              {0x0002, callError{174, "The pwdencrypt function requires 1 argument(s)."}, callError{174, "The pwdencrypt function requires 1 argument(s)."}},
	"QUOTENAME":               {0x0006, callError{189, "The quotename function requires 1 to 2 arguments."}, callError{189, "The quotename function requires 1 to 2 arguments."}},
	"RADIANS":                 {0x0002, callError{174, "The radians function requires 1 argument(s)."}, callError{174, "The radians function requires 1 argument(s)."}},
	"RAND":                    {0x0003, callError{}, callError{189, "The rand function requires 0 to 1 arguments."}},
	"REPLACE":                 {0x0008, callError{174, "The replace function requires 3 argument(s)."}, callError{174, "The replace function requires 3 argument(s)."}},
	"REPLICATE":               {0x0004, callError{174, "The replicate function requires 2 argument(s)."}, callError{174, "The replicate function requires 2 argument(s)."}},
	"REVERSE":                 {0x0002, callError{174, "The reverse function requires 1 argument(s)."}, callError{174, "The reverse function requires 1 argument(s)."}},
	"RIGHT":                   {0x0004, callError{174, "The right function requires 2 argument(s)."}, callError{174, "The right function requires 2 argument(s)."}},
	"RIGHT_SHIFT":             {0x0004, callError{174, "The right_shift function requires 2 argument(s)."}, callError{174, "The right_shift function requires 2 argument(s)."}},
	"ROUND":                   {0x000c, callError{189, "The round function requires 2 to 3 arguments."}, callError{189, "The round function requires 2 to 3 arguments."}},
	"ROWCOUNT_BIG":            {0x0001, callError{}, callError{174, "The rowcount_big function requires 0 argument(s)."}},
	"RTRIM":                   {0x0006, callError{189, "The rtrim function requires 1 to 2 arguments."}, callError{189, "The rtrim function requires 1 to 2 arguments."}},
	"SCHEMA_ID":               {0x0003, callError{}, callError{189, "The schema_id function requires 0 to 1 arguments."}},
	"SCHEMA_NAME":             {0x0003, callError{}, callError{189, "The schema_name function requires 0 to 1 arguments."}},
	"SCOPE_IDENTITY":          {0x0001, callError{}, callError{174, "The scope_identity function requires 0 argument(s)."}},
	"SERVERPROPERTY":          {0x0002, callError{174, "The serverproperty function requires 1 argument(s)."}, callError{174, "The serverproperty function requires 1 argument(s)."}},
	"SESSIONPROPERTY":         {0x0002, callError{174, "The sessionproperty function requires 1 argument(s)."}, callError{174, "The sessionproperty function requires 1 argument(s)."}},
	"SESSION_CONTEXT":         {0x0002, callError{174, "The session_context function requires 1 argument(s)."}, callError{174, "The session_context function requires 1 argument(s)."}},
	"SET_BIT":                 {0x000c, callError{189, "The set_bit function requires 2 to 3 arguments."}, callError{189, "The set_bit function requires 2 to 3 arguments."}},
	"SIGN":                    {0x0002, callError{174, "The sign function requires 1 argument(s)."}, callError{174, "The sign function requires 1 argument(s)."}},
	"SIN":                     {0x0002, callError{174, "The sin function requires 1 argument(s)."}, callError{174, "The sin function requires 1 argument(s)."}},
	"SMALLDATETIMEFROMPARTS":  {0x0020, callError{174, "The smalldatetimefromparts function requires 5 argument(s)."}, callError{174, "The smalldatetimefromparts function requires 5 argument(s)."}},
	"SOUNDEX":                 {0x0002, callError{174, "The soundex function requires 1 argument(s)."}, callError{174, "The soundex function requires 1 argument(s)."}},
	"SPACE":                   {0x0002, callError{174, "The space function requires 1 argument(s)."}, callError{174, "The space function requires 1 argument(s)."}},
	"SQL_VARIANT_PROPERTY":    {0x0004, callError{174, "The sql_variant_property function requires 2 argument(s)."}, callError{174, "The sql_variant_property function requires 2 argument(s)."}},
	"SQRT":                    {0x0002, callError{174, "The sqrt function requires 1 argument(s)."}, callError{174, "The sqrt function requires 1 argument(s)."}},
	"SQUARE":                  {0x0002, callError{174, "The square function requires 1 argument(s)."}, callError{174, "The square function requires 1 argument(s)."}},
	"STATS_DATE":              {0x0004, callError{174, "The stats_date function requires 2 argument(s)."}, callError{174, "The stats_date function requires 2 argument(s)."}},
	"STDEV":                   {0x0002, callError{174, "The STDEV function requires 1 argument(s)."}, callError{174, "The STDEV function requires 1 argument(s)."}},
	"STDEVP":                  {0x0002, callError{174, "The STDEVP function requires 1 argument(s)."}, callError{174, "The STDEVP function requires 1 argument(s)."}},
	"STR":                     {0x000e, callError{189, "The str function requires 1 to 3 arguments."}, callError{189, "The str function requires 1 to 3 arguments."}},
	"STRING_AGG":              {0x0004, callError{174, "The STRING_AGG function requires 2 argument(s)."}, callError{174, "The STRING_AGG function requires 2 argument(s)."}},
	"STRING_ESCAPE":           {0x0004, callError{174, "The string_escape function requires 2 argument(s)."}, callError{174, "The string_escape function requires 2 argument(s)."}},
	"STUFF":                   {0x0010, callError{174, "The stuff function requires 4 argument(s)."}, callError{174, "The stuff function requires 4 argument(s)."}},
	"SUBSTRING":               {0x0008, callError{174, "The substring function requires 3 argument(s)."}, callError{174, "The substring function requires 3 argument(s)."}},
	"SUM":                     {0x0002, callError{174, "The SUM function requires 1 argument(s)."}, callError{174, "The SUM function requires 1 argument(s)."}},
	"SUSER_ID":                {0x0003, callError{}, callError{189, "The suser_id function requires 0 to 1 arguments."}},
	"SUSER_NAME":              {0x0003, callError{}, callError{189, "The suser_name function requires 0 to 1 arguments."}},
	"SUSER_SNAME":             {0x0003, callError{}, callError{189, "The suser_sname function requires 0 to 1 arguments."}},
	"SWITCHOFFSET":            {0x0004, callError{174, "The switchoffset function requires 2 argument(s)."}, callError{174, "The switchoffset function requires 2 argument(s)."}},
	"SYSDATETIME":             {0x0001, callError{}, callError{174, "The sysdatetime function requires 0 argument(s)."}},
	"SYSDATETIMEOFFSET":       {0x0001, callError{}, callError{174, "The sysdatetimeoffset function requires 0 argument(s)."}},
	"SYSUTCDATETIME":          {0x0001, callError{}, callError{174, "The sysutcdatetime function requires 0 argument(s)."}},
	"TAN":                     {0x0002, callError{174, "The tan function requires 1 argument(s)."}, callError{174, "The tan function requires 1 argument(s)."}},
	"TEXTPTR":                 {0x0002, callError{174, "The textptr function requires 1 argument(s)."}, callError{174, "The textptr function requires 1 argument(s)."}},
	"TEXTVALID":               {0x0004, callError{174, "The textvalid function requires 2 argument(s)."}, callError{174, "The textvalid function requires 2 argument(s)."}},
	"TIMEFROMPARTS":           {0x0020, callError{174, "The timefromparts function requires 5 argument(s)."}, callError{174, "The timefromparts function requires 5 argument(s)."}},
	"TODATETIMEOFFSET":        {0x0004, callError{174, "The todatetimeoffset function requires 2 argument(s)."}, callError{174, "The todatetimeoffset function requires 2 argument(s)."}},
	"TRANSLATE":               {0x0008, callError{174, "The translate function requires 3 argument(s)."}, callError{174, "The translate function requires 3 argument(s)."}},
	"TRIGGER_NESTLEVEL":       {0x000f, callError{}, callError{189, "The Trigger_Nestlevel function requires 0 to 3 arguments."}},
	"TRIM":                    {0x0002, callError{189, "The Trim function requires 1 to 3 arguments."}, callError{174, "The trim function requires 1 argument(s)."}},
	"TYPE_ID":                 {0x0002, callError{174, "The type_id function requires 1 argument(s)."}, callError{174, "The type_id function requires 1 argument(s)."}},
	"TYPE_NAME":               {0x0002, callError{174, "The type_name function requires 1 argument(s)."}, callError{174, "The type_name function requires 1 argument(s)."}},
	"UNICODE":                 {0x0002, callError{174, "The unicode function requires 1 argument(s)."}, callError{174, "The unicode function requires 1 argument(s)."}},
	"UPPER":                   {0x0002, callError{174, "The upper function requires 1 argument(s)."}, callError{174, "The upper function requires 1 argument(s)."}},
	"USER_ID":                 {0x0003, callError{}, callError{189, "The user_id function requires 0 to 1 arguments."}},
	"USER_NAME":               {0x0003, callError{}, callError{189, "The user_name function requires 0 to 1 arguments."}},
	"VAR":                     {0x0002, callError{174, "The VAR function requires 1 argument(s)."}, callError{174, "The VAR function requires 1 argument(s)."}},
	"VARP":                    {0x0002, callError{174, "The VARP function requires 1 argument(s)."}, callError{174, "The VARP function requires 1 argument(s)."}},
	"XACT_STATE":              {0x0001, callError{}, callError{174, "The xact_state function requires 0 argument(s)."}},
	"YEAR":                    {0x0002, callError{174, "The year function requires 1 argument(s)."}, callError{174, "The year function requires 1 argument(s)."}},
}

// knownFuncs is every name SQL Server 2022 answers as a function, with or without a rule above.
var knownFuncs = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`
		ABS ACOS ADD ALL ALTER ANY APPLOCK_MODE APPLOCK_TEST APPROX_COUNT_DISTINCT APP_NAME ASCII ASIN ASSEMBLYPROPERTY ATAN ATN2
		AVG BETWEEN BINARY_CHECKSUM BIT_COUNT CASE CAST CEILING CERTENCODED CHAR CHARINDEX CHECKSUM CHECKSUM_AGG
		CHOOSE COALESCE COLLATE COLLATIONPROPERTY COLUMNPROPERTY COL_LENGTH COL_NAME COMPRESS CONCAT CONCAT_WS
		CONNECTIONPROPERTY CONTEXT_INFO CONVERT COS COT COUNT COUNT_BIG CREATE CROSS CUME_DIST CURRENT CURRENT_DATE
		CURRENT_TIME CURRENT_TIMESTAMP CURRENT_USER CURSOR_STATUS DATABASEPROPERTYEX DATABASE_PRINCIPAL_ID DATALENGTH DATEADD DATEDIFF
		DATEDIFF_BIG DATEFROMPARTS DATENAME DATEPART DATETIME2FROMPARTS DATETIMEFROMPARTS DATETIMEOFFSETFROMPARTS
		DATETRUNC DATE_BUCKET DAY DB_ID DB_NAME DECOMPRESS DECRYPTBYPASSPHRASE DEGREES DELETE DENSE_RANK DIFFERENCE
		DROP ENCRYPTBYPASSPHRASE EOMONTH ERROR_LINE ERROR_MESSAGE ERROR_NUMBER ERROR_PROCEDURE ERROR_SEVERITY
		ERROR_STATE EXCEPT EXEC EXECUTE EXP FILEPROPERTY FILE_NAME FIRST_VALUE FLOOR FORMAT FORMATMESSAGE FULL
		FULLTEXTSERVICEPROPERTY GETANSINULL GETDATE GETUTCDATE GET_BIT GREATEST GROUPING GROUPING_ID HASHBYTES
		HAS_DBACCESS HAS_PERMS_BY_NAME HOST_ID HOST_NAME IDENT_CURRENT IDENT_INCR IDENT_SEED IIF IN
		INDEXKEY_PROPERTY INDEXPROPERTY INDEX_COL INNER INSERT INTERSECT IS ISDATE ISJSON ISNULL ISNUMERIC
		IS_MEMBER IS_ROLEMEMBER IS_SRVROLEMEMBER JOIN JSON_ARRAY JSON_MODIFY JSON_OBJECT JSON_PATH_EXISTS
		JSON_QUERY JSON_VALUE LAG LAST_VALUE LEAD LEAST LEFT LEFT_SHIFT LEN LIKE LOG LOG10 LOWER LTRIM MAX MERGE
		MIN MONTH NCHAR NEWID NEWSEQUENTIALID NOT NTILE NULL NULLIF OBJECTPROPERTY OBJECTPROPERTYEX
		OBJECT_DEFINITION OBJECT_ID OBJECT_NAME OBJECT_SCHEMA_NAME ORIGINAL_DB_NAME ORIGINAL_LOGIN OUTER PARSE
		PARSENAME PATINDEX PERCENTILE_CONT PERCENTILE_DISC PERCENT_RANK PERMISSIONS PI PIVOT POWER PWDCOMPARE
		PWDENCRYPT QUOTENAME RADIANS RAND RANK REPLACE REPLICATE REVERSE RIGHT RIGHT_SHIFT ROUND ROWCOUNT_BIG
		ROW_NUMBER RTRIM SCHEMA_ID SCHEMA_NAME SCOPE_IDENTITY SERVERPROPERTY SESSIONPROPERTY SESSION_CONTEXT
		SESSION_USER SET_BIT SIGN SIN SMALLDATETIMEFROMPARTS SOME SOUNDEX SPACE SQL_VARIANT_PROPERTY SQRT SQUARE
		STATS_DATE STDEV STDEVP STR STRING_AGG STRING_ESCAPE STUFF SUBSTRING SUM SUSER_ID SUSER_NAME SUSER_SNAME
		SWITCHOFFSET SYSDATETIME SYSDATETIMEOFFSET SYSTEM_USER SYSUTCDATETIME TABLESAMPLE TAN TEXTPTR TEXTVALID
		TIMEFROMPARTS TODATETIMEOFFSET TRANSLATE TRIGGER_NESTLEVEL TRIM TRY_CAST TRY_CONVERT TRY_PARSE TYPE_ID
		TYPE_NAME UNICODE UNION UNPIVOT UPDATE UPPER USER USER_ID USER_NAME VALUES VAR VARP WITH XACT_STATE YEAR
	`) {
		m[n] = true
	}
	return m
}()

// CallCount is whether the built-in function name takes n arguments; a name with no rule takes any count.
func CallCount(name string, n int) bool {
	r, ok := funcRules[strings.ToUpper(name)]
	return !ok || r.allow&(1<<min(n, 12)) != 0
}

// checkCall holds the error SQL Server raises for a call of a name it does not know as a function (Msg 195) or with a count of arguments the function does not take.
func (p *parser) checkCall(written, name string, n int) {
	if !knownCall(name) {
		p.holdBindErr(&sqlError{195, "'" + written + "' is not a recognized built-in function name."})
		return
	}
	r, ok := funcRules[name]
	if !ok || r.allow&(1<<min(n, 12)) != 0 {
		return
	}
	e := r.many
	if n < bits.TrailingZeros16(r.allow) {
		e = r.few
	}
	p.holdBindErr(&sqlError{e.num, e.text})
}

func knownCall(name string) bool { return knownFuncs[name] || functions.Has(name) }

// callShort is whether name given n arguments is a syntax error at the ')' that SQL Server reads, not an error about the count.
func callShort(name string, n int) bool {
	switch name {
	case "COALESCE", "NULLIF":
		return n < 2
	case "LEFT", "RIGHT":
		return n == 0
	}
	return false
}

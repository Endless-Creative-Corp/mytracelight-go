// Package mytracelightsql provides MyTraceLight instrumentation for database/sql drivers.
//
// It wraps an existing driver so that queries and executions become MyTraceLight
// spans and are surfaced in the Queries module.
//
// Example:
//
//	import (
//	    _ "modernc.org/sqlite"
//	    "github.com/Endless-Creative-Corp/mytracelight-go"
//	    mytracelightsql "github.com/Endless-Creative-Corp/mytracelight-go/sql"
//	)
//
//	db, err := mytracelightsql.Open("sqlite", ":memory:",
//	    mytracelightsql.WithDatabaseSystem(mytracelightsql.SystemSQLite),
//	    mytracelightsql.WithDatabaseName("main"),
//	)
//
// For well-known drivers (postgres, pgx, mysql, sqlite, sqlite3, sqlserver,
// mssql, mariadb, oracle, godror, clickhouse, snowflake, ...), Open
// and Register can infer db.system from the registration name, so the option
// is optional:
//
//	db, err := mytracelightsql.Open("postgres", dsn) // db.system = "postgresql"
//
// OpenDB, WrapDriver, and WrapConnector cannot see a driver name and always
// require WithDatabaseSystem.
package mytracelightsql

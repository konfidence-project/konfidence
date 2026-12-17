package db

// Session settings travel in the startup message, so they are no statements.
// They sit here beside the SQL so that section 6 of SPEC.md has one home.
var sessionSettings = map[string]string{
	"statement_timeout":                   "5000",
	"idle_in_transaction_session_timeout": "10000",
	"transaction_timeout":                 "30000",
}

const (
	sqlServerVersion = "SELECT current_setting('server_version_num')::int, current_setting('server_version')"
	sqlPing          = "SELECT 1"
	sqlHasVersions   = "SELECT to_regclass('public.goose_db_version') IS NOT NULL"
	sqlVersions      = "SELECT version_id FROM public.goose_db_version WHERE is_applied"
)

// Statements returns every SQL text that this package sends itself. The query
// tracer of dbtest allows exactly these beside the generated queries.
func Statements() []string {
	return []string{sqlServerVersion, sqlPing, sqlHasVersions, sqlVersions}
}

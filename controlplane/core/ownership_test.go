package core_test

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.yaml.in/yaml/v4"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/controlplane/core/internal/db/dbtest"
)

// The ownership test of db spec §12. Every capability that owns tables runs
// its generated queries under its own role, so a query that touches a table
// of another owner fails with the error of PostgreSQL.
var _ = Describe("Ownership of the tables of the core", Ordered, func() {
	var (
		ctx    context.Context
		conn   *pgx.Conn
		owners []ownershipCapability
	)

	BeforeAll(func() {
		ctx = context.Background()
		owners = ownershipCapabilities()

		url, cleanup, err := dbtest.Clone(ctx, os.DirFS("migrations"))
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(cleanup)

		conn, err = pgx.Connect(ctx, url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = conn.Close(context.Background()) })

		ownershipHandOver(ctx, conn, owners)
	})

	// T-O1: account spec §10, db spec §12.
	It("lets only account change the accounts, passkeys, links, and challenges", func() {
		Expect(ownershipNames(owners)).To(ContainElement("account"),
			"sqlc.yaml lists account as a table owner")
		Expect(ownershipNames(owners)).NotTo(ContainElement("setup"),
			"setup owns no table, so it has no queries of its own")

		results := ownershipRunQueries(ctx, conn, owners)
		Expect(results.checked["account"]).NotTo(BeEmpty(),
			"the ownership test runs the queries of account")
		Expect(results.checked["account"]).To(ContainElement(MatchRegexp(`(?i)\b(insert|update|delete)\b`)),
			"account writes its own tables through its queries")
		Expect(results.failures).To(BeEmpty())

		// Every capability role is a member of core_reader. A write to a link
		// through it stands for setup, or any other package, writing a table
		// of account behind its back.
		err := ownershipExplain(ctx, conn, "core_reader",
			"UPDATE account.link SET ended_at = now(), updated_at = now(), version = version + 1 WHERE id = $1")
		var pgErr *pgconn.PgError
		Expect(errors.As(err, &pgErr)).To(BeTrue(), "a write by another package is refused: %v", err)
		Expect(pgErr.Code).To(Equal("42501"))
	})

	// T-O2: db spec §12, the row of a capability without tables.
	It("accepts setup, which owns no table, beside account, which owns tables", func() {
		Expect(filepath.Join("internal", "setup")).To(BeADirectory())
		Expect(ownershipNames(owners)).To(ContainElement("account"))
		Expect(ownershipNames(owners)).NotTo(ContainElement("setup"))

		results := ownershipRunQueries(ctx, conn, owners)
		Expect(results.failures).To(BeEmpty())
		Expect(ownershipCatalogViolations(ctx, conn, owners)).To(BeEmpty())
		Expect(ownershipSchemas(ctx, conn)).NotTo(ContainElement("setup"))
	})
})

// ownershipCapability is one table owner as sqlc.yaml lists it.
type ownershipCapability struct {
	name string // the Go package, the schema, and the suffix of the role
	out  string // the folder of its generated code
}

func (c ownershipCapability) role() string { return "core_" + c.name }

type ownershipSQLC struct {
	SQL []struct {
		Gen struct {
			Go struct {
				Package string `yaml:"package"`
				Out     string `yaml:"out"`
			} `yaml:"go"`
		} `yaml:"gen"`
	} `yaml:"sql"`
}

func ownershipCapabilities() []ownershipCapability {
	raw, err := os.ReadFile("sqlc.yaml")
	Expect(err).NotTo(HaveOccurred(), "controlplane/core holds one sqlc.yaml")

	var cfg ownershipSQLC
	Expect(yaml.Unmarshal(raw, &cfg)).To(Succeed())

	var caps []ownershipCapability
	for _, entry := range cfg.SQL {
		c := ownershipCapability{name: entry.Gen.Go.Package, out: entry.Gen.Go.Out}
		Expect(c.name).NotTo(BeEmpty(), "every entry of sqlc.yaml names its package")
		Expect(c.out).NotTo(BeEmpty(), "every entry of sqlc.yaml names its folder")
		Expect(filepath.Clean(c.out)).To(Equal(filepath.Join("internal", c.name)),
			"the generated code of %s lies beside its package", c.name)
		caps = append(caps, c)
	}
	return caps
}

func ownershipNames(caps []ownershipCapability) []string {
	names := make([]string, 0, len(caps))
	for _, c := range caps {
		names = append(names, c.name)
	}
	return names
}

// ownershipExec runs SQL over the simple protocol: EXPLAIN (GENERIC_PLAN)
// takes $n without values, and exports.sql holds several statements.
func ownershipExec(ctx context.Context, conn *pgx.Conn, sql string) error {
	_, err := conn.Exec(ctx, sql, pgx.QueryExecModeSimpleProtocol)
	return err
}

// ownershipHandOver runs steps 1 to 4 of db spec §12.
func ownershipHandOver(ctx context.Context, conn *pgx.Conn, caps []ownershipCapability) {
	roles := []string{"core_reader"}
	for _, c := range caps {
		roles = append(roles, c.role())
	}
	// Roles span the cluster, and parallel suites create them too.
	for _, role := range roles {
		Expect(ownershipExec(ctx, conn, fmt.Sprintf(`DO $$ BEGIN
  CREATE ROLE %s NOLOGIN;
EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
END $$`, pgx.Identifier{role}.Sanitize()))).To(Succeed())
	}

	for _, c := range caps {
		owner := pgx.Identifier{c.role()}.Sanitize()
		schema := pgx.Identifier{c.name}.Sanitize()
		Expect(ownershipExec(ctx, conn, "ALTER SCHEMA "+schema+" OWNER TO "+owner)).To(Succeed(),
			"the schema %s exists", c.name)

		for _, stmt := range ownershipOwnerStatements(ctx, conn, c.name, owner) {
			Expect(ownershipExec(ctx, conn, stmt)).To(Succeed())
		}
	}

	for _, c := range caps {
		for _, grantee := range caps {
			Expect(ownershipExec(ctx, conn, fmt.Sprintf("GRANT USAGE ON SCHEMA %s TO %s",
				pgx.Identifier{c.name}.Sanitize(), pgx.Identifier{grantee.role()}.Sanitize()))).To(Succeed())
		}
		Expect(ownershipExec(ctx, conn, fmt.Sprintf("GRANT core_reader TO %s",
			pgx.Identifier{c.role()}.Sanitize()))).To(Succeed())
	}

	exports, err := filepath.Glob(filepath.Join("internal", "*", "exports.sql"))
	Expect(err).NotTo(HaveOccurred())
	for _, path := range exports {
		raw, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(ownershipExec(ctx, conn, string(raw))).To(Succeed(), "%s grants only columns that exist", path)
	}
}

// ownershipOwnerStatements hands the tables, sequences, and types of a schema
// to its role. A sequence that belongs to a column moves with its table.
func ownershipOwnerStatements(ctx context.Context, conn *pgx.Conn, schema, owner string) []string {
	rows, err := conn.Query(ctx, `
SELECT CASE WHEN c.relkind = 'S' THEN 'SEQUENCE'
            WHEN c.relkind = 'v' THEN 'VIEW'
            WHEN c.relkind = 'm' THEN 'MATERIALIZED VIEW'
            WHEN c.relkind = 'f' THEN 'FOREIGN TABLE'
            ELSE 'TABLE' END,
       c.relname
FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1
  AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S')
  AND NOT EXISTS (
    SELECT 1 FROM pg_catalog.pg_depend d
    WHERE d.classid = 'pg_catalog.pg_class'::regclass AND d.objid = c.oid AND d.deptype IN ('a', 'i'))
UNION ALL
SELECT 'TYPE', t.typname
FROM pg_catalog.pg_type t
JOIN pg_catalog.pg_namespace n ON n.oid = t.typnamespace
LEFT JOIN pg_catalog.pg_class r ON r.oid = t.typrelid
WHERE n.nspname = $1
  AND (t.typtype IN ('e', 'd', 'r') OR (t.typtype = 'c' AND r.relkind = 'c'))`, schema)
	Expect(err).NotTo(HaveOccurred())

	var stmts []string
	for rows.Next() {
		var kind, name string
		Expect(rows.Scan(&kind, &name)).To(Succeed())
		stmts = append(stmts, fmt.Sprintf("ALTER %s %s OWNER TO %s", kind, pgx.Identifier{schema, name}.Sanitize(), owner))
	}
	Expect(rows.Err()).NotTo(HaveOccurred())
	return stmts
}

// ownershipQuery is one query that sqlc generated for a capability.
type ownershipQuery struct {
	name, command, sql string
}

var ownershipNameLine = regexp.MustCompile(`^-- name: (\w+) :(\w+)`)

// ownershipQueries reads the query constants of the generated files, step 5
// of db spec §12.
func ownershipQueries(c ownershipCapability) ([]ownershipQuery, []ownershipCopyTarget) {
	files, err := filepath.Glob(filepath.Join(c.out, "*.go"))
	Expect(err).NotTo(HaveOccurred())

	var queries []ownershipQuery
	var copies []ownershipCopyTarget
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		Expect(err).NotTo(HaveOccurred())

		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.GenDecl:
				if node.Tok != token.CONST {
					return true
				}
				for _, spec := range node.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, value := range vs.Values {
						lit, ok := value.(*ast.BasicLit)
						if !ok || lit.Kind != token.STRING {
							continue
						}
						text, err := strconv.Unquote(lit.Value)
						Expect(err).NotTo(HaveOccurred())
						m := ownershipNameLine.FindStringSubmatch(text)
						if m == nil {
							continue
						}
						queries = append(queries, ownershipQuery{name: m[1], command: m[2], sql: text})
					}
				}
			case *ast.CallExpr:
				// sqlc for pgx/v5 names the target of a :copyfrom as a
				// literal []string{"schema", "table"}.
				sel, ok := node.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "CopyFrom" || len(node.Args) < 2 {
					return true
				}
				lit, ok := node.Args[1].(*ast.CompositeLit)
				if !ok {
					return true
				}
				var parts []string
				for _, elt := range lit.Elts {
					if s, ok := elt.(*ast.BasicLit); ok && s.Kind == token.STRING {
						v, err := strconv.Unquote(s.Value)
						Expect(err).NotTo(HaveOccurred())
						parts = append(parts, v)
					}
				}
				copies = append(copies, ownershipCopyTarget{at: fset.Position(node.Pos()).String(), parts: parts})
			}
			return true
		})
	}
	return queries, copies
}

type ownershipCopyTarget struct {
	at    string
	parts []string
}

var ownershipInsertTarget = regexp.MustCompile(`(?is)\binsert\s+into\s+("?\w+"?)\.("?\w+"?)`)

type ownershipResults struct {
	checked  map[string][]string // capability to the SQL of each query it ran
	failures []string
}

// ownershipRunQueries runs steps 6 and 7 of db spec §12.
func ownershipRunQueries(ctx context.Context, conn *pgx.Conn, caps []ownershipCapability) ownershipResults {
	results := ownershipResults{checked: map[string][]string{}}
	for _, c := range caps {
		queries, copies := ownershipQueries(c)
		for _, q := range queries {
			results.checked[c.name] = append(results.checked[c.name], q.sql)
			if q.command == "copyfrom" {
				m := ownershipInsertTarget.FindStringSubmatch(q.sql)
				if m == nil || strings.Trim(m[1], `"`) != c.name {
					results.failures = append(results.failures,
						fmt.Sprintf("%s %s: copies into a table outside the schema %s", c.name, q.name, c.name))
				}
				continue
			}
			if err := ownershipExplain(ctx, conn, c.role(), q.sql); err != nil {
				results.failures = append(results.failures, fmt.Sprintf("%s %s: %v", c.name, q.name, err))
			}
		}
		for _, cp := range copies {
			if len(cp.parts) != 2 || cp.parts[0] != c.name {
				results.failures = append(results.failures,
					fmt.Sprintf("%s %s: copies into %v outside the schema %s", c.name, cp.at, cp.parts, c.name))
			}
		}
	}
	return results
}

// ownershipExplain plans sql as role with an empty search_path, so a missing
// privilege or an unqualified table name fails. Nothing runs.
func ownershipExplain(ctx context.Context, conn *pgx.Conn, role, sql string) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize(), pgx.QueryExecModeSimpleProtocol); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SET LOCAL search_path = ''", pgx.QueryExecModeSimpleProtocol); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "EXPLAIN (GENERIC_PLAN)\n"+sql, pgx.QueryExecModeSimpleProtocol)
	return err
}

// ownershipSchemas lists the schemas that hold objects of the core.
func ownershipSchemas(ctx context.Context, conn *pgx.Conn) []string {
	rows, err := conn.Query(ctx, `
SELECT nspname FROM pg_catalog.pg_namespace
WHERE nspname NOT LIKE 'pg\_%' AND nspname <> 'information_schema'
ORDER BY nspname`)
	Expect(err).NotTo(HaveOccurred())
	schemas, err := pgx.CollectRows(rows, pgx.RowTo[string])
	Expect(err).NotTo(HaveOccurred())
	return schemas
}

// ownershipCatalogViolations is the catalog check of db spec §12.
func ownershipCatalogViolations(ctx context.Context, conn *pgx.Conn, caps []ownershipCapability) []string {
	var violations []string
	names := ownershipNames(caps)

	for _, schema := range ownershipSchemas(ctx, conn) {
		if schema != "public" && !slices.Contains(names, schema) {
			violations = append(violations, fmt.Sprintf("schema %s belongs to no capability", schema))
		}
	}

	rows, err := conn.Query(ctx, `
SELECT c.relname FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
  AND c.relname <> 'goose_db_version'`)
	Expect(err).NotTo(HaveOccurred())
	publicTables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	Expect(err).NotTo(HaveOccurred())
	for _, table := range publicTables {
		violations = append(violations, fmt.Sprintf("table public.%s lies in public", table))
	}

	rows, err = conn.Query(ctx, `
SELECT con.conname, sn.nspname, tn.nspname,
       con.confdeltype::text, con.confupdtype::text,
       ARRAY(SELECT a.attname::text FROM pg_catalog.pg_attribute a
             WHERE a.attrelid = con.confrelid AND a.attnum = ANY(con.confkey) ORDER BY a.attname)
FROM pg_catalog.pg_constraint con
JOIN pg_catalog.pg_class sc ON sc.oid = con.conrelid
JOIN pg_catalog.pg_namespace sn ON sn.oid = sc.relnamespace
JOIN pg_catalog.pg_class tc ON tc.oid = con.confrelid
JOIN pg_catalog.pg_namespace tn ON tn.oid = tc.relnamespace
WHERE con.contype = 'f' AND sn.nspname <> tn.nspname`)
	Expect(err).NotTo(HaveOccurred())
	defer rows.Close()
	for rows.Next() {
		var name, from, to, onDelete, onUpdate string
		var columns []string
		Expect(rows.Scan(&name, &from, &to, &onDelete, &onUpdate, &columns)).To(Succeed())
		// 'a' is NO ACTION and 'r' is RESTRICT.
		if !slices.Contains([]string{"a", "r"}, onDelete) || !slices.Contains([]string{"a", "r"}, onUpdate) {
			violations = append(violations, fmt.Sprintf("foreign key %s from %s to %s cascades", name, from, to))
		}
		if !slices.Equal(columns, []string{"id"}) {
			violations = append(violations, fmt.Sprintf("foreign key %s from %s to %s targets %v, not id", name, from, to, columns))
		}
	}
	Expect(rows.Err()).NotTo(HaveOccurred())
	return violations
}

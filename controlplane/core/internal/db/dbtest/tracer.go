package dbtest

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// pgxStatements are the first words of the statements that pgx and db send for
// transactions and settings.
var pgxStatements = map[string]bool{
	"BEGIN": true, "COMMIT": true, "ROLLBACK": true, "SAVEPOINT": true,
	"RELEASE": true, "SET": true, "SHOW": true, "DEALLOCATE": true,
}

// Tracer fails tb on any statement that is no query constant of a *.sql.go file
// below roots, no entry of db.Statements, and no transaction or setting
// statement of pgx (SPEC.md section 12, D-312).
func Tracer(tb testing.TB, roots ...string) pgx.QueryTracer {
	tb.Helper()
	allowed := map[string]bool{}
	for _, s := range db.Statements() {
		allowed[normalise(s)] = true
	}
	for _, root := range roots {
		collect(tb, root, allowed)
	}
	return &tracer{tb: tb, allowed: allowed}
}

func normalise(sql string) string { return strings.Join(strings.Fields(sql), " ") }

func collect(tb testing.TB, root string, allowed map[string]bool) {
	tb.Helper()
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".sql.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				for _, v := range spec.(*ast.ValueSpec).Values {
					lit, ok := v.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					if s, err := strconv.Unquote(lit.Value); err == nil {
						allowed[normalise(s)] = true
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		tb.Fatalf("dbtest: read query constants below %s: %v", root, err)
	}
}

type tracer struct {
	tb      testing.TB
	allowed map[string]bool
}

func (t *tracer) check(sql string) {
	t.tb.Helper()
	n := normalise(sql)
	if t.allowed[n] {
		return
	}
	first, _, _ := strings.Cut(n, " ")
	if pgxStatements[strings.ToUpper(first)] {
		return
	}
	t.tb.Errorf("dbtest: statement is no generated query and no entry of db.Statements: %s", sql)
}

func (t *tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	t.check(data.SQL)
	return ctx
}

func (*tracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (t *tracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	return ctx
}

func (t *tracer) TraceBatchQuery(_ context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	t.check(data.SQL)
}

func (*tracer) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}

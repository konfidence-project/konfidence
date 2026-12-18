package dbtest

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// txStatements are the only statements of its own that pgx v5.13.0 sends through
// the tracer for the transactions of db: the begin statements of renderBeginSQL
// (tx.go:91) for the isolations of db.InTx and db.InReadTx, then commit and rollback
// (tx.go:223, tx.go:252). db never nests a transaction, so no savepoint passes.
// db sends no SET: its settings travel in the startup message (db spec §6). pgx
// sends its ping and "deallocate all" through pgconn, which bypasses the tracer.
var txStatements = map[string]bool{
	"begin isolation level read committed":            true,
	"begin isolation level serializable":              true,
	"begin isolation level repeatable read read only": true,
	"commit":   true,
	"rollback": true,
}

// Tracer fails tb on any statement that is no query constant of a *.sql.go file
// below roots, no entry of db.Statements, and no transaction statement of pgx
// (SPEC.md section 12, D-312, D-619).
//
// Statements run on goroutines of the server, where a failure of tb panics
// outside the spec and leaves the process to hang in its drain. The tracer
// therefore only collects violations, and a cleanup on the goroutine of the
// spec reports them once the spec ends.
func Tracer(tb testing.TB, roots ...string) pgx.QueryTracer {
	tb.Helper()
	allowed := map[string]bool{}
	for _, s := range db.Statements() {
		allowed[normalise(s)] = true
	}
	for s := range txStatements {
		allowed[s] = true
	}
	for _, root := range roots {
		collect(tb, root, allowed)
	}
	t := &tracer{allowed: allowed}
	tb.Cleanup(func() {
		for _, sql := range t.violations() {
			tb.Errorf("dbtest: statement is no generated query, no entry of db.Statements, and no transaction statement of pgx: %s", sql)
		}
	})
	return t
}

// listenStatement is the LISTEN of db.Pool.Listen, which accepts only a channel
// of lowercase letters (db spec section 4, D-850).
var listenStatement = regexp.MustCompile(`^LISTEN [a-z]+$`)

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
	allowed map[string]bool // read only after Tracer returns

	mu       sync.Mutex
	rejected []string
}

func (t *tracer) check(sql string) {
	if t.allowed[normalise(sql)] || listenStatement.MatchString(normalise(sql)) {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rejected = append(t.rejected, sql)
}

func (t *tracer) violations() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.rejected...)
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

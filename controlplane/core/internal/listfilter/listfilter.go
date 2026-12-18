// Package listfilter parses the filter string of a list method into terms
// (listfilter spec, D-798). It never builds or receives SQL.
package listfilter

import (
	"fmt"
	"strings"
	"unicode/utf8"

	connect "connectrpc.com/connect/v2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

const (
	maxTerms = 8
	maxBytes = 512
)

// Ops is a set of operators that a field allows.
type Ops uint8

const (
	Equal    Ops = 1 << iota // =
	Contains                 // :
)

// Term is one field, operator, and string of an expression.
type Term struct {
	Field string
	Op    Ops    // exactly one of Equal and Contains
	Value string // unescaped
}

// Filter holds the terms of an expression.
type Filter struct {
	Terms []Term // in the order of the expression
}

// Parse reads expr and checks each term against fields.
// Its error is a Connect error for the client: invalid_argument, INVALID_REQUEST, a BadRequest on "filter".
func Parse(expr string, fields map[string]Ops) (Filter, error) {
	if len(expr) > maxBytes {
		return Filter{}, refuse(maxBytes, "expression is longer than 512 bytes")
	}
	if !utf8.ValidString(expr) {
		for i := 0; i < len(expr); {
			r, size := utf8.DecodeRuneInString(expr[i:])
			if r == utf8.RuneError && size == 1 {
				return Filter{}, refuse(i, "expression is not valid UTF-8")
			}
			i += size
		}
	}

	p := parser{s: expr}
	var f Filter
	p.skipSpace()
	if p.eof() {
		return f, nil
	}
	for {
		if len(f.Terms) == maxTerms {
			return Filter{}, refuse(p.i, "expression has more than 8 terms")
		}
		t, err := p.term(fields)
		if err != nil {
			return Filter{}, err
		}
		f.Terms = append(f.Terms, t)

		p.skipSpace()
		if p.eof() {
			return f, nil
		}
		if !strings.HasPrefix(p.s[p.i:], "AND") {
			return Filter{}, refuse(p.i, "expected AND")
		}
		p.i += len("AND")
		p.skipSpace()
		if p.eof() {
			return Filter{}, refuse(p.i, "expected a term after AND")
		}
	}
}

// Values returns the values of the exact terms of field, in order. It returns an empty slice without one.
func (f Filter) Values(field string) []string {
	return f.collect(field, Equal, func(v string) string { return v })
}

// Patterns returns a LIKE pattern for each substring term of field, in order.
// It returns an empty slice without one.
func (f Filter) Patterns(field string) []string {
	// The query lowers both sides, so the case of the value stays as sent.
	escaper := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return f.collect(field, Contains, func(v string) string { return "%" + escaper.Replace(v) + "%" })
}

func (f Filter) collect(field string, op Ops, conv func(string) string) []string {
	out := []string{}
	for _, t := range f.Terms {
		if t.Field == field && t.Op == op {
			out = append(out, conv(t.Value))
		}
	}
	return out
}

type parser struct {
	s string
	i int
}

func (p *parser) eof() bool { return p.i >= len(p.s) }

func (p *parser) skipSpace() {
	for !p.eof() {
		switch p.s[p.i] {
		case ' ', '\t', '\r', '\n':
			p.i++
		default:
			return
		}
	}
}

func (p *parser) term(fields map[string]Ops) (Term, error) {
	start := p.i
	for !p.eof() && (p.s[p.i] >= 'a' && p.s[p.i] <= 'z' || p.s[p.i] == '_') {
		p.i++
	}
	if p.i == start {
		return Term{}, refuse(start, "expected a field name")
	}
	field := p.s[start:p.i]

	p.skipSpace()
	if p.eof() {
		return Term{}, refuse(p.i, "expected = or :")
	}
	var op Ops
	opAt := p.i
	switch p.s[p.i] {
	case '=':
		op = Equal
	case ':':
		op = Contains
	default:
		return Term{}, refuse(p.i, "expected = or :")
	}
	p.i++

	p.skipSpace()
	value, err := p.str()
	if err != nil {
		return Term{}, err
	}

	// Field checks come after the syntax, so a broken expression reports its first broken byte.
	allowed, ok := fields[field]
	if !ok {
		return Term{}, refuse(start, "unknown field")
	}
	if allowed&op == 0 {
		return Term{}, refuse(opAt, "operator is not allowed for this field")
	}
	return Term{Field: field, Op: op, Value: value}, nil
}

func (p *parser) str() (string, error) {
	if p.eof() || p.s[p.i] != '"' {
		return "", refuse(p.i, `expected a string in double quotes`)
	}
	open := p.i
	p.i++
	var b strings.Builder
	for !p.eof() {
		switch c := p.s[p.i]; c {
		case '"':
			p.i++
			return b.String(), nil
		case '\\':
			if p.i+1 >= len(p.s) || (p.s[p.i+1] != '"' && p.s[p.i+1] != '\\') {
				return "", refuse(p.i, `only \" and \\ are escapes`)
			}
			b.WriteByte(p.s[p.i+1])
			p.i += 2
		default:
			b.WriteByte(c)
			p.i++
		}
	}
	return "", refuse(open, "string is not closed")
}

// refuse names the problem and the byte offset, never a value, because a value may hold an address.
func refuse(offset int, problem string) error {
	bad := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{
		Field:       "filter",
		Description: fmt.Sprintf("%s at byte %d", problem, offset),
	}}}
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "filter is invalid", bad)
}

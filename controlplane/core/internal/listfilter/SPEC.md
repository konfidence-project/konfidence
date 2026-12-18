# List filter specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-188, D-537, D-798
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The package `listfilter` parses the `filter` string of a list method into terms (D-798).
The owner of each list turns those terms into arguments of its own generated SQL.
Engineers and AI agents read this spec before they add a filter to a list method.
The package `konfidence.cloud/controlplane/core/internal/listfilter` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/listfilter`.
"An owner" means the package that serves a list method and owns its query, such as `project` or `member`.
"A client" means the UI, the Terraform provider, or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Expression | The value of the `filter` field of a list request. |
| Term | One `field` `operator` `string` triple of an expression. |
| Field | A name that the list method declares, such as `text` or `role`. |
| Exact match | The operator `=`: the value equals the column. |
| Substring match | The operator `:`: the column holds the value, without regard to case. |

## 3. The owner parses, then passes arrays to its query

```text
ListMembers(filter: 'text : "jo" AND role = "developer"')
  │
  ▼ listfilter.Parse(expr, {"text": Contains, "role": Equal})
Filter{ text : "jo", role = "developer" }   or   invalid_argument, BadRequest on "filter"
  │
  ▼ owner: Patterns("text") → ["%jo%"], Values("role") → ["developer"]
sqlc query with @text_patterns::text[] and @roles::text[]
```

- `listfilter` MUST NOT build, return, or receive SQL text.
- `listfilter` MUST own no table and no schema (db spec §7).
- An owner MUST pass every value of a filter as a query argument. No package builds SQL from an expression (design sheet §6).

## 4. The grammar has two operators and one conjunction

```text
filter = [ term { "AND" term } ]
term   = field ( "=" | ":" ) string
field  = 1*( "a"…"z" | "_" )
string = '"' { any character but '"' and '\', or '\"' or '\\' } '"'
```

| Rule | Value |
| --- | --- |
| whitespace | space, tab, CR, and LF, free between tokens |
| conjunction | `AND` in upper case only. `and` is an error. |
| escapes | `\"` and `\\` only. Any other backslash is an error. |
| encoding | valid UTF-8 |
| most terms | 8 |
| most bytes | 512, counted on the whole expression |

- An empty expression, or one of whitespace only, MUST yield a filter without terms.
- An empty string, such as `text : ""`, MUST be valid. It matches every row.
- The same field MAY appear in several terms. Every term MUST hold, because terms join with `AND`.
- `OR`, `NOT`, brackets, and comparisons MUST fail as broken expressions (D-798).

## 5. Parse checks the fields of the list method

```go
// Ops is a set of operators that a field allows.
type Ops uint8

const (
	Equal    Ops = 1 << iota // =
	Contains                 // :
)

type Term struct {
	Field string
	Op    Ops    // exactly one of Equal and Contains
	Value string // unescaped
}

type Filter struct {
	Terms []Term // in the order of the expression
}

// Parse reads expr and checks each term against fields.
// Its error is a Connect error for the client: invalid_argument, INVALID_REQUEST, a BadRequest on "filter".
func Parse(expr string, fields map[string]Ops) (Filter, error)

// Values returns the values of the exact terms of field, in order. It returns an empty slice without one.
func (f Filter) Values(field string) []string

// Patterns returns a LIKE pattern for each substring term of field, in order.
// It returns an empty slice without one.
func (f Filter) Patterns(field string) []string
```

- `Parse` MUST refuse a field that `fields` lacks.
- `Parse` MUST refuse an operator that `fields` does not allow for the field.
- `Parse` MUST refuse a broken expression and an expression above a limit of section 4.
- Each refusal MUST answer `invalid_argument` with `INVALID_REQUEST` (public API §10).
- The `BadRequest` MUST hold one field violation on `filter`. Its description names the problem and the byte offset.
- The description MUST NOT repeat the value of a string, because a value may hold an address.
- `Parse` MUST build its error through `internal/apierror`. The handler passes it on unchanged.
- `Patterns` MUST escape `\`, `%`, and `_` with a backslash, then wrap the value in `%`.
- `Patterns` MUST NOT change the case of the value. The query lowers both sides (section 6).

## 6. The owner maps a filter to arrays that every query reads the same way

- An owner MUST pass `Values(field)` as one `text[]` argument and compare with `= ALL(@values)`.
- An owner MUST pass `Patterns(field)` as one `text[]` argument and compare with `LIKE ALL`.
- The substring match MUST apply PostgreSQL `lower` to the column and to each pattern.
  Unicode simple case folding then decides case for both sides (design sheet §6).
- `ALL` over an empty array is true. A field without a term therefore filters nothing.
- An owner MUST map a field to its columns in its own SQL. `text` MAY cover several columns, such as name and address.
- An owner MUST check a value that names a closed set, such as a role. An unknown value answers `INVALID_REQUEST` on `filter`.
- An owner MUST bind the expression into its page token. A token with another filter answers `INVALID_REQUEST` (public API §7).
  Its `BadRequest` violation MUST name the field `page_token`.
- `total_size` MUST count the rows that match the filter (D-537).

```sql
-- name: ListProjects :many  (the shape of an owner query)
SELECT id, organisation_id, name, description, created_at, version
FROM project.project
WHERE organisation_id = @organisation_id
  AND lower(name) LIKE ALL (SELECT lower(p) FROM unnest(@text_patterns::text[]) p)
ORDER BY name, id;
```

Each list method of P4b names its fields in its own spec (D-798):

| Method | Fields | Spec |
| --- | --- | --- |
| `ListProjects` | `text :` (name) | project spec §6 |
| `ListMembers` | `text :` (name or address), `role =` (organisation role, or `none`) | member spec |
| `ListInvites` | `text :` (address), `project_id =` | member spec |
| `ListBindings` | `text :`, `role =` | binding spec |

## 7. Conformance is tested through the public API and one suite

The suite of `listfilter` runs without a database. The list methods test the SQL side.

| Outcome | Test |
| --- | --- |
| a person searches the members by part of a name | list with `text : "JO"`, expect "Jonas" and "Johanna", not "Mara" |
| two terms narrow the list | list with `text : "jo" AND role = "developer"`, expect only the developer Jonas |
| a search for `%` finds only a literal `%` | list projects with `text : "50%"`, expect "50% rollout" and not "500 users" |
| a search for `_` finds only a literal `_` | list projects with `text : "a_b"`, expect "a_b" and not "axb" |
| a quote inside a value works | list with `text : "say \"hi\""`, expect the project named `say "hi"` |
| an unknown field names the problem | list with `colour = "red"`, expect `INVALID_REQUEST` with a violation on `filter` |
| a wrong operator is refused | list projects with `text = "pay"`, expect `INVALID_REQUEST` on `filter` |
| a lower-case `and` is refused | list with `text : "a" and text : "b"`, expect `INVALID_REQUEST` on `filter` |
| `OR` is refused | list with `text : "a" OR text : "b"`, expect `INVALID_REQUEST` on `filter` |
| nine terms are refused | list with 9 terms, expect `INVALID_REQUEST` on `filter` |
| an expression of 513 bytes is refused | expect `INVALID_REQUEST` on `filter` |
| a page token works only with its filter | page with one filter, send the token with another, expect `INVALID_REQUEST` |
| the error repeats no searched address | filter with `mail = "jo@example.com"`, expect no address in the description |

## 8. A filter changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a field to a list method | yes | Add it to the map of `Parse`, the query, and the spec of the method. |
| Allow a second operator on a field | yes | Old expressions stay valid. |
| Remove a field or an operator | no | Clients that send it fail. Announce it first, as for a tightened rule (public API §15). |
| Raise a limit | yes | Old expressions stay valid. |
| Lower a limit | no | Treat it as a tightened rule. |

## 9. Version 0.1.0 does not cover these cases

- `OR`, `NOT`, brackets, and comparisons such as `<` (D-798).
- Filters on numbers, times, or booleans. Every value is a string.
- A chosen order. The order stays fixed per method (D-798).
- An index for substring matches, such as `pg_trgm`. Lists stay small in P4b.

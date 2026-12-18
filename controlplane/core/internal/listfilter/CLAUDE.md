# controlplane/core/internal/listfilter

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `Parse(expr, fields)` turns a `filter` into terms. It never builds or receives SQL.
- Terms are `field = "value"` or `field : "text"`, joined by upper-case `AND`. At most 8 terms and 512 bytes.
- Every refusal answers `INVALID_REQUEST` with a `BadRequest` on `filter`. Pass the error of `Parse` on unchanged.
- Pass `Values` as a `text[]` with `= ALL`, and `Patterns` as a `text[]` with `LIKE ALL` and `lower` on both sides.
- `Patterns` escapes `\`, `%`, and `_`. Never put a value of a filter into SQL text.
- Bind the expression into the page token of the list.
- Each list method names its fields in its own spec.

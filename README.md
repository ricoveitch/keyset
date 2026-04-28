# keyset

Keyset pagination generates the `WHERE` predicate and `ORDER BY` clause for cursor-based ("keyset") pagination. This library handles every combination of ASC/DESC, NULLS FIRST/LAST, and null cursor values so you don't have to.

> **Supported databases:** PostgreSQL only at this time.

## Quickstart

```go
import "github.com/ricoveitch/keyset"

p, err := keyset.NewPaginator(keyset.Config{
    Columns: []keyset.Column{
        {Name: "created_at", Dir: keyset.DirDesc, Nulls: keyset.NullsLast},
        {Name: "id",         Dir: keyset.DirDesc, Nulls: keyset.NullsLast},
    },
    Placeholder: keyset.NewPostgresPlaceholder(0),
})
if err != nil {
    // invalid column spec or nil placeholder
}

// First page — pass no cursor values.
page, err := p.Build(keyset.PageArgs{
    Direction: keyset.Forward,
})

// Subsequent pages — pass cursor values from the last row.
page, err = p.Build(keyset.PageArgs{
    CursorValues: []any{lastRow.CreatedAt, lastRow.ID},
    Direction:    keyset.Forward,
})

// page.Cursor  — parenthesized WHERE predicate (empty string on first page)
// page.Args    — placeholder values in order
// page.OrderBy — ORDER BY clause body
```

If the sort columns change per request (e.g. client-driven sort params) and there's no paginator to reuse, use the standalone `Build`:

```go
page, err := keyset.Build(keyset.Config{
    Columns: cols,
    Placeholder: keyset.NewPostgresPlaceholder(0),
}, keyset.PageArgs{
    CursorValues: []any{lastRow.CreatedAt, lastRow.ID},
    Direction:    keyset.Forward,
})
```

## Integration examples

### squirrel

```go
qb := sq.Select("*").From("posts").OrderBy(page.OrderBy).Limit(uint64(limit))
if page.Cursor != "" {
    qb = qb.Where(sq.Expr(page.Cursor, page.Args...))
}
sql, args, err := qb.ToSql()
```

### sqlx

```go
query := fmt.Sprintf("SELECT * FROM posts")
args := page.Args
if page.Cursor != "" {
    query += " WHERE " + page.Cursor
}
query += " ORDER BY " + page.OrderBy
query += fmt.Sprintf(" LIMIT $%d", len(args)+1)
args = append(args, limit)

var rows []Post
err := db.SelectContext(ctx, &rows, query, args...)
```

### database/sql

```go
query := "SELECT * FROM posts"
args := page.Args
if page.Cursor != "" {
    query += " WHERE " + page.Cursor
}
query += " ORDER BY " + page.OrderBy
query += fmt.Sprintf(" LIMIT $%d", len(args)+1)
args = append(args, limit)

rows, err := db.QueryContext(ctx, query, args...)
```

### Argument offset

If your query already has placeholders before the keyset args, pass the number of already-consumed placeholders to `NewPostgresPlaceholder` so the generated `$N` values don't collide:

```go
p, err := keyset.NewPaginator(keyset.Config{
    Columns:     cols,
    Placeholder: keyset.NewPostgresPlaceholder(2), // e.g. two WHERE args already in the query
})
```

## Backward paging

Set `Direction: keyset.Backward` to fetch the previous page. The library flips the sort direction and nulls position internally, so the ORDER BY it returns is already correct for fetching rows before the cursor. **The returned rows will be in reverse order — reverse them in memory before returning to the caller.**

```go
page, err := p.Build(keyset.PageArgs{
    CursorValues: []any{firstRow.CreatedAt, firstRow.ID},
    Direction:    keyset.Backward,
})
// ... execute query, then:
slices.Reverse(rows)
```

## Cursor encoding

Encoding and decoding cursor values is out of scope for this library. The library works with raw Go values (`[]any`) and raw SQL — it has no opinion on how you serialize a cursor for a client. Common approaches:

- **JSON + base64**: simple, human-readable when decoded, easy to inspect.
- **Protobuf**: compact binary, schema-enforced, good for high-volume APIs.
- **JWT**: signed, prevents clients from tampering with cursor values.

Whatever encoding you choose, make sure you preserve Go `nil` vs a zero value — `keyset` treats `nil` as SQL NULL.

## Warnings

**Tiebreaker column must be unique and non-null.** The last column in your sort spec must uniquely identify a row (typically a primary key) and must never be NULL. If it isn't unique, rows at page boundaries can be skipped or repeated. If it is nullable, the generated predicate will be incorrect.

> **Typed nil vs untyped nil.** If you hold a cursor value as a typed pointer (`*time.Time`, `*int64`, etc.), check whether the pointer is nil before putting it in `CursorValues`. A typed nil (`(*time.Time)(nil)`) is not `== nil` in an `any` slot and will not be treated as SQL NULL. Unwrap it first:
>
> ```go
> var v any
> if myTypedPtr != nil {
>     v = *myTypedPtr
> }
> cursorValues = append(cursorValues, v)
> ```

## Roadmap

- **MySQL support** — add a `PlaceholderMySQL` implementation using positional `?` placeholders + handling nulls.
- **Query builder integrations** — first-class helpers for squirrel, goqu, and similar builders so keyset results slot in without manual `Expr` wiring.
- **ORM integrations** — adapters for GORM and sqlx to apply cursor predicates and ordering through their native APIs.

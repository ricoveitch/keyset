package keyset

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrEmptyColumns         = errors.New("keyset: columns must not be empty")
	ErrEmptyColumnName      = errors.New("keyset: column name must not be empty")
	ErrInvalidDir           = errors.New("keyset: invalid Direction value")
	ErrInvalidNulls         = errors.New("keyset: invalid NullsPosition value")
	ErrInvalidPageDir       = errors.New("keyset: invalid PageDirection value")
	ErrArityMismatch        = errors.New("keyset: cursor values length must match columns length")
	ErrEmptyPlaceholderFunc = errors.New("keyset: invalid placeholder func")
)

// Direction is the sort direction for a column.
type Direction string

const (
	DirAsc  Direction = "ASC"
	DirDesc Direction = "DESC"
)

// NullsPosition controls where NULLs sort relative to non-nulls.
type NullsPosition string

const (
	NullsFirst NullsPosition = "FIRST"
	NullsLast  NullsPosition = "LAST"
)

// PageDirection controls whether the caller wants the next or previous page.
type PageDirection int

const (
	Forward PageDirection = iota + 1
	Backward
)

// Column is a single sort key in the paginator's spec.
type Column struct {
	// Name is treated as a raw SQL expression and emitted verbatim in both the
	// predicate and ORDER BY. A bare column name (e.g. "created_at") is the
	// common case. Expressions are supported (e.g. "LOWER(name)",
	// "t.created_at", "coalesce(score, 0)") but the caller is responsible for
	// ensuring the expression is deterministic, produces a stable total order,
	// and is safe to embed without quoting. Validated only for non-emptiness.
	Name  string
	Dir   Direction
	Nulls NullsPosition
}

type Placeholder interface {
	// Next returns the next bind parameter placeholder. Called once for each value in PageArgs.CursorValues in order.
	Next() string
}

// PlaceholderPostgres represents a positional parameter placeholder for postgres
type PlaceholderPostgres struct {
	pos int
}

func NewPostgresPlaceholder(argOffset int) *PlaceholderPostgres {
	return &PlaceholderPostgres{pos: argOffset}
}

func (p *PlaceholderPostgres) Next() string {
	p.pos++

	return fmt.Sprintf("$%d", p.pos)
}

type Config struct {
	// An ordered list of columns to sort by. Together they must uniquely identify a resulting row.
	Columns     []Column
	Placeholder Placeholder
}

// Paginator holds the immutable sort spec. Safe for concurrent Build calls.
type Paginator struct {
	columns     []Column
	placeholder Placeholder
}

// PageArgs carries the per-call inputs to Build.
type PageArgs struct {
	CursorValues []any // nil/empty => first page; nil entry => SQL NULL
	Direction    PageDirection
}

// Page is the output of Build.
type Page struct {
	Cursor  string // parenthesized WHERE predicate, no WHERE keyword; "" on first page
	Args    []any
	OrderBy string // ORDER BY clause body, no ORDER BY keyword
}

// NewPaginator constructs and validates a Paginator. Use this when the same
// sort spec is reused across many PageArgs so validation runs once.
func NewPaginator(args Config) (*Paginator, error) {
	if err := validateColumns(args.Columns); err != nil {
		return nil, err
	}

	if args.Placeholder == nil {
		return nil, ErrEmptyPlaceholderFunc
	}

	return &Paginator{columns: args.Columns, placeholder: args.Placeholder}, nil
}

func validateColumns(cols []Column) error {
	if len(cols) == 0 {
		return ErrEmptyColumns
	}

	for _, c := range cols {
		if c.Name == "" {
			return ErrEmptyColumnName
		}

		if c.Dir != DirAsc && c.Dir != DirDesc {
			return ErrInvalidDir
		}

		if c.Nulls != NullsFirst && c.Nulls != NullsLast {
			return ErrInvalidNulls
		}
	}

	return nil
}

// Build is the one-shot equivalent of NewPaginator(config).Build(pa). Use this
// when the config is derived per PageArgs (e.g. a client-driven sort param) and
// there's no Paginator to reuse.
func Build(c Config, pa PageArgs) (Page, error) {
	p, err := NewPaginator(c)
	if err != nil {
		return Page{}, err
	}

	return p.Build(pa)
}

// Build translates a PageArgs into a Page using the paginator's sort and placeholder spec.
func (p *Paginator) Build(pa PageArgs) (Page, error) {
	if pa.Direction != Forward && pa.Direction != Backward {
		return Page{}, ErrInvalidPageDir
	}

	if len(pa.CursorValues) != 0 && len(pa.CursorValues) != len(p.columns) {
		return Page{}, fmt.Errorf("%w: got %d, want %d", ErrArityMismatch, len(pa.CursorValues), len(p.columns))
	}

	effectiveCols := effectiveColumns(p.columns, pa.Direction)

	page := Page{OrderBy: buildOrderBy(effectiveCols)}

	if len(pa.CursorValues) == 0 {
		return page, nil
	}

	predicate, args := buildPredicate(effectiveCols, pa.CursorValues, p.placeholder)
	page.Cursor = predicate
	page.Args = args

	return page, nil
}

// effectiveColumns returns columns with direction/nulls flipped for backward paging.
func effectiveColumns(cols []Column, dir PageDirection) []Column {
	if dir == Forward {
		return cols
	}

	flipped := make([]Column, len(cols))
	for i, c := range cols {
		flipped[i] = Column{
			Name:  c.Name,
			Dir:   c.Dir.flip(),
			Nulls: c.Nulls.flip(),
		}
	}

	return flipped
}

func (d Direction) flip() Direction {
	if d == DirAsc {
		return DirDesc
	}

	return DirAsc
}

func (n NullsPosition) flip() NullsPosition {
	if n == NullsFirst {
		return NullsLast
	}

	return NullsFirst
}

func buildOrderBy(cols []Column) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = c.Name + " " + string(c.Dir) + " NULLS " + string(c.Nulls)
	}

	return strings.Join(parts, ", ")
}

// buildPredicate generates the parenthesized WHERE predicate for keyset pagination.
//
// Each "row" in the OR chain corresponds to one prefix of the sort key being equal,
// with the next column advancing. Each non-null cursor value is assigned exactly one placeholder
// and reused across all branches that reference it.
func buildPredicate(cols []Column, vals []any, ph Placeholder) (string, []any) {
	// Pre-assign one placeholder per non-null value; nil values get "".
	placeholders := make([]string, len(vals))
	args := make([]any, 0)

	for i, v := range vals {
		if v != nil {
			placeholders[i] = ph.Next()

			args = append(args, v)
		}
	}

	var branches []string

	for i := range cols {
		var parts []string

		// Equality conditions for cols[0..i-1].
		for j := range i {
			if vals[j] == nil {
				parts = append(parts, cols[j].Name+" IS NULL")
			} else {
				parts = append(parts, cols[j].Name+" = "+placeholders[j])
			}
		}

		// Advance condition for column i.
		advance := ""

		var advHasOR bool

		if vals[i] == nil {
			advance = advanceCondNull(cols[i])
		} else {
			advance, advHasOR = advanceCondNonNull(cols[i], placeholders[i])
		}

		if advance == "" {
			continue
		}

		// When advance contains OR and sits alongside equality parts, wrap it so
		// the OR doesn't leak across the AND.
		// e.g. parts=["A = $1"], advance="B > $2 OR B IS NULL"
		// 		=> "(A = $1 AND (B > $2 OR B IS NULL))"
		advPart := advance
		if advHasOR && len(parts) > 0 {
			advPart = "(" + advance + ")"
		}

		parts = append(parts, advPart)
		branches = append(branches, strings.Join(parts, " AND "))
	}

	switch len(branches) {
	case 0:
		return "", args
	case 1:
		return "(" + branches[0] + ")", args
	default:
		wrapped := make([]string, len(branches))
		for i, b := range branches {
			wrapped[i] = "(" + b + ")"
		}

		return "(" + strings.Join(wrapped, " OR ") + ")", args
	}
}

func advanceCondNonNull(col Column, p string) (string, bool) {
	if col.Dir == DirAsc && col.Nulls == NullsLast {
		return fmt.Sprintf("%s > %s OR %s IS NULL", col.Name, p, col.Name), true
	}

	if col.Dir == DirAsc && col.Nulls == NullsFirst {
		return fmt.Sprintf("%s > %s", col.Name, p), false
	}

	if col.Dir == DirDesc && col.Nulls == NullsLast {
		return fmt.Sprintf("%s < %s OR %s IS NULL", col.Name, p, col.Name), true
	}

	return fmt.Sprintf("%s < %s", col.Name, p), false
}

func advanceCondNull(col Column) string {
	if col.Dir == DirAsc && col.Nulls == NullsLast {
		return ""
	}

	if col.Dir == DirAsc && col.Nulls == NullsFirst {
		return col.Name + " IS NOT NULL"
	}

	if col.Dir == DirDesc && col.Nulls == NullsLast {
		return ""
	}

	return col.Name + " IS NOT NULL"
}

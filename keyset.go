package keyset

import (
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors returned by NewPaginator and Build.
var (
	ErrEmptyColumns     = errors.New("keyset: columns must not be empty")
	ErrEmptyColumnName  = errors.New("keyset: column name must not be empty")
	ErrInvalidDir       = errors.New("keyset: invalid Direction value")
	ErrInvalidNulls     = errors.New("keyset: invalid NullsPosition value")
	ErrInvalidPageDir   = errors.New("keyset: invalid PageDirection value")
	ErrNonPositiveLimit = errors.New("keyset: limit must be positive")
	ErrArityMismatch    = errors.New("keyset: cursor values length must match columns length")
	ErrNegativeOffset   = errors.New("keyset: ArgOffset must not be negative")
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
	Name  string // raw SQL expression, emitted verbatim
	Dir   Direction
	Nulls NullsPosition
}

// Paginator holds the immutable sort spec and page size. Safe for concurrent Build calls.
type Paginator struct {
	columns []Column
	limit   int
}

// Request carries the per-call inputs to Build.
type Request struct {
	CursorValues []any // nil/empty => first page; nil entry => SQL NULL
	Direction    PageDirection
	ArgOffset    int // placeholders already consumed upstream
}

// Page is the output of Build.
type Page struct {
	Cursor  string // parenthesized WHERE predicate, no WHERE keyword; "" on first page
	Args    []any
	OrderBy string // ORDER BY clause body, no ORDER BY keyword
	Limit   int
}

// NewPaginator constructs and validates a Paginator.
func NewPaginator(cols []Column, limit int) (*Paginator, error) {
	if len(cols) == 0 {
		return nil, ErrEmptyColumns
	}

	for _, c := range cols {
		if c.Name == "" {
			return nil, ErrEmptyColumnName
		}

		if c.Dir != DirAsc && c.Dir != DirDesc {
			return nil, ErrInvalidDir
		}

		if c.Nulls != NullsFirst && c.Nulls != NullsLast {
			return nil, ErrInvalidNulls
		}
	}

	if limit <= 0 {
		return nil, ErrNonPositiveLimit
	}

	return &Paginator{columns: cols, limit: limit}, nil
}

// Build translates a Request into a Page using the paginator's sort spec.
func (p *Paginator) Build(r Request) (Page, error) {
	if r.Direction != Forward && r.Direction != Backward {
		return Page{}, ErrInvalidPageDir
	}

	if r.ArgOffset < 0 {
		return Page{}, ErrNegativeOffset
	}

	if len(r.CursorValues) != 0 && len(r.CursorValues) != len(p.columns) {
		return Page{}, fmt.Errorf("%w: got %d, want %d", ErrArityMismatch, len(r.CursorValues), len(p.columns))
	}

	effectiveCols := effectiveColumns(p.columns, r.Direction)

	page := Page{
		OrderBy: buildOrderBy(effectiveCols),
		Limit:   p.limit,
	}

	if len(r.CursorValues) == 0 {
		return page, nil
	}

	predicate, args := buildPredicate(effectiveCols, r.CursorValues, r.ArgOffset)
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
// It implements the tuple-comparison logic from page-combos.md. Each "row" in the
// OR chain corresponds to one prefix of the sort key being equal, with the next
// column advancing.
func buildPredicate(cols []Column, vals []any, offset int) (string, []any) {
	type branch struct {
		sql   string
		hasOR bool // true when the branch contains OR (needs parens when joined with siblings)
	}

	args := make([]any, 0)
	branches := make([]branch, 0)

	argIdx := offset + 1

	for i := range cols {
		var parts []string

		// Equality conditions for cols[0..i-1].
		for j := range i {
			col := cols[j]
			val := vals[j]

			if val == nil {
				parts = append(parts, col.Name+" IS NULL")
			} else {
				parts = append(parts, fmt.Sprintf("%s = $%d", col.Name, argIdx))
				args = append(args, val)
				argIdx++
			}
		}

		// Advance condition for column i.
		col := cols[i]
		val := vals[i]

		advance, advHasOR := advanceCond(col, val, argIdx)
		if val != nil {
			args = append(args, val)
			argIdx++
		}

		if advance == "" {
			continue
		}

		parts = append(parts, advance)
		sql := strings.Join(parts, " AND ")
		branchHasOR := len(parts) == 1 && advHasOR // multi-part branches use AND; no OR unless single-part advance has one

		branches = append(branches, branch{sql: sql, hasOR: branchHasOR})
	}

	if len(branches) == 0 {
		return "", args
	}

	// Single branch: wrap once and done.
	if len(branches) == 1 {
		b := branches[0]
		if b.hasOR {
			return "(" + b.sql + ")", args
		}

		return "(" + b.sql + ")", args
	}

	// Multiple branches: each branch that contains OR needs its own parens so
	// it doesn't bleed into adjacent top-level OR terms.
	parts := make([]string, len(branches))
	for i, b := range branches {
		if b.hasOR {
			parts[i] = "(" + b.sql + ")"
		} else {
			parts[i] = b.sql
		}
	}

	return "(" + strings.Join(parts, " OR ") + ")", args
}

// advanceCond returns the SQL advance expression for one column and whether it contains OR.
// Returns ("", false) when no rows can sort past val under the given direction/nulls combo.
// When val is non-nil, the caller must append val to args right after calling this.
func advanceCond(col Column, val any, argIdx int) (string, bool) {
	if val == nil {
		s := advanceCondNull(col)

		return s, false
	}

	return advanceCondNonNull(col, argIdx)
}

func advanceCondNonNull(col Column, argIdx int) (string, bool) {
	p := fmt.Sprintf("$%d", argIdx)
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

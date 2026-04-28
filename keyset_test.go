package keyset

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuild_SingleColumnForward(t *testing.T) {
	p, err := NewPaginator(Config{
		Columns:     []Column{{Name: "A", Dir: DirAsc, Nulls: NullsLast}},
		Placeholder: NewPostgresPlaceholder(0),
	})
	require.NoError(t, err)

	t.Run("first page", func(t *testing.T) {
		page, err := p.Build(PageArgs{Direction: Forward})
		require.NoError(t, err)
		assert.Equal(t, "", page.Cursor)
		assert.Empty(t, page.Args)
		assert.Equal(t, "A ASC NULLS LAST", page.OrderBy)
	})

	t.Run("non-null cursor value", func(t *testing.T) {
		page, err := p.Build(PageArgs{
			CursorValues: []any{"foo"},
			Direction:    Forward,
		})
		require.NoError(t, err)
		assert.Equal(t, "(A > $1 OR A IS NULL)", page.Cursor)
		assert.Equal(t, []any{"foo"}, page.Args)
		assert.Equal(t, "A ASC NULLS LAST", page.OrderBy)
	})
}

func TestBuild_ForwardUniformCombos(t *testing.T) {
	tests := []struct {
		name       string
		cols       []Column
		vals       []any
		wantCursor string
		wantArgs   []any
	}{
		// ASC NULLS LAST — tiebreaker C is ASC NULLS FIRST so its advance is a clean ">".
		{
			name: "ASC NULLS LAST / all non-null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsLast},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{"a", "b", "c"},
			wantCursor: "((A > $1 OR A IS NULL) OR (A = $1 AND (B > $2 OR B IS NULL)) OR (A = $1 AND B = $2 AND C > $3))",
			wantArgs:   []any{"a", "b", "c"},
		},
		{
			name: "ASC NULLS LAST / first col null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsLast},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{nil, "b", "c"},
			wantCursor: "((A IS NULL AND (B > $1 OR B IS NULL)) OR (A IS NULL AND B = $1 AND C > $2))",
			wantArgs:   []any{"b", "c"},
		},
		{
			name: "ASC NULLS LAST / middle col null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsLast},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{"a", nil, "c"},
			wantCursor: "((A > $1 OR A IS NULL) OR (A = $1 AND B IS NULL AND C > $2))",
			wantArgs:   []any{"a", "c"},
		},
		{
			name: "ASC NULLS LAST / first two cols null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsLast},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{nil, nil, "c"},
			wantCursor: "(A IS NULL AND B IS NULL AND C > $1)",
			wantArgs:   []any{"c"},
		},

		// ASC NULLS FIRST — all three columns share the same combo.
		{
			name: "ASC NULLS FIRST / all non-null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{"a", "b", "c"},
			wantCursor: "((A > $1) OR (A = $1 AND B > $2) OR (A = $1 AND B = $2 AND C > $3))",
			wantArgs:   []any{"a", "b", "c"},
		},
		{
			name: "ASC NULLS FIRST / first col null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{nil, "b", "c"},
			wantCursor: "((A IS NOT NULL) OR (A IS NULL AND B > $1) OR (A IS NULL AND B = $1 AND C > $2))",
			wantArgs:   []any{"b", "c"},
		},
		{
			name: "ASC NULLS FIRST / middle col null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{"a", nil, "c"},
			wantCursor: "((A > $1) OR (A = $1 AND B IS NOT NULL) OR (A = $1 AND B IS NULL AND C > $2))",
			wantArgs:   []any{"a", "c"},
		},
		{
			name: "ASC NULLS FIRST / first two cols null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{nil, nil, "c"},
			wantCursor: "((A IS NOT NULL) OR (A IS NULL AND B IS NOT NULL) OR (A IS NULL AND B IS NULL AND C > $1))",
			wantArgs:   []any{"c"},
		},

		// DESC NULLS LAST — tiebreaker C is DESC NULLS FIRST so its advance is a clean "<".
		{
			name: "DESC NULLS LAST / all non-null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsLast},
				{Name: "B", Dir: DirDesc, Nulls: NullsLast},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{"a", "b", "c"},
			wantCursor: "((A < $1 OR A IS NULL) OR (A = $1 AND (B < $2 OR B IS NULL)) OR (A = $1 AND B = $2 AND C < $3))",
			wantArgs:   []any{"a", "b", "c"},
		},
		{
			name: "DESC NULLS LAST / first col null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsLast},
				{Name: "B", Dir: DirDesc, Nulls: NullsLast},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{nil, "b", "c"},
			wantCursor: "((A IS NULL AND (B < $1 OR B IS NULL)) OR (A IS NULL AND B = $1 AND C < $2))",
			wantArgs:   []any{"b", "c"},
		},
		{
			name: "DESC NULLS LAST / middle col null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsLast},
				{Name: "B", Dir: DirDesc, Nulls: NullsLast},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{"a", nil, "c"},
			wantCursor: "((A < $1 OR A IS NULL) OR (A = $1 AND B IS NULL AND C < $2))",
			wantArgs:   []any{"a", "c"},
		},
		{
			name: "DESC NULLS LAST / first two cols null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsLast},
				{Name: "B", Dir: DirDesc, Nulls: NullsLast},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{nil, nil, "c"},
			wantCursor: "(A IS NULL AND B IS NULL AND C < $1)",
			wantArgs:   []any{"c"},
		},

		// DESC NULLS FIRST — all three columns share the same combo.
		{
			name: "DESC NULLS FIRST / all non-null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{"a", "b", "c"},
			wantCursor: "((A < $1) OR (A = $1 AND B < $2) OR (A = $1 AND B = $2 AND C < $3))",
			wantArgs:   []any{"a", "b", "c"},
		},
		{
			name: "DESC NULLS FIRST / first col null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{nil, "b", "c"},
			wantCursor: "((A IS NOT NULL) OR (A IS NULL AND B < $1) OR (A IS NULL AND B = $1 AND C < $2))",
			wantArgs:   []any{"b", "c"},
		},
		{
			name: "DESC NULLS FIRST / middle col null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{"a", nil, "c"},
			wantCursor: "((A < $1) OR (A = $1 AND B IS NOT NULL) OR (A = $1 AND B IS NULL AND C < $2))",
			wantArgs:   []any{"a", "c"},
		},
		{
			name: "DESC NULLS FIRST / first two cols null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
			},
			vals:       []any{nil, nil, "c"},
			wantCursor: "((A IS NOT NULL) OR (A IS NULL AND B IS NOT NULL) OR (A IS NULL AND B IS NULL AND C < $1))",
			wantArgs:   []any{"c"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := NewPaginator(Config{Columns: tc.cols, Placeholder: NewPostgresPlaceholder(0)})
			require.NoError(t, err)

			page, err := p.Build(PageArgs{CursorValues: tc.vals, Direction: Forward})
			require.NoError(t, err)

			assert.Equal(t, tc.wantCursor, page.Cursor)
			assert.Equal(t, tc.wantArgs, page.Args)
		})
	}
}

func TestBuild_ForwardMixedColumn(t *testing.T) {
	tests := []struct {
		name        string
		cols        []Column
		vals        []any
		wantCursor  string
		wantArgs    []any
		wantOrderBy string
	}{
		{
			name: "2 cols ASC NULLS FIRST + ASC NULLS LAST",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirAsc, Nulls: NullsLast},
			},
			vals:        []any{"a", "b"},
			wantCursor:  "((A > $1) OR (A = $1 AND (B > $2 OR B IS NULL)))",
			wantArgs:    []any{"a", "b"},
			wantOrderBy: "A ASC NULLS FIRST, B ASC NULLS LAST",
		},
		{
			name: "3 cols mixed direction ASC NULLS LAST + DESC NULLS FIRST + ASC NULLS FIRST",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "C", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:        []any{"a", "b", "c"},
			wantCursor:  "((A > $1 OR A IS NULL) OR (A = $1 AND B < $2) OR (A = $1 AND B = $2 AND C > $3))",
			wantArgs:    []any{"a", "b", "c"},
			wantOrderBy: "A ASC NULLS LAST, B DESC NULLS FIRST, C ASC NULLS FIRST",
		},
		{
			name: "4 cols ASC NULLS FIRST + DESC NULLS LAST + DESC NULLS FIRST + ASC NULLS FIRST",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirDesc, Nulls: NullsLast},
				{Name: "C", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "id", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:        []any{"a", "b", "c", 42},
			wantCursor:  "((A > $1) OR (A = $1 AND (B < $2 OR B IS NULL)) OR (A = $1 AND B = $2 AND C < $3) OR (A = $1 AND B = $2 AND C = $3 AND id > $4))",
			wantArgs:    []any{"a", "b", "c", 42},
			wantOrderBy: "A ASC NULLS FIRST, B DESC NULLS LAST, C DESC NULLS FIRST, id ASC NULLS FIRST",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := NewPaginator(Config{Columns: tc.cols, Placeholder: NewPostgresPlaceholder(0)})
			require.NoError(t, err)

			page, err := p.Build(PageArgs{CursorValues: tc.vals, Direction: Forward})
			require.NoError(t, err)

			assert.Equal(t, tc.wantCursor, page.Cursor)
			assert.Equal(t, tc.wantArgs, page.Args)
			assert.Equal(t, tc.wantOrderBy, page.OrderBy)
		})
	}
}

func TestBuild_MultiColumnForward_FirstPage(t *testing.T) {
	p, err := NewPaginator(Config{
		Columns: []Column{
			{Name: "A", Dir: DirAsc, Nulls: NullsLast},
			{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
			{Name: "id", Dir: DirAsc, Nulls: NullsFirst},
		},
		Placeholder: NewPostgresPlaceholder(0),
	})
	require.NoError(t, err)

	page, err := p.Build(PageArgs{Direction: Forward})
	require.NoError(t, err)

	assert.Equal(t, "", page.Cursor)
	assert.Empty(t, page.Args)
	assert.Equal(t, "A ASC NULLS LAST, B DESC NULLS FIRST, id ASC NULLS FIRST", page.OrderBy)
}

func TestBuild_Backward(t *testing.T) {
	tests := []struct {
		name        string
		cols        []Column
		vals        []any
		wantCursor  string
		wantArgs    []any
		wantOrderBy string
	}{
		// Declared ASC NULLS LAST → flips to DESC NULLS FIRST.
		// All three columns declared ASC NULLS LAST so all flip to DESC NULLS FIRST (clean advance).
		{
			name: "ASC NULLS LAST / non-null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsLast},
				{Name: "C", Dir: DirAsc, Nulls: NullsLast},
			},
			vals:        []any{"a", "b", "c"},
			wantCursor:  "((A < $1) OR (A = $1 AND B < $2) OR (A = $1 AND B = $2 AND C < $3))",
			wantArgs:    []any{"a", "b", "c"},
			wantOrderBy: "A DESC NULLS FIRST, B DESC NULLS FIRST, C DESC NULLS FIRST",
		},
		{
			name: "ASC NULLS LAST / null-leading",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsLast},
				{Name: "C", Dir: DirAsc, Nulls: NullsLast},
			},
			vals:        []any{nil, "b", "c"},
			wantCursor:  "((A IS NOT NULL) OR (A IS NULL AND B < $1) OR (A IS NULL AND B = $1 AND C < $2))",
			wantArgs:    []any{"b", "c"},
			wantOrderBy: "A DESC NULLS FIRST, B DESC NULLS FIRST, C DESC NULLS FIRST",
		},

		// Declared ASC NULLS FIRST → A,B flip to DESC NULLS LAST (OR IS NULL advance),
		// C declared ASC NULLS LAST so it flips to DESC NULLS FIRST (clean advance).
		{
			name: "ASC NULLS FIRST / non-null",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "C", Dir: DirAsc, Nulls: NullsLast},
			},
			vals:        []any{"a", "b", "c"},
			wantCursor:  "((A < $1 OR A IS NULL) OR (A = $1 AND (B < $2 OR B IS NULL)) OR (A = $1 AND B = $2 AND C < $3))",
			wantArgs:    []any{"a", "b", "c"},
			wantOrderBy: "A DESC NULLS LAST, B DESC NULLS LAST, C DESC NULLS FIRST",
		},
		{
			name: "ASC NULLS FIRST / null-leading",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
				{Name: "C", Dir: DirAsc, Nulls: NullsLast},
			},
			vals:        []any{nil, "b", "c"},
			wantCursor:  "((A IS NULL AND (B < $1 OR B IS NULL)) OR (A IS NULL AND B = $1 AND C < $2))",
			wantArgs:    []any{"b", "c"},
			wantOrderBy: "A DESC NULLS LAST, B DESC NULLS LAST, C DESC NULLS FIRST",
		},

		// Declared DESC NULLS LAST → flips to ASC NULLS FIRST.
		// All three columns declared DESC NULLS LAST so all flip to ASC NULLS FIRST (clean advance).
		{
			name: "DESC NULLS LAST / non-null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsLast},
				{Name: "B", Dir: DirDesc, Nulls: NullsLast},
				{Name: "C", Dir: DirDesc, Nulls: NullsLast},
			},
			vals:        []any{"a", "b", "c"},
			wantCursor:  "((A > $1) OR (A = $1 AND B > $2) OR (A = $1 AND B = $2 AND C > $3))",
			wantArgs:    []any{"a", "b", "c"},
			wantOrderBy: "A ASC NULLS FIRST, B ASC NULLS FIRST, C ASC NULLS FIRST",
		},
		{
			name: "DESC NULLS LAST / null-leading",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsLast},
				{Name: "B", Dir: DirDesc, Nulls: NullsLast},
				{Name: "C", Dir: DirDesc, Nulls: NullsLast},
			},
			vals:        []any{nil, "b", "c"},
			wantCursor:  "((A IS NOT NULL) OR (A IS NULL AND B > $1) OR (A IS NULL AND B = $1 AND C > $2))",
			wantArgs:    []any{"b", "c"},
			wantOrderBy: "A ASC NULLS FIRST, B ASC NULLS FIRST, C ASC NULLS FIRST",
		},

		// Declared DESC NULLS FIRST → A,B flip to ASC NULLS LAST (OR IS NULL advance),
		// C declared DESC NULLS LAST so it flips to ASC NULLS FIRST (clean advance).
		{
			name: "DESC NULLS FIRST / non-null",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "C", Dir: DirDesc, Nulls: NullsLast},
			},
			vals:        []any{"a", "b", "c"},
			wantCursor:  "((A > $1 OR A IS NULL) OR (A = $1 AND (B > $2 OR B IS NULL)) OR (A = $1 AND B = $2 AND C > $3))",
			wantArgs:    []any{"a", "b", "c"},
			wantOrderBy: "A ASC NULLS LAST, B ASC NULLS LAST, C ASC NULLS FIRST",
		},
		{
			name: "DESC NULLS FIRST / null-leading",
			cols: []Column{
				{Name: "A", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "B", Dir: DirDesc, Nulls: NullsFirst},
				{Name: "C", Dir: DirDesc, Nulls: NullsLast},
			},
			vals:        []any{nil, "b", "c"},
			wantCursor:  "((A IS NULL AND (B > $1 OR B IS NULL)) OR (A IS NULL AND B = $1 AND C > $2))",
			wantArgs:    []any{"b", "c"},
			wantOrderBy: "A ASC NULLS LAST, B ASC NULLS LAST, C ASC NULLS FIRST",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := NewPaginator(Config{Columns: tc.cols, Placeholder: NewPostgresPlaceholder(0)})
			require.NoError(t, err)

			page, err := p.Build(PageArgs{CursorValues: tc.vals, Direction: Backward})
			require.NoError(t, err)

			assert.Equal(t, tc.wantCursor, page.Cursor)
			assert.Equal(t, tc.wantArgs, page.Args)
			assert.Equal(t, tc.wantOrderBy, page.OrderBy)
		})
	}
}

func TestBuild_ArgOffset(t *testing.T) {
	tests := []struct {
		name       string
		cols       []Column
		vals       []any
		offset     int
		wantCursor string
	}{
		// Single column — offset shifts the single placeholder.
		{
			name:       "single col / offset 0",
			cols:       []Column{{Name: "A", Dir: DirAsc, Nulls: NullsFirst}},
			vals:       []any{"a"},
			offset:     0,
			wantCursor: "(A > $1)",
		},
		{
			name:       "single col / offset 1",
			cols:       []Column{{Name: "A", Dir: DirAsc, Nulls: NullsFirst}},
			vals:       []any{"a"},
			offset:     1,
			wantCursor: "(A > $2)",
		},
		{
			name:       "single col / offset 5",
			cols:       []Column{{Name: "A", Dir: DirAsc, Nulls: NullsFirst}},
			vals:       []any{"a"},
			offset:     5,
			wantCursor: "(A > $6)",
		},

		// Multi-column — all placeholders shift uniformly; reuse across branches stays correct.
		{
			name: "multi col / offset 0",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{"a", "b"},
			offset:     0,
			wantCursor: "((A > $1 OR A IS NULL) OR (A = $1 AND B > $2))",
		},
		{
			name: "multi col / offset 1",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{"a", "b"},
			offset:     1,
			wantCursor: "((A > $2 OR A IS NULL) OR (A = $2 AND B > $3))",
		},
		{
			name: "multi col / offset 5",
			cols: []Column{
				{Name: "A", Dir: DirAsc, Nulls: NullsLast},
				{Name: "B", Dir: DirAsc, Nulls: NullsFirst},
			},
			vals:       []any{"a", "b"},
			offset:     5,
			wantCursor: "((A > $6 OR A IS NULL) OR (A = $6 AND B > $7))",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := NewPaginator(Config{
				Columns:     tc.cols,
				Placeholder: NewPostgresPlaceholder(tc.offset),
			})
			require.NoError(t, err)

			page, err := p.Build(PageArgs{
				CursorValues: tc.vals,
				Direction:    Forward,
			})
			require.NoError(t, err)

			assert.Equal(t, tc.wantCursor, page.Cursor)
			// Args are independent of offset, same values regardless of placeholder numbering.
			assert.Equal(t, tc.vals, page.Args)
		})
	}
}

func TestBuild_ExpressionColumns(t *testing.T) {
	tests := []struct {
		name        string
		colName     string
		val         any
		wantCursor  string
		wantOrderBy string
	}{
		{
			name:        "function call",
			colName:     "LOWER(name)",
			val:         "alice",
			wantCursor:  "(LOWER(name) > $1 OR LOWER(name) IS NULL)",
			wantOrderBy: "LOWER(name) ASC NULLS LAST",
		},
		{
			name:        "qualified identifier",
			colName:     "t.created_at",
			val:         "2024-01-01",
			wantCursor:  "(t.created_at > $1 OR t.created_at IS NULL)",
			wantOrderBy: "t.created_at ASC NULLS LAST",
		},
		{
			name:        "quoted identifier",
			colName:     `"CamelCase"`,
			val:         42,
			wantCursor:  `("CamelCase" > $1 OR "CamelCase" IS NULL)`,
			wantOrderBy: `"CamelCase" ASC NULLS LAST`,
		},
		{
			name:        "coalesce expression",
			colName:     "coalesce(nickname, name)",
			val:         "bob",
			wantCursor:  "(coalesce(nickname, name) > $1 OR coalesce(nickname, name) IS NULL)",
			wantOrderBy: "coalesce(nickname, name) ASC NULLS LAST",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page, err := Build(
				Config{
					Columns:     []Column{{Name: tc.colName, Dir: DirAsc, Nulls: NullsLast}},
					Placeholder: NewPostgresPlaceholder(0),
				},
				PageArgs{CursorValues: []any{tc.val}, Direction: Forward},
			)
			require.NoError(t, err)

			assert.Equal(t, tc.wantCursor, page.Cursor)
			assert.Equal(t, tc.wantOrderBy, page.OrderBy)
			assert.Equal(t, []any{tc.val}, page.Args)
		})
	}
}

func TestNewPaginator_Validation(t *testing.T) {
	validCol := Column{Name: "id", Dir: DirAsc, Nulls: NullsLast}

	tests := []struct {
		name    string
		cols    []Column
		wantErr error
	}{
		{"empty cols", nil, ErrEmptyColumns},
		{"empty col name", []Column{{Name: "", Dir: DirAsc, Nulls: NullsLast}}, ErrEmptyColumnName},
		{"invalid dir", []Column{{Name: "a", Dir: "", Nulls: NullsLast}}, ErrInvalidDir},
		{"invalid nulls", []Column{{Name: "a", Dir: DirAsc, Nulls: ""}}, ErrInvalidNulls},
		{"valid", []Column{validCol}, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{Columns: tc.cols}
			if tc.wantErr == nil {
				cfg.Placeholder = NewPostgresPlaceholder(0)
			}
			_, err := NewPaginator(cfg)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestNewPaginator_NilPlaceholder(t *testing.T) {
	_, err := NewPaginator(Config{
		Columns: []Column{{Name: "id", Dir: DirAsc, Nulls: NullsLast}},
	})
	assert.ErrorIs(t, err, ErrEmptyPlaceholderFunc)
}

func TestBuild_Validation(t *testing.T) {
	p, err := NewPaginator(Config{
		Columns:     []Column{{Name: "A", Dir: DirAsc, Nulls: NullsLast}},
		Placeholder: NewPostgresPlaceholder(0),
	})
	require.NoError(t, err)

	tests := []struct {
		name    string
		req     PageArgs
		wantErr error
	}{
		{"invalid direction", PageArgs{Direction: 0}, ErrInvalidPageDir},
		{"arity mismatch", PageArgs{Direction: Forward, CursorValues: []any{"a", "b"}}, ErrArityMismatch},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.Build(tc.req)
			assert.ErrorIs(t, err, tc.wantErr)
		})
	}
}

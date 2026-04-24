package keyset

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuild_SingleColumnForward(t *testing.T) {
	p, err := NewPaginator([]Column{{Name: "A", Dir: DirAsc, Nulls: NullsLast}}, 10)
	require.NoError(t, err)

	t.Run("first page", func(t *testing.T) {
		page, err := p.Build(Request{Direction: Forward})
		require.NoError(t, err)
		assert.Equal(t, "", page.Cursor)
		assert.Empty(t, page.Args)
		assert.Equal(t, "A ASC NULLS LAST", page.OrderBy)
		assert.Equal(t, 10, page.Limit)
	})

	t.Run("non-null cursor value", func(t *testing.T) {
		page, err := p.Build(Request{
			CursorValues: []any{"foo"},
			Direction:    Forward,
		})
		require.NoError(t, err)
		assert.Equal(t, "(A > $1 OR A IS NULL)", page.Cursor)
		assert.Equal(t, []any{"foo"}, page.Args)
		assert.Equal(t, "A ASC NULLS LAST", page.OrderBy)
		assert.Equal(t, 10, page.Limit)
	})
}

func TestNewPaginator_Validation(t *testing.T) {
	validCol := Column{Name: "id", Dir: DirAsc, Nulls: NullsLast}

	tests := []struct {
		name    string
		cols    []Column
		limit   int
		wantErr error
	}{
		{"empty cols", nil, 10, ErrEmptyColumns},
		{"empty col name", []Column{{Name: "", Dir: DirAsc, Nulls: NullsLast}}, 10, ErrEmptyColumnName},
		{"invalid dir", []Column{{Name: "a", Dir: "", Nulls: NullsLast}}, 10, ErrInvalidDir},
		{"invalid nulls", []Column{{Name: "a", Dir: DirAsc, Nulls: ""}}, 10, ErrInvalidNulls},
		{"zero limit", []Column{validCol}, 0, ErrNonPositiveLimit},
		{"negative limit", []Column{validCol}, -1, ErrNonPositiveLimit},
		{"valid", []Column{validCol}, 5, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewPaginator(tc.cols, tc.limit)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestBuild_Validation(t *testing.T) {
	p, err := NewPaginator([]Column{
		{Name: "A", Dir: DirAsc, Nulls: NullsLast},
	}, 5)
	require.NoError(t, err)

	tests := []struct {
		name    string
		req     Request
		wantErr error
	}{
		{"invalid direction", Request{Direction: 0}, ErrInvalidPageDir},
		{"negative offset", Request{Direction: Forward, ArgOffset: -1}, ErrNegativeOffset},
		{"arity mismatch", Request{Direction: Forward, CursorValues: []any{"a", "b"}}, ErrArityMismatch},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.Build(tc.req)
			assert.ErrorIs(t, err, tc.wantErr)
		})
	}
}

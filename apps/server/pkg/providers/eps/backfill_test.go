package eps

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFetchAll(t *testing.T) {
	t.Run("one request when everything fits in the first page", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		var takes []int
		fetch := func(take int) ([]int, int, error) {
			takes = append(takes, take)
			return make([]int, 30), 30, nil
		}

		// Act
		rows, err := fetchAll(fetch)

		// Assert
		assert.NoError(err)
		assert.Len(rows, 30)
		assert.Equal([]int{backfillPageSize}, takes)
	})

	t.Run("asks again with take=totalCount when there is more", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		var takes []int
		fetch := func(take int) ([]int, int, error) {
			takes = append(takes, take)
			return make([]int, min(take, 70)), 70, nil
		}

		// Act
		rows, err := fetchAll(fetch)

		// Assert
		assert.NoError(err)
		assert.Len(rows, 70)
		assert.Equal([]int{backfillPageSize, 70}, takes)
	})

	t.Run("stops when the server returns fewer rows than asked for", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		calls := 0
		fetch := func(take int) ([]int, int, error) {
			calls++
			return make([]int, 20), 100, nil
		}

		// Act
		rows, err := fetchAll(fetch)

		// Assert
		assert.NoError(err)
		assert.Len(rows, 20)
		assert.Equal(1, calls)
	})

	t.Run("gives up after maxFetchRounds when totalCount keeps growing", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		calls := 0
		fetch := func(take int) ([]int, int, error) {
			calls++
			return make([]int, take), take + 1, nil
		}

		// Act
		_, err := fetchAll(fetch)

		// Assert
		assert.NoError(err)
		assert.Equal(maxFetchRounds, calls)
	})

	t.Run("returns the fetch error", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		boom := errors.New("boom")
		fetch := func(int) ([]int, int, error) { return nil, 0, boom }

		// Act
		_, err := fetchAll(fetch)

		// Assert
		assert.ErrorIs(err, boom)
	})
}

func TestBackfillBills(t *testing.T) {
	docs := []financialDocument{
		{ID: []byte("5"), Month: 11, Year: 2026},
		{ID: []byte("4"), Month: 10, Year: 2026},
		{ID: []byte("3"), Month: 10, Year: 2026}, // older document, same month
		{ID: []byte("2"), Month: 0, Year: 0},     // no period
		{ID: []byte("1"), Month: 12, Year: 2025},
	}

	ids := func(in []financialDocument) []string {
		out := make([]string, len(in))
		for i, d := range in {
			out[i] = string(d.ID)
		}
		return out
	}

	t.Run("keeps the newest per period and drops undated documents", func(t *testing.T) {
		assert := require.New(t)

		// Act
		got := backfillBills(docs, time.Time{})

		// Assert
		assert.Equal([]string{"5", "4", "1"}, ids(got))
	})

	t.Run("since drops earlier months", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		since := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)

		// Act
		got := backfillBills(docs, since)

		// Assert
		assert.Equal([]string{"5", "4"}, ids(got))
	})
}

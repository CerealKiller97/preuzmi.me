package esanduce

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// pagedBills fakes the bills grid: total bills, served skip/take at a time.
func pagedBills(total int, skips *[]int) func(skip, take int) ([]Bill, int, error) {
	return func(skip, take int) ([]Bill, int, error) {
		*skips = append(*skips, skip)
		n := max(0, min(take, total-skip))
		return make([]Bill, n), total, nil
	}
}

func TestFetchPages(t *testing.T) {
	t.Run("walks pages until totalCount is reached", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		var skips []int

		// Act
		bills, err := fetchPages(pagedBills(30, &skips))

		// Assert
		assert.NoError(err)
		assert.Len(bills, 30)
		assert.Equal([]int{0, 12, 24}, skips)
	})

	t.Run("an exact multiple of the page size stops at totalCount", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		var skips []int

		// Act
		bills, err := fetchPages(pagedBills(24, &skips))

		// Assert
		assert.NoError(err)
		assert.Len(bills, 24)
		assert.Equal([]int{0, 12}, skips)
	})

	t.Run("a short page stops even if totalCount says more", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		calls := 0
		fetch := func(skip, take int) ([]Bill, int, error) {
			calls++
			return make([]Bill, 5), 100, nil
		}

		// Act
		bills, err := fetchPages(fetch)

		// Assert
		assert.NoError(err)
		assert.Len(bills, 5)
		assert.Equal(1, calls)
	})

	t.Run("stops after maxBackfillPages", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		calls := 0
		fetch := func(skip, take int) ([]Bill, int, error) {
			calls++
			return make([]Bill, take), 1 << 30, nil
		}

		// Act
		_, err := fetchPages(fetch)

		// Assert
		assert.NoError(err)
		assert.Equal(maxBackfillPages, calls)
	})

	t.Run("returns the fetch error", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		boom := errors.New("boom")
		fetch := func(int, int) ([]Bill, int, error) { return nil, 0, boom }

		// Act
		_, err := fetchPages(fetch)

		// Assert
		assert.ErrorIs(err, boom)
	})
}

func TestBackfillBills(t *testing.T) {
	bills := []Bill{
		{ID: "a", Ggmm: 2611},
		{ID: "b", Ggmm: 2610},
		{ID: "c", Ggmm: 2610}, // duplicate period
		{ID: "d", Ggmm: 2699}, // not a real month
		{ID: "e", Ggmm: 0},
		{ID: "f", Ggmm: 2512},
	}

	ids := func(in []Bill) []string {
		out := make([]string, len(in))
		for i, b := range in {
			out[i] = b.ID
		}
		return out
	}

	t.Run("keeps the first bill per period and drops invalid ggmm", func(t *testing.T) {
		assert := require.New(t)

		// Act
		got := backfillBills(bills, time.Time{})

		// Assert
		assert.Equal([]string{"a", "b", "f"}, ids(got))
	})

	t.Run("since drops earlier months", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		since := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)

		// Act
		got := backfillBills(bills, since)

		// Assert
		assert.Equal([]string{"a", "b"}, ids(got))
	})
}

package a1

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseBills(t *testing.T) {
	assert := require.New(t)

	// Arrange
	body := []byte(`{"included":[
		{"type":"unit","id":"u1","attributes":{}},
		{"type":"bill","id":"b-old","attributes":{"totalAmount":1000,"paymentStatus":"paid","startDate":"2025-12-01T00:00:00+01:00"}},
		{"type":"bill","id":"b-new","attributes":{"totalAmount":1200.5,"paymentStatus":"unpaid","startDate":"2026-10-01T00:00:00+02:00"}}
	]}`)

	// Act
	bills, err := parseBills(body)

	// Assert
	assert.NoError(err)
	assert.Len(bills, 2)
	assert.Equal("b-new", bills[0].ID)
	assert.InDelta(1200.5, bills[0].Fields.TotalAmount, 0.001)
	assert.Equal("b-old", bills[1].ID)
}

func TestBackfillBillsA1(t *testing.T) {
	bills := []bill{
		{ID: "new", Fields: billFields{StartDate: "2026-10-01T00:00:00+02:00"}},
		{ID: "dup", Fields: billFields{StartDate: "2026-10-01T00:00:00+02:00"}},
		{ID: "bad-date", Fields: billFields{StartDate: "n/a"}},
		{ID: "", Fields: billFields{StartDate: "2026-09-01T00:00:00+02:00"}},
		{ID: "old", Fields: billFields{StartDate: "2025-12-01T00:00:00+01:00"}},
	}

	ids := func(in []bill) []string {
		out := make([]string, len(in))
		for i, b := range in {
			out[i] = b.ID
		}
		return out
	}

	t.Run("one per period, drops bills without id or date", func(t *testing.T) {
		assert := require.New(t)

		// Act
		got := backfillBills(bills, time.Time{})

		// Assert
		assert.Equal([]string{"new", "old"}, ids(got))
	})

	t.Run("since drops earlier months", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		since := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

		// Act
		got := backfillBills(bills, since)

		// Assert
		assert.Equal([]string{"new"}, ids(got))
	})
}

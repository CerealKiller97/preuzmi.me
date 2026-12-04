package mts

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/CerealKiller97/preuzmi.me/pkg/dto"
	"github.com/stretchr/testify/require"
)

func TestParseAllBills(t *testing.T) {
	t.Run("flattens every bill group", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		body := []byte(`{"billGroups":[
			{"title":"2026","bills":[{"invoiceNumber":"A-2","month":9,"year":2026},{"invoiceNumber":"A-1","month":8,"year":2026}]},
			{"title":"2025","bills":[{"invoiceNumber":"A-0","month":11,"year":2025}]}
		]}`)

		// Act
		bills, err := parseAllBills(body)

		// Assert
		assert.NoError(err)
		assert.Len(bills, 3)
		assert.Equal("A-0", bills[2].InvoiceNumber)
	})

	t.Run("no bills is an error", func(t *testing.T) {
		assert := require.New(t)

		// Act
		_, err := parseAllBills([]byte(`{"billGroups":[]}`))

		// Assert
		assert.Error(err)
	})
}

func TestBackfillBillsMTS(t *testing.T) {
	bills := []dto.Bill{
		{InvoiceNumber: "old", BillingAccountID: "acc", Month: 11, Year: 2025},
		{InvoiceNumber: "new", BillingAccountID: "acc", Month: 9, Year: 2026},
		{InvoiceNumber: "dup", BillingAccountID: "acc", Month: 9, Year: 2026},
		{InvoiceNumber: "mid", BillingAccountID: "acc", Month: 0, Year: 2026},
		{InvoiceNumber: "other", BillingAccountID: "acc2", Month: 5, Year: 2026},
		{InvoiceNumber: "", BillingAccountID: "acc", Month: 3, Year: 2026},
		{InvoiceNumber: "nomonth", BillingAccountID: "acc", Month: 12, Year: 2026},
	}

	ids := func(in []dto.Bill) []string {
		out := make([]string, len(in))
		for i, b := range in {
			out[i] = b.InvoiceNumber
		}
		return out
	}

	t.Run("newest first, one per period, latest account only", func(t *testing.T) {
		assert := require.New(t)

		// Act
		got, dropped := backfillBills(bills, time.Time{})

		// Assert
		assert.Equal([]string{"new", "mid", "old"}, ids(got))
		assert.Equal(1, dropped)
	})

	t.Run("since keeps its own month (0-indexed mts months)", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		since := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

		// Act
		got, _ := backfillBills(bills, since)

		// Assert
		assert.Equal([]string{"new", "mid"}, ids(got))
	})

	t.Run("nothing valid", func(t *testing.T) {
		assert := require.New(t)

		// Act
		got, dropped := backfillBills([]dto.Bill{{Month: 3, Year: 2026}}, time.Time{})

		// Assert
		assert.Empty(got)
		assert.Zero(dropped)
	})
}

func TestDecodePDF(t *testing.T) {
	pdf := []byte("%PDF-1.7 fake")

	t.Run("raw PDF", func(t *testing.T) {
		assert := require.New(t)

		// Act
		got, err := decodePDF(pdf)

		// Assert
		assert.NoError(err)
		assert.Equal(pdf, got)
	})

	t.Run("JSON string holding base64 PDF", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		body, _ := json.Marshal(base64.StdEncoding.EncodeToString(pdf))

		// Act
		got, err := decodePDF(body)

		// Assert
		assert.NoError(err)
		assert.Equal(pdf, got)
	})

	t.Run("an error page is rejected", func(t *testing.T) {
		assert := require.New(t)

		// Act
		_, err := decodePDF([]byte(`<html>Session expired</html>`))

		// Assert
		assert.Error(err)
	})
}

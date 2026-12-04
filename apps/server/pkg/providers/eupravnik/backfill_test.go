package eupravnik

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/CerealKiller97/preuzmi.me/pkg/services/mailbox"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

// folderReader is a fake mailbox that also says which folder it searches.
type folderReader struct {
	fakeReader
	folder string
}

func (f *folderReader) Folder() string { return f.folder }

// multiStorage records every saved key.
type multiStorage struct {
	mu    sync.Mutex
	saved map[string][]byte
}

func (m *multiStorage) Save(_ context.Context, key string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saved == nil {
		m.saved = map[string][]byte{}
	}
	m.saved[key] = data
	return nil
}

func (m *multiStorage) Load(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.saved[key], nil
}

// fakeParse stands in for parseInvoice: the PDF bytes are "MM-YYYY" or "bad".
func fakeParse(data []byte) (invoice, error) {
	var month, year int
	s := string(data)
	if len(s) == 7 && s[2] == '-' {
		month = int(s[0]-'0')*10 + int(s[1]-'0')
		year = int(s[3]-'0')*1000 + int(s[4]-'0')*100 + int(s[5]-'0')*10 + int(s[6]-'0')
		return invoice{periodMonth: month, periodYear: year, hasPeriod: true}, nil
	}
	return invoice{}, errors.New("not an invoice")
}

func useFakeParse(t *testing.T) {
	t.Helper()
	orig := parseBackfillPDF
	parseBackfillPDF = fakeParse
	t.Cleanup(func() { parseBackfillPDF = orig })
}

func invoiceMail(day int, month time.Month, pdf string) mailbox.Message {
	return mailbox.Message{
		From:        "noreply@eupravnik.rs",
		Date:        time.Date(2026, month, day, 9, 0, 0, 0, time.UTC),
		Attachments: []mailbox.Attachment{{Filename: "racun.pdf", ContentType: "application/pdf", Data: []byte(pdf)}},
	}
}

func TestCollectInvoices(t *testing.T) {
	useFakeParse(t)

	messages := []mailbox.Message{
		invoiceMail(12, time.November, "10-2026"),
		invoiceMail(20, time.November, "10-2026"), // re-sent: newer email wins
		invoiceMail(10, time.September, "08-2026"),
		invoiceMail(10, time.February, "01-2026"),
		invoiceMail(5, time.March, "bad"),
		{From: "noreply@eupravnik.rs", Date: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)}, // no PDF
	}

	t.Run("one per period, oldest first, unreadable reported", func(t *testing.T) {
		assert := require.New(t)

		// Act
		invoices, unreadable := collectInvoices(messages, time.Time{})

		// Assert
		periods := make([]string, len(invoices))
		for i, inv := range invoices {
			periods[i] = inv.period
		}
		assert.Equal([]string{"01-2026", "08-2026", "10-2026"}, periods)
		assert.Equal(20, invoices[2].date.Day())
		assert.Len(unreadable, 1)
	})

	t.Run("since drops earlier billing periods", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		since := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)

		// Act
		invoices, _ := collectInvoices(messages, since)

		// Assert
		assert.Len(invoices, 2)
		assert.Equal("08-2026", invoices[0].period)
	})
}

func TestDownloadAll(t *testing.T) {
	t.Run("refuses to scan the whole INBOX", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		reader := &folderReader{folder: "INBOX"}
		s := New(reader, "", zerolog.Nop(), &multiStorage{}, nil)

		// Act
		_, err := s.DownloadAll(time.Time{})

		// Assert
		assert.ErrorIs(err, errNeedsDedicatedFolder)
	})

	t.Run("files every invoice in the label under its billing period", func(t *testing.T) {
		assert := require.New(t)

		// Arrange
		useFakeParse(t)
		reader := &folderReader{
			folder: "Računi/Test",
			fakeReader: fakeReader{messages: []mailbox.Message{
				invoiceMail(12, time.November, "10-2026"),
				invoiceMail(10, time.October, "09-2026"),
				invoiceMail(5, time.March, "bad"),
			}},
		}
		store := &multiStorage{}
		s := New(reader, "", zerolog.Nop(), store, nil)

		// Act
		report, err := s.DownloadAll(time.Time{})

		// Assert
		assert.NoError(err)
		assert.True(reader.lastCrit.All, "backfill must lift the fetch cap")
		assert.Equal([]string{"09-2026", "10-2026"}, report.Downloaded)
		assert.Equal([]string{"03-2026"}, report.Failed)
		assert.Contains(store.saved, "09-2026/"+fileName+".pdf")
		assert.Contains(store.saved, "10-2026/"+fileName+".pdf")
	})
}

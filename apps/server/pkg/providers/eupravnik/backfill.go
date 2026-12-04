package eupravnik

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/CerealKiller97/preuzmi.me/pkg/services/mailbox"
	"github.com/CerealKiller97/preuzmi.me/pkg/services/provider"
	"github.com/CerealKiller97/preuzmi.me/pkg/services/storage"
)

// backfillTimeout bounds a backfill's mailbox round-trip, which reads the whole
// folder rather than the last month.
const backfillTimeout = 10 * time.Minute

var _ provider.Backfiller = (*Service)(nil)

// errNeedsDedicatedFolder stops a backfill from treating every PDF in the inbox
// as a eUpravnik invoice.
var errNeedsDedicatedFolder = errors.New("download-previous-receipts needs a dedicated mailbox folder or label for eUpravnik " +
	"(set the account's \"mailbox\" in config.json, e.g. \"Računi/eUpravnik\"), not INBOX")

// parseBackfillPDF parses an invoice PDF during a backfill. A variable so tests
// can stand in for real invoice PDFs.
var parseBackfillPDF = parseInvoice

// mailInvoice is one invoice email ready to be filed.
type mailInvoice struct {
	date   time.Time
	period string
	in     invoice
	pdf    []byte
}

// DownloadAll files every eUpravnik invoice in the provider's mailbox folder (a
// dedicated Gmail label such as "Računi/eUpravnik"), each under the billing period
// its PDF names. Periods already on record are not saved again, but their price
// and paid status are refreshed.
//
// Invoices are processed oldest first: each one marks the previous month paid
// when it carries no outstanding balance, so a later invoice must be applied
// after the earlier one's "unpaid" for that to stick.
func (s *Service) DownloadAll(since time.Time) (provider.BackfillReport, error) {
	var report provider.BackfillReport

	if senderFilter == "" && mailbox.SearchesDefaultFolder(s.reader) {
		return report, errNeedsDedicatedFolder
	}

	ctx, cancel := context.WithTimeout(context.Background(), backfillTimeout)
	defer cancel()

	messages, err := s.reader.Search(ctx, mailbox.Criteria{
		From:  senderFilter,
		Since: since,
		All:   true,
	})
	if err != nil {
		s.logger.Err(err).Msg("Error while searching the mailbox")
		return report, err
	}

	invoices, unreadable := collectInvoices(messages, since)
	s.logger.Info().
		Int("messages", len(messages)).
		Int("invoices", len(invoices)).
		Int("unreadable", len(unreadable)).
		Msg("Searched mailbox for eUpravnik invoice history")

	for _, m := range unreadable {
		// Filing an invoice by its email date could overwrite the right month's
		// receipt, so one whose billing period cannot be read is left for a human.
		s.logger.Warn().Time("emailDate", m.Date).Str("subject", m.Subject).
			Msg("Could not read the billing period from this eUpravnik invoice; not filed")
		report.Failed = append(report.Failed, periodFromDate(m.Date))
	}

	for _, inv := range invoices {
		if s.receipts != nil && s.receipts.HasDownloaded(ctx, fileName, s.account, inv.period) {
			report.Skipped = append(report.Skipped, inv.period)
		} else {
			key := storage.ReceiptKey(inv.period, fileName, s.account)
			if err := s.storage.Save(ctx, key, inv.pdf); err != nil {
				s.logger.Err(err).Str("key", key).Msg("Error saving eUpravnik receipt")
				report.Failed = append(report.Failed, inv.period)
				continue
			}
			s.logger.Info().Str("key", key).Time("emailDate", inv.date).Msg("Successfully downloaded receipt")
			report.Downloaded = append(report.Downloaded, inv.period)
		}

		if s.receipts != nil {
			s.recordInvoice(ctx, inv.in, inv.period, inv.pdf)
		}
	}

	return report, nil
}

// collectInvoices parses every message's PDF and returns one invoice per
// billing period — the newest email wins when an invoice was re-sent — oldest
// period first, dropping periods before since's month (a zero since keeps
// everything). Messages with a PDF whose period cannot be parsed come back as
// unreadable; messages without a PDF are ignored.
func collectInvoices(messages []mailbox.Message, since time.Time) (invoices []mailInvoice, unreadable []mailbox.Message) {
	minMonth := 0
	if !since.IsZero() {
		minMonth = since.Year()*12 + int(since.Month())
	}

	byPeriod := make(map[string]mailInvoice)
	for _, m := range messages {
		att, ok := firstPDF(m.Attachments)
		if !ok {
			continue
		}

		in, err := parseBackfillPDF(att.Data)
		if err != nil || !in.hasPeriod {
			unreadable = append(unreadable, m)
			continue
		}
		if in.periodYear*12+in.periodMonth < minMonth {
			continue
		}

		period := in.periodString()
		if prev, seen := byPeriod[period]; seen && !m.Date.After(prev.date) {
			continue
		}
		byPeriod[period] = mailInvoice{date: m.Date, period: period, in: in, pdf: att.Data}
	}

	invoices = make([]mailInvoice, 0, len(byPeriod))
	for _, inv := range byPeriod {
		invoices = append(invoices, inv)
	}
	sort.Slice(invoices, func(i, j int) bool {
		a, b := invoices[i].in, invoices[j].in
		return a.periodYear*12+a.periodMonth < b.periodYear*12+b.periodMonth
	})

	return invoices, unreadable
}

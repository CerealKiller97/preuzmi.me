package a1

import (
	"context"
	"time"

	"github.com/CerealKiller97/preuzmi.me/pkg/services/provider"
)

// backfillDelay spaces out PDF downloads during a backfill so a long history
// does not hammer the portal.
const backfillDelay = 500 * time.Millisecond

// DownloadAll downloads every bill A1 lists for the account's subscription,
// read from the v2 subscription payload, which carries the whole bill list.
// Periods already on record are not downloaded again, but their price and paid
// status are refreshed.
func (s Service) DownloadAll(since time.Time) (provider.BackfillReport, error) {
	var report provider.BackfillReport

	cookie, err := s.login()
	if err != nil {
		return report, err
	}

	subscriptionID, _, err := s.getProfile(cookie)
	if err != nil {
		s.logger.Err(err).Msg("Error while fetching A1 profile")
		return report, err
	}

	all, err := s.getReceipts(subscriptionV2URLFmt, subscriptionID, cookie)
	if err != nil {
		s.logger.Err(err).Msg("Error while fetching A1 bill history")
		return report, err
	}

	bills := backfillBills(all, since)
	s.logger.Info().Int("billsCount", len(all)).Int("toProcess", len(bills)).Msg("Fetched A1 bill history")

	downloaded := 0
	for _, b := range bills {
		period := billPeriod(b)

		if s.receipts != nil && s.receipts.HasDownloaded(context.Background(), fileName, s.account, period) {
			report.Skipped = append(report.Skipped, period)
			s.recordBill(b)
			continue
		}

		if downloaded > 0 {
			time.Sleep(backfillDelay)
		}
		downloaded++

		if err := s.downloadReceipt(downloadBillV2URL, b.ID, subscriptionID, cookie, period); err != nil {
			s.logger.Err(err).Str("billId", b.ID).Str("period", period).Msg("Error downloading A1 receipt")
			report.Failed = append(report.Failed, period)
			continue
		}

		report.Downloaded = append(report.Downloaded, period)
		s.recordBill(b)
	}

	return report, nil
}

// backfillBills keeps one bill per period — the first seen, which is the newest
// since parseBills sorts newest first — and drops any before since's month (a
// zero since keeps everything). Bills without an id or a parseable start date
// are dropped: their period would fall back to last month and overwrite the
// current receipt.
func backfillBills(bills []bill, since time.Time) []bill {
	minMonth := 0
	if !since.IsZero() {
		minMonth = since.Year()*12 + int(since.Month())
	}

	seen := make(map[int]bool, len(bills))
	out := make([]bill, 0, len(bills))
	for _, b := range bills {
		start, err := time.Parse(a1DateLayout, b.Fields.StartDate)
		if b.ID == "" || err != nil {
			continue
		}

		idx := start.Year()*12 + int(start.Month())
		if idx < minMonth || seen[idx] {
			continue
		}
		seen[idx] = true

		out = append(out, b)
	}

	return out
}

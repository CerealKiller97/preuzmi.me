package mts

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/CerealKiller97/preuzmi.me/pkg/dto"
	"github.com/CerealKiller97/preuzmi.me/pkg/services/provider"
	"github.com/CerealKiller97/preuzmi.me/pkg/services/storage"
)

const (
	// commerceBaseURL is the newer mts commerce API the portal itself uses for
	// the bill history: every bill group in one call, and a per-bill download.
	commerceBaseURL = "https://moj.mts.rs/hybris/mtscommercewebservices/v2/mtsB2CSelfcare/selfcare/users/current/bills"
	allBillsURL     = commerceBaseURL + "/groups/all?withBills=true"
	billDownloadURL = commerceBaseURL + "/%s/download?%s"

	// backfillDelay spaces out PDF downloads during a backfill so a long history
	// does not hammer the portal.
	backfillDelay = 500 * time.Millisecond
)

// DownloadAll downloads every bill mts still lists for the account, across all
// bill groups. Periods already on record are not downloaded again, but their
// price and paid status are refreshed.
func (s *Service) DownloadAll(since time.Time) (provider.BackfillReport, error) {
	var report provider.BackfillReport

	cookie, err := s.login()
	if err != nil {
		s.logger.Err(err).Msg("Error while logging in")
		return report, err
	}

	token, err := s.getAccessToken(cookie)
	if err != nil {
		s.logger.Err(err).Msg("Error getting access token")
		return report, err
	}

	all, err := s.getAllBills(token)
	if err != nil {
		s.logger.Err(err).Msg("Error getting mts bill history")
		return report, err
	}

	bills, dropped := backfillBills(all, since)
	s.logger.Info().Int("billsCount", len(all)).Int("toProcess", len(bills)).Msg("Fetched mts bill history")
	if dropped > 0 {
		// Receipts are filed per (provider, period), so a second billing account's
		// bills would overwrite the first's. Only the newest bill's account is kept.
		s.logger.Warn().Int("dropped", dropped).Msg("mts lists bills for more than one billing account; only the latest bill's account is backfilled")
	}

	downloaded := 0
	for _, bill := range bills {
		period := billPeriod(bill)

		if s.receipts != nil && s.receipts.HasDownloaded(context.Background(), fileName, s.account, period) {
			report.Skipped = append(report.Skipped, period)
			s.recordBill(bill)
			continue
		}

		if downloaded > 0 {
			time.Sleep(backfillDelay)
		}
		downloaded++

		if err := s.downloadBill(token, bill, period); err != nil {
			s.logger.Err(err).Str("invoiceNumber", bill.InvoiceNumber).Str("period", period).Msg("Error downloading mts receipt")
			report.Failed = append(report.Failed, period)
			continue
		}

		report.Downloaded = append(report.Downloaded, period)
		s.recordBill(bill)
	}

	return report, nil
}

// getAllBills fetches every bill group with its bills and flattens them.
func (s *Service) getAllBills(token string) ([]dto.Bill, error) {
	req, err := http.NewRequest(http.MethodGet, allBillsURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close() //nolint:errcheck // best-effort body drain

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mts bill history failed: %s", resp.Status)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return parseAllBills(data)
}

// parseAllBills decodes the groups/all response into one flat bill list.
func parseAllBills(data []byte) ([]dto.Bill, error) {
	var response dto.GetReceiptsResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("mts bill history: unexpected response: %w", err)
	}

	var bills []dto.Bill
	for _, group := range response.BillGroups {
		bills = append(bills, group.Bills...)
	}

	if len(bills) == 0 {
		return nil, fmt.Errorf("mts bill history returned no bills (%d groups)", len(response.BillGroups))
	}

	return bills, nil
}

// backfillBills returns the bills to backfill, newest first: one per period,
// only for the billing account of the newest bill, none before since's month (a
// zero since keeps everything), and none without an invoice number or a real
// month/year — a missing period would fall back to last month and overwrite the
// current receipt. dropped counts bills skipped for belonging to another
// billing account.
func backfillBills(bills []dto.Bill, since time.Time) (out []dto.Bill, dropped int) {
	valid := make([]dto.Bill, 0, len(bills))
	for _, b := range bills {
		if b.InvoiceNumber == "" || b.Month < 0 || b.Month > 11 || b.Year <= 0 {
			continue
		}
		valid = append(valid, b)
	}
	if len(valid) == 0 {
		return nil, 0
	}

	// Newest first. Stable so equal months keep the API's order.
	sort.SliceStable(valid, func(i, j int) bool {
		return monthIndex(valid[i]) > monthIndex(valid[j])
	})

	account := valid[0].BillingAccountID

	minMonth := 0
	if !since.IsZero() {
		minMonth = since.Year()*12 + int(since.Month()) - 1
	}

	seen := make(map[int]bool, len(valid))
	for _, b := range valid {
		if b.BillingAccountID != account {
			dropped++
			continue
		}
		idx := monthIndex(b)
		if idx < minMonth || seen[idx] {
			continue
		}
		seen[idx] = true
		out = append(out, b)
	}

	return out, dropped
}

// monthIndex orders bills by period. mts months are 0-indexed (0 = January).
func monthIndex(b dto.Bill) int {
	return b.Year*12 + b.Month
}

// downloadBill fetches one bill's PDF through the commerce API and saves it
// under period.
func (s *Service) downloadBill(token string, bill dto.Bill, period string) error {
	q := url.Values{}
	q.Set("billingAccountId", bill.BillingAccountID)
	endpoint := fmt.Sprintf(billDownloadURL, url.PathEscape(bill.InvoiceNumber), q.Encode())

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}

	defer resp.Body.Close() //nolint:errcheck // best-effort body drain

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mts bill download failed: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	pdf, err := decodePDF(body)
	if err != nil {
		return err
	}

	key := storage.ReceiptKey(period, fileName, s.account)
	if err := s.storage.Save(context.Background(), key, pdf); err != nil {
		return err
	}

	s.logger.Info().Str("key", key).Msg("Successfully downloaded receipt")

	return nil
}

// decodePDF accepts the download body as raw PDF bytes or as a JSON string
// holding a base64 PDF, and rejects anything else so an error page is never
// saved as a receipt.
func decodePDF(body []byte) ([]byte, error) {
	pdfMagic := []byte("%PDF")

	trimmed := bytes.TrimSpace(body)
	if bytes.HasPrefix(trimmed, pdfMagic) {
		return body, nil
	}

	var encoded string
	if err := json.Unmarshal(trimmed, &encoded); err == nil {
		if data, err := base64.StdEncoding.DecodeString(encoded); err == nil && bytes.HasPrefix(data, pdfMagic) {
			return data, nil
		}
	}

	return nil, fmt.Errorf("mts bill download did not return a PDF (%d bytes)", len(body))
}

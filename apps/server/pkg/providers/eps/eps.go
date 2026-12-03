package eps

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/CerealKiller97/preuzmi.me/pkg/config"
	"github.com/CerealKiller97/preuzmi.me/pkg/repositories/receipts"
	"github.com/CerealKiller97/preuzmi.me/pkg/services/provider"
	"github.com/CerealKiller97/preuzmi.me/pkg/services/storage"
	"github.com/CerealKiller97/preuzmi.me/pkg/utils"
	"github.com/rs/zerolog"
)

const (
	authenticateURL        = "https://apiportal.eps.rs/api/account/authenticate"
	commercialContractsURL = "https://apiportal.eps.rs/api/contracts/commercial-contracts"
	financialDocumentsURL  = "https://apiportal.eps.rs/api/finances/financial-documents/search"
	paymentsURL            = "https://apiportal.eps.rs/api/finances/payments/search"
	pdfURL                 = "https://apiportal.eps.rs/api/finances/financial-documents/pdf?Id=%s"

	// deviceTypeID identifies the client kind to the EPS API; 1 is the web
	// portal value observed from apiportal.eps.rs.
	deviceTypeID = 1

	// receiptsPageSize mirrors the portal's default page size for the
	// financial-documents and payments grids.
	receiptsPageSize = 12

	// backfillPageSize is the first take a backfill asks for: the size the
	// portal's "load more" grows the grid to. When totalCount says there is
	// more, the next request asks for everything at once (see fetchAll).
	backfillPageSize = 48

	// maxFetchRounds caps how many times fetchAll re-asks with a larger take, so
	// a server that keeps reporting a bigger totalCount cannot loop forever.
	maxFetchRounds = 4

	// backfillDelay spaces out PDF downloads during a backfill so a history of
	// dozens of bills does not hammer the portal.
	backfillDelay = 500 * time.Millisecond

	// epsDateLayout is the timestamp format EPS uses for issueDate/paymentDate.
	epsDateLayout = "2006-01-02T15:04:05"

	// amountEpsilon absorbs float rounding when matching a payment to a bill.
	amountEpsilon = 0.005

	fileName = "eps"
)

var (
	_ provider.Interface  = &Service{}
	_ provider.Backfiller = &Service{}
)

type (
	Service struct {
		logger   zerolog.Logger
		storage  storage.Interface
		receipts *receipts.Repository
		http     *http.Client
		config   config.Credentials
		// account is the provider account id this instance downloads for: "" for a
		// solo deployment, or a config account id for a named family-member login.
		account string
	}

	authenticateRequest struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		DeviceTypeID int    `json:"deviceTypeId"`
	}

	authenticateResponse struct {
		ErrorMessage string `json:"errorMessage"`
		Code         int    `json:"code"`
		Success      bool   `json:"success"`
		Token        struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
		} `json:"token"`
	}

	// commercialContract is one entry of the /contracts/commercial-contracts
	// array. ID is kept raw so it decodes whether EPS returns it as a JSON
	// number or a quoted string, and round-trips back into request bodies with
	// its original type.
	commercialContract struct {
		ID json.RawMessage `json:"id"`
	}

	// financialDocumentsSearchRequest is the DevExtreme-style search payload for
	// the financial-documents grid. The nil pointers marshal to JSON null.
	financialDocumentsSearchRequest struct {
		Take                    int             `json:"take"`
		SortColumnName          string          `json:"sortColumnName"`
		SortColumnDirection     string          `json:"sortColumnDirection"`
		FinancialDocumentTypeID *int            `json:"financialDocumentTypeId"`
		Month                   *int            `json:"month"`
		Year                    *int            `json:"year"`
		CommercialContractID    json.RawMessage `json:"commercialContractId"`
	}

	// financialDocument is one entry of the financial-documents grid. ID is kept
	// raw so it round-trips into the pdf query param with its original JSON type.
	// IssueDate is used to decide whether a later payment settled this bill.
	financialDocument struct {
		ID        json.RawMessage `json:"id"`
		IssueDate string          `json:"issueDate"`
		Amount    float64         `json:"amount"`
		Month     int             `json:"month"`
		Year      int             `json:"year"`
	}

	// financialDocumentsSearchResponse is the DevExtreme grid envelope.
	financialDocumentsSearchResponse struct {
		Data       []financialDocument `json:"data"`
		TotalCount int                 `json:"totalCount"`
	}

	// paymentsSearchRequest is the DevExtreme-style search payload for the
	// payments grid. Filters is always an empty object; the nil pointers marshal
	// to JSON null.
	paymentsSearchRequest struct {
		Take                 int             `json:"take"`
		SortColumnName       string          `json:"sortColumnName"`
		SortColumnDirection  string          `json:"sortColumnDirection"`
		Filters              struct{}        `json:"filters"`
		CommercialContractID json.RawMessage `json:"commercialContractId"`
		AmountFrom           *float64        `json:"amountFrom"`
		AmountTo             *float64        `json:"amountTo"`
	}

	// payment is one entry of the payments grid.
	payment struct {
		PaymentDate string  `json:"paymentDate"`
		Amount      float64 `json:"amount"`
		IsRefund    bool    `json:"isRefund"`
	}

	// paymentsSearchResponse is the DevExtreme grid envelope for payments.
	paymentsSearchResponse struct {
		Data       []payment `json:"data"`
		TotalCount int       `json:"totalCount"`
	}
)

func New(
	config config.Credentials,
	account string,
	logger zerolog.Logger,
	storage storage.Interface,
	receiptsStore *receipts.Repository,
) *Service {
	return &Service{
		config:   config,
		account:  account,
		logger:   logger,
		storage:  storage,
		receipts: receiptsStore,
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (s *Service) DownloadReceipt() error {
	token, err := s.authenticate()
	if err != nil {
		s.logger.Err(err).Msg("Error while authenticating")
		return err
	}

	s.logger.Info().Msg("Successfully authenticated with EPS")

	contractID, err := s.getContractID(token)
	if err != nil {
		s.logger.Err(err).Msg("Error while fetching commercial contract")
		return err
	}

	s.logger.Info().
		Str("contractId", strings.Trim(string(contractID), `"`)).
		Msg("Resolved EPS commercial contract")

	documents, _, err := s.getReceipts(token, contractID, receiptsPageSize)
	if err != nil {
		s.logger.Err(err).Msg("Error while fetching receipts")
		return err
	}

	s.logger.Info().Int("receiptsCount", len(documents)).Msg("Fetched EPS financial documents")

	if len(documents) == 0 {
		return fmt.Errorf("eps returned no financial documents")
	}

	// Documents come back newest-first, so the first one is the latest receipt.
	latest := documents[0]

	if err := s.downloadBill(token, latest); err != nil {
		return err
	}

	// EPS has no status field, so paid state is derived from the payments grid.
	// Only touch the stored status when the payments fetch actually succeeds.
	payments, _, err := s.getPayments(token, contractID, receiptsPageSize)
	if err != nil {
		s.logger.Err(err).Msg("Error fetching EPS payments; leaving status unchanged")
		payments = nil
	}
	s.recordBill(latest, payments, err == nil)

	return nil
}

// DownloadAll downloads every bill the EPS portal still lists for the account,
// newest first, filing each under its own period. Periods already on record are
// not downloaded again, but their price and paid status are refreshed. When EPS
// lists more than one document for the same month, the newest one wins — the
// same one DownloadReceipt would have picked.
func (s *Service) DownloadAll(since time.Time) (provider.BackfillReport, error) {
	var report provider.BackfillReport

	token, err := s.authenticate()
	if err != nil {
		s.logger.Err(err).Msg("Error while authenticating")
		return report, err
	}

	contractID, err := s.getContractID(token)
	if err != nil {
		s.logger.Err(err).Msg("Error while fetching commercial contract")
		return report, err
	}

	documents, err := fetchAll(func(take int) ([]financialDocument, int, error) {
		return s.getReceipts(token, contractID, take)
	})
	if err != nil {
		s.logger.Err(err).Msg("Error while fetching receipt history")
		return report, err
	}

	s.logger.Info().Int("receiptsCount", len(documents)).Msg("Fetched EPS receipt history")

	// The whole payment history is needed to tell which old bills were settled.
	payments, err := fetchAll(func(take int) ([]payment, int, error) {
		return s.getPayments(token, contractID, take)
	})
	paymentsOK := err == nil
	if !paymentsOK {
		s.logger.Err(err).Msg("Error fetching EPS payment history; leaving statuses unchanged")
	}

	downloaded := 0
	for _, doc := range backfillBills(documents, since) {
		period := billPeriod(doc)

		if s.receipts != nil && s.receipts.HasDownloaded(context.Background(), fileName, s.account, period) {
			report.Skipped = append(report.Skipped, period)
		} else {
			if downloaded > 0 {
				time.Sleep(backfillDelay)
			}
			downloaded++

			if err := s.downloadBill(token, doc); err != nil {
				report.Failed = append(report.Failed, period)
				continue
			}
			report.Downloaded = append(report.Downloaded, period)
		}

		s.recordBill(doc, payments, paymentsOK)
	}

	return report, nil
}

// backfillBills keeps one document per period — the first seen, which is the
// newest since EPS returns them newest-first — and drops any whose period is
// before since's month (a zero since keeps everything). Documents without a
// month/year are dropped: their period would be a guess, and filing an old
// bill under last month would overwrite the current receipt.
func backfillBills(documents []financialDocument, since time.Time) []financialDocument {
	minMonth := 0
	if !since.IsZero() {
		minMonth = since.Year()*12 + int(since.Month())
	}

	seen := make(map[string]bool, len(documents))
	out := make([]financialDocument, 0, len(documents))
	for _, doc := range documents {
		if doc.Month < 1 || doc.Month > 12 || doc.Year <= 0 {
			continue
		}
		if doc.Year*12+doc.Month < minMonth {
			continue
		}

		period := billPeriod(doc)
		if seen[period] {
			continue
		}
		seen[period] = true

		out = append(out, doc)
	}

	return out
}

// fetchAll loads a whole EPS grid. The grid has no offset parameter — the
// portal's "load more" just asks again with a bigger take — so this asks for
// backfillPageSize first and, while totalCount reports more rows than came
// back, asks again with take set to totalCount.
func fetchAll[T any](fetch func(take int) ([]T, int, error)) ([]T, error) {
	take := backfillPageSize

	var rows []T
	for range maxFetchRounds {
		got, total, err := fetch(take)
		if err != nil {
			return nil, err
		}
		rows = got

		// Done once everything is in, or the server returned fewer rows than
		// asked for (there is nothing more to get, whatever totalCount says).
		if len(rows) >= total || len(rows) < take {
			return rows, nil
		}

		take = total
	}

	return rows, nil
}

// downloadBill saves one financial document's PDF under its period.
func (s *Service) downloadBill(token string, doc financialDocument) error {
	receiptID := strings.Trim(string(doc.ID), `"`)
	if receiptID == "" {
		return fmt.Errorf("eps financial document has empty id")
	}

	// File under the bill's own month/year so the folder is stable across
	// re-downloads. That stability is what lets a receipt marked paid today be
	// verified on a later run: both writes key off the same (provider, period).
	period := billPeriod(doc)

	if err := s.downloadReceipt(token, receiptID, period); err != nil {
		s.logger.Err(err).Str("receiptId", receiptID).Str("period", period).Msg("Error downloading receipt")
		return err
	}

	return nil
}

// recordBill stores a bill's price and, when the payments fetch succeeded,
// its paid status. Best-effort: the PDF is already saved, so a database hiccup
// must not fail the download.
func (s *Service) recordBill(doc financialDocument, payments []payment, paymentsOK bool) {
	if s.receipts == nil {
		return
	}

	ctx := context.Background()
	period := billPeriod(doc)

	if err := s.receipts.SetPrice(ctx, fileName, s.account, period, doc.Amount); err != nil {
		s.logger.Err(err).Str("period", period).Msg("Failed to record EPS receipt price")
	}

	if !paymentsOK {
		return
	}

	// A bill is paid once a matching payment exists after its issue date.
	status := receipts.StatusUnpaid
	if billSettled(doc, payments) {
		status = receipts.StatusPaid
	}
	if err := s.receipts.SetStatus(ctx, fileName, s.account, period, status); err != nil {
		s.logger.Err(err).Str("period", period).Msg("Failed to record EPS receipt status")
	}
}

// billPeriod returns the "MM-YYYY" folder for a bill, preferring the bill's own
// month/year and falling back to the previous-month heuristic when the API does
// not provide them.
func billPeriod(doc financialDocument) string {
	if doc.Month >= 1 && doc.Month <= 12 && doc.Year > 0 {
		return fmt.Sprintf("%02d-%d", doc.Month, doc.Year)
	}

	return utils.PreviousMonthFolder()
}

// billSettled reports whether the bill has been paid: a non-refund payment of
// the same amount whose paymentDate falls after the bill's issueDate.
func billSettled(bill financialDocument, payments []payment) bool {
	issued, err := time.Parse(epsDateLayout, bill.IssueDate)
	if err != nil {
		return false
	}

	for _, p := range payments {
		if p.IsRefund {
			continue
		}
		if math.Abs(p.Amount-bill.Amount) > amountEpsilon {
			continue
		}

		paid, err := time.Parse(epsDateLayout, p.PaymentDate)
		if err != nil {
			continue
		}
		if paid.After(issued) {
			return true
		}
	}

	return false
}

// downloadReceipt fetches the PDF for the given financial-document id and
// persists it under the given period folder.
func (s *Service) downloadReceipt(token, receiptID, period string) error {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf(pdfURL, receiptID), nil)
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
		return fmt.Errorf("eps pdf download failed: %s", resp.Status)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	key := storage.ReceiptKey(period, fileName, s.account)

	if err := s.storage.Save(context.Background(), key, data); err != nil {
		return err
	}

	s.logger.Info().Str("key", key).Msg("Successfully downloaded receipt")

	return nil
}

// getContractID fetches the account's commercial contracts and returns the raw
// JSON id of the first one, which later calls use to scope bill and receipt
// requests. The value is kept raw so it round-trips into request bodies with
// its original JSON type (number or string).
func (s *Service) getContractID(token string) (json.RawMessage, error) {
	req, err := http.NewRequest(http.MethodGet, commercialContractsURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.http.Do(req)
	if err != nil {
		s.logger.Err(err).Msg("Error making commercial-contracts request")
		return nil, err
	}

	defer resp.Body.Close() //nolint:errcheck // best-effort body drain

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("eps commercial-contracts failed: %s", resp.Status)
	}

	var contracts []commercialContract
	if err := json.Unmarshal(body, &contracts); err != nil {
		return nil, err
	}

	if len(contracts) == 0 {
		return nil, fmt.Errorf("eps returned no commercial contracts")
	}

	id := contracts[0].ID
	if len(id) == 0 || strings.Trim(string(id), `"`) == "" {
		return nil, fmt.Errorf("eps commercial contract has empty id")
	}

	return id, nil
}

// getReceipts searches the financial-documents grid for the given commercial
// contract and returns up to take document entries, newest first, plus the
// grid's totalCount.
func (s *Service) getReceipts(token string, contractID json.RawMessage, take int) ([]financialDocument, int, error) {
	payload := financialDocumentsSearchRequest{
		Take:                 take,
		SortColumnName:       "issueDate",
		SortColumnDirection:  "DESC",
		CommercialContractID: contractID,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequest(http.MethodPost, financialDocumentsURL, bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.http.Do(req)
	if err != nil {
		s.logger.Err(err).Msg("Error making financial-documents request")
		return nil, 0, err
	}

	defer resp.Body.Close() //nolint:errcheck // best-effort body drain

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("eps financial-documents failed: %s", resp.Status)
	}

	var res financialDocumentsSearchResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, 0, err
	}

	return res.Data, res.TotalCount, nil
}

// getPayments searches the payments grid for the given commercial contract and
// returns up to take payment entries, newest first, plus the grid's totalCount.
func (s *Service) getPayments(token string, contractID json.RawMessage, take int) ([]payment, int, error) {
	payload := paymentsSearchRequest{
		Take:                 take,
		SortColumnName:       "paymentDate",
		SortColumnDirection:  "DESC",
		CommercialContractID: contractID,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequest(http.MethodPost, paymentsURL, bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.http.Do(req)
	if err != nil {
		s.logger.Err(err).Msg("Error making payments request")
		return nil, 0, err
	}

	defer resp.Body.Close() //nolint:errcheck // best-effort body drain

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("eps payments failed: %s", resp.Status)
	}

	var res paymentsSearchResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, 0, err
	}

	return res.Data, res.TotalCount, nil
}

// authenticate exchanges the configured username/password for an EPS access
// token via the apiportal.eps.rs authenticate endpoint.
func (s *Service) authenticate() (string, error) {
	payload := authenticateRequest{
		Username:     s.config.Username,
		Password:     s.config.Password,
		DeviceTypeID: deviceTypeID,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		s.logger.Err(err).Msg("Error marshalling authenticate request")
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, authenticateURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.http.Do(req)
	if err != nil {
		s.logger.Err(err).Msg("Error making authenticate request")
		return "", err
	}

	defer resp.Body.Close() //nolint:errcheck // best-effort body drain

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("eps authenticate failed: %s", resp.Status)
	}

	var res authenticateResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return "", err
	}

	if !res.Success || res.Token.AccessToken == "" {
		return "", fmt.Errorf("eps authenticate rejected: %s", res.ErrorMessage)
	}

	return res.Token.AccessToken, nil
}

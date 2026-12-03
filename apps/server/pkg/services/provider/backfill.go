package provider

import "time"

// Backfiller is implemented by providers that can download their whole bill
// history, not just the latest receipt. It backs the `backfill` CLI command,
// used to rebuild the receipts archive after data loss.
//
// DownloadAll must be safe to run repeatedly: a period already on record is not
// downloaded again (its price and paid status may still be refreshed). A zero
// since means "everything the provider still has"; otherwise bills for periods
// before since's month are left alone.
type Backfiller interface {
	DownloadAll(since time.Time) (BackfillReport, error)
}

// BackfillReport lists the "MM-YYYY" periods a backfill touched, by outcome.
type BackfillReport struct {
	Downloaded []string
	Skipped    []string
	Failed     []string
}

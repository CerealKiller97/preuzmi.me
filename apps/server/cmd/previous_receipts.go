package cmd

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/CerealKiller97/preuzmi.me/pkg/config"
	"github.com/CerealKiller97/preuzmi.me/pkg/container"
	"github.com/CerealKiller97/preuzmi.me/pkg/services/provider"
	"github.com/CerealKiller97/preuzmi.me/pkg/utils"
	"github.com/rs/zerolog/log"
)

// backfillArgs is the parsed command line of `download-previous-receipts`.
type backfillArgs struct {
	// since is the first month to fetch; zero means the provider's whole history.
	since time.Time
	// providers limits the run to these provider names; empty means all.
	providers []string
}

// DownloadPreviousReceipts is the `download-previous-receipts` command: it
// downloads every receipt each configured provider still has, not just the
// latest one. It is meant for rebuilding the archive after data loss and is
// safe to re-run — periods already on record are not downloaded again.
//
//	download-previous-receipts [PROVIDER...] [--since MM/YYYY]
func DownloadPreviousReceipts(c *container.Container) {
	if len(os.Args) > 2 && slices.Contains([]string{"help", "-h", "--help"}, os.Args[2]) {
		backfillUsage()
		return
	}

	args, err := parseBackfillArgs(os.Args[2:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n\n", err.Error())
		backfillUsage()
		os.Exit(1)
	}

	accounts := filterAccounts(c.GetConfig().ConfiguredAccounts(), args.providers)
	if len(accounts) == 0 {
		log.Fatal().Err(utils.ErrEmptyProviders).Strs("providers", args.providers).Msg("No matching provider accounts configured")
	}

	jobs := c.GetProviders(accounts)

	keys := make([]string, 0, len(jobs))
	for key := range jobs {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	p := newPainter()
	failed := false

	for _, key := range keys {
		job := jobs[key]
		name := job.Provider
		if job.Account != "" {
			name += "/" + job.Account
		}

		bf, ok := job.Impl.(provider.Backfiller)
		if !ok {
			fmt.Printf("%s %s\n", p.c(ansiCyan, name), p.c(ansiDim, "— downloading previous receipts not supported yet, skipped"))
			continue
		}

		fmt.Printf("%s %s\n", p.c(ansiCyan, name), p.c(ansiDim, "— fetching history…"))

		report, err := bf.DownloadAll(args.since)
		if err != nil {
			failed = true
			fmt.Printf("  %s %s\n", p.c(ansiRed, "❌ failed:"), err.Error())
			continue
		}

		printBackfillReport(p, report)
		if len(report.Failed) > 0 {
			failed = true
		}
	}

	if failed {
		os.Exit(1)
	}
}

// printBackfillReport prints one provider account's backfill outcome.
func printBackfillReport(p painter, r provider.BackfillReport) {
	line := func(icon, label, color string, periods []string) {
		if len(periods) == 0 {
			return
		}
		shown := make([]string, len(periods))
		for i, period := range periods {
			shown[i] = strings.ReplaceAll(period, "-", "/")
		}
		fmt.Printf("  %s %s %s\n", icon, p.c(color, fmt.Sprintf("%s (%d):", label, len(periods))), strings.Join(shown, ", "))
	}

	if len(r.Downloaded)+len(r.Skipped)+len(r.Failed) == 0 {
		fmt.Printf("  %s\n", p.c(ansiDim, "no receipts found"))
		return
	}

	line("✅", "downloaded", ansiGreen, r.Downloaded)
	line("⏭️ ", "already on record", ansiDim, r.Skipped)
	line("❌", "failed", ansiRed, r.Failed)
}

// parseBackfillArgs reads provider names and an optional --since MM/YYYY (also
// accepted as --since=MM/YYYY) from the arguments after the command name.
func parseBackfillArgs(args []string) (backfillArgs, error) {
	var out backfillArgs

	for i := 0; i < len(args); i++ {
		arg := args[i]

		var value string
		switch {
		case arg == "--since":
			if i+1 >= len(args) {
				return out, errors.New("--since needs a period, e.g. --since 01/2024")
			}
			i++
			value = args[i]
		case strings.HasPrefix(arg, "--since="):
			value = strings.TrimPrefix(arg, "--since=")
		case strings.HasPrefix(arg, "-"):
			return out, fmt.Errorf("unknown flag %q", arg)
		default:
			out.providers = append(out.providers, strings.ToLower(arg))
			continue
		}

		period, err := resolveListPeriod([]string{value})
		if err != nil {
			return out, err
		}
		since, err := time.Parse("01-2006", period)
		if err != nil {
			return out, err
		}
		out.since = since
	}

	return out, nil
}

// filterAccounts keeps the accounts whose provider is in names; empty names
// keeps them all.
func filterAccounts(accounts []config.ProviderAccount, names []string) []config.ProviderAccount {
	if len(names) == 0 {
		return accounts
	}

	out := make([]config.ProviderAccount, 0, len(accounts))
	for _, a := range accounts {
		if slices.Contains(names, strings.ToLower(a.Provider)) {
			out = append(out, a)
		}
	}

	return out
}

// backfillUsage prints the download-previous-receipts command help.
func backfillUsage() {
	fmt.Printf("Usage of %s download-previous-receipts [PROVIDER...] [--since MM/YYYY]\n\n"+
		"Downloads every receipt the providers still have, not just the latest.\n"+
		"Periods already on record are not downloaded again, so it is safe to re-run.\n\n"+
		"  PROVIDER        limit to these providers, e.g. eps (default: all configured)\n"+
		"  --since MM/YYYY skip bills before this month (default: the whole history)\n",
		os.Args[0],
	)
}

# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Each `## [x.y.z]` section below is published verbatim as that version's GitHub
Release, so keep the entries user-facing.

## [Unreleased]

## [1.9.0] - 07.12.2026

### ✨ Added

- ☑️ **Mark several receipts as paid at once.** Paid a few bills in one go? Tap **Izaberi više** on the dashboard, pick the receipts (tap a card or its checkbox, or **Izaberi sve neplaćene** to grab every unpaid one in view), and hit **Označi kao plaćeno**. A bar at the bottom shows how many are selected and their total. Only unpaid receipts you can see with the current filters are selectable, so nothing hidden gets marked by accident. If some don't save, they stay selected so you can retry. Works the same on the web dashboard and in the mobile app (Esc on web or the back button on Android leaves selection mode).

### 🎨 Changed

- 🧾 **Receipt card headers no longer overlap on narrow cards.** The overdue / due-soon badge is now a compact icon, like **Verifikovano**: a red alert when overdue, an amber hourglass when due soon (hover on web or long-press on mobile shows "Dospeo", "Za 2 dana" …). The due date is still spelled out below the amount. The header always stays on one line, and a long provider or account name is shortened with "…" instead of running over the status badges. On web, the due labels are now also shown in Cyrillic when `lang` is `cyrillic`.

## [1.8.0] - 04.12.2026

### ✨ Added

- 🗂️ **`download-previous-receipts` — fetch your whole receipt history.** Downloads **every** past receipt each provider still has, not just the latest — handy for rebuilding the archive after losing the data folder. Limit it to some providers or a start month with `preuzmi.me download-previous-receipts [PROVIDER...] [--since MM/YYYY]` (e.g. `eps mts --since 01/2024`). It is safe to re-run: periods already on record are not downloaded again, but their amount and paid status are still refreshed. EPS, Infostan (esanduce), mts and A1 are read from the portals' bill history; Yettel and eUpravnik have no API, so their invoices are read from the account's `mailbox` label (e.g. `Racuni/Yettel`) and each is filed under the billing period its PDF names. It refuses to run against plain `INBOX`, where invoices can't be told apart from other attachments.
- 🐳 **The Docker container backfills history on start.** On every start the container runs `download-previous-receipts` in the background while the dashboard comes up, so a fresh or restored data folder fills with past bills right away instead of month by month. Receipts already on record are skipped, so restarts stay cheap, and a failing provider is logged without stopping the container. Set `PREUZMI_DOWNLOAD_PREVIOUS_ON_START=false` to turn it off.

## [1.7.3] - 20.11.2026

### 🐛 Fixed

- 🏢 **eUpravnik bills are filed under the right month.** Some eUpravnik invoices print the billing period with no space between the month and the year (`Period:oktobar2026`). The period wasn't recognised, so the receipt fell back to the email's date and landed a month late: the October bill, sent in November, showed up as **11/2026**. The period is now read correctly, so that bill files under **10/2026**, and the "previous month paid" update lands on the right month. Receipts that were already filed under the wrong month aren't moved automatically: delete the wrong entry and fetch it again.

### 🔧 Changed

- 🛡️ **Built with Go 1.27 and updated dependencies.** The server now builds on Go 1.27.4 with refreshed dependencies, which brings in the upstream security fixes that `govulncheck` flagged in the older Go 1.26.5 standard library.

## [1.7.2] - 11.08.2026

### 🎨 Changed

- 🧾 **Cleaner receipt cards, matched across web and mobile.** The card's status and file details were reworked for a tidier read. The provider-confirmed **Verifikovano** mark now sits next to the paid badge in the card header as a compact check icon (hover on web or long-press on mobile shows the label), the **download date** gets a small download icon and sits flush to the card's right edge, and the paid line is simplified to just "Plaćeno &lt;date&gt;". The web dashboard and the mobile app now look identical.

## [1.7.1] - 11.08.2026

### 🐛 Fixed

- 🏷️ **Mobile downloads now carry the release version.** The APK and IPA attached to each GitHub Release are named for that release (`preuzmi-1.7.1.apk` / `preuzmi-1.7.1-unsigned.ipa`), and the installed app reports the matching version — instead of the placeholder `1.0.0` that every build previously used regardless of the release. The version is taken from the release tag at build time.

## [1.7.0] - 11.08.2026

### ✨ Added

- 👪 **Multiple accounts per provider.** Add more than one login for the same provider — e.g. two EPS accounts for different family members — each with its own name. Receipts are grouped and labelled by account across the dashboard, stats and the mobile app, and notifications name the account (e.g. "EPS · Mama"). Set it up from **Settings → provider → Dodaj nalog**: you give each account a name and its stable id (used in storage paths and URLs) is derived from it automatically. **Solo installs are completely unchanged** — a provider with a single login keeps the exact same config shape, storage layout and URLs as before, so there's nothing to edit and no receipts move. Opening an existing `receipts.db` adds the `account` column and rebuilds the identity constraint automatically — no manual migration or data wipe, and paid state and history stay put.

### 🐛 Fixed

- 🔤 **Technical literals stay Latin in Cyrillic mode.** With `lang: "cyrillic"`, commands, handles, config keys and acronyms that you type or search verbatim — `@BotFather`, `/newbot`, `chat_id`, `bot_token`, `<TOKEN>`, `SMTP` / `STARTTLS`, `JSON` … — are no longer transliterated to Cyrillic, so setup instructions and settings hints stay usable. Inflected Serbian words around them still convert as before.

## [1.6.0] - 09.08.2026

### ✨ Added

- 📱 **Preuzmi.me on your phone.** A native Flutter client for **iOS and Android** that mirrors the web dashboard: browse and search your receipts, track paid status, open a bill's NBS IPS **payment QR**, and check spending stats — all against your own Preuzmi.me server. It talks to the same API the web UI does and honours the server's Latin / Cyrillic `lang` setting.
- 📦 **Mobile builds attached to each release.** Every `vX.Y.Z` GitHub Release now carries downloadable mobile binaries: a universal Android **APK** (`preuzmi-<version>.apk`) and an **unsigned iOS IPA** (`preuzmi-<version>-unsigned.ipa`). The APK installs directly on Android. The IPA is unsigned — sideload it with **Sideloadly / AltStore** (which re-signs it with your own Apple ID), or produce a signed build with `SIGNED=1 scripts/build-ipa.sh` once Xcode signing is set up.

## [1.5.0] - 09.08.2026

### ✨ Added

- 🧾 **`receipts view <key>`** — show a single bill's details and its NBS IPS **payment QR** right in the terminal, so you can scan and pay without opening the dashboard. It prints the amount, provider status, the **VERIFIKOVANO** / **PLAĆENO** / **ROK** dates, and the payment fields the QR carries (recipient, account, purpose, reference — `PRIMALAC` / `RAČUN` / `SVRHA` / `POZIV NA BROJ`). The key is `PROVIDER/PERIOD`, e.g. `mts/08-2025`. The payload is resolved exactly as the dashboard card does (cache first, PDF fallback), so the terminal and the UI always show the same code.
- 🖼️ **Auto-detected QR rendering.** `receipts view` picks the display that will actually reach your screen: an **inline image** on terminals that support it (iTerm2, Warp), the **PNG opened in your image viewer** on a local desktop session, or a **text QR** on a remote / headless shell (SSH, RPi Connect …) where no image protocol works. The image modes reuse the exact PNG the web dashboard serves, which scans reliably; the text QR is the fallback. Force a specific mode with the `PREUZMI_QR` environment variable — `inline` · `image` · `path` · `blocks` · `braille`.

<p align="center">
  <img src="https://raw.githubusercontent.com/CerealKiller97/preuzmi.me/main/docs/screenshots/receipts-view.png" alt="receipts view — a bill's details and payment QR in the terminal" width="560" />
</p>

## [1.4.0] - 08.08.2026

### ✨ Added

- ⏰ **Due-date tracking.** The payment deadline — `datum dospeća` / `rok za plaćanje` / `datum valute` — is parsed from each PDF (and taken from e.Sanduče's API) into a new `due_at`. Unpaid receipt cards show an **overdue** or **due-soon** badge and the deadline itself, so what needs paying next is visible at a glance. Opening an existing `receipts.db` adds the `due_at` and `due_reminded_at` columns automatically — no manual migration or data wipe, and paid receipts and history stay put.
- 🔔 **Due-payment reminders.** With the new `notifications.due_reminders` on, one message lists every unpaid receipt that is overdue or due soon — **one line per bill** with its provider and amount (e.g. "• ЈЕТЕЛ рачун доспева за 2 дана — 400,52 RSD"), plus a total when more than one is due. Each bill is reminded once (until its deadline changes) and paid bills are skipped, so the daily `checks` run never re-nags.

### ⚙️ New config options

- 🔔 **`notifications.due_reminders`** (`true` / `false`, default `false`) — turns the due-payment reminder message on. Off by default, so existing installs stay silent until you opt in.
- 📅 **`notifications.due_reminder_days`** (default `7`) — how many days before a bill's deadline it starts being reminded. Set it from **Settings → Obaveštenja** or in `config.json`; an absent key falls back to 7, so existing installs work unchanged with no config edit.

## [1.3.2] - 07.08.2026

### 🐛 Fixed

- 🔕 **Each receipt is announced only once — for good.** A download or paid-confirmation notification is now recorded on the receipt itself, so the daily `checks` cron never re-announces a bill it already told you about. Previously the "already notified" mark could be lost when a provider rewrote a receipt's status on a later run (some do this on every fetch), which let an old bill fire a duplicate notification. Existing databases gain the two tracking columns automatically, backfilled from your already-downloaded and confirmed receipts, so upgrading does not replay a burst of notifications for past bills.

### 🔧 Changed

- ⏭️ **Refresh stops as soon as the provider confirms payment — it no longer waits for you.** A provider's previous-month bill is skipped once it is downloaded and the provider reports it `plaćeno` (with a confirmation time), instead of also requiring that *you* had marked it paid in the app. Once the provider itself confirms the payment there is nothing left to learn, so the daily run and the refresh button stop logging into that account. Bills that aren't downloaded yet, or are downloaded but not yet confirmed paid, still run every time.

## [1.3.1] - 06.08.2026

### 🐛 Fixed

- 🗓️ **mts receipts are now filed under the right month.** An mts bill was being saved one month early — July's receipt landed under `06-2026` instead of `07-2026` — because mts reports the bill's month starting from zero (0 = January). The period is now corrected before the receipt is stored, so the folder, dashboard and stats all show the month printed on the bill. Receipts already filed under the wrong month from an earlier version aren't moved automatically.

## [1.3.0] - 03.08.2026

### ✨ Added

- 📲 **Payment QR on the receipt card.** The NBS IPS payment QR embedded in a bill PDF is now lifted out and shown in a modal — open the dashboard, tap **Plati skeniranjem (QR)**, scan it in your banking app, then **Označi kao plaćeno** (or just close). Works off the bill's *own* QR, so the account and reference number are exactly what the provider printed. The extractor reads QRs whether they are embedded as an image XObject (mts, Infostan/eSanduče), an inline content-stream image (EPS), or drawn as vector paths (eUpravnik). A **Kopiraj IPS podatke** button copies the raw payment data as a fallback when you're paying from the same phone. Bills whose layout embeds no readable QR simply show no scannable code.

### 🔧 Changed

- 💵 **Receipt amounts now come from the payment QR.** The total on the card, in the stats, and in notifications is the exact figure the bill's NBS IPS QR carries — the same amount your banking app charges when you scan it — instead of a separately parsed provider total that could drift (an e.Sanduče bill read 50 RSD high). e.Sanduče, Yettel and eUpravnik take the amount straight from the QR when the bill is downloaded; the other providers self-correct to the QR amount the first time a receipt's code is viewed. Bills with no readable QR keep the provider's amount as before.
- 🗃️ Opening an existing `receipts.db` from a previous release automatically adds the IPS QR cache columns (`ips_qr`, `ips_checked`). No manual migration or data wipe — your downloaded receipts and paid state stay put.

## [1.2.0] - 31.07.2026

### ✨ Added

- 🔤 **Serbian Cyrillic support.** A new top-level `lang` config key — `latin` (default) or `cyrillic` — switches the whole app between Serbian Latin and Cyrillic: the dashboard, stats and settings UI, the `receipts` CLI output, and Telegram / email notifications. Change it from **Settings → Apply changes** or in `config.json`; it hot-reloads with no restart. **Existing installs keep Latin** — the key is new, and an absent or empty `lang` falls back to `latin`, so nothing changes until you opt in.
- 🏷️ Provider names are localized sensibly in Cyrillic: Serbian names transliterate (`e.Sanduče` → `Е-САНДУЧЕ`, `eUpravnik` → `Е-УПРАВНИК`, `EPS` → `ЕПС`, `mts` → `МТС`), foreign brands stay Latin (`A1`), and `Yettel` renders as `ЈЕТЕЛ`.

## [1.1.0] - 30.07.2026

### ✨ Added

- 🧾 `receipts` CLI to manage receipts from the terminal — no dashboard needed. `receipts list [MM/YYYY]` prints a bordered, colour-and-emoji table for a period (defaults to the previous month), and `receipts mark:as-paid` / `mark:as-unpaid` toggle a receipt's paid state. Colour respects `NO_COLOR` / `FORCE_COLOR` and turns off automatically when the output isn't a terminal.
- 🕒 Two separate paid moments per receipt, shown as their own columns: **VERIFIKOVANO** (when the provider confirmed the payment) and **PLAĆENO** (when you marked it paid yourself).

### 🔧 Changed

- 🗃️ Paid state now lives in the receipts database as the single source of truth, replacing `receipts/payments.json`. The old file is imported automatically on first run and set aside as `payments.json.migrated`, so nothing is lost — the CLI and the dashboard now always agree.

## [1.0.3] - 30.07.2026

### ✨ Added

- ⏭️ Smart refresh — skip providers whose previous-month receipt is settled. Settled means `paid_at != 0`, status is `plaćeno`, and `confirmed_at != 0`. Both the UI refresh button and `checks` consult the receipts database first, so a repeat run does not re-login for bills that are already done. Unpaid or unverified bills still run so status can flip and paid-confirmation can fire; if every configured provider is settled, the run is skipped entirely (no login, no download).

### 🐛 Fixed

- 📭 Empty mailboxes are no longer errors. When Yettel or eUpravnik find no invoice email yet, refresh treats that as "nothing to fetch" instead of a red failure — the UI names the provider (e.g. "YETTEL: nije pronađen mejl sa računom.") so an empty inbox reads as waiting, not broken.

## [1.0.2] - 29.07.2026

### 🐛 Fixed

- 🧾 e.Sanduče receipts now open as valid PDFs. The provider's print endpoint returns the PDF as base64 wrapped in a JSON string, but the raw response was being saved straight to `.pdf` — so the file was never a real PDF. It's now unwrapped and base64-decoded before saving, with a clear error instead of a broken file when the provider returns an empty document.

## [1.0.1] - 28.07.2026

### ✨ Added

- ⏰ Automatic daily receipt check — the Docker image now runs `checks` on a built-in `crond` every day at 10:00 (defaults to `Europe/Belgrade`; override with `TZ`), gated by `check_until` (default 20), so bills download with no host cron.

### 🐛 Fixed

- 🔕 No more duplicate notifications on repeated runs. A download is announced only the first time a receipt is fetched, so the daily cron no longer re-notifies about bills already on record. The `checks` command now also sends paid-confirmation messages, matching the UI refresh button — both now share one notification path.
- 🧾 No false paid-confirmations for eUpravnik / Yettel. Their status comes from the *next* month's invoice, so a first run (with no previous receipt on record) no longer fires a "confirmed paid" message for a bill you never had — the confirmation now waits until the receipt exists and a later invoice settles it.
- 🕒 The "last download" time now updates after a scheduled `checks` run, not just the UI refresh button. The daily cron previously downloaded bills without recording the run, so the dashboard kept showing a stale time as if nothing had happened; a running server now also picks up a cron run without needing a restart.

## [1.0.0] - 27.07.2026

First public release — automatic receipt downloads with a dashboard, spending
stats, and notifications, so no bill goes unintentionally unpaid.

### ✨ Added

- 📥 Multi-provider receipt downloads — A1, mts, e.Sanduče, EPS, Yettel, and eUpravnik.
- 📬 Mailbox-based providers (eUpravnik, Yettel) that read the invoice PDF straight from Gmail over IMAP, with per-provider label support.
- 📄 PDF text extraction to pull amounts and payment status out of downloaded receipts.
- 🗂️ Receipt dashboard with search and filtering by period, provider, and paid status.
- ✅ Paid tracking stored separately from `meta.json`, so marking a receipt paid never touches the downloaded files.
- 📊 Statistics page — yearly totals, monthly averages, and per-provider charts.
- 🔔 Notifications over Telegram or SMTP, with `off` / `per_receipt` / `all_done` modes plus paid-confirmation messages.
- ☁️ Pluggable storage — a local folder or any S3-compatible bucket.
- ⚙️ Live settings — edit `config.json` from the UI and hot-reload without a restart; secrets are never echoed back.
- ⏳ `check_until` window to skip wasted refreshes after providers stop issuing bills.
- 🔁 One-shot `checks` CLI command (same work as the header refresh button), ideal for cron.
- 🐳 Multi-arch (amd64 + arm64), distroless Docker image published to GHCR.
- 🌐 Bilingual documentation — English and Serbian.

[Unreleased]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.8.0...HEAD
[1.8.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.7.3...v1.8.0
[1.7.3]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.7.2...v1.7.3
[1.7.2]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.7.1...v1.7.2
[1.7.1]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.7.0...v1.7.1
[1.7.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.3.2...v1.4.0
[1.3.2]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.3.1...v1.3.2
[1.3.1]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.3.0...v1.3.1
[1.3.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.0.3...v1.1.0
[1.0.3]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.0.2...v1.0.3
[1.0.2]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/CerealKiller97/preuzmi.me/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/CerealKiller97/preuzmi.me/releases/tag/v1.0.0

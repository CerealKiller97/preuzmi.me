#!/bin/sh
set -eu

# An explicit command (e.g. `docker run … checks`) runs the binary directly — a
# one-shot pass shouldn't also spin up the cron daemon.
if [ "$#" -gt 0 ]; then
	exec /app/preuzmi "$@"
fi

# Default (no args): start busybox cron for the built-in daily receipt check
# (see deploy/crontab). crond's own messages go to this process's stderr; each
# job redirects its output to PID 1's stdout, so everything lands in `docker
# logs`.
crond -b -l 8 -L /dev/stderr -c /etc/crontabs

# On every start, fetch each provider's whole receipt history first. The daily
# `checks` only ever fetches the latest bill, so without this a fresh (or
# restored) data folder would only fill up month by month. It is safe to repeat:
# periods already on record are not downloaded again. It runs in the background
# so the dashboard is up immediately, and a failing provider is logged without
# stopping the container. Set PREUZMI_DOWNLOAD_PREVIOUS_ON_START=false to skip.
case "${PREUZMI_DOWNLOAD_PREVIOUS_ON_START:-true}" in
false | 0 | no | off) ;;
*)
	(
		cd /app
		/app/preuzmi download-previous-receipts ||
			echo "download-previous-receipts finished with errors (see above); the daily check still runs" >&2
	) &
	;;
esac

# Web server in the foreground so the container's lifecycle follows it: if it
# exits, the container exits and the orchestrator can restart the lot.
exec /app/preuzmi serve

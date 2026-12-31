#!/usr/bin/env bash
# Runs Dovecot ImapTest (https://dovecot.github.io/imaptest/) against the gluon demo server.
# Meant for WSL2 Ubuntu (or any Linux). Results: see RESULTS.md next to this file.
#
#   benchmarks/imaptest/run-wsl.sh build      # apt packages, dovecot core + imaptest, both demo builds
#   benchmarks/imaptest/run-wsl.sh scripted   # imaptest's bundled scripted tests, one fresh demo per test
#   benchmarks/imaptest/run-wsl.sh stress     # bounded stress run (SECS, CLIENTS)
#   benchmarks/imaptest/run-wsl.sh all        # scripted with both demo builds, then stress
#
# VARIANT=default runs ./demo as it is. VARIANT=lenient runs ./demo plus gluon.WithDisableAppendValidation()
# (added with `go build -overlay`, the repo is not touched): many imaptest mbox files lack From/Date,
# which the default APPEND validation refuses, so those tests never reach the command under test.
#
# Third-party sources, binaries and logs live in $WORK (default ~/imaptest-build), never in the repo.
# Build follows imaptest's docs/build.md and its CI: build dovecot core in place (no install),
# then `./configure --with-dovecot=../core` in imaptest.
#
# The demo runs inside WSL too: with WSL2 in NAT mode the Windows firewall drops connections
# from WSL to a demo listening on the Windows host.
#
# Every scripted test gets a new demo with an empty GLUON_DIR. Running them all against one demo
# crashes it: the dummy connector echoes its updates back a second later, and after imaptest's
# DELETE+CREATE of the same mailbox the stale MailboxCreated fails and the dummy connector panics.
set -euo pipefail

WORK=${WORK:-$HOME/imaptest-build}
REPO=$(cd "$(dirname "$0")/../.." && pwd)
CORE_REF=${CORE_REF:-c8a08d3}         # dovecot/core commit used for RESULTS.md
IMAPTEST_REF=${IMAPTEST_REF:-a0c8136} # dovecot/imaptest commit used for RESULTS.md
PORT=${PORT:-1143}
SECS=${SECS:-60}
CLIENTS=${CLIENTS:-5}
OUT=${OUT:-$WORK/results/$(date -u +%Y%m%dT%H%M%SZ)}
IMAPTEST=$WORK/imaptest/src/imaptest
VARIANT=${VARIANT:-default}

build() {
	sudo apt-get install -y build-essential autoconf automake libtool pkg-config gettext bison flex \
		libssl-dev zlib1g-dev libpcre2-dev git golang-go
	mkdir -p "$WORK"
	[ -d "$WORK/core" ] || git clone https://github.com/dovecot/core.git "$WORK/core"
	[ -d "$WORK/imaptest" ] || git clone https://github.com/dovecot/imaptest.git "$WORK/imaptest"
	git -C "$WORK/core" fetch --quiet origin && git -C "$WORK/core" checkout --quiet "$CORE_REF"
	git -C "$WORK/imaptest" fetch --quiet origin && git -C "$WORK/imaptest" checkout --quiet "$IMAPTEST_REF"
	(cd "$WORK/core" && ./autogen.sh && ./configure --enable-experimental-mail-utf8 --enable-experimental-imap4rev2 && make -j"$(nproc)")
	(cd "$WORK/imaptest" && autoreconf -vif && ./configure --with-dovecot=../core && make -j"$(nproc)")
	(cd "$REPO" && CGO_ENABLED=1 go build -buildvcs=false -o "$WORK/gluon-demo-default" ./demo)
	sed 's|gluon.WithDatabaseDir(os.Getenv("GLUON_DIR")),|&\n\t\tgluon.WithDisableAppendValidation(),|' \
		"$REPO/demo/demo.go" >"$WORK/demo-lenient.go"
	grep -q WithDisableAppendValidation "$WORK/demo-lenient.go"
	printf '{"Replace":{"%s":"%s"}}' "$REPO/demo/demo.go" "$WORK/demo-lenient.go" >"$WORK/overlay.json"
	(cd "$REPO" && CGO_ENABLED=1 go build -buildvcs=false -overlay "$WORK/overlay.json" -o "$WORK/gluon-demo-lenient" ./demo)
}

DEMO_PID=
DATA=
start_demo() { # $1: log file
	DATA=$(mktemp -d)
	GLUON_DIR=$DATA GLUON_HOST=127.0.0.1:$PORT GLUON_USER_COUNT=2 GLUON_LOG_LEVEL=warn "$WORK/gluon-demo-$VARIANT" >"$1" 2>&1 &
	DEMO_PID=$!
	for _ in $(seq 100); do
		(exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null && return 0
		sleep 0.1
	done
	echo "demo did not start, see $1" >&2
	return 1
}
stop_demo() {
	[ -n "$DEMO_PID" ] && kill "$DEMO_PID" 2>/dev/null && wait "$DEMO_PID" 2>/dev/null || true
	DEMO_PID=
	rm -rf "$DATA"
}
trap stop_demo EXIT

imaptest() {
	"$IMAPTEST" host=127.0.0.1 port="$PORT" user=user1@example.com user2=user2@example.com pass=pass "$@"
}

scripted() {
	local dir=$OUT/scripted-$VARIANT
	mkdir -p "$dir"
	: >"$dir.txt"
	for t in "$WORK"/imaptest/src/tests/*; do
		name=$(basename "$t")
		case $name in *.mbox) continue ;; esac
		[ -d "$t" ] && continue # broken/: tests imaptest itself marks as timezone dependent
		start_demo "$dir/$name.demo.log"
		timeout 120 "$IMAPTEST" host=127.0.0.1 port="$PORT" user=user1@example.com user2=user2@example.com \
			pass=pass test="$t" >"$dir/$name.log" 2>&1 || true
		stop_demo
		log=$dir/$name.log
		if grep -q 'skipped due to missing capabilities' "$log" && grep -q '1 test groups: 0 failed, 1 skipped' "$log"; then
			result=SKIP
		elif grep -q '1 test groups: 0 failed, 0 skipped' "$log"; then
			result=PASS
		else
			result=FAIL
		fi
		if grep -q '^panic:' "$dir/$name.demo.log"; then result="$result (demo panicked)"; fi
		echo "$result $name" | tee -a "$dir.txt"
	done
	echo "$VARIANT: PASS $(grep -c '^PASS' "$dir.txt")  FAIL $(grep -c '^FAIL' "$dir.txt")  SKIP $(grep -c '^SKIP' "$dir.txt")"
}

stress() {
	mkdir -p "$OUT"
	start_demo "$OUT/stress-$VARIANT.demo.log"
	imaptest mbox="$REPO/benchmarks/imaptest/dovecot-crlf" secs="$SECS" clients="$CLIENTS" 2>&1 |
		tee "$OUT/stress-$VARIANT.log" || true
	stop_demo
}

case ${1:-all} in
build) build ;;
scripted) scripted ;;
stress) stress ;;
all) VARIANT=default scripted && VARIANT=lenient scripted && stress ;;
*) echo "usage: $0 build|scripted|stress|all" >&2 && exit 2 ;;
esac
[ "${1:-all}" = build ] || echo "logs: $OUT"

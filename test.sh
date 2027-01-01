#!/bin/sh
# Runs the tests in separate processes side by side: sh test.sh [more flags]
cd "$(dirname "$0")" && go vet . && go test -c -o "${TMPDIR:-/tmp}/sb.test" . || exit 1
bad=0; pids=
for part in 'Backup|Vaults|Python|Steps|Guides|Order|Paths' 'ThePage|OnlyThePage|HalfBackup|NothingInstalled' 'Undo|ANote' 'Install|Settings|WhatHe|ADesk|AFolder|WithoutP|AFileInUse' 'AnInstallStopped' 'AnUndoStopped'; do
  ("${TMPDIR:-/tmp}/sb.test" -test.run "$part" "$@" >"/tmp/sb-$$-$(echo "$part" | tr -c 'A-Za-z\n' _).txt" 2>&1) & pids="$pids $!"
done
for p in $pids; do wait "$p" || bad=1; done
cat /tmp/sb-$$-*; rm -f /tmp/sb-$$-*
exit $bad

#!/bin/bash
# Measures the app's pages on an Android TV, under the demo's load, walked
# by a remote's keys: the frames of each go to <out>/<name>.log. Keys go out
# only while the app is in front.
#   DEVICE=<tv address>:5555 scripts/android-perf/bench.sh <out> [NAME=value…]
# The panel may run at less than the 60 Hz Android says, as 50 after a TV
# channel: "refresh" is what the screen did.
here="$(cd "$(dirname "$0")" && pwd)"; out=$1; shift; mkdir -p "$out"
source "$here/lib.sh"
front() { a shell dumpsys window | grep mCurrentFocus | grep -q "$P" || { echo "the app is not in front"; exit 1; }; }
K() { front; a shell "for k in $*; do input keyevent \$k; sleep 0.1; done"; sleep 1; }
cap() { # the log is read as it comes: a TV keeps a few seconds of it
	n=$1; shift; adb -s "$S" logcat -T 1 >"$out/$n.log" & pid=$!; sleep 1 # not by a, whose shell the kill would end, not adb
	"$@"; kill $pid; wait $pid 2>/dev/null; python3 "$here/frames.py" "$n" <"$out/$n.log"
}
page() { drv "page $1" >/dev/null; sleep 1.2; }
expand() { drv "x $1" >/dev/null; sleep 1.5; drv "x" >/dev/null; sleep 1.5; }
tabs() { for p in activity providers settings home; do page $p; done; }
UP=19 DOWN=20 LEFT=21 RIGHT=22 OK=23 BACK=4
launch "$@"; sleep 12; drv demo >/dev/null; sleep 4
a shell dumpsys SurfaceFlinger --timestats -clear -enable
K $BACK; K $RIGHT; cap home-idle sleep 4
echo "refresh: $(a shell dumpsys SurfaceFlinger --timestats -dump | grep -A1 -m1 '^presentToPresent' | tail -1 | tr ' ' '\n' | grep -v '=0' | tr '\n' ' ')"
cap home-regions K $RIGHT $DOWN $LEFT $UP $RIGHT $DOWN $LEFT $UP $RIGHT $DOWN
K $BACK; cap expand-routes expand routes
cap expand-traffic expand traffic
cap expand-hero expand hero
cap tabs-first tabs
cap tabs-again tabs
cap rail K $DOWN $DOWN $DOWN $UP $UP $UP
# The lists by the arrows alone: OK would change a setting.
page activity; K $RIGHT; K $DOWN $DOWN
cap activity-rows K $DOWN $DOWN $DOWN $DOWN $DOWN $DOWN $DOWN $DOWN $UP $UP $UP $UP
page providers; K $DOWN
cap providers-rows K $DOWN $DOWN $DOWN $UP $UP $UP $DOWN $DOWN $UP
page settings; K $RIGHT; K $RIGHT
cap settings-rows K $DOWN $DOWN $DOWN $DOWN $DOWN $DOWN $DOWN $DOWN $UP $UP $UP $UP $UP $UP
page home
a shell dumpsys meminfo $P | grep "TOTAL PSS"

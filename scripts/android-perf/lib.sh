# Helpers to drive a development build on an Android device over adb (a
# debug APK: go tool mygo build -debug -platform android/arm .). Source it.
#   DEVICE  the adb serial          TVUI  android (default, what a TV shows) or tv
S=${DEVICE:?DEVICE is the adb serial, as adb devices lists it}
P=dev.moho.app ACT=com.oboo.bowel.MainActivity F=/data/data/dev.moho.app/files
a() { adb -s "$S" "$@"; }
# launch [NAME=value…] starts the app afresh with frame statistics on.
launch() {
	a shell input keyevent KEYCODE_WAKEUP # a TV left alone shows its screen saver, over the app
	a shell am force-stop $P; a logcat -c
	local e="MYGO_FRAME_STATS=${STATS:-all}
MOHO_DEBUG_DIR=$F/dbg
MOHO_TV_UI=${TVUI:-android}" x
	for x in "$@"; do e="$e
$x"; done
	a shell "run-as $P mkdir -p files/dbg"
	a shell "am start -W -n $P/$ACT --es mygo.env '$e'" | grep -E "TotalTime|Error"
}
# drv runs a command of the app's debug driver (debug.go).
drv() { a shell "run-as $P sh -c 'rm -f files/dbg/out; echo \"$*\" > files/dbg/cmd; i=0; while [ \$i -lt 50 ] && [ ! -f files/dbg/out ]; do sleep 0.1; i=\$((i+1)); done; cat files/dbg/out'"; echo; }
shot() { a exec-out screencap -p >"$1"; }

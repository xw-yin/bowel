What a UIScrollView does under a finger, to hold MyGo's scrolling to on iOS (touch_cupertino_test.go).

Recorded on iOS 27.2 (iPhone 17 Pro simulator, 402×874 points, 60 Hz) from a UIScrollView 60000 points tall with `contentInsetAdjustmentBehavior = .never`, driven by touches synthesized in the app, one a refresh, each stamped with the refresh's time. UIKit's scrolling is the same code on a device; what a device adds is its screen's 120 Hz and a real finger's uneven samples.

Lines of a `.log`:

- `S` the view: its size, the screen's scale, where the content starts.
- `T time phase x y` a touch: phase 0 down, 1 moved, 3 lifted.
- `F time offset …` the content offset at a refresh, with the scroll view's tracking, dragging and decelerating.

`velocity.txt` has, for fingers moving unevenly, the speed the scroll view took as they lifted.

The files: `fling*` a finger at 300 to 9000 points a second; `edge*` a fling into the top; `pull*` a pull past the top, let go at rest or moving; `catch` a finger on a fling; `repeat` and `flicks-*` flicks one after another; `shortcatch` short drags each catching the last one's fling; `tapstop` flicks each stopped by a tap (which ends the run of flicks: no throw grows); `bouncecatch` and `reverse*` content pulled past the top and thrown back over it, which flings on into the content.

The app that made them is not in this copy of MyGo.

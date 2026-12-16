package main

import (
	"errors"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/camera"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 扫码 on iOS: mygo's camera plugin shows the back camera in the camera's
// dialog and reads the codes it sees itself (AVCaptureMetadataOutput), as
// the Flutter app's ScannerController did. The first use asks for the
// camera, with mygo.json's NSCameraUsageDescription. Imported for iOS
// alone: Android has its own scanner (internal/droidscan), and the plugin
// would bring CameraX and the camera's permission into its build.
func init() {
	phoneCamera = func(w *mygo.Window, onCode func(string)) (func(), func(), error) {
		if w == nil {
			return nil, nil, errors.ErrUnsupported
		}
		cam, err := camera.New(w, camera.Options{OnCode: func(c camera.Code) {
			w.Update(func() { onCode(c.Text) })
		}})
		if err != nil {
			return nil, nil, err
		}
		view := func() {
			ui.WebView(cam).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
		}
		return view, cam.Destroy, nil
	}
}

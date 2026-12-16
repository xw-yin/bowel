package main

// 安卓上的扫码：桌面在对话框里读摄像头的画面（qr.OpenCamera），安卓没有
// 这条路，改为打开系统的扫码界面（internal/droidscan，和 Flutter 版的
// scanQR 一样用 zxing-android-embedded），读到的文本照桌面那样填进添加栏。

import (
	"errors"
	"sync"

	"github.com/egoist/mygo/style"

	"github.com/oboo/moho/internal/droidscan"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
)

var (
	scanMu      sync.Mutex
	scanner     droidscan.Scanner // made by the first scan that could
	newScanner  = droidscan.NewScanner
	scanRunning bool // on the UI's thread only
)

// theScanner is the scanner, made the first time it is asked for. A
// failure is not kept: a later tap tries again.
func theScanner() (droidscan.Scanner, error) {
	scanMu.Lock()
	defer scanMu.Unlock()
	if scanner == nil {
		s, err := newScanner()
		if err != nil {
			return nil, err
		}
		scanner = s
	}
	return scanner, nil
}

// provScanPhone opens Android's scanner and fills the add bar with what it
// reads, as the camera's dialog does on a desktop.
func (u *UI) provScanPhone() {
	if u.win == nil || scanRunning {
		return
	}
	scanRunning = true
	go func() {
		text := ""
		sc, err := theScanner()
		if err == nil {
			text, err = sc.Scan(scanLook())
		}
		u.win.Update(func() {
			scanRunning = false
			u.provScanned(text, err)
		})
	}()
}

// provScanned is what the scanner gave: a code, nothing (the user went
// back), or why it could not.
func (u *UI) provScanned(text string, err error) {
	switch {
	case errors.Is(err, droidscan.ErrFromPicture): // 从相册选择: the menu's 从图片读取
		if u.app != nil {
			u.provQR(u.app.qrImageFile)
		}
	case errors.Is(err, droidscan.ErrNoCamera):
		u.scanToast(i18n.T("扫码要用相机：在系统设置里允许 Bowel 使用相机", "Scanning needs the camera: allow Bowel to use it in the system's settings"))
	case err != nil:
		u.scanToast(err.Error())
	case text == "":
	default:
		s, err := provider.FromQR([]string{text})
		if err != nil {
			u.scanToast(err.Error())
			return
		}
		u.provQRRead(s)
	}
}

// scanLook is how the scanner looks: the skin's accent on its dark paper
// (the scanner is dark whatever the app's appearance), and its words in
// the app's language.
func scanLook() droidscan.Look {
	p := *skinByID(themeSkin).pal(true)
	if p.accentOf != themeAccent {
		p.setAccent(themeAccent)
	}
	rgb := func(c style.Color) uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }
	return droidscan.Look{
		Accent: rgb(p.accent), OnAccent: rgb(p.onAccent),
		Hint:          i18n.T("将二维码放入框内", "Put the QR code in the frame"),
		Close:         i18n.T("关闭", "Close"),
		TorchOn:       i18n.T("打开手电筒", "Torch on"),
		TorchOff:      i18n.T("关闭手电筒", "Torch off"),
		Picture:       i18n.T("从相册选择", "From photos"),
		NeedCamera:    i18n.T("需要相机权限", "The camera is needed"),
		NeedCameraWhy: i18n.T("扫码要用相机。请在系统设置的权限里允许 Bowel 使用相机。", "Scanning needs the camera: allow Bowel to use it in the system's settings, under Permissions."),
		Settings:      i18n.T("去设置", "Open settings"),
		Cancel:        i18n.T("取消", "Cancel"),
	}
}

// scanToast shows msg as a toast, on the UI's thread.
func (u *UI) scanToast(msg string) {
	u.toasts.Update(func(m []string) []string { return append(m, msg) })
}

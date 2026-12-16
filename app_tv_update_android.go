package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/oboo/moho/internal/droidtv"
	"github.com/oboo/moho/internal/i18n"
)

func init() {
	installTVAPK = func(path string) error {
		d, err := droidtv.NewDevice()
		if err != nil {
			return err
		}
		msg := d.InstallUpdate(path)
		switch msg {
		case "installer-opened":
			return nil
		case "":
			return errors.New("Android did not open the installer")
		case "permission-settings":
			return errors.New(i18n.T("允许安装后，请再次按安装", "After allowing installs, return here and choose Install again"))
		case "permission-manual":
			return errors.New(i18n.T("请在系统设置中允许 Bowel 安装应用，再返回安装", "Allow Bowel to install apps in Android settings, then return and choose Install"))
		}
		if why, invalid := strings.CutPrefix(msg, "invalid-apk:"); invalid {
			return fmt.Errorf("%w: %s", errInvalidAPK, strings.TrimSpace(why))
		}
		return errors.New(msg)
	}
}

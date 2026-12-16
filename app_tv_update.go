package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const updateAPKReady = "apk-ready" // downloaded, not installed
var errInvalidAPK = errors.New("invalid APK")

var installTVAPK func(string) error // Android opens the system installer

func (a *App) tvAPKUpdate(up apkUpdate) *foundUpdate {
	path := filepath.Join(a.dataDir, "updates", "bowel-"+up.Version+"-"+up.Arch+".apk")
	return &foundUpdate{Version: up.Version, install: func(ctx context.Context, progress func(int64, int64)) error {
		if up.Arch == "" {
			return errors.New("no APK for this device in the release")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		// Keep at most one release in the private download directory.
		old, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "bowel-*.apk*"))
		for _, file := range old {
			if file != path {
				_ = os.Remove(file)
			}
		}
		// Only atomically completed downloads have a .apk name. Reuse one after
		// permission settings, cancellation in the installer, or a process restart.
		if info, err := os.Stat(path); err == nil && info.Size() > 0 && (up.Size == 0 || info.Size() == up.Size) {
			return nil
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		var err error
		for _, c := range a.apkClients() {
			err = downloadTVAPK(ctx, c, up, path, progress)
			c.CloseIdleConnections()
			if err == nil || ctx.Err() != nil {
				break
			}
		}
		return err
	}, confirmAPK: func() error {
		err := installTVAPK(path)
		if errors.Is(err, errInvalidAPK) {
			_ = os.Remove(path)
		}
		return err
	}}
}

// confirmAPKUpdate never marks the release installed: backing out of either
// Android screen leaves the downloaded package available for another OK.
func (a *App) confirmAPKUpdate() {
	u := &a.upd
	u.mu.Lock()
	if u.status != updateAPKReady || u.found == nil || u.found.confirmAPK == nil || !apkState.opening.CompareAndSwap(false, true) {
		u.mu.Unlock()
		return
	}
	found := u.found
	u.mu.Unlock()
	defer apkState.opening.Store(false)
	err := found.confirmAPK()
	u.mu.Lock()
	if u.found == found {
		u.errText = ""
		if err != nil {
			u.errText = err.Error()
			if errors.Is(err, errInvalidAPK) {
				u.status = updateFailed
			}
		}
	}
	u.mu.Unlock()
	u.changed()
}

func downloadTVAPK(ctx context.Context, c *http.Client, up apkUpdate, path string, progress func(int64, int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, up.URL, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download APK: %s", resp.Status)
	}
	total := up.Size
	if total == 0 {
		total = resp.ContentLength
	}
	if up.Size > 0 && resp.ContentLength >= 0 && resp.ContentLength != up.Size {
		return errors.New("unexpected APK size")
	}
	// The single download owns this path. Reopening truncates any incomplete
	// file left by process death; it is never shared with the installer.
	tmp := path + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	var done int64
	buf := make([]byte, 64*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err = f.Write(buf[:n]); err != nil {
				break
			}
			done += int64(n)
			progress(done, total)
		}
		if rerr != nil {
			if rerr != io.EOF {
				err = rerr
			}
			break
		}
	}
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if done == 0 || total > 0 && done != total {
		return errors.New("incomplete APK")
	}
	return os.Rename(tmp, path)
}

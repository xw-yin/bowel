package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/i18n"
)

func TestAPKUpdateArch(t *testing.T) {
	for goarch, want := range map[string]string{"arm64": "arm64", "arm": "armv7", "amd64": "arm64"} {
		if got := apkArch(goarch); got != want {
			t.Errorf("apkArch(%q) = %q, want %q", goarch, got, want)
		}
	}
	r := "https://github.com/21stware/bowel/releases"
	if got, want := apkURL(r, "v0.4.14", "arm"), r+"/download/v0.4.14/bowel-0.4.14-android-armv7.apk"; got != want {
		t.Errorf("apkURL = %q, want %q", got, want)
	}
	if got, want := apkURL(r, "v0.4.14", "arm64"), r+"/download/v0.4.14/bowel-0.4.14-android-arm64.apk"; got != want {
		t.Errorf("apkURL = %q, want %q", got, want)
	}
}

func TestAPKUpdateNewerVersion(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"0.4.14", "0.4.13", true},
		{"0.10.0", "0.9.9", true},
		{"1.0", "0.99.99", true},
		{"0.4.13", "0.4.13", false},
		{"0.4.13.0", "0.4.13", false},
		{"0.4.13.1", "0.4.13", true},
		{"0.4.12", "0.4.13", false},
		{"0.4.14", "dev", false},
		{"0.4.14-beta.1", "0.4.13", false},
		{"", "0.4.13", false},
	} {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

// releases answers as GitHub does: /latest redirects to the newest tag, and
// a file that is there redirects to where it is stored, which tells its
// size when it is not -1.
func apkReleases(t *testing.T, tag string, files ...string) *httptest.Server {
	sized := map[string]int64{}
	for _, f := range files {
		sized[f] = -1
	}
	return apkReleasesSized(t, tag, sized)
}

func apkReleasesSized(t *testing.T, tag string, files map[string]int64) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stored, isStored := strings.CutPrefix(r.URL.Path, "/objects")
		_, have := files[r.URL.Path]
		switch {
		case r.URL.Path == "/releases/latest":
			http.Redirect(w, r, srv.URL+"/releases/tag/"+tag, http.StatusFound)
		case have && r.Method == http.MethodHead:
			http.Redirect(w, r, srv.URL+"/objects"+r.URL.Path, http.StatusFound)
		case isStored && r.Method == http.MethodHead:
			if n := files[stored]; n >= 0 {
				w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAPKUpdateLatest(t *testing.T) {
	ctx := context.Background()
	srv := apkReleases(t, "v0.4.14", "/releases/download/v0.4.14/bowel-0.4.14-android-armv7.apk")
	rel := srv.URL + "/releases"

	up, err := latestAPK(ctx, srv.Client(), rel, "0.4.13", "arm")
	if err != nil || up == nil || up.Version != "0.4.14" || up.URL != rel+"/download/v0.4.14/bowel-0.4.14-android-armv7.apk" {
		t.Fatalf("armv7: %+v, %v", up, err)
	}
	// No arm64 file in this release: the release's page.
	up, err = latestAPK(ctx, srv.Client(), rel, "0.4.13", "arm64")
	if err != nil || up == nil || up.URL != rel+"/tag/v0.4.14" {
		t.Fatalf("arm64: %+v, %v", up, err)
	}
	if up, err := latestAPK(ctx, srv.Client(), rel, "0.4.14", "arm64"); err != nil || up != nil {
		t.Fatalf("current: %+v, %v", up, err)
	}
	if up, err := latestAPK(ctx, srv.Client(), rel, "0.5.0", "arm64"); err != nil || up != nil {
		t.Fatalf("newer than the latest: %+v, %v", up, err)
	}

	odd := apkReleases(t, "nightly")
	if _, err := latestAPK(ctx, odd.Client(), odd.URL+"/releases", "0.4.13", "arm64"); err == nil {
		t.Fatal("a tag that is no version: no error")
	}
}

// The found APK says which build it is and how big, as the release's
// storage answers; what cannot be found out is left unknown.
func TestAPKUpdatePackage(t *testing.T) {
	ctx := context.Background()
	srv := apkReleasesSized(t, "v0.5.1", map[string]int64{
		"/releases/download/v0.5.1/bowel-0.5.1-android-armv7.apk": 40504347,
		"/releases/download/v0.5.1/bowel-0.5.1-android-arm64.apk": -1,
	})
	rel := srv.URL + "/releases"
	up, err := latestAPK(ctx, srv.Client(), rel, "0.5.0", "arm")
	if err != nil || up == nil || up.Arch != "armv7" || up.Size != 40504347 {
		t.Fatalf("armv7: %+v, %v", up, err)
	}
	// The storage does not say the size.
	up, err = latestAPK(ctx, srv.Client(), rel, "0.5.0", "arm64")
	if err != nil || up == nil || up.Arch != "arm64" || up.Size != 0 {
		t.Fatalf("arm64 without a size: %+v, %v", up, err)
	}
	// No APK: the release's page, which is neither.
	none := apkReleases(t, "v0.5.1")
	up, err = latestAPK(ctx, none.Client(), none.URL+"/releases", "0.5.0", "arm64")
	if err != nil || up == nil || up.Arch != "" || up.Size != 0 {
		t.Fatalf("release page: %+v, %v", up, err)
	}
}

func TestAPKPackageText(t *testing.T) {
	i18n.Set("zh")
	t.Cleanup(func() { i18n.Set("zh") })
	for _, c := range []struct {
		arch string
		size int64
		want string
	}{
		{"arm64", 39653945, "安装包 arm64 · 37.8 MB"},
		{"armv7", 0, "安装包 armv7 · 大小未知"},
		{"", 0, "安装包 架构未知 · 大小未知"},
	} {
		if got := apkPackageText(c.arch, c.size); got != c.want {
			t.Errorf("apkPackageText(%q, %d) = %q, want %q", c.arch, c.size, got, c.want)
		}
	}
	i18n.Set("en")
	if got, want := apkPackageText("", 0), "Package: unknown architecture · unknown size"; got != want {
		t.Errorf("en = %q, want %q", got, want)
	}
}

// The found update opens instead of installing: no download, no restart.
func TestAPKUpdateOpens(t *testing.T) {
	a := &App{}
	opened := 0
	a.upd.found, a.upd.status = &foundUpdate{Version: "9.9.9", open: func() { opened++ }}, updateAvailable
	a.startUpdate()
	if opened != 1 {
		t.Fatalf("opened %d times", opened)
	}
	if v := a.updateView(); v == nil || v.Status != updateAvailable {
		t.Fatalf("status after open: %+v", v)
	}
}

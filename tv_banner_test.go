package main

import (
	"os"
	"path/filepath"
	"testing"
)

// tvBanner is Android TV's launcher banner of the mygo build (mygo.json's
// android.tvBanner): the icon's line and color on 320 by 180 dp.
const tvBanner = "assets/android/tv_banner.xml"

// TestTVBanner keeps the banner in step with logo.go's line; with
// MOHO_TV_BANNER=write it writes it.
func TestTVBanner(t *testing.T) {
	want := bannerVector(logoCurve(t), .6, "#FFDDFB4C", "#FF171615")
	if os.Getenv("MOHO_TV_BANNER") == "write" {
		if err := os.WriteFile(filepath.FromSlash(tvBanner), []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(filepath.FromSlash(tvBanner))
	if err != nil || string(got) != want {
		t.Fatalf("%s is not the logo's banner (err %v): run MOHO_TV_BANNER=write go test -run TestTVBanner .", tvBanner, err)
	}
}

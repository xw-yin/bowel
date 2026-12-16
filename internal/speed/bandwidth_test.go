package speed

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

// paced serves chunk bytes every tick, n times.
func paced(chunk, n int, tick time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, chunk)
		for i := 0; i < n; i++ {
			if _, err := w.Write(b); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-time.After(tick):
			case <-r.Context().Done():
				return
			}
		}
	}
}

// slowStart is a body of 100 bytes at once, nothing for 100 ms, then 10 KB
// every 10 ms, 40 times: 8 Mbit/s once under way.
type slowStart struct{ reads int }

func (b *slowStart) Read(p []byte) (int, error) {
	b.reads++
	switch {
	case b.reads == 1:
		return copy(p, make([]byte, 100)), nil
	case b.reads == 2:
		time.Sleep(100 * time.Millisecond)
	case b.reads <= 41:
		time.Sleep(10 * time.Millisecond)
	default:
		return 0, io.EOF
	}
	return copy(p, make([]byte, 10_000)), nil
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// On synctest's clock, with no socket in between: on the real one, a busy
// machine stretches the 10 ms and the rate with it.
func TestDownloadMeasuresPastTheWarmup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(&slowStart{})}, nil
		})}
		got, err := download(t.Context(), client, "http://speed.test/", 5*time.Second, 1<<30, 120*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		if got.BitsPerSec != 8_000_000 {
			t.Errorf("rate %d bit/s, want 8000000", got.BitsPerSec)
		}
		if got.Bytes != 100+400_000 {
			t.Errorf("bytes %d", got.Bytes)
		}
	})
}

func TestDownloadStopsAtTheCapAndTheTime(t *testing.T) {
	srv := httptest.NewServer(paced(10_000, 1000, 5*time.Millisecond))
	defer srv.Close()
	got, err := download(context.Background(), srv.Client(), srv.URL, 5*time.Second, 55_000, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bytes != 55_000 {
		t.Errorf("cap: read %d bytes", got.Bytes)
	}
	start := time.Now()
	got, err = download(context.Background(), srv.Client(), srv.URL, 150*time.Millisecond, 1<<30, 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("time limit: ran %v", d)
	}
	if got.BitsPerSec <= 0 {
		t.Errorf("no rate: %+v", got)
	}
}

func TestDownloadShortIsMeasuredWhole(t *testing.T) {
	srv := httptest.NewServer(paced(10_000, 5, 10*time.Millisecond))
	defer srv.Close()
	got, err := download(context.Background(), srv.Client(), srv.URL, 5*time.Second, 1<<30, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got.BitsPerSec <= 0 || got.Bytes != 50_000 {
		t.Errorf("%+v", got)
	}
}

func TestDownloadFailures(t *testing.T) {
	notFound := httptest.NewServer(http.NotFoundHandler())
	defer notFound.Close()
	if _, err := download(context.Background(), notFound.Client(), notFound.URL, time.Second, 1<<20, 10*time.Millisecond); err == nil {
		t.Error("a 404 was measured")
	}
	empty := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer empty.Close()
	if _, err := download(context.Background(), empty.Client(), empty.URL, time.Second, 1<<20, 10*time.Millisecond); err == nil {
		t.Error("an empty answer was measured")
	}
}

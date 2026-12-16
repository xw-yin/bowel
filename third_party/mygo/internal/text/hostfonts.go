package text

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"sync"
)

// hostFonts are the fonts registered with a host whose registry is the
// process's, not an engine's, as Android's: each System New makes
// replays the app's fonts in its engine (takeAppFonts), which would
// otherwise have the host read each again, and keep each copy (#3361).
type hostFonts struct {
	mu    sync.Mutex
	fonts []hostFont
}

type hostFont struct {
	data   []byte
	family string // as registered: empty has the host name it
	name   string // the family the host gave it
	sum    []byte // of data
}

// register has add register data under family with the host once, and
// returns the family the host gave it then. A font add failed to
// register is tried again the next time.
func (h *hostFonts) register(data []byte, family string, add func([]byte, string) (string, error)) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, f := range h.fonts {
		if f.family == family && bytes.Equal(f.data, data) {
			return f.name, nil
		}
	}
	name, err := add(data, family)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	h.fonts = append(h.fonts, hostFont{data, family, name, sum[:8]})
	return name, nil
}

// sums tells the fonts registered that a list of families names, whose
// data another version of the app may change under the same name.
func (h *hostFonts) sums(families string) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []byte
	for _, f := range h.fonts {
		if strings.Contains(families, f.name) {
			out = append(out, f.sum...)
		}
	}
	return out
}

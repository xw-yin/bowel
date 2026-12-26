package mihomo

import (
	"context"
	"encoding/json"
	"hash/maphash"
	"io"
	"net/http"
	"sync"
)

// kept is the last answer of an address that is read every few seconds and
// says the same nearly every time: the groups of a subscription of 1000 nodes
// are 440 KB and its nodes 1.6 MB, which change only when a test ends or a
// group moves. Read into values each time, they are most of what an idle
// client allocates.
//
// While the answer stands it is only hashed, as it comes in, and the values
// made of it the last time are given again: they are shared, and not to be
// written to. One that turns out to be another is asked for once more, to be
// read; then answers are read as they come until two in a row are the same,
// so that a list on the move, as while its nodes are tested, is not asked
// for twice each time.
type kept[T any] struct {
	mu   sync.Mutex
	last keptAnswer[T]
}

type keptAnswer[T any] struct {
	val   T
	sum   uint64
	have  bool
	still bool // the one before it was the same
}

// keptSeed makes the sums this run's own: the core answers with names and
// tests that come from elsewhere.
var keptSeed = maphash.MakeSeed()

// getKept is GET path, by k. It does not hold k while the core answers: of
// two reads at once each gets an answer, and the later one is kept.
func getKept[T any, P interface {
	*T
	tidy()
}](ctx context.Context, c *Client, path string, k *kept[T]) (T, error) {
	k.mu.Lock()
	was := k.last
	k.mu.Unlock()
	if was.still {
		sum, err := c.sum(ctx, path)
		if err != nil {
			var none T
			return none, err
		}
		if sum == was.sum {
			return was.val, nil
		}
	}
	now := keptAnswer[T]{have: true}
	var h maphash.Hash
	h.SetSeed(keptSeed)
	err := c.get(ctx, path, func(body io.Reader) error {
		if err := json.NewDecoder(io.TeeReader(body, &h)).Decode(&now.val); err != nil {
			return err
		}
		return hashRest(&h, body) // what the decoder had no need of
	})
	if err != nil {
		var none T
		return none, err
	}
	now.sum = h.Sum64()
	if was.have && was.sum == now.sum {
		now.val, now.still = was.val, true
	} else {
		P(&now.val).tidy()
	}
	k.mu.Lock()
	k.last = now
	k.mu.Unlock()
	return now.val, nil
}

// sum hashes the answer of GET path.
func (c *Client) sum(ctx context.Context, path string) (uint64, error) {
	var h maphash.Hash
	h.SetSeed(keptSeed)
	err := c.get(ctx, path, func(body io.Reader) error { return hashRest(&h, body) })
	return h.Sum64(), err
}

// hashBufs are what hashRest reads into: a new one each time would be the
// largest thing a read of an unchanged answer allocates.
var hashBufs = sync.Pool{New: func() any { return new([32 << 10]byte) }}

func hashRest(h *maphash.Hash, body io.Reader) error {
	buf := hashBufs.Get().(*[32 << 10]byte)
	defer hashBufs.Put(buf)
	_, err := io.CopyBuffer(h, body, buf[:])
	return err
}

// get has read take the answer of GET path.
func (c *Client) get(ctx context.Context, path string, read func(body io.Reader) error) error {
	resp, err := c.send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return read(resp.Body)
}

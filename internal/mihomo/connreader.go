package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"slices"
	"strconv"
	"unique"
)

// ConnectionReader reads GET /connections for a caller that asks every
// second and keeps what it was told: hundreds of connections, of which all
// but a few were there the last time, with the same host, process and rule.
// Of those only the bytes and the chain are read, and nothing is allocated.
type ConnectionReader struct {
	// Known gives what the caller has of the connection id, if it has it.
	// It is not to keep id.
	Known func(id []byte) (Seen, bool)

	dec   *jsontext.Decoder
	conns []Connection
	text  []byte
}

// Seen is a connection as an earlier answer had it.
type Seen struct {
	ID     string
	Chains []string
}

// Read is Connections, except that a known connection has only its ID,
// Upload, Download and Chains, which is Seen's own while it stands. What
// it gives holds until the next Read.
func (r *ConnectionReader) Read(ctx context.Context, c *Client) (Snapshot, error) {
	var s Snapshot
	err := c.get(ctx, "/connections", func(body io.Reader) error { return r.read(body, &s) })
	return s, err
}

// connSpare is how many connections more than the last answer had the next
// one has room for: a burst's thousands are given back once they are over.
const connSpare = 256

func (r *ConnectionReader) read(body io.Reader, s *Snapshot) error {
	if r.dec == nil {
		r.dec = new(jsontext.Decoder)
	}
	// As encoding/json reads them: a name twice or text that is not UTF-8
	// is no reason to lose the poll.
	r.dec.Reset(body, jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	defer r.dec.Reset(bytes.NewReader(nil)) // holds on to no answer
	err := fields(r.dec, func(name []byte) error {
		switch string(name) {
		case `"downloadTotal"`:
			return readInt(r.dec, &s.DownloadTotal)
		case `"uploadTotal"`:
			return readInt(r.dec, &s.UploadTotal)
		case `"memory"`:
			return readInt(r.dec, &s.Memory)
		case `"connections"`:
			var err error
			s.Connections, err = r.connections()
			return err
		}
		return r.dec.SkipValue()
	})
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, body) // to its end, or the connection is not used again
	return err
}

func (r *ConnectionReader) connections() ([]Connection, error) {
	list := r.conns[:0]
	err := items(r.dec, func() error {
		list = append(list, Connection{})
		return r.connection(&list[len(list)-1])
	})
	if err != nil {
		return nil, err
	}
	clear(list[len(list):cap(list)]) // connections that are gone
	if cap(list) > 2*(len(list)+connSpare) {
		list = slices.Clip(slices.Clone(list))
	}
	r.conns = list
	return list, nil
}

func (r *ConnectionReader) connection(c *Connection) error {
	known := false
	return fields(r.dec, func(name []byte) error {
		var into any
		switch string(name) {
		case `"id"`:
			v, err := r.dec.ReadValue()
			if err != nil {
				return err
			}
			if v.Kind() == '"' {
				if seen, ok := r.Known(v[1 : len(v)-1]); ok {
					known = true
					c.ID, c.Chains = seen.ID, seen.Chains
					return nil
				}
			}
			return json.Unmarshal(v, &c.ID)
		case `"upload"`:
			return readInt(r.dec, &c.Upload)
		case `"download"`:
			return readInt(r.dec, &c.Download)
		case `"chains"`:
			return r.chains(&c.Chains)
		case `"metadata"`:
			into = &c.Metadata
		case `"start"`:
			into = &c.Start
		case `"rule"`:
			into = &c.Rule
		case `"rulePayload"`:
			into = &c.RulePayload
		}
		if known || into == nil {
			return r.dec.SkipValue()
		}
		v, err := r.dec.ReadValue()
		if err != nil {
			return err
		}
		return json.Unmarshal(v, into)
	})
}

// chains reads a chain over the one there was: the same slice when it is the
// same, as nearly always, a new one otherwise. A chain is made of a few
// groups and nodes, which are the same strings for every connection.
func (r *ConnectionReader) chains(chain *[]string) error {
	old, n, same := *chain, 0, true
	next := old
	err := items(r.dec, func() error {
		v, err := r.dec.ReadValue()
		if err != nil {
			return err
		}
		if r.text, err = jsontext.AppendUnquote(r.text[:0], v); err != nil {
			return err
		}
		if same && n < len(old) && string(r.text) == old[n] {
			n++
			return nil
		}
		if same {
			same, next = false, slices.Clone(old[:n])
		}
		next = append(next, unique.Make(string(r.text)).Value())
		return nil
	})
	if same && n < len(old) {
		next = slices.Clone(old[:n])
	}
	*chain = next
	return err
}

// fields has field read the value of each of an object's names, which it is
// given with their quotes; null has none.
func fields(dec *jsontext.Decoder, field func(name []byte) error) error {
	open, err := begin(dec, '{')
	if !open {
		return err
	}
	for dec.PeekKind() != '}' {
		name, err := dec.ReadValue()
		if err != nil {
			return err
		}
		if err := field(name); err != nil {
			return err
		}
	}
	_, err = dec.ReadToken()
	return err
}

// items has item read each value of an array; null has none.
func items(dec *jsontext.Decoder, item func() error) error {
	open, err := begin(dec, '[')
	if !open {
		return err
	}
	for dec.PeekKind() != ']' {
		if err := item(); err != nil {
			return err
		}
	}
	_, err = dec.ReadToken()
	return err
}

// begin reads the start of an object or array; false for null.
func begin(dec *jsontext.Decoder, kind jsontext.Kind) (bool, error) {
	t, err := dec.ReadToken()
	if err != nil || t.Kind() == 'n' {
		return false, err
	}
	if t.Kind() != kind {
		return false, fmt.Errorf("mihomo: %v where %v was expected", t.Kind(), kind)
	}
	return true, nil
}

func readInt(dec *jsontext.Decoder, n *int64) error {
	v, err := dec.ReadValue()
	if err != nil || v.Kind() == 'n' {
		return err
	}
	*n, err = strconv.ParseInt(string(v), 10, 64)
	return err
}

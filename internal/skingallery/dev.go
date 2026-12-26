package skingallery

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"time"
)

// devPack is a folder loaded for development (Settings → 皮肤 → 从文件夹
// 载入): drawn from where it is, and drawn again on every save.
type devPack struct {
	dir  string
	done chan struct{}
}

func (d *devPack) stop() { close(d.done) }

// WatchEvery is how often a development folder is looked at for saves.
var WatchEvery = 500 * time.Millisecond

// LoadDir checks the pack in dir and registers it from there, without
// copying it. It then watches the folder: each save is checked again and,
// when it passes, registered again; changed is told either way, with the
// findings (nil when it passed). It answers the pack's id.
func (s *Store) LoadDir(dir string, changed func(id string, err error)) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	m, fs := Check(dir, "", s.schema(), s.Engine)
	if len(fs) > 0 {
		return "", fs
	}
	if !ValidID(m.ID) {
		return "", fmt.Errorf("%q is not a skin id", m.ID)
	}
	if s.Registry != nil {
		if err := s.Registry.Register(dir); err != nil {
			return "", err
		}
	}
	d := &devPack{dir: dir, done: make(chan struct{})}
	s.mu.Lock()
	if s.dev == nil {
		s.dev = map[string]*devPack{}
	}
	if old := s.dev[m.ID]; old != nil {
		old.stop()
	}
	s.dev[m.ID] = d
	s.mu.Unlock()
	go s.watch(d, m.ID, changed)
	return m.ID, nil
}

func (s *Store) watch(d *devPack, id string, changed func(string, error)) {
	last := stamp(d.dir)
	t := time.NewTicker(WatchEvery)
	defer t.Stop()
	for {
		select {
		case <-d.done:
			return
		case <-t.C:
		}
		now := stamp(d.dir)
		if now == last {
			continue
		}
		last = now
		m, fs := Check(d.dir, "", s.schema(), s.Engine)
		var err error
		switch {
		case len(fs) > 0:
			err = fs
		case m.ID != id:
			err = fmt.Errorf("id: %q changed to %q; load the folder again", id, m.ID)
		case s.Registry != nil:
			err = s.Registry.Register(d.dir)
		}
		if changed != nil {
			changed(id, err)
		}
	}
}

// stamp sums what changes when a file in dir is saved.
func stamp(dir string) string {
	var n int
	var latest time.Time
	var size int64
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			n++
			size += info.Size()
			if info.ModTime().After(latest) {
				latest = info.ModTime()
			}
		}
		return nil
	})
	return fmt.Sprint(n, size, latest.UnixNano())
}

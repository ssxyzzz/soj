package voice

import (
	"bytes"
	"container/list"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

const (
	maxEntries = 32768
	maxBytes   = 1 << 30
)

var fileName = regexp.MustCompile("^[0-9a-f]{64}[.]opus$")

type fileEntry struct {
	key  string
	size int64
}

type cache struct {
	mu    sync.Mutex
	dir   string
	files map[string]*list.Element
	lru   list.List
	size  int64
}

func openCache(dir string) (*cache, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	c := &cache{dir: dir, files: make(map[string]*list.Element)}
	fd, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer fd.Close()
	entries, err := fd.Readdir(maxEntries + 128)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) >= maxEntries+128 {
		return nil, errors.New("voice cache directory too large")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ModTime().Before(entries[j].ModTime()) })
	for _, e := range entries {
		if !e.Mode().IsRegular() {
			continue
		}
		if strings.HasPrefix(e.Name(), ".pending-") {
			_ = os.Remove(filepath.Join(dir, e.Name()))
			continue
		}
		if fileName.MatchString(e.Name()) {
			c.insert(strings.TrimSuffix(e.Name(), ".opus"), e.Size())
		}
	}
	return c, c.trim(0)
}

func (c *cache) path(key string) string { return filepath.Join(c.dir, key+".opus") }

func (c *cache) has(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	el := c.files[key]
	if el == nil {
		return false
	}
	c.lru.MoveToBack(el)
	return true
}

func (c *cache) insert(key string, size int64) {
	c.files[key] = c.lru.PushBack(fileEntry{key, size})
	c.size += size
}

func (c *cache) remove(el *list.Element) error {
	e := el.Value.(fileEntry)
	if err := os.Remove(c.path(e.key)); err != nil && !os.IsNotExist(err) {
		return err
	}
	c.lru.Remove(el)
	c.size -= e.size
	delete(c.files, e.key)
	return nil
}

func (c *cache) trim(extra int64) error {
	for c.size+extra > maxBytes || len(c.files) >= maxEntries {
		if err := c.remove(c.lru.Front()); err != nil {
			return err
		}
	}
	return nil
}

func (c *cache) read(key string) []byte {
	c.mu.Lock()
	elem := c.files[key]
	c.mu.Unlock()
	if elem == nil {
		return nil
	}
	f, err := os.Open(c.path(key))
	if err == nil {
		body, readErr := io.ReadAll(io.LimitReader(f, maxClip+1))
		_ = f.Close()
		if readErr == nil && len(body) <= maxClip && bytes.HasPrefix(body, []byte("OggS")) {
			return body
		}
	}
	c.mu.Lock()
	if c.files[key] == elem {
		_ = c.remove(elem)
	}
	c.mu.Unlock()
	return nil
}

func (c *cache) write(key string, content []byte) error {
	if len(content) > maxClip || !bytes.HasPrefix(content, []byte("OggS")) {
		return errors.New("invalid audio")
	}
	f, err := os.CreateTemp(c.dir, ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(content)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	size := int64(len(content))
	if err = c.trim(size); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), c.path(key)); err != nil {
		return err
	}
	c.insert(key, size)
	return nil
}

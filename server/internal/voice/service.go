// Package voice prepares short, independently playable Ogg Opus clips.
// The cache contains derived audio only. Access is always checked by the HTTP handler.
package voice

import (
	"container/list"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"soj/internal/courseware"
)

const (
	Default       = "suqing"
	AzureXiaoxiao = "azure-xiaoxiao"
	maxPending    = 2048
	maxScripts    = 64
)

// AzureSpeech 预留服务端晓晓适配点。默认不注入，不发出云端请求。
// 实现只接收已授权的逐步讲稿，须遵守 ctx 的期限，输出单段 Ogg Opus。
// CacheVersion 包含模型、读音规则和编码版本，不得包含凭据。
type AzureSpeech interface {
	CacheVersion() string
	Synthesize(ctx context.Context, text string, speed float64) ([]byte, error)
}

func (s *Service) Supports(name string) bool {
	return name == Default || (name == AzureXiaoxiao && s.azure != nil)
}

type task struct {
	key   string
	req   request
	ready chan struct{}
	elem  *list.Element
	bytes []byte
	err   error
}

type scriptEntry struct {
	s  *courseware.Script
	at time.Time
}

type Service struct {
	azure              AzureSpeech
	revision           string
	mu                 sync.Mutex
	scripts            map[string]scriptEntry
	jobs               map[string]*task
	urgent, background list.List
	wake               chan struct{}
	disk               *cache
	render             func(context.Context, request) ([]byte, error)
}

func New(ctx context.Context, path, dir string, azure AzureSpeech) (*Service, error) {
	// 内容相同的讲稿可以跨课时复用。发音、合成或编码规则变化则自动换键。
	h := sha256.New()
	for _, name := range []string{"SHA256SUMS", "pronunciation.txt", "worker.mjs"} {
		f, err := os.Open(filepath.Join(path, name))
		if err != nil {
			return nil, err
		}
		_, err = io.CopyN(h, f, 1<<20)
		_ = f.Close()
		if !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("cannot fingerprint voice asset %s", name)
		}
		h.Write([]byte{0})
	}
	p := &process{path: path}
	d, err := openCache(dir)
	if err != nil {
		return nil, err
	}
	s := newService(d, p.synth)
	s.azure = azure
	s.revision = fmt.Sprintf("%x", h.Sum(nil))
	go func() { defer p.close(); s.work(ctx) }()
	return s, nil
}

func newService(d *cache, render func(context.Context, request) ([]byte, error)) *Service {
	return &Service{disk: d, render: render, wake: make(chan struct{}, 1), jobs: map[string]*task{}, scripts: map[string]scriptEntry{}}
}

// Remember validated text separately so a cache hit doesn't read a large HTML pack.
// An immutable pack ID or an owner-checked staging ID is the only valid lookup key.
func (s *Service) Remember(id string, sc *courseware.Script) {
	if sc == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.scripts) >= maxScripts {
		var oldest string
		for k, v := range s.scripts {
			if oldest == "" || v.at.Before(s.scripts[oldest].at) {
				oldest = k
			}
		}
		delete(s.scripts, oldest)
	}
	s.scripts[id] = scriptEntry{sc, time.Now()}
}

func (s *Service) Lookup(id string) *courseware.Script {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.scripts[id]
	if e.s != nil {
		e.at = time.Now()
		s.scripts[id] = e
	}
	return e.s
}

var ErrBusy = errors.New("speech queue busy")
var ErrPending = errors.New("speech not ready")

func (s *Service) keyFor(r request) string {
	revision := s.revision
	if r.Voice == AzureXiaoxiao && s.azure != nil {
		revision = s.azure.CacheVersion()
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%g|%s", revision, r.Voice, r.Speed, r.Text))))
}

// One single-flight entry per distinct clip. Playback can promote a pending
// pre-render without interrupting the currently running utterance.
func (s *Service) submit(r request, urgent bool) (*task, error) {
	key := s.keyFor(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[key]; j != nil {
		if urgent && j.elem != nil {
			s.background.Remove(j.elem)
			s.urgent.PushBack(j)
			j.elem = nil
		}
		return j, nil
	}
	if s.disk.has(key) {
		return nil, nil
	}
	if len(s.jobs) >= maxPending || (!urgent && len(s.jobs) >= maxPending-128) {
		return nil, ErrBusy
	}
	j := &task{key: key, req: r, ready: make(chan struct{})}
	s.jobs[key] = j
	if urgent {
		s.urgent.PushBack(j)
	} else {
		j.elem = s.background.PushBack(j)
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return j, nil
}

func (s *Service) Warm(sc *courseware.Script) {
	for _, txt := range sc.Lines {
		if _, err := s.submit(request{Default, txt, sc.Speed}, false); err != nil {
			return
		}
	}
}

func (s *Service) Clip(ctx context.Context, sc *courseware.Script, name string, step int) ([]byte, error) {
	if !s.Supports(name) || step < 0 || step >= len(sc.Lines) {
		return nil, errors.New("bad narration step")
	}
	r := request{name, sc.Lines[step], sc.Speed}
	j, err := s.submit(r, true)
	if err != nil {
		return nil, err
	}
	if j == nil {
		if body := s.disk.read(s.keyFor(r)); len(body) > 0 {
			return body, nil
		}
		return nil, ErrPending
	}
	// A bounded rendezvous avoids a burst of retries for students in the same class.
	timer := time.NewTimer(650 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrPending
	case <-j.ready:
		return j.bytes, j.err
	}
}

func (s *Service) pop() *task {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, q := range []*list.List{&s.urgent, &s.background} {
		if e := q.Front(); e != nil {
			j := q.Remove(e).(*task)
			j.elem = nil
			return j
		}
	}
	return nil
}

func (s *Service) work(ctx context.Context) {
	for ctx.Err() == nil {
		j := s.pop()
		if j == nil {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			}
			continue
		}
		deadline, cancel := context.WithTimeout(ctx, 12*time.Second)
		var b []byte
		var err error
		if j.req.Voice == AzureXiaoxiao && s.azure != nil {
			b, err = s.azure.Synthesize(deadline, j.req.Text, j.req.Speed)
		} else {
			b, err = s.render(deadline, j.req)
		}
		cancel()
		if err == nil {
			err = s.disk.write(j.key, b)
		}
		s.mu.Lock()
		j.bytes, j.err = b, err
		delete(s.jobs, j.key)
		close(j.ready)
		s.mu.Unlock()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("分步配音失败", "component", "voice", "voice", j.req.Voice, "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

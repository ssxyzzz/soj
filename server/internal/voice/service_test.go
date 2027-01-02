package voice

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"soj/internal/courseware"
)

func TestVoiceQueue(t *testing.T) {
	d, err := openCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := newService(d, nil)
	sc := &courseware.Script{Lines: []string{"第一句", "第二句", "第二句"}, Speed: 1}
	s.Warm(sc)
	j, err := s.submit(request{Default, "第二句", 1}, true)
	if err != nil || len(s.jobs) != 2 || s.pop() != j || s.pop().req.Text != "第一句" || s.pop() != nil {
		t.Fatal("播放请求应复用并优先取出已入队的步骤")
	}
	if _, err = s.Clip(t.Context(), sc, "unknown", 0); err == nil {
		t.Fatal("invalid voice accepted")
	}
	if _, err = s.Clip(t.Context(), sc, Default, 3); err == nil {
		t.Fatal("invalid step accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = s.Clip(ctx, sc, Default, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestClassroomReuse(t *testing.T) {
	dir := t.TempDir()
	d, err := openCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	var n atomic.Int64
	render := func(_ context.Context, r request) ([]byte, error) {
		n.Add(1)
		return []byte("OggS" + r.Voice + r.Text), nil
	}
	s := newService(d, render)
	go s.work(t.Context())
	sc := &courseware.Script{Speed: 1, Lines: []string{"甲", "乙"}}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := s.Clip(t.Context(), sc, "suqing", 0)
			if err != nil || string(got) != "OggSsuqing甲" {
				t.Errorf("片段 %q, %v", got, err)
			}
		})
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("重复合成 %d", n.Load())
	}
	if s.Supports(AzureXiaoxiao) {
		t.Fatal("未注册云提供者却接受请求")
	}
	other := &courseware.Script{Speed: .9, Lines: sc.Lines}
	if _, err := s.Clip(t.Context(), other, Default, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Clip(t.Context(), sc, Default, 1); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 3 {
		t.Fatal("语速和讲稿应分别缓存")
	}
	again, err := openCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	hit := newService(again, nil)
	b, err := hit.Clip(t.Context(), sc, Default, 1)
	if err != nil || string(b) != "OggSsuqing乙" {
		t.Fatal("重启后应复用缓存", err)
	}
}

func TestVoiceFailureCanRetry(t *testing.T) {
	d, err := openCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := newService(d, func(context.Context, request) ([]byte, error) { return nil, errors.New("unavailable") })
	go s.work(t.Context())
	sc := &courseware.Script{Speed: 1, Lines: []string{"测试"}}
	if _, err := s.Clip(t.Context(), sc, Default, 0); err == nil {
		t.Fatal("should fail")
	}
	key := s.keyFor(request{Default, "测试", 1})
	if d.has(key) {
		t.Fatal("failed job cached")
	}
	if job, err := s.submit(request{Default, "测试", 1}, true); err != nil || job == nil {
		t.Fatal("failed job not retryable")
	}
}

// Optional integration test for developer machines with the same tools as the image.
func TestMiliOpus(t *testing.T) {
	for _, name := range []string{"node", "nice", "opusenc"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(name + " absent")
		}
	}
	if _, err := os.Stat("../../voice/worker.mjs"); err != nil {
		t.Fatal(err)
	}
	p := &process{path: filepath.Join("..", "..", "voice")}
	defer p.close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	b, err := p.synth(ctx, request{Default, "执行这一行代码。重新计算边的权重。", 1})
	if err != nil || !bytes.HasPrefix(b, []byte("OggS")) || !bytes.Contains(b, []byte("OpusHead")) {
		t.Fatalf("%s: %v", Default, err)
	}
}

type azureStub struct{}

func (azureStub) CacheVersion() string { return "stub-1" }
func (azureStub) Synthesize(ctx context.Context, text string, speed float64) ([]byte, error) {
	if _, ok := ctx.Deadline(); !ok || speed != 1 {
		return nil, errors.New("missing deadline or speed")
	}
	return []byte("OggS" + text), nil
}

func TestAzureDisabledUnlessInjected(t *testing.T) {
	d, err := openCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := newService(d, nil)
	sc := &courseware.Script{Lines: []string{"上一行"}, Speed: 1}
	if _, err = s.Clip(t.Context(), sc, AzureXiaoxiao, 0); err == nil {
		t.Fatal("Azure enabled by default")
	}
	s.azure = azureStub{}
	if s.keyFor(request{Default, "上一行", 1}) == s.keyFor(request{AzureXiaoxiao, "上一行", 1}) {
		t.Fatal("provider cache collision")
	}
	go s.work(t.Context())
	b, err := s.Clip(t.Context(), sc, AzureXiaoxiao, 0)
	if err != nil || string(b) != "OggS上一行" {
		t.Fatal("provider injection failed", err)
	}
}

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOutputStreamLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/file/stream" {
			w.(http.Flusher).Flush()
		}
		_, _ = io.WriteString(w, "1234")
	}))
	defer srv.Close()
	c := New(srv.URL)
	for _, id := range []string{"known", "stream"} {
		for _, max := range []int64{3, 4, 5} {
			stream, err := c.OpenFile(t.Context(), id, max)
			var data []byte
			if err == nil {
				data, err = io.ReadAll(stream)
				stream.Close()
			}
			if max == 3 {
				if !errors.Is(err, ErrOutputTooLarge) {
					t.Fatalf("超过上限未拒绝 %q: %v", id, err)
				}
			} else if err != nil || string(data) != "1234" {
				t.Fatalf("未完整读取 %q: %v", id, err)
			}
		}
	}
}

func TestUploadFileStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/file" {
			t.Errorf("错误地址 %s %s", r.Method, r.URL.Path)
		}
		mr, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		part, err := mr.NextPart()
		if err != nil {
			t.Error(err)
			return
		}
		data, err := io.ReadAll(part)
		if err != nil || part.FormName() != "file" || string(data) != "你好\n" {
			t.Errorf("文件体异常 %q, %v", data, err)
		}
		_ = json.NewEncoder(w).Encode("dataID")
	}))
	defer srv.Close()
	src := "你好\n"
	id, err := New(srv.URL).UploadFile(t.Context(), strings.NewReader(src), int64(len(src)))
	if err != nil || id != "dataID" {
		t.Fatalf("上传失败 %s, %v", id, err)
	}
}

func TestCollectorReservation(t *testing.T) {
	const mem = 128 << 20
	const cap = 256 << 20
	for _, n := range []int{1, 2} {
		cmd := Cmd{MemoryLimit: mem, CopyOutCached: []string{"stdout"}, Files: []File{Stdin(""), Pipe("stdout", cap), Pipe("stderr", 1<<20)}}
		if n == 2 {
			cmd.Files = append(cmd.Files, Pipe("answer", cap))
			cmd.CopyOutCached = append(cmd.CopyOutCached, "answer")
		}
		c := New("http://unused")
		c.Budget = reserveFunc(func(_ context.Context, size int64, _ time.Duration) (func(), error) {
			if want := int64(mem + n*cap); size != want {
				t.Errorf("预留 %d，期望 %d", size, want)
			}
			return nil, context.Canceled
		})
		if _, err := c.Run(t.Context(), []Cmd{cmd}); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

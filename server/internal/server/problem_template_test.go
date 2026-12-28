package server

import (
	"net/http"
	"sync"
	"testing"

	"soj/internal/repo"
	"soj/internal/testdata"
)

// 直接写临时卷，让并发的首批详情请求首次调用 provider。用 -race 检查初始化与读模板之间的竞争。
func TestGetProblemConcurrentTemplate(t *testing.T) {
	const path = "data/template.cpp"
	const template = "int add(int a, int b) { return a + b; }\n"
	f := baseFake()
	f.problems[7] = &repo.Problem{ID: 7, Type: repo.TypeFunction, TemplateFile: path}
	h := newTestHandlers(f)
	h.cfg.DataDir = t.TempDir()
	if err := testdata.NewLocalFS(h.cfg.DataDir).WriteFile(7, path, []byte(template)); err != nil {
		t.Fatal(err)
	}
	r := visEngine(h)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			<-start
			code, body := doJSON(r, http.MethodGet, "/api/problems/7", "", "")
			data, _ := body["data"].(map[string]any)
			fn, _ := data["function"].(map[string]any)
			if code != http.StatusOK || fn["template_code"] != template {
				t.Errorf("函数题详情 HTTP %d，模板 = %q，期望 %q", code, fn["template_code"], template)
			}
		})
	}
	close(start)
	wg.Wait()
}

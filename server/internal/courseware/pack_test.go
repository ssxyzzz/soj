package courseware

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func bundle(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSinglePage(t *testing.T) {
	const src = `<!doctype html><title>A &amp; B</title><button title="a &amp; b">下一步</button><script>if(1<2) next()</script>`
	l, err := Parse("演示.HTML", []byte(src))
	if err != nil || l.Title != "A & B" || l.Pages[0].HTML != src {
		t.Fatalf("%#v %v", l, err)
	}
}

func TestLessonOrderAndAssets(t *testing.T) {
	files := map[string]string{
		"课件/pages/01.html":  `<title>起点</title><link rel="stylesheet" href="../assets/deck.css"><img src="../assets/a.png">`,
		"课件/pages/02.html":  `<script src="../assets/main.js"></script>`,
		"课件/assets/main.js": "void 0", "课件/assets/deck.css": "body{background:url(a.png)}", "课件/assets/a.png": "image",
	}
	l, err := Parse("test.zip", bundle(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if l.Pages[0].Title != "起点" || !strings.Contains(l.Pages[0].HTML, "data:text/css;base64,") || !strings.Contains(l.Pages[0].HTML, "data:image/png;base64,") || !strings.Contains(l.Pages[1].HTML, "data:text/javascript;base64,") {
		t.Fatalf("解析资源：%+v", l)
	}
	files["课件/lesson.yaml"] = "title: 数组\ntags: [前缀和]\nproblems: [1001]\npages:\n  - {id: test, file: pages/02.html, title: 尝试}\n  - {file: pages/01.html}\n"
	l, err = Parse("wrapped.zip", bundle(t, files))
	if err != nil || l.Title != "数组" || l.Tags[0] != "前缀和" || l.Problems[0] != 1001 || l.Pages[0].ID != "test" || l.Pages[1].Title != "起点" {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestRejectInvalidLessons(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"traversal":        {"a.html": "ok", "../out.js": "no"},
		"missing":          {"a.html": `<img src="x.png">`},
		"absolute":         {"a.html": `<script src="https://example.com/a.js"></script>`},
		"redirect":         {"a.html": `<meta http-equiv="refresh" content="0">`},
		"stylesheet cycle": {"a.html": `<link rel="stylesheet" href="a.css">`, "a.css": "body{background:url(a.css/.)}"},
		"config":           {"a.html": "ok", "lesson.yaml": "version: 2"},
		"duplicates":       {"a.html": "ok", "lesson.yaml": "pages: [{file: a.html}, {file: a.html}]"},
		"missing page":     {"a.html": "ok", "lesson.yaml": "pages: [{file: b.html}]"},
		"render budget":    {"a.html": strings.Repeat(`<img src="large.png">`, 10), "large.png": strings.Repeat("x", 1<<20)},
		"expansion":        {"a.html": strings.Repeat("X", maxUnpacked+1)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse("bad.zip", bundle(t, files)); err == nil {
				t.Fatal("导入本应失败")
			}
		})
	}
}

func TestNarratedLesson(t *testing.T) {
	const audio = `<audio id="sound" src="data:audio/mpeg;base64,AAAA"></audio><input id="seek">`
	const trace = `<script type="application/json" id="trace">{"duration":27.25,"steps":[{},{}],"chapters":{"a":"求和"},"segments":{"a":{"write":1}}}</script>`
	raw := "<title>A &amp; B</title>\r\n" + audio + trace
	lesson, err := Parse("示例.HTML", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	p := lesson.Pages[0]
	if p.HTML != raw || p.Title != "A & B" || p.Narration == nil || p.Narration.Steps != 2 || p.Narration.Chapters != 1 || !p.Narration.Workshop || p.Narration.Duration != 27.25 {
		t.Fatal("有声课件原文或元数据不符", p.Narration)
	}
	if other := InspectNarration(raw + " "); other == nil || other.Version == p.Narration.Version {
		t.Fatal("版本变更后仍使用旧进度")
	}
	for _, doc := range []string{audio, trace, strings.Replace(raw, "27.25", "0", 1), strings.Replace(raw, "27.25", "!", 1)} {
		if InspectNarration(doc) != nil {
			t.Fatal("普通或损坏的课件不应切换播放器")
		}
	}
}

func TestCourseUploadBudgets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		size  int64
		valid bool
	}{
		{"lesson.html", MaxHTML, true}, {"lesson.html", MaxHTML + 1, false}, {"lesson.html", 0, false},
		{"lesson.zip", MaxZIP, true}, {"lesson.zip", MaxZIP + 1, false}, {"lesson.png", 100, false},
	} {
		if (CheckSize(tc.name, tc.size) == nil) != tc.valid {
			t.Fatal(tc)
		}
	}
	// 单文件有声课件允许超过 ZIP 展开限额，仍然校验资源路径。
	data := []byte("<title>试讲</title>" + strings.Repeat("a", maxRendered))
	l, err := Parse("long.html", data)
	if err != nil || len(l.Pages[0].HTML) != len(data) {
		t.Fatal(err)
	}
	if _, err := Parse("remote.html", []byte(`<img src="https://example.org/image.png">`)); err == nil {
		t.Fatal("不应允许外链")
	}
}

func TestStepNarration(t *testing.T) {
	const doc = stepMarker + `<title>课</title><input id="seek"><script type="application/json" id="trace">{"speed":1,"duration":6.5,"steps":[{"start":0,"voiceEnd":2.5,"pause":4,"caption":"d[u]","say":"d u"}],"chapters":{"intro":"引入"}}</script>`
	l, err := Parse("lesson.html", []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	p := l.Pages[0]
	if p.Narration == nil || !p.Narration.Segmented || p.Narration.Duration != 6.5 || p.Speech == nil || len(p.Speech.Lines) != 1 || p.Speech.Lines[0] != "d u" {
		t.Fatal("step script", p)
	}
	for _, replace := range [][2]string{
		{"d u", " "}, {"d u", strings.Repeat("字", 121)}, {"6.5", "8"}, {`"speed":1`, `"speed":2`}, {"2.5", "-1"}, {`"pause":4`, `"pause":7`}, {"d u", "data:audio/mpeg;base64,xxx"},
	} {
		if _, err := Parse("lesson.html", []byte(strings.Replace(doc, replace[0], replace[1], 1))); err == nil {
			t.Errorf("accepted %s", replace[0])
		}
	}
}

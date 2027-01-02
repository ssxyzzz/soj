package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/courseware"
	"soj/internal/repo"
)

type uploadCourseRepo struct {
	*courseRepo
	pack *repo.LessonPack
	err  error
}

func (r *uploadCourseRepo) SaveCourse(_ context.Context, _, next *repo.Course, pack *repo.LessonPack) error {
	if r.err != nil {
		return r.err
	}
	r.pack = pack
	next.Revision++
	return nil
}

func TestLessonStageAndCommit(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	f := baseFake()
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	h := newTestHandlers(f)
	db := &uploadCourseRepo{courseRepo: &courseRepo{fakeRepo: f}}
	h.repo = db
	r := gin.New()
	h.registerCourses(r.Group("/api", apiTimeout()))
	owner := f.addUser(h, 1, "editor", repo.RoleRoot, 0)
	other := f.addUser(h, 2, "other", repo.RoleRoot, 0)
	const endpoint = "/api/courses/preview"
	preview := func(filename string, data []byte) (string, map[string]any) {
		t.Helper()
		status, res := doMultipart(r, endpoint, owner, "file", filename, data)
		if status != 200 {
			t.Fatalf("预览 %d %v", status, res)
		}
		d := res["data"].(map[string]any)
		return d["stage"].(string), d
	}
	save := func(user, stage, target, title string, want int) {
		t.Helper()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		outline := fmt.Sprintf(`{"id":1,"title":"图论","difficulty_min":1,"difficulty_max":3,"chapters":[{"title":"最短路","lessons":[{"id":%q,"title":%q}]}]}`, target, title)
		_ = mw.WriteField("course", outline)
		_ = mw.WriteField("target", target)
		_ = mw.WriteField("stage", stage)
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPut, "/api/courses/1", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+user)
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("保存 %d，期望 %d：%s", res.Code, want, res.Body.String())
		}
	}
	if status, _ := doMultipart(r, endpoint, owner, "file", "bad.html", []byte("<iframe></iframe>")); status != 400 {
		t.Fatal("未拒绝非法课件")
	}
	if status, _ := doMultipart(r, endpoint, owner, "file", "big.html", bytes.Repeat([]byte("x"), courseware.MaxHTML+1)); status != 400 {
		t.Fatal("未拒绝超过上限的课件")
	}
	if entries, _ := filepath.Glob(filepath.Join(os.TempDir(), "*.lesson")); len(entries) > 0 {
		t.Fatal("校验失败不能产生暂存")
	}
	const audio = `<audio id="sound" src="data:audio/mpeg;base64,AAAA"></audio><input id="seek">`
	const trace = `<script type="application/json" id="trace">{"duration":20,"steps":[{}],"chapters":{"a":"一"}} </script>`
	raw := "<title>最短路</title>" + audio + trace
	raw += strings.Repeat(" ", courseware.MaxHTML-len(raw))
	stage, d := preview("原件.HTML", []byte(raw))
	meta, _ := json.Marshal(d)
	if d["title"] != "最短路" || len(meta) > 2048 || !bytes.Contains(meta, []byte("narration")) || bytes.Contains(meta, []byte("data:audio")) {
		t.Fatalf("HTML 预览应仅回传元数据，收到 %d 字节", len(meta))
	}
	save(other, stage, "new", "试用", 410)
	save(owner, "", "new", "试用", 400)
	save(owner, stage, "new", "", 400)
	db.err = repo.ErrCourseConflict
	save(owner, stage, "new", "新课时", 409)
	db.err = errors.New("模拟事务失败")
	save(owner, stage, "new", "新课时", 500)
	db.err = nil
	if db.pack != nil {
		t.Fatal("预览或校验失败时已写入")
	}
	save(owner, stage, "new", "新课时", 200)
	if p := db.pack; p == nil || p.Name != "原件.HTML" || p.Standalone != raw || len(p.Source) != 0 ||
		p.Pages[0].HTML != "" || p.Pages[0].Narration == nil || p.Pages[0].Narration.Duration != 20 {
		t.Fatal("单文件原文或配音信息丢失")
	}
	save(owner, stage, "new", "不可重放", 410)
	rawZip := zipBytes(t, map[string]string{"a.html": "<p>第一张</p>", "b.html": "<p>第二张</p>"})
	stage, d = preview("slides.zip", rawZip)
	pages := d["pages"].([]any)
	if len(pages) != 2 || pages[0].(map[string]any)["html"] != "<p>第一张</p>" {
		t.Fatal("ZIP 预览需要保留已解析的页面")
	}
	save(owner, stage, "abc", "替换课件", 200)
	if !bytes.Equal(db.pack.Source, rawZip) || len(db.pack.Pages) != 2 {
		t.Fatal("ZIP 原件与预览不一致")
	}
}

func TestLessonStageIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	store := func(suffix string) string {
		id, _, err := storeStage(1, suffix, strings.NewReader("payload"))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	zip := store(testdataStage)
	lesson := store(lessonStage)
	if _, err := stagedPath(1, lesson, testdataStage); err == nil {
		t.Fatal("课件被当成测试数据")
	}
	expired := fmt.Sprintf("%s1-%d-0123456789abcdef.lesson", stageFilePrefix, time.Now().Add(-25*time.Hour).Unix())
	if err := os.WriteFile(filepath.Join(dir, expired), []byte("expired"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{zip, "../" + lesson, expired} {
		if _, err := stagedPath(1, invalid, lessonStage); err == nil {
			t.Fatalf("不能接受 %s", invalid)
		}
	}
	if _, _, err := loadStagedLesson(1, lesson); err == nil {
		t.Fatal("不能接受损坏的暂存课件")
	}
	for range stagePerUser + 1 {
		store(lessonStage)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "*.lesson")); len(matches) != stagePerUser {
		t.Fatalf("课件超过暂存限额：%v", matches)
	}
	if _, err := stagedPath(1, zip, testdataStage); err != nil {
		t.Fatal("课件不能挤掉测试数据", err)
	}
	old := time.Now().Add(-stageTTL - time.Hour)
	name := filepath.Join(dir, store(lessonStage))
	if err := os.Chtimes(name, old, old); err != nil {
		t.Fatal(err)
	}
	if n := CleanupStaleStage(stageTTL); n != 1 {
		t.Fatalf("过期课件清扫数 %d，期望 1", n)
	}
}

// 慢上传可能阻塞在 multipart 读取中。用更短的上游期限验证真实连接经 gzip
// 包装后仍能被中断，避免只测到 context 有 deadline。
func TestLessonUploadReadDeadline(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	r := gin.New()
	r.Use(Gzip(), apiTimeout())
	r.POST("/api/courses/preview", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 100*time.Millisecond)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Set("uid", int64(1))
		new(Handlers).PreviewLesson(c)
	})
	s := httptest.NewServer(r)
	defer s.Close()
	conn, err := net.DialTimeout("tcp", s.Listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	_, err = fmt.Fprint(conn, "POST /api/courses/preview HTTP/1.1\r\nHost: localhost\r\n"+
		"Accept-Encoding: gzip\r\nContent-Type: multipart/form-data; boundary=demo\r\n"+
		"Content-Length: 1000000\r\nConnection: close\r\n\r\n--demo\r\n")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestTimeout {
		t.Fatalf("上传超时返回 %d", resp.StatusCode)
	}
}

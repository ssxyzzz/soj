package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"soj/internal/courseware"
	"soj/internal/repo"
	"soj/internal/voice"
)

type speechRepo struct {
	*fakeRepo
	published bool
}

func (r *speechRepo) Course(context.Context, int64) (*repo.Course, error) {
	lesson := repo.CourseLesson{ID: "a", Pack: "pack1", Narration: &courseware.Narration{Steps: 1, Version: "now", Segmented: true}}
	return &repo.Course{ID: 1, Published: r.published, Chapters: []repo.CourseChapter{{Lessons: []repo.CourseLesson{lesson}}}}, nil
}

func TestClipGuards(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	db := &speechRepo{fakeRepo: f}
	h.repo = db
	var err error
	h.voice, err = voice.New(t.Context(), "../../voice", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	h.voice.Remember("pack1", &courseware.Script{Lines: []string{"x"}, Speed: 1})
	app := gin.New()
	h.registerCourses(app.Group("/api", apiTimeout()))
	teacher := f.addUser(h, 1, "teacher", repo.RoleRoot, 0)
	student := f.addUser(h, 2, "student", repo.RoleDefault, 0)
	const path = "/api/courses/1/lessons/a/audio/"
	const pre = "/api/courses/preview/audio/suqing/1"
	for _, tc := range []struct {
		path, token string
		status      int
	}{
		{path + "suqing/1?v=now", "", 401}, {path + "suqing/1?v=now", student, 404},
		{path + "suqing/1?v=old", teacher, 409}, {path + "suqing/2?v=now", teacher, 404},
		{path + "suqing/0?v=now", teacher, 400}, {path + "other/1?v=now", teacher, 400}, {path + "azure-xiaoxiao/1?v=now", teacher, 400},
		{pre, student, 403}, {pre, teacher, 410},
	} {
		if status, _ := doJSON(app, "GET", tc.path, tc.token, ""); status != tc.status {
			t.Fatalf("%s status %d want %d", tc.path, status, tc.status)
		}
	}
	db.published = true
	if status, _ := doJSON(app, "GET", path+"suqing/1?v=old", student, ""); status != 409 {
		t.Fatal(status)
	}
	const raw = `<title>测试</title><meta name="soj-narration" content="mili-v1"><input id="seek"><script type="application/json" id="trace">{"duration":2,"speed":1,"chapters":{"x":"测试"},"steps":[{"start":0,"voiceEnd":2,"pause":0,"say":"测试","caption":"测试"}]}</script>`
	t.Setenv("TMPDIR", t.TempDir())
	status, r := doMultipart(app, "/api/courses/preview", teacher, "file", "a.html", []byte(raw))
	if status != 200 {
		t.Fatal(status, r)
	}
	stage := r["data"].(map[string]any)["stage"].(string)
	if h.voice.Lookup(stage) == nil {
		t.Fatal("not remembered")
	}
	other := f.addUser(h, 3, "teacher2", repo.RoleRoot, 0)
	for _, tc := range []struct {
		user string
		code int
	}{{other, 410}, {teacher, 404}} {
		req := httptest.NewRequest(http.MethodGet, "/api/courses/preview/audio/suqing/2", nil)
		req.Header.Set("Authorization", "Bearer "+tc.user)
		req.Header.Set("X-Lesson-Stage", stage)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatal(w.Code)
		}
	}
}

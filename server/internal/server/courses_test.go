package server

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"

	"soj/internal/courseware"
	"soj/internal/repo"
)

func TestPrepareCourse(t *testing.T) {
	prev := &repo.Course{Chapters: []repo.CourseChapter{{Title: "第一章", Lessons: []repo.CourseLesson{{ID: "abc", Pack: "original", Pages: 4}}}}}
	create := func(id string) *repo.Course {
		return &repo.Course{Title: "课程", CourseDifficulty: repo.CourseDifficulty{MinDifficulty: 3, MaxDifficulty: 3}, Chapters: []repo.CourseChapter{{Title: "第一章", Lessons: []repo.CourseLesson{{ID: id, Title: "第一节", Pages: 100, Pack: "forged"}}}}}
	}
	next := create("abc")
	if err := prepareCourse(prev, next, "", nil); err != nil || next.LessonMap()["abc"].Pack != "original" || next.LessonMap()["abc"].Pages != 4 {
		t.Fatal(next, err)
	}
	pack := &repo.LessonPack{ID: "newPack", Pages: []courseware.Page{{ID: "a"}}}
	if err := prepareCourse(prev, next, "abc", pack); err != nil || next.LessonMap()["abc"].Pack != pack.ID || next.Count != 1 {
		t.Fatal(next, err)
	}
	if prepareCourse(prev, create("another"), "another", pack) == nil || prepareCourse(prev, create("new"), "new", nil) == nil {
		t.Fatal("接受了无效引用")
	}
	next = create("new")
	if err := prepareCourse(prev, next, "new", pack); err != nil || len(next.Chapters[0].Lessons[0].ID) != 24 {
		t.Fatal(next, err)
	}
	next.Chapters[0].Lessons = nil
	next.Published = true
	if prepareCourse(prev, next, "", nil) == nil {
		t.Fatal("允许发布空课程")
	}
}

type courseRepo struct {
	*fakeRepo
	published bool
}

func (r *courseRepo) Course(context.Context, int64) (*repo.Course, error) {
	return &repo.Course{ID: 1, Published: r.published, Chapters: []repo.CourseChapter{{Title: "章节", Lessons: []repo.CourseLesson{{ID: "abc", Pack: "pack", Problems: []int64{1, 2, 3, 4}}}}}}, nil
}

func TestCourseAccess(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f.problems[1] = &repo.Problem{ID: 1, Title: "公开"}
	f.problems[2] = &repo.Problem{ID: 2, Title: "隐藏", Hidden: true}
	f.problems[3] = &repo.Problem{ID: 3, Title: "锁定"}
	f.unpubContests = []*repo.Contest{{Problems: []repo.ContestProblem{{PID: 3}}}}
	h := newTestHandlers(f)
	storage := &courseRepo{fakeRepo: f}
	h.repo = storage
	r := gin.New()
	h.registerCourses(r.Group("/api"))
	tok := f.addUser(h, 100, "student", repo.RoleDefault, 0)
	for _, tc := range []struct {
		method, url, token string
		status             int
	}{
		{"GET", "/courses", "", 401},
		{"GET", "/courses/1", tok, 404},
		{"GET", "/courses/1/lessons/abc", tok, 404},
		{"POST", "/courses", tok, 403},
		{"POST", "/courses/preview", tok, 403},
		{"PUT", "/courses/1", tok, 403},
		{"DELETE", "/courses/1", tok, 403},
		{"GET", "/courses/1/lessons/abc/export", tok, 403},
	} {
		if status, body := doJSON(r, tc.method, "/api"+tc.url, tc.token, ""); status != tc.status {
			t.Errorf("%s %s = %d %+v", tc.method, tc.url, status, body)
		}
	}
	storage.published = true
	status, body := doJSON(r, "GET", "/api/courses/1", tok, "")
	raw, _ := json.Marshal(body["data"])
	var data struct {
		Course   repo.Course
		Problems map[int64]string
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if status != 200 || len(data.Problems) != 1 || data.Problems[1] != "公开" || !slices.Equal(data.Course.LessonMap()["abc"].Problems, []int64{1}) {
		t.Fatalf("学生课时练习过滤错误 %d %+v", status, body)
	}
}

func TestCourseDifficultyValidation(t *testing.T) {
	for _, tc := range []struct {
		low, high, chapter int
		ok                 bool
	}{
		{1, 10, 0, true}, {4, 4, 4, true}, {3, 6, 10, true}, {3, 6, 1, true},
		{0, 5, 0, false}, {2, 0, 0, false}, {6, 5, 0, false}, {1, 11, 0, false},
		{1, 10, -1, false}, {1, 10, 11, false},
	} {
		c := repo.Course{
			Title: "基础算法", CourseDifficulty: repo.CourseDifficulty{MinDifficulty: tc.low, MaxDifficulty: tc.high},
			Chapters: []repo.CourseChapter{{Title: "排序", Difficulty: tc.chapter}},
		}
		if err := prepareCourse(nil, &c, "", nil); (err == nil) != tc.ok {
			t.Errorf("D%d–D%d，章节 D%d，期望有效 %t，实际 %v", tc.low, tc.high, tc.chapter, tc.ok, err)
		}
	}
}

func TestCourseNarrationOwnedByPack(t *testing.T) {
	prev := &repo.Course{Chapters: []repo.CourseChapter{{Title: "第一章", Lessons: []repo.CourseLesson{{ID: "abc", Pack: "original", Pages: 1}}}}}
	next := &repo.Course{Title: "课程", CourseDifficulty: repo.CourseDifficulty{MinDifficulty: 2, MaxDifficulty: 3}, Chapters: []repo.CourseChapter{{Title: "第一章", Lessons: []repo.CourseLesson{{ID: "abc", Title: "第一节", Narration: &courseware.Narration{Version: "fake"}}}}}}
	if err := prepareCourse(prev, next, "", nil); err != nil || next.LessonMap()["abc"].Narration != nil {
		t.Fatal("目录不能伪造音轨信息", err)
	}
	pack := &repo.LessonPack{ID: "newPack", Pages: []courseware.Page{{ID: "a", Narration: &courseware.Narration{Duration: 10, Version: "real"}}}}
	if err := prepareCourse(prev, next, "abc", pack); err != nil || next.LessonMap()["abc"].Narration != pack.Pages[0].Narration {
		t.Fatal("替换未更新音轨信息", err)
	}
	pack.Pages = []courseware.Page{{ID: "a"}, {ID: "b"}}
	if err := prepareCourse(prev, next, "abc", pack); err != nil || next.LessonMap()["abc"].Narration != nil {
		t.Fatal("替换为普通课件后残留音轨信息", err)
	}
}

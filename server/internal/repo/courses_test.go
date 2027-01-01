package repo

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"soj/internal/courseware"
)

func TestCourseDefaults(t *testing.T) {
	for i := range builtinRoles {
		role := &builtinRoles[i]
		if slices.Contains(EffectivePerms(role), PermCourseManage) != (role.ID == RoleRoot) {
			t.Fatal(role.ID)
		}
	}
}

func TestCourseRevisionAndPacks(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := Course{Title: "A+B", Chapters: []CourseChapter{{Title: "标题"}}}
	if err := r.SaveCourse(ctx, nil, &c, nil); err != nil {
		t.Fatal(err)
	}
	if rows, err := r.Courses(ctx, false, 0, ""); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	next := c
	next.Chapters = []CourseChapter{{Title: "章节", Lessons: []CourseLesson{{ID: "same", Pack: "one", Pages: 1}}}}
	next.Count = 1
	next.Published = true
	pack := LessonPack{ID: "one", Pages: []courseware.Page{{ID: "p", HTML: "hello"}}, Source: []byte("raw")}
	if err := r.SaveCourse(ctx, &c, &next, &pack); err != nil {
		t.Fatal(err)
	}
	if rows, err := r.Courses(ctx, false, 0, "A+B"); err != nil || len(rows) != 1 || rows[0].ChapterCount != 1 || len(rows[0].Preview) != 1 || rows[0].Preview[0].ID != "same" {
		t.Fatal(rows, err)
	}
	if p, err := r.LessonPack(ctx, "one", false); err != nil || len(p.Source) != 0 || p.Pages[0].HTML != "hello" {
		t.Fatal(p, err)
	}
	if p, err := r.LessonPack(ctx, "one", true); err != nil || string(p.Source) != "raw" || len(p.Pages) != 0 {
		t.Fatal(p, err)
	}
	if err := r.SaveCourse(ctx, &c, nil, nil); !errors.Is(err, ErrCourseConflict) {
		t.Fatal(err)
	}
	newer, err := r.Course(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	newer.Chapters[0].Lessons[0].Pack = "two"
	pack.ID = "two"
	if err := r.SaveCourse(ctx, &next, newer, &pack); err != nil {
		t.Fatal(err)
	}
	if _, err := r.LessonPack(ctx, "one", true); !IsNotFound(err) {
		t.Fatal("替换后原件未清理")
	}
	if err := r.SaveCourse(ctx, newer, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := r.LessonPack(ctx, "two", false); !IsNotFound(err) {
		t.Fatal("删除课程后课件残留")
	}
}

func TestCourseCardPreview(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := Course{Title: "数组", Count: 4, Published: true, Chapters: []CourseChapter{
		{Title: "准备", Lessons: []CourseLesson{}},
		{Title: "入门", Lessons: []CourseLesson{{ID: "a", Title: "读入"}}},
		{Title: "应用", Lessons: []CourseLesson{{ID: "b", Title: "查找"}, {ID: "c", Title: "排序"}, {ID: "d", Title: "统计"}}},
	}}
	if err := r.SaveCourse(ctx, nil, &c, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := r.Courses(ctx, false, 0, "数组")
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	card := rows[0]
	if card.Count != 4 || card.ChapterCount != 3 || len(card.Preview) != 3 || card.Preview[0].ID != "a" || card.Preview[1].Title != "查找" || card.Preview[2].ID != "c" {
		t.Fatalf("课时预览或章节统计不正确：%+v", card)
	}
}

func TestCourseDifficultyReadAndEdit(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// 已录入的单档课程，列表和编辑均须保留原档位。
	_, err := r.courses.InsertOne(ctx, bson.M{"_id": int64(1), "revision": int64(3), "difficulty": 4, "published": true,
		"chapters": bson.A{bson.M{"title": "入门", "lessons": bson.A{}}, bson.M{"title": "选讲", "lessons": bson.A{}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func(lo, hi, chapter int) *Course {
		t.Helper()
		c, err := r.Course(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		cards, err := r.Courses(ctx, false, 0, "")
		if err != nil || len(cards) != 1 || c.MinDifficulty != lo || c.MaxDifficulty != hi || cards[0].CourseDifficulty != c.CourseDifficulty ||
			c.Chapters[0].Difficulty != 0 || c.Chapters[1].Difficulty != chapter {
			t.Fatalf("难度不一致 %+v %+v %v", c, cards, err)
		}
		return c
	}
	c := check(4, 4, 0)
	next := *c
	next.MinDifficulty = 2
	next.MaxDifficulty = 7
	next.Chapters = slices.Clone(c.Chapters)
	next.Chapters[1].Difficulty = 6
	if err := r.SaveCourse(ctx, c, &next, nil); err != nil {
		t.Fatal(err)
	}
	check(2, 7, 6)
}

func TestStandaloneCourseStorage(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := Course{Title: "一课", CourseDifficulty: CourseDifficulty{MinDifficulty: 1, MaxDifficulty: 3}, Chapters: []CourseChapter{{Title: "章节", Lessons: []CourseLesson{}}}}
	if err := r.SaveCourse(ctx, nil, &c, nil); err != nil {
		t.Fatal(err)
	}
	n := c
	n.Chapters = []CourseChapter{{Title: "章节", Lessons: []CourseLesson{{ID: "id", Pack: "solo", Pages: 1}}}}
	pack := LessonPack{ID: "solo", Name: "长课件.html", Standalone: strings.Repeat("x", courseware.MaxHTML), Pages: []courseware.Page{{ID: "index", Title: "长课件"}}}
	if err := r.SaveCourse(ctx, &c, &n, &pack); err != nil {
		t.Fatal(err)
	}
	read, err := r.LessonPack(ctx, "solo", false)
	if err != nil || len(read.Pages) != 1 || read.Pages[0].HTML != pack.Standalone || len(read.Source) != 0 {
		t.Fatal("单文件播放读取失败", err)
	}
	download, err := r.LessonPack(ctx, "solo", true)
	if err != nil || string(download.Source) != pack.Standalone || len(download.Pages) != 0 {
		t.Fatal("单文件导出错误", err)
	}
}

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"soj/internal/courseware"
	"soj/internal/repo"
)

func (h *Handlers) registerCourses(api *gin.RouterGroup) {
	courses := api.Group("/courses", AuthRequired(h))
	api.GET(clipPath, AuthRequired(h), h.LessonClip)
	api.GET(previewClipPath, AuthRequired(h), RequirePerm(repo.PermCourseManage), h.LessonClip)
	courses.GET("", h.GetCourses)
	courses.GET("/:id", h.CourseDetail)
	courses.GET("/:id/lessons/:lesson", h.ReadLesson)
	api.GET("/courses/:id/lessons/:lesson/export", h.dlAuth(repo.PermCourseManage), h.ExportLesson)
	courses.Use(RequirePerm(repo.PermCourseManage))
	courses.POST("/preview", h.PreviewLesson)
	courses.POST("", h.SaveCourse)
	courses.PUT("/:id", h.SaveCourse)
	courses.DELETE("/:id", h.DeleteCourse)
}

func (h *Handlers) GetCourses(c *gin.Context) {
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	q := strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(q) > 80 {
		fail(c, 400, "课程关键词过长")
		return
	}
	list, err := h.repo.Courses(c.Request.Context(), hasPerm(c, repo.PermCourseManage), before, q)
	if err != nil {
		fail(c, 500, "读取课程失败")
		return
	}
	more := len(list) > repo.CoursePageSize
	if more {
		list = list[:repo.CoursePageSize]
	}
	ok(c, gin.H{"items": list, "more": more})
}

func (h *Handlers) loadCourse(c *gin.Context) *repo.Course {
	id, valid := parseID(c, "id")
	if !valid {
		return nil
	}
	course, err := h.repo.Course(c.Request.Context(), id)
	if respondRepoErr(c, err, "课程不存在", "读取课程失败") {
		return nil
	}
	if !course.Published && !hasPerm(c, repo.PermCourseManage) {
		fail(c, 404, "课程不存在")
		return nil
	}
	return course
}

func (h *Handlers) CourseDetail(c *gin.Context) {
	course := h.loadCourse(c)
	if course == nil {
		return
	}
	ids := []int64{}
	for _, l := range course.LessonMap() {
		ids = append(ids, l.Problems...)
	}
	names := map[int64]string{}
	if len(ids) > 0 {
		ctx := c.Request.Context()
		sums, err := h.repo.ProblemSummariesByIDs(ctx, ids)
		if err != nil {
			fail(c, 500, "读取练习失败")
			return
		}
		uid, _, role, _ := currentUser(c)
		locks, err := h.loadLockMapView(ctx, uid, role)
		if err != nil {
			fail(c, 500, "读取练习权限失败")
			return
		}
		all := hasPerm(c, repo.PermProblemViewAll)
		for pid, p := range sums {
			if all || !p.Hidden && !p.Duplicate && locks[pid] == nil {
				names[pid] = p.Title
			}
		}
		// Editors retain references when saving, even if a problem is currently unavailable.
		if !hasPerm(c, repo.PermCourseManage) {
			for _, ch := range course.Chapters {
				for i, l := range ch.Lessons {
					visible := []int64{}
					for _, pid := range l.Problems {
						if _, yes := names[pid]; yes {
							visible = append(visible, pid)
						}
					}
					ch.Lessons[i].Problems = visible
				}
			}
		}
	}
	c.Header("Cache-Control", "private, no-store")
	ok(c, gin.H{"course": course, "problems": names})
}

func (h *Handlers) loadPack(c *gin.Context, source bool) *repo.LessonPack {
	course := h.loadCourse(c)
	if course == nil {
		return nil
	}
	l, found := course.LessonMap()[c.Param("lesson")]
	if !found {
		fail(c, 404, "课时不存在")
		return nil
	}
	pack, err := h.repo.LessonPack(c.Request.Context(), l.Pack, source)
	if respondRepoErr(c, err, "课件已更新，请刷新", "读取课件失败") {
		return nil
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	return pack
}

func (h *Handlers) ReadLesson(c *gin.Context) {
	if pack := h.loadPack(c, false); pack != nil {
		h.rememberVoice(pack.ID, pack, true)
		ok(c, gin.H{"pages": pack.Pages})
	}
}

func (h *Handlers) ExportLesson(c *gin.Context) {
	if pack := h.loadPack(c, true); pack != nil {
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": pack.Name}))
		c.Data(http.StatusOK, "application/octet-stream", pack.Source)
	}
}

func readLessonFile(c *gin.Context) (*courseware.Lesson, *repo.LessonPack, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, courseware.MaxHTML+(1<<20))
	if err := c.Request.ParseMultipartForm(6 << 20); err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return nil, nil, context.DeadlineExceeded
		}
		return nil, nil, errors.New("上传表单无效或文件过大，请选择 HTML（最多 12 MiB）或 ZIP（最多 5 MiB）")
	}
	files := c.Request.MultipartForm.File["file"]
	if len(files) != 1 || len(c.Request.MultipartForm.File) != 1 {
		return nil, nil, errors.New("请上传 HTML（最多 12 MiB）或 ZIP（最多 5 MiB）")
	}
	fh := files[0]
	if err := courseware.CheckSize(fh.Filename, fh.Size); err != nil {
		return nil, nil, err
	}
	f, err := fh.Open()
	if err != nil {
		return nil, nil, errors.New("无法打开课件")
	}
	defer f.Close()
	// fh.Size 是 multipart 解析得到的实际长度，已通过 CheckSize 的分类型上限。
	raw := make([]byte, fh.Size)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, nil, errors.New("课件读取失败")
	}
	lesson, err := courseware.Parse(fh.Filename, raw)
	if err != nil {
		return nil, nil, err
	}
	pack := &repo.LessonPack{ID: bson.NewObjectID().Hex(), Name: fh.Filename, Source: raw, Pages: lesson.Pages}
	if strings.EqualFold(path.Ext(fh.Filename), ".html") {
		// 12 MiB 有声 HTML 不重复存储，避免双份正文超过 MongoDB 单文档上限。
		pack.Source = nil
		pack.Standalone = lesson.Pages[0].HTML
		// 单文件原文已经在浏览器里，预览只回送服务端解析的标题和有声信息。
		lesson.Pages[0].HTML = ""
	}
	return lesson, pack, nil
}

func (h *Handlers) PreviewLesson(c *gin.Context) {
	uid, _, _, _ := currentUser(c)
	ctx := c.Request.Context()
	// ctx 到期不会主动打断阻塞的请求体读取，给底层连接也设同一期限。
	rc := http.NewResponseController(c.Writer)
	if deadline, ok := ctx.Deadline(); ok && rc.SetReadDeadline(deadline) == nil {
		defer rc.SetReadDeadline(time.Time{})
	}
	lesson, pack, err := readLessonFile(c)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		fail(c, http.StatusRequestTimeout, "课件上传超时，请检查网络后重新选择文件")
		return
	}
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	// 只暂存已校验的课件，保存时直接使用同一份解析结果，避免重复解包。
	raw, err := bson.Marshal(pack)
	if err != nil || len(raw) > maxStagedLesson {
		fail(c, 400, "课件解析后体积过大")
		return
	}
	id, _, err := storeStage(uid, lessonStage, bytes.NewReader(raw))
	if err != nil {
		fail(c, 500, "课件暂存失败，请重新上传")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	h.rememberVoice(id, pack, false)
	ok(c, struct {
		*courseware.Lesson
		Stage string `json:"stage"`
	}{lesson, id})
}

// 课件包连同原件、内联页面和元数据必须能放入一个 MongoDB 文档。
const maxStagedLesson = 16 << 20

func loadStagedLesson(uid int64, id string) (*repo.LessonPack, string, error) {
	name, err := stagedPath(uid, id, lessonStage)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxStagedLesson {
		return nil, "", errors.New("暂存课件大小异常")
	}
	raw := make([]byte, info.Size())
	var pack repo.LessonPack
	if _, err := io.ReadFull(f, raw); err != nil || bson.Unmarshal(raw, &pack) != nil || pack.ID == "" || len(pack.Pages) == 0 {
		return nil, "", errors.New("暂存课件读取失败")
	}
	return &pack, name, nil
}

func courseText(s string, n int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= n
}

// The submitted outline may only reference this course's lessons. Page counts,
// storage IDs and file contents are always taken from the previous or parsed pack.
func prepareCourse(prev, next *repo.Course, target string, pack *repo.LessonPack) error {
	next.Title = strings.TrimSpace(next.Title)
	next.Intro = strings.TrimSpace(next.Intro)
	next.Count = 0
	if !courseText(next.Title, 80) || utf8.RuneCountInString(next.Intro) > 500 {
		return errors.New("课程标题限 1–80 字，简介最多 500 字")
	}
	if next.MinDifficulty < 1 || next.MaxDifficulty > 10 || next.MinDifficulty > next.MaxDifficulty {
		return errors.New("课程难度须在 D1–D10 之间，起始难度不能高于结束难度")
	}
	if len(next.Chapters) < 1 || len(next.Chapters) > 40 {
		return errors.New("课程需要 1–40 个章节")
	}
	existing := prev.LessonMap()
	seen := map[string]bool{}
	for i := range next.Chapters {
		ch := &next.Chapters[i]
		ch.Title = strings.TrimSpace(ch.Title)
		if !courseText(ch.Title, 80) {
			return fmt.Errorf("第 %d 章标题应为 1–80 字", i+1)
		}
		if ch.Difficulty < 0 || ch.Difficulty > 10 {
			return fmt.Errorf("第 %d 章难度须选择跟随课程或 D1–D10", i+1)
		}
		if ch.Lessons == nil {
			ch.Lessons = []repo.CourseLesson{}
		}
		for j := range ch.Lessons {
			l := &ch.Lessons[j]
			l.Title = strings.TrimSpace(l.Title)
			if !courseText(l.Title, 80) || len(l.Tags) > 12 || len(l.Problems) > 20 {
				return errors.New("课时标题限 1–80 字，最多 12 个知识点、20 道练习")
			}
			if l.Tags == nil {
				l.Tags = []int64{}
			}
			if l.Problems == nil {
				l.Problems = []int64{}
			}
			for _, ids := range [][]int64{l.Tags, l.Problems} {
				unique := map[int64]bool{}
				for _, id := range ids {
					if id <= 0 || unique[id] {
						return errors.New("知识点或练习编号无效或重复")
					}
					unique[id] = true
				}
			}
			old, exists := existing[l.ID]
			if seen[l.ID] || !exists && !(l.ID == "new" && target == "new" && prev != nil) {
				return errors.New("存在重复或无效的课时")
			}
			seen[l.ID] = true
			l.Pack, l.Pages, l.Narration = old.Pack, old.Pages, old.Narration
			if l.ID == target && pack != nil {
				if l.ID == "new" {
					l.ID = bson.NewObjectID().Hex()
				}
				l.Pack, l.Pages, l.Narration = pack.ID, len(pack.Pages), nil
				if l.Pages == 1 {
					l.Narration = pack.Pages[0].Narration
				}
			}
			next.Count++
		}
	}
	if (target != "") != (pack != nil) || pack != nil && !seen[target] {
		return errors.New("未找到待更新的课时")
	}
	if next.Count > 120 {
		return errors.New("每门课程最多 120 个课时")
	}
	if next.Published && next.Count == 0 {
		return errors.New("至少导入一个课时后才能发布")
	}
	return nil
}

func (h *Handlers) SaveCourse(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	if err := c.Request.ParseMultipartForm(512 << 10); err != nil || len(c.Request.MultipartForm.File) != 0 {
		fail(c, 400, "课程表单无效，请先预览课件再保存")
		return
	}
	var next repo.Course
	outline := c.PostForm("course")
	if len(outline) > 256<<10 || json.Unmarshal([]byte(outline), &next) != nil {
		fail(c, 400, "课程目录无效")
		return
	}
	var prev *repo.Course
	if c.Request.Method == http.MethodPut {
		prev = h.loadCourse(c)
		if prev == nil {
			return
		}
		if next.Revision != prev.Revision {
			fail(c, 409, repo.ErrCourseConflict.Error())
			return
		}
	}
	var pack *repo.LessonPack
	var stagedFile string
	target, stage := c.PostForm("target"), c.PostForm("stage")
	if (target == "") != (stage == "") || (target != "" && prev == nil) {
		fail(c, 400, "请先选择课时并上传课件")
		return
	}
	if target != "" {
		uid, _, _, _ := currentUser(c)
		var err error
		pack, stagedFile, err = loadStagedLesson(uid, stage)
		if err != nil {
			fail(c, http.StatusGone, "课件暂存已失效，请重新选择文件")
			return
		}
	}
	if err := prepareCourse(prev, &next, target, pack); err != nil {
		fail(c, 400, err.Error())
		return
	}
	var tags, ids []int64
	for _, l := range next.LessonMap() {
		tags = append(tags, l.Tags...)
		ids = append(ids, l.Problems...)
	}
	ctx := c.Request.Context()
	if err := h.repo.ValidateTagRefs(ctx, tags); err != nil {
		fail(c, 400, "知识点不存在，请重新选择")
		return
	}
	if len(ids) > 0 {
		sums, err := h.repo.ProblemSummariesByIDs(ctx, ids)
		if err != nil {
			fail(c, 500, "读取练习失败")
			return
		}
		for _, id := range ids {
			if sums[id] == nil {
				fail(c, 400, fmt.Sprintf("未找到练习 P%d，请核对题号", id))
				return
			}
		}
	}
	if h.writeCourse(c, prev, &next, pack) {
		if pack != nil {
			h.rememberVoice(pack.ID, pack, true)
		}
		if stagedFile != "" {
			_ = os.Remove(stagedFile)
		}
		ok(c, &next)
	}
}

func (h *Handlers) writeCourse(c *gin.Context, prev, next *repo.Course, pack *repo.LessonPack) bool {
	err := h.repo.SaveCourse(c.Request.Context(), prev, next, pack)
	if errors.Is(err, repo.ErrCourseConflict) {
		fail(c, 409, err.Error())
		return false
	}
	if err != nil {
		fail(c, 500, "课程保存失败")
		return false
	}
	return true
}

func (h *Handlers) DeleteCourse(c *gin.Context) {
	prev := h.loadCourse(c)
	if prev == nil {
		return
	}
	rev, _ := strconv.ParseInt(c.Query("revision"), 10, 64)
	if rev != prev.Revision {
		fail(c, 409, repo.ErrCourseConflict.Error())
		return
	}
	if h.writeCourse(c, prev, nil, nil) {
		ok(c, true)
	}
}

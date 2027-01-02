package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/courseware"
	"soj/internal/repo"
	"soj/internal/voice"
)

const (
	clipPath        = "/courses/:id/lessons/:lesson/audio/:voice/:step"
	previewClipPath = "/courses/preview/audio/:voice/:step"
)

func (h *Handlers) rememberVoice(key string, p *repo.LessonPack, warm bool) *courseware.Script {
	if h.voice == nil || p == nil || len(p.Pages) != 1 || p.Pages[0].Speech == nil {
		return nil
	}
	sc := p.Pages[0].Speech
	if h.voice.Lookup(key) == nil {
		h.voice.Remember(key, sc)
		if warm {
			h.voice.Warm(sc)
		}
	}
	return sc
}

func (h *Handlers) clipScript(c *gin.Context, uid int64) *courseware.Script {
	if c.FullPath() == "/api"+previewClipPath {
		stage := c.GetHeader("X-Lesson-Stage")
		if _, err := stagedPath(uid, stage, lessonStage); err != nil {
			fail(c, 410, "课件预览已失效，请重新选择文件")
			return nil
		}
		if sc := h.voice.Lookup(stage); sc != nil {
			return sc
		}
		pack, _, err := loadStagedLesson(uid, stage)
		if err != nil {
			fail(c, 410, "课件暂存不可用")
			return nil
		}
		if sc := h.rememberVoice(stage, pack, false); sc != nil {
			return sc
		}
	} else {
		// 每次取片都先检查发布状态和当前版本。旧链接不能访问替换后的内容。
		course := h.loadCourse(c)
		if course == nil {
			return nil
		}
		l, ok := course.LessonMap()[c.Param("lesson")]
		if !ok || l.Narration == nil || !l.Narration.Segmented {
			fail(c, 404, "课时没有分步配音")
			return nil
		}
		if c.Query("v") != l.Narration.Version {
			fail(c, 409, "课件已更新，请刷新")
			return nil
		}
		if sc := h.voice.Lookup(l.Pack); sc != nil {
			return sc
		}
		pack, err := h.repo.LessonPack(c.Request.Context(), l.Pack, false)
		if respondRepoErr(c, err, "课件已更新，请刷新", "读取课件失败") {
			return nil
		}
		if sc := h.rememberVoice(l.Pack, pack, true); sc != nil {
			return sc
		}
	}
	fail(c, 404, "课件没有朗读稿")
	return nil
}

func (h *Handlers) LessonClip(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	uid, _, _, _ := currentUser(c)
	name := c.Param("voice")
	step, err := strconv.Atoi(c.Param("step"))
	if h.voice == nil {
		fail(c, 503, "配音服务暂不可用")
		return
	}
	if !h.voice.Supports(name) || err != nil || step < 1 || step > 240 {
		fail(c, 400, "音色或步骤无效")
		return
	}
	if h.voiceLimit != nil && !h.voiceLimit.allow(uid, 180, time.Now()) {
		fail(c, 429, "请求过于频繁，请稍后再试")
		return
	}
	script := h.clipScript(c, uid)
	if script == nil {
		return
	}
	if step > len(script.Lines) {
		fail(c, 404, "步骤不存在")
		return
	}
	body, err := h.voice.Clip(c.Request.Context(), script, name, step-1)
	switch {
	case errors.Is(err, voice.ErrPending), errors.Is(err, voice.ErrBusy):
		c.Header("Retry-After", "1")
		c.Status(http.StatusAccepted)
	case err != nil:
		fail(c, 503, "配音暂不可用，请重试")
	default:
		c.Data(http.StatusOK, "audio/ogg; codecs=opus", body)
	}
}

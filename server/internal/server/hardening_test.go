package server

// v0.103 安全加固批的 handler 契约（讨论编辑闸 / 场次缺失的提交可见性 / SMTP 授权码打码）。
// 复用 handler_httptest_test.go 的 fakeRepo 装配，路由在本文件自挂（与 server.go 注册同形）。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/push"
	"soj/internal/repo"
)

// hardFake 补齐本文件被测路径用到、fakeRepo 尚未实现的 repo 方法；口径对照各自真实现。
type hardFake struct {
	*fakeRepo

	// 讨论：生效中的禁言与话题内容写入
	muted       map[int64]bool
	topicWrites []string
	// 场次读取故障注入（repo 层出错时 GetSubmission 不得放行）
	roundErr error
	// 系统设置保存
	saved bool
}

func (f *hardFake) ActiveDiscussMute(_ context.Context, uid int64) (*repo.DiscussReportItem, error) {
	if f.muted[uid] {
		return &repo.DiscussReportItem{ID: 1, UID: uid, Reason: "测试禁言"}, nil
	}
	return nil, nil
}

func (f *hardFake) UpdateDiscussTopicContent(_ context.Context, tid int64, title, content, kind string, relatedPids []int64, listID, tagID int64) error {
	f.topicWrites = append(f.topicWrites, title+"|"+content)
	return nil
}

func (f *hardFake) GetRound(ctx context.Context, kind string, id int64) (*repo.Contest, error) {
	if f.roundErr != nil {
		return nil, f.roundErr
	}
	return f.fakeRepo.GetRound(ctx, kind, id)
}

func (f *hardFake) UpdateSystemSettings(_ context.Context, s *repo.SystemSettings) error {
	f.saved = true
	f.settings = s
	return nil
}

func hardEngine(h *Handlers) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api")
	api.GET("/site", h.GetSiteInfo)
	api.GET("/submissions/:id", AuthOptional(h), h.GetSubmission)
	authed := api.Group("", AuthRequired(h))
	authed.PATCH("/discuss/:tid", h.UpdateDiscussTopic)
	authed.GET("/admin/settings", RequirePerm(repo.PermAdminSettings), h.GetSettings)
	authed.PUT("/admin/settings", RequirePerm(repo.PermAdminSettings), h.UpdateSettings)
	return r
}

// ---- 编辑话题与发帖同闸 ----

func TestDiscussEditGate(t *testing.T) {
	mk := func(t *testing.T, topic *repo.DiscussTopic, rolePerms []string, muted bool) (*gin.Engine, *hardFake, string) {
		t.Helper()
		f := baseFake()
		f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault, Perms: rolePerms}
		f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
		f.discussTopic = topic
		f.problems[9] = &repo.Problem{ID: 9, Title: "题", Hidden: true}
		hf := &hardFake{fakeRepo: f, muted: map[int64]bool{}}
		if muted {
			hf.muted[100] = true
		}
		h := newTestHandlers(f)
		h.repo = hf
		return hardEngine(h), hf, f.addUser(h, 100, "author", repo.RoleDefault, 0)
	}
	body := `{"title":"改后的标题","kind":"` + repo.DiscussKindFeedback + `","content":"改后的正文"}`
	globalTopic := func() *repo.DiscussTopic {
		return &repo.DiscussTopic{ID: 5, Scope: repo.DiscussScopeGlobal, UID: 100,
			Kind: repo.DiscussKindFeedback, Title: "旧标题", Content: "旧正文"}
	}
	withPerm := []string{repo.PermDiscussCreate}

	assertNoWrite := func(hf *hardFake) {
		t.Helper()
		if len(hf.topicWrites) != 0 {
			t.Fatalf("被拒的编辑不得写入，实际 %v", hf.topicWrites)
		}
	}

	// 禁言作者
	r, hf, tok := mk(t, globalTopic(), withPerm, true)
	if code, body := doJSON(r, "PATCH", "/api/discuss/5", tok, body); code != http.StatusForbidden || !strings.Contains(body["message"].(string), "禁言") {
		t.Fatalf("禁言作者编辑 = %d %v，期望 403 你已被禁言", code, body)
	}
	assertNoWrite(hf)
	// 无发帖权限位的作者
	r, hf, tok = mk(t, globalTopic(), nil, false)
	if code, _ := doJSON(r, "PATCH", "/api/discuss/5", tok, body); code != http.StatusForbidden {
		t.Fatalf("无发帖权限位编辑 = %d，期望 403", code)
	}
	assertNoWrite(hf)
	// 导航栏讨论区临时锁定 / 关闭
	r, hf, tok = mk(t, globalTopic(), withPerm, false)
	hf.settings.DiscussGlobalLocked = true
	if code, body := doJSON(r, "PATCH", "/api/discuss/5", tok, body); code != http.StatusForbidden || !strings.Contains(body["message"].(string), "锁定") {
		t.Fatalf("讨论区锁定期间编辑 = %d %v，期望 403 临时锁定", code, body)
	}
	assertNoWrite(hf)
	off := false
	hf.settings.DiscussGlobalLocked = false
	hf.settings.DiscussGlobalEnabled = &off
	if code, _ := doJSON(r, "PATCH", "/api/discuss/5", tok, body); code != http.StatusForbidden {
		t.Fatalf("讨论区关闭期间编辑 = %d，期望 403", code)
	}
	assertNoWrite(hf)
	// 题内话题：题目已隐藏，与详情同口径 404
	r, hf, tok = mk(t, &repo.DiscussTopic{ID: 6, Scope: repo.DiscussScopeProblem, ScopeID: 9, UID: 100,
		Kind: repo.DiscussKindHelp, Title: "旧", Content: "旧"}, withPerm, false)
	if code, _ := doJSON(r, "PATCH", "/api/discuss/6", tok, `{"title":"改","kind":"`+repo.DiscussKindHelp+`","content":"改"}`); code != http.StatusNotFound {
		t.Fatalf("隐藏题内话题编辑 = %d，期望 404", code)
	}
	assertNoWrite(hf)
	// 正常作者照常可编辑
	r, hf, tok = mk(t, globalTopic(), withPerm, false)
	if code, body := doJSON(r, "PATCH", "/api/discuss/5", tok, body); code != http.StatusOK || len(hf.topicWrites) != 1 {
		t.Fatalf("正常作者编辑 = %d %v，期望 200 且写入一次", code, body)
	}
}

// ---- 场次记录缺失的提交：fail-closed ----

func TestSubmissionRoundHiddenFailClosed(t *testing.T) {
	mk := func(t *testing.T, sub *repo.Submission, round *repo.Contest, roundErr error) (*gin.Engine, map[string]string) {
		t.Helper()
		f := baseFake()
		f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
		f.roles["va"] = &repo.Role{ID: "va", Perms: []string{repo.PermSubmissionViewAll}}
		f.problems[9] = &repo.Problem{ID: 9, Title: "压轴题"} // 提交详情先过题目可见性闸（v0.103），题目须在场
		f.submissions = map[int64]*repo.Submission{sub.ID: sub}
		if round != nil {
			f.rounds = []*repo.Contest{round}
		}
		hf := &hardFake{fakeRepo: f, muted: map[int64]bool{}, roundErr: roundErr}
		h := newTestHandlers(f)
		h.repo = hf
		toks := map[string]string{
			"other": f.addUser(h, 300, "other", repo.RoleDefault, 0),
			"owner": f.addUser(h, 50, "teacher", repo.RoleDefault, 0),
			"va":    f.addUser(h, 400, "viewer", "va", 0),
		}
		return hardEngine(h), toks
	}
	examSub := func(published bool) *repo.Submission {
		return &repo.Submission{ID: 777, UID: 200, Username: "考生甲", ProblemID: 9, ProblemTitle: "压轴题",
			ExamID: 31, ExamTitle: "期末考试", Published: published, Status: repo.StatusAccepted, Score: 100,
			Language: "cpp", Code: "int main(){}", CreatedAt: time.Now()}
	}
	unpubExam := &repo.Contest{ID: 31, ClassID: 3, Title: "期末考试", CreatedBy: 50, Published: false,
		Start: time.Now().Add(-2 * time.Hour), End: time.Now().Add(-time.Hour)}

	// 场次在场、未发布：外班 404、组织者 200
	r, toks := mk(t, examSub(false), unpubExam, nil)
	if code, _ := doJSON(r, "GET", "/api/submissions/777", toks["other"], ""); code != http.StatusNotFound {
		t.Fatalf("未发布考试提交对外班 = %d，期望 404", code)
	}
	if code, _ := doJSON(r, "GET", "/api/submissions/777", toks["owner"], ""); code != http.StatusOK {
		t.Fatalf("未发布考试提交对组织者 = %d，期望 200", code)
	}

	// 场次记录已删（解散班级连带删考试）、提交未发布：除「查看全部提交」外一律 404（含游客与提交者）
	r, toks = mk(t, examSub(false), nil, nil)
	for name, tok := range map[string]string{"other": toks["other"], "guest": ""} {
		if code, body := doJSON(r, "GET", "/api/submissions/777", tok, ""); code != http.StatusNotFound {
			t.Fatalf("场次缺失的未发布提交对 %s = %d %v，期望 404", name, code, body)
		}
	}
	if code, _ := doJSON(r, "GET", "/api/submissions/777", toks["va"], ""); code != http.StatusOK {
		t.Fatalf("场次缺失的未发布提交对「查看全部提交」= %d，期望 200", code)
	}

	// 场次记录已删、提交已发布：按公开提交对待
	r, toks = mk(t, examSub(true), nil, nil)
	if code, body := doJSON(r, "GET", "/api/submissions/777", toks["other"], ""); code != http.StatusOK {
		t.Fatalf("场次缺失的已发布提交 = %d %v，期望 200", code, body)
	}

	// 场次读取出错：不放行
	r, toks = mk(t, examSub(true), nil, errors.New("mongo down"))
	if code, _ := doJSON(r, "GET", "/api/submissions/777", toks["other"], ""); code != http.StatusInternalServerError {
		t.Fatalf("场次读取出错 = %d，期望 500（fail-closed）", code)
	}
	if code, _ := doJSON(r, "GET", "/api/submissions/777", toks["va"], ""); code != http.StatusOK {
		t.Fatalf("场次读取出错时「查看全部提交」不受限 = %d，期望 200", code)
	}
}

func TestCourseNavSetting(t *testing.T) {
	f := baseFake()
	f.roles["ops"] = &repo.Role{ID: "ops", Perms: []string{repo.PermAdminSettings}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	h.repo = &hardFake{fakeRepo: f}
	r := hardEngine(h)
	ops := f.addUser(h, 100, "ops", "ops", 0)
	student := f.addUser(h, 101, "student", repo.RoleDefault, 0)
	sub, err := h.hub.Subscribe(push.SubInfo{UID: 101})
	if err != nil {
		t.Fatal(err)
	}
	defer h.hub.Unsubscribe(sub)

	const settings = "/api/admin/settings"
	check := func(method, path, token, body string, want bool) {
		t.Helper()
		code, resp := doJSON(r, method, path, token, body)
		data, _ := resp["data"].(map[string]any)
		if code != http.StatusOK || data["course_nav_enabled"] != want {
			t.Fatalf("%s %s = %d %v，期望课程导航为 %t", method, path, code, resp, want)
		}
	}
	check("GET", "/api/site", "", "", true)
	check("GET", settings, ops, "", true)
	if code, _ := doJSON(r, "PUT", settings, student, `{"course_nav_enabled":false}`); code != http.StatusForbidden {
		t.Fatalf("普通用户修改课程导航 = %d，期望 403", code)
	}
	for _, tc := range []struct {
		body    string
		visible bool
		changed bool
	}{
		{`{"course_nav_enabled":false}`, false, true},
		{`{"rate_limit_per_minute":5}`, false, false},
		{`{"course_nav_enabled":false}`, false, false},
		{`{"course_nav_enabled":true}`, true, true},
	} {
		check("PUT", settings, ops, tc.body, tc.visible)
		check("GET", settings, ops, "", tc.visible)
		check("GET", "/api/site", "", "", tc.visible)
		select {
		case ev := <-sub.Events():
			if !tc.changed || ev.Topic != push.TopicSite {
				t.Fatalf("保存 %s 收到意外推送 %v", tc.body, ev)
			}
		default:
			if tc.changed {
				t.Fatalf("保存 %s 后未通知在线用户", tc.body)
			}
		}
	}
}

// ---- SMTP 授权码打码：读取与保存响应不回明文，留空不改，清除走显式标志 ----

func TestSettingsSMTPPasswordMasked(t *testing.T) {
	f := baseFake()
	f.roles["ops"] = &repo.Role{ID: "ops", Perms: []string{repo.PermAdminSettings}}
	stored := tmpPassword(t)
	f.settings.SMTP.Password = stored
	hf := &hardFake{fakeRepo: f, muted: map[int64]bool{}}
	h := newTestHandlers(f)
	h.repo = hf
	r := hardEngine(h)
	tok := f.addUser(h, 100, "ops", "ops", 0)
	rawBody := func(body map[string]any) string {
		b, _ := json.Marshal(body)
		return string(b)
	}

	code, body := doJSON(r, "GET", "/api/admin/settings", tok, "")
	if code != http.StatusOK {
		t.Fatalf("读取设置 = %d %v", code, body)
	}
	if strings.Contains(rawBody(body), stored) {
		t.Fatalf("读取设置回显了授权码明文：%s", rawBody(body))
	}
	if _, has := body["data"].(map[string]any)["smtp_password"]; has {
		t.Fatalf("读取设置不应带 smtp_password 字段")
	}
	if body["data"].(map[string]any)["smtp_password_set"] != true {
		t.Fatalf("已配置时应回 smtp_password_set=true，实际 %v", body["data"])
	}

	// 留空 = 不修改
	code, body = doJSON(r, "PUT", "/api/admin/settings", tok, `{"smtp_password":""}`)
	if code != http.StatusOK || f.settings.SMTP.Password != stored {
		t.Fatalf("留空保存 = %d %v，期望 200 且授权码不变（实际 %q）", code, body, f.settings.SMTP.Password)
	}
	// 输入新值 = 覆盖
	fresh := tmpPassword(t)
	if code, _ = doJSON(r, "PUT", "/api/admin/settings", tok, jsonBody(t, map[string]any{"smtp_password": fresh})); code != http.StatusOK || f.settings.SMTP.Password != fresh {
		t.Fatalf("输入新授权码保存 = %d，期望 200 且已覆盖", code)
	}
	// 超长拒绝
	if code, _ = doJSON(r, "PUT", "/api/admin/settings", tok, jsonBody(t, map[string]any{"smtp_password": strings.Repeat("x", 129)})); code != http.StatusBadRequest {
		t.Fatalf("超长授权码 = %d，期望 400", code)
	}
	// 显式清除
	code, body = doJSON(r, "PUT", "/api/admin/settings", tok, `{"smtp_password_clear":true}`)
	if code != http.StatusOK || f.settings.SMTP.Password != "" {
		t.Fatalf("清除授权码 = %d %v，期望 200 且已清空", code, body)
	}
	if body["data"].(map[string]any)["smtp_password_set"] != false {
		t.Fatalf("清除后应回 smtp_password_set=false，实际 %v", body["data"])
	}
	if strings.Contains(rawBody(body), fresh) || strings.Contains(rawBody(body), stored) {
		t.Fatalf("保存响应回显了授权码明文：%s", rawBody(body))
	}
}

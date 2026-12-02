package server

// 题目可见性统一闸（v0.103 安全加固批）契约：隐藏 / 重复题与未发布赛事隐藏期，对无「题库
// 全量可见」的视角在所有按题号进来的读入口上一律等同不存在（同形 404）——不再有「隐藏题 200、
// 不存在 404」的存在性探测口，曾 AC 的学生也读不到已隐藏题的提交 / 题解 / 三榜；提交者本人
// 与特权视角不受限；比赛讨论闸与比赛详情同口径（未开赛对非组织者 404）。

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

// visFake 补齐被测路径的只读查询；pidSubs 供「可见题对照」走到列表。
type visFake struct {
	*fakeRepo
	pidSubs []*repo.Submission
}

func (f *visFake) ListScopeTopics(context.Context, string, int64, int64, bool, int, int) ([]*repo.DiscussTopic, int64, error) {
	return nil, 0, nil
}

// 本人读终态提交时附开箱数据（GetSubmission 尾段）：空档即可
func (f *visFake) GetGameStats(context.Context, int64) (*repo.GameStats, error) {
	return &repo.GameStats{}, nil
}

func (f *visFake) AchievementsForSubmit(context.Context, int64, int64) ([]string, error) {
	return nil, nil
}

func (f *visFake) ListPidSubmissions(_ context.Context, pid, uid int64, _, _ int, _, _ string) ([]*repo.Submission, int64, error) {
	var out []*repo.Submission
	for _, s := range f.pidSubs {
		if s.ProblemID == pid && (uid == 0 || s.UID == uid) {
			out = append(out, s)
		}
	}
	return out, int64(len(out)), nil
}

// acFake 曾 AC 的学生视角（HasSolved 恒真）。
type acFake struct{ *visFake }

func (f *acFake) HasSolved(context.Context, int64, int64) (bool, error) { return true, nil }

func visEngine(h *Handlers) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api")
	api.GET("/problems/:id", AuthOptional(h), h.GetProblem)
	api.GET("/submissions/:id", AuthOptional(h), h.GetSubmission)
	authed := api.Group("", AuthRequired(h))
	authed.POST("/problems/:id/favorite", h.ToggleProblemFavorite)
	authed.POST("/problems/:id/challenge/start", h.StartChallenge)
	authed.POST("/problems/:id/run", h.SelfTestRun)
	authed.GET("/problems/:id/ai", h.AiHintStatus)
	authed.POST("/problems/:id/solution-unlock", h.UnlockSolution)
	authed.GET("/problems/:id/solutions", h.ListSolutions)
	authed.GET("/problems/:id/submissions", h.ListProblemSubmissions)
	authed.GET("/problems/:id/boards", h.ProblemBoards)
	authed.GET("/contests/:id", h.ContestDetail)
	authed.GET("/contests/:id/discuss", h.ListContestDiscuss)
	return r
}

// 按题号进来的读入口（隐藏题 8 与不存在题 999 的响应必须同形）
var visReadPaths = []struct{ method, path string }{
	{http.MethodPost, "/problems/%d/favorite"},
	{http.MethodPost, "/problems/%d/challenge/start"},
	{http.MethodPost, "/problems/%d/run"},
	{http.MethodGet, "/problems/%d/ai"},
	{http.MethodPost, "/problems/%d/solution-unlock"},
	{http.MethodGet, "/problems/%d/solutions"},
	{http.MethodGet, "/problems/%d/submissions"},
	{http.MethodGet, "/problems/%d/boards"},
	{http.MethodGet, "/problems/%d"},
}

func visSetup(t *testing.T) (*Handlers, *visFake) {
	t.Helper()
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	// 特权照常：题目全量可见 + 查看全部提交（内置 admin 同持两位；单条提交的可见性 = 题目可见 ∧ 提交可见）
	f.roles["va"] = &repo.Role{ID: "va", Perms: []string{repo.PermSubmissionViewAll, repo.PermProblemViewAll}}
	f.problems[7] = &repo.Problem{ID: 7, Title: "公开题", Difficulty: 2}
	f.problems[8] = &repo.Problem{ID: 8, Title: "隐藏题", Difficulty: 3, Hidden: true}
	f.submissions = map[int64]*repo.Submission{}
	vf := &visFake{fakeRepo: f}
	h := newTestHandlers(f)
	return h, vf
}

func TestProblemVisibilityGateReadPaths(t *testing.T) {
	for _, solved := range []bool{false, true} {
		h, vf := visSetup(t)
		if solved {
			h.repo = &acFake{vf} // 曾 AC 的学生视角
		} else {
			h.repo = vf
		}
		r := visEngine(h)
		tok := vf.addUser(h, 300, "stu", repo.RoleDefault, 0)

		// 公开题对照：详情读得到（不是 404）
		if code, _ := doJSON(r, "GET", "/api/problems/7", tok, ""); code != http.StatusOK {
			t.Fatalf("[solved=%v] 公开题详情 = %d，期望 200", solved, code)
		}
		for _, p := range visReadPaths {
			hiddenCode, hiddenBody := doJSON(r, p.method, fmt.Sprintf(p.path, 8), tok, "{}")
			missingCode, missingBody := doJSON(r, p.method, fmt.Sprintf(p.path, 999), tok, "{}")
			if hiddenCode != missingCode || hiddenBody["message"] != missingBody["message"] {
				t.Fatalf("[solved=%v] %s %s：隐藏题 = %d %v，不存在题 = %d %v，应同形",
					solved, p.method, p.path, hiddenCode, hiddenBody["message"], missingCode, missingBody["message"])
			}
			if hiddenCode == http.StatusOK {
				t.Fatalf("[solved=%v] %s %s：隐藏题不应 200", solved, p.method, p.path)
			}
		}
	}
}

func TestProblemVisibilityGateSolvedStudent(t *testing.T) {
	h, vf := visSetup(t)
	h.repo = &acFake{vf} // 曾 AC 的学生
	vf.pidSubs = []*repo.Submission{{
		ID: 900, UID: 200, Username: "别人", ProblemID: 7, ProblemTitle: "公开题", Published: true,
		Status: repo.StatusAccepted, Score: 100, Language: "cpp", Code: "// 他人源码"}}
	vf.submissions[900] = vf.pidSubs[0]
	vf.submissions[901] = &repo.Submission{ID: 901, UID: 300, Username: "stu", ProblemID: 8, ProblemTitle: "隐藏题",
		Published: true, Status: repo.StatusAccepted, Score: 100, Language: "cpp", Code: "// 自己的"}
	vf.submissions[902] = &repo.Submission{ID: 902, UID: 200, Username: "别人", ProblemID: 8, ProblemTitle: "隐藏题",
		Published: true, Status: repo.StatusAccepted, Score: 100, Language: "cpp", Code: "// 隐藏题上他人的"}
	r := visEngine(h)
	tok := vf.addUser(h, 300, "stu", repo.RoleDefault, 0)
	vf.addUser(h, 200, "other", repo.RoleDefault, 0)
	va := vf.addUser(h, 400, "va", "va", 0)

	// 可见题对照：曾 AC 的学生照常读提交列表（含代码）
	code, body := doJSON(r, "GET", "/api/problems/7/submissions", tok, "")
	list, _ := body["data"].(map[string]any)["list"].([]any)
	if code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["code"] != "// 他人源码" {
		t.Fatalf("公开题提交列表 = %d %v，期望 200 且带代码", code, body)
	}
	// 隐藏题：提交列表 / 题解 / 三榜一律 404
	for _, path := range []string{"/api/problems/8/submissions", "/api/problems/8/solutions", "/api/problems/8/boards"} {
		if code, body := doJSON(r, "GET", path, tok, ""); code != http.StatusNotFound {
			t.Fatalf("曾 AC 的学生读隐藏题 %s = %d %v，期望 404", path, code, body)
		}
	}
	// 单条提交：本人自己的仍可见；他人的 404（游客同样）；特权照常
	if code, _ := doJSON(r, "GET", "/api/submissions/901", tok, ""); code != http.StatusOK {
		t.Fatalf("本人读自己在隐藏题上的提交 = %d，期望 200", code)
	}
	if code, _ := doJSON(r, "GET", "/api/submissions/902", tok, ""); code != http.StatusNotFound {
		t.Fatalf("读他人在隐藏题上的提交 = %d，期望 404", code)
	}
	if code, _ := doJSON(r, "GET", "/api/submissions/902", "", ""); code != http.StatusNotFound {
		t.Fatalf("游客读隐藏题上的提交 = %d，期望 404", code)
	}
	if code, _ := doJSON(r, "GET", "/api/submissions/902", va, ""); code != http.StatusOK {
		t.Fatalf("「查看全部提交」读隐藏题上的提交 = %d，期望 200", code)
	}
}

func TestContestDiscussGateScheduled(t *testing.T) {
	h, vf := visSetup(t)
	h.repo = vf
	now := time.Now()
	vf.rounds = []*repo.Contest{
		{ID: 12, Title: "未开赛的比赛", CreatedBy: 50, Start: now.Add(24 * time.Hour), End: now.Add(30 * time.Hour)},
		{ID: 13, Title: "进行中的比赛", CreatedBy: 50, Start: now.Add(-time.Hour), End: now.Add(time.Hour)},
	}
	vf.unpubContests = vf.rounds
	r := visEngine(h)
	stu := vf.addUser(h, 300, "stu", repo.RoleDefault, 0)
	org := vf.addUser(h, 50, "organizer", repo.RoleDefault, 0)

	// 未开赛：学生看详情与讨论同形 404；组织者照常
	if code, body := doJSON(r, "GET", "/api/contests/12/discuss", stu, ""); code != http.StatusNotFound {
		t.Fatalf("学生读未开赛比赛的讨论 = %d %v，期望 404", code, body)
	}
	code, body := doJSON(r, "GET", "/api/contests/12/discuss", org, "")
	d, _ := body["data"].(map[string]any)
	if code != http.StatusOK || d["title"] != "未开赛的比赛" {
		t.Fatalf("组织者读未开赛比赛的讨论 = %d %v，期望 200 且带比赛名", code, body)
	}
	// 进行中：学生照常
	if code, _ := doJSON(r, "GET", "/api/contests/13/discuss", stu, ""); code != http.StatusOK {
		t.Fatalf("学生读进行中比赛的讨论 = %d，期望 200", code)
	}
}

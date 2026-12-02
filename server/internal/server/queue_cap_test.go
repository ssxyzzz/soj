package server

// 判题队列水位闸（v0.103 安全加固批）：练习与比赛 / 考试提交入口共用 queueAdmit——
// 本人排队中的新提交满 perUserQueueCap 份、或全站满 globalQueueCap 份即 429；
// 客观题不进队列、不查；参数校验排在前面，被参数拒掉的请求不占计数；
// 计数出错不放行；持「提交不限速」者同样受限。复用 fakeRepo 装配，路由在本文件自挂。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

type queueFake struct {
	*fakeRepo
	mine, total int64 // 两个计数各自的返回值
	depthErr    error // 计数出错注入
	userQ, allQ int   // 两个计数各被查了几次
	objCreated  int
}

func (f *queueFake) PendingHighDepthOfUser(_ context.Context, uid, limit int64) (int64, error) {
	f.userQ++
	if f.depthErr != nil {
		return 0, f.depthErr
	}
	if uid != 100 || limit != perUserQueueCap {
		return 0, errors.New("本人计数应按提交者的 uid 查、数到 perUserQueueCap 即止")
	}
	return f.mine, nil
}

func (f *queueFake) PendingHighDepth(_ context.Context, limit int64) (int64, error) {
	f.allQ++
	if f.depthErr != nil {
		return 0, f.depthErr
	}
	if limit != globalQueueCap {
		return 0, errors.New("全站计数应数到 globalQueueCap 即止")
	}
	return f.total, nil
}

func (f *queueFake) CreateObjectiveSubmission(context.Context, int64, string, *repo.Problem, []repo.ObjectiveAnswer, *repo.Contest, *repo.Exam) (int64, error) {
	f.objCreated++
	return 777, nil
}

// queueSetup 建号（uid 100）、挂三条提交路由；withRounds 时放一场进行中的比赛与一场进行中的考试，
// 都收录题 1。
func queueSetup(t *testing.T, withRounds bool, perms []string) (*gin.Engine, *queueFake, string) {
	t.Helper()
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault, Perms: perms}
	f.problems[1] = &repo.Problem{ID: 1, Title: "传统题", TimeLimitMS: 1000, MemoryLimitKB: 65536,
		Cases: []repo.CaseMeta{{InName: "1.in"}}}
	f.problems[2] = &repo.Problem{ID: 2, Title: "客观题", Type: repo.TypeObjective,
		Questions: []repo.ObjectiveQuestion{{Kind: repo.ObjSingle, Options: []string{"甲", "乙"}, Answer: []int{0}}}}
	now := time.Now()
	if withRounds {
		// 比赛与考试各收一道题：同一道题被进行中的比赛收录时考试通道关闭，不能共用
		f.problems[3] = &repo.Problem{ID: 3, Title: "考试题", TimeLimitMS: 1000, MemoryLimitKB: 65536,
			Cases: []repo.CaseMeta{{InName: "1.in"}}}
		f.rounds = []*repo.Contest{
			{ID: 30, Title: "比赛", Start: now.Add(-time.Minute), End: now.Add(time.Hour),
				Problems: []repo.ContestProblem{{PID: 1}}},
			{ID: 40, ClassID: 9, Title: "考试", Start: now.Add(-time.Minute), End: now.Add(time.Hour),
				Problems: []repo.ContestProblem{{PID: 3}}},
		}
		f.unpubContests = f.rounds[:1]
		f.exams = f.rounds[1:]
		f.isMember = true
	}
	qf := &queueFake{fakeRepo: f}
	h := newTestHandlers(f)
	h.repo = qf
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api")
	api.POST("/submissions", AuthRequired(h), h.CreateSubmission)
	authed := api.Group("", AuthRequired(h))
	authed.POST("/contests/:id/problems/:pid/submissions", h.SubmitToContest)
	authed.POST("/exams/:id/problems/:pid/submissions", h.SubmitToExam)
	return r, qf, f.addUser(h, 100, "stu", repo.RoleDefault, 0)
}

const queueCodeBody = `{"problem_id":1,"language":"cpp","code":"int main(){return 0;}"}`

func queuePost(r *gin.Engine, tok, path, body string) (int, map[string]any, string) {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Header().Get("Retry-After")
}

func TestQueueCapPracticeSubmission(t *testing.T) {
	r, qf, tok := queueSetup(t, false, nil)

	// 本人排队满 10 份：429 + Retry-After，不再查全站、不落库
	qf.mine = perUserQueueCap
	code, body, retry := queuePost(r, tok, "/api/submissions", queueCodeBody)
	if code != http.StatusTooManyRequests || !strings.Contains(body["message"].(string), "排队中的提交已有 10 份") || retry != queueFullRetryS {
		t.Fatalf("本人到顶 = %d %v Retry-After=%q，期望 429", code, body, retry)
	}
	if qf.userQ != 1 || qf.allQ != 0 || qf.createSubmissions != 0 {
		t.Fatalf("本人到顶后不应再查全站或落库：userQ=%d allQ=%d created=%d", qf.userQ, qf.allQ, qf.createSubmissions)
	}

	// 本人未满、全站满 500 份：429
	qf.mine, qf.total = perUserQueueCap-1, globalQueueCap
	if code, body, retry := queuePost(r, tok, "/api/submissions", queueCodeBody); code != http.StatusTooManyRequests ||
		!strings.Contains(body["message"].(string), "评测队列已满") || retry != queueFullRetryS {
		t.Fatalf("全站到顶 = %d %v，期望 429", code, body)
	}
	if qf.createSubmissions != 0 {
		t.Fatalf("全站到顶后仍落库（%d 次）", qf.createSubmissions)
	}

	// 两个都没到顶：照常提交
	qf.mine, qf.total = perUserQueueCap-1, globalQueueCap-1
	if code, body, _ := queuePost(r, tok, "/api/submissions", queueCodeBody); code != http.StatusOK || qf.createSubmissions != 1 {
		t.Fatalf("未到顶 = %d %v（落库 %d），期望 200 落库 1 次", code, body, qf.createSubmissions)
	}

	// 计数出错不放行
	qf.depthErr = errors.New("mongo 挂了")
	if code, _, _ := queuePost(r, tok, "/api/submissions", queueCodeBody); code != http.StatusInternalServerError || qf.createSubmissions != 1 {
		t.Fatalf("计数出错 = %d（落库 %d），期望 500 且不落库", code, qf.createSubmissions)
	}
	qf.depthErr = nil

	// 参数不合法的请求排在水位闸前面被拒，不占计数
	before := qf.userQ
	if code, _, _ := queuePost(r, tok, "/api/submissions", `{"problem_id":1,"language":"brainfuck","code":"x"}`); code != http.StatusBadRequest || qf.userQ != before {
		t.Fatalf("不支持的语言 = %d（计数 %d→%d），期望 400 且不查水位", code, before, qf.userQ)
	}

	// 客观题提交即判、不进队列：本人排队满员也照常受理，且不查水位
	qf.mine = perUserQueueCap
	before = qf.userQ
	objBody := `{"problem_id":2,"answers":[{"answer":[0]}]}`
	if code, body, _ := queuePost(r, tok, "/api/submissions", objBody); code != http.StatusOK || qf.objCreated != 1 || qf.userQ != before {
		t.Fatalf("客观题提交 = %d %v（判分 %d 次，计数 %d→%d），期望 200 且不查水位", code, body, qf.objCreated, before, qf.userQ)
	}

	// 持「提交不限速」者同样受水位闸约束
	r2, qf2, tok2 := queueSetup(t, false, []string{repo.PermSubmissionRateExempt})
	qf2.mine = perUserQueueCap
	if code, _, _ := queuePost(r2, tok2, "/api/submissions", queueCodeBody); code != http.StatusTooManyRequests || qf2.createSubmissions != 0 {
		t.Fatalf("不限速者本人到顶 = %d（落库 %d），期望 429", code, qf2.createSubmissions)
	}
}

func TestQueueCapRoundSubmission(t *testing.T) {
	codeBody := `{"language":"cpp","code":"int main(){return 0;}"}`
	for _, tc := range []struct{ name, path string }{
		{"比赛", "/api/contests/30/problems/1/submissions"},
		{"考试", "/api/exams/40/problems/3/submissions"},
	} {
		r, qf, tok := queueSetup(t, true, nil)

		// 本人排队满 10 份：场内提交同样被拒
		qf.mine = perUserQueueCap
		if code, body, _ := queuePost(r, tok, tc.path, codeBody); code != http.StatusTooManyRequests || qf.createSubmissions != 0 {
			t.Fatalf("%s内本人到顶 = %d %v（落库 %d），期望 429", tc.name, code, body, qf.createSubmissions)
		}
		// 全站满 500 份：同样被拒
		qf.mine, qf.total = 0, globalQueueCap
		if code, _, _ := queuePost(r, tok, tc.path, codeBody); code != http.StatusTooManyRequests || qf.createSubmissions != 0 {
			t.Fatalf("%s内全站到顶 = %d（落库 %d），期望 429", tc.name, code, qf.createSubmissions)
		}
		// 未到顶：照常落库
		qf.total = globalQueueCap - 1
		if code, body, _ := queuePost(r, tok, tc.path, codeBody); code != http.StatusOK || qf.createSubmissions != 1 {
			t.Fatalf("%s内未到顶 = %d %v（落库 %d），期望 200", tc.name, code, body, qf.createSubmissions)
		}
		// 场次不在进行中：轮不到水位闸
		qf.mine = perUserQueueCap
		for _, ct := range qf.rounds {
			ct.Start = time.Now().Add(time.Hour)
		}
		before := qf.userQ
		if code, _, _ := queuePost(r, tok, tc.path, codeBody); code != http.StatusBadRequest || qf.userQ != before {
			t.Fatalf("%s未开始 = %d（计数 %d→%d），期望 400 且不查水位", tc.name, code, before, qf.userQ)
		}
	}
}

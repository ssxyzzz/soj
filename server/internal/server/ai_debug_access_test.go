package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.mongodb.org/mongo-driver/v2/mongo"

	"soj/internal/ai"
	"soj/internal/repo"
)

type debugRepo struct {
	*fakeRepo
	calls   []*repo.AiCall
	saved   *repo.AiDebugResult
	saveErr error
}

func (f *debugRepo) IsMember(_ context.Context, classID, uid int64) (bool, error) {
	return f.memberRoles[[2]int64{classID, uid}] != "", nil
}

func (f *debugRepo) CountAiCallsToday(_ context.Context, uid int64) (int64, error) {
	var n int64
	for _, call := range f.calls {
		if call.UID == uid {
			n++
		}
	}
	return n, nil
}

func (f *debugRepo) RecordAiCall(_ context.Context, call *repo.AiCall) {
	f.calls = append(f.calls, call)
}

func (f *debugRepo) SaveAiDebugResult(_ context.Context, uid, sid, pid int64, content string) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = &repo.AiDebugResult{UID: uid, SID: sid, PID: pid, Content: content}
	return nil
}

func (f *debugRepo) GetAiDebugResult(_ context.Context, uid, sid int64) (*repo.AiDebugResult, error) {
	if f.saved == nil || f.saved.SID != sid || (f.saved.UID != uid && f.submissions[sid].UID != uid) {
		return nil, mongo.ErrNoDocuments
	}
	return f.saved, nil
}

func TestClassDebug(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":"修正循环边界"}}]}`)
	}))
	defer upstream.Close()
	f := &debugRepo{fakeRepo: baseFake()}
	f.aiCfg = &ai.Config{Active: "test", Providers: []ai.Provider{{Name: "test", APIKey: "test", BaseURL: upstream.URL}}}
	f.settings.AiStaffDailyLimit = new(1)
	f.roles["inspect"] = &repo.Role{ID: "inspect", Perms: []string{repo.PermSubmissionViewUser, repo.PermContestScoreView}}
	f.roles["manager"] = &repo.Role{ID: "manager", Perms: []string{repo.PermClassEditOwn, repo.PermProblemEditOwn}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault, Perms: []string{repo.PermAssignmentScoreView}}
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.memberRoles = map[[2]int64]string{{9, 11}: "member", {9, 12}: "member", {9, 13}: repo.ClassRoleAdmin, {9, 14}: "member"}
	f.classes = map[int64]*repo.Class{9: {ID: 9, OwnerID: 13}}
	f.assignments = map[int64]*repo.Assignment{7: {ID: 7, ClassID: 9, Problems: []int64{100}}}
	f.problems[100] = &repo.Problem{ID: 100, Difficulty: 3, Title: "求和"}
	f.rounds = []*repo.Contest{{ID: 5, ClassID: 9, Published: true, Scoreboard: true, CreatedBy: 13, Problems: []repo.ContestProblem{{PID: 100}}}}
	f.submissions = map[int64]*repo.Submission{
		51: {ID: 51, UID: 11, ProblemID: 100, Code: "int main(){}", Status: repo.StatusWrongAnswer, Published: true},
		52: {ID: 52, UID: 11, ProblemID: 101, Published: true},
		53: {ID: 53, UID: 15, ProblemID: 100, Published: true},
		54: {ID: 54, UID: 11, ProblemID: 100, Published: false},
		55: {ID: 55, UID: 11, ProblemID: 100, Status: repo.StatusAccepted, Code: "x", Published: true},
		56: {ID: 56, UID: 11, ProblemID: 100, Status: repo.StatusJudging, Code: "x", Published: true},
		57: {ID: 57, UID: 11, ProblemID: 100, ExamID: 5, Status: repo.StatusCompileError, Code: "x", Published: true},
	}
	h := newTestHandlers(f.fakeRepo)
	h.repo = f
	h.cfg.DataDir = t.TempDir()
	r := unpublishEngine(h)
	r.GET("/api/submissions/:id/ai-debug", AuthRequired(h), h.AiDebugResult)
	student := f.addUser(h, 11, "student", repo.RoleDefault, 0)
	inspector := f.addUser(h, 12, "inspector", "inspect", 0)
	manager := f.addUser(h, 13, "manager", "manager", 0)
	classmate := f.addUser(h, 14, "classmate", repo.RoleDefault, 0)
	outsider := f.addUser(h, 15, "outsider", "inspect", 0)
	root := f.addUser(h, 1, "root", repo.RoleRoot, 0)
	f.jadeBal[12] = 100
	const assignment = "?assignment_id=7"
	const exam = "?exam_id=5"
	post := func(token string, sid int, source string, want int) {
		t.Helper()
		path := fmt.Sprintf("/api/submissions/%d/ai-debug%s", sid, source)
		if code, body := doJSON(r, "POST", path, token, "{}"); code != want {
			t.Fatalf("POST %s 期望 %d，得到 %d %+v", path, want, code, body)
		}
	}
	post(inspector, 51, "", 403)
	post(inspector, 51, "?assignment_id=7&exam_id=5", 400)
	post(classmate, 51, assignment, 403)
	post(outsider, 51, assignment, 403)
	post(inspector, 52, assignment, 404)
	post(inspector, 53, assignment, 403)
	post(inspector, 54, assignment, 403)
	post(inspector, 55, assignment, 400)
	post(inspector, 56, assignment, 400)
	post(inspector, 51, exam, 403)
	post(inspector, 57, "?exam_id=6", 403)
	post(classmate, 57, exam, 403)
	post(outsider, 57, exam, 403)
	f.rounds[0].Published = false
	post(inspector, 57, exam, 403)
	f.rounds[0].Published = true
	if f.saved != nil || len(f.calls) != 0 || f.jadeBal[12] != 100 {
		t.Fatal("拒绝的请求不应产生结果或费用")
	}
	f.saveErr = errors.New("保存失败")
	post(inspector, 51, assignment, 500)
	if f.saved != nil || f.jadeBal[12] != 100 {
		t.Fatal("落档失败应退还发起人费用")
	}
	f.saveErr = nil
	post(inspector, 51, assignment, 200)
	if len(f.calls) != 1 || f.calls[0].UID != 12 || f.calls[0].Cost <= 0 || f.saved.UID != 12 || f.jadeBal[12] != 100-f.calls[0].Cost || f.jadeBal[11] != 0 {
		t.Fatal("分析应按发起人计费、审计和落档")
	}
	left := f.jadeBal[12]
	for token, want := range map[string]string{student: "修正循环边界", inspector: "修正循环边界", manager: "", root: ""} {
		code, body := doJSON(r, "GET", "/api/submissions/51/ai-debug", token, "")
		if code != 200 || body["data"].(map[string]any)["content"] != want {
			t.Fatalf("回看期望 %q，得到 %d %+v", want, code, body)
		}
	}
	if len(f.calls) != 1 || f.jadeBal[12] != left || f.jadeBal[11] != 0 {
		t.Fatal("回看不能计次或扣玉")
	}
	post(manager, 51, assignment, 200)
	post(manager, 51, assignment, 429)
	if len(f.calls) != 2 || f.calls[1].UID != 13 || f.calls[1].Cost != 0 || f.saved.UID != 13 {
		t.Fatal("特权层应按发起人计次")
	}
	post(inspector, 57, exam, 200)
	if f.saved.SID != 57 || f.saved.UID != 12 {
		t.Fatal("已公开班级考试的分析落档错误")
	}
	f.unpubContests = []*repo.Contest{{ID: 4, Problems: []repo.ContestProblem{{PID: 100}}}}
	h.invalidateLocks()
	post(inspector, 57, exam, 403)
	if code, _ := doJSON(r, "GET", "/api/submissions/57/ai-debug", student, ""); code != http.StatusForbidden {
		t.Fatal("锁题期不可通过回看分析获取答案")
	}
}

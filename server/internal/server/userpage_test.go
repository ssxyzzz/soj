package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"soj/internal/repo"
)

type recentProfileRepo struct {
	*fakeRepo
	calls int
	owner int64
	limit int
}

func (f *recentProfileRepo) UserRecentSubmissions(_ context.Context, uid int64, limit int) ([]*repo.Submission, error) {
	f.owner, f.limit = uid, limit
	return []*repo.Submission{
		{ID: 9, ProblemID: 1, Status: repo.StatusAccepted, Score: 100},
		{ID: 8, ProblemID: 1, Status: repo.StatusWrongAnswer},
		{ID: 7, ProblemID: 2}, {ID: 6, ProblemID: 3}, {ID: 5, ProblemID: 4},
		{ID: 4, ProblemID: 5}, {ID: 3, ProblemID: 6},
	}, nil
}

func (f *recentProfileRepo) ProblemSummariesByIDs(_ context.Context, ids []int64) (map[int64]*repo.ProblemSummary, error) {
	f.calls++
	out := make(map[int64]*repo.ProblemSummary)
	for _, id := range ids {
		if id == 6 { // 题目已删除
			continue
		}
		out[id] = &repo.ProblemSummary{
			ID: id, Title: "模拟题", Tags: []int64{10, 21}, Difficulty: 4,
			Hidden: id == 2, Duplicate: id == 3,
		}
	}
	return out, nil
}

func TestRecentSubmissionTable(t *testing.T) {
	f := &recentProfileRepo{fakeRepo: baseFake()}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f.roles[repo.RoleAdmin] = &repo.Role{ID: repo.RoleAdmin, Perms: []string{repo.PermProblemViewAll}}
	now := time.Now()
	f.unpubContests = []*repo.Contest{
		{Start: now.Add(-time.Hour), End: now.Add(time.Hour), CreatedBy: 7, HideMeta: true, Problems: []repo.ContestProblem{{PID: 4}}},
		{Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Problems: []repo.ContestProblem{{PID: 5}}},
	}
	h := newTestHandlers(f.fakeRepo)
	h.repo = f
	h.rank = newRankCache(&fakeRankSource{})
	r := rankTestEngine(h)
	f.addUser(h, 200, "owner", repo.RoleDefault, 0)
	student := f.addUser(h, 100, "viewer", repo.RoleDefault, 0)
	admin := f.addUser(h, 1, "admin", repo.RoleAdmin, 0)
	organizer := f.addUser(h, 7, "organizer", repo.RoleDefault, 0)
	read := func(token string) []any {
		t.Helper()
		f.calls = 0
		status, body := doJSON(r, "GET", "/api/users/200/profile", token, "")
		if status != http.StatusOK || f.calls != 1 || f.owner != 200 || f.limit != 20 {
			t.Fatalf("近期提交查询错误 status=%d, calls=%d, owner=%d, limit=%d", status, f.calls, f.owner, f.limit)
		}
		return body["data"].(map[string]any)["recent"].([]any)
	}
	rows := read(student)
	if len(rows) != 3 {
		t.Fatalf("隐藏、重复、未开赛、已删除的题目应剔除，得到 %v", rows)
	}
	for i, want := range []string{repo.StatusAccepted, repo.StatusWrongAnswer} {
		row := rows[i].(map[string]any)
		if row["id"] != float64(9-i) || row["pid"] != float64(1) || row["status"] != want || row["title"] != "模拟题" ||
			row["difficulty"] != float64(4) || len(row["tags"].([]any)) != 2 {
			t.Fatalf("同题两次提交的顺序、状态或元数据错误 %v", row)
		}
	}
	locked := rows[2].(map[string]any)
	if locked["pid"] != float64(4) || locked["tags"] != nil || locked["difficulty"] != nil {
		t.Fatalf("赛时隐藏的知识点或难度泄漏 %v", locked)
	}
	if row := read(organizer)[2].(map[string]any); row["tags"] == nil || row["difficulty"] == nil {
		t.Fatalf("组织者缺少题目摘要 %v", row)
	}
	if all := read(admin); len(all) != 6 || all[4].(map[string]any)["tags"] == nil {
		t.Fatalf("全量可见权限下仍须剔除已删除的题目 %v", all)
	}
}

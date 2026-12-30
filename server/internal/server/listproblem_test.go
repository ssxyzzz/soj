package server

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"soj/internal/repo"
)

func (f *fakeRepo) ProblemListForItem(ctx context.Context, id, pid int64) (*repo.ProblemList, error) {
	l, err := f.GetProblemList(ctx, id)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(repo.FlattenPIDs(l.Chapters), pid) {
		return nil, mongo.ErrNoDocuments
	}
	return l, nil
}

func TestListProblemScope(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f.problems[7] = &repo.Problem{ID: 7, Title: "练习题", Difficulty: 1}
	f.problems[8] = &repo.Problem{ID: 8, Title: "隐藏题", Hidden: true}
	f.problems[9] = &repo.Problem{ID: 9, Title: "另一题"}
	f.lists[1] = &repo.ProblemList{ID: 1, Title: "语法", CreatedBy: 101, Chapters: []repo.ListEntry{{Problems: []int64{7, 8}}}}
	h := newTestHandlers(f)
	r := favoriteEngine(h)
	r.GET("/api/lists/:id/problems/:pid", AuthRequired(h), h.GetListProblem)
	token := f.addUser(h, 100, "student", repo.RoleDefault, 0)
	get := func(url, tok string, want int) map[string]any {
		t.Helper()
		code, body := doJSON(r, "GET", url, tok, "")
		if code != want {
			t.Fatalf("%s expected %d got %d", url, want, code)
		}
		data, _ := body["data"].(map[string]any)
		return data
	}
	const path = "/api/lists/1/problems/7"
	get(path, "", http.StatusUnauthorized)
	get("/api/lists/1/problems/9", token, 404)
	get("/api/lists/1/problems/8", token, 404)
	get("/api/lists/2/problems/7", token, 404)
	if get("/api/problems/7", token, 200)["list"] != nil {
		t.Fatal("普通题没有题单来源")
	}
	d := get(path, token, 200)
	if d["list"].(map[string]any)["title"] != "语法" || d["title"] != "练习题" {
		t.Fatalf("unexpected detail: %v", d)
	}
	f.lists[1].Hidden = true
	get(path, token, 404)
	get(path, f.addUser(h, 101, "owner", repo.RoleDefault, 0), 200)
	f.lists[1].Hidden = false
	f.unpubContests = []*repo.Contest{{ID: 2, Start: time.Now().Add(time.Hour), Problems: []repo.ContestProblem{{PID: 7}}}}
	h.invalidateLocks()
	if get(path, token, 404)["contest_id"] != float64(2) {
		t.Fatal("题单不能绕过锁题")
	}
}

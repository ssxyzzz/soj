package server

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

// 批量读取题目摘要、分数和收藏后，详情按作业顺序展示，编辑清单保留已删除题的位置。
func TestAssignmentDetailProblemOrder(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.classes[1] = &repo.Class{ID: 1, OwnerID: 11}
	f.assignments[2] = &repo.Assignment{ID: 2, ClassID: 1, Problems: []int64{7, 99, 3}}
	f.problems[7] = &repo.Problem{ID: 7, Title: "首题"}
	f.problems[3] = &repo.Problem{ID: 3, Title: "末题"}
	f.bestScores[7], f.bestScores[3] = 70, 30
	f.favorites = map[int64]map[int64]bool{11: {3: true}}
	h := newTestHandlers(f)
	token := f.addUser(h, 11, "teacher", repo.RoleRoot, 1)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/assignments/:id", AuthRequired(h), h.GetAssignmentDetail)

	code, body := doJSON(r, http.MethodGet, "/api/assignments/2", token, "")
	if code != http.StatusOK {
		t.Fatalf("作业详情 HTTP %d，响应 %v", code, body)
	}
	data := body["data"].(map[string]any)
	problems := data["problems"].([]any)
	if len(problems) != 2 {
		t.Fatalf("详情应跳过已删除题，实际 %v", problems)
	}
	first, last := problems[0].(map[string]any), problems[1].(map[string]any)
	if first["id"] != float64(7) || first["my_score"] != float64(70) || first["favorite"] == true ||
		last["id"] != float64(3) || last["my_score"] != float64(30) || last["favorite"] != true {
		t.Errorf("题目顺序、分数或收藏错位，实际 %v", problems)
	}
	edit := data["edit_problems"].([]any)
	if len(edit) != 3 || edit[0].(map[string]any)["id"] != float64(7) ||
		edit[1].(map[string]any)["id"] != float64(99) || edit[2].(map[string]any)["id"] != float64(3) {
		t.Errorf("编辑清单应保留原顺序和已删除题，实际 %v", edit)
	}
}

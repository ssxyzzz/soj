package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"soj/internal/repo"
)

type moderationRepo struct {
	*fakeRepo
	writes int
}

func (r *moderationRepo) SetDiscussTopicFlags(_ context.Context, _ int64, pin, feature, lock, private *bool) error {
	r.writes++
	return nil
}

func TestDiscussionPromotionIsIndependent(t *testing.T) {
	f := &moderationRepo{fakeRepo: baseFake()}
	f.discussTopic = &repo.DiscussTopic{ID: 9, Scope: repo.DiscussScopeGlobal, UID: 100}
	h := newTestHandlers(f.fakeRepo)
	h.repo = f
	r := testEngine(h)
	r.POST("/api/discuss/:tid/mod", AuthRequired(h), h.ModDiscussTopic)
	add := func(uid int64, role string, perms ...string) string {
		f.roles[role] = &repo.Role{ID: role, Perms: perms}
		return f.addUser(h, uid, role, role, 0)
	}
	promoter := add(101, "promoter", repo.PermDiscussPromote)
	manager := add(102, "manager", repo.PermDiscussManage)
	editor := add(103, "editor", repo.PermDiscussEditOthers)
	root := add(104, repo.RoleRoot, repo.PermAll)
	const url = "/api/discuss/9"
	check := func(token, payload string, want int) {
		t.Helper()
		writes := f.writes
		if want == http.StatusOK {
			writes++
		}
		code, body := doJSON(r, "POST", url+"/mod", token, payload)
		if code != want || f.writes != writes {
			t.Fatalf("请求 %s，状态 %d，预期 %d，写入 %d 次，预期 %d 次 %v", payload, code, want, f.writes, writes, body)
		}
	}
	for _, tc := range []struct {
		token           string
		promote, manage bool
	}{{promoter, true, false}, {manager, false, true}, {editor, false, false}, {root, true, true}} {
		code, data := doJSON(r, "GET", url, tc.token, "")
		if code != 200 {
			t.Fatal(data)
		}
		topic := data["data"].(map[string]any)["topic"].(map[string]any)
		if topic["can_promote"] != tc.promote || topic["can_manage"] != tc.manage {
			t.Fatal(topic)
		}
	}
	check(promoter, `{"pinned":true,"featured":true}`, 200)
	check(promoter, `{"pinned":false,"featured":false}`, 200)
	check(promoter, `{"pinned":true,"locked":true}`, 403)
	check(manager, `{"locked":false}`, 200)
	check(manager, `{"featured":true,"locked":true}`, 403)
	check(editor, `{"pinned":true}`, 403)
	check(editor, `{"private":true}`, 403)
	check(root, `{"locked":true,"pinned":true}`, 200)
	off := false
	f.settings.DiscussGlobalEnabled = &off
	check(promoter, `{"pinned":true}`, 403)
	f.settings.DiscussGlobalEnabled = nil
	f.discussTopic.Scope, f.discussTopic.ScopeID = repo.DiscussScopeProblem, 6
	f.problems[6] = &repo.Problem{ID: 6, Hidden: true}
	check(promoter, `{"featured":true}`, 404)
	f.rounds = []*repo.Contest{{ID: 3, CreatedBy: 104, Start: time.Now().Add(-time.Hour), End: time.Now().Add(time.Hour)}}
	f.discussTopic.Scope, f.discussTopic.ScopeID, f.discussTopic.Private = repo.DiscussScopeContest, 3, true
	check(promoter, `{"featured":true}`, 404)
	check(promoter, `{"private":false}`, 404)
	f.discussTopic.UID = 101
	check(promoter, `{"private":false}`, 403)
	check(promoter, `{"pinned":true}`, 403)
	check(manager, `{"locked":true}`, 200)
}

func TestBackupStatusForKeyManagement(t *testing.T) {
	f := baseFake()
	f.roles["keys"] = &repo.Role{ID: "keys", Perms: []string{repo.PermBackupKeys}}
	f.roles["run"] = &repo.Role{ID: "run", Perms: []string{repo.PermBackupRun}}
	f.roles["other"] = &repo.Role{ID: "other"}
	h := newTestHandlers(f)
	h.cfg.KeysDir, h.cfg.BackupDir = t.TempDir(), t.TempDir()
	r := testEngine(h)
	r.GET("/api/admin/backup", AuthRequired(h), RequirePermAny(repo.PermBackupRun, repo.PermBackupKeys), h.BackupStatus)
	for i, role := range []string{"keys", "run", "other"} {
		tok := f.addUser(h, int64(i+100), role, role, 0)
		code, body := doJSON(r, "GET", "/api/admin/backup", tok, "")
		if role == "other" {
			if code != http.StatusForbidden {
				t.Fatal(body)
			}
			continue
		}
		data, _ := body["data"].(map[string]any)
		if code != http.StatusOK || data["mode"] == nil || (len(data) == 1) != (role == "keys") {
			t.Fatalf("%s 模式和任务字段异常 %v", role, body)
		}
	}
}

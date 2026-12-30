package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"soj/internal/repo"
)

type discussionDetailRepo struct{ *fakeRepo }

type discussionEditRepo struct {
	*hardFake
	logs []repo.SecurityLog
}

func (r *discussionEditRepo) AddSecurityLog(_ context.Context, entry repo.SecurityLog) error {
	r.logs = append(r.logs, entry)
	return nil
}

func TestDiscussEditOthers(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.roles[repo.RoleAdmin] = &repo.Role{ID: repo.RoleAdmin, Perms: []string{repo.PermDiscussCreate, repo.PermDiscussManage}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault, Perms: []string{repo.PermDiscussCreate}}
	f.roles["editor"] = &repo.Role{ID: "editor", Perms: []string{repo.PermDiscussEditOthers}}
	f.discussTopic = &repo.DiscussTopic{ID: 7, Scope: repo.DiscussScopeGlobal, UID: 400, Kind: repo.DiscussKindFeedback}
	repoStub := &discussionEditRepo{hardFake: &hardFake{fakeRepo: f, muted: map[int64]bool{}}}
	h := newTestHandlers(f)
	h.repo = repoStub
	read, write := testEngine(h), hardEngine(h)
	root := f.addUser(h, 100, "root", repo.RoleRoot, 0)
	admin := f.addUser(h, 200, "mod", repo.RoleAdmin, 0)
	editor := f.addUser(h, 300, "editor", "editor", 0)
	owner := f.addUser(h, 400, "owner", repo.RoleDefault, 0)
	reader := f.addUser(h, 500, "reader", repo.RoleDefault, 0)
	const path = "/api/discuss/7"
	const payload = `{"title":"修订","kind":"feedback","content":"正文示例"}`
	for _, tc := range []struct {
		name, token  string
		edit, manage bool
	}{
		{"root", root, true, true},
		{"管理员", admin, false, true},
		{"普通作者", owner, true, false},
		{"其他用户", reader, false, false},
		{"仅编辑权限", editor, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, d := doJSON(read, "GET", path, tc.token, "")
			if code != 200 {
				t.Fatal(d)
			}
			topic := d["data"].(map[string]any)["topic"].(map[string]any)
			if topic["can_edit"] != tc.edit || topic["can_manage"] != tc.manage {
				t.Fatal(topic)
			}
			before := len(repoStub.topicWrites)
			code, d = doJSON(write, "PATCH", path, tc.token, payload)
			if tc.edit {
				if code != http.StatusOK || len(repoStub.topicWrites) != before+1 {
					t.Fatalf("保存失败 %d %v", code, d)
				}
			} else if code != http.StatusForbidden || len(repoStub.topicWrites) != before {
				t.Fatalf("越权编辑 %d %v", code, d)
			}
		})
	}
	if len(repoStub.logs) != 2 || repoStub.logs[0].UID != 100 || repoStub.logs[1].UID != 300 {
		t.Fatalf("只应记录跨作者编辑 %v", repoStub.logs)
	}
	for _, e := range repoStub.logs {
		if e.Type != repo.SecDiscussEdit || !strings.Contains(e.Detail, "#7") || strings.Contains(e.Detail, "正文示例") {
			t.Fatal(e)
		}
	}
	assertDenied := func(status int, body string) {
		t.Helper()
		code, response := doJSON(write, "PATCH", path, editor, body)
		if code != status || len(repoStub.topicWrites) != 3 || len(repoStub.logs) != 2 {
			t.Fatalf("拒绝写入应返回 %d，实际 %d %v", status, code, response)
		}
	}
	f.discussTopic.UID = 300 // 仅持有跨作者编辑权限，仍不能绕过自己的发帖限制。
	assertDenied(403, payload)
	f.discussTopic.UID = 400
	f.settings.DiscussGlobalLocked = true
	assertDenied(403, payload)
	f.settings.DiscussGlobalLocked = false
	repoStub.muted[300] = true
	assertDenied(403, payload)
	delete(repoStub.muted, 300)
	f.discussTopic.Deleted = true
	assertDenied(403, payload)
	f.discussTopic.Deleted = false
	f.discussTopic.Scope, f.discussTopic.ScopeID = repo.DiscussScopeProblem, 6
	f.problems[6] = &repo.Problem{ID: 6, Hidden: true}
	assertDenied(404, `{"title":"修订","kind":"help","content":"正文"}`)
	f.rounds = []*repo.Contest{{ID: 3, CreatedBy: 100, Start: time.Now().Add(-time.Hour), End: time.Now().Add(time.Hour)}}
	f.discussTopic.Scope, f.discussTopic.ScopeID, f.discussTopic.Private = repo.DiscussScopeContest, 3, true
	assertDenied(404, `{"title":"修订","kind":"question","content":"正文"}`)
}

func (r discussionDetailRepo) ListDiscussReplyPage(context.Context, int64, int) ([]*repo.DiscussReply, int64, error) {
	return []*repo.DiscussReply{{ID: 2, TID: 7, UID: 200}}, 1, nil
}

func (r discussionDetailRepo) ListDiscussReplyChildren(context.Context, int64, []int64) ([]*repo.DiscussReply, error) {
	return []*repo.DiscussReply{{ID: 3, TID: 7, UID: 100, ReplyTo: 2}}, nil
}

func TestDiscussionDetailAuthorsAndSource(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	h.repo = discussionDetailRepo{f}
	r := testEngine(h)
	token := f.addUser(h, 100, "reader", repo.RoleDefault, 0)
	f.addUser(h, 200, "author", repo.RoleDefault, 0)
	f.users[100].QQ, f.users[100].QQAvatar = "12345", true
	f.users[200].QQ = "54321"
	f.discussTopic = &repo.DiscussTopic{ID: 7, UID: 100, Scope: repo.DiscussScopeProblem, ScopeID: 5}
	f.problems[5] = &repo.Problem{ID: 5, Title: "数组", Difficulty: 4, Hidden: true}
	if code, _ := doJSON(r, "GET", "/api/discuss/7", token, ""); code != http.StatusNotFound {
		t.Fatalf("隐藏题的讨论不应下发，状态 %d", code)
	}
	f.problems[5].Hidden = false
	code, body := doJSON(r, "GET", "/api/discuss/7", token, "")
	if code != http.StatusOK {
		t.Fatal(body)
	}
	data := body["data"].(map[string]any)
	topic := data["topic"].(map[string]any)
	source := topic["source"].(map[string]any)
	if source["title"] != "数组" || source["difficulty"] != float64(4) {
		t.Fatal(source)
	}
	replies := data["replies"].([]any)
	for i, a := range []map[string]any{topic, replies[0].(map[string]any), replies[1].(map[string]any)} {
		if a["level"] == nil || a["qq"] != nil {
			t.Fatalf("作者信息异常 %v", a)
		}
		if i == 1 && a["avatar_url"] != nil || i != 1 && a["avatar_url"] != qqAvatarURL("12345") {
			t.Fatalf("头像未遵循公开设置 %v", a)
		}
	}
}

func TestDiscussionPrivateContestSource(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	r := testEngine(h)
	student := f.addUser(h, 100, "student", repo.RoleDefault, 0)
	owner := f.addUser(h, 200, "owner", repo.RoleDefault, 0)
	f.rounds = []*repo.Contest{{ID: 3, CreatedBy: 200, Title: "练习赛", Start: time.Now().Add(-time.Hour), End: time.Now().Add(time.Hour)}}
	f.discussTopic = &repo.DiscussTopic{ID: 7, UID: 300, Scope: repo.DiscussScopeContest, ScopeID: 3, Private: true}
	if code, _ := doJSON(r, "GET", "/api/discuss/7", student, ""); code != http.StatusNotFound {
		t.Fatalf("赛时私密话题应返回 404，实际 %d", code)
	}
	code, body := doJSON(r, "GET", "/api/discuss/7", owner, "")
	if code != 200 {
		t.Fatal(body)
	}
	topic := body["data"].(map[string]any)["topic"].(map[string]any)
	source := topic["source"].(map[string]any)
	if source["title"] != "练习赛" || source["status"] != "running" || topic["reply_blocked"] != nil {
		t.Fatal(topic)
	}
	f.discussTopic.Private = false
	_, body = doJSON(r, "GET", "/api/discuss/7", student, "")
	if body["data"].(map[string]any)["topic"].(map[string]any)["reply_blocked"] == nil {
		t.Fatal("赛时其他学生只读")
	}
}

func TestDiscussionAuthorRankOnly(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	r := rankTestEngine(h)
	token := f.addUser(h, 100, "student", repo.RoleDefault, 0)
	h.rank = newRankCache(&fakeRankSource{rows: []repo.RankRow{{UID: 100, Solved: 8}}})
	code, body := doJSON(r, "GET", "/api/users/100/profile?view=rank", token, "")
	if code != 200 {
		t.Fatal(body)
	}
	data := body["data"].(map[string]any)
	rank := data["rank"].(map[string]any)
	if len(data) != 1 || rank["rank"] != float64(1) || rank["solved"] != float64(8) {
		t.Fatal(data)
	}
}

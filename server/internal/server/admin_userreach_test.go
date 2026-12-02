package server

// 用户管理越权闸（v0.103 安全加固批）契约：非 root 持 admin.user.manage 只能管普通用户——
// root 角色动不得，权限超过自己的角色赋不得、持该角色的账号也改不得账号字段；建号 / 编辑 /
// 改 ID / 花名册导入四个写入口同一道闸；资料字段不受限；root 不受限。复用
// handler_httptest_test.go 的 fakeRepo 装配，路由在本文件自挂（与 server.go 注册同形）。

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"soj/internal/auth"
	"soj/internal/repo"
)

// reachFake 补齐被测路径用到、fakeRepo 尚未实现的用户管理写方法（口径对照 repo/user.go、changeuid.go）。
type reachFake struct {
	*fakeRepo
	updated   []int64    // UpdateUser 命中的账号（越权被拒时不应出现）
	changeIDs [][2]int64 // 越权闸放行后真正到达 repo 的改 ID
}

func (f *reachFake) UpdateUser(_ context.Context, id int64, p repo.UserPatch) error {
	u, ok := f.users[id]
	if !ok {
		return mongo.ErrNoDocuments
	}
	f.updated = append(f.updated, id)
	if p.Role != nil {
		u.Role = *p.Role
	}
	if p.PwdHash != nil {
		u.PasswordHash = *p.PwdHash
	}
	if p.Uname != nil {
		u.Username = *p.Uname
	}
	if p.Nickname != nil {
		u.Nickname = *p.Nickname
	}
	return nil
}

func (f *reachFake) BumpPwdVer(_ context.Context, uid int64) error {
	if u := f.users[uid]; u != nil {
		u.PwdVer++
	}
	return nil
}

func (f *reachFake) SyncUnameReferences(context.Context, int64, string) error { return nil }

func (f *reachFake) ListRoles(context.Context) ([]*repo.Role, error) {
	out := make([]*repo.Role, 0, len(f.roles))
	for _, r := range f.roles {
		out = append(out, r)
	}
	return out, nil
}

func (f *reachFake) ChangeUserID(_ context.Context, oldID, newID int64) (map[string]int64, error) {
	if f.users[oldID] == nil {
		return nil, repo.ErrChangeIDNotFound
	}
	f.changeIDs = append(f.changeIDs, [2]int64{oldID, newID})
	return map[string]int64{"users": 1}, nil
}

func reachEngine(h *Handlers) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authed := r.Group("/api", AuthRequired(h))
	authed.POST("/admin/users", RequirePerm(repo.PermAdminUserManage), h.AdminCreateUser)
	authed.PATCH("/admin/users/:id", RequirePerm(repo.PermAdminUserManage), h.AdminUpdateUser)
	authed.PATCH("/admin/users/:id/change-id", RequirePerm(repo.PermAdminUserManage), h.AdminChangeUserID)
	authed.POST("/admin/users/import-commit", RequirePerm(repo.PermAdminUserManage), h.AdminUserImportCommit)
	return r
}

// tmpPassword 每次运行随机生成的一次性口令（只活在内存，不落源码）。
func tmpPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "Tmp-" + hex.EncodeToString(b) // 20 位，过得了长度与弱口令黑名单
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// reachSetup 六个角色 + 五个账号：操作者 ua 持用户管理位；sub 的权限 ⊆ ua，big 的权限 ⊋ ua。
func reachSetup(t *testing.T) (*gin.Engine, *reachFake, string, string) {
	t.Helper()
	f := baseFake()
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Name: "超级管理员", Perms: []string{repo.PermAll}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault, Name: "普通用户",
		Perms: []string{repo.PermUserNicknameEdit, repo.PermClassEditOwn, repo.PermAssignmentScoreView}}
	f.roles[repo.RoleAdmin] = &repo.Role{ID: repo.RoleAdmin, Name: "管理员",
		Perms: []string{repo.PermProblemViewAll, repo.PermSubmissionViewAll}}
	f.roles["ua"] = &repo.Role{ID: "ua", Name: "教务", Perms: []string{repo.PermAdminUserManage, repo.PermUserUsernameEdit}}
	f.roles["sub"] = &repo.Role{ID: "sub", Name: "教务助理", Perms: []string{repo.PermAdminUserManage}}
	f.roles["big"] = &repo.Role{ID: "big", Name: "出题教务", Perms: []string{repo.PermAdminUserManage, repo.PermProblemCreate}}
	h := newTestHandlers(f)
	rf := &reachFake{fakeRepo: f}
	h.repo = rf
	r := reachEngine(h)
	ua := f.addUser(h, 100, "ua_user", "ua", 0)
	root := f.addUser(h, 1, "root", repo.RoleRoot, 3)
	f.addUser(h, 2, "teacher", repo.RoleAdmin, 0)
	f.addUser(h, 200, "student", repo.RoleDefault, 0)
	f.addUser(h, 300, "assistant", "sub", 0)
	return r, rf, ua, root
}

func TestUserManageBoundary(t *testing.T) {
	r, rf, ua, root := reachSetup(t)
	pwd := tmpPassword(t)

	// 操作者自己升 root
	code, body := doJSON(r, "PATCH", "/api/admin/users/100", ua, jsonBody(t, map[string]any{"role": repo.RoleRoot}))
	if code != http.StatusForbidden {
		t.Fatalf("非 root 给自己赋 root = %d %v，期望 403", code, body)
	}
	// 重置初始管理员 / admin 的密码
	for _, id := range []string{"1", "2"} {
		if code, body = doJSON(r, "PATCH", "/api/admin/users/"+id, ua, jsonBody(t, map[string]any{"password": pwd})); code != http.StatusForbidden {
			t.Fatalf("非 root 重置 %s 号密码 = %d %v，期望 403", id, code, body)
		}
	}
	if rf.users[1].PasswordHash != "" || rf.users[2].PasswordHash != "" {
		t.Fatalf("root / admin 的口令被动过")
	}
	// 改 admin 的角色
	if code, body = doJSON(r, "PATCH", "/api/admin/users/2", ua, jsonBody(t, map[string]any{"role": repo.RoleDefault})); code != http.StatusForbidden {
		t.Fatalf("非 root 改 admin 角色 = %d %v，期望 403", code, body)
	}
	// 改 admin 的用户名（操作者持有 user.username.edit 也不行）
	if code, body = doJSON(r, "PATCH", "/api/admin/users/2", ua, jsonBody(t, map[string]any{"username": "hijacked"})); code != http.StatusForbidden {
		t.Fatalf("非 root 改 admin 用户名 = %d %v，期望 403", code, body)
	}
	// 给够得着的账号赋权限超过自己的角色
	if code, body = doJSON(r, "PATCH", "/api/admin/users/300", ua, jsonBody(t, map[string]any{"role": "big"})); code != http.StatusForbidden {
		t.Fatalf("非 root 赋权限超过自己的角色 = %d %v，期望 403", code, body)
	}
	// 改 admin 的 ID
	if code, body = doJSON(r, "PATCH", "/api/admin/users/2/change-id", ua, jsonBody(t, map[string]any{"newId": 50002})); code != http.StatusForbidden {
		t.Fatalf("非 root 改 admin 的 ID = %d %v，期望 403", code, body)
	}
	if len(rf.updated) != 0 || len(rf.changeIDs) != 0 {
		t.Fatalf("被拒的请求不得落到写入口：updated=%v changeIDs=%v", rf.updated, rf.changeIDs)
	}
	if rf.users[100].Role != "ua" || rf.users[2].Role != repo.RoleAdmin || rf.users[2].Username != "teacher" {
		t.Fatalf("被拒的请求不得改动数据：ua=%s admin=%s/%s", rf.users[100].Role, rf.users[2].Role, rf.users[2].Username)
	}

	// 够得着的：普通用户的密码 / 角色，权限不超过自己的账号
	if code, body = doJSON(r, "PATCH", "/api/admin/users/200", ua, jsonBody(t, map[string]any{"password": pwd})); code != http.StatusOK {
		t.Fatalf("非 root 重置普通用户密码 = %d %v，期望 200", code, body)
	}
	if !auth.CheckPassword(rf.users[200].PasswordHash, pwd) {
		t.Fatalf("普通用户新口令未生效")
	}
	if code, body = doJSON(r, "PATCH", "/api/admin/users/300", ua, jsonBody(t, map[string]any{"role": "default"})); code != http.StatusOK {
		t.Fatalf("非 root 把权限不超过自己的账号降为普通用户 = %d %v，期望 200", code, body)
	}
	if code, body = doJSON(r, "PATCH", "/api/admin/users/200/change-id", ua, jsonBody(t, map[string]any{"newId": 50001})); code != http.StatusOK {
		t.Fatalf("非 root 改普通用户 ID = %d %v，期望 200", code, body)
	}
	// 资料字段不受限：admin 的昵称照常可改
	if code, body = doJSON(r, "PATCH", "/api/admin/users/2", ua, jsonBody(t, map[string]any{"nickname": "王老师"})); code != http.StatusOK {
		t.Fatalf("非 root 改 admin 昵称 = %d %v，期望 200", code, body)
	}

	// root 不受限
	if code, body = doJSON(r, "PATCH", "/api/admin/users/100", root, jsonBody(t, map[string]any{"role": repo.RoleRoot})); code != http.StatusOK {
		t.Fatalf("root 给他人赋 root = %d %v，期望 200", code, body)
	}
	if code, body = doJSON(r, "PATCH", "/api/admin/users/1", root, jsonBody(t, map[string]any{"role": repo.RoleDefault})); code != http.StatusBadRequest {
		t.Fatalf("初始管理员 root 保护失效 = %d %v，期望 400", code, body)
	}
}

func TestUserManageBoundaryCreateAndImport(t *testing.T) {
	r, rf, ua, _ := reachSetup(t)
	pwd := tmpPassword(t)

	// 建号：root 角色被拒，普通用户可建
	if code, body := doJSON(r, "POST", "/api/admin/users", ua, jsonBody(t, map[string]any{"username": "backdoor", "password": pwd, "role": repo.RoleRoot})); code != http.StatusForbidden {
		t.Fatalf("非 root 建 root 号 = %d %v，期望 403", code, body)
	}
	if code, body := doJSON(r, "POST", "/api/admin/users", ua, jsonBody(t, map[string]any{"username": "newstu", "password": pwd, "role": repo.RoleDefault})); code != http.StatusOK {
		t.Fatalf("非 root 建普通用户 = %d %v，期望 200", code, body)
	}
	// 花名册：行内 root 角色落失败明细，普通用户行照常建号
	rows := []map[string]any{
		{"row": 2, "username": "imp_root", "password": pwd, "role": repo.RoleRoot},
		{"row": 3, "username": "imp_stu", "password": pwd, "role": repo.RoleDefault},
		{"row": 4, "username": "imp_big", "password": pwd, "role": "big"},
	}
	code, body := doJSON(r, "POST", "/api/admin/users/import-commit", ua, jsonBody(t, map[string]any{"rows": rows}))
	if code != http.StatusOK {
		t.Fatalf("花名册提交 = %d %v，期望 200", code, body)
	}
	d, _ := body["data"].(map[string]any)
	if d["success"] != float64(1) {
		t.Fatalf("应只有普通用户行建号成功，实际 success=%v", d["success"])
	}
	failed, _ := d["failed"].([]any)
	if len(failed) != 2 {
		t.Fatalf("root 行与越权角色行都应落失败明细，实际 %v", failed)
	}
	for _, raw := range failed {
		row := raw.(map[string]any)
		if !strings.Contains(row["reason"].(string), "仅 root") {
			t.Fatalf("失败原因应点名仅 root 可操作，实际 %v", row)
		}
	}
	for id, u := range rf.users {
		if u.Role == repo.RoleRoot && id != 1 {
			t.Fatalf("新建出了 root 账号：#%d %s", id, u.Username)
		}
	}
}

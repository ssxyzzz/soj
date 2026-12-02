package server

// 邀请码失败节流（v0.103 安全加固批）契约：「输入邀请码加入」与「班级页凭码加入」两个接口
// 共用按账号的 5 分钟滑窗，失败满 20 次后一律 429 且只落一条 invite_locked 审计；别的账号
// 不受牵连；加成后计数清零；窗口过期自动恢复。复用 handler_httptest_test.go 的 fakeRepo 装配。

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"soj/internal/repo"
)

// joinFake 补齐两个加入接口用到的 repo 方法（口径对照 repo/class.go：码不对回 ErrInviteCode）。
type joinFake struct {
	*fakeRepo
	byCode map[string]*repo.Class
	joined int
	logs   []repo.SecurityLog
}

func (f *joinFake) GetClassByInviteCode(_ context.Context, code string) (*repo.Class, error) {
	if c, ok := f.byCode[code]; ok {
		return c, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (f *joinFake) JoinClass(_ context.Context, classID int64, _ int64, _, code string) error {
	c, ok := f.classes[classID]
	if !ok {
		return mongo.ErrNoDocuments
	}
	if c.InviteCode != code {
		return repo.ErrInviteCode
	}
	f.joined++
	return nil
}

func (f *joinFake) AddSecurityLog(_ context.Context, e repo.SecurityLog) error {
	f.logs = append(f.logs, e)
	return nil
}

func joinSetup(t *testing.T, window time.Duration) (*gin.Engine, *joinFake, *Handlers, string) {
	t.Helper()
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	cl := &repo.Class{ID: 7, Name: "一班", InviteCode: "abcd"}
	f.classes[7] = cl
	jf := &joinFake{fakeRepo: f, byCode: map[string]*repo.Class{"abcd": cl}}
	h := newTestHandlers(f)
	h.repo = jf
	h.inviteFail = newRateLimiterWindow(window)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authed := r.Group("/api", AuthRequired(h))
	authed.POST("/classes/:id/join", h.JoinClass)
	authed.POST("/classes/join-by-code", h.JoinByCode)
	return r, jf, h, f.addUser(h, 100, "stu", repo.RoleDefault, 0)
}

func TestInviteCodeFailThrottle(t *testing.T) {
	r, jf, h, tok := joinSetup(t, 80*time.Millisecond) // 压缩窗口：顺便验「过期自动恢复」

	wrong := `{"code":"zzzz"}`
	// 前 20 次失败：两个接口交替，共用同一份计数，都是 400
	for i := 0; i < inviteFailLimit; i++ {
		path := "/api/classes/join-by-code"
		if i%2 == 1 {
			path = "/api/classes/7/join"
		}
		if code, body := doJSON(r, "POST", path, tok, wrong); code != http.StatusBadRequest {
			t.Fatalf("第 %d 次失败 = %d %v，期望 400", i+1, code, body)
		}
	}
	if len(jf.logs) != 0 {
		t.Fatalf("未触发节流不应落审计，实际 %d 条", len(jf.logs))
	}
	// 第 21 次起：两个接口都 429
	for _, path := range []string{"/api/classes/join-by-code", "/api/classes/7/join"} {
		code, body := doJSON(r, "POST", path, tok, wrong)
		if code != http.StatusTooManyRequests {
			t.Fatalf("触发后 %s = %d %v，期望 429", path, code, body)
		}
	}
	// 继续硬闯：审计只落一条（同账号每分钟去重）
	for i := 0; i < 5; i++ {
		_, _ = doJSON(r, "POST", "/api/classes/join-by-code", tok, wrong)
	}
	if len(jf.logs) != 1 || jf.logs[0].Type != repo.SecInviteLocked || jf.logs[0].UID != 100 {
		t.Fatalf("审计应恰好一条 invite_locked（uid=100），实际 %+v", jf.logs)
	}
	// 别的账号不受牵连
	otherTok := jf.addUser(h, 200, "other", repo.RoleDefault, 0)
	if code, _ := doJSON(r, "POST", "/api/classes/join-by-code", otherTok, wrong); code != http.StatusBadRequest {
		t.Fatalf("被节流期间别的账号失败 = %d，期望 400", code)
	}
	// 窗口过期后自动恢复
	time.Sleep(120 * time.Millisecond)
	if code, _ := doJSON(r, "POST", "/api/classes/join-by-code", tok, wrong); code != http.StatusBadRequest {
		t.Fatalf("窗口过期后应恢复 400，实际 %d", code)
	}
}

func TestInviteCodeFailResetOnSuccess(t *testing.T) {
	r, jf, _, tok := joinSetup(t, inviteFailWindow)
	wrong := `{"code":"zzzz"}`
	for i := 0; i < inviteFailLimit-1; i++ {
		if code, _ := doJSON(r, "POST", "/api/classes/join-by-code", tok, wrong); code != http.StatusBadRequest {
			t.Fatalf("第 %d 次失败 = %d，期望 400", i+1, code)
		}
	}
	// 加成了：计数清零
	if code, body := doJSON(r, "POST", "/api/classes/join-by-code", tok, `{"code":"abcd"}`); code != http.StatusOK || jf.joined != 1 {
		t.Fatalf("正确邀请码加入 = %d %v，期望 200", code, body)
	}
	// 清零后再手滑 19 次都还是 400（不清零的话第 2 次就会 429）
	for i := 0; i < inviteFailLimit-1; i++ {
		if code, _ := doJSON(r, "POST", "/api/classes/join-by-code", tok, wrong); code != http.StatusBadRequest {
			t.Fatalf("加成后第 %d 次失败 = %d，期望 400（计数应已清零）", i+1, code)
		}
	}
	// 第 20 次失败本身仍记一次（400），第 21 次起才是 429
	if code, _ := doJSON(r, "POST", "/api/classes/join-by-code", tok, wrong); code != http.StatusBadRequest {
		t.Fatalf("清零后第 20 次失败 = %d，期望 400", code)
	}
	if code, _ := doJSON(r, "POST", "/api/classes/join-by-code", tok, wrong); code != http.StatusTooManyRequests {
		t.Fatalf("清零后第 21 次失败 = %d，期望 429", code)
	}
}

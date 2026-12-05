package server

// 邀请码失败节流（v0.103 安全加固批，v0.103.1 改成入口前置）契约：「输入邀请码加入」与
// 「班级页凭码加入」两个接口共用按账号的 5 分钟滑窗，失败满 20 次后进入锁定期——此后的尝试
// 在查库之前就拒（429、不比对、不入班，正确的码也一样），只落一条 invite_locked 审计；别的
// 账号不受牵连；加成后计数清零；窗口过期自动恢复。复用 handler_httptest_test.go 的 fakeRepo 装配。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"soj/internal/repo"
)

// joinFake 补齐两个加入接口用到的 repo 方法（口径对照 repo/class.go：码不对回 ErrInviteCode）；
// lookups / joins 记查库比对次数——锁定期内的请求不该碰库。
type joinFake struct {
	*fakeRepo
	byCode  map[string]*repo.Class
	joined  int
	logs    []repo.SecurityLog
	lookups int
}

func (f *joinFake) GetClassByInviteCode(_ context.Context, code string) (*repo.Class, error) {
	f.lookups++
	if c, ok := f.byCode[code]; ok {
		return c, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (f *joinFake) JoinClass(_ context.Context, classID int64, _ int64, _, code string) error {
	f.lookups++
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

// joinDo 发一次加入请求，带响应头返回（要断言 Retry-After）。
func joinDo(r *gin.Engine, path, tok, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// engageLock 连错满 inviteFailLimit 次，让账号进入锁定期（此后错误的码 429）。
func engageLock(t *testing.T, r *gin.Engine, tok string) {
	t.Helper()
	for i := 0; i < inviteFailLimit; i++ {
		if code, body := doJSON(r, "POST", "/api/classes/join-by-code", tok, `{"code":"zzzz"}`); code != http.StatusBadRequest {
			t.Fatalf("第 %d 次失败 = %d %v，期望 400", i+1, code, body)
		}
	}
}

// retryAfter 取 Retry-After 响应头的秒数。
func retryAfter(t *testing.T, w *httptest.ResponseRecorder) int {
	t.Helper()
	ra, err := strconv.Atoi(w.Header().Get("Retry-After"))
	if err != nil {
		t.Fatalf("缺少 Retry-After：%q", w.Header().Get("Retry-After"))
	}
	return ra
}

func TestInviteCodeFailThrottle(t *testing.T) {
	r, jf, h, tok := joinSetup(t, 80*time.Millisecond) // 压缩窗口：顺便验「过期自动恢复」

	wrong := `{"code":"zzzz"}`
	// 前 20 次失败：两个接口交替，共用同一份计数，都是 400；每次都真的查库比对
	for i := 0; i < inviteFailLimit; i++ {
		path := "/api/classes/join-by-code"
		if i%2 == 1 {
			path = "/api/classes/7/join"
		}
		if code, body := doJSON(r, "POST", path, tok, wrong); code != http.StatusBadRequest {
			t.Fatalf("第 %d 次失败 = %d %v，期望 400", i+1, code, body)
		}
	}
	if jf.lookups != inviteFailLimit {
		t.Fatalf("未锁定时每次失败都应查库比对，实际 %d 次", jf.lookups)
	}
	if len(jf.logs) != 0 {
		t.Fatalf("未触发节流不应落审计，实际 %d 条", len(jf.logs))
	}
	// 第 21 次起：两个接口都 429，且不再碰库（入口前置拒，不比对）
	lookupsBefore := jf.lookups
	for _, path := range []string{"/api/classes/join-by-code", "/api/classes/7/join"} {
		w := joinDo(r, path, tok, wrong)
		if w.Code != http.StatusTooManyRequests {
			t.Fatalf("触发后 %s = %d %s，期望 429", path, w.Code, w.Body.String())
		}
		if ra := retryAfter(t, w); ra < 1 {
			t.Fatalf("Retry-After = %d，应为正数", ra)
		}
	}
	// 继续硬闯：审计只落一条（同账号每分钟去重），同样不碰库
	for i := 0; i < 5; i++ {
		_, _ = doJSON(r, "POST", "/api/classes/join-by-code", tok, wrong)
	}
	if jf.lookups != lookupsBefore {
		t.Fatalf("锁定期内的尝试不应查库，查了 %d 次", jf.lookups-lookupsBefore)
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

// 锁定期内正确的码也进不来——v0.103 的缺口：计数只在「码错误」分支里查，请求照样查库比对，
// 正确的码照样入班，猜码速率没被限制住。
func TestInviteLockBlocksCorrectCode(t *testing.T) {
	r, jf, _, tok := joinSetup(t, 400*time.Millisecond)
	right := `{"code":"abcd"}`
	engageLock(t, r, tok)
	lookupsBefore := jf.lookups
	for _, path := range []string{"/api/classes/join-by-code", "/api/classes/7/join"} {
		w := joinDo(r, path, tok, right)
		if w.Code != http.StatusTooManyRequests {
			t.Fatalf("锁定期内正确邀请码 %s = %d %s，期望 429", path, w.Code, w.Body.String())
		}
		ra := retryAfter(t, w)
		if ra < 1 || ra > 300 {
			t.Fatalf("Retry-After = %d，应在 1–300 之间", ra)
		}
		if !strings.Contains(w.Body.String(), "请 "+strconv.Itoa(ra)+" 秒后再试") {
			t.Fatalf("提示应写明剩余秒数（与 Retry-After 一致）：%s", w.Body.String())
		}
	}
	if jf.joined != 0 || jf.lookups != lookupsBefore {
		t.Fatalf("锁定期内不应入班也不应查库：joined=%d lookups=%d（此前 %d）", jf.joined, jf.lookups, lookupsBefore)
	}
	// 窗口过期后正确的码恢复可用
	time.Sleep(450 * time.Millisecond)
	if code, body := doJSON(r, "POST", "/api/classes/join-by-code", tok, right); code != http.StatusOK || jf.joined != 1 {
		t.Fatalf("窗口过期后正确邀请码 = %d %v，期望 200 且入班", code, body)
	}
}

// lockedFor 的口径：只读判定不记新记录；满了之后返回的等待时长按窗口内第 limit 次记录过期算。
func TestRateLimiterLockedFor(t *testing.T) {
	l := newRateLimiterWindow(time.Minute)
	t0 := time.Unix(1_700_000_000, 0)
	for i := 0; i < inviteFailLimit-1; i++ {
		if _, locked := l.lockedFor(7, inviteFailLimit, t0); locked {
			t.Fatalf("第 %d 次之前不应锁定", i+1)
		}
		if !l.allow(7, inviteFailLimit, t0) {
			t.Fatalf("第 %d 次 allow 应放行", i+1)
		}
	}
	// 只读判定不改变计数：反复查仍是「未锁」
	for i := 0; i < 3; i++ {
		if _, locked := l.lockedFor(7, inviteFailLimit, t0); locked {
			t.Fatal("未满 20 次不应锁定")
		}
	}
	if !l.allow(7, inviteFailLimit, t0.Add(20*time.Second)) { // 第 20 次，落在 20s 处
		t.Fatal("第 20 次 allow 应放行")
	}
	wait, locked := l.lockedFor(7, inviteFailLimit, t0.Add(30*time.Second))
	if !locked || wait != 50*time.Second {
		t.Fatalf("锁定判定 = %v 等待 %v，期望 true / 50s（第 20 次记录 20s + 60s 窗口 − 现在 30s）", locked, wait)
	}
	if _, locked := l.lockedFor(8, inviteFailLimit, t0.Add(30*time.Second)); locked {
		t.Fatal("别的账号不应被牵连")
	}
	// 第 20 次记录过期即解锁；被拒的尝试不记新记录，所以锁定时长不会被续上
	if _, locked := l.lockedFor(7, inviteFailLimit, t0.Add(80*time.Second)); locked {
		t.Fatal("第 20 次记录过期后应解锁")
	}
	l.reset(7)
	if _, locked := l.lockedFor(7, inviteFailLimit, t0); locked {
		t.Fatal("reset 后不应锁定")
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

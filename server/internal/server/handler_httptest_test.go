package server

// handler HTTP 测试开张（v0.32 分层收紧第三步）：借 RepoAPI 接口缝注入 fake repo，
// 无 Mongo 跑 httptest——先立模式不追全覆盖，四类核心场景各 1-2 例：
// ① 权限中间件链（AuthRequired / RequirePerm / RequireRoot）
// ② 题库列表三视角（游客/学生/特权的隐藏题与锁题排除契约）
// ③ 提交创建的锁题与限流
// ④ 讨论代码门槛（纯函数 + 集成：分数达标前后读时裁剪）。
// fakeRepo 内嵌 RepoAPI（nil）：未覆盖的方法被调用即 panic——测试立刻暴露真实依赖面。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"soj/internal/ai"
	"soj/internal/auth"
	"soj/internal/config"
	"soj/internal/push"
	"soj/internal/repo"
)

// ---- fake repo ----

type fakeRepo struct {
	RepoAPI // nil 兜底：未覆盖方法一调用即 panic

	users    map[int64]*repo.User
	roles    map[string]*repo.Role
	settings *repo.SystemSettings
	problems map[int64]*repo.Problem
	exams    []*repo.Contest // Exam = Contest 别名
	isMember bool
	jadeBal  map[int64]int64

	// 公开主页游戏三卡（v0.85）契约挂钩：捕获 starmap 隐藏口径参数、回放错题行
	lastStarIncludeHidden bool
	wbRows                []repo.RevengeRow

	// 今日挑战（v0.97.12）契约挂钩：捕获选题收到的 uid、空库/首过态可控
	lastDailyUID int64
	dailyNil     bool
	dailyDone    bool

	// 题目收藏（v0.86）契约挂钩：uid → pid → 已收藏
	favorites map[int64]map[int64]bool

	// 赛时隐藏修复（v0.87）契约挂钩：未发布比赛种子（loadAllLocks 锁题）、可控统计、
	// 提交档、回炉/改字段捕获
	unpubContests  []*repo.Contest
	stats          map[int64]repo.ProblemStat
	submissions    map[int64]*repo.Submission
	unpublishCalls []int64
	updatedRound   map[int64]repo.RoundPatch

	metaTreeNodes []repo.TagNode // 题库整理（v0.43）meta 任务：来源树种子（GetMetaTagTree/MatchMetaTags 用）
	tagTreeNodes  []repo.TagNode // 手动整理（v0.49）：知识树种子（ValidateTagRefs 用）

	// 班级编辑权限位（v0.96）契约挂钩：班级种子 + 成员角色表（(classID,uid)→role）+ 编辑捕获
	classes      map[int64]*repo.Class
	memberRoles  map[[2]int64]string
	classPatches map[int64]repo.ClassPatch
	// AI 作业/考试总结（v0.97）：作业种子 + 完成情况行回放（AssignmentProgress 用）
	assignments  map[int64]*repo.Assignment
	progressRows []*repo.ProgressRow
	// 整理历史（v0.92）：apply 留痕内存版（InsertTidyHistory/ListTidyHistory/GetTidyHistory）
	tidyHistory map[int64]*repo.TidyHistory
	tidyHistSeq int64
	lists       map[int64]*repo.ProblemList // 题单 AI 一键整理（v0.71）：题单种子（GetProblemList 用）
	aiCfg       *ai.Config                  // AI 供应商配置种子（GetAIConfig 用；无启用档 = 未配置）

	// 题库三视角：捕获 server 传给 repo 的过滤条件。
	lastFilter *repo.ProblemListFilter

	createSubmissions int
	bestScores        map[int64]int // pid → 该用户本题最高分（讨论门槛视角）
	discussTopic      *repo.DiscussTopic

	rounds    []*repo.Contest    // 比赛详情（roundmy_test 用）
	roundSubs []*repo.Submission // 场内「我的提交」回放（roundmy_test 用）

	// 兑换订单履约（shop_test）契约挂钩：订单种子 + 传给 repo 的终态捕获 + 通知计数
	shopOrders     map[int64]*repo.ShopOrder
	resolvedStatus map[int64]string
	notifications  int

	// 题解点赞（v0.104.4）契约挂钩：题解种子（id → 题解）与点赞明细内存版
	// （目标类型 → 目标 ID → uid）。明细的 toggle / 批量查两个 fake 分居
	// solutions_test.go 与本文件，未播种时恒为空、既有用例行为不变。
	solutions  map[int64]*repo.Solution
	likes      map[string]map[int64]map[int64]bool
	usersPanic bool // 置真后作者批量读 panic（并发取数的 panic 隔离测试用，v0.104.16）
}

func (f *fakeRepo) GetUserByID(_ context.Context, id int64) (*repo.User, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (f *fakeRepo) GetRole(_ context.Context, id string) (*repo.Role, error) {
	if r, ok := f.roles[id]; ok {
		return r, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (f *fakeRepo) PendingDepth(context.Context) (int64, error) { return 0, nil }

// 队列水位默认空（各用例按需覆写）
func (f *fakeRepo) PendingHighDepth(context.Context, int64) (int64, error) { return 0, nil }
func (f *fakeRepo) PendingHighDepthOfUser(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (f *fakeRepo) GetSystemSettings(context.Context) (*repo.SystemSettings, error) {
	return f.settings, nil
}

func (f *fakeRepo) HiddenProblemIDs(context.Context) ([]int64, error) {
	var ids []int64
	for _, p := range f.problems {
		if p.Hidden {
			ids = append(ids, p.ID)
		}
	}
	return ids, nil
}

func (f *fakeRepo) ListProblemsPage(_ context.Context, flt repo.ProblemListFilter, page, pageSize int) ([]*repo.Problem, int64, error) {
	cp := flt
	f.lastFilter = &cp
	excluded := map[int64]bool{}
	for _, id := range flt.ExcludeIDs {
		excluded[id] = true
	}
	var out []*repo.Problem
	for _, p := range f.problems {
		if excluded[p.ID] {
			continue
		}
		if flt.ExcludeHidden && p.Hidden {
			continue // v0.38：隐藏题由正向条件排除（与真库 hidden:{$ne:true} 同语义）
		}
		// v0.49：q = 题号精确（纯数字）∨ 标题子串，照真库并集口径的简化版
		if q := strings.TrimSpace(flt.Q); q != "" {
			hit := strings.Contains(p.Title, q)
			if n, err := strconv.ParseInt(q, 10, 64); err == nil && n == p.ID {
				hit = true
			}
			if !hit {
				continue
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID }) // 真库 _id 升序，分页切片前必须有序
	total := int64(len(out))
	if page > 0 && pageSize > 0 {
		lo := (page - 1) * pageSize
		if lo >= len(out) {
			out = nil
		} else {
			hi := lo + pageSize
			if hi > len(out) {
				hi = len(out)
			}
			out = out[lo:hi]
		}
	}
	return out, total, nil
}

func (f *fakeRepo) ListProblemStats(context.Context, []int64) (map[int64]repo.ProblemStat, error) {
	if f.stats != nil {
		return f.stats, nil
	}
	return map[int64]repo.ProblemStat{}, nil
}

func (f *fakeRepo) ListUnpublishedContests(context.Context) ([]*repo.Contest, error) {
	return f.unpubContests, nil
}

func (f *fakeRepo) ListUnpublishedExams(context.Context) ([]*repo.Contest, error) {
	return f.exams, nil
}

func (f *fakeRepo) IsMember(context.Context, int64, int64) (bool, error) {
	return f.isMember, nil
}

func (f *fakeRepo) GetProblem(_ context.Context, id int64) (*repo.Problem, error) {
	if p, ok := f.problems[id]; ok {
		return p, nil
	}
	return nil, mongo.ErrNoDocuments
}

// GetProblemMeta 瘦读：fake 全量同款（v0.38 提交/自测链路改走瘦读后测试需要）
func (f *fakeRepo) GetProblemMeta(ctx context.Context, id int64) (*repo.Problem, error) {
	return f.GetProblem(ctx, id)
}

func (f *fakeRepo) CreateSubmission(context.Context, int64, string, *repo.Problem, string, string, *repo.Contest, *repo.Contest, int64) (int64, error) {
	f.createSubmissions++
	return 999, nil
}

func (f *fakeRepo) UserBestStatuses(_ context.Context, uid int64, pids []int64) (map[int64]repo.UserBestStatus, error) {
	out := map[int64]repo.UserBestStatus{}
	for _, pid := range pids {
		out[pid] = repo.UserBestStatus{Score: f.bestScores[pid]}
	}
	_ = uid
	return out, nil
}

func (f *fakeRepo) GetDiscussTopic(_ context.Context, tid int64) (*repo.DiscussTopic, error) {
	if f.discussTopic != nil && f.discussTopic.ID == tid {
		return f.discussTopic, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (f *fakeRepo) ListDiscussReplyPage(context.Context, int64, int) ([]*repo.DiscussReply, int64, error) {
	return nil, 0, nil
}

func (f *fakeRepo) ListDiscussReplyChildren(context.Context, int64, []int64) ([]*repo.DiscussReply, error) {
	return nil, nil
}

func (f *fakeRepo) LikedDiscussTargets(_ context.Context, uid int64, targetType string, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	for _, id := range ids {
		if f.likes[targetType][id][uid] {
			out[id] = true
		}
	}
	return out, nil
}

func (f *fakeRepo) GetUsersByIDs(_ context.Context, ids []int64) (map[int64]*repo.User, error) {
	if f.usersPanic {
		panic("authors lookup exploded")
	}
	out := map[int64]*repo.User{}
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

// ---- fake 玉账本（内存版，调玉端点测试用）----

func (f *fakeRepo) UserBlessUntil(context.Context, int64) (time.Time, error) {
	return time.Time{}, nil // fake：无祝福
}

func (f *fakeRepo) EnsureLevelBlessing(context.Context, int64, int) error { return nil }

func (f *fakeRepo) JadeBalance(_ context.Context, uid int64) (int64, error) {
	return f.jadeBal[uid], nil
}

func (f *fakeRepo) JadeCredit(_ context.Context, uid, delta int64, _, _ string, _ int64) error {
	f.jadeBal[uid] += delta
	return nil
}

func (f *fakeRepo) JadeSpend(_ context.Context, uid, amount int64, _, _ string, _ int64) error {
	if f.jadeBal[uid] < amount {
		return repo.ErrInsufficientJade
	}
	f.jadeBal[uid] -= amount
	return nil
}

func (f *fakeRepo) JadeLedgerPage(context.Context, int64, int, int) ([]*repo.JadeLedgerEntry, int64, error) {
	return nil, 0, nil
}

// ---- fake 兑换订单（内存版，履约端点测试用；语义对齐真库 ResolveShopOrder）----

func (f *fakeRepo) ResolveShopOrder(_ context.Context, orderID int64, status string) error {
	o, ok := f.shopOrders[orderID]
	if !ok || o.Status != repo.ShopOrderPending {
		return mongo.ErrNoDocuments
	}
	o.Status = status
	o.DoneAt = time.Now()
	f.resolvedStatus[orderID] = status
	if status == repo.ShopOrderRejected { // 拒绝全额退玉（真库同款语义）
		return f.JadeCredit(context.Background(), o.UID, o.Price, repo.JadeKindShopRefund, "退玉", o.ID)
	}
	return nil
}

func (f *fakeRepo) GetShopOrder(_ context.Context, id int64) (*repo.ShopOrder, error) {
	if o, ok := f.shopOrders[id]; ok {
		return o, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (f *fakeRepo) UpsertNotification(context.Context, int64, repo.NotifyInput, int) error {
	f.notifications++
	return nil
}

// ---- 测试装配 ----

const testJWTSecret = "httptest-secret-0123456789abcdef"

func newTestHandlers(f *fakeRepo) *Handlers {
	return &Handlers{
		cfg:           &config.Config{Addr: ":0", JWTSecret: testJWTSecret},
		repo:          f,
		hub:           push.Init(), // SSE 扇出（v0.98）：全局 std 一并就位，广播无订阅者时零负担
		limiter:       newRateLimiter(),
		runLimit:      newRateLimiter(),
		renderLimit:   newRateLimiter(),
		inviteFail:    newRateLimiterWindow(inviteFailWindow),
		inviteAudit:   newRateLimiter(),
		idents:        newIdentCache(),
		ipLimitGlobal: newIPLimiter(ipRateGlobalPerMin, time.Minute),
		ipLimitAuth:   newIPLimiter(ipRateAuthPerMin, time.Minute),
		leaderCache:   map[string]leaderEntry{},
		rank:          newRankCache(nil),
		boards:        newBoardsCache(nil),
	}
}

// testEngine 手工挂被测路由（链与路径对齐 Run 的注册；不追全覆盖，先立模式）。
func testEngine(h *Handlers) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api")
	api.GET("/problems", AuthOptional(h), h.ListProblems)
	api.POST("/submissions", AuthRequired(h), h.CreateSubmission)
	api.GET("/discuss/:tid", AuthRequired(h), h.GetDiscussTopic)
	authed := api.Group("", AuthRequired(h))
	authed.GET("/admin/judge/stats", RequireRoot(), h.AdminJudgeStats)
	authed.GET("/admin/users/:id/jade", RequireRoot(), h.AdminUserJade)
	authed.POST("/admin/users/:id/jade-adjust", RequireRoot(), h.AdminJadeAdjust)
	// 兑换订单履约（shop_test）：与生产同口径挂 RequireRoot
	authed.POST("/admin/shop/orders/:id/resolve", RequireRoot(), h.AdminResolveShopOrder)
	// 数据 zip 暂存上传（stage_test）：与生产同口径挂 RequirePermAny
	authed.POST("/problems/testdata/stage", RequirePermAny(repo.PermProblemCreate, repo.PermProblemEditAll, repo.PermProblemEditOwn), h.StageTestdata)
	authed.GET("/me/jade", h.MyJade)
	// 公开主页游戏三卡（v0.85）：与生产同口径挂 AuthRequired
	authed.GET("/users/:id/achievements", h.UserAchievements)
	authed.GET("/users/:id/starmap", h.UserStarMap)
	authed.GET("/users/:id/wrongbook", h.UserWrongbook)
	// 今日挑战（v0.97.12 登录专属判定在 handler 内）：与生产同口径挂 AuthOptional
	api.GET("/daily", AuthOptional(h), h.GetDaily)
	return r
}

func (f *fakeRepo) addUser(h *Handlers, id int64, uname, role string, pwdVer int) string {
	f.users[id] = &repo.User{ID: id, Username: uname, Role: role, PwdVer: pwdVer}
	tok, err := auth.GenerateToken(id, uname, pwdVer, testJWTSecret)
	if err != nil {
		panic(err)
	}
	return tok
}

func doJSON(r *gin.Engine, method, path, token string, body string) (int, map[string]any) {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func baseFake() *fakeRepo {
	return &fakeRepo{
		users:          map[int64]*repo.User{},
		roles:          map[string]*repo.Role{},
		problems:       map[int64]*repo.Problem{},
		lists:          map[int64]*repo.ProblemList{},
		settings:       &repo.SystemSettings{RateLimitPerMinute: 100},
		aiCfg:          &ai.Config{},
		bestScores:     map[int64]int{},
		jadeBal:        map[int64]int64{},
		tidyHistory:    map[int64]*repo.TidyHistory{},
		classes:        map[int64]*repo.Class{},
		memberRoles:    map[[2]int64]string{},
		classPatches:   map[int64]repo.ClassPatch{},
		assignments:    map[int64]*repo.Assignment{},
		shopOrders:     map[int64]*repo.ShopOrder{},
		resolvedStatus: map[int64]string{},
	}
}

// ---- ① 权限中间件链 ----

func TestMiddlewareChain(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	r := testEngine(h)

	rootTok := f.addUser(h, 1, "root", repo.RoleRoot, 0)
	stuTok := f.addUser(h, 100, "stu", repo.RoleDefault, 0)
	staleTok := f.addUser(h, 101, "stale", repo.RoleDefault, 7)
	f.users[101].PwdVer = 8 // 签发后改密：旧 token 必须全端下线

	if code, body := doJSON(r, "GET", "/api/admin/judge/stats", "", ""); code != http.StatusUnauthorized || body["message"] != "未登录或登录已过期" {
		t.Fatalf("无 token = %d %v，期望 401 未登录", code, body)
	}
	if code, body := doJSON(r, "GET", "/api/admin/judge/stats", staleTok, ""); code != http.StatusUnauthorized || body["message"] != "密码已变更，请重新登录" {
		t.Fatalf("改密旧 token = %d %v，期望 401 密码已变更", code, body)
	}
	if code, body := doJSON(r, "GET", "/api/admin/judge/stats", stuTok, ""); code != http.StatusForbidden {
		t.Fatalf("学生打 root 端点 = %d %v，期望 403", code, body)
	}
	if code, body := doJSON(r, "GET", "/api/admin/judge/stats", rootTok, ""); code != http.StatusOK || body["code"] != float64(0) {
		t.Fatalf("root 打统计端点 = %d %v，期望 200 code=0", code, body)
	}
	if code, _ := doJSON(r, "GET", "/api/discuss/1", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("无 token 讨论详情 = %d，期望 401", code)
	}
}

// ---- ② 题库列表三视角 ----

func TestListProblemsThreeViews(t *testing.T) {
	mk := func(id int64, title string, hidden bool) *repo.Problem {
		return &repo.Problem{ID: id, Title: title, Hidden: hidden, Difficulty: 3,
			Cases: []repo.CaseMeta{{InName: "1.in"}}}
	}
	now := time.Now()
	newView := func(role string) (*fakeRepo, *gin.Engine, string) {
		f := baseFake()
		f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
		f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
		f.roles[repo.RoleAdmin] = &repo.Role{ID: repo.RoleAdmin, Perms: []string{repo.PermProblemViewAll}}
		f.problems[1001] = mk(1001, "可见题", false)
		f.problems[1002] = mk(1002, "隐藏题", true)
		f.problems[1003] = mk(1003, "考试隐藏期题", false)
		// 班级考试（ClassID=9，成员锁定）：1003 处于未发布赛事 → 非特权视角排除
		f.exams = []*repo.Contest{{
			ID: 50, ClassID: 9, Title: "期中", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour),
			Published: false, Problems: []repo.ContestProblem{{PID: 1003}},
		}}
		f.isMember = true
		h := newTestHandlers(f)
		var tok string
		switch role {
		case "guest":
		case "student":
			tok = f.addUser(h, 100, "stu", repo.RoleDefault, 0)
		case "admin":
			tok = f.addUser(h, 1, "adm", repo.RoleAdmin, 0)
		default:
			t.Fatalf("未知视角 %q", role)
		}
		return f, testEngine(h), tok
	}

	// 游客：非本班成员，班级考试题对其无锁——只排除隐藏题；学生（本班成员）：隐藏题与赛题都排除
	for _, tc := range []struct {
		role      string
		seeExamPb bool
		exclExam  bool
	}{
		{"guest", true, false},
		{"student", false, true},
	} {
		f, r, tok := newView(tc.role)
		code, body := doJSON(r, "GET", "/api/problems", tok, "")
		if code != http.StatusOK {
			t.Fatalf("%s 视角 = %d，期望 200", tc.role, code)
		}
		got := map[int64]bool{}
		for _, it := range body["data"].(map[string]any)["list"].([]any) {
			got[int64(it.(map[string]any)["id"].(float64))] = true
		}
		if got[1002] || !got[1001] || got[1003] != tc.seeExamPb {
			t.Fatalf("%s 视角可见集 = %v（期望 1003 可见=%v）", tc.role, got, tc.seeExamPb)
		}
		// v0.38 契约：隐藏题由 ExcludeHidden 正向排除（走 hidden 索引），
		// ExcludeIDs 只装非运行期锁题；特权视角两者全空
		excl := map[int64]bool{}
		for _, id := range f.lastFilter.ExcludeIDs {
			excl[id] = true
		}
		if !f.lastFilter.ExcludeHidden {
			t.Fatalf("%s 视角过滤契约：期望 ExcludeHidden=true", tc.role)
		}
		if excl[1002] {
			t.Fatalf("%s 视角过滤契约：隐藏题不应再进 ExcludeIDs（%v）", tc.role, excl)
		}
		if excl[1003] != tc.exclExam {
			t.Fatalf("%s 视角过滤契约 = %v（期望 1003 排除=%v）", tc.role, excl, tc.exclExam)
		}
	}

	// 特权（problem.view.all）：零排除，全量可见
	f, r, tok := newView("admin")
	code, _ := doJSON(r, "GET", "/api/problems", tok, "")
	if code != http.StatusOK {
		t.Fatalf("特权视角 = %d，期望 200", code)
	}
	if len(f.lastFilter.ExcludeIDs) != 0 {
		t.Fatalf("特权视角过滤契约 ExcludeIDs = %v，期望空", f.lastFilter.ExcludeIDs)
	}
}

// ---- ③ 提交创建：锁题 + 限流 ----

func TestCreateSubmissionLockAndRate(t *testing.T) {
	now := time.Now()
	mk := func(id int64, hidden bool) *repo.Problem {
		return &repo.Problem{ID: id, Title: "T", Hidden: hidden, Difficulty: 3,
			TimeLimitMS: 1000, MemoryLimitKB: 65536, Cases: []repo.CaseMeta{{InName: "1.in"}}}
	}
	post := func(r *gin.Engine, tok string, pid int64) (int, map[string]any) {
		return doJSON(r, "POST", "/api/submissions", tok,
			`{"problem_id":`+jsonInt(pid)+`,"language":"cpp","code":"int main(){return 0;}"}`)
	}

	// 赛中班级考试（本班成员）：提交被锁，指引进比赛页
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f.problems[2001] = mk(2001, false)
	f.exams = []*repo.Contest{{
		ID: 60, ClassID: 9, Title: "月考", Start: now.Add(-time.Hour), End: now.Add(time.Hour),
		Published: false, Problems: []repo.ContestProblem{{PID: 2001}},
	}}
	f.isMember = true
	h := newTestHandlers(f)
	r := testEngine(h)
	tok := f.addUser(h, 100, "stu", repo.RoleDefault, 0)
	if code, body := post(r, tok, 2001); code != http.StatusBadRequest || !strings.Contains(body["message"].(string), "请从考试页面提交") {
		t.Fatalf("赛中提交 = %d %v，期望 400 锁题指引", code, body)
	}

	// 隐藏题对非特权视角：不可见也不可提交（404 不泄漏存在性）
	f2 := baseFake()
	f2.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f2.problems[2002] = mk(2002, true)
	h2 := newTestHandlers(f2)
	r2 := testEngine(h2)
	tok2 := f2.addUser(h2, 101, "stu2", repo.RoleDefault, 0)
	if code, _ := post(r2, tok2, 2002); code != http.StatusNotFound {
		t.Fatalf("隐藏题提交 = %d，期望 404", code)
	}

	// 全局限流：每分钟 1 次——第二发 429
	f3 := baseFake()
	f3.settings.RateLimitPerMinute = 1
	f3.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f3.problems[2003] = mk(2003, false)
	h3 := newTestHandlers(f3)
	r3 := testEngine(h3)
	tok3 := f3.addUser(h3, 102, "stu3", repo.RoleDefault, 0)
	if code, _ := post(r3, tok3, 2003); code != http.StatusOK || f3.createSubmissions != 1 {
		t.Fatalf("首发 = %d（落库 %d），期望 200 落库 1 次", code, f3.createSubmissions)
	}
	if code, body := post(r3, tok3, 2003); code != http.StatusTooManyRequests || !strings.Contains(body["message"].(string), "提交过于频繁") {
		t.Fatalf("限流 = %d %v，期望 429", code, body)
	}
	if f3.createSubmissions != 1 {
		t.Fatalf("限流后仍落库（%d 次）", f3.createSubmissions)
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// ---- ④ 讨论区渲染收口（v0.53：代码门槛退役，content 直发 + content_html 缓存） ----

func TestDiscussTopicServesHtmlNoGate(t *testing.T) {
	// 门槛功能已退役：题内讨论帖代码块对所有人可见，正文 md 原样直发并附写入时渲染的
	// content_html；响应不再携带 gate/code_threshold/can_view_code 字段。
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f.problems[3001] = &repo.Problem{ID: 3001, Title: "P", Difficulty: 3}
	f.discussTopic = &repo.DiscussTopic{
		ID: 7, Scope: repo.DiscussScopeProblem, ScopeID: 3001, UID: 200, Title: "求助",
		Content:     "我的做法\n```cpp\nsecret_code();\n```",
		ContentHtml: "<p>我的做法</p><pre><code>secret_code();</code></pre>",
	}
	h := newTestHandlers(f)
	r := testEngine(h)
	tok := f.addUser(h, 100, "stu", repo.RoleDefault, 0)

	_, body := doJSON(r, "GET", "/api/discuss/7", tok, "")
	data := body["data"].(map[string]any)
	topic := data["topic"].(map[string]any)
	if content := topic["content"].(string); !strings.Contains(content, "secret_code") {
		t.Fatalf("门槛退役后代码应原样可见：%q", content)
	}
	if html := topic["content_html"].(string); !strings.Contains(html, "secret_code") {
		t.Fatalf("content_html 应随写入时渲染缓存下发：%q", html)
	}
	if _, has := data["gate"]; has {
		t.Fatal("gate 字段应随门槛退役移除")
	}
}

// ---- ⑤ 玉端点（v0.33-①）----

func TestJadeEndpoints(t *testing.T) {
	f := baseFake()
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	r := testEngine(h)
	rootTok := f.addUser(h, 1, "root", repo.RoleRoot, 0)
	stuTok := f.addUser(h, 100, "stu", repo.RoleDefault, 0)
	f.jadeBal[100] = 12

	// 本人余额
	if code, body := doJSON(r, "GET", "/api/me/jade", stuTok, ""); code != 200 || body["data"].(map[string]any)["balance"] != float64(12) {
		t.Fatalf("本人余额 = %d %v", code, body)
	}
	// root 加玉 → 学生余额 22
	if code, _ := doJSON(r, "POST", "/api/admin/users/100/jade-adjust", rootTok, `{"delta":10,"reason":"测试奖励"}`); code != 200 {
		t.Fatalf("root 加玉失败 = %d", code)
	}
	if f.jadeBal[100] != 22 {
		t.Fatalf("加玉后 = %d，期望 22", f.jadeBal[100])
	}
	// 超额扣减拒绝且不透支
	if code, body := doJSON(r, "POST", "/api/admin/users/100/jade-adjust", rootTok, `{"delta":-99,"reason":"清零"}`); code != http.StatusBadRequest || !strings.Contains(body["message"].(string), "余额不足") {
		t.Fatalf("超额扣减 = %d %v，期望 400 余额不足", code, body)
	}
	if f.jadeBal[100] != 22 {
		t.Fatalf("拒付后 = %d，期望仍 22", f.jadeBal[100])
	}
	// 学生打不了调玉端点（root 专属）
	if code, _ := doJSON(r, "POST", "/api/admin/users/100/jade-adjust", stuTok, `{"delta":10,"reason":"自学成才"}`); code != http.StatusForbidden {
		t.Fatalf("学生调玉 = %d，期望 403", code)
	}
}

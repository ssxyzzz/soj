package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/config"
	"soj/internal/judge"
	"soj/internal/push"
	"soj/internal/repo"
	"soj/internal/sandbox"
	"soj/internal/testdata"
	"soj/internal/voice"
)

// Version 构建版本（v0.28 发版可追溯）：web-building.sh 与镜像构建经 ldflags 注入
// `git describe --always --dirty`，本地 go run 时为 dev；/api/health 回显供线上核对。
var Version = "dev"

// leaderEntry 比赛榜单缓存条目（TTL/容量治理见 round.go 的 leaderCachePut）。
type leaderEntry struct {
	at      time.Time
	rows    any
	loading bool // SWR 单飞旗（v0.66 批④）：过期后仅一个后台刷新在跑
}

type Handlers struct {
	voice      *voice.Service
	voiceLimit *rateLimiter
	voiceIP    *ipLimiter
	cfg        *config.Config
	repo       RepoAPI // 依赖缝（v0.32）：生产恒 *repo.Repo（seam.go 断言），httptest 注 fake
	sandbox    *sandbox.Client

	storeOnce sync.Once
	store     testdata.Provider // 各请求共用，由 provider 负责初始化

	waker    *judge.Waker  // 提交即时唤醒（v0.7.1）：判题同进程时空闲 worker 近零延迟领取
	judger   *judge.Judger // 自测直跑（v0.23）：复用判题器的编译串行闸与沙箱客户端
	hub      *push.Hub     // SSE 事件扇出（v0.98）：/api/events 订阅 + change stream 消费
	rank     *rankCache
	limiter  *rateLimiter
	runLimit *rateLimiter // 自测每 人限流（v0.23，独立于提交限流窗口）
	// 预览渲染限流（v0.52 编辑器内芯换血）：/api/render 独立滑窗——与提交限速
	// 分账，预览调用不消耗提交预算；上限固定 renderPerMinute（见 render.go）
	renderLimit *rateLimiter
	// 邀请码失败节流（v0.103 安全加固批）：按账号 5 分钟滑窗，失败满 20 次即拒；inviteAudit 是
	// 拒绝时的审计去重（同账号每分钟最多落一条 invite_locked，防刷库）。两个加入接口共用
	inviteFail  *rateLimiter
	inviteAudit *rateLimiter
	// 判题队列水位的并发占位（v0.103.1）：零值可用，口径见 submission.go 的 queueGate
	queue  queueGate
	boards *boardsCache // 题内三榜缓存（v0.23，TTL 30s）
	idents *identCache
	// IP 限流（v0.14）：global 全 /api、auth 登录注册等，独立滑动窗口；内存态，单进程
	ipLimitGlobal *ipLimiter
	ipLimitAuth   *ipLimiter

	// 榜单进程缓存（v0.27 治理）：条目为全场「人 × 题」的 MB 级树，键随历史场次只增——
	// TTL 30s 统一新鲜度（发布前后同口径，发布冻结曾致 rejudge 后榜单不刷新）+ 容量上限
	leaderMu    sync.Mutex
	leaderCache map[string]leaderEntry

	// 锁题底表进程缓存（v0.29）：未发布赛 + 考的全量拉取原本每请求跑两次（题库列表/
	// 详情/提交/挑战/自测/作业全走此链）；TTL 30s + 场次增改删即时失效（invalidateLocks），
	// PublishDueRounds 的到期发布靠 TTL 自然过期（循环周期同为 30s，锁语义最多滞后一个窗口）
	lockSrcMu       sync.Mutex
	lockSrcAt       time.Time
	lockSrcContests []*repo.Contest
	lockSrcExams    []*repo.Exam

	// 批量导入（v0.15）：全站单任务（同一时刻仅一个导入任务）；job 在锁下创建/替换
	batchMu sync.Mutex
	batch   *batchImportJob

	// 备份（v0.26 任务化）：与导入同款单任务骨架，后台打包不再占住 HTTP 请求
	backupMu   sync.Mutex
	backupTask *backupJob

	// 题库一键整理（v0.43）：root 手动触发，与导入/备份同款单任务骨架——
	// AI/规则只产建议，apply 确认后才写库
	tidyMu   sync.Mutex
	tidyTask *tidyJob

	// 题单 AI 一键整理（v0.71）：创建者手动触发，与题库整理同款单任务骨架——
	// 任务只产建议（按叶分组），预览勾选后由前端写编辑草稿（整体 PATCH 保存）
	organizeMu   sync.Mutex
	organizeTask *listOrganizeJob

	// 代码查重（v0.104.12）：教师手动触发，与导入 / 备份 / 整理同款单任务骨架——
	// 全站单槽进行中 409；结果只存进程内存（simCache：最近若干个范围、限时过期），不落库
	simMu    sync.Mutex
	simTask  *simJob
	simCache map[string]*simJob
}

// wakeJudge 提交/重测入队后唤醒判题 worker（多进程部署收不到，靠 1s 轮询兜底）。
func (h *Handlers) wakeJudge() {
	if h.waker != nil {
		h.waker.Notify()
	}
}

// 统一响应格式: 成功 {"code":0,"data":...}，失败 {"code":1,"message":"..."}
func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": data})
}

func fail(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"code": 1, "message": message})
}

// failData 失败响应附加结构化数据（{"code":1,"message":"...","data":...}），
// 供前端在 toast 之外展示明细——首个使用方是标签树保存被拒时的引用题目清单；
// api 拦截器会把 data 挂到 rejected Error 上（error.data）。
func failData(c *gin.Context, status int, message string, data any) {
	c.JSON(status, gin.H{"code": 1, "message": message, "data": data})
}

// respondRepoErr repo 读错误的统一双连响应（v0.29 收敛，原 7 行样板 ×84 处）：
// NotFound → 404 notFoundMsg，其他错误 → 500 serverMsg；已写响应返回 true（调用方
// 即刻 return），err == nil 返回 false 继续正常流。
func respondRepoErr(c *gin.Context, err error, notFoundMsg, serverMsg string) bool {
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, notFoundMsg)
		return true
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, serverMsg)
		return true
	}
	return false
}

// requireUID 已登录返回 uid；未登录写好 401 并返回 false（AuthOptional 路由的真实
// 校验；AuthRequired 组下的防御性双保险同形）。需要 uname/role 的调用方仍走 currentUser。
func requireUID(c *gin.Context) (int64, bool) {
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return 0, false
	}
	return uid, true
}

// Health 返回数据库与沙箱的连通状态；任一不通时返回 503（v0.27：原恒 200，compose
// healthcheck 与外部监控只能靠解析正文判活）。响应体形状不变（脚本按 "db":true 抓取）。
func (h *Handlers) Health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	dbOK := h.repo.Ping(ctx) == nil
	sbOK := h.sandbox.Available(ctx)
	body := gin.H{"code": 0, "data": gin.H{"db": dbOK, "sandbox": sbOK, "version": Version}}
	if dbOK && sbOK {
		c.JSON(http.StatusOK, body)
		return
	}
	c.JSON(http.StatusServiceUnavailable, body)
}

// Package server 组装 SOJ 服务：同一进程提供前端页面与 HTTP API
// （判题线程池由 main 启动，与 HTTP 服务共享 repo/沙箱客户端）。
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/config"
	"soj/internal/judge"
	"soj/internal/push"
	"soj/internal/repo"
	"soj/internal/sandbox"
	"soj/internal/voice"
)

// fatalWeb 结构化版 log.Fatal：Error 级落一条（component=web）后退出。
func fatalWeb(msg string, args ...any) {
	slog.Error(msg, append([]any{"component", "web"}, args...)...)
	os.Exit(1)
}

// Deps 服务运行依赖。
type Deps struct {
 AzureSpeech voice.AzureSpeech // 可选的服务端适配器，未配置时关闭。
	Cfg     *config.Config
	Repo    *repo.Repo
	Sandbox *sandbox.Client
	Waker   *judge.Waker  // 提交入队即时唤醒判题 worker（判题同进程时非空）
	Judge   *judge.Judger // 自测直跑（v0.23）：Web 进程内复用判题器（--judge-only 形态为 nil）
}

// resolveJWTSecret JWT 密钥解析（v0.14 安全强制项；2026-10-26 升级为自动生成）：
// 显式设置 > 密钥卷持久化文件（<KeysDir>/jwt_secret）> 自动生成随机密钥并落盘（0600）。
// 随机生成守住「不带着已知密钥上线」的底线（替代原「缺失拒绝启动」，新人零配置可用），
// 落盘守住跨重启登录态稳定；只有密钥卷不可读写才拒绝启动。
func resolveJWTSecret(cfg *config.Config) string {
	if s := cfg.JWTSecret; s != "" {
		if s == "soj-dev-secret-change-me" || s == "soj-dev-secret" {
			slog.Warn("SOJ_JWT_SECRET 为开发默认值，生产环境务必更换为随机长字符串", "component", "web")
		}
		return s
	}
	path := filepath.Join(cfg.KeysDir, "jwt_secret")
	if b, err := os.ReadFile(path); err == nil {
		s := strings.TrimSpace(string(b))
		if len(s) < 32 {
			fatalWeb("密钥卷文件内容不足 32 字符（疑似损坏），请删除该文件后重启以自动重新生成", "path", path)
		}
		slog.Info("未设置 SOJ_JWT_SECRET，已从密钥卷载入", "component", "web", "path", path)
		return s
	} else if !os.IsNotExist(err) {
		fatalWeb("密钥卷文件不可读，请检查 SOJ_KEYS_DIR 挂载权限，或显式设置 SOJ_JWT_SECRET", "path", path, "error", err)
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		fatalWeb("生成随机 JWT 密钥失败", "error", err)
	}
	s := hex.EncodeToString(b)
	if err := os.MkdirAll(cfg.KeysDir, 0o700); err != nil {
		fatalWeb("密钥卷目录不可写，无法持久化自动生成的 JWT 密钥；请修复挂载权限，或显式设置 SOJ_JWT_SECRET", "path", cfg.KeysDir, "error", err)
	}
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		fatalWeb("密钥卷文件不可写，无法持久化自动生成的 JWT 密钥；请修复挂载权限，或显式设置 SOJ_JWT_SECRET", "path", path, "error", err)
	}
	slog.Info("未设置 SOJ_JWT_SECRET，已自动生成随机密钥并持久化（多实例部署请显式设置该环境变量）", "component", "web", "path", path)
	return s
}

// Run 启动 HTTP 服务（阻塞直至 ctx 取消或监听失败）。
func Run(ctx context.Context, deps *Deps) {
	cfg := deps.Cfg
	// JWT 密钥：显式设置 > 密钥卷 > 自动生成（公网伪造 token 防线不变，见 resolveJWTSecret）
	cfg.JWTSecret = resolveJWTSecret(cfg)
	// 下载直链签名密钥（v0.64）：与 JWT 用途隔离的独立一把，同密钥卷机制
	cfg.DownloadSecret = resolveDownloadSecret(cfg)
	// 邮件通道（v0.16）：smtp 通道开着但配置不全拒绝启动（验证码发不出去等于把
	// 注册/找回功能打成半残，早失败好过线上排查）
	if s, err := deps.Repo.GetSystemSettings(ctx); err == nil {
		if s.MailChannelVal() == repo.MailChannelSMTP && !s.SMTP.Ready() {
			fatalWeb("邮件通道为 smtp 但配置不完整（主机/端口/发件人），请在后台补全或先切回 log 通道")
		}
	} else {
		slog.Warn("启动时读取系统设置失败，跳过邮件通道校验", "component", "web", "error", err)
	}
	if os.Getenv("SOJ_DEBUG") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	voices, err := voice.New(ctx, cfg.VoiceDir, cfg.VoiceCacheDir, deps.AzureSpeech)
	if err != nil {
		slog.Warn("分步配音未启用，检查语音资源与缓存目录", "component", "voice", "error", err)
	}
	h := &Handlers{
		voice:         voices,
		voiceLimit:    newRateLimiter(),
		voiceIP:       newIPLimiter(6000, time.Minute),
		cfg:           cfg,
		repo:          deps.Repo,
		sandbox:       deps.Sandbox,
		waker:         deps.Waker,
		judger:        deps.Judge,
		hub:           push.Init(), // SSE 扇出（v0.98）：web 进程持有；repo 层钩子走包级全局
		rank:          newRankCache(deps.Repo),
		limiter:       newRateLimiter(),
		runLimit:      newRateLimiter(),
		renderLimit:   newRateLimiter(),
		inviteFail:    newRateLimiterWindow(inviteFailWindow),
		inviteAudit:   newRateLimiter(),
		boards:        newBoardsCache(deps.Repo),
		idents:        newIdentCache(),
		ipLimitGlobal: newIPLimiter(ipRateGlobalPerMin, time.Minute),
		ipLimitAuth:   newIPLimiter(ipRateAuthPerMin, time.Minute),
		leaderCache:   map[string]leaderEntry{},
	}
	r := gin.New()
	// 可信代理（v0.13）：ClientIP() 只从可信直连方解析 X-Forwarded-For，
	// 防 XFF 伪造；反代拓扑下配置后可还原学生真实 IP（v0.14 限流依赖）
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		fatalWeb("可信代理配置无效（SOJ_TRUSTED_PROXIES）", "error", err)
	}
	// slowLog 最外层（v0.66 批①）：请求总耗时 >1s 打 Warn 带路由模板，日志点名慢接口
	r.Use(slowLog(), gin.Logger(), gin.Recovery(), CORS(), Gzip())

	// 题面图片公开读取（v0.5.1）：非 /api 前缀，随机文件名 + immutable 缓存
	r.GET("/uploads/:file", h.ServeUpload)
	// 题面资产公开读取（v0.31）：同 uploads 先例挂根路径——题面里引用的
	// `/problems/:id/assets/<名>` 即此形（挂 /api 下会与该 URL 形不一致、落 SPA 回退）
	r.GET("/problems/:id/assets/:file", AuthOptional(h), h.ServeProblemAsset)

	api := r.Group("/api")
	api.Use(apiTimeout())          // 默认 30s deadline（v0.66 批②隔离）：长路由白名单见 apitimeout.go
	api.Use(h.rateLimit("global")) // IP 限流（v0.14）：私网来源跳过，公网直连生效
	{
		api.GET("/health", h.Health)

		// 认证类接口（v0.14）叠加更严的 IP 限流（登录/注册是爆破主面）
		authLimit := h.rateLimit("auth")
		api.POST("/auth/register", authLimit, h.Register)
		// 站点公开信息（v0.13 收编原 /auth/register-open）：注册开关 + ICP 备案号，
		// 登录页页签显隐与页脚悬挂共用；v0.16 并入注册验证方式与找回开关
		api.GET("/site", h.GetSiteInfo)
		// 站点公开统计（v0.19 首页对齐 v3 预览）：题目/用户/今日提交计数 + 平均判题时长
		// + 今日一题（按日随机；2026-10-25 登录用户按账号等级推荐难度）；handler 内 60s 内存缓存
		api.GET("/site/stats", AuthOptional(h), h.GetSiteStats)
		api.POST("/auth/login", authLimit, h.Login)
		// 本人修改密码（v0.14）：旧密码 + 新密码（前端二次确认），成功后全端下线
		api.POST("/auth/password", AuthRequired(h), h.ChangePassword)
		// 邮箱验证码与自助找回（v0.16）：发码公开（注册/找回），bind 分支要登录态——
		// 挂 AuthOptional 由 handler 按用途校验；发码/重置同属爆破面，纳入认证类 IP 限流
		api.POST("/auth/email/code", authLimit, AuthOptional(h), h.EmailCode)
		api.POST("/auth/password/reset", authLimit, h.PasswordReset)
		api.POST("/auth/email/bind", AuthRequired(h), h.EmailBind)
			api.GET("/me", AuthRequired(h), h.Me)
			api.GET("/me/jade", AuthRequired(h), h.MyJade)
			api.GET("/me/jade/ledger", AuthRequired(h), h.MyJadeLedger)
			api.POST("/problems/:id/solution-unlock", AuthRequired(h), h.UnlockSolution)
			api.POST("/discuss/:tid/replies/:rid/tip", AuthRequired(h), h.tipDiscussReply)
			api.GET("/shop", AuthRequired(h), h.ListShop)
			api.POST("/shop/:id/order", AuthRequired(h), h.PlaceShopOrder)
			api.GET("/shop/my-orders", AuthRequired(h), h.MyShopOrders)
			// AI 助教（v0.33-④）：分级提示可跳级直购 + 找 bug
			api.GET("/problems/:id/ai", AuthRequired(h), h.AiHintStatus)
			api.GET("/problems/:id/ai/hint/:level", AuthRequired(h), h.GetAiHint)
			api.POST("/problems/:id/ai/hint/:level", AuthRequired(h), h.BuyAiHint)
			api.POST("/submissions/:id/ai-debug", AuthRequired(h), h.AiDebug)
			api.GET("/submissions/:id/ai-debug", AuthRequired(h), h.AiDebugResult)
			// Markdown 预览渲染（v0.52）：编辑器分屏预览服务端同源渲染（见 render.go）
			api.POST("/render", AuthRequired(h), h.RenderMarkdown)

		api.GET("/problems", AuthOptional(h), h.ListProblems)
		api.GET("/problems/:id", AuthOptional(h), h.GetProblem)
		api.GET("/problems/batch", AuthRequired(h), h.GetProblemsBatch)
		api.GET("/problems/:id/submissions", AuthRequired(h), h.ListProblemSubmissions)
		api.GET("/problems/:id/my-submissions", AuthRequired(h), h.MyProblemSubmissions)
		// 挑战模式（v0.23）：会话三接口（计时权威在服务端）+ 自测直跑 + 题内三榜
		api.POST("/problems/:id/challenge/start", AuthRequired(h), h.StartChallenge)
		api.GET("/problems/:id/challenge/status", AuthRequired(h), h.ChallengeStatus)
		api.POST("/problems/:id/challenge/quit", AuthRequired(h), h.QuitChallenge)
		api.POST("/problems/:id/run", AuthRequired(h), h.SelfTestRun)
		// 题目收藏（v0.86）：幂等 toggle，登录态；列表接口附带当前用户收藏标记
		api.POST("/problems/:id/favorite", AuthRequired(h), h.ToggleProblemFavorite)
		// 游戏感批（v0.41）：每日钩子 / 成就星图 / 降临（只读 + 本人数据）
		api.GET("/daily", AuthOptional(h), h.GetDaily)
		api.GET("/me/revenge", AuthRequired(h), h.MyRevenge)
		api.GET("/heralds", AuthOptional(h), h.GetHeralds)
		api.GET("/problems/:id/boards", AuthRequired(h), h.ProblemBoards)
		// 标签树（v0.5.5，2026-10-25 双树）：公开读（题库筛选/详情卡/建题表单共用），
		// ?tree=meta 取来源标签树；写走 /admin/tagtree（同样带 ?tree）
		api.GET("/tags/tree", AuthOptional(h), h.GetTagTree)
		// 等级配置（v0.11）：公开读（排行榜/顶栏徽章要名字与特效开关），写走 /admin/levelconfig
		api.GET("/levels", AuthOptional(h), h.GetLevels)

		api.POST("/submissions", AuthRequired(h), h.CreateSubmission)
		// SSE 事件流（v0.98 全站推送）：登录态长连接，fetch 流式读取过 Bearer 鉴权；
		// gzip/apitimeout/slowlog 三闸按路径放行（见各中间件），Caddy 侧配置排除压缩
		api.GET("/events", AuthRequired(h), h.Events)
		// 提交记录总表需「查看全部提交」权限位（学生查自己的历史走题目页「我的提交」）
		api.GET("/submissions", AuthRequired(h), RequirePerm(repo.PermSubmissionViewAll), h.ListSubmissions)
		// 选人筛选（提交记录/所有代码的「选手」下拉）：登录即可按用户名/昵称模糊找账号
		api.GET("/users/lookup", AuthRequired(h), h.LookupUsers)
		// 用户公开主页（v0.17）：登录可见，本人与他人统一视图（gin 静态段 /lookup 优先匹配，无冲突）
		api.GET("/users/:id/profile", AuthRequired(h), h.UserProfile)
		// 公开主页游戏三卡（v0.85 随主页公开，原 /api/me/* 三接口退役）：成就墙 / 知识星图 /
		// 错题本——隐藏题按观察者权限剔除，口径同 first_ac；收藏卡随 v0.89 收藏铺开公开
		api.GET("/users/:id/achievements", AuthRequired(h), h.UserAchievements)
		api.GET("/users/:id/starmap", AuthRequired(h), h.UserStarMap)
		api.GET("/users/:id/wrongbook", AuthRequired(h), h.UserWrongbook)
		api.GET("/users/:id/favorites", AuthRequired(h), h.UserFavorites)
		api.GET("/submissions/:id", AuthOptional(h), h.GetSubmission)
		api.POST("/submissions/:id/rejudge", AuthRequired(h), RequirePerm(repo.PermSubmissionRejudge), h.RejudgeSubmission)
		// 取消评测（v0.7.1）：本人 ∨ submission.view.all（handler 内校验）
		api.POST("/submissions/:id/cancel", AuthRequired(h), h.CancelSubmission)
		// 取消成绩/恢复成绩（v0.97.29）：submission.score.cancel，默认仅 root 手动授予
		api.POST("/submissions/:id/score-cancel", AuthRequired(h), RequirePerm(repo.PermSubmissionScoreCancel), h.CancelScoreSubmission)
		api.POST("/submissions/:id/score-restore", AuthRequired(h), RequirePerm(repo.PermSubmissionScoreCancel), h.RestoreScoreSubmission)

		// 游客可见面收紧（v0.7.3）：仅首页/题库/题目详情公开，其余一律登录后访问
		api.GET("/rank", AuthRequired(h), h.Rank)
		api.GET("/notice", h.GetNotice)

		// 比赛（登录后可见；未开始的比赛对无「题库全量可见」者隐藏，见 ListContests/ContestDetail）
		api.GET("/contests", AuthRequired(h), h.ListContests)
		api.GET("/contests/:id", AuthRequired(h), h.ContestDetail)

		h.registerCourses(api)

		// 题单（v0.18.3，登录可见）：公开读列表/详情/排名 + 作业复制拍平；写走创建者/root
		api.GET("/lists", AuthRequired(h), h.GetLists)
		api.GET("/lists/:id", AuthRequired(h), h.GetListDetail)
		api.GET("/lists/:id/problems/:pid", AuthRequired(h), h.GetListProblem)
		api.GET("/lists/:id/rank", AuthRequired(h), h.GetListRank)
		api.GET("/lists/:id/flat", AuthRequired(h), h.GetListFlat)
		api.POST("/lists", AuthRequired(h), RequirePerm(repo.PermListManage), h.CreateList)
		// 排序 = 全局次序，收到独立权限位（默认仅 root）
		api.POST("/lists/reorder", AuthRequired(h), RequirePerm(repo.PermListReorder), h.ReorderLists)
		api.PATCH("/lists/:id", AuthRequired(h), h.UpdateList)  // handler 内 listManageable
		api.DELETE("/lists/:id", AuthRequired(h), h.DeleteList) // handler 内 listManageable
		// 题单 AI 一键整理（v0.71）：任务只产建议（按叶分组），预览勾选后由前端写编辑
		// 草稿再走整体 PATCH——本组端点不写 lists；权限同编辑（handler 内 listManageable）
		api.POST("/lists/:id/organize/run", AuthRequired(h), h.ListOrganizeRun)
		api.GET("/lists/:id/organize/status", AuthRequired(h), h.ListOrganizeStatus)
		api.GET("/lists/:id/organize/suggestions", AuthRequired(h), h.ListOrganizeSuggestions)
		api.POST("/lists/:id/organize/cancel", AuthRequired(h), h.ListOrganizeCancel)

		// 班级（登录后可见；成员/邀请码等按身份返回）
		api.GET("/classes", AuthRequired(h), h.ListClasses)
		api.GET("/classes/:id", AuthRequired(h), h.GetClass)
		api.GET("/classes/:id/assignments", AuthRequired(h), h.ListClassAssignments)
		api.POST("/classes/:id/assignments/reorder", AuthRequired(h), h.ReorderClassAssignments)

		authed := api.Group("", AuthRequired(h))
		{
			authed.GET("/me/classes", h.MyClasses)
			authed.POST("/me/classes/marks", h.SaveClassMarks) // 个人班级视图标记：置顶 + 已入班展示序（2026-10-26 v0.22）
			authed.GET("/me/problem-stats", h.GetMyProblemStats)
			authed.GET("/me/profile", h.GetMyProfile)
			authed.PATCH("/me/profile", h.UpdateMyProfile)
			authed.POST("/me/pwd-remind-skip", h.SkipPwdRemind) // 首登改密提醒·跳过（跳过=不再提醒）
			// 题面图片上传（v0.5.1）：能打开编辑器的人群（题面编辑/系统设置权限位）
			authed.POST("/uploads", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn, repo.PermAdminSettings), h.UploadImages)

			// 网页建题（v0.5.2-1）：problem.create 权限位；元数据编辑沿用 problemEditable 语义
			authed.POST("/problems", RequirePerm(repo.PermProblemCreate), h.CreateProblem)
			// 题包批量导入（v0.15 统一格式）：独立 /import 页按来源（SOJ/Hydro）适配；
			// v0.74 起独立 problem.import 位（自 problem.create 严格拆分，批量导入是重活单独发）
			authed.POST("/import", RequirePerm(repo.PermProblemImport), h.StartImport)
			authed.GET("/import/status", RequirePerm(repo.PermProblemImport), h.ImportStatus)
			authed.POST("/import/cancel", RequirePerm(repo.PermProblemImport), h.ImportCancel)
			// 代码查重（v0.104.12）：作业 / 场次范围的相似度扫描 + AI 代写线索——单任务骨架
			// （与导入 / 整理同款，进行中 409），范围权限在 handler 内按「班级管理权 / 组织者」校验
			authed.GET("/similarity/scope", h.SimScope)
			authed.POST("/similarity/scan", h.SimScan)
			authed.GET("/similarity/scan/status", h.SimScanStatus)
			authed.GET("/similarity/scan/result", h.SimScanResult)
			authed.POST("/similarity/scan/cancel", h.SimScanCancel)
			authed.GET("/similarity/pair", h.SimPair)
			authed.PATCH("/problems/:id/meta", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.UpdateProblemMeta)
			// 批量重测（v0.7.1）：按题（v0.97.29 起挂 submission.rejudge 位，自题目编辑权
			// 拆出——重测权与编辑权解耦）；按赛（组织者，round.go 注册，不受此位约束）
			authed.POST("/problems/:id/rejudge-all", RequirePerm(repo.PermSubmissionRejudge), h.RejudgeProblem)
			authed.POST("/problems/:id/testdata", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.ReplaceProblemTestdata)
			// 题面附件（zip，v0.104.11）：编辑页上传，落本题资产空间；公开读取在根路径
			// /problems/:id/assets/:file（见上方 ServeProblemAsset 注释），权限与改题面同口径
			authed.POST("/problems/:id/assets", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.UploadProblemAttachment)
			// 数据 zip 暂存上传（v0.97.15）：建题/编辑页选包即传、确认才生效；静态段
			// 与 /problems/:id/... 参数路由同级（gin 静态优先匹配，/problems/export 同先例）
			authed.POST("/problems/testdata/stage", RequirePermAny(repo.PermProblemCreate, repo.PermProblemEditAll, repo.PermProblemEditOwn), h.StageTestdata)
			// 下载直链（v0.64 病根③收口）：下载端点挪出 authed、挂 dlAuth——带
			// Authorization 头照旧登录态+权限位；无头凭 5min 短签直链放行（浏览器
			// 原生下载器接管，前端零 blob 中转）。签发见 /download-link；权限由
			// dlAuth 按回放身份执行，无权者签了也下不了。
			authed.POST("/download-link", h.IssueDownloadLink)
			api.GET("/problems/:id/testdata/download", h.dlAuth(repo.PermProblemDataDownload), h.DownloadProblemTestdata)
			// 多题打包导出（v0.18.1）：权限位与单题下载同源；与 /problems/:id 参数路由
			// 同级静态段，gin 树静态优先匹配
			api.GET("/problems/export", h.dlAuth(repo.PermProblemDataDownload), h.ExportProblems)
			authed.GET("/problems/checkers", RequirePerm(repo.PermProblemEditAll), h.ListProblemCheckers) // 全站校验器清单（盘点 / 迁移用）
			authed.POST("/problems/:id/checker", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.UpdateChecker)
			authed.POST("/problems/:id/function/:file", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.UpdateFunctionFile) // driver|template（v0.9.1）
			authed.DELETE("/problems/:id/function/:file", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.RemoveFunctionFile)
			authed.POST("/problems/:id/interactor", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.UpdateInteractor) // 交互题（v0.9.2）
			authed.DELETE("/problems/:id/checker", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.RemoveChecker)

			// 题解（v0.5.2-1，多作者）：满分 ∨ 老师群体可看可写；置顶/删他人需 solution.manage
			authed.GET("/problems/:id/solutions", h.ListSolutions)
			authed.GET("/problems/:id/solutions/:sid", h.GetSolution) // 单条详情（含 md，编辑用；列表已去双发）
			authed.POST("/problems/:id/solutions", h.PostSolution)
			authed.PATCH("/problems/:id/solutions/:sid", h.UpdateSolution)
			authed.DELETE("/problems/:id/solutions/:sid", h.DeleteSolution)
			authed.PATCH("/problems/:id/solutions/:sid/pinned", h.PinSolution)
			authed.POST("/problems/:id/solutions/:sid/like", h.LikeSolution) // 点赞 toggle（v0.104.4，只有赞没有踩）

			// 讨论区（v0.24）：三区通用话题操作挂 /discuss/:tid；题内与比赛各有列表/发帖入口。
			// 门槛在 handler 内判：设置开关 / 禁言 / 限速 / 冷静期 / 赛时锁定 / 代码分数门槛
			authed.GET("/discuss", h.ListGlobalDiscuss)
			authed.POST("/discuss", h.CreateGlobalDiscuss)
			authed.GET("/discuss/:tid", h.GetDiscussTopic)
			authed.PATCH("/discuss/:tid", h.UpdateDiscussTopic)
			authed.DELETE("/discuss/:tid", h.DeleteDiscussTopic)
			authed.POST("/discuss/:tid/replies", h.CreateDiscussReply)
			authed.DELETE("/discuss/:tid/replies/:rid", h.DeleteDiscussReply)
			authed.POST("/discuss/:tid/replies/:rid/accept", h.AcceptDiscussReply)
			authed.POST("/discuss/:tid/replies/:rid/like", h.LikeDiscussReply)
			authed.POST("/discuss/:tid/like", h.LikeDiscussTopic)
			authed.POST("/discuss/:tid/mod", h.ModDiscussTopic)
			authed.POST("/discuss/:tid/report", h.ReportDiscussTarget)
			authed.GET("/problems/:id/discuss", h.ListProblemDiscuss)
			authed.POST("/problems/:id/discuss", h.CreateProblemDiscuss)
			authed.GET("/contests/:id/discuss", h.ListContestDiscuss)
			authed.POST("/contests/:id/discuss", h.CreateContestDiscuss)

			// 站内通知中心（v0.24）：铃铛角标 / 消息中心 / 已读 / 邮件转发偏好
			authed.GET("/me/notifications", h.ListNotifications)
			authed.GET("/me/notifications/badge", h.NotificationBadge)
			authed.POST("/me/notifications/read", h.ReadNotifications)
			authed.GET("/me/notify-prefs", h.GetNotifyPrefs)
			authed.PUT("/me/notify-prefs", h.UpdateNotifyPrefs)

			authed.POST("/classes", RequirePerm(repo.PermClassCreate), h.CreateClass)
			authed.POST("/classes/:id/join", h.JoinClass)
			authed.POST("/classes/join-by-code", h.JoinByCode)
			authed.POST("/classes/:id/leave", h.LeaveClass)
			authed.PATCH("/classes/:id/private", h.SetClassPrivate)
			authed.PATCH("/classes/:id", h.UpdateClass)           // 编辑班级名称/公告（v0.7.3，classManageable）
			authed.POST("/classes/:id/transfer", h.TransferClass) // 转让班级（v0.7.2：建班人 ∨ root）
			authed.DELETE("/classes/:id", h.DeleteClass)          // 解散班级（v0.7.2：建班人 ∨ root）

			// 班级管理：handler 内按 classManageable 校验（建班人 / 班级管理员 / root）
			managed := authed.Group("/classes/:id")
			{
				managed.POST("/invite", h.RegenInvite)
				managed.POST("/members", h.ImportMembers)
				managed.DELETE("/members/:uid", h.RemoveClassMember) // 移除成员（老师移出学生）
			}
			authed.POST("/classes/:id/members/:uid/role", h.SetMemberRole)

			// 课堂 PK（v0.42）：发起/取消走 manageable 闸（handler 内校验），
			// 查看与榜单班级成员可读；/races/:id 供挑战页按 id 读场次
			authed.GET("/classes/:id/race", h.GetClassRace)
			authed.POST("/classes/:id/race", h.CreateRace)
			authed.DELETE("/classes/:id/race", h.CancelRace)
			authed.GET("/races/:id", h.GetRaceByID)

			// 作业：班级内题目清单，即时出分、不锁外班
			authed.POST("/classes/:id/assignments", h.CreateAssignment)
			authed.DELETE("/assignments/:id", h.DeleteAssignment)
			authed.GET("/assignments/:id", h.GetAssignmentDetail)
			authed.PATCH("/assignments/:id", h.UpdateAssignment) // v0.7 编辑名称/说明
			authed.POST("/assignments/:id/problems", h.AddAssignmentProblem)
			authed.PUT("/assignments/:id/problems", h.SetAssignmentProblems)
			authed.DELETE("/assignments/:id/problems/:pid", h.RemoveAssignmentProblem)
			authed.GET("/assignments/:id/progress", h.AssignmentProgress)
			authed.GET("/assignments/:id/problems/:pid/submissions", h.AssignmentUserSubmissions)
			authed.POST("/assignments/:id/summary", h.AssignmentSummary) // AI 生成作业小结（v0.97，班级管理员）
			authed.GET("/assignments/:id/rollcall", h.AssignmentRollcall) // 点名表：总结勾选名单（老师剔除，默认勾做过题者）
			api.GET("/assignments/:id/export", h.dlAuth(), h.AssignmentExport) // 成绩导出 CSV（v0.5.6；v0.64 直链化）

			// 比赛：创建（主题库=root，班级=班级管理员，handler 内校验）/删除/赛时提交/我的提交/榜单
			authed.POST("/contests", h.CreateContest)
			authed.PATCH("/contests/:id", h.UpdateContest) // v0.7 编辑名称/时间/说明/题目/开关
			authed.DELETE("/contests/:id", h.DeleteContest)
			authed.POST("/contests/:id/problems/:pid/submissions", h.SubmitToContest)
			authed.GET("/contests/:id/submissions/mine", h.ContestMySubmissions)
			authed.GET("/contests/:id/problems/:pid/submissions", h.ContestUserSubmissions)
			authed.GET("/contests/:id/leaderboard", h.ContestLeaderboard)
			api.GET("/contests/:id/export", h.dlAuth(), h.ContestExport) // 成绩导出 CSV（v0.5.6；v0.64 直链化）
			authed.GET("/contests/:id/paper", h.ContestPaper)   // 打印试卷数据（v0.10，organizer/root）

			// 班级考试：发起（班级管理员）/删除/考时提交/我的提交/榜单
			authed.POST("/classes/:id/exams", h.CreateExam)
			authed.GET("/classes/:id/exams", h.ListClassExams)
			authed.DELETE("/exams/:id", h.DeleteExam)
			authed.PATCH("/exams/:id", h.UpdateExam) // v0.7 编辑名称/时间/说明/题目/开关
			authed.GET("/exams/:id", h.ExamDetail)
			authed.POST("/exams/:id/problems/:pid/submissions", h.SubmitToExam)
			authed.GET("/exams/:id/submissions/mine", h.ExamMySubmissions)
			authed.GET("/exams/:id/problems/:pid/submissions", h.ExamUserSubmissions)
			authed.GET("/exams/:id/leaderboard", h.ExamLeaderboard)
			authed.POST("/exams/:id/summary", h.ExamSummary) // AI 生成考试小结（v0.97，组织者/root）
			authed.GET("/exams/:id/rollcall", h.ExamRollcall) // 点名表：总结勾选名单（老师剔除，默认勾有提交者）
			api.GET("/exams/:id/export", h.dlAuth(), h.ExamExport) // 成绩导出 CSV（v0.5.6；v0.64 直链化）
			authed.GET("/exams/:id/paper", h.ExamPaper)   // 打印试卷数据（v0.10，organizer/root）
			authed.PATCH("/contests/:id/file-io", h.SetContestFileIO)
			authed.PATCH("/exams/:id/file-io", h.SetExamFileIO)
			// 按赛批量重测（v0.7.1）：组织者才可（handler 内校验）
			authed.POST("/contests/:id/rejudge-all", h.RejudgeContest)
			authed.POST("/exams/:id/rejudge-all", h.RejudgeExam)

			// 题目编辑：edit.all 或 edit.own（属主校验在 handler 内）
			authed.PATCH("/problems/:id/hidden", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.SetProblemHidden)
			authed.PATCH("/problems/:id/duplicate", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.SetProblemDuplicate)
			authed.PATCH("/problems/:id/statement", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.SetProblemStatement)
			// v0.10：客观题小题 YAML 双向 + 单题/整卷学生版试卷打印
			api.GET("/problems/:id/objective/questions.yaml", h.dlAuth(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.ExportObjectiveYAML) // v0.64 直链化
			authed.GET("/problems/:id/paper", RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.ProblemPaper)
			authed.POST("/objective/questions/parse", RequirePermAny(repo.PermProblemCreate, repo.PermProblemEditAll, repo.PermProblemEditOwn), h.ParseObjectiveYAML)

			// 管理端：按权限位鉴权（可授予自定义角色）；角色管理硬编码 root 不下放
			adminG := authed.Group("/admin")
			{
				adminG.GET("/users", RequirePerm(repo.PermAdminUserManage), h.AdminListUsers)
				adminG.POST("/users", RequirePerm(repo.PermAdminUserManage), h.AdminCreateUser)
				adminG.PATCH("/users/:id", RequirePerm(repo.PermAdminUserManage), h.AdminUpdateUser)
				// 改用户 ID（v0.50）：跨集合引用搬家（事务原子），与用户管理同权限位
				adminG.PATCH("/users/:id/change-id", RequirePerm(repo.PermAdminUserManage), h.AdminChangeUserID)
				// 批量建号（v0.34 中文花名册·两段式）：模板下载 + 上传识别 + 确认建号，与建号同权限位
				api.GET("/admin/users/import-template", h.dlAuth(repo.PermAdminUserManage), h.AdminUserImportTemplate) // v0.64 直链化
				adminG.POST("/users/import-preview", RequirePerm(repo.PermAdminUserManage), h.AdminUserImportPreview)
				adminG.POST("/users/import-commit", RequirePerm(repo.PermAdminUserManage), h.AdminUserImportCommit)
				// 年级晋级状态（v0.34，全自动无手动触发）：系统设置权限位（root 后台面板）
				adminG.GET("/grade-promotion", RequirePerm(repo.PermAdminSettings), h.AdminGradePromotionInfo)
				// 解绑邮箱（v0.16）：root 硬编码（学生换邮箱场景，不设权限位）
				adminG.DELETE("/users/:id/email", RequireRoot(), h.AdminUnbindEmail)
				adminG.GET("/settings", RequirePerm(repo.PermAdminSettings), h.GetSettings)
				adminG.PUT("/settings", RequirePerm(repo.PermAdminSettings), h.UpdateSettings)
				// 角色读取放宽到用户管理员（改角色下拉需要角色清单）；增删改硬编码 root 不下放
				adminG.GET("/roles", RequirePerm(repo.PermAdminUserManage), h.AdminListRoles)
				adminG.POST("/roles", RequireRoot(), h.AdminCreateRole)
				adminG.PATCH("/roles/:id", RequireRoot(), h.AdminUpdateRole)
				adminG.DELETE("/roles/:id", RequireRoot(), h.AdminDeleteRole)

				// 备份面板（v0.4.9）：按权限位鉴权；离线私钥接口的响应含一次性私钥
				adminG.GET("/backup", RequirePermAny(repo.PermBackupRun, repo.PermBackupKeys), h.BackupStatus)
				adminG.POST("/backup/run", RequirePerm(repo.PermBackupRun), h.BackupRun)
				adminG.POST("/backup/cancel", RequirePerm(repo.PermBackupRun), h.BackupCancel)
				adminG.GET("/backup/download", RequirePerm(repo.PermBackupRun), h.BackupDownload)
				adminG.POST("/backup/offline-key", RequirePerm(repo.PermBackupKeys), h.BackupOfflineKey)

				// 题库整理（v0.43）：AI 打标 + 规则归一化，两段式（任务只产建议、
				// apply 确认后写库）；批量改库是部署级操作，root 专属（同标签树先例）。
				// v0.49 双模式：manual* = 手动直改（分页题目表 + 最终值写库 + 水位）
				// v0.92 历史：apply 两路批次留痕 tidyHistory，面板可回看
				adminG.POST("/tidy/run", RequireRoot(), h.TidyRun)
				adminG.GET("/tidy/status", RequireRoot(), h.TidyStatus)
				adminG.POST("/tidy/cancel", RequireRoot(), h.TidyCancel)
				adminG.POST("/tidy/discard", RequireRoot(), h.TidyDiscard)
				adminG.POST("/tidy/apply", RequireRoot(), h.TidyApply)
				adminG.GET("/tidy/problems", RequireRoot(), h.TidyManualProblems)
				adminG.POST("/tidy/manual", RequireRoot(), h.TidyManualApply)
				adminG.GET("/tidy/history", RequireRoot(), h.TidyHistoryList)
				adminG.GET("/tidy/history/:id", RequireRoot(), h.TidyHistoryDetail)

				// 标签树（v0.5.5）：仅 root 可改（硬编码不下放，同角色管理先例）；
				// 管理面板读走 /admin/tagtree（附每节点引用数），公开读仍走 /tags/tree
				adminG.GET("/tagtree", RequireRoot(), h.AdminTagTree)
				adminG.PUT("/tagtree", RequireRoot(), h.AdminReplaceTagTree)
				// 保存被删拦截后的解绑（一键全部/逐题），同 root 专属
				adminG.POST("/tagtree/unbind", RequireRoot(), h.AdminUnbindTags)
				// 重复题扫描（v0.18.1）：按标题+题面双键，只列出供管理员处置
				adminG.GET("/problems/duplicates", RequirePerm(repo.PermProblemEditAll), h.AdminScanDuplicateProblems)
				// 种子题管理：清除 / 重新部署种子目录题包，root 专属（部署级操作，同标签树先例）
				adminG.GET("/seed", RequireRoot(), h.AdminSeedStatus)
				adminG.POST("/seed/deploy", RequireRoot(), h.AdminSeedDeploy)
				adminG.POST("/seed/clear", RequireRoot(), h.AdminSeedClear)
				// 判题可观测（v0.32）：只读统计（窗口完成数/时长/Pending 深度），root 专属
				adminG.GET("/judge/stats", RequireRoot(), h.AdminJudgeStats)

				// 等级面板（v0.11）：名称/阈值/特效开关，仅 root
				adminG.GET("/levelconfig", RequireRoot(), h.AdminGetLevelConfig)
				adminG.PUT("/levelconfig", RequireRoot(), h.AdminUpdateLevelConfig)

				// 安全日志（v0.14）：登录/锁定/改密/重置/限流事件，仅 root
				adminG.GET("/security-logs", RequireRoot(), h.AdminListSecurityLogs)

				// 讨论区管理（v0.24）：举报队列 / 禁言 / 全站广播，按权限位鉴权
				adminG.GET("/discuss/reports", RequirePerm(repo.PermDiscussManage), h.AdminDiscussReports)
				adminG.POST("/discuss/reports/resolve", RequirePerm(repo.PermDiscussManage), h.AdminResolveDiscussReports)
				adminG.GET("/discuss/mutes", RequirePerm(repo.PermDiscussManage), h.AdminDiscussMutes)
				adminG.POST("/discuss/mutes", RequirePerm(repo.PermDiscussManage), h.AdminCreateDiscussMute)
				adminG.DELETE("/discuss/mutes/:id", RequirePerm(repo.PermDiscussManage), h.AdminLiftDiscussMute)
				adminG.POST("/broadcast", RequirePerm(repo.PermNotifyBroadcast), h.AdminBroadcast)

				// 经验调整（用户管理界面）：查等级 + 加/减经验，用户管理权限位
				adminG.GET("/users/:id/level", RequirePerm(repo.PermAdminUserManage), h.AdminGetUserLevel)
				adminG.POST("/users/:id/xp-adjust", RequirePerm(repo.PermAdminUserManage), h.AdminAdjustUserXp)
				// 玉经济体（v0.33-①）：查玉/调玉为印钞面，root 专属
				adminG.GET("/users/:id/jade", RequireRoot(), h.AdminUserJade)
				adminG.POST("/users/:id/jade-adjust", RequireRoot(), h.AdminJadeAdjust)
				// 实物兑换（v0.33-②）：目录 + 订单，root 专属
				adminG.GET("/shop/items", RequireRoot(), h.AdminShopItems)
				adminG.POST("/shop/items", RequireRoot(), h.AdminUpsertShopItem)
				adminG.DELETE("/shop/items/:id", RequireRoot(), h.AdminDeleteShopItem)
				adminG.GET("/shop/orders", RequireRoot(), h.AdminShopOrders)
				adminG.POST("/shop/orders/:id/resolve", RequireRoot(), h.AdminResolveShopOrder)
				// AI 底座（v0.33-③）：供应商配置 + 调用审计，root 专属
				adminG.GET("/ai/config", RequireRoot(), h.AdminGetAIConfig)
				adminG.POST("/ai/config", RequireRoot(), h.AdminSaveAIConfig)
				adminG.GET("/ai/calls", RequireRoot(), h.AdminAiCalls)
				// 导航待办徽标（v0.35-①）：跨面板计数，字段级权限在 handler 内判（见 AdminTodoCounts）
				adminG.GET("/todo-counts", h.AdminTodoCounts)
			}
		}
	}

	// 前端静态资源（embed），API 未命中的路径走 SPA 回退
	registerStatic(r)

	// 开赛/开考提醒扫描（v0.24）：Web 进程内每分钟一扫，判题进程（--judge-only）不启
	go h.notifyStartLoop(ctx)
	go h.bountyRefundLoop(ctx)  // 悬赏到期退款（v0.33-②）：10 分钟巡检
	go h.watchSubmissions(ctx)  // 提交变更流消费（v0.98）：judge 容器逐点/终态信号经此扇出 SSE

	slog.Info("SOJ 启动", "component", "web", "addr", cfg.Addr, "workers", cfg.JudgeWorkers, "sandbox", cfg.SandboxAddr)

	// v0.25 万题体检：原无任何超时，慢客户端可无限占用连接/goroutine。
	// 刻意不设 Read/WriteTimeout——多题导出与备份是长流式下载，会被 WriteTimeout 掐断。
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fatalWeb("HTTP 服务异常退出", "error", err)
		}
	}()
	<-ctx.Done()
	slog.Info("收到退出信号，关闭 HTTP 服务", "component", "web")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("HTTP 服务优雅退出超时，强制退出", "component", "web", "error", err)
	}
}

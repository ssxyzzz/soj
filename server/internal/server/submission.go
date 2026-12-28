package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/lang"
	"soj/internal/repo"
	"soj/internal/testdata"
)

const maxCodeSize = 64 << 10 // 64KB

// 判题队列水位（v0.103 安全加固批）：同一账号排队中的新提交上限 / 全站排队中的新提交上限。
// 只数新提交（priority = PriorityHigh），单条与批量重测是管理动作不计；客观题提交即判、不进队列。
// 到顶即拒新提交（429）——此前队列没有水位，判题机堵住时提交照单全收，越积越多。
const (
	perUserQueueCap = 10
	globalQueueCap  = 500
	queueFullRetryS = "10"
)

// queueStripes 水位闸条带锁的条数：按 uid 取模落条带，同一账号的「计数 + 放行」在同一条带上串行，
// 不同账号绝大多数落在不同条带上互不等待。
const queueStripes = 64

// queueGate 水位闸的并发占位（v0.103.1；进程内状态，单副本边界内与限流滑窗同属一类）。
// 「计数 → 落库」不是原子的：同一账号并发发 N 份，N 个请求会一起数到旧值、一起放行。
//   - 本人份数：同账号的「计数 + 放行」持条带锁串行，放行到落库之间给该账号记占位（held）、
//     占位计入本人份数——库里的数还没涨上来时，占位已经把后面的请求挡住；
//   - 全站份数：inflight 记「已放行、尚未落库」的份数，与库里的数相加后判上限（不串行化全体
//     提交，极端交错下仍可能少量超出——它是粗粒度保险丝，本人闸才是硬额度）。
type queueGate struct {
	stripes  [queueStripes]queueStripe
	inflight atomic.Int64
}

type queueStripe struct {
	mu   sync.Mutex
	held map[int64]int // 已放行、尚未落库的份数（按 uid；归零即删）
}

// queueAdmit 提交入队前的水位闸：本人排队中的新提交满 perUserQueueCap 份、或全站满 globalQueueCap
// 份即拒（429，与提交限速同一出口）；练习与比赛 / 考试提交同一道闸，持「提交不限速」者同样受限
// （这道闸护的是判题机，不是防刷）。先查本人再查全站：本人到顶是最常见的情形，且两个计数都是有界的。
// 放行时返回释放函数：调用方在落库之后（无论成败）调用，归还占位——见 queueGate。
func (h *Handlers) queueAdmit(c *gin.Context, uid int64) (release func(), ok bool) {
	ctx := c.Request.Context()
	st := &h.queue.stripes[uid%queueStripes]
	st.mu.Lock()
	mine, err := h.repo.PendingHighDepthOfUser(ctx, uid, perUserQueueCap)
	if err != nil {
		st.mu.Unlock()
		fail(c, http.StatusInternalServerError, "读取评测队列失败")
		return nil, false
	}
	if mine+int64(st.held[uid]) >= perUserQueueCap {
		st.mu.Unlock()
		c.Header("Retry-After", queueFullRetryS)
		fail(c, http.StatusTooManyRequests, "你排队中的提交已有 "+strconv.Itoa(perUserQueueCap)+" 份，请等评测完成后再试")
		return nil, false
	}
	if st.held == nil {
		st.held = map[int64]int{}
	}
	st.held[uid]++
	st.mu.Unlock()
	unhold := func() {
		st.mu.Lock()
		if st.held[uid] <= 1 {
			delete(st.held, uid)
		} else {
			st.held[uid]--
		}
		st.mu.Unlock()
	}
	total, err := h.repo.PendingHighDepth(ctx, globalQueueCap)
	if err != nil {
		unhold()
		fail(c, http.StatusInternalServerError, "读取评测队列失败")
		return nil, false
	}
	if total+h.queue.inflight.Load() >= globalQueueCap {
		unhold()
		c.Header("Retry-After", queueFullRetryS)
		fail(c, http.StatusTooManyRequests, "评测队列已满，请稍后再试")
		return nil, false
	}
	h.queue.inflight.Add(1)
	return func() {
		h.queue.inflight.Add(-1)
		unhold()
	}, true
}

// provider 在首次访问数据卷时初始化，所有并发请求共享同一实例。
func (h *Handlers) provider() testdata.Provider {
	h.storeOnce.Do(func() {
		h.store = testdata.NewLocalFS(h.cfg.DataDir)
	})
	return h.store
}

// CreateSubmission 校验并落库一条提交，判题线程池会自动领取评测。
func (h *Handlers) CreateSubmission(c *gin.Context) {
	uid, uname, role, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var req struct {
		ProblemID   int64                  `json:"problem_id" binding:"required"`
		Language    string                 `json:"language"` // 客观题免语言/代码（v0.9）
		Code        string                 `json:"code"`
		Answers     []repo.ObjectiveAnswer `json:"answers"`      // 客观题整卷作答（v0.9.3）
		ChallengeID int64                  `json:"challenge_id"` // 挑战模式会话（v0.23；0 = 普通提交）
		ChangeLog   []repo.ChallengeDelta  `json:"changelog"`    // 挑战打字流水（审计留存，超限服务端丢弃）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数不完整")
		return
	}

	ctx := c.Request.Context()
	p, err := h.repo.GetProblemMeta(ctx, req.ProblemID) // v0.38 瘦读：判题元数据够用，省题面双份 512KB
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "题目不存在")
		return
	} else if err != nil {
		fail(c, http.StatusInternalServerError, "读取题目失败")
		return
	}

	// 题目隐藏 + 比赛锁题判定
	lockMap, err := h.loadLockMap(ctx, uid, role)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return
	}
	lk := lockMap[p.ID]
	privileged := hasPerm(c, repo.PermProblemViewAll)
	// 主题库隐藏题/重复题对非特权视角一律隐藏：看不到也不可提交
	if (p.Hidden || p.Duplicate) && !privileged {
		fail(c, http.StatusNotFound, "题目不存在")
		return
	}
	if lk != nil {
		what := "比赛"
		if lk.Kind == repo.KindExam {
			what = "考试"
		}
		if lk.Phase == "running" {
			fail(c, http.StatusBadRequest, "该题正在"+what+"中，请从"+what+"页面提交")
		} else {
			fail(c, http.StatusBadRequest, "该题处于"+what+"隐藏期，暂不能提交")
		}
		return
	}

	// 全局限速（练习与比赛通用，root 后台可调）；持有「提交不限速」权限位者豁免
	if !hasPerm(c, repo.PermSubmissionRateExempt) {
		s, err := h.repo.GetSystemSettings(ctx)
		if err == nil && !h.limiter.allow(uid, s.RateLimitPerMinute, time.Now()) {
			fail(c, http.StatusTooManyRequests,
				"提交过于频繁：每分钟最多 "+strconv.Itoa(s.RateLimitPerMinute)+" 次")
			return
		}
	}

	// 客观题（v0.9）：判分纯函数，提交即出终态（不进队列、无需唤醒）
	if p.IsObjective() {
		if err := repo.ValidateObjectiveSetSubmission(p.Questions, req.Answers); err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
		id, err := h.repo.CreateObjectiveSubmission(ctx, uid, uname, p, req.Answers, nil, nil)
		if err != nil {
			fail(c, http.StatusInternalServerError, "创建提交失败")
			return
		}
		slog.Info("用户提交客观题", "component", "web", "username", uname, "sid", id, "pid", req.ProblemID)
		ok(c, gin.H{"id": id})
		return
	}

	if !lang.Exists(req.Language) {
		fail(c, http.StatusBadRequest, "不支持的语言")
		return
	}
	// 函数题（v0.9.1）仅 C++：driver 与学生实现合编的语义限定；交互题（v0.9.2）C/C++
	if p.IsFunction() && req.Language != "cpp" {
		fail(c, http.StatusBadRequest, "函数题仅支持 C++")
		return
	}
	if p.IsInteractive() && req.Language != "cpp" && req.Language != "c" {
		fail(c, http.StatusBadRequest, "交互题仅支持 C / C++")
		return
	}
	if len(req.Code) > maxCodeSize {
		fail(c, http.StatusBadRequest, "代码过长（上限 64KB）")
		return
	}
	// 无测试数据的空壳题（v0.6.1 验收反馈）：与前端禁提交同一文案
	if len(p.Cases) == 0 {
		fail(c, http.StatusBadRequest, "本题暂无数据，无法评测。请联系管理员上传数据")
		return
	}

	// 挑战模式（v0.23）：会话校验 + 提交绑定。会话必须属于本人、同题、仍在跑；
	// 是否赶在 deadline 前创建由终判核对（这里校验的是会话状态本身）
	if req.ChallengeID != 0 {
		valid, err := h.repo.ChallengeRunningOK(ctx, req.ChallengeID, uid, p.ID)
		if err != nil {
			fail(c, http.StatusInternalServerError, "挑战会话校验失败")
			return
		}
		if !valid {
			fail(c, http.StatusBadRequest, "挑战会话已结束或不存在，请重新开始挑战")
			return
		}
	}

	// 队列水位（v0.103）：排在全部参数校验之后——被参数拒掉的请求不占计数
	release, okAdmit := h.queueAdmit(c, uid)
	if !okAdmit {
		return
	}
	defer release() // 落库之后才归还占位（defer 兜住中途 return）

	id, err := h.repo.CreateSubmission(ctx, uid, uname, p, req.Language, req.Code, nil, nil, req.ChallengeID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建提交失败")
		return
	}
	if req.ChallengeID != 0 {
		if _, err := h.repo.AttachChallengeSubmission(ctx, req.ChallengeID, id, req.Language, len(req.Code), req.ChangeLog); err != nil {
			slog.Error("挑战提交绑定失败", "component", "challenge", "cid", req.ChallengeID, "sid", id, "error", err)
		}
	}
	h.wakeJudge() // 即时唤醒空闲 worker（多进程部署靠 1s 轮询兜底）
	slog.Info("用户提交", "component", "web", "username", uname, "sid", id, "pid", req.ProblemID, "lang", req.Language)
	if req.ChallengeID != 0 {
		slog.Info("用户挑战提交", "component", "web", "username", uname, "sid", id, "cid", req.ChallengeID, "pid", req.ProblemID)
	}
	ok(c, gin.H{"id": id})
}

func (h *Handlers) ListSubmissions(c *gin.Context) {
	page, pageSize := queryPage(c)
	f := repo.SubmissionFilter{
		Status:   c.Query("status"),
		Language: c.Query("language"),
		Keyword:  strings.TrimSpace(c.Query("kw")),
	}
	if v, err := strconv.ParseInt(c.Query("user_id"), 10, 64); err == nil {
		f.UID = v
	}
	if v, err := strconv.ParseInt(c.Query("problem_id"), 10, 64); err == nil {
		f.PID = v
	}
	// mine=1：仅看自己（当前登录用户；比让前端传 user_id 更防越权枚举）
	if c.Query("mine") == "1" {
		uid, _, _, ok := currentUser(c)
		if ok {
			f.UID = uid
		}
	}
	// 隐藏期赛事提交的可见性已并入「查看全部提交」权限位（2026-10-16 定稿），
	// 路由 RequirePerm 把门后这里不再过滤
	list, total, err := h.repo.ListSubmissions(c.Request.Context(), f, page, pageSize)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取提交记录失败")
		return
	}
	nicks := h.submissionNicknames(c.Request.Context(), list)
	items := make([]gin.H, 0, len(list))
	for _, s := range list {
		item := submissionJSON(s, false, canSeeCancelReason(c, s))
		item["nickname"] = nicks[s.UID] // 「选手」列昵称优先展示（v0.75），前端用户名兜底
		items = append(items, item)
	}
	ok(c, gin.H{"list": items, "total": total})
}

// LookupUsers 按用户名/昵称模糊找账号（提交记录/所有代码的「选手」筛选选人用）：
// 登录即可调（榜单本就公开展示账号），最多 20 条，防枚举靠限流兜底。
func (h *Handlers) LookupUsers(c *gin.Context) {
	kw := strings.TrimSpace(c.Query("kw"))
	if kw == "" || len([]rune(kw)) > 32 {
		ok(c, []gin.H{})
		return
	}
	users, err := h.repo.LookupUsers(c.Request.Context(), kw, 20)
	if err != nil {
		fail(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	items := make([]gin.H, 0, len(users))
	for _, u := range users {
		items = append(items, gin.H{"id": u.ID, "username": u.Username, "nickname": u.Nickname})
	}
	ok(c, items)
}

// GetSubmission 提交详情。可见性规则：
//   - 题目可见性（v0.103）：提交者本人之外，题目对当前视角不可见（隐藏题 / 赛事隐藏期）即 404；
//   - 隐藏期内的比赛/考试提交（可见性 2026-10-16 并入 submission.view.all，v0.103 起 fail-closed）：
//     场次的创建者（组织者）与持「查看全部提交」权限位者可见；场次记录已删时以提交自身的公开态为准；
//   - 赛事锁题期间，赛前提交对 default 不回代码（防抄，含本人），优先级最高；
//   - 代码：本人或持「查看全部提交」权限位者恒可；其他人拿到该题满分后解锁查看。
func (h *Handlers) GetSubmission(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	ctx := c.Request.Context()
	s, err := h.repo.GetSubmission(ctx, id)
	if respondRepoErr(c, err, "提交不存在", "读取提交失败") {
		return
	}

	uid, _, role, logged := currentUser(c) // 挂了 AuthOptional
	privileged := hasPerm(c, repo.PermSubmissionViewAll)
	masked := false

	// 题目可见性（v0.103）：提交者本人之外，题目对当前视角不可见（隐藏 / 赛事隐藏期）即 404，
	// 与题目详情同口径——此前这里完全不查题目，隐藏题的单条提交照常可读
	if !(logged && uid == s.UID) {
		if _, okP := h.visibleProblem(c, s.ProblemID); !okP {
			return
		}
	}

	// 场次提交的隐藏期条款（v0.103 安全加固批起 fail-closed）：场次记录已删（解散班级连带删
	// 考试）时以提交自身的公开态为准，场次读取失败同样不放行——此前「读不到场次即跳过」，
	// 未发布考试的提交对所有人（含游客）可见
	if hidden, what, rerr := h.submissionRoundHidden(ctx, s, uid, privileged); rerr != nil {
		fail(c, http.StatusInternalServerError, "读取提交失败")
		return
	} else if hidden {
		fail(c, http.StatusNotFound, "该提交来自隐藏期内的"+what)
		return
	}
	if logged && !privileged {
		lockMap, err := h.loadLockMap(ctx, uid, role)
		if err == nil {
			if lk := lockMap[s.ProblemID]; lk != nil && s.CreatedAt.Before(lk.Round.Start) {
				masked = true // 赛前旧提交：锁定期内不回代码
			}
		}
	}

	withCode := false
	if logged && !masked {
		switch {
		case uid == s.UID || privileged:
			withCode = true
		case s.Published:
			if solved, serr := h.repo.HasSolved(ctx, uid, s.ProblemID); serr == nil && solved {
				withCode = true // 该题满分解锁：可看他人代码
			}
		}
	}
	resp := submissionJSON(s, withCode, canSeeCancelReason(c, s))
	if masked {
		resp["masked"] = true
	}
	// 游戏感批（v0.41）：本人 + 已终态 → 附开箱数据（发玉/连击/坚持/新成就），
	// 前端判题轮询命中此端点，AC 瞬间触发开箱动画与飞玉。
	terminal := s.Status != "" && s.Status != "Judging" && s.Status != "Pending" &&
		s.Status != "Compiling"
	if logged && uid == s.UID && terminal {
		game := gin.H{}
		if s.JadeTotal > 0 {
			game["jade_total"] = s.JadeTotal
			game["jade_daily"] = s.JadeDaily
			game["jade_revenge"] = s.JadeRevenge
			game["jade_mult_pct"] = s.JadeMultPct
			game["jade_mult_from"] = s.JadeMultFrom
		}
		if st, err := h.repo.GetGameStats(c.Request.Context(), uid); err == nil {
			game["combo_cur"] = st.ComboCur
			game["combo_best"] = st.ComboBest
			game["streak_days"] = st.StreakDays
			game["streak_best"] = st.StreakBest
		}
		if codes, err := h.repo.AchievementsForSubmit(c.Request.Context(), uid, id); err == nil && len(codes) > 0 {
			game["achievements"] = codes
		}
		if len(game) > 0 {
			resp["game"] = game
		}
	}
	ok(c, resp)
}

// submissionRoundHidden 场次提交的隐藏期判定（GetSubmission 用）：场次在场看场次的发布态
// （组织者与「查看全部提交」持有者不受限）；场次记录已删时以提交自身的公开态为准、未发布
// 的只对「查看全部提交」开放（组织者无从判起）；场次读取失败按隐藏处理并带出错误。
// 返回 hidden 与场次名（"比赛" / "考试"）。
func (h *Handlers) submissionRoundHidden(ctx context.Context, s *repo.Submission, viewerUID int64, privileged bool) (bool, string, error) {
	if privileged {
		return false, "", nil
	}
	check := func(kind string, id int64, what string) (bool, string, error) {
		if id == 0 {
			return false, "", nil
		}
		round, err := h.repo.GetRound(ctx, kind, id)
		if err != nil && !repo.IsNotFound(err) {
			return true, what, err
		}
		published, creator := s.Published, int64(0)
		if err == nil {
			published, creator = round.Published, round.CreatedBy
		}
		return !published && !(creator != 0 && viewerUID == creator), what, nil
	}
	if hidden, what, err := check(repo.KindContest, s.ContestID, "比赛"); hidden || err != nil {
		return hidden, what, err
	}
	return check(repo.KindExam, s.ExamID, "考试")
}

// ListProblemSubmissions 该题所有人的提交（含代码）。
// 门槛（2026-10-15 定稿）：admin/root 天然可看；其他人拿到该题满分后解锁。
func (h *Handlers) ListProblemSubmissions(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, _, _, logged := currentUser(c)
	// 可见性闸（v0.103）：此前只凭「曾 AC」放行，隐藏题对本接口仍然可读；现在先与题目详情同口径
	if _, okP := h.visibleProblem(c, id); !okP {
		return
	}
	privileged := hasPerm(c, repo.PermSubmissionViewAll)
	solved := false
	if logged {
		if privileged {
			solved = true
		} else {
			solved, _ = h.repo.HasSolved(c.Request.Context(), uid, id)
		}
	}
	if !solved {
		fail(c, http.StatusForbidden, "该题拿到满分后可查看他人的代码")
		return
	}
	page, pageSize := queryPage(c)
	// user_id：按提交者筛选（2026-10-25 用户需求「所有代码选定账号查找」；0=全部）
	uidFilter := int64(0)
	if v, err := strconv.ParseInt(c.Query("user_id"), 10, 64); err == nil && v > 0 {
		uidFilter = v
	}
	list, total, err := h.repo.ListPidSubmissions(c.Request.Context(), id, uidFilter, page, pageSize, c.Query("sort"), c.Query("lang"))
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取提交失败")
		return
	}
	nicks := h.submissionNicknames(c.Request.Context(), list)
	items := make([]gin.H, 0, len(list))
	for _, s := range list {
		item := submissionJSON(s, true, canSeeCancelReason(c, s))
		item["nickname"] = nicks[s.UID] // 所有代码弹窗提交者列昵称优先（前端已按 nickname ∨ username 兜底）
		items = append(items, item)
	}
	ok(c, gin.H{"list": items, "total": total})
}

// MyProblemSubmissions 我在该题的提交记录（自己的结果对自己恒可见）。
func (h *Handlers) MyProblemSubmissions(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, _, _, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	page, pageSize := queryPage(c)
	list, total, err := h.repo.ListPidSubmissions(c.Request.Context(), id, uid, page, pageSize, "", "")
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取提交失败")
		return
	}
	items := make([]gin.H, 0, len(list))
	for _, s := range list {
		items = append(items, submissionJSON(s, true, true)) // 本人列表：取消原因恒可见
	}
	ok(c, gin.H{"list": items, "total": total})
}

// submissionNicknames 批量取列表提交者昵称（「选手」列昵称优先、用户名兜底）：
// uid 一次 $in（条数受页大小约束，有界）；查询失败降级空表，列表不因昵称挂掉。
func (h *Handlers) submissionNicknames(ctx context.Context, list []*repo.Submission) map[int64]string {
	uids := make([]int64, 0, len(list))
	for _, s := range list {
		uids = append(uids, s.UID)
	}
	users, err := h.repo.GetUsersByIDs(ctx, uids)
	if err != nil {
		return map[int64]string{}
	}
	out := make(map[int64]string, len(users))
	for uid, u := range users {
		out[uid] = u.Nickname
	}
	return out
}

// submissionJSON 提交通用序列化。score_cancelled 公开下发（取消成绩的展示口径字段，
// 取消后 score 本身已是 0，无额外泄露）；取消原因仅在「本人 ∨ 提交管理特权」视角附上
// （见 canSeeCancelReason），普通围观者只见「成绩已取消」不见原因。
func submissionJSON(s *repo.Submission, withCode bool, revealCancelReason bool) gin.H {
	m := gin.H{
		"id":            s.ID,
		"user_id":       s.UID,
		"username":      s.Username,
		"problem_id":    s.ProblemID,
		"problem_title": s.ProblemTitle,
		"language":      s.Language,
		"status":        s.Status,
		"time_ms":       s.TimeMS,
		"memory_kb":     s.MemKB,
		"score":         s.Score,
		"error_info":    s.ErrorInfo,
		"created_at":    s.CreatedAt,
		"contest_id":    s.ContestID,
		"exam_id":       s.ExamID,
	}
	if s.ScoreCancelled {
		m["score_cancelled"] = true
		if revealCancelReason {
			m["score_cancelled_reason"] = s.ScoreCancelledReason // 可空：未填原因则前端不渲染原因行
		}
	}
	if s.ContestTitle != "" {
		m["contest_title"] = s.ContestTitle
	}
	if s.ExamTitle != "" {
		m["exam_title"] = s.ExamTitle
	}
	// 逐点进度（v0.98）：判题期瞬态信号与 status 同级公开（轻量计数，非明细——
	// detail 仍与代码同门槛）；终态字段已清，下发省略
	if s.CaseTotal > 0 {
		m["case_done"] = s.CaseDone
		m["case_total"] = s.CaseTotal
	}
	if s.Stage != "" {
		m["stage"] = s.Stage
	}
	if withCode {
		m["code"] = s.Code
		m["detail"] = s.Detail // 测试点明细与代码同门槛（本人/总表/满分解锁）
		if len(s.ObjectiveAnswers) > 0 {
			m["answers"] = s.ObjectiveAnswers // 客观题整卷作答与代码同门槛（v0.9.3）
		}
	}
	if len(s.ObjectiveAnswers) > 0 {
		m["is_objective"] = true
	}
	return m
}

// canSeeCancelReason 取消成绩原因可见性：提交者本人 ∨ 提交管理特权（查看全部 ∨ 取消成绩）。
func canSeeCancelReason(c *gin.Context, s *repo.Submission) bool {
	if uid, _, _, logged := currentUser(c); logged && uid == s.UID {
		return true
	}
	return hasPermAny(c, repo.PermSubmissionViewAll, repo.PermSubmissionScoreCancel)
}

// RejudgeSubmission 重测一条提交（教师级权限）：重置 Pending 交还判题线程池自动重评。
func (h *Handlers) RejudgeSubmission(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "无效的提交 ID")
		return
	}
	// 客观题（v0.9）：判分纯函数，同步重判后直接返回（不走队列）。
	// 已取消成绩的提交拒绝重测（v0.97.29：重测会让作废成绩变相复活），先恢复再重测。
	if s0, serr := h.repo.GetSubmission(c.Request.Context(), id); serr == nil {
		if s0.ScoreCancelled {
			fail(c, http.StatusConflict, "该提交成绩已取消，如需恢复请先恢复成绩")
			return
		}
		if pp, perr := h.repo.GetProblem(c.Request.Context(), s0.ProblemID); perr == nil && pp.IsObjective() {
			if rerr := h.repo.RegradeObjective(c.Request.Context(), id); rerr != nil {
				fail(c, http.StatusInternalServerError, "重测失败")
				return
			}
			ok(c, gin.H{"id": id})
			return
		}
	}
	err = h.repo.RejudgeSubmission(c.Request.Context(), id)
	if errors.Is(err, repo.ErrJudging) {
		fail(c, http.StatusConflict, "该提交正在评测中，稍后再试")
		return
	}
	if errors.Is(err, repo.ErrScoreCancelled) {
		fail(c, http.StatusConflict, "该提交成绩已取消，如需恢复请先恢复成绩")
		return
	}
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "提交不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "重测失败")
		return
	}
	h.wakeJudge()
	ok(c, gin.H{"id": id})
}

// CancelSubmission 取消评测（v0.7.1 两阶段协议）：本人 ∨ submission.view.all。
// Pending 直接终态 Cancelled；Judging 置 CancelRequested，判题循环在测试点之间停止。
// 已出结果的提交返回 409。
func (h *Handlers) CancelSubmission(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	ctx := c.Request.Context()
	s, err := h.repo.GetSubmission(ctx, id)
	if respondRepoErr(c, err, "提交不存在", "读取提交失败") {
		return
	}
	if uid != s.UID && !hasPerm(c, repo.PermSubmissionViewAll) {
		fail(c, http.StatusForbidden, "只能取消自己的提交")
		return
	}
	status, err := h.repo.RequestCancelSubmission(ctx, id)
	if errors.Is(err, repo.ErrNotCancellable) {
		fail(c, http.StatusConflict, "该提交已出结果，无需取消")
		return
	}
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "提交不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "取消失败")
		return
	}
	ok(c, gin.H{"id": id, "status": status})
}

// CancelScoreSubmission 取消成绩（v0.97.29 纪律操作）：把一条已出结果的提交整体作废——
// 得分归零、状态「成绩已取消」，榜单/进度/经验等全站聚合自动剔除；可选原因随详情下发
// 给学生（本人 ∨ 提交管理特权可见）。可逆：RestoreScoreSubmission 原样写回归档结果。
// 与「取消评测」互斥：取消评测只作用于队列态，取消成绩只作用于已出终态的提交。
func (h *Handlers) CancelScoreSubmission(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	_, uname, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body) // 空体/无 reason 合法（原因可选，2026-11-21 拍板）
	reason := []rune(strings.TrimSpace(body.Reason))
	if len(reason) > 200 {
		reason = reason[:200] // rune 截断（同站内文案双闸口径），防超长灌库
	}
	if err := h.repo.CancelScore(c.Request.Context(), id, string(reason), uname); err != nil {
		if errors.Is(err, repo.ErrNoScore) {
			fail(c, http.StatusConflict, "该提交无成绩可取消（未出结果、已自取消或已是取消成绩态）")
			return
		}
		if repo.IsNotFound(err) {
			fail(c, http.StatusNotFound, "提交不存在")
			return
		}
		fail(c, http.StatusInternalServerError, "取消成绩失败")
		return
	}
	ok(c, gin.H{"id": id})
}

// RestoreScoreSubmission 恢复成绩：取消成绩的逆操作，归档的原始判题结果原样写回
// （榜单/进度/经验自动回归；玉不重复发放，首 AC 幂等索引兜底）。
func (h *Handlers) RestoreScoreSubmission(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	if err := h.repo.RestoreScore(c.Request.Context(), id); err != nil {
		if errors.Is(err, repo.ErrNoScore) {
			fail(c, http.StatusConflict, "该提交不在取消成绩状态")
			return
		}
		if repo.IsNotFound(err) {
			fail(c, http.StatusNotFound, "提交不存在")
			return
		}
		fail(c, http.StatusInternalServerError, "恢复成绩失败")
		return
	}
	ok(c, gin.H{"id": id})
}

// RejudgeProblem 按题批量重测（v0.7.1）：本题全部已出结果的提交低优先级重排队，
// 只在判题空闲容量里消化。权限 = submission.rejudge（v0.97.29 自题目编辑权拆出，
// 与单独重测同一位；已取消成绩的提交由 repo 层跳过）。
func (h *Handlers) RejudgeProblem(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	n, err := h.repo.RejudgeProblem(c.Request.Context(), id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "批量重测失败")
		return
	}
	h.wakeJudge()
	ok(c, gin.H{"count": n})
}

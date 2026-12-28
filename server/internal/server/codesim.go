package server

// 代码查重（v0.104.12）：作业 / 场次范围的提交相似度扫描 + AI 代写线索。
// 与导入 / 备份 / 题库整理同款单任务骨架（全站单槽、进行中 409、panic → failed、可取消、
// SSE 进度信号 + 轮询快照）；结果只存进程内存（最近若干个范围、限时过期），不落库、代码不外传。
// 纯计算在 internal/codesim，取数在 repo.CodeSim*；这里只做范围解析、权限与编排。

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/codesim"
	"soj/internal/push"
	"soj/internal/repo"
)

const (
	simResultsCap = 8                // 进程内保留的最近扫描结果数
	simResultTTL  = 30 * time.Minute // 结果过期时间（过期 / 重启后重扫即可，秒级）
	simMaxHistory = 1000             // 最多为多少个学生取风格基线（超出不给「风格偏离」线索）
	simDefaultTh  = 0.5              // 默认相似度阈值
)

// simScope 扫描范围：作业（kind=assignment）或比赛 / 考试（kind=round，round=contest|exam）。
// Threshold 只在启动扫描时随请求体传入，不参与范围标识。
type simScope struct {
	Kind      string  `json:"kind"`
	Round     string  `json:"round,omitempty"`
	ID        int64   `json:"id"`
	Threshold float32 `json:"threshold,omitempty"`
}

func (s simScope) key() string { return fmt.Sprintf("%s:%s:%d", s.Kind, s.Round, s.ID) }

func (s simScope) valid() bool {
	if s.ID <= 0 {
		return false
	}
	return s.Kind == "assignment" || (s.Kind == "round" && (s.Round == repo.KindContest || s.Round == repo.KindExam))
}

// simResolved 解析后的范围：取数过滤、展示信息、开考时间。
type simResolved struct {
	simScope
	Title       string    `json:"title"`
	Students    int       `json:"students"`
	Problems    int       `json:"problems"`
	Submissions int       `json:"submissions"`
	Start       time.Time `json:"start,omitempty"`
	filter      repo.CodeSimFilter
	roundStart  time.Time
}

// simJob 一次查重扫描的全量状态（自身带锁，供轮询快照与取消）。
type simJob struct {
	mu        sync.Mutex
	State     string // running | done | cancelled | failed
	Phase     string // fetch（取数）| scan（比对）
	Done      int
	Total     int
	Scope     simScope
	Res       *codesim.Result
	Err       string
	ByUID     int64
	ByName    string
	StartedAt time.Time
	EndedAt   time.Time
	cancel    context.CancelFunc
}

// 与启动扫描使用同一锁顺序。完成时间与结果一起发布，避免先读到时间为零的过期缓存。
func (h *Handlers) finishSim(j *simJob, state, errMsg string, out *codesim.Result) {
	h.simMu.Lock()
	j.mu.Lock()
	if j.State != "running" {
		j.mu.Unlock()
		h.simMu.Unlock()
		return
	}
	j.State, j.Err, j.EndedAt, j.Res = state, errMsg, time.Now(), out
	if state == "done" {
		h.simPutCacheLocked(j.Scope.key(), j)
	}
	done, total := j.Done, j.Total
	j.mu.Unlock()
	h.simMu.Unlock()
	j.notify(state, done, total)
}

// 进度只推送给发起人，其他管理者按范围读取快照。
func (j *simJob) notify(state string, done, total int) {
	push.ToUser(j.ByUID, push.TopicTask, taskEvent{Job: "similarity", State: state, Done: done, Total: total})
}

func (j *simJob) progress(phase string, done, total int) {
	j.mu.Lock()
	if phase != "" {
		j.Phase = phase
	}
	j.Done, j.Total = done, total
	j.mu.Unlock()
	j.notify("running", done, total)
}

func (j *simJob) snapshot() gin.H {
	j.mu.Lock()
	defer j.mu.Unlock()
	return gin.H{
		"state": j.State, "phase": j.Phase, "done": j.Done, "total": j.Total,
		"error": j.Err, "scope": j.Scope, "by": j.ByName,
		"started_at": j.StartedAt, "ended_at": j.EndedAt,
	}
}

func (j *simJob) running() bool {
	return j.state() == "running"
}

func (j *simJob) state() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.State
}

// ---- 结果缓存（进程内：最近 simResultsCap 个范围，simResultTTL 过期） ----

func (h *Handlers) simPutCacheLocked(key string, job *simJob) {
	if h.simCache == nil {
		h.simCache = map[string]*simJob{}
	}
	// 先清过期，再按完成时间淘汰最旧的
	for k, v := range h.simCache {
		if time.Since(v.EndedAt) > simResultTTL {
			delete(h.simCache, k)
		}
	}
	delete(h.simCache, key) // 同一范围重扫只替换旧结果
	for len(h.simCache) >= simResultsCap {
		oldest := ""
		for k, v := range h.simCache {
			if oldest == "" || v.EndedAt.Before(h.simCache[oldest].EndedAt) {
				oldest = k
			}
		}
		delete(h.simCache, oldest)
	}
	h.simCache[key] = job
}

// simGetCache 取某范围的最近一次结果；没有或已过期返回 nil。
func (h *Handlers) simGetCache(key string) *simJob {
	h.simMu.Lock()
	defer h.simMu.Unlock()
	job := h.simCache[key]
	if job == nil || time.Since(job.EndedAt) > simResultTTL {
		return nil
	}
	return job
}

// ---- 范围解析与权限 ----

// simScopeOf 解析范围参数并校验权限：作业 = 作业所在班级的管理权（与作业页「作业管理」卡同口径）；
// 比赛 / 考试 = 组织者或 root（与「重测本场」同口径）。
// 只有范围统计和启动扫描需要展开班级成员，轮询、取消和读取结果只校验管理权。
func (h *Handlers) simScopeOf(c *gin.Context, withCandidates bool) (*simResolved, bool) {
	var s simScope
	if c.Request.Method == http.MethodPost {
		if err := c.ShouldBindJSON(&s); err != nil {
			fail(c, http.StatusBadRequest, "范围参数不合法")
			return nil, false
		}
	} else {
		s.Kind, s.Round = c.Query("kind"), c.Query("round")
		s.ID, _ = strconv.ParseInt(c.Query("id"), 10, 64)
	}
	if !s.valid() {
		fail(c, http.StatusBadRequest, "范围参数不合法")
		return nil, false
	}
	ctx := c.Request.Context()
	res := &simResolved{simScope: s}
	switch s.Kind {
	case "assignment":
		a, err := h.repo.GetAssignment(ctx, s.ID)
		if repo.IsNotFound(err) {
			fail(c, http.StatusNotFound, "作业不存在")
			return nil, false
		}
		if err != nil {
			fail(c, http.StatusInternalServerError, "读取作业失败")
			return nil, false
		}
		cl, err := h.repo.GetClass(ctx, a.ClassID)
		if err != nil || !h.classManageable(c, cl) {
			fail(c, http.StatusForbidden, "只有班级管理员可以查重")
			return nil, false
		}
		res.Title = a.Title
		if !withCandidates {
			return res, true
		}
		uids, err := h.repo.ClassMemberIDs(ctx, a.ClassID)
		if err != nil {
			fail(c, http.StatusInternalServerError, "读取班级成员失败")
			return nil, false
		}
		res.filter = repo.CodeSimFilter{UIDs: uids, PIDs: a.Problems, PublishedOnly: true}
	case "round":
		ct, err := h.repo.GetRound(ctx, s.Round, s.ID)
		if repo.IsNotFound(err) {
			fail(c, http.StatusNotFound, "比赛或考试不存在")
			return nil, false
		}
		if err != nil {
			fail(c, http.StatusInternalServerError, "读取比赛或考试失败")
			return nil, false
		}
		uid, _, role, _ := currentUser(c)
		if !(uid == ct.CreatedBy || role == repo.RoleRoot) {
			fail(c, http.StatusForbidden, "只有组织者可以查重")
			return nil, false
		}
		res.Title = ct.Title
		res.filter = repo.CodeSimFilter{RoundKind: s.Round, RoundID: s.ID}
		res.roundStart, res.Start = ct.Start, ct.Start
	}
	return res, true
}

// ---- 路由 ----

// SimScope GET /api/similarity/scope?kind=&round=&id=：范围摘要（标题、人数、题数、提交数、是否已有结果）。
func (h *Handlers) SimScope(c *gin.Context) {
	res, good := h.simScopeOf(c, true)
	if !good {
		return
	}
	stubs, err := h.repo.CodeSimStubs(c.Request.Context(), res.filter)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取提交失败")
		return
	}
	uids, pids := map[int64]bool{}, map[int64]bool{}
	for _, s := range stubs {
		uids[s.UID], pids[s.ProblemID] = true, true
	}
	res.Students, res.Problems, res.Submissions = len(uids), len(pids), len(stubs)
	cached := h.simGetCache(res.key()) != nil
	ok(c, gin.H{
		"kind": res.Kind, "round": res.Round, "id": res.ID, "title": res.Title,
		"students": res.Students, "problems": res.Problems, "submissions": res.Submissions,
		"start": res.Start, "cached": cached,
	})
}

// SimScan POST /api/similarity/scan {kind, round?, id, threshold?}：启动扫描（全站单任务，进行中 409）。
func (h *Handlers) SimScan(c *gin.Context) {
	res, good := h.simScopeOf(c, true)
	if !good {
		return
	}
	threshold := res.Threshold
	if threshold < 0.3 || threshold > 0.9 {
		threshold = simDefaultTh
	}
	res.simScope.Threshold = 0
	uid, name, _, _ := currentUser(c)

	h.simMu.Lock()
	if h.simTask != nil && h.simTask.running() {
		h.simMu.Unlock()
		fail(c, http.StatusConflict, "已有查重任务进行中，请等待完成或先取消")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &simJob{State: "running", Phase: "fetch", Scope: res.simScope, ByUID: uid, ByName: name, StartedAt: time.Now(), cancel: cancel}
	h.simTask = job
	h.simMu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				h.finishSim(job, "failed", fmt.Sprintf("查重任务异常: %v", r), nil)
			}
		}()
		out, err := h.runSimScan(ctx, job, res, threshold)
		switch {
		case ctx.Err() != nil:
			h.finishSim(job, "cancelled", "", nil)
		case err != nil:
			h.finishSim(job, "failed", err.Error(), nil)
		default:
			h.finishSim(job, "done", "", out)
		}
	}()
	ok(c, gin.H{"started": true})
}

// runSimScan 扫描主体：取候选 → 选代表提交 → 批量取码解析 → 历史基线 → 比对与线索。
func (h *Handlers) runSimScan(ctx context.Context, job *simJob, res *simResolved, threshold float32) (*codesim.Result, error) {
	stubs, err := h.repo.CodeSimStubs(ctx, res.filter)
	if err != nil {
		return nil, simFetchErr(err)
	}
	cs := make([]codesim.Stub, 0, len(stubs))
	for _, s := range stubs {
		cs = append(cs, codesim.Stub{SID: s.ID, UID: s.UID, PID: s.ProblemID, Uname: s.Username, Lang: s.Language, Status: s.Status, At: s.CreatedAt})
	}
	reps := codesim.PickReps(cs)
	if len(reps) > codesim.MaxReps {
		return nil, fmt.Errorf("范围过大：代表提交 %d 份超过上限 %d，请缩小范围", len(reps), codesim.MaxReps)
	}
	// 展示名用昵称（老师认人靠昵称，提交上冗余的是登录名）；取不到就沿用登录名，不让扫描失败
	seen := map[int64]bool{}
	uids := make([]int64, 0, len(reps))
	for _, r := range reps {
		if !seen[r.UID] {
			seen[r.UID] = true
			uids = append(uids, r.UID)
		}
	}
	if users, err := h.repo.GetUsersByIDs(ctx, uids); err == nil {
		for i := range reps {
			if u := users[reps[i].UID]; u != nil && u.Nickname != "" {
				reps[i].Uname = u.Nickname
			}
		}
	}
	need := make([]int64, 0, 2*len(reps))
	for _, r := range reps {
		need = append(need, r.SID)
		if r.PrevSID != 0 {
			need = append(need, r.PrevSID)
		}
	}
	// 进度：取候选 1 + 取码 1 + 每个学生一次基线 + 比对 1（人数按代表提交涉及的学生数封顶）
	total := 3 + min(len(uids), simMaxHistory)
	job.progress("fetch", 1, total)
	docs, err := h.repo.CodeSimCodes(ctx, need)
	if err != nil {
		return nil, simFetchErr(err)
	}
	byID := make(map[int64]*repo.Submission, len(docs))
	for _, d := range docs {
		byID[d.ID] = d
	}
	prev := map[int64]codesim.PrevInfo{}
	earliest := map[int64]time.Time{}
	langs := map[int64]map[string]bool{}
	for i := range reps {
		s := byID[reps[i].SID]
		if s == nil {
			continue
		}
		reps[i].Doc = codesim.Parse(s.Language, s.Code)
		if t, seen := earliest[reps[i].UID]; !seen || s.CreatedAt.Before(t) {
			earliest[reps[i].UID] = s.CreatedAt
		}
		if reps[i].Doc != nil {
			if langs[reps[i].UID] == nil {
				langs[reps[i].UID] = map[string]bool{}
			}
			langs[reps[i].UID][reps[i].Doc.Lang] = true
		}
		if reps[i].PrevSID != 0 {
			if p := byID[reps[i].PrevSID]; p != nil {
				prev[reps[i].PrevSID] = codesim.PrevInfo{At: p.CreatedAt, Doc: codesim.Parse(p.Language, p.Code)}
			}
		}
	}
	if codesim.OverLimit(reps) {
		return nil, errors.New("范围过大：代码量超过查重上限，请缩小范围")
	}
	job.progress("fetch", 2, total)

	history := map[int64][]*codesim.Doc{}
	if len(earliest) <= simMaxHistory {
		uids := make([]int64, 0, len(earliest))
		for uid := range earliest {
			uids = append(uids, uid)
		}
		sort.Slice(uids, func(a, b int) bool { return uids[a] < uids[b] })
		total = 3 + len(uids)
		for n, uid := range uids {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			var ls []string
			for l := range langs[uid] {
				ls = append(ls, l)
			}
			sort.Strings(ls)
			hs, err := h.repo.CodeSimHistory(ctx, uid, ls, earliest[uid])
			if err != nil {
				return nil, simFetchErr(err)
			}
			for _, s := range hs {
				if d := codesim.Parse(s.Language, s.Code); d != nil {
					history[uid] = append(history[uid], d)
				}
			}
			job.progress("fetch", 3+n, total)
		}
	}
	job.progress("scan", total-1, total)
	out := codesim.Scan(codesim.ScanInput{Reps: reps, Prev: prev, History: history, RoundStart: res.roundStart, Threshold: threshold})
	out.Stats.Submissions = len(stubs)
	return &out, nil
}

// simFetchErr 取数错误的用户可读文案。
func simFetchErr(err error) error {
	if errors.Is(err, repo.ErrCodeSimTooMany) {
		return errors.New("范围过大：范围内提交数超过查重上限，请缩小范围")
	}
	return errors.New("读取提交失败")
}

// SimScanStatus GET /api/similarity/scan/status?kind=&round=&id=：进度快照（无任务 = idle）。
func (h *Handlers) SimScanStatus(c *gin.Context) {
	s, good := h.simScopeOf(c, false)
	if !good {
		return
	}
	h.simMu.Lock()
	job := h.simTask
	h.simMu.Unlock()
	if job != nil && job.Scope.key() == s.key() && job.state() != "done" {
		ok(c, job.snapshot())
		return
	}
	if h.simGetCache(s.key()) != nil {
		ok(c, gin.H{"state": "done", "cached": true})
		return
	}
	ok(c, gin.H{"state": "idle"})
}

// SimScanResult GET /api/similarity/scan/result?kind=&round=&id=&min=：最近一次结果（按 min 过滤相似对）。
// 只下发被相似对 / 相似组 / 线索行引用到的代表提交，下标重排。
func (h *Handlers) SimScanResult(c *gin.Context) {
	res, good := h.simScopeOf(c, false)
	if !good {
		return
	}
	job := h.simGetCache(res.key())
	if job == nil || job.Res == nil {
		fail(c, http.StatusNotFound, "尚未扫描或结果已过期，请重新扫描")
		return
	}
	minSim := float32(simDefaultTh)
	if v, err := strconv.ParseFloat(c.Query("min"), 64); err == nil && v >= 0.3 && v <= 0.9 {
		minSim = float32(v)
	}
	src := job.Res
	used := map[int32]bool{}
	// 无匹配、仅有线索和阈值滤空都是正常结果，所有列表始终编码为数组。
	pairs := []codesim.PairOut{}
	for _, p := range src.Pairs {
		if p.Sim >= minSim {
			pairs = append(pairs, p)
			used[p.A], used[p.B] = true, true
		}
	}
	groups := codesim.GroupsForPairs(src.Reps, pairs)
	// 「同源组」线索按过滤后的组重算（扫描按最低阈值算线索，直接下发会与当前阈值下的相似组对不上）：
	// 不在 ≥3 人组里的去掉这条线索（线索清空的行整行不列），在的按新人数重写
	sizeOf := make(map[int32]int, len(groups))
	for _, g := range groups {
		for _, m := range g.Members {
			sizeOf[m] = len(g.Members)
		}
	}
	signals := []codesim.SignalRow{}
	for _, row := range src.Signals {
		hs := make([]codesim.Hint, 0, len(row.Hints)+1)
		for _, h := range row.Hints {
			if h.Code != "group" {
				hs = append(hs, h)
			}
		}
		if gh, ok := codesim.GroupHint(sizeOf[row.Rep]); ok {
			i := len(hs) // 仍排在「连续速通」之前，与扫描时的线索顺序一致
			for j, h := range hs {
				if h.Code == "streak" {
					i = j
					break
				}
			}
			hs = append(hs, codesim.Hint{})
			copy(hs[i+1:], hs[i:])
			hs[i] = gh
		}
		if len(hs) == 0 {
			continue
		}
		signals = append(signals, codesim.SignalRow{Rep: row.Rep, Hints: hs})
	}
	sort.Slice(signals, func(a, b int) bool {
		if len(signals[a].Hints) != len(signals[b].Hints) {
			return len(signals[a].Hints) > len(signals[b].Hints)
		}
		return signals[a].Rep < signals[b].Rep
	})
	for i := range signals {
		used[signals[i].Rep] = true
	}
	index := make(map[int32]int32, len(used))
	reps := make([]codesim.ScanRep, 0, len(used))
	remap := func(i int32) int32 {
		if v, ok := index[i]; ok {
			return v
		}
		v := int32(len(reps))
		index[i] = v
		reps = append(reps, src.Reps[i])
		return v
	}
	for i := range pairs {
		pairs[i].A, pairs[i].B = remap(pairs[i].A), remap(pairs[i].B)
	}
	for i := range groups {
		for x := range groups[i].Members {
			groups[i].Members[x] = remap(groups[i].Members[x])
		}
	}
	for i := range signals {
		signals[i].Rep = remap(signals[i].Rep)
	}
	stats := src.Stats
	stats.Pairs, stats.Groups, stats.Signals = len(pairs), len(groups), len(signals)
	ok(c, gin.H{"reps": reps, "pairs": pairs, "groups": groups, "signals": signals, "stats": stats, "threshold": minSim})
}

// SimPair GET /api/similarity/pair?kind=&round=&id=&a=&b=：对照弹窗取两份代码（原文 + 改名文本）与比对结果。
// 只认本次结果里的代表提交（或某份代表提交的「同题上一份」），其它提交号一律 404。
// b 缺省（=0）时只取 a 一份、不带比对结果（线索弹窗看代码用）。
func (h *Handlers) SimPair(c *gin.Context) {
	res, good := h.simScopeOf(c, false)
	if !good {
		return
	}
	job := h.simGetCache(res.key())
	if job == nil || job.Res == nil {
		fail(c, http.StatusNotFound, "尚未扫描或结果已过期，请重新扫描")
		return
	}
	a, _ := strconv.ParseInt(c.Query("a"), 10, 64)
	b, _ := strconv.ParseInt(c.Query("b"), 10, 64)
	allowed := map[int64]bool{}
	for _, r := range job.Res.Reps {
		allowed[r.SID] = true
		if r.PrevSID != 0 {
			allowed[r.PrevSID] = true
		}
	}
	if !allowed[a] || (b != 0 && (!allowed[b] || a == b)) {
		fail(c, http.StatusNotFound, "提交不在本次查重范围内")
		return
	}
	ids := []int64{a}
	if b != 0 {
		ids = append(ids, b)
	}
	docs, err := h.repo.CodeSimCodes(c.Request.Context(), ids)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取提交失败")
		return
	}
	// 展示名昵称优先（与扫描结果里的名字同口径）
	uids := make([]int64, 0, len(docs))
	for _, s := range docs {
		uids = append(uids, s.UID)
	}
	users, _ := h.repo.GetUsersByIDs(c.Request.Context(), uids)
	side := func(id int64) gin.H {
		for _, s := range docs {
			if s.ID != id {
				continue
			}
			renamed, lines, name := "", int32(0), s.Username
			if u := users[s.UID]; u != nil && u.Nickname != "" {
				name = u.Nickname
			}
			if d := codesim.Parse(s.Language, s.Code); d != nil {
				renamed, lines = d.Renamed(), d.Lines
			}
			return gin.H{"sid": s.ID, "uid": s.UID, "uname": name, "lang": s.Language, "status": s.Status,
				"at": s.CreatedAt, "code": s.Code, "renamed": renamed, "lines": lines, "score_cancelled": s.ScoreCancelled}
		}
		return nil
	}
	sa := side(a)
	if sa == nil {
		fail(c, http.StatusNotFound, "提交不存在")
		return
	}
	if b == 0 {
		ok(c, gin.H{"a": sa})
		return
	}
	sb := side(b)
	if sb == nil {
		fail(c, http.StatusNotFound, "提交不存在")
		return
	}
	var m codesim.Match
	if x, y := codesim.Parse(sa["lang"].(string), sa["code"].(string)), codesim.Parse(sb["lang"].(string), sb["code"].(string)); x != nil && y != nil {
		m, _ = codesim.Compare(x, y)
	}
	ok(c, gin.H{"a": sa, "b": sb, "match": m})
}

// SimScanCancel POST /api/similarity/scan/cancel：只取消当前管理范围内进行中的扫描。
func (h *Handlers) SimScanCancel(c *gin.Context) {
	s, good := h.simScopeOf(c, false)
	if !good {
		return
	}
	h.simMu.Lock()
	job := h.simTask
	h.simMu.Unlock()
	requested := job != nil && job.Scope.key() == s.key() && job.running()
	if requested {
		job.cancel()
	}
	ok(c, gin.H{"cancel_requested": requested})
}

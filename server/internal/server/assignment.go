package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

// assignmentAccessible 作业仅本班成员与班级管理员/root 可见；持 class.view.all
// 位者只读透视（v0.97.20 实现追平权限目录文案：详情对透视者放行，管理操作仍在
// classManageable 闸后）。
func (h *Handlers) assignmentAccessible(c *gin.Context, ctx context.Context, classID, uid int64, role string, logged bool) bool {
	if !logged {
		return false
	}
	if role == repo.RoleRoot || hasPerm(c, repo.PermClassViewAll) {
		return true
	}
	member, _ := h.repo.IsMember(ctx, classID, uid)
	return member
}

// CreateAssignment 创建作业（班级管理员）。
func (h *Handlers) CreateAssignment(c *gin.Context) {
	classID, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		Title      string   `json:"title" binding:"required"`
		Intro      string   `json:"intro"`
		ProblemIDs *[]int64 `json:"problem_ids"` // v0.7.3 创建即选题（可选，对齐比赛/考试形状）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "作业名称不能为空")
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), classID)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	}
	if err != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可布置作业")
		return
	}
	a, err := h.repo.CreateAssignment(c.Request.Context(), classID, req.Title, req.Intro)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建作业失败")
		return
	}
	if req.ProblemIDs != nil {
		if err := h.repo.SetAssignmentProblems(c.Request.Context(), a.ID, sanitizePids(*req.ProblemIDs)); err != nil {
			fail(c, http.StatusInternalServerError, "作业已创建，但题目清单保存失败")
			return
		}
	}
	go h.notifyAssignmentCreated(classID, a.ID, a.Title) // 发布通知扇出（v0.24）：失败不阻塞创建
	ok(c, gin.H{"id": a.ID, "title": a.Title})
}

// sanitizePids 题目 ID 清单去重保序、剔除非法值。
func sanitizePids(pids []int64) []int64 {
	out := make([]int64, 0, len(pids))
	seen := map[int64]bool{}
	for _, pid := range pids {
		if pid > 0 && !seen[pid] {
			seen[pid] = true
			out = append(out, pid)
		}
	}
	return out
}

// UpdateAssignment 编辑作业名称/说明（班级管理员/root，v0.7）。
func (h *Handlers) UpdateAssignment(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		Title      *string  `json:"title"`
		Intro      *string  `json:"intro"`
		ProblemIDs *[]int64 `json:"problem_ids"` // v0.7.3 对齐比赛/考试 PATCH 形状
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	ctx := c.Request.Context()
	a, err := h.repo.GetAssignment(ctx, id)
	if respondRepoErr(c, err, "作业不存在", "读取作业失败") {
		return
	}
	cl, cerr := h.repo.GetClass(ctx, a.ClassID)
	if cerr != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可编辑作业")
		return
	}
	var patch repo.AssignmentPatch
	if req.Title != nil {
		title := trimTo(*req.Title, 64)
		if title == "" {
			fail(c, http.StatusBadRequest, "作业名称不能为空")
			return
		}
		patch.Title = &title
	}
	if req.Intro != nil {
		if len(*req.Intro) > maxStatementSize {
			fail(c, http.StatusBadRequest, "作业说明过长（上限 256KB）")
			return
		}
		patch.Intro = req.Intro
	}
	if req.ProblemIDs != nil {
		problems := sanitizePids(*req.ProblemIDs)
		patch.Problems = &problems
	}
	if patch.Empty() {
		fail(c, http.StatusBadRequest, "没有需要更新的字段")
		return
	}
	if err := h.repo.UpdateAssignment(ctx, id, patch); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	ok(c, gin.H{"updated": id})
}

// ListClassAssignments 班级作业列表；非本班成员返回空列表。
func (h *Handlers) ListClassAssignments(c *gin.Context) {
	classID, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, _, role, logged := currentUser(c)
	accessible := h.assignmentAccessible(c, c.Request.Context(), classID, uid, role, logged)
	if !accessible {
		ok(c, gin.H{"visible": false, "list": []gin.H{}})
		return
	}
	list, err := h.repo.ListAssignments(c.Request.Context(), classID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取作业失败")
		return
	}
	ctx := c.Request.Context()
	// 跨作业一次统计当前用户的公开最高分，题量与详情使用同一可见性规则。
	var ids []int64
	for _, a := range list {
		ids = append(ids, a.Problems...)
	}
	ids = sanitizePids(ids)
	var best map[int64]repo.UserBestStatus
	var summaries map[int64]*repo.ProblemSummary
	var locks map[int64]*contestLock
	if len(ids) > 0 {
		var scoreErr, problemErr, lockErr error
		concurrently(
			func() { best, scoreErr = h.repo.UserBestStatuses(ctx, uid, ids) },
			func() { summaries, problemErr = h.repo.ProblemSummariesByIDs(ctx, ids) },
			func() { locks, lockErr = h.loadLockMap(ctx, uid, role) },
		)
		if scoreErr != nil || problemErr != nil || lockErr != nil {
			fail(c, http.StatusInternalServerError, "读取作业进度失败")
			return
		}
	}
	items := make([]gin.H, 0, len(list))
	for _, a := range list {
		total, solved := 0, 0
		for _, pid := range a.Problems {
			if !assignmentProblemVisible(summaries[pid], locks[pid]) {
				continue
			}
			total++
			if best[pid].Score >= 100 {
				solved++
			}
		}
		items = append(items, gin.H{
			"id": a.ID, "title": a.Title, "intro": a.Intro, "intro_html": a.IntroHtml, // 渲染缓存（v0.30）
			"problem_count": total, "created_at": a.CreatedAt, "solved": solved,
		})
	}
	ok(c, gin.H{"visible": true, "list": items})
}

func assignmentProblemVisible(p *repo.ProblemSummary, lock *contestLock) bool {
	return p != nil && !p.Hidden && (lock == nil || lock.Phase == "running")
}

// SetAssignmentProblems 整体保存作业题目清单（顺序即展示顺序）。
// 「调整题目」弹窗一次保存增删与拖动排序；pids 为最终清单。
func (h *Handlers) SetAssignmentProblems(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		Pids []int64 `json:"pids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	ctx := c.Request.Context()
	a, err := h.repo.GetAssignment(ctx, id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "作业不存在")
		return
	}
	cl, cerr := h.repo.GetClass(ctx, a.ClassID)
	if cerr != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可调整作业题目")
		return
	}
	// 去重并保持给定顺序
	seen := map[int64]bool{}
	pids := make([]int64, 0, len(req.Pids))
	for _, pid := range req.Pids {
		if pid > 0 && !seen[pid] {
			seen[pid] = true
			pids = append(pids, pid)
		}
	}
	if err := h.repo.SetAssignmentProblems(ctx, id, pids); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	ok(c, gin.H{"count": len(pids)})
}

// GetAssignmentDetail 作业详情（题目清单按视角带锁题信息）。
func (h *Handlers) GetAssignmentDetail(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, _, role, logged := currentUser(c)
	ctx := c.Request.Context()
	a, err := h.repo.GetAssignment(ctx, id)
	if respondRepoErr(c, err, "作业不存在", "读取作业失败") {
		return
	}
	if !h.assignmentAccessible(c, ctx, a.ClassID, uid, role, logged) {
		fail(c, http.StatusForbidden, "加入班级后才能查看作业")
		return
	}
	manage := false
	className := ""
	cl, err := h.repo.GetClass(ctx, a.ClassID)
	if err == nil {
		manage = h.classManageable(c, cl)
		className = cl.Name // 面包屑（v0.77）：作业详情/做题页头部「班级 >>> 作业」首段
	}

	lockMap, err := h.loadLockMap(ctx, uid, role)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return
	}
	now := time.Now()
	// 普通题状态按题库口径（仅公开态提交）；轮次来源题用本场次原始提交，
	// 以便关闭「赛时隐藏成绩」时显示实时状态。
	bestPub := map[int64]repo.UserBestStatus{}
	if logged {
		if best, err := h.repo.UserBestStatuses(ctx, uid, a.Problems); err == nil {
			bestPub = best
		}
	}
	type roundSubs struct {
		submitted map[int64]bool
		best      map[int64]repo.UserBestStatus
	}
	rawRounds := map[string]*roundSubs{}
	loadRaw := func(lk *contestLock) *roundSubs {
		key := lk.Kind + ":" + strconv.FormatInt(lk.RefID, 10)
		if rs, ok := rawRounds[key]; ok {
			return rs
		}
		rs := &roundSubs{submitted: map[int64]bool{}, best: map[int64]repo.UserBestStatus{}}
		if logged {
			if subs, err := h.repo.RoundSubmissionStubs(ctx, lk.Kind, lk.RefID, uid); err == nil {
				for _, sub := range subs {
					rs.submitted[sub.ProblemID] = true
					if old, ok := rs.best[sub.ProblemID]; !ok || sub.Score > old.Score {
						rs.best[sub.ProblemID] = repo.UserBestStatus{Status: sub.Status, Score: sub.Score}
					}
				}
			}
		}
		rawRounds[key] = rs
		return rs
	}
	// 题目摘要一次批量取（v0.37：原逐题 GetProblem 读整文档——题面 statement 双份
	// 256KB × 题数，20 题作业 MB 级 DB 传输；摘要投影只要 title/difficulty/hidden/tags）
	summaries, sumErr := h.repo.ProblemSummariesByIDs(ctx, a.Problems)
	if sumErr != nil {
		summaries = map[int64]*repo.ProblemSummary{} // 批量失败按「全部缺项」处理（与原逐题失败跳过同级）
	}
	problems := make([]gin.H, 0, len(a.Problems))
	for _, pid := range a.Problems {
		lk := lockMap[pid]
		p := summaries[pid]
		if !assignmentProblemVisible(p, lk) {
			continue
		}
		item := gin.H{"id": p.ID, "title": p.Title, "difficulty": p.Difficulty}
		resultHidden := false
		if lk != nil {
			if lk.Kind == repo.KindExam {
				item["exam_id"] = lk.RefID
			} else {
				item["contest_id"] = lk.RefID
			}
			r := lk.Round
			resultHidden = !manage && !r.Published &&
				!(r.Status(now) == "running" && !r.HideDuring)
		}
		if resultHidden || (lk != nil && lk.Round.HideMeta && !hasPerm(c, repo.PermProblemViewAll) && uid != lk.Round.CreatedBy) {
			delete(item, "difficulty")
		}
		item["result_hidden"] = resultHidden
		if logged {
			var st repo.UserBestStatus
			var has bool
			submitted := false
			if lk != nil {
				rs := loadRaw(lk)
				submitted = rs.submitted[pid]
				st, has = rs.best[pid]
			} else {
				st, has = bestPub[pid]
				submitted = has
			}
			item["submitted"] = submitted
			if !resultHidden && has {
				item["status"] = st.Status
				item["my_score"] = st.Score
			}
		}
		if _, visible := item["difficulty"]; visible {
			item["tags"] = orEmptyInt64(p.Tags)
		}
		problems = append(problems, item)
	}
	if stats, err := h.repo.ListProblemStats(ctx, a.Problems); err == nil {
		for _, it := range problems {
			if it["result_hidden"] == true {
				continue
			}
			st := stats[it["id"].(int64)]
			it["submit_count"] = st.Total
			it["accepted_count"] = st.Accepted
		}
	}
	// 收藏星（v0.89 收藏铺开）：观察者个人行为，赛时遮罩不影响照常下发
	if logged {
		if favs, err := h.repo.FavoritePIDs(ctx, uid, a.Problems); err == nil {
			for _, it := range problems {
				if favs[it["id"].(int64)] {
					it["favorite"] = true
				}
			}
		}
	}
	resp := gin.H{
		"id": a.ID, "class_id": a.ClassID, "class_name": className, "title": a.Title, "created_at": a.CreatedAt, "intro": a.Intro, "intro_html": a.IntroHtml,
		"problems": problems, "manageable": manage,
	}
	// 管理员调整题目用完整清单：含赛前/隐藏期/主题库隐藏题，避免保存时悄悄丢失。
	if manage {
		edit := make([]gin.H, 0, len(a.Problems))
		for _, pid := range a.Problems {
			item := gin.H{"id": pid, "title": ""}
			if p := summaries[pid]; p != nil {
				item["title"] = p.Title
				item["hidden"] = p.Hidden
			}
			edit = append(edit, item)
		}
		resp["edit_problems"] = edit
	}
	ok(c, resp)
}

// DeleteAssignment 删除作业。
func (h *Handlers) DeleteAssignment(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	a, err := h.repo.GetAssignment(c.Request.Context(), id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "作业不存在")
		return
	}
	cl, cerr := h.repo.GetClass(c.Request.Context(), a.ClassID)
	if cerr != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可删除作业")
		return
	}
	if err := h.repo.DeleteAssignment(c.Request.Context(), id); err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	ok(c, gin.H{"deleted": id})
}

// AddAssignmentProblem 向作业添加题目。
func (h *Handlers) AddAssignmentProblem(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		ProblemID int64 `json:"problem_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数不完整")
		return
	}
	ctx := c.Request.Context()
	a, err := h.repo.GetAssignment(ctx, id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "作业不存在")
		return
	}
	cl, cerr := h.repo.GetClass(ctx, a.ClassID)
	if cerr != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可编辑作业")
		return
	}
	if _, err := h.repo.GetProblem(ctx, req.ProblemID); repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "题目不存在")
		return
	}
	if err := h.repo.AddAssignmentProblem(ctx, id, req.ProblemID); err != nil {
		fail(c, http.StatusInternalServerError, "添加失败")
		return
	}
	ok(c, gin.H{"added": req.ProblemID})
}

// RemoveAssignmentProblem 从作业移除题目。
func (h *Handlers) RemoveAssignmentProblem(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	pid, okPID := parseID(c, "pid")
	if !okPID {
		return
	}
	a, err := h.repo.GetAssignment(c.Request.Context(), id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "作业不存在")
		return
	}
	cl, cerr := h.repo.GetClass(c.Request.Context(), a.ClassID)
	if cerr != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可编辑作业")
		return
	}
	if err := h.repo.RemoveAssignmentProblem(c.Request.Context(), id, pid); err != nil {
		fail(c, http.StatusInternalServerError, "移除失败")
		return
	}
	ok(c, gin.H{"removed": pid})
}

// AssignmentProgress 作业完成情况（成绩表数据源）：
// 班级管理员/root ∨ 持「查看班级作业成绩表」权限位（assignment.score.view，default 默认
// 开启）→ 本班全部学生在各题的提交次数 / 最高分 / 是否通过；否则只返回自己一行。
// 他人提交代码的查看门槛（submission.view.user / 该题满分）不受此位影响。
func (h *Handlers) AssignmentProgress(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, _, role, logged := currentUser(c)
	ctx := c.Request.Context()
	a, err := h.repo.GetAssignment(ctx, id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "作业不存在")
		return
	}
	if !h.assignmentAccessible(c, ctx, a.ClassID, uid, role, logged) {
		fail(c, http.StatusForbidden, "加入班级后才能查看")
		return
	}
	cl, cerr := h.repo.GetClass(ctx, a.ClassID)
	if cerr != nil {
		fail(c, http.StatusInternalServerError, "读取班级失败")
		return
	}
	manage := h.classManageable(c, cl)

	uids := make([]int64, 0, 8)
	if manage || hasPerm(c, repo.PermAssignmentScoreView) {
		members, err := h.repo.ListMembers(ctx, a.ClassID)
		if err != nil {
			fail(c, http.StatusInternalServerError, "读取成员失败")
			return
		}
		for _, m := range members {
			uids = append(uids, m.UID)
		}
	} else {
		// 学生视角：只统计自己（用于「我的完成进度」）
		uids = append(uids, uid)
	}
	rows, err := h.repo.AssignmentProgress(ctx, a, uids)
	if err != nil {
		fail(c, http.StatusInternalServerError, "统计失败")
		return
	}
	levels := h.levelMapFor(ctx, uids) // 失败为 nil，行内省略等级（取数在内部并发，传请求 ctx 而不是 gin.Context）
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		probs := make([]gin.H, 0, len(a.Problems))
		for _, pid := range a.Problems {
			cell := r.Cells[pid]
			if cell == nil {
				probs = append(probs, gin.H{"pid": pid, "tries": 0, "best": 0, "errors": 0, "solved": false})
				continue
			}
			probs = append(probs, gin.H{
				"pid": pid, "tries": cell.Tries, "best": cell.Best,
				"errors": cell.Errors, "solved": cell.Solved,
			})
		}
		item := gin.H{
			"uid": r.UID, "username": r.Username, "nickname": r.Nickname,
			"attempted": r.Attempt, "solved": r.Solved,
			"total": r.Total, "rank": r.Rank, "problems": probs,
		}
		if levels != nil {
			item["level"] = levels[r.UID]
		}
		items = append(items, item)
	}
	ok(c, items)
}

// AssignmentUserSubmissions 查看指定用户在某作业某题的全部公开提交（含代码与测试点明细）。
// 门槛：班级管理员/root ∨「查看用户提交明细」权限位；题目可为普通题或比赛/考试来源，
// 统计口径与 AssignmentProgress 一致（published=true，不按轮次过滤）。
func (h *Handlers) AssignmentUserSubmissions(c *gin.Context) {
	_, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	pid, okPID := parseID(c, "pid")
	if !okPID {
		return
	}
	targetUID := int64(atoiDefault(c.Query("uid"), 0))
	if targetUID <= 0 {
		fail(c, http.StatusBadRequest, "缺少 uid 参数")
		return
	}
	if !h.allowAssignmentInspection(c, id, pid, targetUID) {
		return
	}
	subs, err := h.repo.UserProblemSubmissions(c.Request.Context(), targetUID, pid)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取提交失败")
		return
	}
	items := make([]gin.H, 0, len(subs))
	for _, s := range subs {
		items = append(items, submissionJSON(s, true, canSeeCancelReason(c, s)))
	}
	ok(c, gin.H{"list": items})
}

// allowAssignmentInspection 由明细和找 bug 共用。调用方另行限定为公开提交。
func (h *Handlers) allowAssignmentInspection(c *gin.Context, id, pid, targetUID int64) bool {
	uid, _, role, logged := currentUser(c)
	ctx := c.Request.Context()
	a, err := h.repo.GetAssignment(ctx, id)
	if respondRepoErr(c, err, "作业不存在", "读取作业失败") {
		return false
	}
	if !h.assignmentAccessible(c, ctx, a.ClassID, uid, role, logged) {
		fail(c, http.StatusForbidden, "加入班级后才能查看")
		return false
	}
	cl, cerr := h.repo.GetClass(ctx, a.ClassID)
	if cerr != nil {
		fail(c, http.StatusInternalServerError, "读取班级失败")
		return false
	}
	if !h.classManageable(c, cl) && !hasPerm(c, repo.PermSubmissionViewUser) {
		fail(c, http.StatusForbidden, "需要「查看用户提交明细」权限或为班级管理员")
		return false
	}
	inAssignment := false
	for _, p := range a.Problems {
		if p == pid {
			inAssignment = true
			break
		}
	}
	if !inAssignment {
		fail(c, http.StatusNotFound, "题目不在作业中")
		return false
	}
	// 只允许查看本班成员；root 例外（榜单/成绩表管理员视角）
	if targetUID != uid && role != repo.RoleRoot {
		member, _ := h.repo.IsMember(ctx, a.ClassID, targetUID)
		if !member {
			fail(c, http.StatusForbidden, "该用户不在班级中")
			return false
		}
	}
	return true
}

// AssignmentExport 作业成绩导出（班级管理员/root，v0.5.6；v0.6.2 起含排名）：
// 列 = 排名/昵称/各题最高分/总分（最高分合计）/通过题数/做过题数，昵称为空回退用户名；
// 行序 = 统一成绩表排名（总分降序 → 通过题数降序 → UID 升序；名次同总分并列跳号）。
func (h *Handlers) AssignmentExport(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	ctx := c.Request.Context()
	a, err := h.repo.GetAssignment(ctx, id)
	if respondRepoErr(c, err, "作业不存在", "读取作业失败") {
		return
	}
	cl, cerr := h.repo.GetClass(ctx, a.ClassID)
	if cerr != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可导出成绩")
		return
	}
	members, err := h.repo.ListMembers(ctx, a.ClassID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取成员失败")
		return
	}
	uids := make([]int64, 0, len(members))
	for _, m := range members {
		uids = append(uids, m.UID)
	}
	rows, err := h.repo.AssignmentProgress(ctx, a, uids)
	if err != nil {
		fail(c, http.StatusInternalServerError, "统计失败")
		return
	}
	// 展示名统一用昵称（空则回退用户名），不再读取真实姓名
	header := []string{"排名", "昵称"}
	// v0.38 批量摘要取标题（原逐题 GetProblem 全量读，N+1）
	titles, _ := h.repo.ProblemSummariesByIDs(ctx, a.Problems)
	for _, pid := range a.Problems {
		title := ""
		if s := titles[pid]; s != nil {
			title = s.Title
		}
		if title != "" {
			header = append(header, fmt.Sprintf("P%d %s", pid, title))
		} else {
			header = append(header, fmt.Sprintf("P%d", pid)) // 题目已删除时以题号兜底
		}
	}
	header = append(header, "总分", "通过题数", "做过题数")
	out := [][]string{header}
	for _, r := range rows {
		name := r.Nickname
		if name == "" {
			name = r.Username
		}
		row := []string{strconv.Itoa(r.Rank), name}
		for _, pid := range a.Problems {
			best := 0
			if cell := r.Cells[pid]; cell != nil {
				best = cell.Best
			}
			row = append(row, strconv.Itoa(best))
		}
		row = append(row, strconv.Itoa(r.Total), strconv.Itoa(r.Solved), strconv.Itoa(r.Attempt))
		out = append(out, row)
	}
	serveCSV(c, fmt.Sprintf("%s_%s_%s.csv", csvSafeName(cl.Name), csvSafeName(a.Title), time.Now().Format("2006-01-02")), out)
}

// ReorderClassAssignments 保存作业展示序（班级管理员拖拽；2026-10-26 拍板：
// 作业卡长条化 + 六点手柄排序）。ids 即拖完的完整顺序，逐个写 sort = 下标。
func (h *Handlers) ReorderClassAssignments(c *gin.Context) {
	classID, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		fail(c, http.StatusBadRequest, "缺少作业顺序")
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), classID)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	}
	if err != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可调整作业顺序")
		return
	}
	updated, err := h.repo.ReorderAssignments(c.Request.Context(), classID, req.IDs)
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	ok(c, gin.H{"updated": updated})
}

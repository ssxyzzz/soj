package server

// 题解（v0.5.2-1，多作者模型）：
//   - 看与写门槛一致：该题拿到满分（score=100）或 老师群体（题面编辑权限位持有者，随时可写可看）；
//   - 作者本人可编辑/删除自己的；置顶与删除他人题解需 solution.manage（初始 admin），
//     题目 owner 也可删除；
//   - 内容 Markdown（MdEditor + 图片上传），上限与题面一致 256KB；
//   - 点赞（v0.104.4）：只有赞、没有踩；看与赞同一道门槛，幂等 toggle；明细与计数复用
//     讨论点赞模型（discussLikes + 目标文档 likeCount），不另起一套。

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

const maxSolutionBytes = 256 << 10

// solutionAllowed 题解的看/写门槛：满分 ∨ 老师群体（题面编辑权限位）∨ 玉解锁（v0.33-②，
// 解锁记录 = solution_unlock 流水，永久）。root 恒过。题目本身还须对当前视角可见
// （visibleProblem，各入口先过；v0.103 起隐藏题对非特权视角等同不存在）。
func (h *Handlers) solutionAllowed(c *gin.Context, uid, pid int64) bool {
	if hasPermAny(c, repo.PermProblemEditAll, repo.PermProblemEditOwn) {
		return true
	}
	solved, err := h.repo.HasSolved(c.Request.Context(), uid, pid)
	if err == nil && solved {
		return true
	}
	unlocked, err := h.repo.HasJadeSolutionUnlock(c.Request.Context(), uid, pid)
	return err == nil && unlocked
}

// solutionJSON 题解行 JSON。withContent = 携带 md 正文（编辑场景的单条详情用）；
// 列表不带（快赢批⑥）：查看端走 content_html，md 双发让列表 payload 翻倍。
// u = 作者账号，可为 nil（账号已不存在：昵称留空，前端回退「用户N」）。
// 点赞（v0.104.4）：like_count 随题解文档带出；liked = 当前用户是否已赞。
// 等级与 QQ 头像直链按「查得到才带」：等级取数失败不带 level；头像与榜单 / 公开主页同一条
// 规则——设置页「QQ头像」开关开且填了 QQ 号才带 avatar_url，前端回退首字头像。
func solutionJSON(s *repo.Solution, u *repo.User, withContent, liked bool, levels map[int64]int) gin.H {
	j := gin.H{
		"id":           s.ID,
		"uid":          s.UID,
		"pinned":       s.Pinned,
		"like_count":   s.LikeCount,
		"liked":        liked,
		"content_html": s.ContentHtml, // 渲染缓存（v0.30）
		"created_at":   s.CreatedAt.Format(time.RFC3339),
		"updated_at":   s.UpdatedAt.Format(time.RFC3339),
	}
	if u != nil {
		j["nickname"] = u.Nickname
		if u.QQAvatar && u.QQ != "" {
			j["avatar_url"] = qqAvatarURL(u.QQ)
		}
	}
	if lv, ok := levels[s.UID]; ok {
		j["level"] = lv
	}
	if withContent {
		j["content"] = s.Content // 题解正文（Markdown，v0.8 起单一事实源）
	}
	return j
}

// solutionListJSON 一批题解 → 行 JSON：补作者、等级、头像与当前用户的点赞态。列表与
// 单条详情同一条出口（题解行同构）。三路取数互不依赖，并发发出（v0.104.16：此前串行多趟
// 往返是列表接口每次请求的固定开销，不随行数涨）；各路失败各自降级——作者读不到昵称留空、
// 等级读不到省略、点赞态读不到按全未赞（最多少一个高亮，计数在题解文档上不受影响）。
// 每页至多 pageSize 篇，作者数同阶，全部有界。
func (h *Handlers) solutionListJSON(ctx context.Context, list []*repo.Solution, uid int64, withContent bool) []gin.H {
	if len(list) == 0 {
		return []gin.H{}
	}
	uids := make([]int64, 0, len(list))
	sids := make([]int64, 0, len(list))
	for _, s := range list {
		uids = append(uids, s.UID)
		sids = append(sids, s.ID)
	}
	// 三路各写各的变量、只读入参切片；concurrently 返回后再读结果
	var (
		users  map[int64]*repo.User
		levels map[int64]int
		liked  map[int64]bool
	)
	concurrently(
		func() {
			if m, err := h.repo.GetUsersByIDs(ctx, uids); err == nil {
				users = m
			}
		},
		func() { levels = h.levelMapFor(ctx, uids) },
		func() { // 失败保持 nil，读取按未赞
			if m, err := h.repo.LikedDiscussTargets(ctx, uid, repo.LikeTargetSolution, sids); err == nil {
				liked = m
			}
		},
	)
	items := make([]gin.H, 0, len(list))
	for _, s := range list {
		items = append(items, solutionJSON(s, users[s.UID], withContent, liked[s.ID], levels))
	}
	return items
}

// GetSolution 单条题解详情（含 md 正文）：列表已去 md 双发，编辑/复制场景按需取。
func (h *Handlers) GetSolution(c *gin.Context) {
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	pid, okID := parseID(c, "id")
	if !okID {
		return
	}
	sid, okSid := parseID(c, "sid")
	if !okSid {
		return
	}
	// 可见性闸（v0.103）：题目对当前视角不可见（隐藏 / 赛事隐藏期）即 404——此前满分解锁的
	// 学生仍能读已隐藏题的题解；六个题解接口同一道闸
	if _, okP := h.visibleProblem(c, pid); !okP {
		return
	}
	if !h.solutionAllowed(c, uid, pid) {
		fail(c, http.StatusForbidden, "该题拿到满分后才能查看题解")
		return
	}
	s, err := h.repo.GetSolution(c.Request.Context(), sid)
	if respondRepoErr(c, err, "题解不存在", "读取题解失败") {
		return
	}
	if s.PID != pid {
		fail(c, http.StatusNotFound, "题解不存在")
		return
	}
	ok(c, h.solutionListJSON(c.Request.Context(), []*repo.Solution{s}, uid, true)[0])
}

// ListSolutions 某题的题解列表（置顶优先，按时间倒序；分页）。
func (h *Handlers) ListSolutions(c *gin.Context) {
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	pid, okID := parseID(c, "id")
	if !okID {
		return
	}
	if _, okP := h.visibleProblem(c, pid); !okP { // 可见性闸（v0.103）
		return
	}
	if !h.solutionAllowed(c, uid, pid) {
		fail(c, http.StatusForbidden, "该题拿到满分后才能查看题解")
		return
	}
	page, pageSize := queryPage(c)
	list, total, err := h.repo.ListSolutions(c.Request.Context(), pid, page, pageSize)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取题解失败")
		return
	}
	// 每人每题一篇（2026-10-26）：下发当前用户已发布那篇的 ID（0 = 未发布），
	// 前端据此隐藏「发表题解」入口
	mine, err := h.repo.GetUserSolution(c.Request.Context(), pid, uid)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取题解失败")
		return
	}
	mineID := int64(0)
	if mine != nil {
		mineID = mine.ID
	}
	ok(c, gin.H{
		"list":       h.solutionListJSON(c.Request.Context(), list, uid, false),
		"total":      total,
		"can_manage": hasPerm(c, repo.PermSolutionManage),
		"mine_id":    mineID,
	})
}

// PostSolution 发布题解。
func (h *Handlers) PostSolution(c *gin.Context) {
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	pid, okID := parseID(c, "id")
	if !okID {
		return
	}
	if _, okP := h.visibleProblem(c, pid); !okP { // 可见性闸（v0.103）
		return
	}
	if !h.solutionAllowed(c, uid, pid) {
		fail(c, http.StatusForbidden, "该题拿到满分后才能发布题解")
		return
	}
	// 每人每题一篇（2026-10-26）：已发布过则拒绝（编辑走 PATCH，不受此限）
	mine, err := h.repo.GetUserSolution(c.Request.Context(), pid, uid)
	if err != nil {
		fail(c, http.StatusInternalServerError, "发布失败")
		return
	}
	if mine != nil {
		fail(c, http.StatusConflict, "每人每题只能发布一篇题解——可编辑你已发布的那篇")
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	if len(req.Content) > maxSolutionBytes {
		fail(c, http.StatusBadRequest, "题解过长（上限 256KB）")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		fail(c, http.StatusBadRequest, "题解内容不能为空")
		return
	}
	now := time.Now()
	s := &repo.Solution{PID: pid, UID: uid, Content: req.Content, CreatedAt: now, UpdatedAt: now}
	if err := h.repo.InsertSolution(c.Request.Context(), s); err != nil {
		fail(c, http.StatusInternalServerError, "发布失败")
		return
	}
	ok(c, gin.H{"id": s.ID})
}

// UpdateSolution 作者编辑自己的题解。
func (h *Handlers) UpdateSolution(c *gin.Context) {
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	sid, okID := parseID(c, "sid")
	if !okID {
		return
	}
	pid, okPID := parseID(c, "id")
	if !okPID {
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	if len(req.Content) > maxSolutionBytes {
		fail(c, http.StatusBadRequest, "题解过长（上限 256KB）")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		fail(c, http.StatusBadRequest, "题解内容不能为空")
		return
	}
	if _, okP := h.visibleProblem(c, pid); !okP { // 可见性闸（v0.103）
		return
	}
	s, err := h.repo.GetSolution(c.Request.Context(), sid)
	if respondRepoErr(c, err, "题解不存在", "读取题解失败") {
		return
	}
	if s.UID != uid {
		fail(c, http.StatusForbidden, "只能编辑自己发布的题解")
		return
	}
	if err := h.repo.UpdateSolutionContent(c.Request.Context(), sid, req.Content); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	ok(c, gin.H{"updated": sid})
}

// DeleteSolution 删除题解：作者本人 ∨ 题目 owner ∨ solution.manage ∨ root。
func (h *Handlers) DeleteSolution(c *gin.Context) {
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	pid, okID := parseID(c, "id")
	if !okID {
		return
	}
	sid, okID := parseID(c, "sid")
	if !okID {
		return
	}
	if _, okP := h.visibleProblem(c, pid); !okP { // 可见性闸（v0.103）
		return
	}
	s, err := h.repo.GetSolution(c.Request.Context(), sid)
	if respondRepoErr(c, err, "题解不存在", "读取题解失败") {
		return
	}
	p, err := h.repo.GetProblem(c.Request.Context(), pid)
	owner := err == nil && p.CreatedBy == uid
	if s.UID != uid && !owner && !hasPerm(c, repo.PermSolutionManage) {
		fail(c, http.StatusForbidden, "只能删除自己发布的题解")
		return
	}
	if err := h.repo.DeleteSolution(c.Request.Context(), sid); err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	ok(c, gin.H{"deleted": sid})
}

// PinSolution 置顶/取消置顶题解（solution.manage 权限位）。
func (h *Handlers) PinSolution(c *gin.Context) {
	if !hasPerm(c, repo.PermSolutionManage) {
		fail(c, http.StatusForbidden, "需要「题解管理」权限")
		return
	}
	sid, okID := parseID(c, "sid")
	if !okID {
		return
	}
	var req struct {
		Pinned *bool `json:"pinned"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Pinned == nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	if err := h.repo.SetSolutionPinned(c.Request.Context(), sid, *req.Pinned); err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	ok(c, gin.H{"pinned": *req.Pinned})
}

// LikeSolution POST /problems/:id/solutions/:sid/like 点赞 / 取消点赞（v0.104.4）：幂等
// toggle，返回操作后的点赞态与计数。看与赞同一道门槛（能看题解才能赞）；只有赞、没有踩。
// 新点赞才通知作者（自己赞自己、取消点赞都不通知；通知按题解聚合，多人赞同一篇并成一条）。
func (h *Handlers) LikeSolution(c *gin.Context) {
	uid, _, _, logged := currentUser(c)
	if !logged {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	pid, okID := parseID(c, "id")
	if !okID {
		return
	}
	sid, okSid := parseID(c, "sid")
	if !okSid {
		return
	}
	if _, okP := h.visibleProblem(c, pid); !okP {
		return
	}
	if !h.solutionAllowed(c, uid, pid) {
		fail(c, http.StatusForbidden, "该题拿到满分后才能查看题解")
		return
	}
	s, err := h.repo.GetSolution(c.Request.Context(), sid)
	if respondRepoErr(c, err, "题解不存在", "读取题解失败") {
		return
	}
	if s.PID != pid {
		fail(c, http.StatusNotFound, "题解不存在")
		return
	}
	liked, count, err := h.repo.ToggleDiscussLike(c.Request.Context(), repo.LikeTargetSolution, sid, uid)
	if err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	if liked && s.UID != uid {
		h.notifySolutionLike(c, s, uid)
	}
	ok(c, gin.H{"liked": liked, "like_count": count})
}

// notifySolutionLike 题解被赞的站内通知（+ 邮件转发按偏好）。标题取题目标题；题目标题与
// 系统设置任一读不到就不发——通知是副产物，不为它兜一次可能为空的读。
func (h *Handlers) notifySolutionLike(c *gin.Context, s *repo.Solution, likerUID int64) {
	ctx := c.Request.Context()
	p, err := h.repo.GetProblemMeta(ctx, s.PID)
	if err != nil {
		return
	}
	set, err := h.repo.GetSystemSettings(ctx)
	if err != nil {
		return
	}
	liker, _ := h.repo.GetUserByID(ctx, likerUID)
	name := fmt.Sprint(likerUID)
	if liker != nil {
		name = liker.Nickname
	}
	h.notifyOne(ctx, s.UID, repo.NotifyInput{
		Typ: repo.NotifyLike, Title: truncRunes(p.Title, 40),
		Body: name + " 赞了你的题解", Link: fmt.Sprintf("/problems/%d/solution", s.PID), RefID: s.ID,
	}, set, repo.NotifyLike)
}

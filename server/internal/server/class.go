package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

// classManageable 判断用户能否管理某班级（编辑班级资料、作业、考试、课堂 PK、成员
// 管理等内容的统一收口）。v0.96 权限位化：class.edit.all 可管理任意班级；class.edit.own
// 限自己建班或任班级管理员的班（root 恒通过）。转让/解散/可见性切换是属主操作，
// 不在此列（建班人 ∨ root，见各 handler）。
func (h *Handlers) classManageable(c *gin.Context, cl *repo.Class) bool {
	uid, _, _, logged := currentUser(c)
	if !logged {
		return false
	}
	if hasPerm(c, repo.PermClassEditAll) {
		return true
	}
	if !hasPerm(c, repo.PermClassEditOwn) {
		return false
	}
	if uid == cl.OwnerID {
		return true
	}
	memberRole, err := h.repo.ClassMemberRole(c.Request.Context(), cl.ID, uid)
	return err == nil && memberRole == repo.ClassRoleAdmin
}

func (h *Handlers) CreateClass(c *gin.Context) {
	uid, uname, _, _ := currentUser(c)
	var req struct {
		Name    string `json:"name" binding:"required"`
		Intro   string `json:"intro"`
		Private *bool  `json:"private"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "班级名称不能为空")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if len(req.Name) == 0 || len(req.Name) > 64 {
		fail(c, http.StatusBadRequest, "班级名称需为 1-64 字符")
		return
	}
	private := req.Private != nil && *req.Private
	cl, err := h.repo.CreateClass(c.Request.Context(), req.Name, strings.TrimSpace(req.Intro), private, uid, uname)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建班级失败")
		return
	}
	ok(c, gin.H{"id": cl.ID, "name": cl.Name, "invite_code": cl.InviteCode})
}

// 以普通班级成员为准，独立于请求者的管理权限。按班分别处理重叠考试，
// 避免一个班的锁覆盖另一个班的同题锁。复用未发布场次缓存。
func (h *Handlers) classDifficulties(ctx context.Context, ids []int64) (map[int64]int, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	cs, es, err := h.unpublishedRounds(ctx)
	if err != nil {
		return nil, err
	}
	blocked := make(map[int64][]int64)
	now := time.Now()
	exclude := func(cid int64, r *repo.Contest) {
		if r.Published || (r.Status(now) == "running" && !r.HideDuring && !r.HideMeta) {
			return
		}
		for _, p := range r.Problems {
			blocked[cid] = append(blocked[cid], p.PID)
		}
	}
	for _, r := range cs {
		exclude(0, r)
	}
	for _, r := range es {
		exclude(r.ClassID, r)
	}
	return h.repo.ClassDifficulties(ctx, ids, blocked)
}

// ListClasses 班级列表（按视角过滤私密班）：
//   - root/admin 全部可见；
//   - 登录用户可见公开班 + 自己加入的私密班（带 joined 标记）；
//   - 游客仅公开班。
func (h *Handlers) ListClasses(c *gin.Context) {
	uid, _, _, logged := currentUser(c)
	cards, err := h.repo.ListClasses(c.Request.Context())
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取班级失败")
		return
	}
	privileged := hasPerm(c, repo.PermClassViewAll)
	mine := map[int64]bool{}
	if logged {
		ids, err := h.repo.MyClassIDs(c.Request.Context(), uid)
		if err != nil {
			fail(c, http.StatusInternalServerError, "读取班级失败")
			return
		}
		for _, id := range ids {
			mine[id] = true
		}
	}
	visible := make([]repo.ClassCard, 0, len(cards))
	ids := make([]int64, 0, len(cards))
	for _, card := range cards {
		if card.Private && !privileged {
			if !logged || !mine[card.ID] {
				continue
			}
		}
		card.Joined = mine[card.ID]
		if card.AssignmentCount > 0 {
			ids = append(ids, card.ID)
		}
		visible = append(visible, card)
	}
	levels, err := h.classDifficulties(c.Request.Context(), ids)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取班级等级失败")
		return
	}
	for i := range visible {
		visible[i].Difficulty = levels[visible[i].ID]
	}
	// 个人视角排序（2026-10-26 v0.22）：置顶优先（pins 序）→ 已排序的已入班班（order 序）
	// → 其余保持默认 id 序垫底；置顶/拖动仅限已入班（marks 只含成员班），非成员班不可操作。
	if logged {
		pins, order, err := h.repo.GetClassMarks(c.Request.Context(), uid)
		if err != nil {
			fail(c, http.StatusInternalServerError, "读取班级失败")
			return
		}
		pinIdx := make(map[int64]int, len(pins))
		for i, id := range pins {
			pinIdx[id] = i
		}
		ordIdx := make(map[int64]int, len(order))
		for i, id := range order {
			ordIdx[id] = i
		}
		rank := func(card repo.ClassCard) [2]int {
			if i, ok := pinIdx[card.ID]; ok {
				return [2]int{0, i}
			}
			if i, ok := ordIdx[card.ID]; ok {
				return [2]int{1, i}
			}
			return [2]int{2, int(card.ID)} // 默认序 = 建班先后（_id 升序）
		}
		for i := range visible {
			visible[i].Pinned = func() bool { _, ok := pinIdx[visible[i].ID]; return ok }()
		}
		sort.SliceStable(visible, func(i, j int) bool {
			ra, rb := rank(visible[i]), rank(visible[j])
			if ra[0] != rb[0] {
				return ra[0] < rb[0]
			}
			return ra[1] < rb[1]
		})
	}
	ok(c, visible)
}

// SaveClassMarks 保存个人班级视图标记（2026-10-26 v0.22）：pins 置顶序 + order 已入班展示序。
// 两组 id 均过滤为该用户的已入班集合——非成员班不可置顶/拖动（页脚口径：仅限已入班人员）。
func (h *Handlers) SaveClassMarks(c *gin.Context) {
	uid, _, _, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var req struct {
		Pins  []int64 `json:"pins"`
		Order []int64 `json:"order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	ids, err := h.repo.MyClassIDs(c.Request.Context(), uid)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取班级失败")
		return
	}
	allow := make(map[int64]bool, len(ids))
	for _, id := range ids {
		allow[id] = true
	}
	filter := func(in []int64) []int64 {
		seen := make(map[int64]bool, len(in))
		out := make([]int64, 0, len(in))
		for _, id := range in {
			if allow[id] && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return out
	}
	if err := h.repo.SaveClassMarks(c.Request.Context(), uid, filter(req.Pins), filter(req.Order)); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	ok(c, gin.H{"saved": true})
}

func (h *Handlers) MyClasses(c *gin.Context) {
	uid, _, _, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	cards, err := h.repo.MyClasses(c.Request.Context(), uid)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取班级失败")
		return
	}
	ok(c, cards)
}

// GetClass 班级详情：私密班仅本班成员与持 class.view.all 位者可见；成员列表
// 管理视角（classManageable）全量、class.view.all 只读透视，邀请码仅管理视角
// 下发（v0.97.21：由建班人/老师负责发放）；作业列表单独走
// /classes/:id/assignments（本班成员与透视者可见）。
func (h *Handlers) GetClass(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	ctx := c.Request.Context()
	cl, err := h.repo.GetClass(ctx, id)
	if respondRepoErr(c, err, "班级不存在", "读取班级失败") {
		return
	}

	uid, _, _, logged := currentUser(c)
	isMember := false
	if logged {
		isMember, _ = h.repo.IsMember(ctx, id, uid)
	}
	privileged := hasPerm(c, repo.PermClassViewAll)
	// 私密班对非成员隐藏存在本身
	if cl.Private && !privileged && !isMember {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	}
	manage := h.classManageable(c, cl)

	resp := gin.H{
		"id":         cl.ID,
		"name":       cl.Name,
		"intro":      cl.Intro,     // 班级公告（Markdown，v0.8 起单一事实源）
		"intro_html": cl.IntroHtml, // 渲染缓存（v0.30）
		"owner_id":   cl.OwnerID,
		"private":    cl.Private,
		"created_at": cl.CreatedAt,
		"joined":     isMember,
		"manageable": manage,
	}
	// 难度与成员数据互不依赖，先验证班级可见性，再并行读取。
	var levels map[int64]int
	var levelErr error
	var count int64
	var memberErr error
	var members []repo.ClassMember
	concurrently(func() { levels, levelErr = h.classDifficulties(ctx, []int64{id}) }, func() {
		if manage || privileged {
			members, memberErr = h.repo.ListMembers(ctx, id)
			count = int64(len(members))
		} else {
			count, memberErr = h.repo.CountClassMembers(ctx, id)
		}
	})
	if levelErr != nil {
		fail(c, http.StatusInternalServerError, "读取班级等级失败")
		return
	}
	if d := levels[id]; d > 0 {
		resp["difficulty"] = d
	}
	if memberErr == nil {
		resp["member_count"] = count
	}
	// 成员表：管理视角全量；class.view.all 只读透视（v0.97.20 实现追平权限目录
	// 文案）。邀请码不下发（v0.97.21 用户拍板：邀请码由建班人/老师负责发放，
	// 透视者不可见）——manageable 标志仍只反映管理身份，透视者前端不出管理按钮
	if (manage || privileged) && memberErr == nil {
		// 昵称回填（v0.91 成员表昵称列）：users 批量一次（GetUsersByIDs 索引点查），
		// 读时回填不落快照——昵称可改，快照会陈旧（口径同 v0.75 提交记录昵称列）
		nicks := map[int64]string{}
		if users, err := h.repo.GetUsersByIDs(ctx, func() []int64 {
			ids := make([]int64, 0, len(members))
			for _, m := range members {
				ids = append(ids, m.UID)
			}
			return ids
		}()); err == nil {
			for uid, u := range users {
				nicks[uid] = u.Nickname
			}
		}
		list := make([]gin.H, 0, len(members))
		for _, m := range members {
			memberRole := m.Role
			if memberRole == "" {
				memberRole = repo.ClassRoleMember
			}
			list = append(list, gin.H{
				"uid": m.UID, "username": m.Uname, "role": memberRole, "joined_at": m.JoinedAt,
				"is_owner": m.UID == cl.OwnerID, "nickname": nicks[m.UID],
			})
		}
		resp["members"] = list
	}
	// 邀请码仅管理视角（v0.97.21 收回透视下发：由建班人/老师负责发放）
	if manage {
		resp["invite_code"] = cl.InviteCode
	}
	// 成员（非建班人）的可退判定：是成员 + 持 class.leave 位
	if logged && isMember && uid != cl.OwnerID {
		resp["leaveable"] = hasPerm(c, repo.PermClassLeave)
	}
	ok(c, resp)
}

// 邀请码失败节流（v0.103 安全加固批，v0.103.1 改成入口前置）：码是 4 位 36 进制（约 168 万种），
// 只靠每 IP 每分钟 600 次的全局限流，单 IP 不到两天可扫完全空间、且慢扫不触发任何审计。按账号滑动
// 窗口：5 分钟内失败满 20 次即进入锁定期，此后的尝试在查库之前就拒（不比对、不入班，正确的码
// 也一样），直到窗口内第 20 次失败过期——单账号每小时最多 240 次比对，扫完全空间约 292 天。
// v0.103 的计数只在「码错误」的分支里查：锁定期内请求照样查库、正确的码照样入班，猜码的速率
// 没被限制住。被拒的尝试落 invite_locked 审计（同账号每分钟最多一条，防刷库）。
const (
	inviteFailLimit  = 20
	inviteFailWindow = 5 * time.Minute
)

// inviteLockReject 邀请码锁定的入口前置闸：账号处于锁定期就当场 429（Retry-After 取剩余秒数），
// 返回 true = 已写响应，调用方不得再往下查库。
func (h *Handlers) inviteLockReject(c *gin.Context, uid int64, uname string) bool {
	wait, locked := h.inviteFail.lockedFor(uid, inviteFailLimit, time.Now())
	if !locked {
		return false
	}
	if h.inviteAudit.allow(uid, 1, time.Now()) {
		h.securityLog(c, repo.SecInviteLocked, uid, uname, fmt.Sprintf("邀请码连错 %d 次，5 分钟内的尝试被拒", inviteFailLimit))
	}
	secs := int(math.Ceil(wait.Seconds()))
	c.Header("Retry-After", strconv.Itoa(secs))
	fail(c, http.StatusTooManyRequests, fmt.Sprintf("邀请码错误次数过多，请 %d 秒后再试", secs))
	return true
}

// inviteFailCheck 邀请码错误的统一出口：记一次失败后回 400（走到这里说明比对时还没锁，
// 满了之后的尝试由入口的 inviteLockReject 拦）。
func (h *Handlers) inviteFailCheck(c *gin.Context, uid int64) {
	h.inviteFail.allow(uid, inviteFailLimit, time.Now())
	fail(c, http.StatusBadRequest, "邀请码错误")
}

func (h *Handlers) JoinClass(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, uname, _, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请输入邀请码")
		return
	}
	if h.inviteLockReject(c, uid, uname) {
		return
	}
	err := h.repo.JoinClass(c.Request.Context(), id, uid, uname, strings.ToLower(strings.TrimSpace(req.Code)))
	if errors.Is(err, repo.ErrInviteCode) {
		h.inviteFailCheck(c, uid)
		return
	}
	if respondRepoErr(c, err, "班级不存在", "加入班级失败") {
		return
	}
	h.inviteFail.reset(uid) // 加成了：此前的手滑记录不再累计
	ok(c, gin.H{"joined": true})
}

func (h *Handlers) LeaveClass(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, uname, _, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	// v0.7.2：退出班级改为权限位管控（default 角色默认没有，由老师移出或管理员授予）
	if !hasPerm(c, repo.PermClassLeave) {
		fail(c, http.StatusForbidden, "没有退出班级的权限，请联系老师将你移出")
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), id)
	if respondRepoErr(c, err, "班级不存在", "读取班级失败") {
		return
	}
	// 建班人不可退班（2026-10-26 用户拍板：只能转让或解散，删除「没人了才可退」例外）
	if cl.OwnerID == uid {
		fail(c, http.StatusBadRequest, "建班人不能退出班级，请在编辑班级中转让或解散")
		return
	}
	err = h.repo.LeaveClass(c.Request.Context(), id, uid)
	if repo.IsNotFound(err) {
		fail(c, http.StatusBadRequest, "你不是该班级的成员")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "退出班级失败")
		return
	}
	slog.Info("用户退出班级", "component", "web", "username", uname, "class_id", id)
	ok(c, gin.H{"left": true})
}

// UpdateClass 编辑班级（v0.7.3）：名称 / 公告，均可选；classManageable 门槛
// （建班人/班级管理员/root，同管理卡其它按钮）。
func (h *Handlers) UpdateClass(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		Name    *string `json:"name"`
		Intro   *string `json:"intro"`
		Private *bool   `json:"private"` // v0.7.4：随编辑班级弹窗一并保存；切可见性权限更严（建班人 ∨ root）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	ctx := c.Request.Context()
	cl, err := h.repo.GetClass(ctx, id)
	if respondRepoErr(c, err, "班级不存在", "读取班级失败") {
		return
	}
	if !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可编辑班级")
		return
	}
	uid, _, role, logged := currentUser(c)
	var patch repo.ClassPatch
	if req.Name != nil {
		name := trimTo(*req.Name, 64)
		if name == "" {
			fail(c, http.StatusBadRequest, "班级名称不能为空")
			return
		}
		patch.Name = &name
	}
	if req.Intro != nil {
		if len(*req.Intro) > maxStatementSize {
			fail(c, http.StatusBadRequest, "班级公告过长（上限 256KB）")
			return
		}
		// TrimSpace 归一（同 lists.go 题单简介口径）：Markdown 编辑器清空后会留 "\n"
		// 这类空白串，原样入库会让前端的「暂无简介」兜底失效
		intro := strings.TrimSpace(*req.Intro)
		patch.Intro = &intro
	}
	if req.Private != nil {
		if !logged || !(uid == cl.OwnerID || role == repo.RoleRoot) {
			fail(c, http.StatusForbidden, "仅建班人或 root 可切换班级可见性")
			return
		}
		patch.Private = req.Private
	}
	if patch.Empty() {
		fail(c, http.StatusBadRequest, "没有需要更新的字段")
		return
	}
	if err := h.repo.UpdateClass(ctx, id, patch); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	ok(c, gin.H{"updated": id})
}

// TransferClass 转让班级（建班人 ∨ root）：指定成员成为新建班人，原建班人降为班级管理员。
func (h *Handlers) TransferClass(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, uname, role, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), id)
	if respondRepoErr(c, err, "班级不存在", "读取班级失败") {
		return
	}
	if !(uid == cl.OwnerID || role == repo.RoleRoot) {
		fail(c, http.StatusForbidden, "仅建班人可转让班级")
		return
	}
	var req struct {
		UID int64 `json:"uid" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.UID <= 0 {
		fail(c, http.StatusBadRequest, "请选择受让人")
		return
	}
	if req.UID == uid {
		fail(c, http.StatusBadRequest, "不能转让给自己")
		return
	}
	if err := h.repo.TransferClass(c.Request.Context(), id, uid, req.UID); errors.Is(err, repo.ErrNotMember) {
		fail(c, http.StatusBadRequest, "对方不是班级成员，请先将其加入班级")
		return
	} else if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	} else if err != nil {
		fail(c, http.StatusInternalServerError, "转让失败")
		return
	}
	target, terr := h.repo.GetUserByID(c.Request.Context(), req.UID)
	tname := fmt.Sprintf("#%d", req.UID)
	if terr == nil {
		tname = target.Username
	}
	slog.Info("班级已转让", "component", "web", "class_id", id, "from", uname, "to", tname)
	ok(c, gin.H{"transferred": true})
}

// DeleteClass 解散班级（建班人 ∨ root）：级联删除班内全部考试、作业与成员关系。
func (h *Handlers) DeleteClass(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, uname, role, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), id)
	if respondRepoErr(c, err, "班级不存在", "读取班级失败") {
		return
	}
	if !(uid == cl.OwnerID || role == repo.RoleRoot) {
		fail(c, http.StatusForbidden, "仅建班人可解散班级")
		return
	}
	if err := h.repo.DeleteClass(c.Request.Context(), id); err != nil {
		if repo.IsNotFound(err) {
			fail(c, http.StatusNotFound, "班级不存在")
			return
		}
		fail(c, http.StatusInternalServerError, "解散班级失败")
		return
	}
	slog.Info("班级已解散（考试/作业/成员关系一并清理）", "component", "web", "class_id", id, "username", uname)
	ok(c, gin.H{"deleted": true})
}

func (h *Handlers) RegenInvite(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	}
	if err != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可执行此操作")
		return
	}
	code, err := h.repo.RegenInviteCode(c.Request.Context(), id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "重置邀请码失败")
		return
	}
	ok(c, gin.H{"invite_code": code})
}

// SetClassPrivate 切换班级公开/私密（建班人/root）。
func (h *Handlers) SetClassPrivate(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), id)
	if respondRepoErr(c, err, "班级不存在", "读取班级失败") {
		return
	}
	uid, _, role, logged := currentUser(c)
	if !logged || !(uid == cl.OwnerID || role == repo.RoleRoot) {
		fail(c, http.StatusForbidden, "仅建班人或 root 可切换班级可见性")
		return
	}
	var req struct {
		Private *bool `json:"private" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Private == nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	if err := h.repo.SetClassPrivate(c.Request.Context(), id, *req.Private); err != nil {
		fail(c, http.StatusInternalServerError, "切换失败")
		return
	}
	ok(c, gin.H{"private": *req.Private})
}

// JoinByCode 纯邀请码入班（班级列表里无需先知道班级 ID）。
func (h *Handlers) JoinByCode(c *gin.Context) {
	uid, uname, _, okAuth := currentUser(c)
	if !okAuth {
		fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请输入邀请码")
		return
	}
	code := strings.ToLower(strings.TrimSpace(req.Code))
	if h.inviteLockReject(c, uid, uname) {
		return
	}
	cl, err := h.repo.GetClassByInviteCode(c.Request.Context(), code)
	if repo.IsNotFound(err) {
		h.inviteFailCheck(c, uid)
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "加入班级失败")
		return
	}
	if err := h.repo.JoinClass(c.Request.Context(), cl.ID, uid, uname, code); err != nil {
		fail(c, http.StatusInternalServerError, "加入班级失败")
		return
	}
	h.inviteFail.reset(uid) // 加成了：此前的手滑记录不再累计
	ok(c, gin.H{"joined": true, "class_id": cl.ID, "name": cl.Name})
}

// ImportMembers 按用户名批量导入（换行/逗号/空格分隔）。
func (h *Handlers) ImportMembers(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	cl, err := h.repo.GetClass(c.Request.Context(), id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	}
	if err != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可执行此操作")
		return
	}
	var req struct {
		Usernames string `json:"usernames" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请填写用户名列表")
		return
	}
	fields := strings.FieldsFunc(req.Usernames, func(r rune) bool {
		return r == '\n' || r == ',' || r == ' ' || r == '\t' || r == '、' || r == '\r'
	})
	if len(fields) == 0 {
		fail(c, http.StatusBadRequest, "没有解析到用户名")
		return
	}
	added, err := h.repo.ImportMembers(c.Request.Context(), id, fields)
	if err != nil {
		fail(c, http.StatusInternalServerError, "导入失败")
		return
	}
	ok(c, gin.H{"added": added, "total": len(fields)})
}

// ---------- 班级多管理员 ----------

// SetMemberRole 设置班级成员角色（建班人、班级管理员或 root；owner 角色不可改）。
func (h *Handlers) SetMemberRole(c *gin.Context) {
	classID, okID := parseID(c, "id")
	if !okID {
		return
	}
	targetUID, okUID := parseID(c, "uid")
	if !okUID {
		return
	}
	var req struct {
		Role string `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数不完整")
		return
	}
	if req.Role != repo.ClassRoleAdmin && req.Role != repo.ClassRoleMember {
		fail(c, http.StatusBadRequest, "角色只能设为 admin 或 member")
		return
	}
	ctx := c.Request.Context()
	cl, err := h.repo.GetClass(ctx, classID)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	}
	if !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可以设置成员角色")
		return
	}
	if targetUID == cl.OwnerID {
		fail(c, http.StatusBadRequest, "不能修改建班人的角色")
		return
	}
	if err := h.repo.SetClassMemberRole(ctx, classID, targetUID, req.Role); err != nil {
		fail(c, http.StatusInternalServerError, "设置失败")
		return
	}
	ok(c, gin.H{"updated": targetUID, "role": req.Role})
}

// RemoveClassMember 移除班级成员（老师移出学生；classManageable 统一收口，
// 建班人不可移；PermClassLeave 被关的班级由此出口，与退出提示文案对齐）。
func (h *Handlers) RemoveClassMember(c *gin.Context) {
	classID, okID := parseID(c, "id")
	if !okID {
		return
	}
	targetUID, okUID := parseID(c, "uid")
	if !okUID {
		return
	}
	ctx := c.Request.Context()
	cl, err := h.repo.GetClass(ctx, classID)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "班级不存在")
		return
	}
	if err != nil || !h.classManageable(c, cl) {
		fail(c, http.StatusForbidden, "仅班级管理员可以移出成员")
		return
	}
	if targetUID == cl.OwnerID {
		fail(c, http.StatusBadRequest, "不能移除建班人")
		return
	}
	if err := h.repo.RemoveMember(ctx, classID, targetUID); err != nil {
		if repo.IsNotFound(err) {
			fail(c, http.StatusNotFound, "该用户不是班级成员")
			return
		}
		fail(c, http.StatusInternalServerError, "移除失败")
		return
	}
	_, uname, _, _ := currentUser(c)
	slog.Info("成员被移出班级", "component", "web", "operator", uname, "class_id", classID, "uid", targetUID)
	ok(c, gin.H{"removed": targetUID})
}

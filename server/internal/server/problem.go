package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
	"soj/internal/testdata"
)

// maxStatementSize 题面/说明类富文本的体积上限（v0.6 起直接作用 HTML 字段——HTML 与最终
// 渲染 DOM 同量级，防病态内容卡死页面的口径不变）。超限直接拒绝。
const maxStatementSize = 256 << 10 // 256KB

func queryPage(c *gin.Context) (page, pageSize int) {
	page = atoiDefault(c.Query("page"), 1)
	pageSize = atoiDefault(c.Query("page_size"), 20)
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func atoiDefault(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return def
}

// orEmptyInt64 nil 切片转空切片，JSON 输出 [] 而非 null。
func orEmptyInt64(s []int64) []int64 {
	if s == nil {
		return []int64{}
	}
	return s
}

// ListProblems 题库列表（按视角过滤，v0.26 起 DB 侧过滤分页）：
//   - 题目隐藏（hidden）对无「题库全量可见」的视角一律不出现（v0.7 起任何场景均隐藏，比赛/考试也不可见）；
//   - 被赛事收录（隐藏期=赛前/赛中/赛后未发布）的题：非 running 阶段对受影响视角不出现，
//     running 阶段带锁标记由前端引导进赛事做题页；
//   - admin/root 可见全部并带标记；
//   - tags=1,5,9 标签筛选：并集、精确匹配节点 ID（v0.5.5）。
//
// 可见性用「反向排除」下推（v0.26）：隐藏题与非运行期锁题都是小集合，先取 ID 集放进
// $nin，搜索/标签/难度/来源过滤与分页全在 Mongo 侧——每请求只回当前页（≤100 条）。
func (h *Handlers) ListProblems(c *gin.Context) {
	uid, _, role, logged := currentUser(c)
	page, pageSize := queryPage(c)
	privileged := hasPerm(c, repo.PermProblemViewAll)
	// 题库搜索：标题包含（忽略大小写）或 ID 精确匹配
	q := strings.TrimSpace(c.Query("q"))
	tagSel, err := parseTagFilter(c.Query("tags"))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	// 难度筛选（v0.11）：difficulty=5 或逗号列表 difficulty=1,2,3
	diffSel := map[int]bool{}
	for _, part := range strings.Split(c.Query("difficulty"), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && repo.ValidDifficulty(n) {
			diffSel[n] = true
		}
	}
	// 来源筛选（2026-10-25 双树）：meta=来源标签树节点 ID 逗号列表，子树展开
	//（选「合肥市」命中全部区县；年份枝子节点即年份）
	metaSel, err := parseTagFilter(c.Query("meta"))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	ctx := c.Request.Context()
	// 子树展开：选父节点（如「合肥市」）命中其全部子孙
	if len(metaSel) > 0 {
		metaNodes, merr := h.repo.GetMetaTagTree(ctx)
		if merr != nil {
			fail(c, http.StatusInternalServerError, "读取来源标签树失败")
			return
		}
		metaSel = repo.CollectSubtreeIDs(metaNodes, metaSel)
	}
	// 生效语义（非特权可见性过滤）与展示视角分开：view 版仅用于锁定标记字段，
	// root/admin 的全量锁不得参与隐藏过滤
	lockMap, err := h.loadLockMap(ctx, uid, role)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return
	}
	viewMap, err := h.loadLockMapView(ctx, uid, role)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return
	}

	filter := repo.ProblemListFilter{Q: q, Tags: tagSel, MetaTags: metaSel}
	// 状态精确过滤（v0.47）：hidden / duplicate，仅特权视角生效（学生端这两类本就不可见，
	// 传参忽略——UI 也不下发该筛选）
	if s := c.Query("state"); privileged && (s == "hidden" || s == "duplicate") {
		filter.State = s
	}
	// 搜索词命中知识点/标签名（v0.26.1）：名字包含搜索词的节点，子树全部计入，与标题/题号并集。
	// 搜索从宽（含子孙）、显式标签筛选从严（AND）正交；读树失败退化为纯标题/题号搜索（尽力增强不阻塞）
	if q != "" {
		if kn, kerr := h.repo.GetTagTree(ctx); kerr == nil {
			filter.SearchTags = repo.CollectSubtreeIDs(kn, repo.CollectTagIDsByName(kn, q))
		}
		if mn, merr := h.repo.GetMetaTagTree(ctx); merr == nil {
			filter.SearchMetaTags = repo.CollectSubtreeIDs(mn, repo.CollectTagIDsByName(mn, q))
		}
	}
	for d := range diffSel {
		filter.Difficulty = append(filter.Difficulty, d)
	}
	if !privileged {
		// v0.38：隐藏题改正向 hidden:{$ne:true}（repo 走 hidden 索引），省掉每请求
		// 一次隐藏题全量拉取 + 大 $nin；ExcludeIDs 只装非运行期锁题（小集合）
		filter.ExcludeHidden = true
		// v0.47：重复题同构排除（学生端看不到被标重复的题）
		filter.ExcludeDuplicate = true
		for pid, lk := range lockMap {
			if lk.Phase != "running" {
				filter.ExcludeIDs = append(filter.ExcludeIDs, pid)
			}
		}
	}
	probs, total, err := h.repo.ListProblemsPage(ctx, filter, page, pageSize)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取题库失败")
		return
	}

	items := make([]gin.H, 0, len(probs))
	for _, p := range probs {
		item := gin.H{"id": p.ID, "title": p.Title, "hidden": p.Hidden, "duplicate": p.Duplicate, "tags": orEmptyInt64(p.Tags), "meta_tags": orEmptyInt64(p.MetaTags), "has_cases": len(p.Cases) > 0, "difficulty": p.EffDifficulty()}
		// 题型徽章（v0.9）：客观题另带小类；函数/交互题只给 type（空 = 传统题不返回）
		if p.Type != "" {
			item["type"] = p.Type
		}
		if p.IsObjective() {
			item["kind"] = repo.SetKindSummary(p.Questions)
		}
		if vk := viewMap[p.ID]; vk != nil {
			// 赛时隐藏难度/知识点（hideMeta，2026-10-27）：列表行同样不下发，
			// 组织者与「题库全量可见」/题目可编辑者不受限（口径同题目详情接口）
			if vk.Round.HideMeta && !vk.Round.Published &&
				!privileged && !h.problemEditable(c, p) && !(logged && uid == vk.Round.CreatedBy) {
				delete(item, "difficulty")
				delete(item, "tags")
			}
			item["locked"] = true
			item["lock_kind"] = vk.Kind
			if vk.Kind == repo.KindExam {
				item["exam_id"] = vk.RefID
			} else {
				item["contest_id"] = vk.RefID
			}
			item["lock_phase"] = vk.Phase
		}
		items = append(items, item)
	}

	// 通过率统计：只聚合当前页题目的公开态提交；失败不阻塞列表（前端显示 -）。
	// 赛时/隐藏期的锁题行不下发（v0.87）：与赛事详情列表口径对齐；组织者与特权不受限。
	pids := make([]int64, 0, len(items))
	for _, it := range items {
		pids = append(pids, it["id"].(int64))
	}
	stats, err := h.repo.ListProblemStats(ctx, pids)
	if err != nil {
		stats = map[int64]repo.ProblemStat{}
	}
	for _, it := range items {
		pid := it["id"].(int64)
		if vk := viewMap[pid]; vk != nil && !vk.Round.Published &&
			!(vk.Round.Status(time.Now()) == "running" && !vk.Round.HideDuring) &&
			!privileged && !(logged && uid == vk.Round.CreatedBy) {
			continue
		}
		st := stats[pid]
		it["submit_count"] = st.Total
		it["accepted_count"] = st.Accepted
	}
	// 状态列（v0.5.6 升级）：登录用户按当前页批查自己本题最高分提交的状态与得分；
	// 失败不阻塞列表（该列回退未做）
	if logged {
		if bests, err := h.repo.UserBestStatuses(ctx, uid, pids); err == nil {
			for _, it := range items {
				if st := bests[it["id"].(int64)]; st.Status != "" {
					it["status"] = st.Status
					it["my_score"] = st.Score
				}
			}
		}
	}
	// 收藏星标（v0.86）：登录用户按当前页批查自己收藏的题；失败不阻塞列表（回退无星）
	if logged {
		if favs, err := h.repo.FavoritePIDs(ctx, uid, pids); err == nil {
			for _, it := range items {
				if favs[it["id"].(int64)] {
					it["favorite"] = true
				}
			}
		}
	}
	ok(c, gin.H{"list": items, "total": total})
}

// ToggleProblemFavorite 收藏/取消收藏题目（v0.86）：幂等 toggle，返回操作后的收藏态。
// 题目须对当前视角可见（v0.103 前只查存在性——隐藏题 200、不存在 404，成了存在性探测口）：
// 防脚本攒幽灵收藏文档，且隐藏与不存在同形 404。列表与详情共用收藏操作。
func (h *Handlers) ToggleProblemFavorite(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	uid, okUID := requireUID(c)
	if !okUID {
		return
	}
	ctx := c.Request.Context()
	if _, okP := h.visibleProblem(c, id); !okP {
		return
	}
	fav, err := h.repo.ToggleProblemFavorite(ctx, uid, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "收藏操作失败")
		return
	}
	ok(c, gin.H{"favorited": fav})
}

// GetProblem 题目详情（含按视角的锁题/隐藏判定与样例按需读取）。
func (h *Handlers) GetProblem(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	h.serveProblem(c, id, nil)
}

// GetListProblem 验证题单和题目的关联。题目本身仍走题库的可见性及赛事锁题判断。
func (h *Handlers) GetListProblem(c *gin.Context) {
	id, valid := parseID(c, "id")
	if !valid {
		return
	}
	pid, valid := parseID(c, "pid")
	if !valid {
		return
	}
	list, err := h.repo.ProblemListForItem(c.Request.Context(), id, pid)
	if respondRepoErr(c, err, "题单或题目不存在", "读取题单失败") {
		return
	}
	if list.Hidden && !h.listManageable(c, list) {
		fail(c, http.StatusNotFound, "题单或题目不存在")
		return
	}
	h.serveProblem(c, pid, list)
}

func (h *Handlers) serveProblem(c *gin.Context, id int64, list *repo.ProblemList) {
	ctx := c.Request.Context()
	p, err := h.repo.GetProblem(ctx, id)
	if respondRepoErr(c, err, "题目不存在", "读取题目失败") {
		return
	}

	uid, _, role, logged := currentUser(c)
	privileged := hasPerm(c, repo.PermProblemViewAll)
	canViewOthers := privileged
	if logged && !privileged {
		if solved, err := h.repo.HasSolved(ctx, uid, id); err == nil && solved {
			canViewOthers = true
		}
	}
	// 题解可见门槛与 solutionAllowed 同规则：老师群体（题面编辑权）∨ 该题满分
	canViewSolutions := logged && h.solutionAllowed(c, uid, id)
	lockMap, err := h.loadLockMap(ctx, uid, role)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return
	}
	lk := lockMap[p.ID]
	// 展示视角（v0.7.2 验收反馈）：root/admin 详情响应带全量锁标记（比赛中/考试中 + 赛事指引），
	// 上面的 404 生效判定仍用原语义 lockMap
	viewMap, err := h.loadLockMapView(ctx, uid, role)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return
	}
	vk := viewMap[p.ID]

	// 隐藏题/重复题：对无「题库全量可见」的任何视角一律隐藏（比赛/考试中也不可见）
	if (p.Hidden || p.Duplicate) && !privileged {
		fail(c, http.StatusNotFound, "题目不存在")
		return
	}
	// 隐藏期（赛前/赛后未发布）：对受影响视角返回 404 + 锁信息，前端凭 failData
	// 重定向进比赛/考试做题页；持「题库全量可见」者响应 200 带锁标记，由前端同规则重定向
	if lk != nil && lk.Phase != "running" && !privileged {
		what := "比赛"
		data := gin.H{"locked": true, "lock_kind": lk.Kind, "contest_id": lk.RefID}
		if lk.Kind == repo.KindExam {
			what = "考试"
			data = gin.H{"locked": true, "lock_kind": lk.Kind, "exam_id": lk.RefID}
		}
		failData(c, http.StatusNotFound, "该题处于"+what+"隐藏期", data)
		return
	}

	// 玉解锁（v0.33-②）：未达门槛的学生视角给解锁价与已解锁态（前端渲染「N 玉解锁」按钮）；
	// 折扣阶梯（v0.40）：登录学生按等级折后价（10min 缓存等级，热路径）——实付以解锁时为准
	unlockPrice := int64(p.EffDifficulty()) * int64(repo.DefaultJadeSolutionUnlockMult)
	if st, serr := h.repo.GetSystemSettings(ctx); serr == nil {
		unlockPrice = int64(p.EffDifficulty()) * int64(st.JadeSolutionUnlockMultVal())
		if logged && !hasPermAny(c, repo.PermProblemEditAll, repo.PermProblemEditOwn) {
			if pct := st.JadeDiscountPct(h.userLevelCached(c, uid)); pct < 100 {
				unlockPrice = (unlockPrice*int64(pct) + 99) / 100
			}
		}
	}
	solutionUnlocked := false
	if logged && !hasPermAny(c, repo.PermProblemEditAll, repo.PermProblemEditOwn) {
		if u, uerr := h.repo.HasJadeSolutionUnlock(ctx, uid, id); uerr == nil {
			solutionUnlocked = u
		}
	}
	resp := gin.H{
		"id":                 p.ID,
		"type":               p.Type, // 空 = 传统题（前端按 default 处理）
		"title":              p.Title,
		"description":        p.Statement,     // 题面（Markdown，v0.8 起单一事实源）
		"description_html":   p.StatementHtml, // 渲染缓存（v0.30 写入时渲染；空 = 前端回退 md 客户端渲染）
		"time_limit_ms":      p.TimeLimitMS,
		"memory_limit_kb":    p.MemoryLimitKB,
		"difficulty":         p.EffDifficulty(),
		"compare":            p.Compare,
		"float_tolerance":    p.FloatTolerance,
		"has_checker":        p.CheckerFile != "",
		"has_cases":          len(p.Cases) > 0, // 无测试数据空壳题（v0.6.1 验收反馈）：前端禁提交+详情提示
		"has_subtasks":       len(p.Subtasks) > 0,
		"hidden":             p.Hidden,
		"duplicate":          p.Duplicate,
		"can_edit_statement": h.problemEditable(c, p),
		"can_view_others":    canViewOthers,    // 满分解锁后可在本页查看他人代码
		"can_view_solutions": canViewSolutions, // 满分 ∨ 老师群体 ∨ 玉解锁：题目页文字题解入口与题解页显隐用
		// 玉解锁（v0.33-②）：解锁价（难度 × 系数）与已解锁态（上方就地计算）
		"solution_unlock_price": unlockPrice,
		"solution_unlocked":     solutionUnlocked,
		"file_io_input":         p.FileIOInput, // 文件名对：编辑配置用；场景 warning 展示实际文件名
		"file_io_output":        p.FileIOOutput,
		"meta_tags":             orEmptyInt64(p.MetaTags), // 来源标签树节点 ID（2026-10-25 双树），名字由前端来源树映射
		"tags":                  orEmptyInt64(p.Tags),     // 知识树节点 ID，名字由前端知识树映射
	}
	// 挑战模式（v0.23）：题目资格与生效时长（服务端权威，前端只做展示）；
	// 编辑者额外下发原始配置供表单回填（0 = 未覆盖按难度默认）
	resp["challenge"] = gin.H{"eligible": p.ChallengeEligible(), "sec": p.EffChallengeSec()}
	if h.problemEditable(c, p) {
		resp["challenge_time_sec"] = p.ChallengeTimeSec
		resp["video_url"] = p.VideoURL // 编辑回填（展示侧的可见性门控在下方 canViewSolutions 分支）
	}
	// 答案解析视频（v0.23 验收调整）：默认可看（不设 AC 门槛，题目可见即可看）；
	// 文字题解仍维持满分∨老师群体门槛；无链接不下发
	if p.VideoURL != "" {
		resp["solution_video_url"] = p.VideoURL
	}
	// 客观题（v0.9.3 多小题）：对外只回脱敏视图；正确答案与解析在满分 ∨ 老师群体门槛下附给
	if p.IsObjective() {
		resp["questions"] = repo.PublicSetView(p.Questions)
		if canViewSolutions || h.problemEditable(c, p) {
			resp["questions_full"] = p.Questions // 含答案/解析（编辑回填 + 满分解锁展示）
		}
	}
	// 交互题（v0.9.2）：交互器配置状态（做题页展示交互说明卡）
	if p.IsInteractive() {
		resp["interactive"] = gin.H{"has_interactor": p.InteractorFile != ""}
	}
	// 函数题（v0.9.1）：driver 配置状态 + 学生端模板内容（提交页/在线编程预填）
	if p.IsFunction() {
		fn := gin.H{"has_driver": p.DriverFile != "", "has_template": p.TemplateFile != ""}
		if p.TemplateFile != "" {
			if src, err := testdata.ReadAll(h.provider(), id, p.TemplateFile); err == nil {
				fn["template_code"] = string(src)
			}
		}
		resp["function"] = fn
	}
	// 统计（题目信息卡）：公开态提交聚合；失败降级 0，不阻塞详情。
	// 赛时/隐藏期不下发字段（v0.87）：与赛事详情列表口径对齐——该场 result_hidden 时
	// 通过率列是横杠，做题页题头整格隐藏；组织者与特权视角不受限（同 hideMeta 块）。
	roundResultHidden := vk != nil && !vk.Round.Published &&
		!(vk.Round.Status(time.Now()) == "running" && !vk.Round.HideDuring) &&
		!(logged && uid == vk.Round.CreatedBy) && !privileged && !h.problemEditable(c, p)
	if !roundResultHidden {
		var stat repo.ProblemStat
		readStats := func() {
			if stats, err := h.repo.ListProblemStats(ctx, []int64{id}); err == nil {
				stat = stats[id]
			}
		}
		// 权限和锁定状态确认后，与公开统计并行查询本人的单题收藏。
		// 未登录、限制期或查询失败时省略字段，避免显示错误的空星。
		if logged && vk == nil {
			var favorites map[int64]bool
			concurrently(readStats, func() {
				if result, err := h.repo.FavoritePIDs(ctx, uid, []int64{id}); err == nil {
					favorites = result
				}
			})
			if favorites != nil {
				resp["favorite"] = favorites[id]
			}
		} else {
			readStats()
		}
		resp["submit_count"] = stat.Total
		resp["accepted_count"] = stat.Accepted
	}
	// 赛时隐藏难度/知识点（hideMeta，2026-10-27）：题目被未发布的比赛/考试收录且该场
	// 开启此开关时，非特权视角不下发难度与知识点标签——做题页/题库详情/悬停/开发者
	// 工具均拿不到。组织者与「题库全量可见」（root/admin）不受限；题目可编辑者放行
	//（编辑表单回填依赖完整字段）。
	if vk != nil && vk.Round.HideMeta && !vk.Round.Published &&
		!(logged && uid == vk.Round.CreatedBy) && !privileged && !h.problemEditable(c, p) {
		delete(resp, "difficulty")
		delete(resp, "tags")
		delete(resp, "challenge") // 挑战时长按难度推导，随难度一并裁剪（赛时该题本就禁挑战）
	}
	if vk != nil {
		resp["locked"] = true
		resp["lock_kind"] = vk.Kind
		if vk.Kind == repo.KindExam {
			resp["exam_id"] = vk.RefID
			resp["exam_title"] = vk.Round.Title
		} else {
			resp["contest_id"] = vk.RefID
			resp["contest_title"] = vk.Round.Title
		}
	}
	if list != nil {
		resp["list"] = gin.H{"id": list.ID, "title": list.Title}
	}
	ok(c, resp)
}

// maxBatchImportIDs 选题器「按题号导入」单次题号上限：与候选搜索单次 100 条同量级。
const maxBatchImportIDs = 100

// batchSummaries 组装按题号导入结果：保序拆成可见 items 与无效 invalid 两桶，
// 缺失 / 隐藏 / 重复统一计为无效不区分——与详情页对无「题库全量可见」视角一律不可见的
// 口径一致，不新增隐藏题存在性探测面。纯函数（v0.73 单测覆盖）。
func batchSummaries(ids []int64, sums map[int64]*repo.ProblemSummary) ([]gin.H, []int64) {
	items := make([]gin.H, 0, len(ids))
	invalid := make([]int64, 0)
	for _, id := range ids {
		p := sums[id]
		if p == nil || p.Hidden || p.Duplicate {
			invalid = append(invalid, id)
			continue
		}
		items = append(items, gin.H{"id": p.ID, "title": p.Title})
	}
	return items, invalid
}

// GetProblemsBatch 按题号批量取题目摘要（v0.73 选题器「按题号导入」）：ids=逗号分隔
// 题号（parsePositiveIDList 去重保序、单次上限 100）。登录即可用（选题均为管理场景）；
// 可见题出 id+title，缺失/隐藏/重复进 invalid 由前端提示「不存在或未公开」并忽略。
func (h *Handlers) GetProblemsBatch(c *gin.Context) {
	ids, err := parsePositiveIDList(c.Query("ids"), maxBatchImportIDs)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	sums, err := h.repo.ProblemSummariesByIDs(c.Request.Context(), ids)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取题目失败")
		return
	}
	items, invalid := batchSummaries(ids, sums)
	ok(c, gin.H{"items": items, "invalid": invalid})
}

// SetProblemStatement 编辑题面（Markdown；权限同隐藏设置：root 任意题；admin 仅自己导入的题）。
func (h *Handlers) SetProblemStatement(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		MD string `json:"md" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "题面不能为空")
		return
	}
	if len(req.MD) > maxStatementSize {
		fail(c, http.StatusBadRequest, "题面过长（上限 256KB）")
		return
	}
	_, _, _, _ = currentUser(c)
	ctx := c.Request.Context()
	p, err := h.repo.GetProblem(ctx, id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "题目不存在")
		return
	}
	if !h.problemEditable(c, p) {
		fail(c, http.StatusForbidden, "需要「编辑任意题目」权限，或仅编辑自己导入的题目")
		return
	}
	if err := h.repo.SetProblemStatement(ctx, id, req.MD); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	// 题面外链图后台异步转存（v0.31）：落库后扫描下载、定点替换双存——前端零感知
	go h.importer().TransferStatementAssetsAsync(id)
	ok(c, gin.H{"id": id})
}

// SetProblemHidden 设置主题库隐藏标记（root 任意题；admin 仅自己导入的题）。
// 入口在编辑题目页（随「确认修改」保存，改动才发请求）。
func (h *Handlers) SetProblemHidden(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		Hidden *bool `json:"hidden" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	_, _, _, _ = currentUser(c)
	ctx := c.Request.Context()
	p, err := h.repo.GetProblem(ctx, id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "题目不存在")
		return
	}
	if !h.problemEditable(c, p) {
		fail(c, http.StatusForbidden, "需要「编辑任意题目」权限，或仅编辑自己导入的题目")
		return
	}
	if err := h.repo.SetProblemHidden(ctx, id, *req.Hidden); err != nil {
		fail(c, http.StatusInternalServerError, "设置失败")
		return
	}
	ok(c, gin.H{"id": id, "hidden": *req.Hidden})
}

// SetProblemDuplicate 设置主题库重复标记（v0.47；root 任意题；admin 仅自己导入的题，同隐藏口径）。
// 入口两处：编辑题目页（随「确认修改」保存）与后台重复扫描面板的行内一键标记。
func (h *Handlers) SetProblemDuplicate(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	var req struct {
		Duplicate *bool `json:"duplicate" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	_, _, _, _ = currentUser(c)
	ctx := c.Request.Context()
	p, err := h.repo.GetProblem(ctx, id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "题目不存在")
		return
	}
	if !h.problemEditable(c, p) {
		fail(c, http.StatusForbidden, "需要「编辑任意题目」权限，或仅编辑自己导入的题目")
		return
	}
	if err := h.repo.SetProblemDuplicate(ctx, id, *req.Duplicate); err != nil {
		fail(c, http.StatusInternalServerError, "设置失败")
		return
	}
	ok(c, gin.H{"id": id, "duplicate": *req.Duplicate})
}

// problemEditable 题目编辑判定：edit.all 任意题；edit.own 仅题目导入者。
func (h *Handlers) problemEditable(c *gin.Context, p *repo.Problem) bool {
	if hasPerm(c, repo.PermProblemEditAll) {
		return true
	}
	if !hasPerm(c, repo.PermProblemEditOwn) {
		return false
	}
	uid, _, _, logged := currentUser(c)
	return logged && p.CreatedBy == uid
}

// problemViewDenied 题目可见性闸（v0.103 安全加固批）：与题目详情页同口径——隐藏 / 重复题、
// 未发布赛事隐藏期（非 running）对无「题库全量可见」的视角一律视为不存在（404「题目不存在」）。
// 按题号进来的读入口（收藏 / 挑战 / 自测 / AI 助教状态 / 解锁题解 / 题解 / 提交列表 / 提交详情 /
// 题内三榜）统一过这道闸，收掉两类漏堵：隐藏题的存在性可经旁路接口探测、曾 AC 的学生仍能读
// 已隐藏题的提交与题解。先看全量锁题底表（进程缓存，零库查询），题目既非隐藏也不在任何未发布
// 场次里直接放行；可能不可见时才按当前视角的生效锁（班级考试只锁本班成员）再判一次。
// 不可见或读失败时已写响应，返回 true。
func (h *Handlers) problemViewDenied(c *gin.Context, pid int64, hidden bool) bool {
	if hasPerm(c, repo.PermProblemViewAll) {
		return false
	}
	all, err := h.loadAllLocks(c.Request.Context())
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return true
	}
	if !assetViewDenied(hidden, false, all[pid]) {
		return false
	}
	uid, _, role, _ := currentUser(c)
	lockMap, err := h.loadLockMap(c.Request.Context(), uid, role)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取比赛状态失败")
		return true
	}
	if assetViewDenied(hidden, false, lockMap[pid]) {
		fail(c, http.StatusNotFound, "题目不存在")
		return true
	}
	return false
}

// visibleProblem 按题号读瘦元数据并过可见性闸：不存在与不可见同形 404；false = 已写响应。
func (h *Handlers) visibleProblem(c *gin.Context, pid int64) (*repo.Problem, bool) {
	p, err := h.repo.GetProblemMeta(c.Request.Context(), pid)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "题目不存在")
		return nil, false
	} else if err != nil {
		fail(c, http.StatusInternalServerError, "读取题目失败")
		return nil, false
	}
	if h.problemViewDenied(c, pid, p.Hidden || p.Duplicate) {
		return nil, false
	}
	return p, true
}

package repo

// 权限位目录（设计结论见 notes.md §8.2，实现要点见 §5.8）：权限与角色解耦——目录在代码里定义（能力面由代码决定），
// 角色只是权限位的集合（roles 集合，数据可配）。允许 deny 不引入负权限位。
//
// 硬性约定：
//   - "*" 仅 root 内置角色持有，权限判定函数对 root 恒通过（不查库）；
//   - "管理角色"操作本身不设权限位，路由层硬编码 root，不可授权。
const (
	PermProblemViewAll       = "problem.view.all"       // 题库全量可见（隐藏/锁定题）+ 可提交隐藏题
	PermProblemCreate        = "problem.create"         // 新建题目（v0.74 起不含批量导入，见 problem.import）
	PermProblemImport        = "problem.import"         // 批量导入题目（题包导入及进度/取消，v0.74 自 problem.create 拆分）
	PermProblemEditOwn       = "problem.edit.own"       // 编辑自己导入的题目（题面/隐藏）
	PermProblemEditAll       = "problem.edit.all"       // 编辑任意题目
	PermProblemDataDownload  = "problem.data.download"  // 下载题目测试数据包（每周可下载题数受系统设置限额）
	PermSolutionManage       = "solution.manage"        // 题解管理：置顶/删除他人题解（v0.5.2-1）
	PermCourseManage         = "course.manage"          // 管理、预览与发布全站 HTML 课程
	PermListManage           = "list.manage"            // 题单管理：创建题单（编辑/删除限创建者与 root，v0.18.3）
	PermListReorder          = "list.reorder"           // 题单排序：调整题单在题单页的展示顺序（默认仅 root，v0.18.3）
	PermListDelete           = "list.delete"            // 题单删除：可删除任意题单（创建者删自己的不受此位限，v0.18.3）
	PermContestBankCreate    = "contest.bank.create"    // 创建主题库比赛
	PermContestScoreView     = "contest.score.view"     // 查看比赛/考试成绩表（root/admin 默认开启，default 无）
	PermContestScoreDetail   = "contest.score.detail"   // 比赛成绩表详情：点看他人某题提交明细与代码（root/admin 默认开启，default 无）
	PermClassCreate          = "class.create"           // 创建班级
	PermClassEditAll         = "class.edit.all"         // 修改全部班级（不限于自己建/管理的班）
	PermClassEditOwn         = "class.edit.own"         // 修改自己的班级（自己建班或任班级管理员）
	PermClassViewAll         = "class.view.all"         // 查看全部班级（含私密班详情/成员，只读）
	PermClassLeave           = "class.leave"            // 成员自行退出班级（default 默认关闭，v0.7.2）
	PermAssignmentScoreView  = "assignment.score.view"  // 查看班级作业成绩表（本班作业全班完成情况，default 默认开启）
	PermDiscussCreate        = "discussion.create"      // 发讨论贴：三区主楼与回复（v0.48，default 默认关闭）
	PermDiscussEditOthers    = "discussion.edit.others" // 修改他人可见的主帖，默认仅 root
	PermDiscussPromote       = "discussion.promote"     // 置顶、加精及撤销
	PermDiscussManage        = "discussion.manage"      // 删除、锁定、举报、禁言和比赛私密提问管理
	PermDiscussRateExempt    = "discussion.rate_exempt" // 发帖不受讨论区限速（v0.24）
	PermNotifyBroadcast      = "notify.broadcast"       // 全站公告广播（v0.24，默认仅 root）
	PermSubmissionViewAll    = "submission.view.all"    // 提交记录总表 + 他人提交详情
	PermSubmissionViewUser   = "submission.view.user"   // 榜单/进度表中点看指定用户在某题的提交明细（含代码）
	PermSubmissionRejudge    = "submission.rejudge"     // 重测：单独重测一条提交 + 按题批量重测（v0.97.29 自 view.all / 题目编辑权拆出）
	PermSubmissionScoreCancel = "submission.score.cancel" // 取消成绩/恢复成绩：作废一条已出结果提交的纪律操作，可逆（v0.97.29）
	PermSubmissionRateExempt = "submission.rate_exempt" // 提交不受全局限速
	PermAdminUserManage      = "admin.user.manage"      // 管理端用户管理
	PermAdminSettings        = "admin.settings"         // 系统设置
	PermBackupRun            = "backup.run"             // 一键备份下载（v0.4.9 备份面板）
	PermBackupKeys           = "backup.keys"            // 备份密钥模式管理（Tier 1 私钥一次性展示）
	PermUserNicknameEdit     = "user.nickname.edit"     // 本人自助修改昵称（默认用户默认开启）
	PermUserUsernameEdit     = "user.username.edit"     // 用户管理中修改登录用户名（身份标识；默认仅 root，admin 无此位）
)

// PermAll 根角色通配权限，任何自定义角色不得持有。
const PermAll = "*"

// PermInfo 权限位条目（管理后台角色编辑用）；Group 指向 PermGroups 中的分类 id。
type PermInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
	Group string `json:"group"`
}

// PermGroup 权限分类（角色矩阵与新建角色按此顺序分组展示；无权限位的分类前端不渲染）。
type PermGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// PermGroups 与顶栏顺序一致，用户菜单排在管理后台之后。首页、排名等空组不展示。
var PermGroups = []PermGroup{
	{"home", "首页权限"},
	{"problem", "题库权限"},
	{"course", "课程权限"},
	{"list", "题单权限"},
	{"contest", "比赛权限"},
	{"class", "班级权限"},
	{"discussion", "讨论权限"},
	{"rank", "排名权限"},
	{"submission", "提交权限"},
	{"admin", "管理后台权限"},
	{"user", "用户权限"},
}

// PermCatalog 权限位目录（展示顺序即后台勾选顺序；备份类操作归入管理后台权限）。
var PermCatalog = []PermInfo{
	{PermProblemViewAll, "题库全量可见", "可见隐藏题与比赛/考试锁定中的题，可直接向隐藏题提交", "problem"},
	{PermProblemCreate, "新建题目", "在题库中网页新建题目（不含批量导入，批量导入见独立位）", "problem"},
	{PermProblemImport, "批量导入题目", "题包批量导入（来源 soj/hydro）及导入进度查看与取消；不含网页新建（v0.74 自「新建题目」拆分）", "problem"},
	{PermProblemEditOwn, "编辑自己的题目", "编辑自己导入的题目的题面与隐藏标记", "problem"},
	{PermProblemEditAll, "编辑任意题目", "不受题目属主限制", "problem"},
	{PermProblemDataDownload, "下载数据", "下载题目测试数据包（zip，含造数据脚本等存档文件）；每周可下载题数由系统设置限定，无此权限不可下载", "problem"},
	{PermSolutionManage, "题解管理", "置顶题解、删除他人题解（满分用户均可发布自己的题解）", "problem"},
	{PermCourseManage, "课程管理", "管理全站课程及草稿，可导入、下载和发布可执行的 HTML 课件，仅授予可信任的教师", "course"},
	{PermListManage, "题单管理", "创建题单；编辑/删除仅限题单创建者与 root，不受此位约束", "list"},
	{PermListReorder, "调整题单排序", "在题单页拖动调整题单的展示顺序（全局次序）；默认仅 root", "list"},
	{PermListDelete, "删除任意题单", "可删除任意人的题单；创建者删除自己的题单不受此位限制", "list"},
	{PermContestBankCreate, "创建主题库比赛", "发起全站比赛", "contest"},
	{PermContestScoreView, "查看比赛/考试成绩表", "可查看比赛与考试的成绩表（各题得分与排名）；仍受场次「开启成绩表」开关与结果发布状态约束，组织者不受限。default 角色默认无此位", "contest"},
	{PermContestScoreDetail, "查看比赛/考试成绩表详情", "在比赛/考试成绩表中点看指定用户某题的提交明细与代码（AC 与各次通过状态）；组织者与「查看用户提交明细」持有者不受限。default 角色默认无此位", "contest"},
	{PermClassCreate, "创建班级", "建班并成为建班人", "class"},
	{PermClassEditAll, "修改全部班级", "可编辑任意班级的资料与内容（班级名称/公告、作业、考试、课堂 PK、成员管理与邀请码），不限于自己建/管理的班；转让/解散/可见性切换仍限建班人与 root", "class"},
	{PermClassEditOwn, "修改自己的班级", "可编辑自己建班或任班级管理员的班级（资料、作业、考试等）；关闭后建班人也无法编辑（root 不受限）。default/admin 默认开启", "class"},
	{PermClassViewAll, "查看全部班级", "只读透视：可见任意班级（含私密班）的详情、作业、考试与成员；邀请码仍仅建班人与班级管理员可见，管理操作与提交不可用", "class"},
	{PermClassLeave, "退出班级", "成员可自行退出所在班级；关闭后只能由老师移出（default 角色默认关闭）", "class"},
	{PermAssignmentScoreView, "查看班级作业成绩表", "班级成员可查看本班作业的完整成绩表（全班各题得分与排名）；关闭后只能看到自己的完成进度。点看他人提交代码仍受「查看用户提交明细」或该题满分约束，不随此位放开", "class"},
	{PermDiscussCreate, "发讨论贴", "在全站、题目和比赛讨论区发主帖、回复及修改自己的主帖。普通用户默认关闭。", "discussion"},
	{PermDiscussEditOthers, "编辑他人讨论", "修改可见的他人主帖，保留原作者署名。仅 root 默认持有，不包含删帖、版务或编辑回复。", "discussion"},
	{PermDiscussPromote, "推荐讨论", "置顶、加精及撤销推荐。此权限不开放管理后台或比赛私密提问。", "discussion"},
	{PermDiscussManage, "管理讨论", "删除他人主帖或回复、锁定与解锁、处理举报和禁言，以及处理比赛私密提问。可进入后台讨论区管理。", "discussion"},
	{PermDiscussRateExempt, "发帖不限速", "讨论发帖/回复不受全站讨论限速约束", "discussion"},
	{PermNotifyBroadcast, "全站公告广播", "向全员发站内通知公告（受每日频次约束）；默认仅 root", "discussion"},
	{PermSubmissionViewAll, "查看全部提交", "提交记录总表与他人的提交详情/代码", "submission"},
	{PermSubmissionViewUser, "查看用户提交明细", "榜单/进度表中点看指定用户在某题的全部提交（含代码与测试点明细）", "submission"},
	{PermSubmissionRejudge, "重测", "单独重测任意提交 + 题目维护卡的「批量重测本题」；默认不随任何角色开启（含 admin），需 root 在角色矩阵手动授予。比赛/考试的「重测本场」仍限组织者，不受此位约束", "submission"},
	{PermSubmissionScoreCancel, "取消成绩", "将一条已出结果的提交整体作废（得分归零、状态「成绩已取消」，榜单/进度/经验同步回退），可填写原因供学生查看；可一键恢复原判题结果。默认不随任何角色开启（含 admin），需 root 在角色矩阵手动授予", "submission"},
	{PermSubmissionRateExempt, "提交不限速", "提交不受全站每分钟限速约束", "submission"},
	{PermAdminUserManage, "用户管理", "管理后台：建号/改角色/重置密码；非 root 仅限普通用户，赋别的角色或改持该角色账号须对方权限不超过自己（root 角色仅 root 可动）", "admin"},
	{PermAdminSettings, "系统设置", "管理后台：公告与提交限速等站点设置", "admin"},
	{PermBackupRun, "备份下载", "一键备份到本地（加密归档下载）", "admin"},
	{PermBackupKeys, "备份密钥管理", "切换备份密钥模式、查看 Tier 1 私钥（敏感，建议仅 root）", "admin"},
	{PermUserNicknameEdit, "修改昵称", "允许用户在本人的个人设置中修改昵称；关闭后只能由管理员在用户管理中修改", "user"},
	{PermUserUsernameEdit, "修改用户名", "在用户管理中修改任意用户的登录用户名（改名后原用户名即释放，登录与展示即时切换）；默认仅 root 开启，admin 无此位", "user"},
}

// permIndex 目录索引。
var permIndex = func() map[string]bool {
	m := make(map[string]bool, len(PermCatalog))
	for _, p := range PermCatalog {
		m[p.ID] = true
	}
	return m
}()

// PermExists 权限位是否在目录中（不含 "*"）。
func PermExists(id string) bool { return permIndex[id] }

// PermIDs 目录 id 列表（root 生效权限全集展开用）。
func PermIDs() []string {
	ids := make([]string, 0, len(PermCatalog))
	for _, p := range PermCatalog {
		ids = append(ids, p.ID)
	}
	return ids
}

// ValidPermSet 校验一组权限位：全部在目录内、不含 "*"、无重复。
func ValidPermSet(perms []string) bool {
	seen := make(map[string]bool, len(perms))
	for _, p := range perms {
		if p == PermAll || !permIndex[p] || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}

// EffectivePerms 计算角色的生效权限位：root 展开为全目录；其余过滤掉目录外的残留
// （权限位从目录移除后，角色文档里的旧值自动失效）。
func EffectivePerms(r *Role) []string {
	if r == nil || r.ID == RoleRoot {
		return PermIDs()
	}
	out := make([]string, 0, len(r.Perms))
	for _, p := range r.Perms {
		if permIndex[p] {
			out = append(out, p)
		}
	}
	return out
}

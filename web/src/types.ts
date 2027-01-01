// 与后端 internal/server 各 handler 返回的 JSON 字段一一对应
export interface ApiResponse<T> {
  code: number
  message?: string
  data: T
}

export interface User {
  id: number
  username: string
  nickname: string
  role: string
  perms?: string[] // 生效权限位（root 展开为全目录）；仅登录态接口返回
  pwdRemind?: boolean // 首登改密提醒（批量建号/管理员建号/重置密码置位；改密或跳过清除）
}

export interface LoginResult {
  token: string
  user: User
}

// 统一选题器（v0.7.3 ProblemPicker）的已选条目：带标题保序，hidden/duplicate 为组织者视角
// edit_problems 里保留的标记（候选列表一律排除隐藏题与重复题）
export interface PickedProblem {
  id: number
  title: string
  hidden?: boolean
  duplicate?: boolean
}

export interface ProblemListItem {
  id: number
  title: string
  hidden?: boolean
  duplicate?: boolean // 重复题标记（v0.47）：学生端不可见，特权视角灰 tag 展示
  has_cases?: boolean // 无测试数据空壳题（v0.6.1 验收反馈）：题库列表「无数据」小提示
  difficulty?: number // 难度 1–10（v0.11；缺省展示按 D3）
  locked?: boolean
  contest_id?: number
  exam_id?: number
  lock_kind?: 'contest' | 'exam'
  lock_phase?: string
  submit_count?: number // 公开态提交数（通过率展示用）
  accepted_count?: number // 其中 AC 的提交数
  status?: string // 我的最高分提交状态（登录才返回，全称如 Accepted/Wrong Answer）
  my_score?: number // 该提交的得分
  favorite?: boolean // 我是否已收藏（v0.86，登录才返回，仅命中时下发）
  tags?: number[] // 标签树节点 ID，名字由前端标签树映射
  type?: string // 题型（v0.9）：空 = 传统题；objective / function / interactive 显示徽章
  kind?: string // 客观题小类（single/multiple/judge/blank），仅 objective 时返回
}

// 标签树（v0.5.5）：嵌套 children 表达层级，数组顺序即展示顺序
export interface TagNode {
  id: number
  name: string
  children?: TagNode[]
}

export interface TagTreeResult {
  nodes: TagNode[]
}

// 管理面板读（GET /admin/tagtree）：树 + 每节点被引用题数（key 为节点 ID 字符串，未出现 = 0）
export interface AdminTagTreeResult {
  nodes: TagNode[]
  counts: Record<string, number>
}

// ---------- 来源库（v0.12） ----------

// 公开来源元数据（GET /sources/meta）：建题表单 datalist 建议名 + 题库筛选年份选项
export interface SourceMetaResult {
  names: string[]
  years: number[]
}

// root 来源面板条目（GET /admin/sources）：引用数按题目侧实时聚合
export interface SourceEntry {
  id: number
  name: string
  type: string // 空 = 未分类
  refs: number
}

// ---------- 批量导入（v0.15） ----------

// 单题导入结果（结果流条目）
export interface BatchImportResult {
  name: string
  status: 'ok' | 'skipped' | 'failed'
  pid?: number
  title?: string
  reason?: string
}

// 导入任务进度快照（GET /admin/problems/import/status）
export interface BatchImportStatus {
  state: 'idle' | 'running' | 'done' | 'cancelled' | 'failed'
  /** v0.18.2 导入阶段：extracting = 解压+识别中（total 未定，前端出不定态提示）| importing = 逐题导入 */
  phase?: 'extracting' | 'importing'
  /** v0.18.2 解压实时进度（字节；extracting 期有值，前端换算百分比） */
  extract_done?: number
  extract_total?: number
  total: number
  done: number
  ok_count: number
  fail_count: number
  skip_count: number
  /** 后端恒返回数组（v0.18.2 修复）；类型上保留可空以防御旧后端/异常帧 */
  results?: BatchImportResult[] | null
  error?: string
  by?: string
  started_at?: string
  ended_at?: string
}

// 标签树保存被拒（删除被引用标签）时 failData 附带的引用题目明细
export interface TagRefProblem {
  id: number
  title: string
  tags: string[]
}

export interface ProblemListResult {
  list: ProblemListItem[]
  total: number
}

// 客观题小类（v0.9）
export type ObjectiveKind = 'single' | 'multiple' | 'judge' | 'blank'

// 客观题单小题对外视图（GetProblem questions；不含答案/解析）
export interface ObjectiveQuestionView {
  index: number
  stem: string
  stem_html: string // 写入时渲染缓存（v0.53 渲染收口）
  kind: ObjectiveKind
  options: string[]
  blank_count: number
  score: number
}

// 客观题整卷完整定义（满分∨老师门槛下的 questions_full；编辑回填也用它）
export interface ObjectiveQuestionFull {
  stem?: string
  stem_html?: string // 写入时渲染缓存（v0.53）；编辑回填忽略
  kind: ObjectiveKind
  options?: string[]
  answer?: number[]
  blanks?: { accept: string[]; case_sensitive?: boolean }[]
  explanation?: string
  explanation_html?: string // 写入时渲染缓存（v0.53）
  score?: number
}

// 客观题单小题编辑草稿（建题/编辑表单 → question_json）
export interface ObjectiveQuestionDraft {
  stem: string
  kind: ObjectiveKind
  options: string[]
  answer: number[]
  blanks: { accept: string[]; case_sensitive?: boolean }[]
  explanation: string
  score: number
}

// 客观题整卷作答（提交用）
export interface ObjectiveAnswer {
  answer?: number[]
  blanks?: string[]
}

export interface ProblemDetail {
  list?: { id: number; title: string }
  favorite?: boolean // 缺省时隐藏入口，false 表示可收藏但尚未收藏
  id: number
  title: string
  description: string // 题面（Markdown，v0.8 起单一事实源）
  description_html?: string // 渲染缓存（v0.30 写入时渲染；空 = 回退 md 客户端渲染）
  type?: string // 题目类型（v0.9）：空/default = 传统题；objective = 客观题；function = 函数题
  questions?: ObjectiveQuestionView[] // 客观题整卷（脱敏视图）
  questions_full?: ObjectiveQuestionFull[] // 完整定义（满分∨老师门槛）
  function?: { has_driver: boolean; has_template: boolean; template_code?: string } // 函数题（v0.9.1）
  interactive?: { has_interactor: boolean } // 交互题（v0.9.2）
  time_limit_ms: number
  memory_limit_kb: number
  difficulty?: number // 难度 1–10（v0.11；缺省展示按 D3）
  meta_tags?: number[] // 来源标签树节点 ID（2026-10-25 双树：地区/赛事/题库/年份/其他）
  compare?: string
  float_tolerance?: number
  has_checker?: boolean
  has_cases?: boolean // 无测试数据空壳题（v0.6.1 验收反馈）：详情提示 + 禁提交
  has_subtasks?: boolean
  hidden?: boolean // 隐藏 / 标重复的当前态：编辑页回填，随「确认修改」保存
  duplicate?: boolean // 重复题标记（v0.47）：学生端不可见
  can_edit_statement?: boolean
  can_view_others?: boolean
  can_view_solutions?: boolean
  /** 玉解锁（v0.33-②）：解锁价（难度 × 系数）与已解锁态——未达门槛的学生视角 */
  solution_unlock_price?: number
  solution_unlocked?: boolean
  file_io_input?: string
  file_io_output?: string
  locked?: boolean
  lock_kind?: 'contest' | 'exam'
  contest_id?: number
  contest_title?: string
  exam_id?: number
  exam_title?: string
  masked?: boolean
  tags?: number[] // 标签树节点 ID（题目信息卡展示，名字由前端标签树映射）
  submit_count?: number // 公开态提交数（题目信息卡）
  accepted_count?: number // 其中 AC 的提交数
  challenge?: { eligible: boolean; sec: number } // 挑战模式（v0.23）：资格 + 生效时长（服务端权威）
  challenge_time_sec?: number // 原始覆盖配置（编辑回填；0/缺省 = 按难度默认）——仅编辑者下发
  video_url?: string // 答案解析视频原始链接（编辑回填）——仅编辑者下发
  solution_video_url?: string // 答案解析视频（展示侧，满分∨老师门槛；无链接缺省）
}

// 挑战模式（v0.23）
export interface ChallengeStartResult {
  id: number
  started_at: number // Unix ms
  deadline_at: number
  sec: number
}

export interface ChallengeSessionView {
  id: number
  status: 'running' | 'ac' | 'timeout' | 'quit'
  started_at: number
  deadline_at?: number // running 态
  remaining_ms?: number
  finished_at?: number
  duration_ms?: number // AC 态
  chars_per_sec?: number
}

// 题内榜单行（v0.23 三榜）
export interface BoardRow {
  rank: number
  uid: number
  nickname: string
  username?: string
  value?: number // 用时榜 ms / 内存榜 KB
  duration_ms?: number // 挑战榜
  chars_per_sec?: number
  lang: string
  submission_id?: number
  created_at: number
}

export interface BoardsResult {
  can_view_boards: boolean // 时间/内存榜门槛（满分∨特权）；挑战榜恒登录可见
  challenge: BoardRow[] | null
  time: BoardRow[] | null
  mem: BoardRow[] | null
}

// 自测直跑结果（v0.23）
export interface SelfTestResult {
  status: string
  stdout: string
  stderr: string
  time_ms: number
  mem_kb: number
  truncated: boolean
}

export interface Submission {
  id: number
  user_id: number
  username: string
  nickname?: string // 提交列表下发（v0.75）：「选手」列昵称优先展示，缺省回退 username
  problem_id: number
  problem_title: string
  language: string
  status: string
  time_ms: number
  memory_kb: number
  score: number
  code?: string
  answers?: ObjectiveAnswer[] // 客观题整卷作答（v0.9.3，与代码同门槛回传）
  is_objective?: boolean
  error_info?: string
  created_at: string
  contest_id?: number
  contest_title?: string
  exam_id?: number
  exam_title?: string
  detail?: CaseResult[]
  game?: SubmissionGame // 开箱数据（v0.41，本人终态可见）
  score_cancelled?: boolean // 取消成绩（v0.97.29）：纪律作废，状态翻 Cancelled、原始结果归档可恢复
  score_cancelled_reason?: string // 取消原因（可选）：本人 ∨ 提交管理特权视角下发
  // 逐点进度（v0.98）：判题期瞬态信号与 status 同级（终态字段已清，省略）
  case_done?: number
  case_total?: number
  stage?: string // compile | run
}

// ---- SSE 推送事件载荷（v0.98 全站后端推送；与后端 server/events.go 逐字对齐） ----

// sub / suball 主题：提交生命周期信号（notify-then-fetch——载荷只是信号，取数走既有 GET）
export interface SubPushEvent {
  sid: number
  kind: 'status' | 'progress'
  status?: string
  race_id?: number
  challenge?: number
  case_done?: number
  case_total?: number
  stage?: string // compile | run（判题中阶段）
}

// race 主题：课堂 PK / 挑战对局信号
export interface RacePushEvent {
  race_id: number
  kind: 'start' | 'settle' | 'cancel' | 'update'
  sid?: number
}

// task 主题：后台任务进度（import/backup/tidy/organize/similarity）
export interface TaskPushEvent {
  job: 'import' | 'backup' | 'tidy' | 'organize' | 'similarity'
  state: string // running | done | failed | cancelled
  done?: number
  total?: number
}

// ---- 代码查重 + AI 代写线索（v0.104.12）：范围 = 作业 | 比赛 / 考试 ----

export type SimScopeKind = 'assignment' | 'round'

// 范围参数（各接口共用：GET 走 query、POST 启动扫描走请求体）
export interface SimScopeQuery {
  kind: SimScopeKind
  round?: 'contest' | 'exam' // kind=round 时必带
  id: number
}

// 范围摘要（GET /similarity/scope）：标题、人数、题数、提交数、是否已有结果
export interface SimScopeInfo extends SimScopeQuery {
  title: string
  students: number
  problems: number
  submissions: number
  start?: string | null // 场次开考时间
  cached: boolean
}

// 扫描状态（GET /similarity/scan/status）
export interface SimStatus {
  state: 'idle' | 'running' | 'done' | 'cancelled' | 'failed'
  phase?: 'fetch' | 'scan' // running 时：取数 / 比对
  done?: number
  total?: number
  error?: string
  by?: string // 发起人
  cached?: boolean // done 且来自缓存
  started_at?: string
  ended_at?: string | null
}

// 一份代表提交（每生每题：最早一次 AC，否则最后一次）；被相似对 / 组 / 线索行按下标引用
export interface SimRep {
  sid: number
  uid: number
  uname: string
  pid: number
  lang: string
  status: string
  at: string
  prev_sid?: number // 同题上一份提交（提交突变线索对比用）
  lines: number
  tokens: number
  short?: boolean // 过短 / 语言不支持，未比对
}

// 比对结果：sim = 较短一份被相同片段覆盖的比例；verbatim = 原文（变量名不归一）同口径
export interface SimMatch {
  sim: number
  sim_a: number
  sim_b: number
  verbatim: number
  longest: number // 最长相同片段（词法单元）
  longest_lines: number
  chains: number // 相同片段数
  pivot_only: boolean // 大组里只与枢轴比过
}

export interface SimPair extends SimMatch {
  a: number // SimResult.reps 下标
  b: number
}

export interface SimGroup {
  pid: number
  members: number[] // SimResult.reps 下标
  max_sim: number
}

export type SimHintCode = 'markers' | 'style' | 'jump' | 'early' | 'streak' | 'group'

export interface SimHint {
  code: SimHintCode
  title: string
  detail: string
  evidence?: string[]
}

export interface SimSignalRow {
  rep: number // SimResult.reps 下标
  hints: SimHint[]
}

export interface SimStats {
  submissions: number // 本次扫描的候选提交数，与缓存结果同时取得
  reps: number // 满足长度要求的代表提交，包含单独一份的情况
  short: number
  unavailable: number
  comparable: number // 同题、同语言家族内存在比对对象的代码份数
  max_sim: number // 调整最低相似度前保留的最大值
  students: number
  problems: number
  pairs: number
  groups: number
  signals: number
  truncated: boolean
  dropped?: string[] // 被按课堂模板剔除的惯用语类别
}

export interface SimResult {
  reps: SimRep[]
  pairs: SimPair[]
  groups: SimGroup[]
  signals: SimSignalRow[]
  stats: SimStats
  threshold: number
}

// 对照弹窗一侧（GET /similarity/pair）
export interface SimPairSide {
  sid: number
  uid: number
  uname: string
  lang: string
  status: string
  at: string
  code: string
  renamed: string // 变量名归一文本（v1、v2…，标准库名保留）
  lines: number
  score_cancelled: boolean // 已取消成绩（回库取的最新态；对照弹窗的取消钮据此显隐）
}

export interface SimPairData {
  a: SimPairSide
  b: SimPairSide
  match: SimMatch
}

// 只取一份代码（线索弹窗）：同一接口不带 b
export interface SimCodeResp {
  a: SimPairSide
}

// 单个测试点结果（与后端 CaseResult 对应）
export interface CaseResult {
  index: number
  status: string
  time_ms: number
  memory_kb: number
  msg?: string // 失败明细（如 超出时间限制 / 未生成输出文件 x.out），AC 为空
}

export interface SubmissionListResult {
  list: Submission[]
  total: number
}

/** 排行榜行（v0.100 四榜合一）：服务端整表下发，行不带名次——名次由前端按当前排序列在内存算。 */
export interface RankItem {
  rank?: number // 前端计算：当前视图里的位置（从 1 起）；未上榜为空
  user_id: number
  username: string
  nickname: string
  avatar_url?: string // QQ 头像直链（v0.100.2）：设置页「QQ头像」开关开且填了 QQ 时下发；缺省回退首字头像
  solved: number // 解题数（已删题目的 AC 不计）
  level?: number // 学生等级 1–10
  xp?: number // 经验累计（排序副键，随接口下发但不展示）
  combo_cur: number // 当前连击（只在判错时断）
  combo_best: number // 历史连击
  streak_days: number // 坚持天数（断更读出为 0）
  streak_best: number // 历史坚持
}

// 选人筛选用账号条目（GET /users/lookup；提交记录/所有代码的「选手」下拉）
export interface LookupUser {
  id: number
  username: string
  nickname: string
}

// ---------- 用户公开主页（v0.17，GET /users/:id/profile） ----------

// 首次 AC 条目：服务端全量下发（隐藏题已按观察者权限剔除），时间窗前端本地切
export interface UserPageFirstAC {
  pid: number
  title: string
  difficulty: number
  hidden?: boolean
  first_ac_at: string
}

// 主页最近 20 条公开提交，按 pid 跳转题面
export interface UserPageRecent {
  id: number
  pid: number
  title: string
  difficulty?: number
  tags?: number[]
  status: string
  score: number
  lang?: string
  created_at: string
}

// 比赛历史行：status = 场次时段；result 仅结束后出现——
// hidden = 隐藏期未过（成绩未公布），published = 已公布（rank/score 随之下发）
export interface UserPageContest {
  id: number
  title: string
  status: 'scheduled' | 'running' | 'ended'
  start: string
  end: string
  result?: 'hidden' | 'published'
  rank?: number
  score?: number
  total_users?: number
}

export interface Achievement {
  code: string
  name: string
  desc: string
  tier: 'bronze' | 'silver' | 'gold' | 'color'
  icon: string
  unlocked_at?: string
}

export interface StarProgress {
  tag_id: number
  solved: number
  total: number
  lit: boolean
}

export interface StarProblem {
  pid: number
  title: string
  difficulty: number
  solved: boolean
}

// 主页聚合数据（本人与他人统一视图，无私有区块）
export interface UserPage {
  game: NonNullable<UserProfile['game']>
  display_badges?: string[]
  id: number
  username: string
  nickname: string
  created_at: string
  school?: string
  grade?: string
  region?: string // 地区（v0.23；公开开关开时下发）
  gender?: string // 资料公开开关开时下发（v0.23）
  qq?: string
  avatar_url?: string // QQ 头像直链（绑定开关开 + 已填 QQ 时下发；缺省回退首字头像）
  level?: LevelBadgeInfo
  rank?: { rank: number; solved: number } // 全站排名（同排行榜口径）
  stats: {
    submissions: number
    accepted: number
    ac_rate: number
    answers_accepted?: number // 讨论区被采纳解答数（v0.24；无记录缺省）
  }
  recent?: UserPageRecent[]
  first_ac?: UserPageFirstAC[]
  contests?: UserPageContest[]
}

// ---------- 等级体系（v0.11） ----------

// 等级配置公开视图（GET /api/levels）：徽章与进度渲染所需
export interface LevelConfigInfo {
  names: string[] // Lv.1–10 名称文字
  difficulty_names?: string[] // 难度 1–10 档展示名（缺省与等级名相同）
  difficulty_notes?: string[] // 每档难度各一条说明（题库说明卡逐档展示；空档不显示）
  thresholds: number[] // 达 Lv.2–10 的累计 XP（9 项）
  effects_enabled: boolean
  effects_tiers: boolean[]
  autocomplete_min_level?: number // 代码自动补全解锁等级（缺省按 4）
}

// root 等级面板（GET/PUT /admin/levelconfig）
export interface AdminLevelConfig {
  names: string[]
  difficulty_names: string[]
  difficulty_notes: string[] // 学生说明（题库说明卡 + 建题提示展示；≤100 字）
  difficulty_ai_notes: string[] // AI 整理说明（详细知识点与难度锚点，≤2000 字；学生端不可见，空档回退学生说明）
  thresholds: number[]
  effects_enabled: boolean
  effects_tiers: boolean[]
}

// /me/profile 附带的当前用户等级信息（聚合失败省略）
export interface LevelBadgeInfo {
  level: number
  xp: number
  next_xp?: number
}

// 管理端视角的用户等级信息（含经验调整合计，可负）
export interface UserLevelInfo {
  level: number
  xp: number
  next_xp?: number
  adjust?: number
}

export interface ClassCard {
  id: number
  name: string
  intro: string
  owner_id: number
  difficulty?: number
  member_count: number
  assignment_count: number
  private: boolean
  created_at: string
  joined: boolean
  pinned?: boolean // 当前用户是否置顶（个人视角 marks；仅已入班可置顶/拖动）
}

// ---------- 作业（班级题目清单，即时出分） ----------

export interface AssignmentListItem {
  id: number
  title: string
  intro: string
  problem_count: number
  created_at: string
  solved: number // 当前用户满分通过题数（班级作业卡进度条）
}

// 课堂 PK（v0.42）：班级同题手速挑战赛（发起/榜单/结算同构视图）
export interface ClassRaceRow {
  rank: number
  uid: number
  username: string
  duration_ms: number
  at: number
}

export interface ClassRaceView {
  id: number
  class_id: number
  pid: number
  ptitle: string
  host_uid: number
  host_name: string
  bonus: boolean
  status: 'running' | 'settled' | 'cancelled'
  started_at: number // 毫秒（发起倒计时期间 > now）
  deadline_at: number
  remaining_ms?: number // running 且未截止
  countdown_ms?: number // 发起倒计时期间
  winner_uid?: number
  winner_name?: string
  settled_at?: number
  board: ClassRaceRow[]
  my_rank: number // 榜外 0
  my_ms: number
}

export interface AssignmentProblem {
  id: number
  title: string
  difficulty?: number // 难度档（2026-10-27 作业题目表新增难度列；缺省渲染横杠）
  contest_id?: number
  exam_id?: number
  submitted?: boolean
  status?: string
  my_score?: number
  favorite?: boolean
  tags?: number[]
  submit_count?: number
  accepted_count?: number
  result_hidden?: boolean
}

export interface AssignmentDetail {
  created_at: string
  id: number
  class_id: number
  class_name?: string // 面包屑首段（v0.77）
  title: string
  intro: string // 作业说明（Markdown，v0.8 起单一事实源）
  intro_html?: string // 渲染缓存（v0.30 写入时渲染；空 = 回退 md 客户端渲染）
  problems: AssignmentProblem[]
  edit_problems?: { id: number; title: string; hidden?: boolean }[] // 管理员调整题目用完整清单
  manageable: boolean
}

export interface ProgressCell {
  pid: number
  tries: number
  best: number
  errors: number
  solved: boolean
}

export interface ProgressRow {
  uid: number
  username: string
  nickname: string
  attempted: number
  solved: number
  total: number
  rank: number
  level?: number // 学生等级（v0.11；聚合失败省略）
  problems: ProgressCell[]
}

// AI 生成作业/考试总结（v0.97）：即用即走不落库，前端弹窗复制即走
export interface SummaryResult {
  summary: string
}

// 点名表学生行（v0.97：总结勾选名单；老师由服务端权威判定后整行剔除，
// checked = 默认勾选——作业做过≥1题 / 考试有提交；0 题学生列出供老师手勾）
export interface RollcallStudent {
  uid: number
  name: string
  hint: string
  checked: boolean
}

export interface ClassMember {
  uid: number
  username: string
  nickname?: string // 昵称（v0.91 成员表昵称列，读时回填可空）
  role: string
  joined_at: string
  is_owner: boolean
}

export interface ClassDetail {
  difficulty?: number
  member_count?: number
  id: number
  name: string
  intro: string // 班级公告（Markdown，v0.8 起单一事实源）
  intro_html?: string // 渲染缓存（v0.30）
  owner_id: number
  private: boolean
  created_at: string
  joined: boolean
  manageable: boolean
  leaveable?: boolean // 可退出班级（v0.7.2：class.leave 权限位 + 建班人空班例外，后端计算）
  invite_code?: string
  members?: ClassMember[]
}

export interface AdminUser {
  id: number
  username: string
  nickname: string
  role: string
  locked_until?: string // 锁定中（v0.14 登录失败锁定）才有值，ISO 时间
  // 资料（v0.34）：管理端列表/编辑弹窗回填（grade 为显示名，空串 = 未设置）
  email?: string
  phone?: string
  gender?: string
  grade?: string
  school?: string
  region?: string
}

// ---------- 安全日志（v0.14，root 后台） ----------

export interface SecurityLogItem {
  at: string
  type: string // login_success | login_failure | login_locked | password_change | password_reset_admin | rate_limited | uid_change | role_change | invite_locked
  uid: number
  username: string
  ip: string
  ua: string
  detail: string
}

// 重复题扫描（v0.18.1 立项；v0.47 相似度判重）：标题+题面归一化相似度 ≥80% 的
// 疑似重复组，只列出不自动删（面板内一键标重复）
export interface DuplicateGroup {
  title: string
  preview: string // 题面前 80 字
  similarity: number // 组内最低相似度 0–1（v0.47）
  problems: {
    id: number
    title: string
    type: string
    hidden: boolean
    duplicate: boolean
    created_by: number
    created_at: string
  }[]
}

// 种子题管理（后台面板）：种子目录 ↔ 库内对账与清除/重部署结果
export interface SeedRow {
  dir: string // 种子目录名
  title: string // 期望标题（problem.yaml title > 目录名回退）
  exists: boolean // 库内已部署
  pid?: number // 已部署时的库内题号
  db_title?: string // 已部署时的实际标题
  submissions: number // 该题现有提交数（清除将一并删除）
}

export interface SeedOutcome {
  dir: string
  status: 'imported' | 'skipped' | 'failed'
  pid?: number
  title?: string
  reason?: string
}

export interface SeedClearStats {
  problems: number
  pids: number[]
  submissions: number
  challenges: number
  solutions: number
  discussions: number
  replies: number
}

export interface SeedStatus {
  seed_dir: string
  marked: boolean
  rows: SeedRow[]
}

// ---------- 题单（v0.18.3，GET /lists*） ----------

// 章节树节点（提交/存储形态）：题挂叶子、章最多两层、单章不混挂
export interface ListEntry {
  title: string
  desc?: string
  problems?: number[]
  children?: ListEntry[]
}

// 编辑器草稿节点：题带标题（保序展示与拖拽）
export interface ListEntryDraft {
  title: string
  desc: string
  problems: PickedProblem[]
  children: ListEntryDraft[]
}

export interface ListCard {
  id: number
  title: string
  intro: string
  hidden?: boolean
  created_at: string
  created_by: number
  chapter_count: number
  problem_count: number
  solved: number
  difficulties: number[]
  participants: number
  manageable: boolean
}

// 详情条目：题目摘要 + 我的最高分状态（v0.87 命名层统一：pid→id、score→my_score，
// 与题库/比赛/作业列表条目同一概念同一字段名；v0.89 收藏铺开补 favorite/通过率）
export interface ListProblemEntry {
  id: number
  title: string
  difficulty: number
  hidden?: boolean
  duplicate?: boolean // 重复题标记（v0.47）：特权视角展示
  locked?: boolean
  lock_kind?: string
  status?: string
  my_score?: number
  favorite?: boolean
  submit_count?: number
  accepted_count?: number
  tags?: number[]
}

export interface ListSection {
  no: string
  title: string
  desc?: string
  problems: ListProblemEntry[]
}

export interface ListChapter {
  no: string
  title: string
  desc?: string
  problems: ListProblemEntry[]
  sections: ListSection[]
}

export interface ListDetail {
  id: number
  title: string
  intro: string
  intro_html?: string // 渲染缓存（v0.30）
  hidden?: boolean
  created_at: string
  manageable: boolean
  total: number
  solved: number
  difficulties: number[]
  chapters: ListChapter[]
}

export interface ListRankItem {
  rank: number
  uid: number
  username: string
  nickname: string
  solved: number
  level?: number
}

export interface ListRankResult {
  total: number
  page: number
  page_size: number
  items: ListRankItem[]
  me: { rank: number; solved: number } | null
}

// 作业「从题单复制」拍平结果（隐藏题一律跳过并计数）
export interface ListFlat {
  title: string
  items: { id: number; title: string }[]
  skipped_hidden: number
}

// ---------- 题单 AI 一键整理（v0.71，POST /lists/:id/organize/*） ----------

// 整理建议条目（叶分组预览行）
export interface ListOrganizeItem {
  pid: number
  title: string
  difficulty: number
  hidden?: boolean // 应用进草稿时保真红标
  mounted?: boolean // 发起时已挂在本题单（include_mounted 模式的重排对象）
}

// 叶分组建议（groups 顺序 = 大纲叶序，前端按序直渲染）
export interface ListOrganizeGroup {
  key: string // 'ch:i' | 'sec:i-j'（与编辑器草稿叶口径一致）
  label: string
  items: ListOrganizeItem[]
}

// 终态建议全量（done 全量 / cancelled 部分保留；failed 由 status 呈现不进此形态）
export interface ListOrganizeSuggest {
  state: 'done' | 'cancelled'
  total: number
  done: number
  failed_batches: number
  groups: ListOrganizeGroup[]
  unmatched: ListOrganizeItem[]
}

// 任务进度（轻量轮询快照；无本列表任务 = { state: 'idle' }；建议不进轮询响应）
export interface ListOrganizeStatus {
  state: 'idle' | 'running' | 'done' | 'cancelled' | 'failed'
  list_id?: number
  include_mounted?: boolean
  from?: number // 题号范围（0 = 不限）
  to?: number
  total?: number
  done?: number
  failed_batches?: number
  error?: string
  by?: string
  started_at?: string
  ended_at?: string
}

// 发起参数：chapters 传编辑草稿当前值（未保存结构也参与）；题号/难度/知识点/来源
// 筛选同为题库拉取侧条件（维内并集、维间交集，同题库列表页口径），include_mounted
// 纳入的已挂题不受收窄（含隐藏/重复）
export interface ListOrganizeRunBody {
  chapters: ListEntry[]
  include_mounted?: boolean
  from?: number
  to?: number
  difficulty?: number[]
  tags?: number[]
  meta?: number[]
}

// ---------- 个人设置（v0.4.8） ----------

// 用户偏好：跟随账号存储，前端消费（默认语言/代码模板/MD 编辑模式）
export interface CodeFormat {
  indentOnly: boolean
  attachBrace: boolean
  compactOperators: boolean
  compactKeywords: boolean
  compactCommas: boolean
  keepBlankLines: boolean
}

export interface UserPrefs {
  codeWrap?: boolean
  codeFormat?: CodeFormat
  defaultLang?: string
  codeTemplates?: Record<string, string>
  autocomplete?: boolean // 代码自动补全（默认关闭；等级 ≥ 系统设置阈值方可开启，阈值默认 Lv.4）
  codeFont?: string // 编辑器字体：Consolas / Menlo / Monaco（默认 Consolas）
  codeFontSize?: number // 编辑器字号 px（12-48，默认 14）
  mdEditMode?: 'split' | 'source' | '' // Markdown 编辑器模式（v0.52 起两模式：split 分屏预览 / source 纯源码；空与存量 wysiwyg·ir·sv 读时归一 split）
  // mdTheme（Vditor 内容主题）随 v0.52 编辑器内芯换血退役：预览恒站内 .soj-md 真实排版
}

// 本人视角的个人信息（仅本人与管理员后台可见，不进任何公开接口）
export interface UserProfile {
  access?: { id: number; role: string; perms: string[] }
  username: string // 登录用户名本人可见（v0.97.24 只读展示；修改入口在用户管理）
  nickname: string
  /** 五字段自改标志（v0.34）：后端按「系统设置逐字段开关」现算（昵称再 AND 权限位） */
  editable: { nickname: boolean; gender: boolean; grade: boolean; school: boolean; region: boolean }
  gender: string
  school: string
  grade: string // 年级显示名（v0.34 结构化）；空串 = 未设置
  region: string
  qq: string
  profile_vis: { gender: boolean; school: boolean; grade: boolean; region: boolean; qq: boolean } // 资料公开开关（v0.23）
  qq_avatar: boolean // QQ 头像绑定开关（v0.23）
  avatar_url?: string // QQ 头像直链（绑定开关开 + 已填 QQ 时下发；顶栏/主页共用）
  prefs: UserPrefs
  level?: LevelBadgeInfo // 学生等级（v0.11；顶栏徽章与补全门槛提示用）
  game?: { combo_cur: number; combo_best: number; streak_days: number; streak_best: number } // v0.41
  pwdRemind?: boolean // 首登改密提醒（随 profile 下发：布局层挂载/登录后各拉一次）
}

// ---------- 题解（v0.5.2-1） ----------

export interface SolutionItem {
  id: number
  uid: number
  nickname: string
  /** QQ 头像直链：设置页「QQ头像」开关开且填了 QQ 号才带，缺省回退首字头像 */
  avatar_url?: string
  /** 作者等级：等级取数失败时省略（只渲染昵称） */
  level?: number
  /** 题解正文（Markdown，单一事实源）。列表不携带（快赢批⑥ 去双发），编辑经
   * getSolution 详情接口按需取；MdView 回退渲染场景仍可能出现 */
  content?: string
  content_html?: string // 渲染缓存（v0.30）；列表查看端的主渲染源
  pinned: boolean
  /** 点赞（v0.104.4，只有赞没有踩）：like_count 计数，liked = 当前用户已赞 */
  like_count: number
  liked: boolean
  created_at: string
  updated_at: string
}

// ---------- 备份（v0.4.9） ----------

// 备份归档下载接口路径（v0.26 任务化取包通道：调用方引用常量名即可）
export const BACKUP_DOWNLOAD_URL = '/api/admin/backup/download'

export interface BackupJobState {
  state: 'running' | 'done' | 'failed' | 'cancelled'
  tier: string
  error: string | null
  file: string | null
  file_size?: number // 成功产物体积（字节，v0.36）：面板据此决定在线下载 or 服务器取包
  started_at: string
  ended_at: string | null
}

export interface BackupStatus {
  mode: 'uninitialized' | 'tier0' | 'tier1'
  last_backup_at?: string | null
  last_backup_file?: string | null
  last_backup_size?: number // 字节（v0.36）
  last_db_at?: string | null // 分层备份（v0.15.1）：每日库备最近一次
  last_db_file?: string | null
  last_db_size?: number
  last_media_at?: string | null // 每周数据卷备最近一次
  last_media_file?: string | null
  last_media_size?: number
  job?: BackupJobState | null // 当前/最近一次备份任务（v0.26；null = 尚未跑过）
}

// 在线下载体积上限（与后端 SOJ_BACKUP_DOWNLOAD_LIMIT 默认值同源，仅用于 UI 预判；
// 服务端 403 是最终裁决）
export const BACKUP_DOWNLOAD_LIMIT_BYTES = 32 * 1024 * 1024

// ---------- 题库整理（v0.43；v0.49 双模式；v0.92 难度五源 + 整理历史；v0.94 综合 + 层级纪律） ----------

export type TidyKind = 'combo' | 'difficulty' | 'knowledge' | 'meta'

// 逐题建议（kind 专属字段按需出现；与后端 server/tidy.go TidySuggestion 对齐）。
// v0.92 难度五源判读：通过率参考档/冲突/attempted 退役；ai_error 非空 = AI 失败无建议
export interface TidySuggestion {
  pid: number
  title: string
  kind: TidyKind
  // difficulty / combo
  has_difficulty?: boolean
  cur_difficulty?: number
  suggest_difficulty?: number // 0/缺席 = 无建议（AI 失败行或越界未采纳，不出兜底）
  ai_error?: string
  // knowledge / combo
  cur_tag_ids?: number[]
  cur_tag_names?: string[]
  add_tag_ids?: number[]
  add_tag_names?: string[]
  add_auto_ids?: number[] // 父链机械补链的联动集（后台机制；建议默认全勾采纳，前端不再单显示标识）
  remove_tag_ids?: number[]
  remove_tag_names?: string[]
  dropped?: string[]
  // meta
  cur_meta_ids?: number[]
  cur_meta_names?: string[]
  suggest_meta_ids?: number[]
  suggest_meta_names?: string[]
  no_clue?: boolean
  note?: string
}

export interface TidyStatus {
  state: 'idle' | 'running' | 'done' | 'cancelled' | 'failed'
  kind?: TidyKind
  total?: number
  done?: number
  excluded?: number // 水位排除数（已整理/已设难度；redo=false 时）
  from?: number // 题号范围下界（含；0/缺席 = 不限）
  to?: number // 题号范围上界（含；0/缺席 = 不限）
  suggestions?: TidySuggestion[] // 当前页切片（服务端分页，v0.49 验收期调整）
  suggestion_total?: number // 全量条数（翻页器口径）
  error?: string
  by?: string
  started_at?: string
  ended_at?: string | null
}

// 整理历史批次（v0.92，apply 两路留痕；与后端 repo/tidyhistory.go 对齐）
export interface TidyHistoryBatch {
  id: number
  at: string
  by_uid: number
  by_name: string
  mode: 'ai' | 'manual'
  kinds: TidyKind[]
  from: number
  to: number
  applied: number
  failed: number
  message?: string
}

export interface TidyHistoryItem {
  pid: number
  title: string
  ok: boolean
  err?: string
  old_difficulty?: number // 缺席 = 未设置
  new_difficulty?: number
  old_tag_names?: string[]
  new_tag_names?: string[]
  old_meta_names?: string[]
  new_meta_names?: string[]
}

export interface TidyHistoryDetail extends TidyHistoryBatch {
  items: TidyHistoryItem[]
}

export interface TidyApplyItem {
  pid: number
  difficulty?: number
  tags?: number[]
  meta_tags?: number[]
}

// 手动整理分页题目表行（v0.49，与后端 server/tidy.go TidyManualProblems 对齐）：
// difficulty 为原始值（0 = 未设置），tags/meta_tags 为双树节点 ID
export interface TidyManualProblem {
  id: number
  title: string
  difficulty: number
  tags: number[]
  meta_tags: number[]
}

// ---------- 角色与权限位（v0.4.7） ----------

export interface PermInfo {
  id: string
  label: string
  desc: string
  group: string
}

export interface PermGroupInfo {
  id: string
  label: string
}

export interface RoleInfo {
  id: string
  name: string
  perms: string[]
  builtin: boolean
  user_count: number
}

// ---------- 比赛（v0.4） ----------

export interface ContestListItem {
  id: number
  title: string
  status: 'scheduled' | 'running' | 'ended'
  start: string
  end: string
  hidden_until?: string
  problem_count: number
  is_organizer: boolean
}

export interface ContestProblem {
  id: number
  title: string
  score: number
  contest_id?: number // 考试题被主题库比赛收录时返回：入口引导进比赛做题页（比赛优先级）
  submitted?: boolean // 当前用户在本场次是否提交过（登录才返回）
  status?: string // 当前用户本场次最高分提交状态（结果可见时返回）
  my_score?: number
  tags?: number[] // 知识点节点 ID（结果隐藏或赛时隐藏难度/知识点时不返回，前端渲染横杠）
  difficulty?: number // 难度档（同上，隐藏时不返回）
  submit_count?: number // 通过率（公开态提交；结果隐藏时不返回）
  accepted_count?: number
  result_hidden?: boolean // 该题结果/状态/标签/通过率是否对本视角隐藏
}

// ---------- 比赛/考试打印试卷（v0.10） ----------

export interface PaperQuestion {
  kind: ObjectiveKind
  stem: string
  stem_html: string // 写入时渲染缓存（v0.53）：打印页零引擎零等待
  options?: string[]
  blank_count: number
}

export interface PaperProblem {
  id: number
  title: string
  type?: string // 空 = 传统题；objective = 客观题
  description: string
  description_html?: string // 渲染缓存（v0.30）
  questions?: PaperQuestion[] // 客观题公开字段（无答案/解析/分值）
  file_io_input?: string // 比赛/考试开启文件 IO 时的英文文件名
  file_io_output?: string
  meta_tags?: number[] // 来源标签树节点 ID（2026-10-25 双树，打印带来源）
}

export interface PaperData {
  id: number
  title: string
  kind: 'contest' | 'exam' | 'problem'
  single?: boolean // 单题试卷（不显示 T1 标题行）
  file_io?: boolean
  problems: PaperProblem[]
}

export interface ContestDetail {
  meta_hidden: boolean
  id: number
  title: string
  intro: string // 赛事说明（Markdown，v0.8 起单一事实源）
  intro_html?: string // 渲染缓存（v0.30）
  status: 'scheduled' | 'running' | 'ended'
  start: string
  end: string
  hidden_until?: string
  problem_count: number
  participant: boolean
  is_organizer: boolean
  deletable: boolean
  published: boolean // 赛后隐藏期结束、结果已公开
  file_io?: boolean // 本场启用文件 IO（v0.5.2-3）
  scoreboard: boolean // v0.7：是否开启成绩表
  hide_during: boolean // v0.7：赛期内对参赛者隐藏结果
  hide_meta?: boolean // 2026-10-27：发布前对参赛者隐藏难度与知识点（比赛默认开）
  result_hidden: boolean // 当前视角是否隐藏结果
  class_id?: number // 考试归属班级（v0.5.4 起两种详情同构返回；比赛恒 0）
  class_name?: string // 考试班级名（v0.77 面包屑首段；比赛无此段）
  problems?: ContestProblem[]
  /** 玉奖池（v0.33-①，双池默认 0 不发；结算随成绩发布） */
  jade_pool?: number
  jade_part_pool?: number
  edit_problems?: { id: number; title: string; score: number; hidden?: boolean }[] // 组织者编辑用完整清单
}

// ---------- 考试（班级级赛事，v0.4.2） ----------

export interface ExamListItem {
  id: number
  title: string
  intro: string
  status: 'scheduled' | 'running' | 'ended'
  start: string
  end: string
  hidden_until?: string
  problem_count: number
  is_organizer: boolean
}

// 赛/考「我的提交」列表（v0.64 拆形，按 revealed 判别两种形态）：
// 隐藏期行 = {id,pid,created_at,language,code}（考时回看唯一通道，详情接口隐藏期 404）；
// 已揭榜行 = 瘦身状态/得分/耗时（无 code/detail，看代码走详情接口 Submission 按需取）。
export interface ContestMySubmission {
  id: number
  pid: number
  created_at: string
  language?: string
  code?: string // 仅隐藏期返回
  status?: string // 仅已揭榜返回
  score?: number
  time_ms?: number
  memory_kb?: number
  error_info?: string
  score_cancelled?: boolean // 取消成绩标记随已揭榜分支下发（v0.97.29）
  score_cancelled_reason?: string // 本人视角下发（原因可见性=本人∨特权）
}

export interface LeaderCell {
  pid: number
  score: number
  tries: number
  errors: number
}

export interface LeaderRow {
  rank: number
  uid: number
  username: string
  nickname: string
  total: number
  last_scoring_at?: string
  level?: number // 学生等级（v0.11；聚合失败省略）
  problems: LeaderCell[]
}

// ---------- 讨论区 + 站内通知（v0.24） ----------

export type DiscussScope = 'problem' | 'contest' | 'global'

export interface DiscussAuthor {
  uid: number
  nickname?: string
  username?: string
  avatar_url?: string
  level?: number
}

export interface DiscussTopic extends DiscussAuthor {
  id: number
  scope: DiscussScope
  scope_id: number
  kind: string
  title: string
  content?: string
  content_html?: string // 写入时渲染缓存（v0.53 渲染收口）：查看端唯一渲染源
  related_pids?: number[]
  list_id?: number
  tag_id?: number
  reply_count: number
  like_count: number
  pinned?: boolean
  featured?: boolean
  locked?: boolean
  folded?: boolean
  official?: boolean
  private?: boolean
  public_at?: string
  accepted_reply_id?: number
  edited?: boolean
  deleted?: boolean
  /** 悬赏（v0.33-②）：冻结总额 / 已打赏 / 剩余可打（服务端 topicJSON 下发） */
  bounty?: number
  bounty_paid?: number
  bounty_remaining?: number
  created_at: string
  last_active_at: string
  liked?: boolean
  source?: { title: string; difficulty?: number } | Pick<ContestListItem, 'title' | 'start' | 'end' | 'status'>
  reply_blocked?: string
  can_edit?: boolean
  can_manage?: boolean
  can_promote?: boolean
  can_accept?: boolean
  is_organizer?: boolean
}

export interface DiscussReply extends DiscussAuthor {
  id: number
  tid: number
  content: string
  content_html?: string // 写入时渲染缓存（v0.53 渲染收口）
  reply_to: number
  like_count: number
  accepted?: boolean
  folded?: boolean
  deleted?: boolean
  edited?: boolean
  created_at: string
  liked?: boolean
}

export interface DiscussListResult {
  list: DiscussTopic[]
  total: number
  enabled?: boolean
  disabled_reason?: string
  locked?: boolean
  running?: boolean
  ended?: boolean
  is_organizer?: boolean
  title?: string
}

export interface DiscussTopicDetail {
  topic: DiscussTopic
  replies: DiscussReply[]
  /** 顶层楼总数/当前页/总页数（v0.26 主楼分页；楼中楼随本页主楼带出） */
  reply_total?: number
  reply_page?: number
  reply_pages?: number
}

export interface NotificationItem {
  id: number
  type: string
  title: string
  body: string
  link?: string
  agg_count: number
  read?: boolean
  created_at: string
}

export interface NotifyPrefsResult {
  categories: { type: string; enabled: boolean }[]
  has_email: boolean
}

/** 后台系统设置（GET/PUT /admin/settings 全量视图）。v0.29 收敛：原 api/index.ts 三份
 * 手抄内联类型已漂移（put 返回漏 v0.24 讨论区/通知字段）——单一事实源在此，
 * 局部保存用 Partial&lt;AdminSettings&gt;。 */
export interface AdminSettings {
  rate_limit_per_minute: number
  home_notice: string
  data_download_weekly_limit: number
  autocomplete_min_level: number
  allow_register: boolean
  course_nav_enabled: boolean
  icp_number: string
  mps_number: string
  batch_import_zip_mb: number
  /** 邮箱通道（v0.16） */
  mail_channel: 'log' | 'smtp'
  smtp_host: string
  smtp_port: number
  smtp_username: string
  /** SMTP 授权码不回明文（v0.103）：读取看 smtp_password_set；保存时带非空 smtp_password = 修改、
   *  smtp_password_clear = true = 清除，都不带 = 不动 */
  smtp_password_set: boolean
  smtp_password?: string
  smtp_password_clear?: boolean
  smtp_from: string
  register_verify_mode: 'none' | 'email'
  password_reset_enabled: boolean
  /** 讨论区与通知（v0.24） */
  discuss_global_enabled: boolean
  discuss_problem_enabled: boolean
  discuss_contest_enabled: boolean
  discuss_global_locked: boolean
  discuss_topic_daily_limit: number
  discuss_reply_interval_sec: number
  discuss_newbie_days: number
  discuss_report_fold: number
  notify_retention_days: number
  notify_broadcast_per_day: number
  user_seq_start: number
  problem_seq_start: number
  /** 玉经济体（v0.33-①）：货币名与比赛奖池获奖比例 */
  currency_name: string
  jade_award_rate_pct: number
  /** 玉经济体（v0.33-②）：题解解锁系数 / 悬赏上下限 / 实物兑换开关 */
  jade_solution_unlock_mult: number
  jade_bounty_min: number
  jade_bounty_max: number
  jade_shop_enabled: boolean
  /** 玉折扣阶梯（v0.40）：Lv5–10 六档百分比（95=九五折…70=七折） */
  jade_discount: number[]
  /** 倍率总则批（v0.45）：连击加成三参（每满 step +pct%、封顶 capPct%）+ 复仇窗口小时 */
  jade_combo_step: number
  jade_combo_pct: number
  jade_combo_cap_pct: number
  jade_revenge_hours: number
  /** 资料自改开关（v0.34）：false = 学生端锁定、仅 root 用户管理可改 */
  profile_edit_nickname: boolean
  profile_edit_gender: boolean
  profile_edit_grade: boolean
  profile_edit_school: boolean
  profile_edit_region: boolean
}

/** 年级晋级状态（v0.34）：/admin/grade-promotion。 */
export interface GradePromotionInfo {
  current_year: number
  next_at: string
  last_year: number
  grades: { no: number; name: string; count: number }[]
}

/** 批量建号预览行（v0.34 两段式）：id/username 预览可改后回传 commit。 */
export interface UserImportRow {
  row: number
  id: number
  auto_id?: boolean // CSV 里 id 留空、由预览预分配的补空号（「自动」标展示）
  name: string
  gender: string
  grade: string
  school: string
  region: string
  role: string
  username: string
  password: string
  problems?: string[]
}

/** 每日复仇/错题本行（v0.41）。 */
export interface RevengeRow {
  pid: number
  title: string
  difficulty: number
  best_score: number
  last_at: string
}

/** 提交结果开箱数据（v0.41，本人 AC/终态可见；v0.45 增倍率来源）。 */
export interface SubmissionGame {
  jade_total?: number
  jade_daily?: boolean
  jade_revenge?: boolean
  jade_mult_pct?: number // 采用倍率百分比（200 = ×2；v0.45 总则）
  jade_mult_from?: string // 采用倍率来源文案（「升级祝福」「连击加成」等）
  combo_cur?: number
  combo_best?: number
  streak_days?: number
  streak_best?: number
  achievements?: string[]
}

/** 玉余额（v0.33-①）：/me/jade，currency 为后台可配货币名（默认「玉」）。 */
export interface JadeMine {
  balance: number
  currency: string
  /** 升级祝福（v0.40）：进行中才有值，ISO 时间 */
  bless_until?: string
}

/** 玉流水行（v0.33-①）：kind 中文映射见 kindText（JadeView）。 */
export interface JadeLedgerEntry {
  id: number
  delta: number
  kind: string
  reason: string
  ref: number
  at: string
}

export interface JadeLedgerPage {
  list: JadeLedgerEntry[]
  total: number
  balance: number
}

export interface DiscussReportItem {
  id: number
  target_type: 'topic' | 'reply'
  target_id: number
  tid: number
  reason: string
  status: string
  at: string
  action?: string
  reporter?: { uid: number; nickname: string; username: string }
  snippet?: string
  target_uid?: number
}

export interface DiscussMuteItem {
  id: number
  uid: number
  nickname?: string
  username?: string
  until: string
  permanent: boolean
  reason: string
  by?: string
  at: string
}

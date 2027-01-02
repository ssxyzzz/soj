import axios from 'axios'
import { ElMessage } from 'element-plus'

import { useUserStore } from '@/stores/user'
import type {
  Achievement,
  StarProblem,
  StarProgress,
  AdminSettings,
  AdminUser,
  ApiResponse,
  AssignmentDetail,
  AssignmentListItem,
  ClassCard,
  ClassDetail,
  ClassRaceView,
  ContestDetail,
  ContestListItem,
  ContestMySubmission,
  ExamListItem,
  GradePromotionInfo,
  LeaderRow,
  LevelConfigInfo,
  AdminLevelConfig,
  LoginResult,
  RevengeRow,
  UserImportRow,
  UserLevelInfo,
  ObjectiveQuestionFull,
  PaperData,
  PermGroupInfo,
  PermInfo,
  SolutionItem,
  BackupStatus,
  BatchImportStatus,
  TidyApplyItem,
  TidyHistoryBatch,
  TidyHistoryDetail,
  TidyKind,
  TidyManualProblem,
  TidyStatus,
  UserProfile,
  UserPrefs,
  ProblemDetail,
  ProblemListResult,
  ProgressRow,
  RankItem,
  RoleInfo,
  LookupUser,
  RollcallStudent,
  SecurityLogItem,
  SummaryResult,
  DuplicateGroup,
  SeedOutcome,
  SeedClearStats,
  SeedStatus,
  JadeMine,
  JadeLedgerPage,
  Submission,
  SubmissionListResult,
  AdminTagTreeResult,
  TagNode,
  TagTreeResult,
  UserPage,
  ListCard,
  ListDetail,
  ListEntry,
  ListRankResult,
  ListFlat,
  ListOrganizeRunBody,
  ListOrganizeStatus,
  ListOrganizeSuggest,
  BoardsResult,
  ChallengeStartResult,
  ChallengeSessionView,
  SelfTestResult,
  DiscussListResult,
  DiscussMuteItem,
  DiscussReportItem,
  DiscussTopicDetail,
  NotificationItem,
  NotifyPrefsResult,
  SimPairData,
  SimCodeResp,
  SimResult,
  SimScopeInfo,
  SimScopeQuery,
  SimStatus,
} from '@/types'

export const client = axios.create({ baseURL: '/api', timeout: 20000 })

client.interceptors.request.use((config) => {
  // token 取自 pinia store（每标签页一份内存态），不直接读 localStorage：
  // localStorage 全标签页共享，B 标签页登录会覆盖 token，导致 A 标签页界面仍是
  // 原会话、请求却带上了 B 的身份（多标签页串号，权限类操作 403）
  const token = useUserStore().token
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

client.interceptors.response.use(
  (resp) => {
    // 滑动续期（v0.82.7）：服务端对临期 token（剩余 < 3 天）随响应头下发新票——
    // 仅当本次请求所带 token 仍是当前会话 token 时换存：登出/换号后迟到的续期
    // 响应、并行请求各自续期的先后覆盖，都被这道同会话校验挡下（不复活/不串号）
    const renewed = (resp.headers as Record<string, unknown>)['x-renewed-token']
    if (renewed) {
      const sent = String(
        (resp.config?.headers as Record<string, unknown> | undefined)?.Authorization || '',
      ).replace(/^Bearer /, '')
      const store = useUserStore()
      if (sent && sent === store.token) store.renewToken(String(renewed))
    }
    const body = resp.data as ApiResponse<unknown>
    if (body && typeof body.code === 'number' && body.code !== 0) {
      const message = body.message || '请求失败'
      ElMessage.error(message)
      // 附加后端 failData 携带的明细（如标签树保存被拒时的引用题目清单）
      const err = new Error(message) as Error & { data?: unknown }
      err.data = body.data
      return Promise.reject(err)
    }
    return resp
  },
  (error) => {
    if (axios.isCancel(error)) return Promise.reject(error)
    // blob 下载的错误提示由 download.ts 自行解析（fail 响应是 JSON-in-Blob，
    // 这里只能 toast 泛化的「网络错误」，会双重弹窗）；401 处理照常
    const silent =
      error.config?.responseType === 'blob' ||
      // _silent（v0.52 编辑器内芯换血）：调用方自带降级 UI 的轮询/预览类请求
      //（如编辑器分屏预览 429/断网）不弹全局 toast，错误仍走 reject 由调用方处置
      (error.config as { _silent?: boolean } | undefined)?._silent
    if (error.response?.status === 401) {
      // 仅 /auth/login 的 401 要提示——登录失败（后端带「还剩 N 次机会」递进文案，
      // v0.14 设计本意）。其余 401 = 会话过期（60s 轮询过期后连环 401），保持静默
      // 登出+跳转，防刷屏
      if (String(error.config?.url || '').includes('/auth/login')) {
        ElMessage.error(error.response?.data?.message || '用户名或密码错误')
      }
      useUserStore().logout() // 清本标签页内存态与 localStorage（角色/权限一并清）
      if (!location.pathname.startsWith('/login')) {
        location.href = '/login'
      }
    } else if (!silent) {
      ElMessage.error(error.response?.data?.message || error.message || '网络错误')
    }
    // 与成功分支同构：把 failData 的 data 挂到 error 上（如隐藏期 404 携带的锁信息，供重定向）
    const err = error as Error & { data?: unknown }
    err.data = error.response?.data?.data
    return Promise.reject(err)
  },
)

export async function get<T>(url: string, params?: Record<string, unknown>, signal?: AbortSignal): Promise<T> {
  const resp = await client.get<ApiResponse<T>>(url, { params, signal })
  return resp.data.data
}

// post/del/patch/client 导出（v0.16 验证码一族；v0.29 收编 judgeQueue/classManage/
// download 的裸 axios 分叉——统一 401 登出与错误提示行为）
export async function post<T>(url: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const resp = await client.post<ApiResponse<T>>(url, body, { signal })
  return resp.data.data
}

export async function patch<T>(url: string, body?: unknown): Promise<T> {
  const resp = await client.patch<ApiResponse<T>>(url, body)
  return resp.data.data
}

export async function put<T>(url: string, body?: unknown): Promise<T> {
  const resp = await client.put<ApiResponse<T>>(url, body)
  return resp.data.data
}

export async function del<T>(url: string): Promise<T> {
  const resp = await client.delete<ApiResponse<T>>(url)
  return resp.data.data
}

// Markdown 编辑器（v0.52 编辑器内芯换血）：服务端预览 + 图片直传。
// render 与写入口径同源（服务端同一把 lute 同一套消毒）——编辑器里看到的 =
// 发布后看到的；upload 沿用 /api/uploads 的 Vditor 约定信封（服务端零改动）。
export const mdApi = {
  // 预览失败自带降级提示（编辑不受阻），静默走拦截器不弹全局 toast
  render: (md: string, signal?: AbortSignal) =>
    client
      .post<ApiResponse<{ html: string }>>('/render', { md }, { signal, _silent: true } as never)
      .then((r) => r.data.data),
  uploadImages: (form: FormData) =>
    post<{ msg: string; errFiles: string[]; succMap: Record<string, string> }>('/uploads', form),
}

// 游戏感批（v0.41）：每日钩子 / 成就星图 / 降临 / 双榜
export const gameApi = {
  // 今日挑战（v0.97.12 起登录专属 + 按账号等级个性化选题，v0.104.10 起只推荐没做过的题；
  // 未登录 / 没有没做过的题 enabled:false，solved_today 从众计数退役）
  daily: () =>
    get<{
      enabled: boolean
      pid?: number
      title?: string
      difficulty?: number
      done?: boolean
    }>('/daily'),
  revenge: () => get<{ list: RevengeRow[]; used: boolean }>('/me/revenge'),
  // 公开主页游戏三卡（v0.85 随主页公开，uid = 主页主人）：成就墙 / 星图 / 错题本
  wrongbook: (uid: number, page = 1) => get<{ list: RevengeRow[] }>(`/users/${uid}/wrongbook`, { page }),
  achievements: (uid: number) =>
    get<{ list: Achievement[]; unlocked: number }>(`/users/${uid}/achievements`),
  starmap: (uid: number) =>
    get<{ list: StarProgress[]; lit: number }>(`/users/${uid}/starmap`),
  starProblems: (uid: number, tag: number, filter: string, page: number, signal: AbortSignal) =>
    get<{ list: StarProblem[]; total: number }>(`/users/${uid}/starmap`, { tag, filter, page }, signal),
  // 收藏卡（v0.89 收藏铺开）：按收藏时间倒序前 20 条，本人/他人同口径
  favorites: (uid: number) =>
    get<{ list: { id: number; title: string; difficulty: number; at: string }[] }>(`/users/${uid}/favorites`),
  heralds: () =>
    get<{ list: { uid: number; level: number; nickname: string; at: string }[] }>('/heralds'),
}

export const authApi = {
  login: (username: string, password: string) =>
    post<LoginResult>('/auth/login', { username, password }),
  // 注册（v0.16）：注册验证方式 = email 时带邮箱与验证码（后端校验并落库 email）
  register: (username: string, password: string, nickname: string, email?: string, code?: string) =>
    post<LoginResult>('/auth/register', {
      username,
      password,
      nickname,
      ...(email !== undefined ? { email } : {}),
      ...(code !== undefined ? { code } : {}),
    }),
  me: () => get<{ id: number; username: string; nickname: string; role: string; perms: string[]; email: string }>('/me'),
  // 本人修改密码（v0.14）：验旧密码后落库并 pwdVer+1，全部登录态（含当前）立即失效，
  // 成功后前端主动登出跳登录页；新密码二次确认在 UI 层做
  changePassword: (oldPassword: string, newPassword: string) =>
    post<{ changed: boolean }>('/auth/password', { old_password: oldPassword, new_password: newPassword }),
  // 首登改密提醒·跳过（跳过=不再提醒；「去修改密码」不调此接口，未改密下次登录仍提醒）
  skipPwdRemind: () => post<{ skipped: boolean }>('/me/pwd-remind-skip'),
  // 个人设置（v0.4.8）：本人自助字段 + 偏好；昵称额外受 user.nickname.edit 权限位约束
  getProfile: () => get<UserProfile>('/me/profile'),
  updateProfile: (body: {
    display_badges?: string[]
    nickname?: string
    gender?: string
    school?: string
    grade?: string
    region?: string
    qq?: string
    profileVis?: { gender: boolean; school: boolean; grade: boolean; region: boolean; qq: boolean }
    qqAvatar?: boolean
    prefs?: UserPrefs
  }) => patch<UserProfile>('/me/profile', body),
  // 我的做题统计（v0.19 题库副列 v3 卡）：AC 题数 / 可见题总数 / 提交数 / AC 率 / 近 7 天分布
  myProblemStats: () =>
    get<{
      solved: number
      total: number
      submissions: number
      ac_rate: number
      recent7: number[]
    }>('/me/problem-stats'),
}

// 主导航、登录页和页脚共用的站点公开设置。
export const siteApi = {
  info: () =>
    get<{
      register_open: boolean
      course_nav_enabled: boolean
      icp_number: string
      mps_number: string
      register_verify_mode: 'none' | 'email'
      password_reset_enabled: boolean
      discuss_global_enabled: boolean
      discuss_problem_enabled: boolean
      discuss_contest_enabled: boolean
      jade_shop_enabled?: boolean
    }>('/site'),
  // 公开站点统计（v0.19 首页对齐 v3 预览）：计数 + 平均判题时长（v0.97.12 今日一题
  // featured 随降级卡退役，统计行只剩四个数字）
  stats: () =>
    get<{
      problem_count: number
      user_count: number
      today_submissions: number
      avg_judge_ms: number
    }>('/site/stats'),
}

export const problemApi = {
  // 玉解锁题解（v0.33-②）：价 = 难度 × 系数；解锁永久，返回新余额供顶栏刷新
  unlockSolutions: (id: number) => post<{ unlocked: boolean; balance: number }>(`/problems/${id}/solution-unlock`),
  // 题目收藏（v0.86）：幂等 toggle，返回操作后的收藏态
  toggleFavorite: (id: number) => post<{ favorited: boolean }>(`/problems/${id}/favorite`),
  list: (
    page: number,
    pageSize: number,
    q?: string,
    tags?: number[],
    difficulty?: number[],
    meta?: number[],
    state?: string, // 仅题库全量可见视角
    signal?: AbortSignal,
  ) =>
    get<ProblemListResult>('/problems', {
      page,
      page_size: pageSize,
      ...(q ? { q } : {}),
      ...(tags && tags.length ? { tags: tags.join(',') } : {}),
      ...(difficulty && difficulty.length ? { difficulty: difficulty.join(',') } : {}),
      ...(meta && meta.length ? { meta: meta.join(',') } : {}),
      ...(state ? { state } : {}),
    }, signal),
  detail: (id: number) => get<ProblemDetail>(`/problems/${id}`),
  // 按题号批量取摘要（v0.73 选题器「按题号导入」）：invalid = 不存在/隐藏/重复的题号（统一不区分）
  batch: (ids: number[]) => get<{ items: { id: number; title: string }[]; invalid: number[] }>('/problems/batch', { ids: ids.join(',') }),
  paper: (id: number) => get<PaperData>(`/problems/${id}/paper`),
  // 数据 zip 暂存上传（v0.97.15）：建题/编辑页选包即传、确认才生效——大包上传
  // 有实时进度且脱离提交路径；返回 {stage,name,size} 供确认时引用
  stageTestdata: (file: File, onProgress?: (pct: number) => void) => {
    const fd = new FormData()
    fd.append('file', file)
    return client
      .post<ApiResponse<{ stage: string; name: string; size: number }>>('/problems/testdata/stage', fd, {
        timeout: 0,
        onUploadProgress: onProgress
          ? (e) => {
              if (e.total) onProgress(Math.min(100, Math.round((e.loaded / e.total) * 100)))
            }
          : undefined,
      })
      .then((r) => r.data.data)
  },
  // 建题请求体只有小字段（数据 zip 走 stageTestdata 暂存），timeout 0 保留兜底慢库
  create: (form: FormData) =>
    client.post<ApiResponse<{ id: number }>>('/problems', form, { timeout: 0 }).then((r) => r.data.data),
  updateMeta: (id: number, body: Record<string, unknown>) =>
    patch<{ updated: number }>(`/problems/${id}/meta`, body), // 客观题编辑带 question_json（v0.9）
  parseObjectiveYaml: (yaml: string) =>
    post<{ questions: ObjectiveQuestionFull[] }>('/objective/questions/parse', { yaml }),
  uploadChecker: (id: number, form: FormData) =>
    client.post(`/problems/${id}/checker`, form, { timeout: 0 }).then((r) => r.data.data),
  removeChecker: (id: number) => del<{ removed: boolean }>(`/problems/${id}/checker`),
  uploadFunctionFile: (id: number, file: 'driver' | 'template', form: FormData) =>
    client.post(`/problems/${id}/function/${file}`, form, { timeout: 0 }).then((r) => r.data.data),
  removeFunctionTemplate: (id: number) => del<{ removed: boolean }>(`/problems/${id}/function/template`),
  uploadInteractor: (id: number, form: FormData) =>
    client.post(`/problems/${id}/interactor`, form, { timeout: 0 }).then((r) => r.data.data),
  solutions: (id: number, page: number, pageSize: number) =>
    get<{ list: SolutionItem[]; total: number; can_manage: boolean; mine_id: number }>(`/problems/${id}/solutions`, {
      page,
      page_size: pageSize,
    }),
  /** 单条题解详情（含 md 正文）：列表已去 md 双发，编辑场景按需取（快赢批⑥） */
  getSolution: (id: number, sid: number) => get<SolutionItem>(`/problems/${id}/solutions/${sid}`),
  postSolution: (id: number, md: string) =>
    post<{ id: number }>(`/problems/${id}/solutions`, { content: md }),
  updateSolution: (id: number, sid: number, md: string) =>
    patch<{ updated: number }>(`/problems/${id}/solutions/${sid}`, { content: md }),
  deleteSolution: (id: number, sid: number) =>
    del<{ deleted: number }>(`/problems/${id}/solutions/${sid}`),
  pinSolution: (id: number, sid: number, pinned: boolean) =>
    patch<{ pinned: boolean }>(`/problems/${id}/solutions/${sid}/pinned`, { pinned }),
  /** 题解点赞 / 取消（v0.104.4）：幂等 toggle，返回操作后的点赞态与计数 */
  likeSolution: (id: number, sid: number) =>
    post<{ liked: boolean; like_count: number }>(`/problems/${id}/solutions/${sid}/like`),
  setHidden: (id: number, hidden: boolean) =>
    patch<{ id: number; hidden: boolean }>(`/problems/${id}/hidden`, { hidden }),
  // 重复标记（v0.47）：语义同隐藏，学生端立即不可见
  setDuplicate: (id: number, duplicate: boolean) =>
    patch<{ id: number; duplicate: boolean }>(`/problems/${id}/duplicate`, { duplicate }),
  // 整包替换测试数据（编辑题目）：旧测试点全部删除，按新 zip 重建；v0.97.15 起
  // zip 走 stage 暂存引用（选包即传），请求体只有小字段、不再有上传等待
  replaceTestdata: (id: number, form: FormData) =>
    client.post(`/problems/${id}/testdata`, form, { timeout: 0 }).then((r) => r.data.data),
  submissions: (id: number, page: number, pageSize: number, sort?: string, lang?: string, uid?: number) =>
    get<SubmissionListResult>(`/problems/${id}/submissions`, {
      page,
      page_size: pageSize,
      ...(sort ? { sort } : {}),
      ...(lang ? { lang } : {}),
      ...(uid ? { user_id: uid } : {}),
    }),
  userSubmissions: (id: number, pid: number, uid: number) =>
    get<{ list: Submission[] }>(`/contests/${id}/problems/${pid}/submissions`, { uid }),
  mySubmissions: (id: number, page: number, pageSize: number) =>
    get<SubmissionListResult>(`/problems/${id}/my-submissions`, { page, page_size: pageSize }),
  setStatement: (id: number, md: string) =>
    patch<{ id: number }>(`/problems/${id}/statement`, { md }),
  // 题面附件（zip，v0.104.11）：上传后落本题资产空间，返回站内 URL / 下载文件名 / 字节数；
  // 单个上限 32MB，给 2 分钟上传余量（默认 20s 不够慢网大包）
  uploadAttachment: (id: number, file: File) => {
    const form = new FormData()
    form.append('file', file)
    return client
      .post<ApiResponse<{ url: string; name: string; size: number }>>(`/problems/${id}/assets`, form, { timeout: 120_000 })
      .then((r) => r.data.data)
  },
  boards: (id: number) => get<BoardsResult>(`/problems/${id}/boards`),
  selfTest: (id: number, language: string, code: string, input: string) =>
    post<SelfTestResult>(`/problems/${id}/run`, { language, code, input }),
}

// 挑战模式（v0.23）：会话三接口（计时权威在服务端，前端倒计时纯展示）
export const challengeApi = {
  start: (id: number) => post<ChallengeStartResult>(`/problems/${id}/challenge/start`),
  status: (id: number) =>
    get<{ active: Partial<ChallengeSessionView>; last?: ChallengeSessionView }>(
      `/problems/${id}/challenge/status`,
    ),
  quit: (id: number) => post<{ quit: boolean }>(`/problems/${id}/challenge/quit`),
}

// 双树（2026-10-25）：知识树（原标签树）读公开（题库/详情/表单共用），写仅 root；
// 来源树（地区/赛事/题库/年份/其他）同构同权限，按 tree 参数区分。
// 注意：后端从 URL query 读 tree（c.Query），不能放进请求体——放体里会被忽略、
// 写操作一律落到默认的知识树文档（2026-10-26 修复的覆盖事故根因）。
export const tagApi = {
  tree: (tree?: 'knowledge' | 'meta') => get<TagTreeResult>('/tags/tree', tree ? { tree } : {}),
  adminTree: (tree?: 'knowledge' | 'meta') =>
    get<AdminTagTreeResult>('/admin/tagtree', tree ? { tree } : {}),
  save: (nodes: TagNode[], tree?: 'knowledge' | 'meta') =>
    put<{ count: number }>(tree ? `/admin/tagtree?tree=${tree}` : '/admin/tagtree', { nodes }),
  // 保存被删拦截后的解绑（一键全部/逐题）：从题目上摘除待删节点，其余节点不动
  unbind: (problemIds: number[], tagIds: number[], tree?: 'knowledge' | 'meta') =>
    post<{ unbound: number }>(
      tree ? `/admin/tagtree/unbind?tree=${tree}` : '/admin/tagtree/unbind',
      { problem_ids: problemIds, tag_ids: tagIds },
    ),
  // 一键解绑（题库维护面板题目列表用）：不带 problem_ids = 从所有直接引用的题目上摘除该节点
  unbindAll: (tagIds: number[], tree?: 'knowledge' | 'meta') =>
    post<{ unbound: number }>(
      tree ? `/admin/tagtree/unbind?tree=${tree}` : '/admin/tagtree/unbind',
      { tag_ids: tagIds },
    ),
}

// 题包导入（v0.15 统一格式）：独立 /import 页按来源（soj|hydro）适配；problem.import 权限（v0.74 拆分）
export const importApi = {
  upload: (form: FormData, onProgress?: (pct: number) => void) =>
    client
      .post<ApiResponse<{ started: boolean; source: string }>>('/import', form, {
        timeout: 0,
        // v0.18.2：XHR 上传进度（巨型题包上传期不再盲等转圈）
        onUploadProgress: onProgress
          ? (e) => {
              if (e.total) onProgress(Math.min(100, Math.round((e.loaded / e.total) * 100)))
            }
          : undefined,
      })
      .then((r) => r.data.data),
  status: () => get<BatchImportStatus>('/import/status'),
  cancel: () => post<{ cancel_requested: boolean }>('/import/cancel'),
}

export const submissionApi = {
  create: (
    problemId: number,
    language: string,
    code: string,
    opts?: { challengeId?: number; changelog?: { ti: number; dc: string }[] },
  ) =>
    post<{ id: number }>('/submissions', {
      problem_id: problemId,
      language,
      code,
      ...(opts?.challengeId ? { challenge_id: opts.challengeId } : {}),
      ...(opts?.changelog?.length ? { changelog: opts.changelog } : {}),
    }),
  // 客观题提交（v0.9）：作答即判，免语言/代码
  createObjective: (problemId: number, answers: import('@/types').ObjectiveAnswer[]) =>
    post<{ id: number }>('/submissions', { problem_id: problemId, answers }),
  get: (id: number) => get<Submission>(`/submissions/${id}`),
  rejudge: (id: number) => post<{ id: number }>(`/submissions/${id}/rejudge`, {}),
  // 取消成绩/恢复成绩（v0.97.29，submission.score.cancel）：纪律作废一条已出结果的提交
  scoreCancel: (id: number, reason = '') => post<{ id: number }>(`/submissions/${id}/score-cancel`, { reason }),
  scoreRestore: (id: number) => post<{ id: number }>(`/submissions/${id}/score-restore`, {}),
  list: (params: {
    page: number
    page_size: number
    problem_id?: number
    status?: string
    language?: string
    mine?: number // 后端判 query=="1"，boolean 序列化成 "true" 永不命中（v0.82.3 修复）
    kw?: string
    user_id?: number
  }) => get<SubmissionListResult>('/submissions', { ...params }),
}

// 选人筛选（提交记录/所有代码的「选手」下拉）：按用户名/昵称模糊找账号
export const userApi = {
  lookup: (kw: string) => get<LookupUser[]>('/users/lookup', { kw }),
  // 用户公开主页（v0.17）：登录可见，本人与他人统一视图
  profile: (id: number) => get<UserPage>(`/users/${id}/profile`),
  rank: (id: number, signal?: AbortSignal) =>
    get<{ rank: UserPage['rank'] | null }>(`/users/${id}/profile`, { view: 'rank' }, signal),
}

export const rankApi = {
  // 排行榜整表（v0.100 四榜合一）：items 按默认序（等级 → 经验 → 解题数 → uid）下发、
  // 行不带名次（名次由前端按当前排序列算）；total = 榜上总人数；me = 观察者在默认序上
  // 的名次与解题数（不在表内 = 榜人数 + 1），供只要一个数字的消费方（题库页头卡）使用
  top: () =>
    get<{ items: RankItem[]; total: number; me: { rank: number; solved: number } | null }>('/rank'),
}

// 等级体系（v0.11）：公开读配置（排行榜/顶栏徽章渲染）
export const levelsApi = {
  config: () => get<LevelConfigInfo>('/levels'),
}

// 题单（v0.18.3，章节化自学导航）：读登录可见，创建需 list.manage，编辑/删除限创建者
export const listApi = {
  all: () => get<{ items: ListCard[]; can_create: boolean }>('/lists'),
  detail: (id: number) => get<ListDetail>(`/lists/${id}`),
  problem: (id: number, pid: number) => get<ProblemDetail>(`/lists/${id}/problems/${pid}`),
  rank: (id: number, page: number) => get<ListRankResult>(`/lists/${id}/rank`, { page }),
  // 作业「从题单复制」：去重保序、跳过隐藏题（服务端一律剔除并计数）；
  // chapter/section（详情接口的 no）圈定范围——不传 = 整单，section 需与 chapter 同给
  flat: (id: number, chapter?: string, section?: string) =>
    get<ListFlat>(`/lists/${id}/flat`, { chapter, section }),
  create: (title: string) => post<{ id: number }>('/lists', { title }),
  update: (
    id: number,
    body: { title?: string; intro?: string; hidden?: boolean; sort?: number; chapters?: ListEntry[] },
  ) => patch<{ updated: number }>(`/lists/${id}`, body),
  remove: (id: number) => del<{ deleted: number }>(`/lists/${id}`),
  reorder: (ids: number[]) => post<{ updated: number }>('/lists/reorder', { ids }),
  // 题单 AI 一键整理（v0.71）：任务只产建议（按叶分组），预览勾选后由前端写编辑草稿
  //（emit dirty → 既有整体 PATCH 保存）；status 轻量轮询，suggestions 完成后一次性拉全量
  organizeRun: (id: number, body: ListOrganizeRunBody) =>
    post<{ started: boolean }>(`/lists/${id}/organize/run`, body),
  organizeStatus: (id: number) => get<ListOrganizeStatus>(`/lists/${id}/organize/status`),
  organizeSuggestions: (id: number) => get<ListOrganizeSuggest>(`/lists/${id}/organize/suggestions`),
  organizeCancel: (id: number) => post<{ cancel_requested: boolean }>(`/lists/${id}/organize/cancel`),
}

export const classApi = {
  list: () => get<ClassCard[]>('/classes'),
  detail: (id: number) => get<ClassDetail>(`/classes/${id}`),
  create: (name: string, intro: string, priv = false) =>
    post<{ id: number; name: string; invite_code: string }>('/classes', { name, intro, private: priv }),
  join: (id: number, code: string) => post<{ joined: boolean }>(`/classes/${id}/join`, { code }),
  // 作业展示序保存（班级管理员拖拽）：ids 即完整顺序，服务端逐个写 sort = 下标
  reorderAssignments: (id: number, ids: number[]) =>
    post<{ updated: number }>(`/classes/${id}/assignments/reorder`, { ids }),
  joinByCode: (code: string) =>
    post<{ joined: boolean; class_id: number; name: string }>('/classes/join-by-code', { code }),
  leave: (id: number) => post<{ left: boolean }>(`/classes/${id}/leave`),
  setPrivate: (id: number, priv: boolean) => patch<{ private: boolean }>(`/classes/${id}/private`, { private: priv }),
  regenInvite: (id: number) => post<{ invite_code: string }>(`/classes/${id}/invite`),
  importMembers: (id: number, usernames: string) =>
    post<{ added: number; total: number }>(`/classes/${id}/members`, { usernames }),
  // 个人视图标记（2026-10-26 v0.22）：置顶 + 已入班展示序（服务端过滤为本人已入班集合）
  saveMarks: (pins: number[], order: number[]) =>
    post<{ saved: boolean }>('/me/classes/marks', { pins, order }),
  setMemberRole: (id: number, uid: number, role: string) =>
    post<{ updated: number; role: string }>(`/classes/${id}/members/${uid}/role`, { role }),
  // 移除成员（老师移出学生；建班人不可移，后端 classManageable 校验）
  removeMember: (id: number, uid: number) => del<{ removed: number }>(`/classes/${id}/members/${uid}`),
  listAssignments: (id: number) =>
    get<{ visible: boolean; list: AssignmentListItem[] }>(`/classes/${id}/assignments`),
  // 课堂 PK（v0.42）：发起/取消走 manageable，查看与榜单班级成员可读
  race: (id: number) => get<{ race?: ClassRaceView; last?: ClassRaceView }>(`/classes/${id}/race`),
  createRace: (id: number, body: { pid: number; bonus: boolean; countdown?: number }) =>
    post<ClassRaceView>(`/classes/${id}/race`, body),
  cancelRace: (id: number) => del<{ cancelled: boolean }>(`/classes/${id}/race`),
}

// 课堂 PK 按场次读（挑战页 ?race= 参数）：班级成员或管理员可读
export const raceApi = {
  byID: (id: number) => get<ClassRaceView>(`/races/${id}`),
}

// ---------- 作业（v0.4.x） ----------

export const assignmentApi = {
  create: (classId: number, title: string, intro: string) =>
    post<{ id: number; title: string }>(`/classes/${classId}/assignments`, { title, intro }),
  detail: (id: number) => get<AssignmentDetail>(`/assignments/${id}`),
  update: (id: number, body: { title?: string; intro?: string }) =>
    patch<{ updated: number }>(`/assignments/${id}`, body),
  remove: (id: number) => del<{ deleted: number }>(`/assignments/${id}`),
  setProblems: (id: number, pids: number[]) =>
    put<{ count: number }>(`/assignments/${id}/problems`, { pids }),
  progress: (id: number) => get<ProgressRow[]>(`/assignments/${id}/progress`),
  userSubmissions: (id: number, pid: number, uid: number) =>
    get<{ list: Submission[] }>(`/assignments/${id}/problems/${pid}/submissions`, { uid }),
  // AI 生成作业小结（v0.97，班级管理员）：style=小结风格（后端枚举），uids=点名表勾选名单
  // （后端强制剔除老师）；真生成常超 20s，放开到 130s 对齐后端（同 aiTutor 口径）
  generateSummary: (id: number, style: string, uids: number[], notes?: string) =>
    client
      .post<ApiResponse<SummaryResult>>(`/assignments/${id}/summary`, { style, uids, notes: notes ?? '' }, { timeout: 130000 })
      .then((r) => r.data.data),
  // 点名表（v0.97）：全班学生 + 默认勾选（做过≥1题；老师整行剔除）
  rollcall: (id: number) => get<{ list: RollcallStudent[] }>(`/assignments/${id}/rollcall`),
}

export const adminApi = {
  listUsers: (page: number, pageSize: number, q?: string, role?: string) =>
    get<{ list: AdminUser[]; total: number }>('/admin/users', {
      page,
      page_size: pageSize,
      ...(q ? { q } : {}),
      ...(role ? { role } : {}),
    }),
  createUser: (
    username: string,
    password: string,
    nickname: string,
    role: string,
    id?: number,
    profile?: { gender?: string; grade?: string; school?: string; region?: string },
  ) => post<{ id: number; username: string }>('/admin/users', { username, password, nickname, role, id, ...profile }),
  // 批量建号·中文花名册（v0.34 两段式）：上传识别 → 预览确认 → 建号；模板下载走 download.ts
  importUsersPreview: (form: FormData) =>
    client
      .post<ApiResponse<{ rows: UserImportRow[]; total: number; valid: number }>>(
        '/admin/users/import-preview',
        form,
        { timeout: 0 },
      )
      .then((r) => r.data.data),
  importUsersCommit: (rows: UserImportRow[]) =>
    client
      .post<ApiResponse<{ total: number; success: number; failed: { row: number; username: string; reason: string }[] }>>(
        '/admin/users/import-commit',
        { rows },
        { timeout: 120_000 }, // 大名单逐行建号可能超默认 20s（v0.37）
      )
      .then((r) => r.data.data),
  // 年级晋级（v0.34）：状态查询（晋级全自动，无手动触发）
  gradePromotionInfo: () => get<GradePromotionInfo>('/admin/grade-promotion'),
  updateUser: (
    id: number,
    patchBody: {
      role?: string
      password?: string
      nickname?: string
      username?: string
      gender?: string
      grade?: string
      school?: string
      region?: string
    },
  ) => patch<{ updated: number }>(`/admin/users/${id}`, patchBody),
  // 改用户 ID（v0.50）：跨集合引用搬家（服务端事务原子），stats = 各集合迁移条数
  changeUserId: (id: number, newId: number) =>
    patch<{ stats: Record<string, number>; moved: number }>(`/admin/users/${id}/change-id`, { newId }),
  getSettings: () => get<AdminSettings>('/admin/settings'),
  updateSettings: (patch: Partial<AdminSettings>) => put<AdminSettings>('/admin/settings', patch),
  // 等级面板（v0.11，root）
  getLevelConfig: () => get<{ config: AdminLevelConfig }>('/admin/levelconfig'),
  saveLevelConfig: (body: {
    names: string[]
    difficulty_names: string[]
    difficulty_notes: string[]
    difficulty_ai_notes: string[]
    thresholds: number[]
    effects_enabled: boolean
    effects_tiers: boolean[]
  }) => put<{ config: AdminLevelConfig }>('/admin/levelconfig', body),
  // 经验调整（用户管理界面，admin.user.manage 权限位）
  getUserLevel: (id: number) => get<UserLevelInfo>(`/admin/users/${id}/level`),
  adjustUserXp: (id: number, delta: number, reason: string) =>
    post<UserLevelInfo>(`/admin/users/${id}/xp-adjust`, { delta, reason }),
  // 玉查调（v0.33-①，root 专属——印钞面）
  getUserJade: (id: number, page = 1) => get<JadeLedgerPage>(`/admin/users/${id}/jade`, { page }),
  adjustUserJade: (id: number, delta: number, reason: string) =>
    post<{ balance: number }>(`/admin/users/${id}/jade-adjust`, { delta, reason }),
  // 实物兑换管理（v0.33-②，root）
  shopItems: () => get<{ list: ShopItem[] }>('/admin/shop/items'),
  // 导航待办徽标（v0.35-①）：字段级权限——未授权的字段后端直接省略
  todoCounts: () =>
    get<{ discuss_reports?: number; shop_orders?: number }>('/admin/todo-counts'),
  shopUpsertItem: (body: Partial<ShopItem> & { name: string; price: number }) =>
    post<{ id: number }>('/admin/shop/items', body),
  shopDeleteItem: (id: number) => del<{ deleted: number }>(`/admin/shop/items/${id}`),
  shopOrders: (status: string, page = 1) =>
    get<{ list: ShopOrder[]; total: number }>('/admin/shop/orders', { status, page }),
  shopResolveOrder: (id: number, action: 'fulfill' | 'reject') =>
    post<{ resolved: number }>(`/admin/shop/orders/${id}/resolve`, { action }),
  // AI 助教（v0.33-③，root）：配置（key 只写不回显）+ 调用审计
  aiConfig: () =>
    get<{
      providers: { name: string; base_url: string; model: string; has_key: boolean }[]
      active: string
      daily_limit: number
      staff_daily_limit: number
      tutor_name: string
    }>('/admin/ai/config'),
  aiSaveConfig: (body: {
    providers: { name: string; base_url: string; api_key: string; model: string }[]
    active: string
    daily_limit: number
    staff_daily_limit: number
    tutor_name: string
  }) => post<{ saved: boolean }>('/admin/ai/config', body),
  // 调用审计（v0.51 游标分页）：cursor 空 = 首页，响应 next_cursor 空 = 末页；total 恒全量
  aiCalls: (cursor = '', uid?: number) =>
    get<{
      list: {
        id: number; uid: number; pid: number; kind: string; tokens: number
        prompt_chars: number; cost: number; provider: string; model: string
        ok: boolean; err: string; at: string
      }[]
      total: number
      next_cursor: string
    }>('/admin/ai/calls', { cursor, ...(uid ? { uid } : {}) }),
  // 安全日志（v0.14，root）：登录/锁定/改密/重置/限流事件，type 精确、q 按用户名/IP 模糊
  securityLogs: (page: number, pageSize: number, type?: string, q?: string) =>
    get<{ list: SecurityLogItem[]; total: number; types: string[] }>('/admin/security-logs', {
      page,
      page_size: pageSize,
      ...(type ? { type } : {}),
      ...(q ? { q } : {}),
    }),
  // 重复题扫描（v0.18.1，problem.edit.all）：标题+题面双键，只列疑似重复组供处置
  duplicateProblems: () => get<{ groups: DuplicateGroup[]; total: number }>('/admin/problems/duplicates'),
  // 种子题管理（root）：对账 / 清除 / 重新部署种子目录题包
  seedStatus: () => get<SeedStatus>('/admin/seed'),
  // 种子题部署/清除（v0.37）：万题级部署/级联清除远超默认 20s——前端先断会误导重试
  //（后端继续执行造成重复操作），timeout 提到 5 分钟
  seedDeploy: () =>
    client
      .post<ApiResponse<{ outcomes: SeedOutcome[] }>>('/admin/seed/deploy', {}, { timeout: 300_000 })
      .then((r) => r.data.data),
  seedClear: () =>
    client
      .post<ApiResponse<{ stats: SeedClearStats }>>('/admin/seed/clear', {}, { timeout: 300_000 })
      .then((r) => r.data.data),
  // 角色管理（后端硬编码 root，不可下放）
  listRoles: () =>
    get<{ list: RoleInfo[]; catalog: PermInfo[]; groups: PermGroupInfo[] }>('/admin/roles'),
  createRole: (id: string, name: string, permsList: string[]) =>
    post<{ id: string }>('/admin/roles', { id, name, perms: permsList }),
  updateRole: (id: string, body: { name?: string; perms?: string[] }) =>
    patch<{ id: string }>(`/admin/roles/${id}`, body),
  deleteRole: (id: string) => del<{ deleted: string }>(`/admin/roles/${id}`),
  // 备份面板（v0.26 任务化）：run 启动后台任务即返，轮询 status，完成后经 download 取包
  backupStatus: () => get<BackupStatus>('/admin/backup'),
  backupRun: (tier?: 'db' | 'media' | 'all') => post<{ started: boolean; tier: string }>('/admin/backup/run', tier ? { tier } : {}),
  backupCancel: () => post<{ cancel_requested: boolean }>('/admin/backup/cancel'),
  backupOfflineKey: () => post<{ private_key: string }>('/admin/backup/offline-key'),
  // 题库一键整理（v0.43 两段式）：run/status/cancel = 任务段，apply = root 确认后写库段。
  // run/apply 走 client.post 放宽超时（AI 批量 5min / 批量写库 2min），默认 20s 会先断
  tidyRun: (kind: TidyKind, redo = false, from?: number, to?: number) =>
    client
      .post<ApiResponse<{ started: boolean; kind: TidyKind }>>(
        '/admin/tidy/run', { kind, redo, from, to }, { timeout: 300_000 })
      .then((r) => r.data.data),
  // 建议快照服务端分页（v0.49 验收期调整）：页面只持有当前页，2s 轮询不再整包搬运
  tidyStatus: (page = 1, pageSize = 100) =>
    get<TidyStatus>('/admin/tidy/status', { page, page_size: pageSize }),
  tidyCancel: () => post<{ cancel_requested: boolean }>('/admin/tidy/cancel'),
  // 弃置终态任务（v0.95.1）：清服务器任务槽，进页恢复不再复活已弃置结果
  tidyDiscard: () => post<{ discarded: boolean }>('/admin/tidy/discard'),
  tidyApply: (kind: TidyKind, items: TidyApplyItem[]) =>
    client
      .post<ApiResponse<{ applied: number; failed: number; message: string }>>('/admin/tidy/apply', { kind, items }, { timeout: 120_000 })
      .then((r) => r.data.data),
  // 手动整理（v0.49 双模式）：分页题目表（root 视角零排除，difficulty 原始值 0=未设置）
  // + 最终值批量写库（按字段打 tidiedAt 水位）；写库放宽超时同 tidyApply
  tidyManualProblems: (page: number, pageSize: number, q?: string) =>
    get<{ list: TidyManualProblem[]; total: number }>('/admin/tidy/problems', {
      page,
      page_size: pageSize,
      ...(q ? { q } : {}),
    }),
  tidyManualApply: (items: TidyApplyItem[]) =>
    client
      .post<ApiResponse<{ applied: number; failed: number; message: string }>>('/admin/tidy/manual', { items }, { timeout: 120_000 })
      .then((r) => r.data.data),
  // 整理历史（v0.92）：apply 两路批次留痕，列表分页 + 单批逐题明细
  tidyHistory: (page = 1, pageSize = 20) =>
    get<{ list: TidyHistoryBatch[]; total: number }>('/admin/tidy/history', { page, page_size: pageSize }),
  tidyHistoryDetail: (id: number) => get<TidyHistoryDetail>(`/admin/tidy/history/${id}`),
}

// ---------- 比赛（v0.4） ----------

export interface CreateContestPayload {
  class_id?: number
  title: string
  intro?: string
  start: string
  end: string
  hidden_days?: number
  problem_ids: number[]
  file_io?: boolean
  scoreboard?: boolean // v0.7：开启成绩表（2026-11 起创建缺省 false——UI 为「关闭成绩表」开关，存量场次不动）
  hide_during?: boolean // v0.7：赛期内对参赛者隐藏结果（默认 true）
  hide_meta?: boolean // 2026-10-27：发布前对参赛者隐藏难度与知识点（比赛默认开，考试不提供）
  jade_pool?: number // 玉名次奖池（v0.33-①，仅教师/admin/root 可设）
  jade_part_pool?: number // 玉参与奖池（v0.33-①）
}

// ---------- 比赛/考试（v0.5.4 ① 合并：10 对同构接口收敛为 roundApiOf(kind) 工厂） ----------

export type RoundKind = 'contest' | 'exam'

// roundApiOf 比赛/考试同构接口（路径 /contests|/exams，语义差异在后端 round.go）。
const roundApiOf = (kind: RoundKind) => {
  const base = `/${kind}s`
  return {
    detail: (id: number) => get<ContestDetail>(`${base}/${id}`),
    update: (id: number, body: { title?: string; start?: string; end?: string; intro?: string; problem_ids?: number[]; scoreboard?: boolean; hide_during?: boolean; hide_meta?: boolean; file_io?: boolean; jade_pool?: number; jade_part_pool?: number }) =>
      patch<{ updated: number }>(`${base}/${id}`, body),
    remove: (id: number) => del<{ deleted: number }>(`${base}/${id}`),
    submit: (roundId: number, pid: number, language: string, code: string) =>
      post<{ id: number }>(`${base}/${roundId}/problems/${pid}/submissions`, { language, code }),
    submitObjective: (roundId: number, pid: number, answers: import('@/types').ObjectiveAnswer[]) =>
      post<{ id: number }>(`${base}/${roundId}/problems/${pid}/submissions`, { answers }),
    mySubmissions: (roundId: number) =>
      get<{ revealed: boolean; list: ContestMySubmission[] }>(`${base}/${roundId}/submissions/mine`),
    leaderboard: (roundId: number) => get<LeaderRow[]>(`${base}/${roundId}/leaderboard`),
    setFileIO: (roundId: number, enabled: boolean) =>
      patch<{ file_io: boolean }>(`${base}/${roundId}/file-io`, { enabled }),
    userSubmissions: (roundId: number, pid: number, uid: number) =>
      get<{ list: Submission[] }>(`${base}/${roundId}/problems/${pid}/submissions`, { uid }),
    // AI 生成考试小结（v0.97，组织者/root；style=小结风格，uids=点名表勾选名单）
    generateSummary: (roundId: number, style: string, uids: number[], notes?: string) =>
      client
        .post<ApiResponse<SummaryResult>>(`${base}/${roundId}/summary`, { style, uids, notes: notes ?? '' }, { timeout: 130000 })
        .then((r) => r.data.data),
    // 点名表（v0.97）：全班学生 + 默认勾选（有提交者；老师整行剔除）
    rollcall: (roundId: number) => get<{ list: RollcallStudent[] }>(`${base}/${roundId}/rollcall`),
    paper: (roundId: number) => get<PaperData>(`${base}/${roundId}/paper`),
  }
}

export const contestApi = {
  list: () => get<ContestListItem[]>('/contests'),
  create: (payload: CreateContestPayload) => post<{ id: number }>('/contests', payload),
  ...roundApiOf('contest'),
}

// ---------- 考试（班级级赛事，v0.4.2） ----------

export const examApi = {
  listByClass: (classId: number) =>
    get<{ visible: boolean; list: ExamListItem[] }>(`/classes/${classId}/exams`),
  create: (classId: number, payload: CreateExamPayload) =>
    post<{ id: number }>(`/classes/${classId}/exams`, { ...payload, class_id: classId }),
  ...roundApiOf('exam'),
}

export interface CreateExamPayload {
  title: string
  intro?: string
  start: string
  end: string
  hidden_days?: number
  problem_ids: number[]
  file_io?: boolean
  scoreboard?: boolean // v0.7：开启成绩表（2026-11 起创建缺省 false——UI 为「关闭成绩表」开关，存量场次不动）
  hide_during?: boolean // v0.7：赛期内对参赛者隐藏结果（默认 true）
}

// ---------- 首页公告 ----------

export const noticeApi = {
  get: () => get<{ content: string; html: string }>('/notice'),
}

// ---------- 讨论区（v0.24）：三区通用话题操作 + 题内/比赛独立列表入口 ----------

export interface DiscussTopicBody {
  title: string
  kind: string
  content: string
  related_pids?: number[]
  list_id?: number
  tag_id?: number
  private?: boolean
  bounty?: number // 悬赏（v0.33-②，题内+全局；发布即冻结托管）
}

export const discussApi = {
  listGlobal: (params?: { category?: string; q?: string; page?: number; page_size?: number }, signal?: AbortSignal) =>
    get<DiscussListResult>('/discuss', params, signal),
  createGlobal: (body: DiscussTopicBody) => post<{ id: number }>('/discuss', body),
  detail: (tid: number, page = 1, signal?: AbortSignal) => get<DiscussTopicDetail>(`/discuss/${tid}`, { page }, signal),
  update: (tid: number, body: DiscussTopicBody) => patch<{ updated: number }>(`/discuss/${tid}`, body),
  remove: (tid: number) => del<{ deleted: number }>(`/discuss/${tid}`),
  reply: (tid: number, content: string, replyTo?: number) =>
    post<{ id: number }>(`/discuss/${tid}/replies`, { content, reply_to: replyTo || 0 }),
  deleteReply: (tid: number, rid: number) => del<{ deleted: number }>(`/discuss/${tid}/replies/${rid}`),
  accept: (tid: number, rid: number) => post<{ accepted: number }>(`/discuss/${tid}/replies/${rid}/accept`),
  // 悬赏打赏（v0.33-②）：发帖人专属，从托管池划给回复作者
  tip: (tid: number, rid: number, amount: number) =>
    post<{ tipped: number }>(`/discuss/${tid}/replies/${rid}/tip`, { amount }),
  likeTopic: (tid: number) => post<{ liked: boolean; like_count: number }>(`/discuss/${tid}/like`),
  likeReply: (tid: number, rid: number) =>
    post<{ liked: boolean; like_count: number }>(`/discuss/${tid}/replies/${rid}/like`),
  mod: (tid: number, body: { pinned?: boolean; featured?: boolean; locked?: boolean; private?: boolean }) =>
    post<{ updated: number }>(`/discuss/${tid}/mod`, body),
  report: (tid: number, targetType: 'topic' | 'reply', targetId: number, reason: string) =>
    post<{ count: number; folded: boolean }>(`/discuss/${tid}/report`, {
      target_type: targetType,
      target_id: targetId,
      reason,
    }),
  listProblem: (pid: number, page = 1, pageSize?: number, signal?: AbortSignal) =>
    get<DiscussListResult>(`/problems/${pid}/discuss`, { page, page_size: pageSize }, signal),
  createProblem: (pid: number, body: DiscussTopicBody) =>
    post<{ id: number }>(`/problems/${pid}/discuss`, body),
  listContest: (cid: number, page = 1, pageSize?: number, signal?: AbortSignal) =>
    get<DiscussListResult>(`/contests/${cid}/discuss`, { page, page_size: pageSize }, signal),
  createContest: (cid: number, body: DiscussTopicBody) =>
    post<{ id: number; private: boolean }>(`/contests/${cid}/discuss`, body),
}

// ---------- 站内通知中心（v0.24） ----------

// ---------- 玉经济体（v0.33-①）：本人余额与流水分页 ----------

export const jadeApi = {
  mine: () => get<JadeMine>('/me/jade'),
  ledger: (page = 1) => get<JadeLedgerPage>('/me/jade/ledger', { page }),
}

// ---------- 实物兑换（v0.33-②，默认关；模块开着才有内容） ----------

export interface ShopItem {
  id: number
  name: string
  image: string
  price: number
  stock: number // -1 = 不限
  per_user_limit: number // 0 = 不限购
  active: boolean
}

export interface ShopOrder {
  id: number
  item_id: number
  item_name: string
  price: number
  status: 'pending' | 'fulfilled' | 'rejected'
  note: string
  created_at: string
  done_at: string
  uid?: number
  uname?: string
}

export const shopApi = {
  list: () => get<{ list: ShopItem[]; balance: number }>('/shop'),
  order: (itemId: number, note: string) =>
    post<{ order_id: number; balance: number }>(`/shop/${itemId}/order`, { note }),
  myOrders: () => get<{ list: ShopOrder[] }>('/shop/my-orders'),
}

// ---------- AI 助教（v0.33-④）：分级提示 + 找 bug ----------

export interface AiHintLevel {
  level: number
  unlocked: boolean
  price: number
  has_content: boolean
}

export type AiDebugSource = { assignment_id: number } | { exam_id: number }

export const aiTutorApi = {
  status: (pid: number) =>
    get<{
      enabled: boolean
      free?: boolean // root/特权层：默认已解锁、免确认（2026-10-30）
      name?: string
      levels?: AiHintLevel[]
      debug_price?: number
      daily_left?: number
    }>(`/problems/${pid}/ai`),
  getHint: (pid: number, level: number) =>
    get<{ hint: { content: string; content_html: string; unlocked: boolean; at?: string } }>(`/problems/${pid}/ai/hint/${level}`),
  buyHint: (pid: number, level: number) =>
    // 可能真生成（后端 AI 客户端上限 120s）：同 debug，放开到 130s 避免前端 20s 先断
    client
      .post<
        ApiResponse<{
          hint: { content: string; content_html: string; unlocked: boolean }
          charged: boolean
          price?: number
          balance?: number
        }>
      >(`/problems/${pid}/ai/hint/${level}`, {}, { timeout: 130000 })
      .then((r) => r.data.data),
  debug: (sid: number, source?: AiDebugSource) =>
    // 真生成常超 20s（后端 AI 客户端上限 120s）：全局 20s 超时会先断、后端却继续跑完
    //（审计佐证：失败全为配置错误、无超时）——生成类请求放开到 130s 对齐后端
    client
      .post<ApiResponse<{ content: string; content_html: string; price: number; balance: number }>>(
        `/submissions/${sid}/ai-debug`, {}, { params: source, timeout: 130000 },
      )
      .then((r) => r.data.data),
  // 提交者看最近一次分析，其他人仅看自己发起的最近一次分析。
  result: (sid: number) => get<{ content: string; content_html: string }>(`/submissions/${sid}/ai-debug`),
}

export const notifyApi = {
  badge: () => get<{ unread: number }>('/me/notifications/badge'),
  list: (params?: { filter?: string; type?: string; page?: number }) =>
    get<{ list: NotificationItem[]; total: number; unread: number }>('/me/notifications', params),
  read: (ids?: number[]) => post<{ unread: number }>('/me/notifications/read', ids ? { ids } : { all: true }),
  prefs: () => get<NotifyPrefsResult>('/me/notify-prefs'),
  savePrefs: (email: string[]) => put<{ saved: boolean }>('/me/notify-prefs', { email }),
}

// ---------- 讨论区管理（v0.24）：举报队列 / 禁言 / 全站广播 ----------

export const discussAdminApi = {
  reports: (params?: { status?: string; page?: number }) =>
    get<{ list: DiscussReportItem[]; total: number }>('/admin/discuss/reports', params),
  resolve: (body: { ids: number[]; action: string; days?: number; message?: string }) =>
    post<{ resolved: number }>('/admin/discuss/reports/resolve', body),
  mutes: () => get<{ list: DiscussMuteItem[] }>('/admin/discuss/mutes'),
  addMute: (body: { uid: number; days: number; reason: string }) => post<{ muted: number }>('/admin/discuss/mutes', body),
  liftMute: (id: number) => del<{ lifted: number }>(`/admin/discuss/mutes/${id}`),
  broadcast: (title: string, body: string) => post<{ count: number }>('/admin/broadcast', { title, body }),
}

// ---------- 代码查重 + AI 代写线索（v0.104.12）：范围 = 作业 | 比赛 / 考试 ----------
// 单任务骨架同导入 / 备份 / 整理：启动即返回、进度走 status（轮询 + SSE task 信号）；
// 结果只在服务端进程内存里保留 30 分钟，过期 / 重启后重扫即可。

// 范围参数 → query（round 缺省时 axios 自动省略 undefined）
function simParams(q: SimScopeQuery, extra?: Record<string, unknown>): Record<string, unknown> {
  return { kind: q.kind, round: q.round, id: q.id, ...extra }
}

export const simApi = {
  // 范围摘要（标题 / 人数 / 题数 / 提交数 / 是否已有结果）；无权限 403、不存在 404
  // ——页面自带错误态（无权限 / 不存在各落一块说明），_silent 不再叠一条全局提示
  scope: (q: SimScopeQuery) =>
    client
      .get<ApiResponse<SimScopeInfo>>('/similarity/scope', { params: simParams(q), _silent: true } as never)
      .then((r) => r.data.data),
  // 启动扫描（全站单任务：已有任务进行中 409）；threshold 0.3–0.9，缺省 0.5
  scan: (q: SimScopeQuery, threshold = 0.5) =>
    post<{ started: boolean }>('/similarity/scan', { kind: q.kind, round: q.round, id: q.id, threshold }),
  status: (q: SimScopeQuery) =>
    client
      .get<ApiResponse<SimStatus>>('/similarity/scan/status', { params: simParams(q), _silent: true } as never)
      .then((r) => r.data.data),
  // 最近一次结果按 min 过滤。空集合在接口边界归一，零相似组也可能有独立线索。
  // 404 已过期，其他错误由页面提供重试入口。
  result: (q: SimScopeQuery, min?: number) =>
    client
      .get<ApiResponse<SimResult>>('/similarity/scan/result', { params: simParams(q, { min }), _silent: true } as never)
      .then(({ data }) => {
        const result = data.data
        if (!result?.stats) throw new Error('查重结果缺少统计信息')
        return {
          ...result,
          reps: result.reps ?? [],
          groups: result.groups ?? [],
          pairs: result.pairs ?? [],
          signals: result.signals ?? [],
        }
      }),
  cancel: (q: SimScopeQuery) => post<{ cancel_requested: boolean }>('/similarity/scan/cancel', simParams(q)),
  // 对照弹窗：两份代码（原文 + 变量名归一文本）与比对结果；只认本次结果池内的提交号
  pair: (q: SimScopeQuery, a: number, b: number) =>
    get<SimPairData>('/similarity/pair', simParams(q, { a, b })),
  // 只取一份代码（线索弹窗看代码用）：同一接口不带 b
  code: (q: SimScopeQuery, sid: number) => get<SimCodeResp>('/similarity/pair', simParams(q, { a: sid })),
}

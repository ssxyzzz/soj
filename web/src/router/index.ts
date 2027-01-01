import { createRouter, createWebHistory } from 'vue-router'

import MainLayout from '@/layouts/MainLayout.vue'
import { authApi } from '@/api'
import { useUserStore } from '@/stores/user'

// 视图全部懒加载（v0.28 打包批）：主包只留布局/框架/公共依赖，重页面（管理后台/
// 导入/挑战/编辑器族/试卷）按路由按需拉取；MainLayout 每路由必用，保持静态引入。

declare module 'vue-router' {
  interface RouteMeta {
    title?: string
    requiresAuth?: boolean
    requiresAdmin?: boolean
    requiresPerm?: string
    staffOnly?: boolean
  }
}

// 题目的子页面沿用同一来源前缀。刷新、新标签、直接访问都不依赖浏览器历史。
const studyRoots = {
  list: 'lists/:lid',
  assignment: 'assignments/:aid',
  exam: 'exams/:examId',
  contest: 'contests/:contestId',
  pk: 'classes/:classId/pk/:raceId',
} as const
const problemOrigins = Object.entries(studyRoots)
const courseView = () => import('@/views/CourseView.vue')
const discussEditor = () => import('@/views/DiscussEditorView.vue')

const router = createRouter({
  history: createWebHistory(),
  // URL 即状态（v0.39）：后退/前进恢复上次滚动位置，新导航回顶
  scrollBehavior(_to, _from, savedPosition) {
    // v0.82.1 题单详情页滚动由页面级快照接管（展开态恢复后再精确定位；vue-router 的
    // savedPosition 是浏览器陈旧位置，会异步覆盖页面 nextTick 的恢复——ego 实锤 2000 被冲成 31268）
    if (_to.name === 'list-detail') return false
    // 同页切换筛选或页签只替换查询参数，保留当前视口与键盘焦点。
    if (_to.path === _from.path && ['courses', 'course-lesson', 'lists', 'classes', 'class-detail', 'contests', 'user-profile', 'settings'].includes(String(_to.name))) return false
    return savedPosition ?? { top: 0 }
  },
  routes: [
    {
      path: '/',
      component: MainLayout,
      children: [
        { path: '', name: 'home', component: () => import('@/views/HomeView.vue'), meta: { title: '首页' } },
        {
          path: 'courses', name: 'courses', component: () => import('@/views/CoursesView.vue'),
          meta: { title: '课程', requiresAuth: true },
        },
        {
          path: 'courses/:id(\\d+)/edit', name: 'course-edit', component: () => import('@/views/CourseEditView.vue'),
          meta: { title: '编辑课程', requiresAuth: true, requiresPerm: 'course.manage' },
        },
        {
          path: 'courses/:id(\\d+)', name: 'course-detail', component: courseView,
          meta: { title: '课程目录', requiresAuth: true },
        },
        {
          path: 'courses/:id(\\d+)/:lesson', name: 'course-lesson', component: courseView,
          meta: { title: '课时学习', requiresAuth: true },
        },
        {
          path: 'problems',
          name: 'problems',
          component: () => import('@/views/ProblemListView.vue'),
          meta: { title: '题库' },
        },
        {
          path: 'discuss',
          name: 'discuss',
          component: () => import('@/views/DiscussView.vue'),
          meta: { title: '讨论', requiresAuth: true },
        },
        {
          path: 'discuss/new',
          name: 'discuss-new',
          component: discussEditor,
          meta: { title: '发起讨论', requiresAuth: true },
        },
        {
          path: 'problems/:pid(\\d+)/discuss/new',
          name: 'problem-discuss-new',
          component: discussEditor,
          props: true,
          meta: { title: '发起题目讨论', requiresAuth: true },
        },
        {
          path: 'contests/:cid(\\d+)/discuss/new',
          name: 'contest-discuss-new',
          component: discussEditor,
          props: true,
          meta: { title: '发起比赛讨论', requiresAuth: true },
        },
        {
          path: 'discuss/:tid(\\d+)/edit',
          name: 'discuss-edit',
          component: discussEditor,
          props: true,
          meta: { title: '编辑话题', requiresAuth: true },
        },
        {
          path: 'discuss/:tid',
          name: 'discuss-topic',
          component: () => import('@/views/DiscussTopicView.vue'),
          meta: { title: '讨论', requiresAuth: true },
        },
        {
          path: 'notifications',
          name: 'notifications',
          component: () => import('@/views/NotificationsView.vue'),
          meta: { title: '消息中心', requiresAuth: true },
        },
        {
          path: 'lists',
          name: 'lists',
          component: () => import('@/views/ListsView.vue'),
          meta: { title: '题单', requiresAuth: true },
        },
        {
          path: 'lists/:id/edit',
          name: 'list-edit',
          component: () => import('@/views/ListEditView.vue'),
          meta: { title: '编辑题单', requiresAuth: true },
        },
        {
          path: 'lists/:id',
          name: 'list-detail',
          component: () => import('@/views/ListDetailView.vue'),
          meta: { title: '题单', requiresAuth: true },
        },
        ...problemOrigins.flatMap(([origin, root]) => [
          {
            path: root + '/problems/:id/solution',
            name: origin + '-problem-solution',
            component: () => import('@/views/ProblemSolutionView.vue'),
            meta: { title: '题解', requiresAuth: true },
          },
          {
            path: root + '/problems/:id/edit',
            name: origin + '-problem-edit',
            component: () => import('@/views/ProblemEditView.vue'),
            meta: { title: '编辑题目', requiresAuth: true },
          },
        ]),
        {
          path: studyRoots.list + '/problems/:id',
          name: 'list-problem',
          component: () => import('@/views/ProblemDetailView.vue'),
          meta: { title: '题单题目', requiresAuth: true },
        },
        {
          path: studyRoots.pk + '/problems/:id',
          name: 'pk-problem',
          component: () => import('@/views/ProblemDetailView.vue'),
          meta: { title: '课堂 PK 题目', requiresAuth: true },
        },
        {
          path: 'problems/create',
          name: 'problem-create',
          component: () => import('@/views/ProblemCreateView.vue'),
          meta: { title: '新建题目', requiresPerm: 'problem.create' },
        },
        {
          path: 'problems/:id/edit',
          name: 'problem-edit',
          // 编辑权限是题目级（can_edit_statement），由编辑页自查；静态权限位守卫不适用
          component: () => import('@/views/ProblemEditView.vue'),
          meta: { title: '编辑题目', requiresAuth: true },
        },
        {
          path: 'problems/:id/solution',
          name: 'problem-solution',
          // 文字题解独立页（v0.104.4 去弹窗化）：题目页与赛事做题页「答案解析」卡跳入；
          // 题解接口需登录，未登录由守卫带 redirect 弹登录
          component: () => import('@/views/ProblemSolutionView.vue'),
          meta: { title: '题解', requiresAuth: true },
        },
        {
          path: 'problems/:id',
          name: 'problem-detail',
          component: () => import('@/views/ProblemDetailView.vue'),
          meta: { title: '题目' },
        },
        {
          path: 'classes',
          name: 'classes',
          component: () => import('@/views/ClassesView.vue'),
          meta: { title: '班级' },
        },
        {
          path: 'classes/:id',
          name: 'class-detail',
          component: () => import('@/views/ClassDetailView.vue'),
          meta: { title: '班级' },
        },
        {
          path: 'contests',
          name: 'contests',
          component: () => import('@/views/ContestsView.vue'),
          meta: { title: '比赛' },
        },
        {
          path: 'contests/:id',
          name: 'contest-detail',
          component: () => import('@/views/ContestDetailView.vue'),
          meta: { title: '比赛' },
        },
        {
          path: studyRoots.contest + '/problems/:id',
          name: 'contest-problem',
          component: () => import('@/views/ContestProblemView.vue'),
          meta: { title: '赛题' },
        },
        {
          path: 'assignments/:id',
          name: 'assignment-detail',
          component: () => import('@/views/AssignmentView.vue'),
          meta: { title: '作业' },
        },
        {
          // 作业做题专属路由（v0.77）：面包屑 + 切题统一头，与比赛/考试做题页形态对齐；
          // 复用 ProblemDetailView（题段参数沿用 :id，作业段 :aid 区分）。
          // 可见性后端把门（作业详情非班级成员 403 → 前端降级普通题页）
          path: studyRoots.assignment + '/problems/:id',
          name: 'assignment-problem',
          component: () => import('@/views/ProblemDetailView.vue'),
          meta: { title: '作业题目' },
        },
        {
          path: 'exams/:id',
          name: 'exam-detail',
          component: () => import('@/views/ExamDetailView.vue'),
          meta: { title: '考试' },
        },
        {
          path: studyRoots.exam + '/problems/:id',
          name: 'exam-problem',
          component: () => import('@/views/ExamProblemView.vue'),
          meta: { title: '考题' },
        },
        {
          path: 'submissions',
          name: 'submissions',
          component: () => import('@/views/SubmissionListView.vue'),
          meta: { title: '提交记录', staffOnly: true },
        },
        {
          path: 'rank',
          name: 'rank',
          component: () => import('@/views/RankView.vue'),
          meta: { title: '排名' },
        },
        {
          path: 'users/:id',
          name: 'user-profile',
          // 公开主页（v0.17）：登录后可见，未登录由守卫带 redirect 弹登录
          component: () => import('@/views/UserProfileView.vue'),
          meta: { title: '用户主页', requiresAuth: true },
        },
        {
          path: 'settings',
          name: 'settings',
          component: () => import('@/views/SettingsView.vue'),
          meta: { title: '个人设置', requiresAuth: true },
        },
        {
          path: 'jade',
          name: 'jade',
          // 我的玉（v0.33-①）：余额与流水独立页（2026-10-30 拍板：不并入 settings）
          component: () => import('@/views/JadeView.vue'),
          meta: { title: '我的玉', requiresAuth: true },
        },
        {
          path: 'diff',
          name: 'code-diff',
          // 代码对比工具（v0.47）：双栏贴代码 + 过滤注释 diff，页脚入口；登录后可用
          component: () => import('@/views/DiffView.vue'),
          meta: { title: '代码对比', requiresAuth: true },
        },
        {
          path: 'similarity',
          name: 'similarity',
          // 代码查重 + AI 代写线索（v0.104.12）：按作业 / 比赛·考试范围扫描，入口在作业页与
          // 场次详情的管理卡（带 ?kind=&round=&id=）；范围权限在接口层校验，无参进页落空态引导
          component: () => import('@/views/CodeSimilarityView.vue'),
          meta: { title: '代码查重', requiresAuth: true },
        },
        {
          path: 'draw',
          name: 'draw',
          // 手绘画板（v0.60）：自研 roughjs 手绘引擎（懒加载独立 chunk），页脚入口；
          // 登录后可用；画稿仅 localStorage 本地暂存，后端零存储
          component: () => import('@/views/BoardView.vue'),
          meta: { title: '画板', requiresAuth: true },
        },
        {
          path: 'admin',
          name: 'admin',
          component: () => import('@/views/AdminView.vue'),
          meta: { title: '管理', requiresAdmin: true },
        },
        {
          path: 'import',
          name: 'import',
          component: () => import('@/views/ImportView.vue'),
          meta: { title: '导入题目', requiresPerm: 'problem.import' },
        },
      ],
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { title: '登录' },
    },
    {
      path: '/contests/:id/paper',
      name: 'contest-paper',
      component: () => import('@/views/PaperView.vue'),
      props: { kind: 'contest' },
      meta: { title: '打印试卷', requiresAuth: true },
    },
    {
      path: '/exams/:id/paper',
      name: 'exam-paper',
      component: () => import('@/views/PaperView.vue'),
      props: { kind: 'exam' },
      meta: { title: '打印试卷', requiresAuth: true },
    },
    {
      path: '/problems/:id/paper',
      name: 'problem-paper',
      component: () => import('@/views/PaperView.vue'),
      props: { kind: 'problem' },
      meta: { title: '导出试卷', requiresAuth: true },
    },
    ...problemOrigins.filter(([origin]) => origin !== 'contest').map(([origin, root]) => ({
      path: '/' + root + '/problems/:id/challenge',
      name: origin + '-problem-challenge',
      component: () => import('@/views/ChallengeView.vue'),
      meta: { title: '挑战模式', requiresAuth: true },
    })),
    {
      path: '/problems/:id/challenge',
      name: 'problem-challenge',
      // 挑战全屏页（v0.23）：脱离 MainLayout 独立画布，倒计时不吃导航栏
      component: () => import('@/views/ChallengeView.vue'),
      meta: { title: '挑战模式', requiresAuth: true },
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('@/views/NotFoundView.vue'),
      meta: { title: '页面不存在' },
    },
  ],
})

router.beforeEach(async (to, from) => {
  // 与请求身份同一来源（pinia store，每标签页一份内存态）：
  // 直接读共享 localStorage 会拿到其他标签页登录的账号，守卫与请求判权不一致
  const userStore = useUserStore()
  // 游客可见面（v0.7.3）：仅首页/题库/题目详情，其余一律引到登录页（服务端接口同步收紧）
  if (!userStore.token) {
    const guestOpen = to.name === 'home' || to.name === 'problems' || to.name === 'problem-detail'
    if (!guestOpen && to.name !== 'login' && to.name !== 'not-found') {
      return { path: '/login', query: { redirect: to.fullPath } }
    }
  }
  if (to.meta.requiresAdmin) {
    // 直达 /admin 先核对当前授权，避免按上次登录时的权限挂载面板。
    if (!from.meta.requiresAdmin) {
      try {
        if (!userStore.syncAccess(await authApi.me())) return { path: '/' }
      } catch {
        return { path: '/' }
      }
    }
    if (!userStore.canAdmin) return { path: '/' }
  }
  // 通用权限位守卫：requiresPerm 为权限位 id（如 problem.create）
  if (to.meta.requiresPerm && !userStore.can(to.meta.requiresPerm as string)) {
    return { path: '/' }
  }
  if (to.meta.staffOnly && !userStore.can('submission.view.all')) {
    return { path: '/' }
  }
  if (to.meta.requiresAuth && !userStore.token) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  document.title = to.meta.title ? `${to.meta.title} - SOJ` : 'SOJ'
})

// 发版后旧标签页按旧 hash 拉路由懒 chunk：服务器已无该文件、SPA fallback 回 index.html，
// 动态 import() 抛错、导航中止——此时 beforeEach 已改 title、URL 与视图滞留旧页（用户感知
// 「点击无反应/界面卡住」，chunk 尚在磁盘缓存的路由仍能进，症状呈偶发）。此处整页导航到
// 目标路由：拿到新 index.html 与新 chunk 引用，一次刷新完成版本升级（v0.46 SW 预缓存
// 落地前的止血）。10s 时间窗防循环：真断网时刷新后仍失败，不在同一路径上无限重载。
router.onError((error, to, from) => {
  if (!error?.message || !/dynamically imported|imported module|module script/i.test(error.message)) return
  // 导航已失败：回滚 beforeEach 预设的目标页标题（视图实际还停在 from）
  document.title = from.meta.title ? `${from.meta.title} - SOJ` : 'SOJ'
  const last = Number(sessionStorage.getItem('soj:chunk-reload') ?? 0)
  if (to?.fullPath && Date.now() - last > 10_000) {
    sessionStorage.setItem('soj:chunk-reload', String(Date.now()))
    window.location.href = to.fullPath
  }
})

export default router

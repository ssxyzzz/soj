<script setup lang="ts">
// 管理后台（v0.35-① 信息架构重组）：左列导航按 人员/内容/运营/系统 四组眉题分区，
// 条目单行化（去副标题）+ 待办徽标（讨论区=待处理举报、兑换商店=待发货订单，
// 进页拉一次、每次切分区后刷新——面板 v-if 销毁重建，处理结果即时反映到徽标）。
// 面板仍 v-if 切换（各自拉数据），实现见 components/admin/*，角色清单由 stores/adminRoles 共享。
// ?section= 深链：旧值（tags/sources/meta/duplicates/seed）映射进 problems 分区；
// 切换分区回写 URL（仿设置页 ?tab= 模式，刷新/分享保持当前分区）。
// 角色管理仅 root 可见（后端同样硬编码 root，增删改不可下放）。
import { computed, onMounted, ref, watch } from 'vue'
import {
  Bot, DatabaseBackup, Layers, LibraryBig, Megaphone, MessagesSquare,
  ScrollText, Settings2, ShieldCheck, ShoppingBag, UsersRound, type LucideIcon,
} from 'lucide-vue-next'
import { onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'

import BackupPanel from '@/components/admin/BackupPanel.vue'
import DiscussPanel from '@/components/admin/DiscussPanel.vue'
import DuplicateProblemsPanel from '@/components/admin/DuplicateProblemsPanel.vue'
import LevelPanel from '@/components/admin/LevelPanel.vue'
import NoticePanel from '@/components/admin/NoticePanel.vue'
import RolesPanel from '@/components/admin/RolesPanel.vue'
import SecurityLogsPanel from '@/components/admin/SecurityLogsPanel.vue'
import SeedProblemsPanel from '@/components/admin/SeedProblemsPanel.vue'
import SettingsPanel from '@/components/admin/SettingsPanel.vue'
import ShopPanel from '@/components/admin/ShopPanel.vue'
import AiPanel from '@/components/admin/AiPanel.vue'
import TagsPanel from '@/components/admin/TagsPanel.vue'
import TidyPanel from '@/components/admin/TidyPanel.vue'
import UsersPanel from '@/components/admin/UsersPanel.vue'
import { adminApi } from '@/api'
import { useListener, useMediaQuery } from '@/composables/useWindowListener'
import { useUserStore } from '@/stores/user'
import { adminTarget, type AdminSection, type BadgeKind } from '@/utils/adminAccess'

const userStore = useUserStore()
const route = useRoute()
const router = useRouter()

const icons: Record<AdminSection, LucideIcon> = {
  users: UsersRound, roles: ShieldCheck, problems: LibraryBig, notice: Megaphone,
  discuss: MessagesSquare, shop: ShoppingBag, ai: Bot, levels: Layers,
  settings: Settings2, backup: DatabaseBackup, security: ScrollText,
}
const visibleGroups = computed(() => userStore.adminGroups)
const isRoot = computed(() => userStore.role === 'root')
const target = computed(() => adminTarget(visibleGroups.value, route.query.section, isRoot.value))
const section = computed(() => target.value.section)
const subTab = ref(target.value.tab)

// 地址、选中项和挂载的面板都从可见分区中选取；无权限的深链不挂载原面板。
watch(target, selected => {
  if (route.name !== 'admin') return
  if (!selected.section) {
    void router.replace('/')
    return
  }
  subTab.value = selected.tab
  if (route.query.section !== selected.canonical) {
    void router.replace({ query: { ...route.query, section: selected.canonical } })
  }
}, { immediate: true })

// 窄屏下只平移导航栏，打开深链或从桌面切过来时也能看到当前分区。
const nav = ref<HTMLElement>()
const compact = useMediaQuery('(max-width: 992px)')
function revealSection() {
  const bar = nav.value
  const active = bar?.querySelector<HTMLElement>('[aria-current]')
  if (!compact.value || !bar || !active) return
  bar.scrollLeft = active.offsetLeft - (bar.clientWidth - active.offsetWidth) / 2
}
onMounted(revealSection)
useListener(window, 'resize', revealSection)

// 待办徽标：字段级权限——无 discussion.manage 的教师拿不到 discuss_reports、
// 非 root 拿不到 shop_orders（后端省略字段），徽标自然不渲染
const todo = ref<{ discuss_reports?: number; shop_orders?: number }>({})
watch([compact, section, todo], revealSection, { flush: 'post' })

async function loadTodo() {
  try {
    todo.value = await adminApi.todoCounts()
  } catch {
    // 静默失败：徽标缺席即可，不打断后台使用
  }
}
function badgeCount(kind?: BadgeKind): number {
  if (kind === 'reports') return todo.value.discuss_reports ?? 0
  if (kind === 'orders') return todo.value.shop_orders ?? 0
  return 0
}
function badgeText(n: number): string {
  return n > 99 ? '99+' : String(n)
}

// 页签和分区在离开前检查同一份草稿，用户选「留下」时页签也保持不变。
const tagsPanel = ref<InstanceType<typeof TagsPanel>>()
function guardTagsDirty() {
  return tagsPanel.value?.confirmLeave() ?? true
}

onBeforeRouteUpdate((to, from) => {
  if (section.value === 'problems' && to.query.section !== from.query.section) return guardTagsDirty()
})

function switchSection(key: AdminSection) {
  if (key === section.value) return
  void router.replace({ query: { ...route.query, section: key } })
}

watch(section, () => {
  if (userStore.can('discussion.manage') || isRoot.value) void loadTodo()
  else todo.value = {}
}, { immediate: true })
</script>

<template>
  <div class="admin-wrap">
    <div class="page-head">
      <div class="kicker">ADMIN</div>
      <h1 class="page-title">管理后台<small>{{ userStore.role === 'root' ? '超级管理员 · 全部面板可用' : '按角色权限显示可用面板' }}</small></h1>
    </div>
    <div class="admin-layout">
      <nav ref="nav" class="card admin-nav" aria-label="后台分区">
        <div v-for="g in visibleGroups" :key="g.title" class="nav-group">
          <div class="anav-eyebrow">{{ g.title }}</div>
          <button
            v-for="it in g.items"
            :key="it.key"
            type="button"
            class="nav-item"
            :class="{ active: section === it.key }"
            :aria-current="section === it.key ? 'true' : undefined"
            @click="switchSection(it.key)"
          >
            <component :is="icons[it.key]" v-if="!compact" :size="17" aria-hidden="true" />
            {{ it.label }}
            <span v-if="badgeCount(it.badge) > 0" class="nav-badge">{{ badgeText(badgeCount(it.badge)) }}</span>
          </button>
        </div>
      </nav>

      <div class="admin-main">
        <UsersPanel v-if="section === 'users'" />
        <RolesPanel v-else-if="section === 'roles'" />
        <template v-else-if="section === 'problems'">
          <el-tabs v-model="subTab" class="admin-tabs" :before-leave="guardTagsDirty">
            <el-tab-pane v-if="isRoot" name="tidy" label="题库整理" />
            <el-tab-pane v-if="isRoot" name="tags" label="知识树" />
            <el-tab-pane v-if="isRoot" name="meta" label="标签树" />
            <el-tab-pane name="duplicates" label="重复题扫描" />
            <el-tab-pane v-if="isRoot" name="seed" label="种子题管理" />
          </el-tabs>
          <TagsPanel
            v-if="subTab === 'tags' || subTab === 'meta'"
            :key="subTab"
            ref="tagsPanel"
            :tree="subTab === 'meta' ? 'meta' : 'knowledge'"
          />
          <DuplicateProblemsPanel v-else-if="subTab === 'duplicates'" />
          <SeedProblemsPanel v-else-if="subTab === 'seed'" />
          <TidyPanel v-else-if="subTab === 'tidy'" />
        </template>
        <LevelPanel v-else-if="section === 'levels'" />
        <NoticePanel v-else-if="section === 'notice'" />
        <DiscussPanel v-else-if="section === 'discuss'" />
        <ShopPanel v-else-if="section === 'shop'" />
        <AiPanel v-else-if="section === 'ai'" />
        <SettingsPanel v-else-if="section === 'settings'" />
        <BackupPanel v-else-if="section === 'backup'" />
        <SecurityLogsPanel v-else-if="section === 'security'" />
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 后台左列是分区导航，窄屏移到内容上方，宽度与 PageShell 的副列对齐。 */
.admin-wrap {
  max-width: var(--soj-container);
  margin: 0 auto;
}

.admin-layout {
  display: grid;
  grid-template-columns: var(--soj-aside-w) minmax(0, 1fr);
  gap: var(--soj-sp-24);
  align-items: start;
}

.admin-nav,
.nav-group,
.admin-main {
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-16);
  min-width: 0;
}

.admin-nav {
  position: relative;
  padding: var(--soj-sp-12);
  gap: var(--soj-sp-12);
}

/* 足够高时才固定导航，避免小窗口中底部入口滚不到。 */
@media (min-width: 993px) and (min-height: 800px) {
  .admin-nav {
    position: sticky;
    top: var(--soj-sticky-top);
  }
}

.nav-group {
  gap: var(--soj-sp-4);
}

.anav-eyebrow {
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  letter-spacing: 0.16em;
  color: var(--soj-ink-3);
  padding: var(--soj-sp-4) var(--soj-sp-12) var(--soj-sp-2);
}

.nav-item {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  border: 1px solid transparent;
  border-radius: var(--el-border-radius-base);
  padding: var(--soj-sp-8) var(--soj-sp-12);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s;
  background: none;
  font: inherit;
  font-size: var(--soj-fs-14);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-heading);
  line-height: 20px;
  white-space: nowrap;
}

.nav-item:hover {
  background: var(--soj-surface-2);
}

.nav-item.active {
  color: var(--soj-blue);
  background: var(--soj-blue-soft);
  font-weight: var(--soj-fw-bold);
}

.nav-item:focus-visible {
  outline: 2px solid var(--soj-blue);
  outline-offset: 2px;
}

.nav-badge {
  margin-left: auto;
  min-width: 18px;
  padding: 0 var(--soj-sp-4);
  border-radius: var(--soj-radius-pill);
  background: var(--el-color-danger);
  color: var(--soj-white);
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  line-height: 18px;
  text-align: center;
}

@media (max-width: 992px) {
  .admin-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--soj-sp-16);
  }

  .admin-nav,
  .nav-group {
    flex-direction: row;
    gap: var(--soj-sp-6);
  }

  .admin-nav {
    overflow-x: auto;
    scrollbar-width: none;
    padding: var(--soj-sp-8);
  }

  .nav-group {
    flex: none;
  }

  .anav-eyebrow {
    display: none;
  }

  .nav-item {
    padding: var(--soj-sp-6) var(--soj-sp-14);
    border-radius: var(--soj-radius-pill);
    border-color: var(--soj-line);
  }

  .nav-item.active {
    border-color: var(--soj-blue-line);
  }
}
</style>

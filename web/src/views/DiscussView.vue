<script setup lang="ts">
// 导航栏讨论区（v0.24）：全站学习分享（心得/路线/讲解/反馈）。
// 版式对齐题单/比赛列表页：page-head（kicker + 大标题）+ soj-seg 分段筛选 + 副列动作卡。
// 纯学习导向不做水区：发帖必选类型 + 新号冷静期 + 限速（服务端闸门）。
import { computed, onMounted, ref, watch } from 'vue'
import { Search } from '@element-plus/icons-vue'
import { RouterLink, useRouter } from 'vue-router'

import { useSiteStore } from '@/stores/site'
import { useUserStore } from '@/stores/user'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import DiscussTopicList from '@/components/discuss/DiscussTopicList.vue'
import { discussApi } from '@/api'
import { useListQuery } from '@/composables/useListQuery'
import type { DiscussTopic } from '@/types'

const router = useRouter()
const q = ref('')
const site = useSiteStore()
const userStore = useUserStore()
// 发讨论贴权限位（v0.48）：三区主楼+回复通用，无位者整个发帖卡不渲染
const canPost = computed(() => userStore.can('discussion.create'))
const siteReady = ref(false)
// 总开关关闭：导航项已隐藏，直达 URL 也只显示空态（接口本身另有闸门）
const closed = computed(() => siteReady.value && !site.discussGlobalEnabled)
const refreshToken = ref(0)
const disabled = ref(false)
const disabledReason = ref('')

const CATS: [string, string][] = [
  ['', '全部'],
  ['experience', '学习心得'],
  ['route', '刷题路线'],
  ['tutorial', '知识讲解'],
  ['feedback', '站点反馈'],
]
const initial = useListQuery().str('category')
const category = ref(CATS.some(([key]) => key === initial) ? initial : '')

function fetcher(page: number) {
  return discussApi.listGlobal({ category: category.value || undefined, q: q.value || undefined, page }).then((r) => {
    disabled.value = r.enabled === false
    disabledReason.value = r.disabled_reason || ''
    return r
  })
}

function openTopic(t: DiscussTopic) {
  router.push(`/discuss/${t.id}`)
}

watch(q, (value) => {
  if (!value) refreshToken.value++
})
watch([category], () => {
  refreshToken.value++
})
onMounted(async () => {
  await site.ensure()
  siteReady.value = true
  refreshToken.value++
})
</script>

<template>
  <el-empty v-if="closed" description="讨论区未开放" />
  <PageShell v-else>
    <div class="page-head">
      <div class="kicker">DISCUSS</div>
      <h1 class="page-title">
        讨论
        <small>学习心得 · 刷题路线 · 知识讲解 · 站点反馈</small>
      </h1>
    </div>

    <el-alert v-if="disabled" :title="disabledReason || '讨论区已关闭'" type="warning" :closable="false" />

    <template v-else>
      <div class="seg-row">
        <div class="soj-seg page-seg">
          <button
            v-for="[value, label] in CATS"
            :key="value || 'all'"
            :class="{ on: category === value }"
            @click="category = value"
          >
            {{ label }}
          </button>
        </div>
        <form class="soj-input discussion-search" role="search" @submit.prevent="refreshToken++">
          <el-icon><Search /></el-icon>
          <input v-model="q" type="search" aria-label="搜索讨论标题" placeholder="搜索标题" />
          <button type="submit">搜索</button>
        </form>
      </div>

      <DiscussTopicList scope="global" :fetcher="fetcher" :refresh-token="refreshToken" :category="category" sync-query @open="openTopic" />
    </template>

    <template #aside>
      <RailCard v-if="canPost" class="aside-card">
        <template #title>
          <TipLabel label="发起讨论" tip="分享学习经验、刷题路线或知识讲解；发帖必选类型，新号有冷静期，请勿灌水" />
        </template>
        <el-button v-if="disabled" type="primary" class="rail-action" disabled>发帖</el-button>
        <el-button
          v-else :tag="RouterLink" class="rail-action" type="primary"
          :to="{ name: 'discuss-new', query: { category: category || undefined } }"
        >
          发帖
        </el-button>
      </RailCard>
      <RailCard v-if="disabled" title="讨论区已锁定" class="aside-card">
        <p class="hint">{{ disabledReason }}</p>
      </RailCard>
    </template>
  </PageShell>
</template>

<style scoped>
.seg-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--soj-sp-12);
  margin-bottom: var(--soj-sp-14);
  flex-wrap: wrap;
}

.discussion-search {
  width: min(100%, 272px);
  padding-right: var(--soj-sp-6);
}

.discussion-search button {
  border: 0;
  border-radius: var(--soj-radius-pill);
  background: var(--soj-blue-soft);
  color: var(--soj-blue-deep);
  font: inherit;
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-emphasis);
  padding: var(--soj-sp-6) var(--soj-sp-14);
  cursor: pointer;
}

.discussion-search button:hover {
  color: var(--soj-white);
  background: var(--soj-blue);
}

@media (max-width: 520px) {
  .discussion-search { width: 100%; }
}
</style>

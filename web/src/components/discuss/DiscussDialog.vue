<script setup lang="ts">
// 讨论弹窗容器（v0.24）：题内/比赛讨论共用的「列表 ↔ 话题详情」导航壳。
// 列表和详情在弹窗中切换，发帖、编辑由独立路由承载。
import { computed, defineAsyncComponent, ref } from 'vue'
import { RouterLink } from 'vue-router'

import PageCrumbs from '@/components/PageCrumbs.vue'
import { discussApi } from '@/api'
import { useUserStore } from '@/stores/user'
import type { DiscussScope, DiscussTopic } from '@/types'
const DiscussTopicList = defineAsyncComponent(() => import('./DiscussTopicList.vue'))
const DiscussTopicDetail = defineAsyncComponent(() => import('./DiscussTopicDetail.vue'))

const userStore = useUserStore()
// 发讨论贴权限位（v0.48）：三区主楼+回复通用，无位者不显示发起入口
const canPost = computed(() => userStore.can('discussion.create'))

const props = defineProps<{
  scope: Exclude<DiscussScope, 'global'>
  scopeId: number
  /** 弹窗标题（如「P12 两数之和 · 讨论」） */
  title?: string
}>()

const visible = defineModel<boolean>({ default: false })

type Mode = { name: 'list' } | { name: 'topic'; tid: number }
const mode = ref<Mode>({ name: 'list' })
const refreshToken = ref(0)
const postLink = computed(() => props.scope === 'problem'
  ? { name: 'problem-discuss-new', params: { pid: props.scopeId } }
  : { name: 'contest-discuss-new', params: { cid: props.scopeId } })

const heading = computed(() => {
  const base = props.title || (props.scope === 'problem' ? '题目讨论' : '比赛讨论')
  if (mode.value.name === 'topic') return `${base} · 话题`
  return base
})

function fetcher(page: number) {
  if (props.scope === 'problem') return discussApi.listProblem(props.scopeId, page)
  return discussApi.listContest(props.scopeId, page)
}

function openTopic(t: DiscussTopic) {
  mode.value = { name: 'topic', tid: t.id }
}

function backToList() {
  mode.value = { name: 'list' }
  refreshToken.value++ // 回列表顺带刷新（回复/采纳后的计数同步）
}
</script>

<template>
  <el-dialog v-model="visible" :title="heading" width="min(780px, 94vw)" top="4vh" destroy-on-close>
    <template v-if="mode.name === 'topic'" #header>
      <PageCrumbs :items="[{ label: title || '讨论列表', select: backToList }, { label: '话题详情' }]" />
    </template>
    <DiscussTopicList
      v-if="mode.name === 'list'"
      :scope="scope"
      :fetcher="fetcher"
      :refresh-token="refreshToken"
      @open="openTopic"
    />
    <DiscussTopicDetail
      v-else
      :key="mode.tid"
      :tid="mode.tid"
      embedded
      @changed="refreshToken++"
    />
    <template #footer>
      <el-button v-if="mode.name === 'list' && canPost" :tag="RouterLink" :to="postLink" type="primary">发起讨论</el-button>
      <el-button @click="visible = false">关闭</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import PageCrumbs from '@/components/PageCrumbs.vue'
import DiscussTopicDetail from '@/components/discuss/DiscussTopicDetail.vue'
import { discussCrumbs } from '@/utils/crumbs'
import type { DiscussTopic } from '@/types'

const route = useRoute()
const router = useRouter()
const tid = computed(() => Number(route.params.tid))

// 复用主楼已读取的所属区域，避免导航单独再拉一次话题详情。
function topicCrumbs(topic: DiscussTopic | null) {
  const scope = topic?.scope ?? 'global'
  const crumbs = discussCrumbs(scope, topic?.scope_id ?? 0, topic?.source?.title)
  const label = scope === 'problem' ? '题目讨论' : scope === 'contest' ? '比赛讨论' : '话题详情'
  return [...crumbs, { label }]
}

const valid = computed(() => Number.isInteger(tid.value) && tid.value > 0)
watch(valid, ok => {
  if (!ok) router.replace('/discuss')
}, { immediate: true })
</script>

<template>
  <DiscussTopicDetail v-if="valid" :key="tid" :tid="tid">
    <template #heading="{ topic }">
      <PageCrumbs :items="topicCrumbs(topic)" />
    </template>
  </DiscussTopicDetail>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { ChevronDown, MessageSquare } from 'lucide-vue-next'
import { discussApi, userApi } from '@/api'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import TierBadge from '@/components/TierBadge.vue'
import RoundScheduleBadge from '@/components/study/RoundScheduleBadge.vue'
import StudyRailLink from '@/components/study/StudyRailLink.vue'
import { useMediaQuery } from '@/composables/useWindowListener'
import type { DiscussTopic, UserPage } from '@/types'
import DiscussAuthor from './DiscussAuthor.vue'
import DiscussOutline from './DiscussOutline.vue'
import type { TopicHeading } from './discussMeta'

const DiscussDialog = defineAsyncComponent(() => import('./DiscussDialog.vue'))
const props = defineProps<{ topic: DiscussTopic | null; embedded?: boolean; headings: TopicHeading[] }>()
const narrow = useMediaQuery('(max-width: 992px)')
const mobileOutline = ref<HTMLDetailsElement>()
const showList = ref(false)
const hasOutline = computed(() => props.headings.length >= 3 && !props.topic?.deleted)
const railEnd = ref<HTMLElement>()
const pinOutline = ref(false)
const related = ref<DiscussTopic[]>([])
const rank = ref<UserPage['rank']>()
const author = computed(() => !props.embedded && props.topic?.username ? props.topic.uid : undefined)
const hasRail = computed(() => props.topic && (props.topic.scope !== 'global' || author.value ||
  related.value.length || (!narrow.value && hasOutline.value)))

watch(author, async (id, _, cleanup) => {
  rank.value = undefined
  if (!id) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    const data = await userApi.rank(id, controller.signal)
    if (!controller.signal.aborted) rank.value = data.rank ?? undefined
  } catch { /* 排名不可用时仍保留作者入口 */ }
}, { immediate: true })

// 复用各讨论区按访问者过滤的列表。多取一项以排除当前帖子，切换回复页不重复取。
watch(() => props.embedded ? undefined : props.topic?.kind, async (kind, _, cleanup) => {
  const t = props.topic
  related.value = []
  if (!kind || !t) return
  const controller = new AbortController()
  const { signal } = controller
  cleanup(() => controller.abort())
  try {
    const response = await (t.scope === 'global'
      ? discussApi.listGlobal({ category: kind, page_size: 6 }, signal)
      : t.scope === 'problem' ? discussApi.listProblem(t.scope_id, 1, 6, signal)
        : discussApi.listContest(t.scope_id, 1, 6, signal))
    if (!signal.aborted) {
      related.value = response.list.filter(x => x.id !== t.id && !x.deleted && !x.folded).slice(0, 5)
    }
  } catch { /* 列表失败不影响主楼阅读 */ }
}, { immediate: true })

function closeOutline() {
  if (mobileOutline.value) mobileOutline.value.open = false
}
</script>

<template>
  <template v-if="embedded">
    <div v-if="$slots.management" class="embedded-actions"><slot name="management" /></div>
    <slot />
  </template>
  <PageShell v-else class="topic-page" aside-id="study-tools" :hide-aside="!hasRail && !$slots.management">
    <template #standalone>
      <div class="navigation">
        <slot name="heading" />
        <StudyRailLink v-if="hasRail || $slots.management" :label="$slots.management ? '话题管理' : '相关信息'" />
      </div>
      <details v-if="narrow && hasOutline" ref="mobileOutline" class="card mobile-outline">
        <summary>讨论目录<ChevronDown :size="16" aria-hidden="true" /></summary>
        <DiscussOutline :entries="headings" @select="closeOutline" />
      </details>
    </template>

    <slot />

    <template v-if="topic" #aside>
      <RailCard v-if="$slots.management" title="话题管理" class="aside-card">
        <slot name="management" />
      </RailCard>

      <RailCard v-if="topic.scope !== 'global'" :title="topic.scope === 'problem' ? '相关题目' : '相关比赛'" class="aside-card">
        <div class="subject">
          <template v-if="topic.scope === 'problem'">
            <TierBadge v-if="topic.source && 'difficulty' in topic.source && topic.source.difficulty" :tier="topic.source.difficulty" />
            <RouterLink :to="`/problems/${topic.scope_id}`" class="clink">
              <span class="mono">P{{ topic.scope_id }}</span> {{ topic.source?.title }}
            </RouterLink>
          </template>
          <template v-else>
            <RoundScheduleBadge v-if="topic.source && 'status' in topic.source" :round="topic.source" />
            <RouterLink :to="`/contests/${topic.scope_id}`" class="clink">
              {{ topic.source?.title || `C${topic.scope_id}` }}
            </RouterLink>
          </template>
        </div>
        <div class="source-links">
          <RouterLink class="tlink" :to="topic.scope === 'problem' ? `/problems/${topic.scope_id}` : `/contests/${topic.scope_id}`">
            {{ topic.scope === 'problem' ? '查看题目' : '查看比赛' }}
          </RouterLink>
          <button class="tlink" type="button" @click="showList = true">查看其他讨论</button>
        </div>
      </RailCard>

      <RailCard v-if="author" title="关于作者" class="aside-card">
        <template #actions><RouterLink :to="`/users/${author}`" class="tlink">个人主页</RouterLink></template>
        <DiscussAuthor :author="topic" class="profile" />
        <div v-if="rank" class="author-stats">
          <div>解题数<b class="mono">{{ rank.solved }}</b></div>
          <div>全站排名<b class="mono">{{ rank.solved ? `#${rank.rank}` : '—' }}</b></div>
        </div>
      </RailCard>

      <RailCard v-if="!narrow && hasOutline" title="讨论目录" class="aside-card directory" :class="{ pinned: pinOutline }">
        <DiscussOutline v-model:pinned="pinOutline" :entries="headings" :rail-end="railEnd" />
      </RailCard>

      <RailCard v-if="related.length" title="相关讨论" class="aside-card">
        <template #actions>
          <RouterLink v-if="topic.scope === 'global'" class="tlink" :to="{ path: '/discuss', query: { category: topic.kind } }">查看全部</RouterLink>
          <button v-else class="tlink" type="button" @click="showList = true">查看全部</button>
        </template>
        <RouterLink v-for="other in related" :key="other.id" class="related" :to="`/discuss/${other.id}`">
          <span>{{ other.title }}</span>
          <small :aria-label="`${other.reply_count} 条回复`"><MessageSquare :size="13" aria-hidden="true" />{{ other.reply_count }}</small>
        </RouterLink>
      </RailCard>
      <div v-if="!narrow && hasOutline" ref="railEnd" class="rail-end" aria-hidden="true" />
    </template>
  </PageShell>
  <DiscussDialog
    v-if="showList && topic && topic.scope !== 'global'" v-model="showList"
    :scope="topic.scope" :scope-id="topic.scope_id" :title="topic.source?.title"
  />
</template>

<style scoped>
.navigation, .subject, .source-links, .related, .related small, summary {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
}
.navigation, .related, summary { justify-content: space-between; }
.navigation { min-height: 24px; }
.embedded-actions {
  display: flex;
  justify-content: flex-end;
  margin-bottom: var(--soj-sp-16);
}
.subject { font-weight: var(--soj-fw-emphasis); overflow-wrap: anywhere; }
.source-links { flex-wrap: wrap; gap: var(--soj-sp-16); margin-top: var(--soj-sp-14); }
.topic-page :deep(.side-col) { align-self: stretch; }
.directory.pinned { position: sticky; top: var(--soj-sticky-top); }
.rail-end { height: 1px; }
.mobile-outline { margin-top: var(--soj-sp-10); padding: 0 var(--soj-sp-16); }
.mobile-outline[open] { padding-bottom: var(--soj-sp-12); }
summary {
  color: var(--soj-heading);
  font-weight: var(--soj-fw-bold);
  padding-block: var(--soj-sp-12);
  cursor: pointer;
}
summary::-webkit-details-marker { display: none; }
details[open] summary svg { transform: rotate(180deg); }
.profile { --portrait: 44px; }
.author-stats {
  display: grid;
  grid-template-columns: 1fr 1fr;
  margin-top: var(--soj-sp-16);
  background: var(--soj-surface-2);
  border-radius: var(--el-border-radius-base);
  padding: var(--soj-sp-12) 0;
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-13);
  text-align: center;
}
.author-stats div + div { border-left: 1px solid var(--soj-line-2); }
.author-stats b {
  display: block;
  margin-top: var(--soj-sp-4);
  font-size: var(--soj-fs-18);
  color: var(--soj-heading);
}
.related {
  padding-block: var(--soj-sp-10);
  font-size: var(--soj-fs-14);
  color: var(--soj-ink);
  text-decoration: none;
  overflow-wrap: anywhere;
}
.related + .related { border-top: 1px dashed var(--soj-line); }
.related:first-child { padding-top: 0; }
.related:last-child { padding-bottom: 0; }
.related small { flex: none; gap: var(--soj-sp-4); font-size: var(--soj-fs-12); color: var(--soj-ink-3); }
.related:hover, .related:focus-visible { color: var(--soj-blue); }
</style>

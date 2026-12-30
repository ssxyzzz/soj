<script setup lang="ts">
// 三区共用独立编辑页。发帖范围取自路由，编辑时以原帖为准。
import { computed, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'

import { discussApi, jadeApi, type DiscussTopicBody } from '@/api'
import PageCrumbs from '@/components/PageCrumbs.vue'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import MdEditor from '@/components/MdEditor.vue'
import StudyRailLink from '@/components/study/StudyRailLink.vue'
import DiscussAuthor from '@/components/discuss/DiscussAuthor.vue'
import DiscussProse from '@/components/discuss/DiscussProse.vue'
import { DiscussKindSets, discussKindLabel, topicActions } from '@/components/discuss/discussMeta'
import { useDirtyFlag } from '@/composables/useDirtyFlag'
import { useListener } from '@/composables/useWindowListener'
import { useUserStore } from '@/stores/user'
import type { DiscussScope, DiscussTopic } from '@/types'
import { discussCrumbs } from '@/utils/crumbs'

const props = defineProps<{ tid?: string; pid?: string; cid?: string }>()
const route = useRoute()
const router = useRouter()
const user = useUserStore()
const topic = ref<DiscussTopic>()
const loading = ref(true)
const error = ref('')
const busy = ref('')
const sourceTitle = ref('')
const privateQuestion = ref(false)
const balance = ref(0)
const scope = computed<DiscussScope>(() => topic.value?.scope ?? (props.pid ? 'problem' : props.cid ? 'contest' : 'global'))
const scopeId = computed(() => topic.value?.scope_id ?? Number(props.pid ?? props.cid ?? 0))
const canPost = computed(() => user.can('discussion.create'))
const access = computed(() => topic.value && topicActions(topic.value, user.uid, canPost.value))
const writable = computed(() => props.tid ? access.value?.edit : canPost.value)
const canBounty = computed(() => !props.tid && scope.value !== 'contest' && balance.value >= 5)
const kinds = computed(() => DiscussKindSets[scope.value])
const initialKind = computed(() => scope.value === 'global' && !props.tid
  ? kinds.value.find(k => k.value === route.query.category)?.value : undefined)
const heading = computed(() => props.tid ? '编辑话题' : '发起讨论')
const back = computed(() => {
  if (props.tid) return `/discuss/${props.tid}`
  if (props.pid) return `/problems/${props.pid}`
  if (props.cid) return `/contests/${props.cid}`
  return initialKind.value ? `/discuss?category=${initialKind.value}` : '/discuss'
})
const crumbs = computed(() => {
  const path = discussCrumbs(scope.value, scopeId.value, topic.value?.source?.title || sourceTitle.value)
  if (topic.value) path.push({ label: topic.value.title, to: back.value })
  if (initialKind.value) path[0].to = back.value
  return [...path, { label: heading.value }]
})

const draft = reactive({ title: '', kind: '', content: '', related: '', bounty: 0 })
const baseline = ref(JSON.stringify(draft))
const { dirty, recheck } = useDirtyFlag(() => draft, () => baseline.value)
function snapshot() {
  baseline.value = JSON.stringify(draft)
  recheck()
}

watch([() => props.tid, () => props.pid, () => props.cid], async ([tid, pid, cid], _, cleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  cleanup(() => controller.abort())
  loading.value = true
  topic.value = undefined
  error.value = ''
  sourceTitle.value = ''
  privateQuestion.value = false
  balance.value = 0
  Object.assign(draft, { title: '', kind: '', content: '', related: '', bounty: 0 })
  snapshot()
  try {
    const id = Number(tid ?? pid ?? cid)
    if ((tid || pid || cid) && (!Number.isSafeInteger(id) || id <= 0)) {
      error.value = '讨论地址无效'
      return
    }
    if (tid) {
      const { topic: original } = await discussApi.detail(id, 1, signal)
      if (signal.aborted) return
      if (original.deleted || !topicActions(original, user.uid, canPost.value).allowed) {
        error.value = original.deleted ? '该话题已删除' : '没有编辑或管理此话题的权限'
        return
      }
      topic.value = original
      Object.assign(draft, {
        title: original.title, kind: original.kind, content: original.content ?? '',
        related: original.related_pids?.join(', ') ?? '',
      })
    } else {
      if (!canPost.value) {
        error.value = '当前账号没有发帖权限'
        return
      }
      // 从直达链接打开也要核对讨论区开关、题目可见性和比赛私密规则。
      const info = await (pid ? discussApi.listProblem(id, 1, 1, signal)
        : cid ? discussApi.listContest(id, 1, 1, signal)
          : discussApi.listGlobal({ page_size: 1 }, signal))
      if (signal.aborted) return
      if (info.enabled === false || info.locked) {
        error.value = info.disabled_reason || '当前讨论区暂不可发帖'
        return
      }
      sourceTitle.value = info.title ?? ''
      privateQuestion.value = !!cid && !!info.running && !info.is_organizer
      draft.kind = initialKind.value ?? ''
      if (!cid) {
        jadeApi.mine().then(data => {
          if (!signal.aborted) balance.value = data.balance
        }).catch(() => { /* 余额不可用时仍可正常发帖 */ })
      }
    }
    snapshot()
  } catch {
    if (!signal.aborted) error.value = '无法打开编辑页，请检查讨论范围或访问权限。'
  } finally {
    if (!signal.aborted) loading.value = false
  }
}, { immediate: true })

async function confirmLeave() {
  if (busy.value) return false
  recheck()
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('离开后，未保存的标题和内容将丢失。', '有未保存的修改', {
      type: 'warning', confirmButtonType: 'danger', confirmButtonText: '放弃并离开', cancelButtonText: '留在本页',
    })
    return true
  } catch {
    return false
  }
}
onBeforeRouteLeave(confirmLeave)
onBeforeRouteUpdate((to, from) => to.path === from.path || confirmLeave())
useListener<BeforeUnloadEvent>(window, 'beforeunload', event => {
  recheck()
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = true
})

async function submit() {
  if (busy.value || loading.value || error.value || !writable.value) return
  if (!draft.title.trim()) return ElMessage.warning('请填写标题')
  if (!draft.kind) return ElMessage.warning('请选择帖子类型')
  if (!draft.content.trim()) return ElMessage.warning('请填写内容')
  const body: DiscussTopicBody = { title: draft.title.trim(), kind: draft.kind, content: draft.content }
  if (scope.value === 'global') {
    const ids = draft.related.split(/[,，\s]+/).filter(Boolean).map(Number)
    if (ids.some(id => !Number.isSafeInteger(id) || id <= 0)) return ElMessage.warning('相关题号应为正整数')
    body.related_pids = [...new Set(ids)]
    if (body.related_pids.length > 10) return ElMessage.warning('最多关联 10 道题目')
  }
  if (canBounty.value && draft.bounty > 0) body.bounty = draft.bounty

  busy.value = 'save'
  let id = topic.value?.id
  try {
    if (id) {
      await discussApi.update(id, body)
      ElMessage.success('话题已保存')
    } else {
      const result = await (scope.value === 'problem' ? discussApi.createProblem(scopeId.value, body)
        : scope.value === 'contest' ? discussApi.createContest(scopeId.value, body)
          : discussApi.createGlobal(body))
      id = result.id
      ElMessage.success('private' in result && result.private ? '提问已提交，仅组织者可见' : '发布成功')
    }
    snapshot()
  } catch {
    return // 请求错误由接口层提示，草稿留在原处。
  } finally {
    busy.value = ''
  }
  await router.replace(`/discuss/${id}`)
}

const flags = [
  { key: 'pinned', right: 'promote', on: '置顶', off: '取消置顶' },
  { key: 'featured', right: 'promote', on: '加精', off: '取消精华' },
  { key: 'locked', right: 'moderate', on: '锁定', off: '解锁' },
] as const
const visibleFlags = computed(() => flags.filter(flag => access.value?.[flag.right]))
type Action = typeof flags[number]['key'] | 'private' | 'delete'

async function manage(key: Action) {
  const t = topic.value
  const rights = access.value
  if (busy.value || !t || !rights) return
  if (!(key === 'delete' ? rights.remove : key === 'private' ? rights.publish : visibleFlags.value.some(f => f.key === key))) return
  busy.value = key
  let leave = false
  try {
    if (key === 'delete') {
      await ElMessageBox.confirm('删除后，主楼和未保存的修改将被移除，已有回复会保留。', '删除话题', {
        type: 'warning', confirmButtonType: 'danger', confirmButtonText: '删除', cancelButtonText: '取消',
      })
      await discussApi.remove(t.id)
      ElMessage.success('话题已删除')
      snapshot()
      leave = true
    } else {
      if (key === 'private') {
        await ElMessageBox.confirm('公开后，其他参赛者将能看到已发布的提问和回复。', '升格为公开答复', {
          confirmButtonText: '确认公开', cancelButtonText: '取消', type: 'warning',
        })
      }
      const next = !t[key]
      await discussApi.mod(t.id, { [key]: next })
      // 管理操作即时生效，只更新对应标志，保留未保存的正文。
      t[key] = next
      ElMessage.success(key === 'private' ? '已公开答复' : '话题状态已更新')
      leave = !access.value?.allowed
    }
  } catch {
    return
  } finally {
    busy.value = ''
  }
  if (leave) await router.replace(`/discuss/${t.id}`)
}
</script>

<template>
  <PageShell class="editor-page" aside-id="study-tools" :hide-aside="loading || !!error">
    <template #standalone>
      <div class="page-head">
        <PageCrumbs :items="crumbs" />
        <div class="editor-heading">
          <h1 class="page-title">{{ heading }}</h1>
          <StudyRailLink v-if="!loading && !error" :label="topic ? '话题操作' : '发布操作'" />
        </div>
      </div>
    </template>

    <div v-if="loading" v-loading="true" class="loading" />
    <el-empty v-else-if="error" :description="error" :image-size="72">
      <el-button @click="router.replace(back)">返回</el-button>
    </el-empty>
    <div v-else-if="writable" class="card form-card" :inert="busy === 'save'">
      <div v-if="topic && topic.uid !== user.uid" class="original-author">
        <DiscussAuthor :author="topic">
          <span>正在编辑他人的主帖，保存后保留原作者署名。</span>
        </DiscussAuthor>
      </div>
      <div class="title-fields">
        <div class="field">
          <label for="topic-title">标题</label>
          <el-input id="topic-title" v-model="draft.title" maxlength="80" show-word-limit placeholder="用一句话概括讨论主题" />
        </div>
        <div class="field">
          <label for="topic-kind">类型</label>
          <el-select id="topic-kind" v-model="draft.kind" placeholder="选择类型">
            <el-option v-for="item in kinds" :key="item.value" :label="item.label" :value="item.value" />
          </el-select>
        </div>
      </div>
      <div class="field">
        <div class="body-title">
          <span>正文</span>
          <span class="note">Markdown</span>
        </div>
        <MdEditor v-model="draft.content" class="study-editor" height="clamp(400px, 52vh, 640px)" variant="compact">
          <template #preview="{ html }"><DiscussProse :html="html" article /></template>
        </MdEditor>
      </div>
      <div v-if="scope === 'global'" class="field">
        <label for="topic-related">相关题号 <span class="note">选填</span></label>
        <el-input id="topic-related" v-model="draft.related" placeholder="用逗号或空格分隔，最多 10 道题" />
      </div>
      <div v-if="canBounty" class="bounty">
        <TipLabel label="悬赏" tip="发布时冻结悬赏，14 天后退回未打赏的部分。填 0 表示不悬赏。" />
        <el-input-number v-model="draft.bounty" :min="0" :max="Math.min(balance, 500)" aria-label="悬赏金额" />
        <span class="note">玉 · 余额 {{ balance }}</span>
      </div>
    </div>
    <article v-else-if="topic" class="card form-card">
      <h2>{{ topic.title }}</h2>
      <DiscussAuthor :author="topic">
        <span>{{ discussKindLabel(topic.scope, topic.kind) }}</span>
        <span>正文只读</span>
      </DiscussAuthor>
      <DiscussProse class="preview" :html="topic.content_html" />
    </article>

    <template #aside>
      <RailCard title="话题操作" class="aside-card">
        <template v-if="dirty" #actions><span class="note">有未保存的修改</span></template>
        <div class="entry-actions">
          <el-button v-if="writable" type="primary" :loading="busy === 'save'" :disabled="!!busy" @click="submit">
            {{ topic ? '保存修改' : '发布' }}
          </el-button>
          <el-button :disabled="!!busy" @click="router.replace(back)">{{ writable ? '取消' : '返回话题' }}</el-button>
        </div>
        <p v-if="privateQuestion || topic?.private" class="note">赛时提问仅提问者与组织者可见，组织者可以公开答复。</p>
        <p v-else-if="scope === 'problem'" class="note">题内讨论用于交流思路，完整 AC 代码请发布到题解区。</p>
      </RailCard>
      <RailCard v-if="topic && access && (visibleFlags.length || access.publish || access.remove)" title="话题管理" class="aside-card">
        <div class="entry-actions">
          <el-button
            v-for="flag in visibleFlags" :key="flag.key" :aria-pressed="!!topic[flag.key]"
            :loading="busy === flag.key" :disabled="!!busy" @click="manage(flag.key)"
          >
            {{ topic[flag.key] ? flag.off : flag.on }}
          </el-button>
          <el-button v-if="access.publish" :disabled="!!busy" :loading="busy === 'private'" @click="manage('private')">
            升格为公开答复
          </el-button>
          <el-button v-if="access.remove" type="danger" :disabled="!!busy" :loading="busy === 'delete'" @click="manage('delete')">
            删除话题
          </el-button>
        </div>
        <p v-if="writable && (visibleFlags.length || access.publish)" class="note">管理操作立即生效，不会保存正文修改。</p>
      </RailCard>
    </template>
  </PageShell>
</template>

<style scoped>
.editor-page .page-head { margin-bottom: 0; }
.editor-heading { display: flex; align-items: center; justify-content: space-between; gap: var(--soj-sp-8); }
.loading { min-height: 240px; }
.form-card {
  container: topic-editor / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--soj-sp-20);
  padding: var(--soj-sp-24);
}
.title-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 180px;
  gap: var(--soj-sp-16);
}
.original-author {
  padding-bottom: var(--soj-sp-16);
  border-bottom: 1px solid var(--soj-line);
}
.field { min-width: 0; display: grid; gap: var(--soj-sp-8); grid-template-columns: minmax(0, 1fr); }
.field label, .body-title, .bounty {
  color: var(--soj-heading);
  font-size: var(--soj-fs-14);
  font-weight: var(--soj-fw-emphasis);
}
.body-title, .bounty { display: flex; align-items: center; flex-wrap: wrap; gap: var(--soj-sp-10); }
.body-title { justify-content: space-between; }
.note { color: var(--soj-ink-3); font-size: var(--soj-fs-13); font-weight: var(--soj-fw-regular); }
p.note { margin: var(--soj-sp-12) 0 0; line-height: 1.65; }
.form-card h2 {
  margin: 0;
  color: var(--soj-heading);
  font-size: var(--soj-fs-22);
  overflow-wrap: anywhere;
}
.preview { border-top: 1px solid var(--soj-line); padding-top: var(--soj-sp-20); }
@container topic-editor (max-width: 540px) {
  .title-fields { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 600px) {
  .form-card { padding: var(--soj-sp-16); gap: var(--soj-sp-16); }
}
</style>

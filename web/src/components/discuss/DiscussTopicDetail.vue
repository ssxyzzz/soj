<script setup lang="ts">
// 独立详情和题目、比赛内的弹窗共用主楼、楼中楼和操作权限。
import { computed, nextTick, onMounted, ref, shallowRef } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { RouterLink } from 'vue-router'

import MdEditor from '@/components/MdEditor.vue'
import ListPager from '@/components/ListPager.vue'
import { discussApi } from '@/api'
import { useUserStore } from '@/stores/user'
import type { DiscussReply, DiscussTopic } from '@/types'
import { discussKind, discussKindLabel, topicActions, type TopicHeading } from './discussMeta'
import DiscussAuthor from './DiscussAuthor.vue'
import DiscussFrame from './DiscussFrame.vue'
import DiscussReplyItem from './DiscussReplyItem.vue'
import DiscussProse from './DiscussProse.vue'

const props = defineProps<{
  tid: number
  /** 弹窗内嵌时由容器处理列表导航 */
  embedded?: boolean
}>()

const emit = defineEmits<{ (e: 'changed'): void }>()

const userStore = useUserStore()
const loading = ref(false)
const topic = ref<DiscussTopic | null>(null)
const replies = ref<DiscussReply[]>([])
const headings = shallowRef<TopicHeading[]>([])
const editor = ref<HTMLElement>()
const replyList = ref<HTMLElement>()

// 主楼分页（v0.26）：顶层回复按页加载（楼中楼随本页主楼带出），replies 仍是扁平列表
const REPLY_PAGE_SIZE = 20
const replyPage = ref(1)
const replyTotal = ref(0)

// 回复框：replyTarget = 0 回主楼，否则楼中楼（回复某条顶层回复）
const replyTarget = ref(0)
const replyContent = ref('')
const replySubmitting = ref(false)

// 同一页只分组一次，保留服务端楼层顺序。
const topLevel = computed(() => replies.value.filter((r) => !r.reply_to))
const nested = computed(() => {
  const groups = new Map<number, DiscussReply[]>()
  for (const r of replies.value) {
    if (!r.reply_to) continue
    const group = groups.get(r.reply_to)
    if (group) group.push(r)
    else groups.set(r.reply_to, [r])
  }
  return groups
})
const replyTo = computed(() => topLevel.value.find(r => r.id === replyTarget.value))
const canReply = computed(() => userStore.can('discussion.create') && !!topic.value &&
  !topic.value.deleted && !topic.value.locked && !topic.value.reply_blocked)
const showManagement = computed(() => topic.value &&
  topicActions(topic.value, userStore.uid, userStore.can('discussion.create')).allowed)

async function load() {
  loading.value = true
  try {
    const r = await discussApi.detail(props.tid, replyPage.value)
    if (r.topic.deleted || r.topic.content_html !== topic.value?.content_html) headings.value = []
    topic.value = r.topic
    replies.value = r.replies
    replyTotal.value = r.reply_total ?? r.replies.length
  } catch {
    topic.value = null
    headings.value = []
  } finally {
    loading.value = false
  }
}

// 点赞 in-flight 守卫（v0.37）：主楼用 -1、回复用楼层 id；慢网连点 = 连发多个
// 赞/取消请求，最终状态随机的根源
const likeBusy = new Set<number>()
async function toggleLikeTopic() {
  if (!topic.value || likeBusy.has(-1)) return
  likeBusy.add(-1)
  try {
    const r = await discussApi.likeTopic(topic.value.id)
    topic.value.liked = r.liked
    topic.value.like_count = r.like_count
  } finally {
    likeBusy.delete(-1)
  }
}

async function toggleLikeReply(rep: DiscussReply) {
  if (likeBusy.has(rep.id)) return
  likeBusy.add(rep.id)
  try {
    const r = await discussApi.likeReply(rep.tid, rep.id)
    rep.liked = r.liked
    rep.like_count = r.like_count
  } finally {
    likeBusy.delete(rep.id)
  }
}

async function changePage(page: number) {
  replyPage.value = page
  await load()
  await nextTick()
  replyList.value?.scrollIntoView({ block: 'start' })
}

async function startReply(rid = 0) {
  if (!userStore.token) {
    ElMessage.warning('请先登录')
    return
  }
  if (!canReply.value) return
  replyTarget.value = rid
  await nextTick()
  editor.value?.scrollIntoView({ block: 'center' })
  editor.value?.querySelector<HTMLElement>('.cm-content, textarea')?.focus({ preventScroll: true })
}

async function submitReply() {
  if (!topic.value || !canReply.value || replySubmitting.value || !replyContent.value.trim()) return
  replySubmitting.value = true
  try {
    const { id } = await discussApi.reply(topic.value.id, replyContent.value, replyTarget.value)
    ElMessage.success('回复成功')
    replyContent.value = ''
    // 新主楼排在楼层末尾：跳到最后一页看自己的楼层；楼中楼留在本页
    const isNewTop = replyTarget.value === 0
    replyTarget.value = 0
    if (isNewTop) {
      replyPage.value = Math.max(1, Math.ceil((replyTotal.value + 1) / REPLY_PAGE_SIZE))
    }
    await load()
    await nextTick()
    replyList.value?.querySelector(`[data-reply="${id}"]`)?.scrollIntoView({ block: 'center' })
    emit('changed')
  } catch {
    // 拦截器已提示
  } finally {
    replySubmitting.value = false
  }
}

async function accept(rep: DiscussReply) {
  if (!topic.value) return
  try {
    await ElMessageBox.confirm('采纳该回复为本帖答案？', '采纳', {
      confirmButtonText: '采纳',
      cancelButtonText: '取消',
      type: 'info',
    })
  } catch {
    return
  }
  await discussApi.accept(topic.value.id, rep.id)
  ElMessage.success('已采纳')
  await load()
  emit('changed')
}

// 悬赏打赏（v0.33-②）：发帖人专属；输入金额从托管池划给回复作者
const canTip = computed(() => !!topic.value?.bounty_remaining && topic.value.uid === userStore.uid)
// 打赏 in-flight 守卫（v0.37）：扣玉操作，慢网双击 = 双扣；后端余额条件扣减只是防
// 透支，拦不住「两次都成功」的合法双扣
let tipping = false
async function tipReply(rep: DiscussReply) {
  if (!topic.value || tipping) return
  const remain = topic.value.bounty_remaining ?? 0
  tipping = true
  try {
    const { value } = await ElMessageBox.prompt(
      `打赏多少玉给这条回复？（悬赏剩余 ${remain} 玉，可分多次打光）`,
      '悬赏打赏',
      {
        confirmButtonText: '打赏',
        cancelButtonText: '取消',
        inputPattern: /^[1-9]\d*$/,
        inputErrorMessage: '需为正整数',
        inputValue: String(Math.min(remain, 5)),
      },
    )
    const amount = Number(value)
    if (amount > remain) {
      ElMessage.warning(`最多打赏 ${remain} 玉`)
      return
    }
    const r = await discussApi.tip(topic.value.id, rep.id, amount)
    ElMessage.success(`已打赏 ${r.tipped} 玉`)
    await load()
    emit('changed')
  } catch {
    /* 取消或拦截器已提示 */
  } finally {
    tipping = false
  }
}

async function removeReply(rep: DiscussReply) {
  try {
    await ElMessageBox.confirm('确定删除这条回复？', '删除回复', {
      type: 'warning',
      confirmButtonText: '删除',
      confirmButtonType: 'danger',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  await discussApi.deleteReply(rep.tid, rep.id)
  ElMessage.success('已删除')
  await load()
  emit('changed')
}

async function report(targetType: 'topic' | 'reply', targetId: number) {
  try {
    const { value } = await ElMessageBox.prompt('请填写举报理由（将进入管理队列）', '举报', {
      confirmButtonText: '提交',
      cancelButtonText: '取消',
      inputPlaceholder: '如：灌水 / 广告 / 泄露答案…',
    })
    if (!value || !value.trim()) return
    const r = await discussApi.report(topic.value!.id, targetType, targetId, value.trim())
    ElMessage.success(r.folded ? '已提交举报，该内容已被自动折叠' : '举报已提交，感谢反馈')
  } catch {
    /* 取消 */
  }
}

onMounted(load)
</script>

<template>
  <DiscussFrame :topic="topic" :headings="headings" :embedded="embedded">
    <template #heading><slot name="heading" :topic="topic" /></template>
    <template v-if="topic && showManagement" #management>
      <el-button :tag="RouterLink" :to="{ name: 'discuss-edit', params: { tid: topic.id } }" type="primary" class="rail-action">编辑</el-button>
    </template>

    <div v-loading="loading" class="discussion" :class="{ embedded }">
      <template v-if="topic">
        <article class="topic" :class="{ card: !embedded }">
          <div class="tags">
            <el-tag :type="discussKind(topic.scope, topic.kind).tag" size="small" effect="plain" round>
              {{ discussKindLabel(topic.scope, topic.kind) }}
            </el-tag>
            <el-tag v-if="topic.pinned" type="danger" size="small" round>置顶</el-tag>
            <el-tag v-if="topic.featured" type="warning" size="small" round>精华</el-tag>
            <el-tag v-if="topic.private" type="info" size="small" round>仅组织者可见</el-tag>
            <el-tag v-if="topic.locked" type="info" size="small" round>已锁定</el-tag>
            <el-tag v-if="topic.official" type="success" size="small" round>已官方解答</el-tag>
            <el-tag v-if="topic.accepted_reply_id" type="success" size="small" round>已解决</el-tag>
            <el-tag v-if="topic.bounty" type="warning" size="small" round>
              ◈ 悬赏 {{ topic.bounty }} 玉
              <template v-if="topic.bounty_remaining">（剩 {{ topic.bounty_remaining }}）</template>
              <template v-else-if="topic.bounty_paid">（已打光）</template>
            </el-tag>
          </div>
          <component :is="embedded ? 'h2' : 'h1'" class="topic-title">{{ topic.deleted ? '该帖已删除' : topic.title }}</component>
          <DiscussAuthor :author="topic">
            <time :datetime="topic.created_at">{{ topic.created_at.slice(0, 16).replace('T', ' ') }}</time>
            <span v-if="topic.edited">已编辑</span>
          </DiscussAuthor>
          <p v-if="topic.deleted" class="dim">内容已删除，以下回复保留。</p>
          <template v-else>
            <DiscussProse class="content" :html="topic.content_html" :article="!embedded" @outline="headings = $event" />
            <div class="actions button-row">
              <el-button
                size="small" round :type="topic.liked ? 'primary' : 'default'"
                :aria-pressed="!!topic.liked" @click="toggleLikeTopic"
              >
                👍 {{ topic.like_count }}
              </el-button>
              <el-button v-if="canReply" size="small" round @click="startReply()">回复</el-button>
              <el-button v-if="topic.uid !== userStore.uid" size="small" text @click="report('topic', topic.id)">举报</el-button>
            </div>
          </template>
        </article>

        <section ref="replyList" class="replies" :class="{ card: !embedded }">
          <div class="section-heading">
            <h2>全部回复 <span class="count mono">{{ topic.reply_count }}</span></h2>
            <span v-if="topic.locked || topic.reply_blocked" class="hint">{{ topic.locked ? '话题已锁定' : topic.reply_blocked }}</span>
          </div>
          <p v-if="!topLevel.length" class="empty">{{ canReply ? '暂无回复，来发表第一条回复吧。' : '暂无回复。' }}</p>
          <DiscussReplyItem
            v-for="r in topLevel" :key="r.id" :reply="r" :topic="topic" :can-reply="canReply" :can-tip="canTip"
            @like="toggleLikeReply(r)" @respond="startReply(r.id)" @accept="accept(r)" @tip="tipReply(r)"
            @remove="removeReply(r)" @report="report('reply', r.id)"
          >
            <template v-if="nested.has(r.id)" #default>
              <DiscussReplyItem
                v-for="child in nested.get(r.id)" :key="child.id" :reply="child" :topic="topic"
                :can-reply="false" :can-tip="false"
                @like="toggleLikeReply(child)" @remove="removeReply(child)" @report="report('reply', child.id)"
              />
            </template>
          </DiscussReplyItem>
          <ListPager
            v-if="replyTotal > REPLY_PAGE_SIZE" :current-page="replyPage" :page-size="REPLY_PAGE_SIZE"
            :total="replyTotal" class="reply-pages" @current-change="changePage"
          />
        </section>

        <section v-if="canReply" ref="editor" class="composer" :class="{ card: !embedded }">
          <div class="section-heading">
            <h2>{{ replyTarget ? '回复 ' + (replyTo?.nickname || '#' + replyTarget) : '发表回复' }}</h2>
            <el-button v-if="replyTarget" link type="primary" size="small" @click="replyTarget = 0">改为回复主楼</el-button>
          </div>
          <MdEditor v-model="replyContent" height="180px" variant="compact" />
          <div class="submit-row">
            <el-button type="primary" :loading="replySubmitting" :disabled="!replyContent.trim()" @click="submitReply">回复</el-button>
          </div>
        </section>
      </template>
      <el-empty v-else-if="!loading" description="暂时无法查看此话题" :image-size="64">
        <el-button @click="load">重试</el-button>
      </el-empty>
    </div>
  </DiscussFrame>
</template>

<style scoped>
.discussion {
  container: discussion / inline-size;
  min-height: 160px;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--soj-sp-16);
}
.discussion > .card {
  min-width: 0;
  padding: var(--soj-sp-24) var(--soj-sp-32);
}
.topic-title {
  margin: var(--soj-sp-12) 0;
  font-weight: var(--soj-fw-heavy);
  font-size: var(--soj-fs-28);
  line-height: 1.4;
  color: var(--soj-heading);
  overflow-wrap: anywhere;
}
.tags, .actions, .section-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--soj-sp-8);
}
.content {
  border-block: 1px solid var(--soj-line);
  margin-top: var(--soj-sp-20);
  padding-block: var(--soj-sp-24);
}
.actions { margin-top: var(--soj-sp-16); }
.replies { scroll-margin-top: var(--soj-sticky-top); }
.section-heading { justify-content: space-between; }
.section-heading h2 {
  margin: 0;
  font-size: var(--soj-fs-18);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
  overflow-wrap: anywhere;
}
.count, .hint, .empty { color: var(--soj-ink-3); font-size: var(--soj-fs-14); }
.count { margin-left: var(--soj-sp-4); font-weight: var(--soj-fw-medium); }
.empty { margin: var(--soj-sp-12) 0 0; }
.reply-pages, .submit-row {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--soj-sp-16);
}
.composer .section-heading { margin-bottom: var(--soj-sp-16); }
.embedded .topic-title { font-size: var(--soj-fs-20); }
.embedded .replies, .embedded .composer {
  border-top: 1px solid var(--soj-line);
  padding-top: var(--soj-sp-16);
}
@container discussion (max-width: 640px) {
  .discussion > .card { padding: var(--soj-sp-16); }
  .topic-title { font-size: var(--soj-fs-22); }
  .topic { --portrait: 32px; }
  .content { margin-top: var(--soj-sp-16); padding-block: var(--soj-sp-16); }
}
</style>

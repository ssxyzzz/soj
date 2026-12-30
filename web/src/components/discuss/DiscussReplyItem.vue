<script setup lang="ts">
import { useUserStore } from '@/stores/user'
import type { DiscussReply, DiscussTopic } from '@/types'
import { fmtRel } from '@/utils/format'
import DiscussAuthor from './DiscussAuthor.vue'
import DiscussProse from './DiscussProse.vue'

defineProps<{ reply: DiscussReply; topic: DiscussTopic; canReply: boolean; canTip: boolean }>()
defineEmits<{ like: []; respond: []; accept: []; tip: []; remove: []; report: [] }>()
const user = useUserStore()
</script>

<template>
  <article :data-reply="reply.id" class="reply" :class="{ child: reply.reply_to }">
    <DiscussAuthor :author="reply">
      <el-tag v-if="reply.accepted" type="success" size="small" round>已采纳</el-tag>
      <time :datetime="reply.created_at">{{ fmtRel(reply.created_at) }}</time>
      <span v-if="reply.edited">已编辑</span>
    </DiscussAuthor>
    <div class="message">
      <p v-if="reply.deleted" class="dim">该回复已删除</p>
      <template v-else>
        <DiscussProse :html="reply.content_html" />
        <div class="actions button-row">
          <el-button text size="small" :aria-pressed="!!reply.liked" :type="reply.liked ? 'primary' : ''" @click="$emit('like')">
            👍 {{ reply.like_count }}
          </el-button>
          <el-button v-if="!reply.reply_to && canReply" text size="small" @click="$emit('respond')">回复</el-button>
          <el-button
            v-if="!reply.reply_to && topic.can_accept && topic.accepted_reply_id !== reply.id"
            text size="small" type="success" @click="$emit('accept')"
          >
采纳
</el-button>
          <el-button v-if="!reply.reply_to && canTip && reply.uid !== user.uid" text size="small" type="warning" @click="$emit('tip')">
            ◈ 打赏
          </el-button>
          <el-button v-if="reply.uid !== user.uid" text size="small" @click="$emit('report')">举报</el-button>
          <el-button v-if="reply.uid === user.uid || topic.can_manage" text size="small" type="danger" @click="$emit('remove')">删除</el-button>
        </div>
      </template>
      <div v-if="$slots.default" class="nested"><slot /></div>
    </div>
  </article>
</template>

<style scoped>
.reply { --portrait: 32px; padding-block: var(--soj-sp-16); min-width: 0; }
.reply + .reply { border-top: 1px solid var(--soj-line); }
.reply time { margin-left: auto; }
.message { margin: var(--soj-sp-8) 0 0 calc(var(--portrait) + var(--soj-sp-10)); }
.actions { margin-top: var(--soj-sp-8); display: flex; flex-wrap: wrap; gap: var(--soj-sp-4); }
.nested {
  background: var(--soj-surface-2);
  margin-top: var(--soj-sp-12);
  padding-inline: var(--soj-sp-16);
  border-radius: var(--el-border-radius-base);
}
.child { --portrait: 26px; padding-block: var(--soj-sp-12); }
@container discussion (max-width: 520px) {
  .message { margin-left: 0; }
  .nested { padding-inline: var(--soj-sp-10); }
  .reply time { margin-left: 0; }
}
</style>

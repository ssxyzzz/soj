<script setup lang="ts">
import { computed } from 'vue'
import UserAvatar from '@/components/UserAvatar.vue'
import UserNameLevel from '@/components/UserNameLevel.vue'
import type { DiscussAuthor } from '@/types'

const props = defineProps<{ author: DiscussAuthor }>()
const name = computed(() => props.author.nickname || props.author.username || `用户${props.author.uid}`)
</script>

<template>
  <div class="byline">
    <UserAvatar class="portrait" :src="author.avatar_url" :name="name" lazy />
    <div class="identity">
      <UserNameLevel :name="name" :level="author.level" :uid="author.username ? author.uid : null" />
      <slot />
    </div>
  </div>
</template>

<style scoped>
.byline, .identity {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: var(--soj-sp-10);
}
.identity {
  flex: 1;
  flex-wrap: wrap;
  gap: var(--soj-sp-4) var(--soj-sp-12);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
}
.portrait {
  width: var(--portrait, 36px);
  height: var(--portrait, 36px);
  font-size: var(--soj-fs-body);
}
</style>

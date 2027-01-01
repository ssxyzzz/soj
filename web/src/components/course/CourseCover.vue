<script setup lang="ts">
defineProps<{ seed: number }>()
</script>

<template>
  <div class="cover" :class="'tone-' + (seed % 4)" aria-hidden="true">
    <svg viewBox="0 0 116 88" fill="none" stroke-linecap="round" stroke-linejoin="round">
      <path d="M18 66 59 42l40 23-40 23z" fill="currentColor" opacity=".10" />
      <path d="M27 47v10l32 19 33-19V47" fill="var(--soj-card)" stroke="currentColor" stroke-width="2" />
      <path d="m28 52 31 18 32-18" stroke="currentColor" opacity=".4" stroke-width="1.6" />
      <path d="M27 47 59 28l33 19-33 19z" fill="var(--soj-card)" stroke="currentColor" stroke-width="2" />
      <path d="M27 34v6l32 19 33-19v-6l-33 18z" fill="currentColor" />
      <path d="M27 34 59 15l33 19-33 19z" fill="var(--soj-card)" stroke="currentColor" stroke-width="2" />
      <path d="m28 34 31-18 32 18-32 18z" fill="currentColor" opacity=".15" />
      <path d="m45 24 31 18v15l-4-1-4 5V46L37 29z" fill="var(--soj-teal)" />
      <path d="m56 25 12 7m-17-4 9 5" stroke="currentColor" stroke-width="2" />
      <path d="M92 10v10m-5-5h10M16 48v6m-3-3h6" stroke="currentColor" stroke-width="2" opacity=".75" />
    </svg>
  </div>
</template>

<style scoped>
.cover {
  --tone: var(--soj-blue);
  color: var(--tone);
  border-radius: var(--el-border-radius-base);
  overflow: hidden;
  background:
    radial-gradient(color-mix(in srgb, var(--tone) 16%, transparent) .75px, transparent 1px) 0 0 / 10px 10px,
    linear-gradient(135deg, color-mix(in srgb, var(--tone) 5%, var(--soj-card)), color-mix(in srgb, var(--tone) 14%, var(--soj-card)));
}
.tone-2 { --tone: var(--soj-d6); }
.tone-3 { --tone: var(--soj-teal-deep); }
.tone-0 { --tone: var(--soj-d4); }
svg { width: 100%; height: auto; display: block; }
</style>

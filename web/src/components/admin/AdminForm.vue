<script setup lang="ts">
import { useMediaQuery } from '@/composables/useWindowListener'

defineProps<{ labelWidth?: string }>()
const stacked = useMediaQuery('(max-width: 640px)')
</script>

<template>
  <el-form
    class="admin-form"
    :label-position="stacked ? 'top' : 'left'"
    :label-width="stacked ? undefined : labelWidth"
    @submit.prevent
  >
    <slot />
  </el-form>
</template>

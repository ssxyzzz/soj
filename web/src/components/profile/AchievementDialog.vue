<script setup lang="ts">
import { computed, ref } from 'vue'
import { CircleCheck, LockKeyhole, Sparkles } from 'lucide-vue-next'
import { authApi } from '@/api'
import { useUserStore } from '@/stores/user'
import type { Achievement, UserPage } from '@/types'
import { fmtDay } from '@/utils/format'
import AchievementMedal from './AchievementMedal.vue'
import { series, tiers } from './achievements'

const props = defineProps<{ badge: Achievement; badges: Achievement[]; profile: UserPage }>()
const emit = defineEmits<{ close: []; save: [codes: string[]] }>()
const user = useUserStore()
const visible = ref(true)
const replacing = ref(false)
const saving = ref(false)
const preview = ref(0)
const group = computed(() => series.find(g => g.codes.includes(props.badge.code)))
const codes = computed(() => props.badges.map(b => b.code))
const equipped = computed(() => codes.value.includes(props.badge.code))
const progress = computed(() => {
  const { code, unlocked_at } = props.badge
  if (unlocked_at) return undefined
  const { first_ac, game } = props.profile
  const [kind, threshold] = code.split('_')
  const value = kind === 'streak' ? game?.streak_best : kind === 'combo' ? game?.combo_best
    : kind === 'ac' ? first_ac?.length : kind === 'diff' ? first_ac?.reduce((max, p) => Math.max(max, p.difficulty), 0)
    : code === 'all_diff' && first_ac ? new Set(first_ac.map(p => p.difficulty)).size : undefined
  const goal = code === 'all_diff' ? 10 : Number(threshold)
  return value != null && value < goal ? { value, goal } : undefined
})
async function save(next: string[]) {
  if (saving.value || user.uid !== props.profile.id) return
  saving.value = true
  try {
    await authApi.updateProfile({ display_badges: next })
    emit('save', next)
    visible.value = false
  } catch {
    // 接口层提示失败，保留弹窗和已保存的佩戴顺序。
  } finally {
    saving.value = false
  }
}
function wear(replace?: number) {
  const next = codes.value.filter(code => code !== props.badge.code)
  if (!equipped.value) {
    if (replace != null) next[replace] = props.badge.code
    else if (next.length === 3) { replacing.value = true; return }
    else next.push(props.badge.code)
  }
  void save(next)
}
function move() {
  const next = [...codes.value]
  const i = next.indexOf(props.badge.code)
  next.splice(i, 1)
  next.splice(i > 0 ? i - 1 : next.length, 0, props.badge.code)
  void save(next)
}
</script>

<template>
  <el-dialog
    v-model="visible" :title="replacing ? '替换佩戴的勋章' : group?.title ?? '成就详情'"
    width="min(410px, 92vw)" align-center append-to-body @closed="emit('close')"
  >
    <div v-if="replacing" class="details">
      <p>选择一枚勋章替换为「{{ badge.name }}」</p>
      <div class="swaps">
        <button v-for="(b, i) in badges" :key="b.code" type="button" :disabled="saving" @click="wear(i)">
          <AchievementMedal :badge="b" />{{ b.name }}
        </button>
      </div>
      <el-button :disabled="saving" @click="replacing = false">返回</el-button>
    </div>
    <div v-else class="details">
      <div :key="preview" class="art" :class="{ preview }">
        <AchievementMedal :badge="badge" />
        <template v-if="preview">
          <i v-for="i in 12" :key="i" :style="{ '--angle': i * 30 + 'deg' }" aria-hidden="true">✦</i>
        </template>
      </div>
      <h2>{{ badge.name }}</h2>
      <small>{{ tiers[badge.tier] }}色成就</small>
      <p>{{ badge.desc }}</p>
      <div v-if="badge.unlocked_at" class="state unlocked"><CircleCheck :size="16" /> 已解锁　{{ fmtDay(badge.unlocked_at) }}</div>
      <template v-else>
        <div class="state"><LockKeyhole :size="15" />未解锁 <span v-if="progress">{{ progress.value }} / {{ progress.goal }}</span></div>
        <progress v-if="progress" :value="progress.value" :max="progress.goal" aria-label="成就进度" />
      </template>
      <div v-if="user.uid === profile.id && badge.unlocked_at" class="actions">
        <el-button v-if="equipped && badges.length > 1" :disabled="saving" @click="move">调整顺序</el-button>
        <el-button type="primary" :loading="saving" @click="wear()">
          {{ equipped ? '取消佩戴' : badges.length === 3 ? '选择替换' : '佩戴勋章' }}
        </el-button>
      </div>
      <button v-if="badge.unlocked_at" class="preview-btn" type="button" @click="preview++"><Sparkles :size="15" />预览解锁动画</button>
    </div>
  </el-dialog>
</template>

<style scoped>
.details { text-align: center; padding: var(--soj-sp-8) 0; color: var(--soj-ink-2); }
.art { position: relative; width: 118px; margin: 0 auto var(--soj-sp-12); }
h2 { font-size: var(--soj-fs-22); margin: 0; color: var(--soj-heading); }
small { font-size: var(--soj-fs-13); color: var(--soj-ink-3); }
p { margin: var(--soj-sp-16) 0; }
.state, .preview-btn { display: flex; align-items: center; justify-content: center; gap: var(--soj-sp-6); }
.unlocked { color: var(--soj-success-deep); }
.actions { margin-top: var(--soj-sp-20); }
button.preview-btn, .swaps button { font: inherit; border: none; background: none; color: var(--soj-ink-3); cursor: pointer; }
button.preview-btn { margin: var(--soj-sp-16) auto 0; font-size: var(--soj-fs-13); }
button.preview-btn:hover, .swaps button:hover { color: var(--soj-blue); }
.swaps { display: grid; grid-template-columns: repeat(3, 1fr); margin-bottom: var(--soj-sp-20); }
.swaps svg { max-width: 72px; margin: 0 auto var(--soj-sp-6); }
.preview i {
  position: absolute;
  top: 42%;
  left: 43%;
  font-size: var(--soj-fs-18);
  font-style: normal;
  color: var(--soj-warning);
  animation: shine 1.3s ease-out forwards;
  pointer-events: none;
}
.preview svg { animation: unlock 1.3s both; }
@keyframes shine {
  from { opacity: 0; transform: rotate(var(--angle)) translateY(-45px) scale(.2); }
  45% { opacity: 1; }
  to { opacity: 0; transform: rotate(var(--angle)) translateY(-95px) scale(1.3); }
}
@keyframes unlock {
  0% { transform: scale(.35) rotateY(-160deg); }
  44% { transform: scale(1.16) rotateY(0); filter: brightness(1.35); }
  65% { transform: scale(.97); }
}
@media (prefers-reduced-motion: reduce) { .preview-btn, .preview i { display: none; } .preview svg { animation: none; } }
</style>

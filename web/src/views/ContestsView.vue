<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Plus } from 'lucide-vue-next'
import { useRoundClock } from '@/composables/useRoundClock'
import { useStudyFilters } from '@/composables/useStudyFilters'
import StudyActivity from '@/components/study/StudyActivity.vue'
import StudyToolbar from '@/components/study/StudyToolbar.vue'
import { compareRounds, nextBoundary } from '@/utils/study'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'

import { contestApi } from '@/api'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import ProblemPicker from '@/components/ProblemPicker.vue'
import SwitchRow from '@/components/SwitchRow.vue'
import { useUserStore } from '@/stores/user'
import RoundReminder from '@/components/study/RoundReminder.vue'
import type { ContestListItem, PickedProblem } from '@/types'

const router = useRouter()
const userStore = useUserStore()

const list = ref<ContestListItem[]>([])
const loading = ref(true)
const showCreate = ref(false)
const creating = ref(false)
const form = ref({
  title: '',
  intro: '',
  range: [] as string[],
  hiddenDays: 0,
  picked: [] as PickedProblem[],
  fileIO: false,
  scoreboardOff: true, // 「关闭成绩表」开关（默认开 = 成绩表关闭）；提交时反转为 scoreboard
  hideDuring: true,
  hideMeta: true,
})

const filters = [
  { value: 'all', label: '全部' },
  { value: 'running', label: '进行中' },
  { value: 'scheduled', label: '未开始' },
  { value: 'ended', label: '已结束' },
]
const { scope, query } = useStudyFilters(filters.map(f => f.value))
const running = computed(() => list.value.filter(c => c.status === 'running'))
const scheduled = computed(() => list.value.filter(c => c.status === 'scheduled'))
const filtered = computed(() => {
  const kw = query.value.trim().toLowerCase()
  return list.value.filter(c => (scope.value === 'all' || c.status === scope.value)
    && c.title.toLowerCase().includes(kw))
})

const nextContest = computed(() => running.value[0] ?? scheduled.value[0])
const now = useRoundClock(() => nextBoundary(list.value), load)
onMounted(load)

async function load() {
  loading.value = !list.value.length
  try {
    list.value = (await contestApi.list()).sort(compareRounds)
  } finally {
    loading.value = false
  }
}

async function create() {
  if (!form.value.title.trim() || form.value.range?.length !== 2) {
    ElMessage.warning('请填写比赛名称与起止时间')
    return
  }
  const problemIds = form.value.picked.map((p) => p.id)
  if (!problemIds.length) {
    ElMessage.warning('请从选题器选择至少一道题目')
    return
  }
  creating.value = true
  try {
    const r = await contestApi.create({
      title: form.value.title.trim(),
      intro: form.value.intro.trim(),
      start: new Date(form.value.range[0]).toISOString(),
      end: new Date(form.value.range[1]).toISOString(),
      hidden_days: form.value.hiddenDays,
      problem_ids: problemIds,
      file_io: form.value.fileIO,
      scoreboard: !form.value.scoreboardOff,
      hide_during: form.value.hideDuring,
      hide_meta: form.value.hideMeta,
    })
    ElMessage.success('比赛创建成功')
    showCreate.value = false
    router.push(`/contests/${r.id}`)
  } finally {
    creating.value = false
  }
}

</script>

<template>
  <PageShell aside-id="study-tools">
    <div class="page-head">
      <div class="head">
        <div class="kicker">Contests</div>
        <StudyRailLink :label="userStore.can('contest.bank.create') ? '比赛管理' : nextContest ? '赛事提醒' : '比赛说明'" />
      </div>
      <h1 class="page-title">比赛<small>共 {{ list.length }} 场比赛 · {{ running.length }} 场进行中 · {{ scheduled.length }} 场未开始</small></h1>
    </div>

    <StudyToolbar
      v-model="scope" v-model:query="query" :filters="filters" :matches="filtered.length"
      label="比赛状态" placeholder="搜索比赛名称"
    />
    <div v-loading="loading" class="activities">
      <el-empty v-if="!loading && !filtered.length" :description="list.length ? '没有符合条件的比赛' : '暂无比赛'" :image-size="70">
        <el-button v-if="list.length" size="small" @click="query = ''; scope = 'all'">查看全部比赛</el-button>
      </el-empty>
      <StudyActivity
        v-for="c in filtered" :key="c.id" kind="contest" :to="`/contests/${c.id}`"
        :title="c.title" :status="c.status" :start="c.start" :end="c.end" :total="c.problem_count"
      />
    </div>

    <template #aside>
      <RailCard v-if="userStore.can('contest.bank.create')" class="aside-card">
        <template #title>
          <TipLabel label="比赛管理" tip="从题库挑选赛题，创建后可在比赛详情页调整题目与设置" />
        </template>
        <el-button type="primary" class="rail-action study-icon-button" @click="showCreate = true"><Plus :size="16" />新建比赛</el-button>
      </RailCard>

      <RoundReminder v-if="nextContest" :round="nextContest" kind="contest" :now="now" />
      <RailCard title="比赛说明" class="aside-card">
        <p class="study-rail-note">比赛期间请从赛场进入题目并提交。每题取最高分，总分决定排名。</p>
        <p class="study-rail-note">成绩是否实时可见、赛后何时公开，以每场比赛的设置为准。</p>
      </RailCard>
    </template>
  </PageShell>

  <el-dialog v-model="showCreate" title="新建比赛" width="960" top="5vh">
    <el-form label-position="top" class="teaching-form">
      <el-form-item label="比赛名称" required>
        <el-input v-model="form.title" maxlength="64" />
      </el-form-item>
      <el-form-item label="简介">
        <el-input v-model="form.intro" type="textarea" :rows="2" />
      </el-form-item>
      <el-form-item label="起止时间（最长 7 天）" required>
        <el-date-picker
          v-model="form.range"
          type="datetimerange"
          start-placeholder="开始"
          end-placeholder="结束"
          style="width: 100%"
        />
      </el-form-item>
      <el-form-item>
        <template #label>
          <TipLabel label="赛后隐藏期（天）" tip="0 为不隐藏；隐藏期内榜单与提交记录不公开，期满自动放开" />
        </template>
        <el-input-number v-model="form.hiddenDays" :min="0" :max="7" />
      </el-form-item>
      <el-form-item label="比赛题目" required>
        <ProblemPicker v-model="form.picked" />
      </el-form-item>
      <el-form-item>
        <SwitchRow
          v-model="form.fileIO"
          label="本场启用文件 IO"
          tip="场内所有题按各题文件名对以文件读写判题，题面下会展示文件 IO 说明；创建后可在比赛详情管理卡随时开关，改动只影响之后的提交"
        />
      </el-form-item>
      <el-form-item>
        <SwitchRow
          v-model="form.scoreboardOff"
          label="关闭成绩表"
          tip="默认开启：参与者看不到成绩表（组织者不受影响）；关闭此开关则本场向参与者开放成绩表"
        />
      </el-form-item>
      <el-form-item>
        <SwitchRow
          v-model="form.hideDuring"
          label="赛时隐藏成绩"
          tip="隐藏状态/标签/通过率，赛中只显示「已提交」；关闭后赛中即可查看结果"
        />
      </el-form-item>
      <el-form-item>
        <SwitchRow
          v-model="form.hideMeta"
          label="赛时隐藏难度与知识点"
          tip="比赛期间对参赛者隐藏题目难度与知识点（服务端不下发，悬停不可见），题目表与做题页显示横杠；发布后恢复显示，组织者与管理员不受影响"
        />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="showCreate = false">取消</el-button>
      <el-button type="primary" :loading="creating" @click="create">创建</el-button>
    </template>
  </el-dialog>
</template>

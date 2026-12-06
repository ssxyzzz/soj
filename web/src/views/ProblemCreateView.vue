<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'

import ProblemForm from '@/components/ProblemForm.vue'
import type { ProblemFormPayload } from '@/components/ProblemForm.vue'
import { problemApi } from '@/api'
import { flagNotes } from '@/utils/problemFlags'

// 网页建题：表单字段/布局/校验在 ProblemForm 共享组件（编辑页复用同一套），
// 本页只保留提交流程：元数据 + 题面 + 隐藏 / 标重复 + 已暂存数据 zip 凭据（v0.97.15 选包即传，
// ProblemForm 内进度条）一次交齐，保存全程秒级、无上传等待。
const router = useRouter()
const saving = ref(false)

async function onSubmit(p: ProblemFormPayload) {
  saving.value = true
  try {
    const fd = new FormData()
    fd.append('title', p.title)
    const withStage = () => {
      if (p.stage) fd.append('stage', p.stage)
    }
    // 隐藏 / 标重复（同导入页开关的 1 写法，勾选才带）：落库即带上，隐藏题不存在先公开再隐藏的窗口
    if (p.hidden) fd.append('hidden', '1')
    if (p.duplicate) fd.append('duplicate', '1')
    // 四种题型各自的表单拼完后统一提交；新建题保存前两项都是「否」
    const created = async () => {
      const r = await problemApi.create(fd)
      ElMessage.success([`题目 #${r.id} 创建成功`, ...flagNotes({ hidden: false, duplicate: false }, p)].join('；'))
      router.push(`/problems/${r.id}`)
    }
    // 函数题（v0.9.1）：type + driver/template 文件；zip 可选（含 cases）
    if (p.type === 'function') {
      fd.append('type', 'function')
      fd.append('statement', p.statement)
      fd.append('tag_ids', JSON.stringify(p.tag_ids))
      fd.append('meta_tag_ids', JSON.stringify(p.meta_tag_ids ?? []))
      fd.append('difficulty', String(p.difficulty))
      if (p.driver) fd.append('driver', p.driver)
      if (p.template) fd.append('template', p.template)
      withStage()
      await created()
      return
    }
    // 交互题（v0.9.2）：type + interactor 文件；zip 可选（含 cases，ans 可缺）
    if (p.type === 'interactive') {
      fd.append('type', 'interactive')
      fd.append('statement', p.statement)
      fd.append('tag_ids', JSON.stringify(p.tag_ids))
      fd.append('meta_tag_ids', JSON.stringify(p.meta_tag_ids ?? []))
      fd.append('difficulty', String(p.difficulty))
      if (p.interactor) fd.append('interactor', p.interactor)
      withStage()
      await created()
      return
    }
    // 客观题（v0.9）：type + question_json，无 zip/时限/比对
    if (p.type === 'objective') {
      fd.append('type', 'objective')
      fd.append('statement', p.statement)
      fd.append('tag_ids', JSON.stringify(p.tag_ids))
      fd.append('meta_tag_ids', JSON.stringify(p.meta_tag_ids ?? []))
      fd.append('difficulty', String(p.difficulty))
      fd.append('questions_json', JSON.stringify(p.questions))
      await created()
      return
    }
    fd.append('time_limit_ms', String(p.time_limit_ms))
    fd.append('memory_limit_kb', String(p.memory_limit_mb * 1024))
    fd.append('compare', p.compare)
    if (p.compare === 'tolerant') {
      fd.append('float_tolerance', String(p.float_tolerance))
    }
    if (p.challenge_time_sec) fd.append('challenge_time_sec', String(p.challenge_time_sec))
    if (p.video_url) fd.append('video_url', p.video_url)
    fd.append('statement', p.statement)
    if (p.file_io_name) fd.append('file_io_name', p.file_io_name)
    fd.append('tag_ids', JSON.stringify(p.tag_ids))
    fd.append('meta_tag_ids', JSON.stringify(p.meta_tag_ids ?? []))
    fd.append('difficulty', String(p.difficulty))
    withStage()
    if (p.checker) fd.append('checker', p.checker)
    await created()
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <ProblemForm
    mode="create"
    :saving="saving"
    confirm-text="确认创建"
    @submit="onSubmit"
    @cancel="router.push('/problems')"
  >
    <template #aside-bottom>
      <el-card shadow="never">
        <template #header><span>建题须知</span></template>
        <div class="tips">
          <p>创建后题目默认公开可见；备题可勾选「状态」里的「隐藏」，无权限的用户看不到本题，整理完再进编辑页放开。</p>
          <p>题面在上方编辑器里写——数据 zip 认 data/ 目录或根平铺数据对（文件保持原名，config.yaml / gen.py 等附属随包收下），包内不收题面；带题面的题包请走题库页「导入题目」。选入 zip 即自动上传暂存，点「确认创建」才正式生效。</p>
          <p>测试点按文件名末段数字从小到大计分（单点等分）；子任务分组与校验器可由 data/config.yaml 声明；样例直接写在题面里。</p>
          <p>题面可直接粘贴截图，图片自动上传并插入引用。</p>
          <p>客观题（单选/多选/判断/填空）在「题目类型」切换：题干写在题面里、选项与答案在下方配置；填空题用连续 4 个下划线（____）标记空位。</p>
          <p>比对模式创建后可在题目详情「编辑题目」中调整。</p>
        </div>
      </el-card>
    </template>
  </ProblemForm>
</template>

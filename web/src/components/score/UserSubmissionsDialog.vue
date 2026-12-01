<script setup lang="ts">
import { fmtMem, fmtRel, fmtSec } from '@/utils/format'
import SubStatus from '@/components/SubStatus.vue'
import CodePane from '@/components/CodePane.vue'
import type { Submission } from '@/types'

withDefaults(
  defineProps<{
    modelValue: boolean
    title: string
    loading?: boolean
    list: Submission[]
    emptyText?: string
  }>(),
  { loading: false, emptyText: '该用户在此题没有提交' },
)

const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="title"
    width="1020"
    top="4vh"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <el-table stripe v-loading="loading" :data="list" border>
      <el-table-column type="expand">
        <template #default="{ row }">
          <div class="user-subs-detail">
            <template v-if="row.code">
              <div class="detail-sub">代码</div>
              <CodePane class="detail-code" :code="row.code" :language="row.language" />
            </template>
            <!-- 有测试点明细时错误原因已在明细列展示，仅无明细时独立成行兜底（如编译错误） -->
            <el-table
              v-if="row.detail?.length || row.error_info"
              stripe
              :data="row.detail?.length ? row.detail : [{ msg: row.error_info }]"
              size="small"
              border
            >
              <el-table-column prop="index" label="测试点" width="90" />
              <el-table-column label="结果">
                <template #default="{ row: c }">
                  <SubStatus v-if="c.status" :status="c.status" />
                </template>
              </el-table-column>
              <el-table-column label="明细" min-width="150">
                <template #default="{ row: c }">
                  <span v-if="c.msg" class="case-err">{{ c.msg }}</span>
                </template>
              </el-table-column>
              <el-table-column label="耗时" width="120">
                <!-- 有判定结果即显示（0ms 显示 "0.0 s"，同其余逐测试点表格口径）；
                     微秒级测试点在后端纳秒整除毫秒下为 0，truthy 守卫会把 0 藏成空列（v0.96.2 修） -->
                <template #default="{ row: c }">{{ c.status ? fmtSec(c.time_ms) : '' }}</template>
              </el-table-column>
              <el-table-column label="内存" width="120">
                <template #default="{ row: c }">{{ c.memory_kb ? fmtMem(c.memory_kb) : '' }}</template>
              </el-table-column>
            </el-table>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="140">
        <template #default="{ row }">
          <SubStatus :status="row.status" :score="row.score" />
        </template>
      </el-table-column>
      <el-table-column prop="language" label="语言" width="100" />
      <el-table-column label="总耗时" width="100">
        <template #default="{ row }">{{ fmtSec(row.time_ms) }}</template>
      </el-table-column>
      <el-table-column label="总内存" width="110">
        <template #default="{ row }">{{ fmtMem(row.memory_kb) }}</template>
      </el-table-column>
      <el-table-column label="提交时间">
        <template #default="{ row }">{{ fmtRel(row.created_at) }}</template>
      </el-table-column>
    </el-table>
    <el-empty v-if="!loading && !list.length" :description="emptyText" :image-size="48" />
  </el-dialog>
</template>

<style scoped>
.user-subs-detail {
  padding: var(--soj-sp-8) var(--soj-sp-20) var(--soj-sp-16);
}

/* 「代码」小节标题（AllCodesDialog 详情同款） */
.detail-sub {
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-heading);
  margin-bottom: var(--soj-sp-8);
}

/* CodePane 与测试点明细表的间距（勿挂 main.css 的 .sub-code：那是旧 <pre> 代码窗
   的 max-height/overflow 遗留类，套在固定 360px 的 CodeEditor 外会多出一条滚动条） */
.user-subs-detail .detail-code {
  margin-bottom: var(--soj-sp-12);
}
</style>

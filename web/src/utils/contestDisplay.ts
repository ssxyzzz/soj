import type { ContestListItem } from '@/types'

// 首页和赛事列表都进入详情页。只有进行中才强调进场操作。
export const contestDisplay = {
  scheduled: { label: '未开始', action: '查看详情', type: 'default' },
  running: { label: '进行中', action: '进入赛场', type: 'primary' },
  ended: { label: '已结束', action: '查看详情', type: 'default' },
} as const satisfies Record<ContestListItem['status'], { label: string; action: string; type: 'primary' | 'default' }>

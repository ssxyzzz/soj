import type { Achievement } from '@/types'

// 与成就定义以 code 对应，名称、档位和达成条件以服务端为准。
export const series = [
  { title: '解题与连击', codes: ['first_blood', 'ac_10', 'ac_50', 'ac_100', 'ac_500', 'combo_5', 'combo_10', 'combo_20'] },
  { title: '难度与坚持', codes: ['diff_5', 'diff_8', 'diff_10', 'all_diff', 'streak_7', 'streak_30', 'nightowl', 'earlybird'] },
  { title: '每日与挑战', codes: ['daily_1', 'daily_7', 'perfect_1', 'perfect_10', 'revenge_1', 'revenge_10', 'challenge_1', 'challenge_10'] },
]
export const tiers = { bronze: '铜', silver: '银', gold: '金', color: '彩' }

export function displayBadges(items: Achievement[], selected?: string[]) {
  const unlocked = items.filter(a => a.unlocked_at)
  if (selected) {
    const byCode = new Map(unlocked.map(a => [a.code, a]))
    return selected.flatMap(code => byCode.get(code) ?? []).slice(0, 3)
  }
  const order = Object.keys(tiers)
  return unlocked.sort((a, b) =>
    order.indexOf(b.tier) - order.indexOf(a.tier) || Date.parse(b.unlocked_at!) - Date.parse(a.unlocked_at!),
  ).slice(0, 3)
}

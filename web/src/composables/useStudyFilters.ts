import { ref, watch } from 'vue'
import { useListQuery } from './useListQuery'

// 三个目录均在本地过滤。返回列表时复原已选范围和关键词。
export function useStudyFilters(scopes: string[], initialScope = 'all') {
  const lq = useListQuery()
  const initial = lq.str('scope')
  const scope = ref(scopes.includes(initial) ? initial : initialScope)
  const query = ref(lq.str('kw'))
  watch([scope, query], () => {
    lq.sync({ scope: scope.value === initialScope ? undefined : scope.value, kw: query.value.trim() })
  })
  return { scope, query }
}

import type { ApiResponse } from '@/types'
import { client, del, get, post, put } from './index'
import { downloadFile } from './download'

export interface Narration {
  duration: number
  chapters: number
  steps: number
  workshop: boolean
  version: string
}
export interface Slide { id: string; title: string; html: string; narration?: Narration }
export interface Lesson {
  id: string
  title: string
  tags: number[]
  problems: number[]
  pages: number
  narration?: Narration
}
export interface Chapter { title: string; difficulty: number; lessons: Lesson[] }
export interface CourseSummary {
  id: number
  published: boolean
  difficulty_min: number
  difficulty_max: number
  title: string
  intro: string
  count: number
}
export interface CourseCard extends CourseSummary {
  chapter_count: number
  preview: Pick<Lesson, 'id' | 'title'>[]
}
export interface Course extends CourseSummary { revision: number; chapters: Chapter[] }
export interface Preview { stage: string; title: string; tags?: string[]; problems?: number[]; pages: Slide[] }
export interface StagedLesson { target: string; stage: string }

// 给服务端的 5 分钟上传时限留出校验和接收响应的余量。普通目录请求仍走默认时限。
const transferTimeout = 6 * 60_000

export const courseApi = {
  list: (q: string, before?: number) => get<{ items: CourseCard[]; more: boolean }>('/courses', { q, before }),
  detail: (id: number) => get<{ course: Course; problems: Record<number, string> }>(`/courses/${id}`),
  lesson: (id: number, lesson: string) => client
    .get<ApiResponse<{ pages: Slide[] }>>(`/courses/${id}/lessons/${lesson}`, {
      timeout: transferTimeout, timeoutErrorMessage: '课件加载超时，请检查网络后重新加载',
    }).then(r => r.data.data),
  async preview(file: File, signal: AbortSignal, onProgress: (pct: number) => void) {
    const data = new FormData()
    data.append('file', file)
    const resp = await client.post<ApiResponse<Preview>>('/courses/preview', data, {
      signal, timeout: transferTimeout, timeoutErrorMessage: '课件上传或校验超时，请检查网络后重新选择文件',
      onUploadProgress: ({ loaded, total }) => {
        if (total) onProgress(Math.floor(loaded * 100 / total))
      },
    })
    return resp.data.data
  },
  save(course: Course, upload?: StagedLesson) {
    const data = new FormData()
    data.append('course', JSON.stringify(course))
    if (upload) {
      data.append('target', upload.target)
      data.append('stage', upload.stage)
    }
    return course.id ? put<Course>(`/courses/${course.id}`, data) : post<Course>('/courses', data)
  },
  delete: (c: Course) => del<boolean>(`/courses/${c.id}?revision=${c.revision}`),
  download: (id: number, lesson: Lesson) => downloadFile(`/courses/${id}/lessons/${lesson.id}/export`, lesson.title),
}

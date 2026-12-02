import { computed, nextTick, ref, watch, type Ref } from 'vue'

export const TASKS_PER_PAGE = 20

export function useWorkbenchTaskPages<T>(visibleTasks: Readonly<Ref<T[]>>, filter: Readonly<Ref<string>>) {
  const taskList = ref<HTMLElement | null>(null)
  const taskPage = ref(1)
  const pages = computed(() => Math.max(1, Math.ceil(visibleTasks.value.length / TASKS_PER_PAGE)))
  const pagedTasks = computed(() => visibleTasks.value.slice((taskPage.value - 1) * TASKS_PER_PAGE, taskPage.value * TASKS_PER_PAGE))
  watch(filter, () => { taskPage.value = 1 })
  watch(pages, count => { taskPage.value = Math.min(taskPage.value, count) })

  // Only an explicit page turn should scroll. Expiry/polling can also clamp the page.
  async function changeTaskPage(page: number) {
    if (page === taskPage.value) return
    taskPage.value = page
    await nextTick()
    taskList.value?.scrollIntoView?.({ block: 'start', behavior: 'instant' })
  }

  return { taskList, taskPage, pagedTasks, changeTaskPage }
}

import { describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { useWorkbenchTaskPages } from '../useWorkbenchTaskPages'

describe('workbench page scrolling', () => {
  it('scrolls to the new list only on an explicit turn, not on expiry or a filter reset', async () => {
    const scope = effectScope()
    const tasks = ref(Array.from({ length: 42 }, (_, i) => i))
    const filter = ref('all')
    const { taskList, taskPage, pagedTasks, changeTaskPage } = scope.run(() => useWorkbenchTaskPages(tasks, filter))!
    const list = document.createElement('div')
    list.scrollIntoView = vi.fn()
    taskList.value = list
    await changeTaskPage(3)
    expect(pagedTasks.value).toEqual([40, 41])
    expect(list.scrollIntoView).toHaveBeenCalledWith({ block: 'start', behavior: 'instant' })
    tasks.value = tasks.value.slice(0, 39)
    await nextTick()
    expect(taskPage.value).toBe(2)
    filter.value = 'completed'
    await nextTick()
    expect(taskPage.value).toBe(1)
    expect(list.scrollIntoView).toHaveBeenCalledTimes(1)
    scope.stop()
  })
})

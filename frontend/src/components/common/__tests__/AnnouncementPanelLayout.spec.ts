import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { describe, expect, it } from 'vitest'

const stylePath = resolve(
  dirname(fileURLToPath(import.meta.url)),
  '../../../styles/announcements-panel.css',
)
const styleSource = readFileSync(stylePath, 'utf8')

function rule(selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return styleSource.match(new RegExp(`${escaped}\\s*\\{[\\s\\S]*?\\n\\}`))?.[0] ?? ''
}

describe('announcement panel layout', () => {
  it('spreads the board filter evenly across the sidebar', () => {
    const tabs = rule('.ann-tabs')
    const tab = rule('.ann-tab')

    expect(tabs).toContain('display: flex')
    // Equal-width tabs fill the row instead of stacking against the left edge.
    expect(tab).toContain('flex: 1 1 0')
    expect(tab).toContain('justify-content: center')
    expect(tab).not.toContain('flex: 0 0 auto')
  })
})

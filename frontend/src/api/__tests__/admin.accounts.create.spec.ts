import { expect, it, vi } from 'vitest'
import type { CreateAccountRequest } from '@/types'

const { post } = vi.hoisted(() => ({ post: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { post } }))
import { create } from '@/api/admin/accounts'

it('sends the form operation key as an HTTP header, not an account field', async () => {
  const payload: CreateAccountRequest = { name: 'import', type: 'apikey', platform: 'anthropic', credentials: {}, provider_id: 'p1', provider_key_id: '7' }
  post.mockResolvedValue({ data: { id: 42 } })
  expect(await create(payload, 'operation-1')).toEqual({ id: 42 })
  expect(post).toHaveBeenCalledWith('/admin/accounts', payload, { headers: { 'Idempotency-Key': 'operation-1' } })
})

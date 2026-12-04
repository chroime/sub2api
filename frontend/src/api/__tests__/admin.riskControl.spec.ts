import { beforeEach, describe, expect, it, vi } from 'vitest'
import riskControlAPI, { getLogInput } from '@/api/admin/riskControl'
import type { ContentModerationLogInput } from '@/api/admin/riskControl'

const { get } = vi.hoisted(() => ({ get: vi.fn() }))

vi.mock('@/api/client', () => ({ apiClient: { get } }))

describe('admin risk control input API', () => {
  beforeEach(() => {
    get.mockReset()
  })

  it.each(['{"messages":[{"role":"system","content":"full request"}]}', null, ''])('reads input content %j from the dedicated endpoint with standard client unwrapping', async (content) => {
    const input: ContentModerationLogInput = { id: 41, input_content: content }
    get.mockResolvedValue({ data: input })

    await expect(getLogInput(41)).resolves.toEqual(input)
    expect(get).toHaveBeenCalledTimes(1)
    expect(get).toHaveBeenCalledWith('/admin/risk-control/logs/41/input')
  })

  it('exposes input loading through the admin API object and preserves failures for retry', async () => {
    get.mockRejectedValue(new Error('input unavailable'))

    await expect(riskControlAPI.getLogInput(42)).rejects.toThrow('input unavailable')
    expect(get).toHaveBeenCalledWith('/admin/risk-control/logs/42/input')
  })
})

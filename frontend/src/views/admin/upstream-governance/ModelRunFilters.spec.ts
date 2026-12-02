import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import Select from '@/components/common/Select.vue'
import ModelRunFilters from './ModelRunFilters.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
const setup = () => mount(ModelRunFilters)
const choose = async (wrapper: ReturnType<typeof setup>, field: string, value: string) => {
  wrapper.findAllComponents(Select).find(select => select.attributes('data-test') === `model-run-${field}`)!.vm.$emit('update:modelValue', value)
  await nextTick()
}

describe('automatic model run filters', () => {
  beforeEach(() => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }))
  afterEach(() => vi.useRealTimers())

  it.each([['status', 'failed'], ['template', 'candy'], ['effort', 'high'], ['review', 'pending']])('applies %s immediately without a search button', async (field, value) => {
    const wrapper = setup()
    expect(wrapper.emitted('apply')).toBeUndefined()
    expect(wrapper.find('[data-test=model-run-search]').exists()).toBe(false)
    await choose(wrapper, field, value)
    expect(wrapper.emitted('apply')).toEqual([[{ [field]: value }]])
  })

  it('debounces keyword typing and avoids duplicate queries for equivalent whitespace', async () => {
    const wrapper = setup()
    await wrapper.get('[data-test=model-run-query]').setValue('g')
    await vi.advanceTimersByTimeAsync(200)
    await wrapper.get('[data-test=model-run-query]').setValue('  gpt  ')
    await vi.advanceTimersByTimeAsync(299)
    expect(wrapper.emitted('apply')).toBeUndefined()
    await vi.advanceTimersByTimeAsync(1)
    expect(wrapper.emitted('apply')).toEqual([[{ q: 'gpt' }]])
    await wrapper.get('[data-test=model-run-query]').setValue('gpt')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.emitted('apply')).toHaveLength(1)
  })

  it('includes the current keyword in an immediate select change without a later duplicate', async () => {
    const wrapper = setup()
    await wrapper.get('[data-test=model-run-query]').setValue('Claude')
    await choose(wrapper, 'status', 'succeeded')
    expect(wrapper.emitted('apply')).toEqual([[{ q: 'Claude', status: 'succeeded' }]])
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.emitted('apply')).toHaveLength(1)
  })

  it('applies valid dates immediately, blocks reversed ranges, and resumes when corrected', async () => {
    const wrapper = setup()
    await wrapper.get('[data-test=model-run-from]').setValue('2026-12-02T09:00')
    expect(wrapper.emitted('apply')).toEqual([[{ created_from: new Date('2026-12-02T09:00').toISOString() }]])
    await wrapper.get('[data-test=model-run-to]').setValue('2026-12-02T08:00')
    expect(wrapper.emitted('apply')).toHaveLength(1)
    expect(wrapper.get('[role=alert]').text()).toContain('invalidDateRange')
    await wrapper.get('[data-test=model-run-to]').setValue('2026-12-02T10:00')
    expect(wrapper.emitted('apply')?.at(-1)).toEqual([{ created_from: new Date('2026-12-02T09:00').toISOString(), created_to: new Date('2026-12-02T10:00').toISOString() }])
    expect(wrapper.find('[role=alert]').exists()).toBe(false)
  })

  it('resets once and cancels a pending keyword query', async () => {
    const wrapper = setup()
    await choose(wrapper, 'review', 'pass')
    await wrapper.get('[data-test=model-run-query]').setValue('pending text')
    await wrapper.get('[data-test=model-run-reset]').trigger('click')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.emitted('apply')).toEqual([[{ review: 'pass' }], [{}]])
    expect((wrapper.get('[data-test=model-run-query]').element as HTMLInputElement).value).toBe('')
  })

  it('allows another filter change while a previous result is loading', async () => {
    const wrapper = setup()
    await wrapper.setProps({ loading: true })
    await choose(wrapper, 'status', 'failed')
    expect(wrapper.emitted('apply')).toEqual([[{ status: 'failed' }]])
  })

  it('clears keywords immediately and lets reset cancel a pending query while loading', async () => {
    const wrapper = setup()
    await wrapper.get('[data-test=model-run-query]').setValue('Claude')
    await vi.advanceTimersByTimeAsync(300)
    await wrapper.get('[data-test=model-run-query]').setValue('')
    expect(wrapper.emitted('apply')).toEqual([[{ q: 'Claude' }], [{}]])
    await wrapper.get('[data-test=model-run-query]').setValue('pending query')
    await wrapper.setProps({ loading: true })
    expect(wrapper.get('[data-test=model-run-reset]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-test=model-run-reset]').trigger('click')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.emitted('apply')).toEqual([[{ q: 'Claude' }], [{}], [{}]])
  })

  it('holds pending changes while disabled and applies them when unlocked', async () => {
    const wrapper = setup()
    await wrapper.get('[data-test=model-run-query]').setValue('latest')
    await wrapper.setProps({ disabled: true })
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.emitted('apply')).toBeUndefined()
    await wrapper.setProps({ disabled: false })
    expect(wrapper.emitted('apply')).toEqual([[{ q: 'latest' }]])
  })

  it('cancels pending keyword changes when the workspace filter form unmounts', async () => {
    const wrapper = setup()
    await wrapper.get('[data-test=model-run-query]').setValue('old workspace')
    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.emitted('apply')).toBeUndefined()
  })
})

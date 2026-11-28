import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { GroupGrokForbiddenReplayConfig } from '@/types'
import Select from '@/components/common/Select.vue'
import GroupGrokForbiddenReplaySettings from '../GroupGrokForbiddenReplaySettings.vue'
import { cloneGroupGrokForbiddenReplay } from '../groupGrokForbiddenReplay'

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))

function mountSettings(initial = cloneGroupGrokForbiddenReplay()) {
  const config = ref(initial)
  const wrapper = mount(defineComponent({ setup: () => () => h(GroupGrokForbiddenReplaySettings, {
    modelValue: config.value,
    'onUpdate:modelValue': (value: GroupGrokForbiddenReplayConfig) => { config.value = value },
  }) }))
  return { wrapper, config, editor: wrapper.getComponent(GroupGrokForbiddenReplaySettings) }
}

describe('GroupGrokForbiddenReplaySettings', () => {
  it('edits every rule field while protection is off and preserves the draft through toggles', async () => {
    const source = cloneGroupGrokForbiddenReplay()
    source.enabled = false
    source.revision = 'saved'
    const { wrapper, config, editor } = mountSettings(source)
    await wrapper.get('[data-testid="grok-replay-name"]').setValue('Policy retries')
    const errorMatch = wrapper.findAllComponents(Select).find(item => item.attributes('data-testid') === 'grok-replay-error-match')!
    expect(errorMatch.props('options').map(item => item.value)).toEqual(['all', 'content_policy', 'keywords'])
    errorMatch.vm.$emit('update:modelValue', 'keywords')
    await wrapper.vm.$nextTick()
    await wrapper.get('[data-testid="grok-replay-keywords"]').setValue('Policy\nAccess denied')
    wrapper.findAllComponents(Select).find(item => item.attributes('data-testid') === 'grok-replay-request-match')!.vm.$emit('update:modelValue', 'json')
    await wrapper.vm.$nextTick()
    await wrapper.get('[data-testid="grok-replay-threshold"]').setValue('3')
    await wrapper.get('[data-testid="grok-replay-window"]').setValue('120')
    await wrapper.get('[data-testid="grok-replay-cooldown"]').setValue('600')
    await wrapper.get('[data-testid="grok-replay-rule-toggle"]').trigger('click')
    await wrapper.get('[data-testid="grok-replay-toggle"]').trigger('click')
    await wrapper.get('[data-testid="grok-replay-toggle"]').trigger('click')
    expect(config.value).toMatchObject({ enabled: false, revision: 'saved', rules: [{
      name: 'Policy retries', enabled: false, error_match: 'keywords', keywords: ['Policy', 'Access denied'],
      request_match: 'json', threshold: 3, window_seconds: 120, cooldown_seconds: 600,
    }] })
    expect(editor.vm.validate()).toBe(true)
    expect(source.rules[0]!.name).toBe('')
    wrapper.unmount()
  })

  it('adds unique rules up to sixteen and deletes rules without changing protection', async () => {
    const { wrapper, config, editor } = mountSettings({ enabled: false, rules: [] })
    for (let i = 0; i < 16; i++) await wrapper.get('[data-testid="grok-replay-add-rule"]').trigger('click')
    expect(config.value.rules).toHaveLength(16)
    expect(new Set(config.value.rules.map(rule => rule.id)).size).toBe(16)
    expect(config.value.rules.every(rule => rule.id.length <= 64)).toBe(true)
    expect(wrapper.get('[data-testid="grok-replay-add-rule"]').attributes('disabled')).toBeDefined()
    await wrapper.findAll('[data-testid="grok-replay-remove-rule"]')[0]!.trigger('click')
    expect(config.value.rules).toHaveLength(15)
    expect(config.value.enabled).toBe(false)
    expect(editor.vm.validate()).toBe(true)
    wrapper.unmount()
  })

  it('lets an administrator type the newline before the next keyword', async () => {
    const initial = cloneGroupGrokForbiddenReplay()
    initial.rules[0]!.error_match = 'keywords'
    const { wrapper, config } = mountSettings(initial)
    const keywords = wrapper.get('[data-testid="grok-replay-keywords"]')
    await keywords.setValue('Policy\n')
    expect((keywords.element as HTMLTextAreaElement).value).toBe('Policy\n')
    await keywords.setValue('Policy\nDENIED')
    expect(config.value.rules[0]!.keywords).toEqual(['Policy', 'DENIED'])
    wrapper.unmount()
  })

  it.each(['constructor', '__proto__', 'toString'])('renders and edits saved keywords for rule ID %s', async id => {
    const initial = cloneGroupGrokForbiddenReplay()
    Object.assign(initial.rules[0]!, { id, error_match: 'keywords', keywords: ['Saved policy', 'DENIED'] })
    const { wrapper, config, editor } = mountSettings(initial)
    try {
      const keywords = wrapper.get('[data-testid="grok-replay-keywords"]')
      expect((keywords.element as HTMLTextAreaElement).value).toBe('Saved policy\nDENIED')
      await keywords.setValue('Policy\n')
      expect((keywords.element as HTMLTextAreaElement).value).toBe('Policy\n')
      await keywords.setValue('Policy\nDenied')
      expect(config.value.rules[0]!.keywords).toEqual(['Policy', 'Denied'])
      expect(editor.vm.validate()).toBe(true)
    } finally { wrapper.unmount() }
  })

  it('reports invalid disabled drafts and requires an enabled rule after switching on', async () => {
    const { wrapper, editor } = mountSettings({ enabled: false, rules: [] })
    expect(editor.vm.validate()).toBe(true)
    await wrapper.get('[data-testid="grok-replay-toggle"]').trigger('click')
    expect(editor.vm.validate()).toBe(false)
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[role="alert"]').text()).toContain('enabledRuleRequired')
    await wrapper.get('[data-testid="grok-replay-toggle"]').trigger('click')
    await wrapper.get('[data-testid="grok-replay-add-rule"]').trigger('click')
    await wrapper.get('[data-testid="grok-replay-threshold"]').setValue('0')
    expect(editor.vm.validate()).toBe(false)
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[role="alert"]').text()).toContain('thresholdError')
    wrapper.unmount()
  })

  it('edits 128 emoji name characters and rejects a 129th character using form validation', async () => {
    const { wrapper, config, editor } = mountSettings()
    const name = wrapper.get('[data-testid="grok-replay-name"]')
    await name.setValue('😀'.repeat(128))
    expect(config.value.rules[0]!.name).toBe('😀'.repeat(128))
    expect(editor.vm.validate()).toBe(true)
    // A native maxlength counts UTF-16 code units and would prevent entering the full name.
    expect(name.attributes('maxlength')).toBeUndefined()
    await name.setValue('😀'.repeat(129))
    expect(config.value.rules[0]!.name).toBe('😀'.repeat(129))
    expect(editor.vm.validate()).toBe(false)
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[role="alert"]').text()).toContain('ruleNameError')
    wrapper.unmount()
  })
})

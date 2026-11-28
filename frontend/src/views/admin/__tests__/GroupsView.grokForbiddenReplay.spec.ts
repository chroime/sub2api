import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import GroupsView from '../GroupsView.vue'
import Select from '@/components/common/Select.vue'

const { list, create, update, mode } = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), update: vi.fn(), mode: { simple: false } }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: {
  list, create, update, getAll: vi.fn(async () => []),
  getModelAllowlistCandidates: vi.fn(async () => []), getUsageSummary: vi.fn(async () => []),
  getCapacitySummary: vi.fn(async () => []), getLiveCapability: vi.fn(async () => ({ supported: false })),
}, accounts: { list: vi.fn(async () => ({ items: [] })) } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ get isSimpleMode() { return mode.simple }, isAdmin: true }) }))
vi.mock('@/stores/onboarding', () => ({ useOnboardingStore: () => ({ isCurrentStep: () => false, nextStep: vi.fn() }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key }) }))

const Validator = defineComponent({ setup(_, { expose }) { expose({ validate: () => true, resetValidation: () => {} }) }, template: '<div />' })
const savedConfig = () => ({ enabled: false, revision: 'server-1', rules: [{
  id: 'saved', name: 'Saved policy', enabled: false, error_match: 'keywords', keywords: ['policy'],
  request_match: 'json', threshold: 3, window_seconds: 120, cooldown_seconds: 600,
}] })
const group = () => ({ id: 42, name: 'Grok', platform: 'grok', status: 'active', rate_multiplier: 1, is_exclusive: false,
  subscription_type: 'standard', description: '', supported_model_scopes: [], model_pricing: [],
  grok_forbidden_replay_config: savedConfig() })
const mountView = () => mount(GroupsView, { global: { stubs: {
  AppLayout: { template: '<main><slot /></main>' },
  TablePageLayout: { template: '<main><slot name="filters" /><slot name="table" /></main>' },
  DataTable: { props: ['data'], template: '<div><div v-for="row in data" :key="row.id"><slot name="cell-actions" :row="row" /></div></div>' },
  BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
  Select: true, Icon: true, PlatformIcon: true, Pagination: true, ConfirmDialog: true, EmptyState: true,
  GroupCapacityBadge: true, VueDraggable: true, GroupRateMultipliersModal: true, GroupRPMOverridesModal: true,
  GroupBalancePrechargeSettings: true, GroupInputRoutingEditor: Validator, ReasoningEffortPolicyFields: Validator,
  CodexManifestAccountsField: Validator, PricingEntryCard: true,
} } })
async function openEdit(w: ReturnType<typeof mountView>) {
  await w.findAll('button').find(b => b.text() === 'common.edit')!.trigger('click')
  await flushPromises()
}

describe('GroupsView Grok forbidden replay settings', () => {
  beforeEach(() => {
    localStorage.clear(); vi.clearAllMocks(); mode.simple = false
    list.mockResolvedValue({ items: [group()], total: 1, pages: 1 })
    create.mockResolvedValue({}); update.mockResolvedValue({})
  })

  it.each([false, true])('loads, edits, saves and reopens disabled settings (simple mode %s)', async simple => {
    mode.simple = simple
    const w = mountView()
    try {
      await flushPromises(); await openEdit(w)
      expect(w.get('[data-testid="grok-replay-toggle"]').attributes('aria-checked')).toBe('false')
      expect((w.get('[data-testid="grok-replay-threshold"]').element as HTMLInputElement).value).toBe('3')
      await w.get('[data-testid="grok-replay-name"]').setValue('Edited policy')
      await w.get('[data-testid="grok-replay-threshold"]').setValue('7')
      const persisted = { ...savedConfig(), rules: [{ ...savedConfig().rules[0]!, name: 'Edited policy', threshold: 7 }] }
      list.mockResolvedValue({ items: [{ ...group(), grok_forbidden_replay_config: persisted }], total: 1, pages: 1 })
      await w.get('#edit-group-form').trigger('submit'); await flushPromises()
      expect(update).toHaveBeenCalledWith(42, expect.objectContaining({ grok_forbidden_replay_config: persisted }))
      await openEdit(w)
      expect((w.get('[data-testid="grok-replay-name"]').element as HTMLInputElement).value).toBe('Edited policy')
      expect((w.get('[data-testid="grok-replay-threshold"]').element as HTMLInputElement).value).toBe('7')
      expect(w.get('[data-testid="grok-replay-toggle"]').attributes('aria-checked')).toBe('false')
    } finally { w.unmount() }
  })

  it('blocks saving invalid disabled rules and uses legacy defaults when settings are absent', async () => {
    list.mockResolvedValue({ items: [{ ...group(), grok_forbidden_replay_config: undefined }], total: 1, pages: 1 })
    const w = mountView()
    try {
      await flushPromises(); await openEdit(w)
      expect(w.get('[data-testid="grok-replay-toggle"]').attributes('aria-checked')).toBe('true')
      expect((w.get('[data-testid="grok-replay-threshold"]').element as HTMLInputElement).value).toBe('1')
      await w.get('[data-testid="grok-replay-toggle"]').trigger('click')
      await w.get('[data-testid="grok-replay-threshold"]').setValue('0')
      await w.get('#edit-group-form').trigger('submit'); await flushPromises()
      expect(update).not.toHaveBeenCalled()
      expect(w.get('[role="alert"]').text()).toContain('thresholdError')
    } finally { w.unmount() }
  })

  it.each([false, true])('sends normalized text while keeping saved data isolated (simple mode %s)', async simple => {
    mode.simple = simple
    const saved = group()
    saved.grok_forbidden_replay_config.rules[0]!.id = ' saved '
    list.mockResolvedValue({ items: [saved], total: 1, pages: 1 })
    const w = mountView()
    try {
      await flushPromises(); await openEdit(w)
      await w.get('[data-testid="grok-replay-name"]').setValue(' Edited policy ')
      await w.get('[data-testid="grok-replay-keywords"]').setValue(' Policy\npolicy\n DENIED \n ΟΣ ')
      await w.get('#edit-group-form').trigger('submit'); await flushPromises()
      expect(update).toHaveBeenCalledWith(42, expect.objectContaining({ grok_forbidden_replay_config: expect.objectContaining({
        rules: [expect.objectContaining({ id: 'saved', name: 'Edited policy', keywords: ['Policy', 'policy', 'DENIED', 'ΟΣ'] })],
      }) }))
      update.mock.calls[0]![1].grok_forbidden_replay_config.rules[0].keywords.push('new')
      expect(saved.grok_forbidden_replay_config.rules[0]).toMatchObject({ id: ' saved ', name: 'Saved policy', keywords: ['policy'] })
    } finally { w.unmount() }
  })

  it.each([false, true])('omits the setting from other platforms (simple mode %s)', async simple => {
    mode.simple = simple
    list.mockResolvedValue({ items: [{ ...group(), platform: 'anthropic' }], total: 1, pages: 1 })
    const w = mountView()
    try {
      await flushPromises(); await openEdit(w)
      expect(w.find('[data-testid="group-grok-replay"]').exists()).toBe(false)
      await w.get('#edit-group-form').trigger('submit'); await flushPromises()
      expect(update).toHaveBeenCalledTimes(1)
      expect(update.mock.calls[0]![1]).not.toHaveProperty('grok_forbidden_replay_config')
      await w.get('[data-tour="groups-create-btn"]').trigger('click'); await flushPromises()
      await w.get('#create-group-form input').setValue('New Claude')
      await w.get('#create-group-form').trigger('submit'); await flushPromises()
      expect(create).toHaveBeenCalledTimes(1)
      expect(create.mock.calls[0]![0]).not.toHaveProperty('grok_forbidden_replay_config')
    } finally { w.unmount() }
  })

  it.each([false, true])('creates Grok groups and resets the draft when reopening create (simple mode %s)', async simple => {
    mode.simple = simple
    const w = mountView()
    try {
      await flushPromises(); await w.get('[data-tour="groups-create-btn"]').trigger('click'); await flushPromises()
      expect(w.find('[data-testid="group-grok-replay"]').exists()).toBe(false)
      w.findAllComponents(Select).find(item => item.attributes('data-tour') === 'group-form-platform')!.vm.$emit('update:modelValue', 'grok')
      await w.vm.$nextTick()
      await w.get('#create-group-form input').setValue('New Grok')
      expect(w.get('[data-testid="grok-replay-toggle"]').attributes('aria-checked')).toBe('true')
      await w.get('[data-testid="grok-replay-toggle"]').trigger('click')
      await w.get('#create-group-form').trigger('submit'); await flushPromises()
      expect(create).toHaveBeenCalledWith(expect.objectContaining({ grok_forbidden_replay_config: {
        enabled: false, rules: [{ id: 'default', name: '', enabled: true, error_match: 'all', keywords: [], request_match: 'exact', threshold: 1, window_seconds: 60, cooldown_seconds: 60 }],
      } }))
      await w.get('[data-tour="groups-create-btn"]').trigger('click'); await flushPromises()
      w.findAllComponents(Select).find(item => item.attributes('data-tour') === 'group-form-platform')!.vm.$emit('update:modelValue', 'grok')
      await w.vm.$nextTick()
      expect(w.get('[data-testid="grok-replay-toggle"]').attributes('aria-checked')).toBe('true')
    } finally { w.unmount() }
  })
})

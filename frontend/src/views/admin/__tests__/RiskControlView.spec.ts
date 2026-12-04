import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { DOMWrapper, VueWrapper } from '@vue/test-utils'

import RiskControlView from '../RiskControlView.vue'
import type { ContentModerationAPIKeyStatus, ContentModerationConfig, ContentModerationLog, ContentModerationLogInput, UpdateContentModerationConfig } from '@/api/admin/riskControl'

const {
  getConfig,
  updateConfig,
  searchAccounts,
  getStatus,
  listLogs,
  getLogInput,
  getGroups,
  getProxies,
  testAPIKeys,
  showError,
  showSuccess,
} = vi.hoisted(() => ({
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
  searchAccounts: vi.fn(),
  getStatus: vi.fn(),
  listLogs: vi.fn(),
  getLogInput: vi.fn(),
  getGroups: vi.fn(),
  getProxies: vi.fn(),
  testAPIKeys: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    riskControl: {
      getConfig,
      updateConfig,
      searchAccounts,
      getStatus,
      listLogs,
      getLogInput,
      testAPIKeys,
      deleteFlaggedHash: vi.fn(),
      clearFlaggedHashes: vi.fn(),
      unbanUser: vi.fn(),
    },
    groups: {
      getAll: getGroups,
    },
    proxies: {
      getAll: getProxies,
    },
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/utils/apiError', () => ({
  extractApiErrorMessage: (_err: unknown, fallback: string) => fallback,
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string | number>) => {
        if (key === 'admin.riskControl.preBlockAPIKeyLoadSummary') {
          return `同步并发 ${params?.active} / 可用 Key ${params?.available}，累计 ${params?.total} 次，worker：${params?.workerActive} / ${params?.workerTotal}`
        }
        return key.replace(/\{(\w+)\}/g, (_, token) => String(params?.[token] ?? `{${token}}`))
      },
    }),
  }
})

const baseConfig = (): ContentModerationConfig => ({
  enabled: true,
  mode: 'pre_block',
  base_url: 'https://api.openai.com',
  model: 'omni-moderation-latest',
  proxy_id: null,
  api_key_configured: false,
  api_key_masked: '',
  api_key_count: 0,
  api_key_masks: [],
  api_key_statuses: [],
  timeout_ms: 3000,
  sample_rate: 100,
  excluded_account_ids: [],
  excluded_accounts: [],
  all_groups: true,
  group_ids: [],
  record_non_hits: false,
  worker_count: 4,
  queue_size: 32768,
  block_status: 403,
  block_message: '内容审计命中风险规则，请调整输入后重试',
  email_on_hit: true,
  auto_ban_enabled: true,
  ban_threshold: 10,
  violation_window_hours: 720,
  retry_count: 2,
  hit_retention_days: 180,
  non_hit_retention_days: 3,
  pre_hash_check_enabled: false,
  blocked_keywords: [],
  keyword_blocking_mode: 'keyword_and_api',
  thresholds: {
    harassment: 0.98,
    sexual: 0.65,
  },
  model_filter: {
    type: 'all',
    models: [],
  },
})

const runtimeStatus = () => ({
  enabled: true,
  risk_control_enabled: true,
  mode: 'pre_block',
  worker_count: 4,
  max_workers: 32,
  active_workers: 0,
  idle_workers: 4,
  queue_size: 32768,
  queue_length: 0,
  queue_usage_percent: 0,
  enqueued: 0,
  dropped: 0,
  processed: 0,
  errors: 0,
  pre_block_active: 0,
  pre_block_checked: 0,
  pre_block_allowed: 0,
  pre_block_blocked: 0,
  pre_block_errors: 0,
  pre_block_avg_latency_ms: 0,
  pre_block_api_key_active: 0,
  pre_block_api_key_available_count: 0,
  pre_block_api_key_total_calls: 0,
  pre_block_api_key_loads: [],
  api_key_statuses: [],
  flagged_hash_count: 0,
  last_cleanup_deleted_hit: 0,
  last_cleanup_deleted_non_hit: 0,
})

const AppLayoutStub = { template: '<div><slot /></div>' }
const BaseDialogStub = defineComponent({
  props: {
    show: {
      type: Boolean,
      default: false,
    },
  },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
})
const ModelWhitelistSelectorStub = defineComponent({
  props: {
    modelValue: {
      type: Array,
      default: () => [],
    },
  },
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    const onInput = (event: Event) => {
      const value = (event.target as HTMLInputElement).value
      emit(
        'update:modelValue',
        value
          .split(/[,\n]/)
          .map((item) => item.trim())
          .filter(Boolean)
      )
    }
    return () =>
      h('input', {
        'data-test': 'model-filter-input',
        value: (props.modelValue as string[]).join('\n'),
        onInput,
      })
  },
})

function findButtonByText(wrapper: VueWrapper, text: string): DOMWrapper<HTMLButtonElement> {
  const button = wrapper.findAll<HTMLButtonElement>('button').find((item) => item.text().includes(text))
  if (!button) {
    throw new Error(`button not found: ${text}`)
  }
  return button
}

function deferredInput() {
  let resolve!: (value: ContentModerationLogInput) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<ContentModerationLogInput>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise
    reject = rejectPromise
  })
  return { promise, resolve, reject }
}

function inputLog(overrides: Partial<ContentModerationLog> = {}): ContentModerationLog {
  return {
    id: 41, request_id: 'req-full-input', user_id: 100, user_email: 'reader@example.com',
    api_key_id: 9, api_key_name: 'key', group_id: 7, group_name: 'audit-group',
    endpoint: '/v1/chat/completions', provider: 'openai', model: 'gpt-5.5', mode: 'pre_block',
    action: 'blocked', flagged: true, highest_category: 'violence', highest_score: 0.99,
    matched_keyword: 'matched-token', category_scores: { violence: 0.99 }, threshold_snapshot: { violence: 0.95 },
    input_excerpt: 'Summary for request 41', upstream_latency_ms: 25, error: '', violation_count: 1,
    auto_banned: false, email_sent: false, user_status: 'active', queue_delay_ms: 2,
    created_at: '2026-12-04T00:00:00Z',
    engine_meta: { engine: 'typesafe', model: 'jev-latest', rules_version: 'rules-2026', skipped_images: 2 },
    ...overrides,
  }
}

async function mountInputLogs(rows: ContentModerationLog[] = [inputLog()]) {
  listLogs.mockResolvedValue({ items: rows, total: rows.length, page: 1, page_size: 20, pages: 1 })
  const wrapper = mount(RiskControlView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true,
        Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true,
      },
    },
  })
  await flushPromises()
  return wrapper
}

describe('admin RiskControlView', () => {
  beforeEach(() => {
    getConfig.mockReset()
    updateConfig.mockReset()
    searchAccounts.mockReset()
    getStatus.mockReset()
    listLogs.mockReset()
    getLogInput.mockReset()
    getGroups.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    testAPIKeys.mockReset()

    getConfig.mockResolvedValue(baseConfig())
    getStatus.mockResolvedValue(runtimeStatus())
    listLogs.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
    getLogInput.mockResolvedValue({ id: 41, input_content: null })
    getGroups.mockResolvedValue([])
    getProxies.mockResolvedValue([])
    updateConfig.mockImplementation(async (payload: UpdateContentModerationConfig) => ({
      ...baseConfig(),
      ...payload,
      model_filter: payload.model_filter ?? baseConfig().model_filter,
      api_key_configured: false,
      api_key_masked: '',
      api_key_count: 0,
      api_key_masks: [],
      api_key_statuses: [],
    }))
  })

  describe('full request input detail', () => {
    it('loads only on open and preserves the entire backend-formatted request including long tails, system, history and tools', async () => {
      const pending = deferredInput()
      getLogInput.mockReturnValue(pending.promise)
      const request = {
        model: 'gpt-5.5',
        messages: [
          { role: 'system', content: 'SYSTEM_INSTRUCTION' },
          { role: 'user', content: 'HISTORY_FIRST_TURN' },
          { role: 'assistant', tool_calls: [{ id: 'call-1', type: 'function', function: { name: 'lookup', arguments: '{"query":"HISTORIC_TOOL_ARGUMENT"}' } }] },
          { role: 'tool', tool_call_id: 'call-1', content: 'HISTORIC_TOOL_RESULT' },
          { role: 'user', content: `${'长'.repeat(14000)}REQUEST_TAIL_BEYOND_EXCERPT` },
        ],
        tools: [{ type: 'function', function: { name: 'lookup', description: 'TOOL_DEFINITION', parameters: { type: 'object', properties: { query: { type: 'string' } } } } }],
      }
      const input = JSON.stringify(request, null, 2)
      const wrapper = await mountInputLogs()
      expect(getLogInput).not.toHaveBeenCalled()
      expect(wrapper.text()).toContain('Summary for request 41')
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')

      expect(getLogInput).toHaveBeenCalledTimes(1)
      expect(getLogInput).toHaveBeenCalledWith(41)
      expect(wrapper.get('[data-test="input-detail-loading"]').text()).toContain('admin.riskControl.inputDetailLoading')
      expect(wrapper.find('pre').exists()).toBe(false)
      const dialog = wrapper.findAllComponents(BaseDialogStub).find((item) => item.props('show'))!
      expect(dialog.text()).toContain('reader@example.com')
      expect(dialog.text()).toContain('/v1/chat/completions')
      expect(dialog.text()).toContain('audit-group')
      expect(dialog.text()).toContain('matched-token')
      expect(dialog.text()).toContain('violence')
      expect(dialog.get('[data-test="audit-engine-meta"]').text()).toContain('TypeSafe AI · jev-latest · rules-2026')

      pending.resolve({ id: 41, input_content: input })
      await flushPromises()
      expect(wrapper.find('[data-test="input-detail-loading"]').exists()).toBe(false)
      expect(wrapper.get('pre').element.textContent).toBe(input)
      expect(wrapper.find('[data-test="input-detail-legacy"]').exists()).toBe(false)
      expect(findButtonByText(wrapper, 'Summary for request 41').text()).not.toContain('REQUEST_TAIL_BEYOND_EXCERPT')
      wrapper.unmount()
    })

    it.each([
      ['backend-formatted', '{\n  "id": 9007199254740993,\n  "precise_decimal": 0.123456789012345678901234567890,\n  "exponent": 1e+040\n}'],
      ['compact', '{"id":9007199254740993,"precise_decimal":0.123456789012345678901234567890,"exponent":1e+040}'],
    ])('preserves numeric lexemes and supplied whitespace verbatim in a %s snapshot', async (_format, input) => {
      getLogInput.mockResolvedValue({ id: 41, input_content: input })
      const wrapper = await mountInputLogs()
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe(input)
      wrapper.unmount()
    })

    it('preserves non-JSON whitespace and displays markup as plain text', async () => {
      const input = '  literal input\n<script>window.requestInputExecuted = true</script>\n<img src=x onerror="alert(1)">\n  '
      getLogInput.mockResolvedValue({ id: 41, input_content: input })
      const wrapper = await mountInputLogs()
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe(input)
      expect(wrapper.get('pre').find('script, img').exists()).toBe(false)
      wrapper.unmount()
    })

    it.each(['null', 'false', '0', '""'])('renders valid JSON %s as available content', async (input) => {
      getLogInput.mockResolvedValue({ id: 41, input_content: input })
      const wrapper = await mountInputLogs()
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe(input)
      expect(wrapper.find('[data-test="input-detail-legacy"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it('labels legacy null content as a historic summary and falls back to the excerpt', async () => {
      const wrapper = await mountInputLogs()
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await flushPromises()
      expect(wrapper.get('[data-test="input-detail-legacy"]').text()).toBe('admin.riskControl.inputDetailLegacy')
      expect(wrapper.get('pre').element.textContent).toBe('Summary for request 41')
      wrapper.unmount()
    })

    it('preserves an empty recorded body without substituting the excerpt or upstream error', async () => {
      getLogInput.mockResolvedValue({ id: 41, input_content: '' })
      const wrapper = await mountInputLogs([inputLog({ error: 'UPSTREAM_ERROR_IS_NOT_INPUT' })])
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('')
      expect(wrapper.find('[data-test="input-detail-legacy"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it('shows a clear failure and retries the selected request without treating failure as legacy data', async () => {
      const retry = deferredInput()
      getLogInput.mockRejectedValueOnce(new Error('offline')).mockReturnValueOnce(retry.promise)
      const wrapper = await mountInputLogs()
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toContain('admin.riskControl.inputDetailFailed')
      expect(wrapper.find('[data-test="input-detail-legacy"]').exists()).toBe(false)
      expect(wrapper.find('pre').exists()).toBe(false)

      await findButtonByText(wrapper, 'admin.riskControl.inputDetailRetry').trigger('click')
      expect(getLogInput).toHaveBeenNthCalledWith(2, 41)
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(wrapper.get('[data-test="input-detail-loading"]').exists()).toBe(true)
      retry.resolve({ id: 41, input_content: 'COMPLETE_RETRIED_INPUT' })
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('COMPLETE_RETRIED_INPUT')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it.each(['success', 'failure'] as const)('ignores an old %s while a newly selected row is loading', async (outcome) => {
      const first = deferredInput()
      const second = deferredInput()
      getLogInput.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
      const wrapper = await mountInputLogs([inputLog(), inputLog({ id: 42, input_excerpt: 'Summary for request 42' })])
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await findButtonByText(wrapper, 'Summary for request 42').trigger('click')
      expect(getLogInput).toHaveBeenNthCalledWith(2, 42)

      if (outcome === 'success') first.resolve({ id: 41, input_content: 'STALE_FIRST_INPUT' })
      else first.reject(new Error('stale request failure'))
      await flushPromises()
      expect(wrapper.get('[data-test="input-detail-loading"]').exists()).toBe(true)
      expect(wrapper.find('pre').exists()).toBe(false)
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)

      second.resolve({ id: 42, input_content: 'CURRENT_SECOND_INPUT' })
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('CURRENT_SECOND_INPUT')
      wrapper.unmount()
    })

    it.each(['success', 'failure'] as const)('ignores an old %s after the new row has finished loading', async (outcome) => {
      const first = deferredInput()
      getLogInput.mockReturnValueOnce(first.promise).mockResolvedValueOnce({ id: 42, input_content: 'CURRENT_SECOND_INPUT' })
      const wrapper = await mountInputLogs([inputLog(), inputLog({ id: 42, input_excerpt: 'Summary for request 42' })])
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await findButtonByText(wrapper, 'Summary for request 42').trigger('click')
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('CURRENT_SECOND_INPUT')

      if (outcome === 'success') first.resolve({ id: 41, input_content: 'STALE_FIRST_INPUT' })
      else first.reject(new Error('stale request failure'))
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('CURRENT_SECOND_INPUT')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it.each(['success', 'failure'] as const)('ignores a pending %s after the dialog closes', async (outcome) => {
      const pending = deferredInput()
      getLogInput.mockReturnValue(pending.promise)
      const wrapper = await mountInputLogs()
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      expect(getLogInput).toHaveBeenCalledWith(41)
      const dialog = wrapper.findAllComponents(BaseDialogStub).find((item) => item.props('show'))!
      dialog.vm.$emit('close')
      await flushPromises()

      if (outcome === 'success') pending.resolve({ id: 41, input_content: 'CLOSED_DIALOG_INPUT' })
      else pending.reject(new Error('closed request failure'))
      await flushPromises()
      expect(wrapper.findAllComponents(BaseDialogStub).every((item) => !item.props('show'))).toBe(true)
      expect(wrapper.find('pre').exists()).toBe(false)
      expect(showError).not.toHaveBeenCalled()
      wrapper.unmount()
    })

    it.each(['success', 'failure'] as const)('ignores a pending %s from an earlier opening of the same row', async (outcome) => {
      const first = deferredInput()
      const reopened = deferredInput()
      getLogInput.mockReturnValueOnce(first.promise).mockReturnValueOnce(reopened.promise)
      const wrapper = await mountInputLogs()
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await findButtonByText(wrapper, 'common.close').trigger('click')
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      expect(getLogInput).toHaveBeenNthCalledWith(2, 41)

      if (outcome === 'success') first.resolve({ id: 41, input_content: 'STALE_OPENING_INPUT' })
      else first.reject(new Error('stale opening failure'))
      await flushPromises()
      expect(wrapper.get('[data-test="input-detail-loading"]').exists()).toBe(true)
      expect(wrapper.find('pre').exists()).toBe(false)
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)

      reopened.resolve({ id: 41, input_content: 'REOPENED_INPUT' })
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('REOPENED_INPUT')
      wrapper.unmount()
    })

    it('clears previously loaded content when a different row opens', async () => {
      const second = deferredInput()
      getLogInput.mockResolvedValueOnce({ id: 41, input_content: 'FIRST_LOADED_INPUT' }).mockReturnValueOnce(second.promise)
      const wrapper = await mountInputLogs([inputLog(), inputLog({ id: 42, input_excerpt: 'Summary for request 42' })])
      await findButtonByText(wrapper, 'Summary for request 41').trigger('click')
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('FIRST_LOADED_INPUT')
      await findButtonByText(wrapper, 'Summary for request 42').trigger('click')
      expect(wrapper.find('pre').exists()).toBe(false)
      expect(wrapper.get('[data-test="input-detail-loading"]').exists()).toBe(true)
      second.resolve({ id: 42, input_content: null })
      await flushPromises()
      expect(wrapper.get('pre').element.textContent).toBe('Summary for request 42')
      wrapper.unmount()
    })
  })

  it.each(['openai', 'typesafe'] as const)('shows the selected draft engine keys while %s remains active', async (activeEngine) => {
    const openaiKey: ContentModerationAPIKeyStatus = {
      index: 1, key_hash: 'openai-hash', masked: '********oa01', status: 'frozen',
      failure_count: 1, success_count: 0, last_error: '', last_latency_ms: 100,
      last_http_status: 429, last_tested: false, configured: true,
    }
    const typesafeKey: ContentModerationAPIKeyStatus = { ...openaiKey, key_hash: 'typesafe-hash', masked: '********ts02', status: 'ok', failure_count: 0, success_count: 1, last_http_status: 200 }
    const profiles = {
      openai: { ...baseConfig(), engine: 'openai' as const, api_key_configured: true, api_key_count: 1, api_key_statuses: [openaiKey] },
      typesafe: { ...baseConfig(), engine: 'typesafe' as const, api_key_configured: true, api_key_count: 1, api_key_statuses: [typesafeKey] },
    }
    const otherEngine = activeEngine === 'openai' ? 'typesafe' : 'openai'
    getConfig.mockResolvedValue({ ...profiles[activeEngine], engine_configs: profiles })
    getStatus.mockResolvedValue({ ...runtimeStatus(), engine: activeEngine, api_key_statuses: profiles[activeEngine].api_key_statuses })
    const wrapper = mount(RiskControlView, { global: { stubs: { AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true, Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true } } })
    await flushPromises()
    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    const engine = () => wrapper.findComponent('[data-test="audit-engine-select"]')
    const keyPanel = () => wrapper.get('[data-test="audit-key-statuses"]')
    expect(keyPanel().text()).toContain(profiles[activeEngine].api_key_statuses[0].masked)
    engine().vm.$emit('update:modelValue', otherEngine)
    await flushPromises()
    expect(keyPanel().text()).toContain(profiles[otherEngine].api_key_statuses[0].masked)
    expect(keyPanel().text()).not.toContain(profiles[activeEngine].api_key_statuses[0].masked)
    expect(keyPanel().text()).toContain(otherEngine === 'openai' ? 'admin.riskControl.apiKeyStatusFrozen' : 'admin.riskControl.apiKeyStatusOk')
    await findButtonByText(wrapper, 'admin.riskControl.refreshStatus').trigger('click')
    await flushPromises()
    expect(keyPanel().text()).toContain(profiles[otherEngine].api_key_statuses[0].masked)
    expect(keyPanel().text()).not.toContain(profiles[activeEngine].api_key_statuses[0].masked)
    engine().vm.$emit('update:modelValue', activeEngine)
    await flushPromises()
    expect(keyPanel().text()).toContain(profiles[activeEngine].api_key_statuses[0].masked)
    expect(keyPanel().text()).not.toContain(profiles[otherEngine].api_key_statuses[0].masked)
    expect(updateConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('renders image safety rejections as log-only hits, not audit errors', async () => {
    const row: ContentModerationLog = {
      engine_meta: null, id: 1, request_id: 'req-1', user_id: 100, user_email: 'u@example.com',
      api_key_id: 9, api_key_name: 'key', group_id: 7, group_name: 'img', endpoint: '/v1/images/generations',
      provider: 'openai', model: 'gpt-image-2', mode: 'risk_control_log_only', action: 'image_safety', flagged: true,
      highest_category: 'image_safety', highest_score: 1, matched_keyword: '', category_scores: {}, threshold_snapshot: {},
      input_excerpt: 'draw something', upstream_latency_ms: null,
      error: 'upstream_status=400\nYour request was rejected by the safety system.',
      violation_count: 0, auto_banned: false, email_sent: false, user_status: 'active', queue_delay_ms: null,
      created_at: '2026-11-27T00:00:00Z',
    }
    listLogs.mockResolvedValue({ items: [row], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = mount(RiskControlView, { global: { stubs: { AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true, Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true } } })
    await flushPromises()

    const badge = wrapper.findAll('span.rounded-md').find((el) => el.text() === 'admin.riskControl.action.imageSafety')
    expect(badge).toBeDefined()
    expect(badge!.classes()).toContain('bg-pink-100')
    expect(badge!.classes()).not.toContain('bg-amber-100')
  })

  it('shows an empty key panel for an unconfigured draft engine', async () => {
    getStatus.mockResolvedValue({ ...runtimeStatus(), api_key_statuses: [{ masked: '********oa01', configured: true, status: 'ok' }] })
    const wrapper = mount(RiskControlView, { global: { stubs: { AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true, Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true } } })
    await flushPromises()
    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    wrapper.findComponent('[data-test="audit-engine-select"]').vm.$emit('update:modelValue', 'typesafe')
    await flushPromises()
    expect(wrapper.get('[data-test="audit-key-statuses"]').text()).toContain('admin.riskControl.apiKeyHealthEmpty')
    expect(wrapper.get('[data-test="audit-key-statuses"]').text()).not.toContain('********oa01')
    expect(updateConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('preserves both engine drafts and saves thresholds independently', async () => {
    const wrapper = mount(RiskControlView, { global: { stubs: { AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true, Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true } } })
    await flushPromises()
    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await wrapper.get('[data-test="audit-base-url"]').setValue('https://openai-edited.example')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.riskThresholds').trigger('click')
    await wrapper.get('[data-test="risk-threshold-sexual"]').setValue('73')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.basic').trigger('click')
    const engine = () => wrapper.findComponent('[data-test="audit-engine-select"]')
    engine().vm.$emit('update:modelValue', 'typesafe')
    await flushPromises()
    expect((wrapper.get('[data-test="audit-model"]').element as HTMLInputElement).value).toBe('jev-latest')
    await wrapper.get('[data-test="audit-base-url"]').setValue('https://typesafe-edited.example')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.riskThresholds').trigger('click')
    expect((wrapper.get('[data-test="risk-threshold-sexual"]').element as HTMLInputElement).value).toBe('65')
    await wrapper.get('[data-test="risk-threshold-sexual"]').setValue('91')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.basic').trigger('click')
    engine().vm.$emit('update:modelValue', 'openai')
    await flushPromises()
    expect((wrapper.get('[data-test="audit-base-url"]').element as HTMLInputElement).value).toBe('https://openai-edited.example')
    await findButtonByText(wrapper, 'admin.riskControl.saveConfig').trigger('click')
    await flushPromises()
    expect(updateConfig).toHaveBeenCalledWith(expect.objectContaining({ engine: 'openai', engine_configs: {
      openai: expect.objectContaining({ base_url: 'https://openai-edited.example', thresholds: expect.objectContaining({ sexual: 0.73 }) }),
      typesafe: expect.objectContaining({ base_url: 'https://typesafe-edited.example', thresholds: expect.objectContaining({ sexual: 0.91 }) }),
    } }))
    expect(showError).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('tests the draft engine without switching the active engine', async () => {
    testAPIKeys.mockResolvedValue({ items: [{ status: 'ok', configured: false }], image_count: 0 })
    const wrapper = mount(RiskControlView, { global: { stubs: { AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true, Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true } } })
    await flushPromises()
    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    wrapper.findComponent('[data-test="audit-engine-select"]').vm.$emit('update:modelValue', 'typesafe')
    await flushPromises()
    await wrapper.get('textarea[autocomplete="new-password"]').setValue('test-only-key')
    await findButtonByText(wrapper, 'admin.riskControl.testInputApiKeys').trigger('click')
    await flushPromises()
    expect(testAPIKeys).toHaveBeenCalledWith(expect.objectContaining({ engine: 'typesafe', api_keys: ['test-only-key'], model: 'jev-latest', thresholds: expect.objectContaining({ sexual: 0.65 }) }))
    expect(updateConfig).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="active-audit-engine"]').text()).not.toContain('TypeSafe AI')
    wrapper.unmount()
  })

  it.each(['openai', 'typesafe'] as const)('restores the shared defaults for %s without replacing saved thresholds on load', async (engine) => {
    getConfig.mockResolvedValue({ ...baseConfig(), engine, thresholds: { sexual: 0.8, harassment: 0.8 } })
    const wrapper = mount(RiskControlView, { global: { stubs: { AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true, Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true } } })
    await flushPromises()
    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.riskThresholds').trigger('click')
    expect((wrapper.get('[data-test="risk-threshold-sexual"]').element as HTMLInputElement).value).toBe('80')
    await findButtonByText(wrapper, 'admin.riskControl.riskThresholdReset').trigger('click')
    const defaults = {
      harassment: 98, 'harassment/threatening': 90, hate: 65, 'hate/threatening': 65,
      illicit: 95, 'illicit/violent': 95, 'self-harm': 65, 'self-harm/intent': 85,
      'self-harm/instructions': 65, sexual: 65, 'sexual/minors': 65, violence: 95, 'violence/graphic': 95,
    }
    for (const [category, value] of Object.entries(defaults)) {
      expect((wrapper.get(`[data-test="risk-threshold-${category}"]`).element as HTMLInputElement).value).toBe(String(value))
    }
    if (engine === 'typesafe') expect(wrapper.text()).toContain('admin.riskControl.typeSafeThresholds')
    expect(updateConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('saves the selected model filter mode and models', async () => {
    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.scope').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.modelFilterInclude').trigger('click')
    await wrapper.get('[data-test="model-filter-input"]').setValue('gpt-5.5, gpt-5.4')
    await findButtonByText(wrapper, 'admin.riskControl.saveConfig').trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith(expect.objectContaining({
      model_filter: {
        type: 'include',
        models: ['gpt-5.5', 'gpt-5.4'],
      },
    }))
    expect(showError).not.toHaveBeenCalled()
  })

  it('submits edited risk control thresholds when saving moderation config', async () => {
    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.riskThresholds').trigger('click')
    await wrapper.get('[data-test="risk-threshold-sexual"]').setValue('72')
    await wrapper.get('[data-test="risk-threshold-harassment"]').setValue('99')
    await findButtonByText(wrapper, 'admin.riskControl.saveConfig').trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith(expect.objectContaining({
      thresholds: expect.objectContaining({
        sexual: 0.72,
        harassment: 0.99,
      }),
    }))
    expect(showError).not.toHaveBeenCalled()
  })

  it('describes worker runtime as async audit and pre-block record processing', async () => {
    getStatus.mockResolvedValue({
      ...runtimeStatus(),
      mode: 'observe',
      processed: 12,
      queue_length: 2,
    })

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('admin.riskControl.workerStatusHint')
    expect(wrapper.text()).not.toContain('admin.riskControl.preBlockSyncStatus')
    expect(wrapper.text()).toContain('admin.riskControl.records')
    expect(wrapper.text()).toContain('12')
    expect(wrapper.text()).toContain('2 / 32,768')
  })

  it('shows pre-block synchronous moderation metrics separately from worker queue', async () => {
    getStatus.mockResolvedValue({
      ...runtimeStatus(),
      pre_block_active: 2,
      pre_block_checked: 128,
      pre_block_allowed: 120,
      pre_block_blocked: 8,
      pre_block_errors: 1,
      pre_block_avg_latency_ms: 86,
      pre_block_api_key_active: 2,
      pre_block_api_key_available_count: 2,
      pre_block_api_key_total_calls: 128,
      active_workers: 3,
      worker_count: 7,
      pre_block_api_key_loads: [
        {
          index: 0,
          key_hash: 'hash-one',
          masked: 'sk-...one',
          status: 'ok',
          active: 1,
          total: 72,
          success: 70,
          errors: 2,
          avg_latency_ms: 84,
          last_latency_ms: 80,
          last_http_status: 200,
        },
        {
          index: 1,
          key_hash: 'hash-two',
          masked: 'sk-...two',
          status: 'ok',
          active: 1,
          total: 56,
          success: 56,
          errors: 0,
          avg_latency_ms: 90,
          last_latency_ms: 92,
          last_http_status: 200,
        },
      ],
    })

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('admin.riskControl.preBlockSyncStatus')
    expect(wrapper.text()).toContain('admin.riskControl.preBlockSyncHint')
    expect(wrapper.text()).not.toContain('admin.riskControl.workerStatus')
    expect(wrapper.text()).toContain('admin.riskControl.records')
    expect(wrapper.text()).toContain('128')
    expect(wrapper.text()).toContain('120')
    expect(wrapper.text()).toContain('8')
    expect(wrapper.text()).toContain('86 ms')
    expect(wrapper.text()).toContain('admin.riskControl.preBlockAPIKeyLoad')
    expect(wrapper.text()).toContain('sk-...one')
    expect(wrapper.text()).toContain('sk-...two')
    expect(wrapper.text()).toContain('72')
    expect(wrapper.text()).toContain('56')
    expect(wrapper.text()).toContain('同步并发 2 / 可用 Key 2，累计 128 次，worker：3 / 7')

    const runtimeCards = wrapper.get('[data-test="pre-block-runtime-cards"]')
    const syncCard = wrapper.get('[data-test="pre-block-sync-card"]')
    const apiKeyLoadCard = wrapper.get('[data-test="pre-block-api-key-load-card"]')

    expect(runtimeCards.classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-1',
      'xl:grid-cols-[minmax(0,520px)_minmax(0,1fr)]',
    ]))
    expect(syncCard.element.parentElement).toBe(runtimeCards.element)
    expect(apiKeyLoadCard.element.parentElement).toBe(runtimeCards.element)
    expect(syncCard.classes()).toContain('card')
    expect(apiKeyLoadCard.classes()).toContain('card')
    expect(syncCard.get('h2').text()).toBe('admin.riskControl.preBlockSyncStatus')
    expect(syncCard.text()).toContain('admin.riskControl.preBlockSyncHint')
    expect(apiKeyLoadCard.get('h2').text()).toBe('admin.riskControl.preBlockAPIKeyLoad')
    expect(apiKeyLoadCard.text()).toContain('admin.riskControl.preBlockAPIKeyLoadHint')
    expect(wrapper.get('[data-test="pre-block-api-key-load-list"]').classes()).toEqual(expect.arrayContaining([
      'max-h-[280px]',
      'overflow-y-auto',
    ]))
  })

  it('loads and saves excluded_account_ids under scope settings', async () => {
    getConfig.mockResolvedValue({
      ...baseConfig(),
      all_groups: false,
      group_ids: [1, 2],
      excluded_account_ids: [101],
      excluded_accounts: [
        { id: 101, name: 'Anthropic-OAuth-1', platform: 'anthropic', type: 'oauth' },
      ],
    })
    searchAccounts.mockResolvedValue([
      { id: 101, name: 'Anthropic-OAuth-1', platform: 'anthropic', type: 'oauth' },
      { id: 202, name: 'OpenAI-APIKey-2', platform: 'openai', type: 'apikey' },
    ])
    updateConfig.mockImplementation(async (payload: UpdateContentModerationConfig) => ({
      ...baseConfig(),
      all_groups: payload.all_groups ?? false,
      group_ids: payload.group_ids ?? [],
      excluded_account_ids: payload.excluded_account_ids ?? [],
      excluded_accounts: [
        { id: 101, name: 'Anthropic-OAuth-1', platform: 'anthropic', type: 'oauth' },
        { id: 202, name: 'OpenAI-APIKey-2', platform: 'openai', type: 'apikey' },
      ],
    }))

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()
    expect(wrapper.get('[data-test="excluded-accounts-overview"]').text()).toContain('Anthropic-OAuth-1')

    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.scope').trigger('click')

    const searchInput = wrapper.get('[data-test="excluded-account-search"]')
    await searchInput.trigger('focus')
    await flushPromises()

    expect(searchAccounts).toHaveBeenCalledWith({
      search: undefined,
      all_groups: false,
      group_ids: [1, 2],
      limit: 20,
    })

    await wrapper.get('[data-test="excluded-account-option-202"]').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.saveConfig').trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith(
      expect.objectContaining({
        all_groups: false,
        group_ids: [1, 2],
        excluded_account_ids: [101, 202],
      })
    )
    wrapper.unmount()
  })
})

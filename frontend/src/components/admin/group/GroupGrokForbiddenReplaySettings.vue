<template>
  <fieldset class="rounded-xl border border-gray-200 p-4 dark:border-dark-600" data-testid="group-grok-replay">
    <legend class="px-1 text-sm font-medium text-gray-900 dark:text-gray-100">{{ t(`${base}.title`) }}</legend>
    <div class="flex items-start justify-between gap-3">
      <p class="text-sm leading-6 text-gray-500 dark:text-gray-400">{{ t(`${base}.description`) }}</p>
      <Toggle data-testid="grok-replay-toggle" :aria-label="t(`${base}.enable`)" :model-value="modelValue.enabled" @update:model-value="updateEnabled" />
    </div>
    <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t(`${base}.scopeHint`) }}</p>
    <p class="mt-2 rounded-lg bg-gray-50 px-3 py-2 text-xs leading-5 text-gray-600 dark:bg-dark-800 dark:text-gray-300">{{ t(`${base}.cooldownHint`) }}</p>
    <p v-if="!modelValue.enabled" class="mt-3 text-xs text-gray-500 dark:text-gray-400">{{ t(`${base}.disabledHint`) }}</p>
    <div class="mt-4 space-y-4">
      <section v-for="(rule, index) in modelValue.rules" :key="rule.id" class="space-y-3 rounded-lg border border-gray-200 bg-gray-50/50 p-3 dark:border-dark-600 dark:bg-dark-800/40" data-testid="grok-replay-rule">
        <div class="flex items-center justify-between gap-3">
          <span class="text-sm font-medium text-gray-700 dark:text-gray-200">{{ t(`${base}.ruleNumber`, { number: index + 1 }) }}</span>
          <div class="flex items-center gap-3">
            <Toggle data-testid="grok-replay-rule-toggle" :aria-label="t(`${base}.enableRule`)" :model-value="rule.enabled" @update:model-value="updateRule(index, { enabled: $event })" />
            <button type="button" class="text-sm text-red-600 hover:text-red-700" data-testid="grok-replay-remove-rule" @click="removeRule(index)">{{ t(`${base}.removeRule`) }}</button>
          </div>
        </div>
        <label class="block">
          <span class="input-label">{{ t(`${base}.ruleName`) }}</span>
          <input :value="rule.name" type="text" class="input" data-testid="grok-replay-name" @input="updateRule(index, { name: ($event.target as HTMLInputElement).value })" />
        </label>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label :for="`${editorId}-${index}-error`" class="input-label">{{ t(`${base}.errorMatch`) }}</label>
            <Select :id="`${editorId}-${index}-error`" :model-value="rule.error_match" :options="errorOptions" :searchable="false" :aria-label="t(`${base}.errorMatch`)" data-testid="grok-replay-error-match" @update:model-value="updateRule(index, { error_match: $event as GroupGrokForbiddenReplayRule['error_match'] })" />
          </div>
          <div>
            <label :for="`${editorId}-${index}-request`" class="input-label">{{ t(`${base}.requestMatch`) }}</label>
            <Select :id="`${editorId}-${index}-request`" :model-value="rule.request_match" :options="requestOptions" :searchable="false" :aria-label="t(`${base}.requestMatch`)" data-testid="grok-replay-request-match" @update:model-value="updateRule(index, { request_match: $event as GroupGrokForbiddenReplayRule['request_match'] })" />
          </div>
        </div>
        <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t(`${base}.requestHint`) }}</p>
        <label v-if="rule.error_match === 'keywords'" class="block">
          <span class="input-label">{{ t(`${base}.keywords`) }}</span>
          <textarea :value="keywordDrafts.get(rule.id) ?? rule.keywords.join('\n')" rows="3" class="input" data-testid="grok-replay-keywords" @input="updateKeywords(index, ($event.target as HTMLTextAreaElement).value)" />
          <span class="mt-1 block text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t(`${base}.keywordsHint`) }}</span>
        </label>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label v-for="field in numericFields" :key="field.key" class="block">
            <span class="input-label">{{ t(`${base}.${field.label}`) }}</span>
            <input :value="rule[field.key]" type="number" min="1" :max="field.max" step="1" class="input" :data-testid="`grok-replay-${field.testId}`" @input="updateRule(index, { [field.key]: Number(($event.target as HTMLInputElement).value) })" />
          </label>
        </div>
      </section>
    </div>
    <p v-if="error" role="alert" class="mt-3 text-sm text-red-600 dark:text-red-400">{{ t(`${base}.${error}`) }}</p>
    <button type="button" class="btn btn-secondary mt-4" :disabled="modelValue.rules.length >= grokForbiddenReplayLimits.rules" data-testid="grok-replay-add-rule" @click="addRule">{{ t(`${base}.addRule`) }}</button>
    <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">{{ t(`${base}.rulesHint`) }}</p>
  </fieldset>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Select from '@/components/common/Select.vue'
import type { GroupGrokForbiddenReplayConfig, GroupGrokForbiddenReplayRule } from '@/types'
import { cloneGroupGrokForbiddenReplay, grokForbiddenReplayLimits, groupGrokForbiddenReplayError } from './groupGrokForbiddenReplay'

const props = defineProps<{ modelValue: GroupGrokForbiddenReplayConfig }>()
const emit = defineEmits<{ 'update:modelValue': [value: GroupGrokForbiddenReplayConfig] }>()
const { t } = useI18n()
const base = 'admin.groups.grokForbiddenReplay'
const editorId = `grok-replay-${useId()}`
const checked = ref(false)
const keywordDrafts = ref(new Map<string, string>())
const error = computed(() => checked.value ? groupGrokForbiddenReplayError(props.modelValue) : null)
const errorOptions = computed(() => ['all', 'content_policy', 'keywords'].map(value => ({ value, label: t(`${base}.error_${value}`) })))
const requestOptions = computed(() => ['exact', 'json'].map(value => ({ value, label: t(`${base}.request_${value}`) })))
const numericFields = [
  { key: 'threshold', label: 'threshold', max: grokForbiddenReplayLimits.threshold, testId: 'threshold' },
  { key: 'window_seconds', label: 'window', max: grokForbiddenReplayLimits.window, testId: 'window' },
  { key: 'cooldown_seconds', label: 'cooldown', max: grokForbiddenReplayLimits.cooldown, testId: 'cooldown' },
] as const

function updateEnabled(enabled: boolean) {
  emit('update:modelValue', { ...cloneGroupGrokForbiddenReplay(props.modelValue), enabled })
}
function updateRule(index: number, values: Partial<GroupGrokForbiddenReplayRule>) {
  const config = cloneGroupGrokForbiddenReplay(props.modelValue)
  config.rules[index] = { ...config.rules[index]!, ...values }
  emit('update:modelValue', config)
}
const parseKeywords = (value: string) => value.split(/\r?\n/).map(keyword => keyword.trim()).filter(Boolean)
function updateKeywords(index: number, value: string) {
  keywordDrafts.value.set(props.modelValue.rules[index]!.id, value)
  updateRule(index, { keywords: parseKeywords(value) })
}
watch(() => props.modelValue, config => {
  for (const [id, draft] of keywordDrafts.value) {
    const rule = config.rules.find(rule => rule.id === id)
    if (!rule || JSON.stringify(parseKeywords(draft)) !== JSON.stringify(rule.keywords)) {
      keywordDrafts.value.delete(id)
    }
  }
})
function addRule() {
  if (props.modelValue.rules.length >= grokForbiddenReplayLimits.rules) return
  const config = cloneGroupGrokForbiddenReplay(props.modelValue)
  let number = 1
  while (config.rules.some(rule => rule.id === `rule-${number}`)) number++
  config.rules.push({ ...cloneGroupGrokForbiddenReplay().rules[0]!, id: `rule-${number}` })
  emit('update:modelValue', config)
}
function removeRule(index: number) {
  const config = cloneGroupGrokForbiddenReplay(props.modelValue)
  config.rules.splice(index, 1)
  emit('update:modelValue', config)
}
function validate() {
  checked.value = true
  return groupGrokForbiddenReplayError(props.modelValue) === null
}
defineExpose({ validate })
</script>

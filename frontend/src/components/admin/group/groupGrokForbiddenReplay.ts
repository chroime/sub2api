import type { GroupGrokForbiddenReplayConfig, GroupGrokForbiddenReplayRule } from '@/types'

export const grokForbiddenReplayLimits = {
  rules: 16, id: 64, name: 128, keywords: 32, keyword: 256,
  threshold: 100, window: 3600, cooldown: 86400,
} as const

/** Missing settings retain the replay protection used before configurable rules. */
export function cloneGroupGrokForbiddenReplay(config?: GroupGrokForbiddenReplayConfig | null): GroupGrokForbiddenReplayConfig {
  if (!config) return { enabled: true, rules: [{
    id: 'default', name: '', enabled: true, error_match: 'all', keywords: [],
    request_match: 'exact', threshold: 1, window_seconds: 60, cooldown_seconds: 60,
  }] }
  return { ...config, rules: config.rules.map(rule => ({ ...rule, keywords: [...rule.keywords] })) }
}

/** Normalize a separate copy for API writes while keeping editable drafts intact. */
export function normalizeGroupGrokForbiddenReplay(config: GroupGrokForbiddenReplayConfig): GroupGrokForbiddenReplayConfig {
  const normalized = cloneGroupGrokForbiddenReplay(config)
  for (const rule of normalized.rules) {
    rule.id = rule.id.trim()
    rule.name = rule.name.trim()
    // Case folding belongs to the server; JavaScript and Go differ for Unicode.
    rule.keywords = [...new Set(rule.keywords.map(keyword => keyword.trim()))]
  }
  return normalized
}

const within = (value: number, maximum: number) => Number.isInteger(value) && value >= 1 && value <= maximum
const length = (value: string) => [...value].length

export function groupGrokForbiddenReplayError(config: GroupGrokForbiddenReplayConfig): string | null {
  if (config.rules.length > grokForbiddenReplayLimits.rules) return 'rulesLimitError'
  const normalized = normalizeGroupGrokForbiddenReplay(config)
  const ids = new Set<string>()
  for (const rule of normalized.rules) {
    if (!rule.id || length(rule.id) > grokForbiddenReplayLimits.id) return 'ruleIdError'
    if (ids.has(rule.id)) return 'duplicateRuleId'
    ids.add(rule.id)
  }
  for (const [index, rule] of normalized.rules.entries()) {
    const error = ruleError(rule, config.rules[index]!.keywords.length)
    if (error) return error
  }
  if (config.enabled && !config.rules.some(rule => rule.enabled)) return 'enabledRuleRequired'
  return null
}

function ruleError(rule: GroupGrokForbiddenReplayRule, keywordCount: number): string | null {
  if (length(rule.name) > grokForbiddenReplayLimits.name) return 'ruleNameError'
  if (!['all', 'content_policy', 'keywords'].includes(rule.error_match)) return 'errorMatchError'
  if (!['exact', 'json'].includes(rule.request_match)) return 'requestMatchError'
  if (!within(rule.threshold, grokForbiddenReplayLimits.threshold)) return 'thresholdError'
  if (!within(rule.window_seconds, grokForbiddenReplayLimits.window)) return 'windowError'
  if (!within(rule.cooldown_seconds, grokForbiddenReplayLimits.cooldown)) return 'cooldownError'
  if (keywordCount > grokForbiddenReplayLimits.keywords || rule.keywords.some(keyword => !keyword || length(keyword) > grokForbiddenReplayLimits.keyword)) return 'keywordsError'
  if (rule.error_match === 'keywords' && !rule.keywords.length) return 'keywordsRequired'
  return null
}

import { describe, expect, it } from 'vitest'
import type { GroupGrokForbiddenReplayConfig } from '@/types'
import {
  cloneGroupGrokForbiddenReplay,
  groupGrokForbiddenReplayError,
  normalizeGroupGrokForbiddenReplay,
} from '../groupGrokForbiddenReplay'

describe('Grok forbidden replay configuration', () => {
  it('uses isolated explicit legacy defaults for missing or null settings', () => {
    const first = cloneGroupGrokForbiddenReplay()
    expect(first).toEqual({ enabled: true, rules: [{
      id: 'default', name: '', enabled: true, error_match: 'all', keywords: [],
      request_match: 'exact', threshold: 1, window_seconds: 60, cooldown_seconds: 60,
    }] })
    first.rules[0]!.keywords.push('changed')
    expect(cloneGroupGrokForbiddenReplay(null).rules[0]!.keywords).toEqual([])
  })

  it('preserves disabled drafts and revision without sharing nested arrays', () => {
    const source = cloneGroupGrokForbiddenReplay()
    source.enabled = false
    source.revision = 'server-revision'
    source.rules[0]!.keywords = ['Policy']
    const draft = cloneGroupGrokForbiddenReplay(source)
    draft.rules[0]!.name = 'Edited'
    draft.rules[0]!.keywords.push('another')
    expect(source.rules[0]!.name).toBe('')
    expect(source.rules[0]!.keywords).toEqual(['Policy'])
    expect(draft).toMatchObject({ enabled: false, revision: 'server-revision' })
  })

  it('allows empty disabled settings but requires an enabled rule when protection is on', () => {
    expect(groupGrokForbiddenReplayError({ enabled: false, rules: [] })).toBeNull()
    expect(groupGrokForbiddenReplayError({ enabled: true, rules: [] })).toBe('enabledRuleRequired')
    const config = cloneGroupGrokForbiddenReplay()
    config.rules[0]!.enabled = false
    expect(groupGrokForbiddenReplayError(config)).toBe('enabledRuleRequired')
  })

  it.each([
    ['id', '', 'ruleIdError'], ['id', 'x'.repeat(65), 'ruleIdError'],
    ['name', 'x'.repeat(129), 'ruleNameError'],
    ['threshold', 0, 'thresholdError'], ['threshold', 101, 'thresholdError'], ['threshold', 1.5, 'thresholdError'],
    ['window_seconds', 0, 'windowError'], ['window_seconds', 3601, 'windowError'],
    ['cooldown_seconds', 0, 'cooldownError'], ['cooldown_seconds', 86401, 'cooldownError'],
    ['error_match', 'regex', 'errorMatchError'], ['request_match', 'loose', 'requestMatchError'],
    ['keywords', [' '], 'keywordsError'], ['keywords', ['x'.repeat(257)], 'keywordsError'],
    ['keywords', Array.from({ length: 33 }, () => 'policy'), 'keywordsError'],
  ])('validates disabled rule %s=%j', (field, value, error) => {
    const config = cloneGroupGrokForbiddenReplay()
    config.enabled = false
    Object.assign(config.rules[0]!, { enabled: false, [field]: value })
    expect(groupGrokForbiddenReplayError(config)).toBe(error)
  })

  it('validates keyword mode, unique IDs and the rule limit', () => {
    const config = cloneGroupGrokForbiddenReplay()
    config.rules[0]!.error_match = 'keywords'
    expect(groupGrokForbiddenReplayError(config)).toBe('keywordsRequired')
    config.rules[0]!.keywords = ['Policy', 'denied']
    expect(groupGrokForbiddenReplayError(config)).toBeNull()
    config.rules.push({ ...config.rules[0]!, keywords: [] })
    expect(groupGrokForbiddenReplayError(config)).toBe('duplicateRuleId')
    const many: GroupGrokForbiddenReplayConfig = { enabled: false, rules: Array.from({ length: 17 }, (_, i) => ({ ...cloneGroupGrokForbiddenReplay().rules[0]!, id: String(i) })) }
    expect(groupGrokForbiddenReplayError(many)).toBe('rulesLimitError')
  })

  it('accepts all numeric boundaries and JSON matching', () => {
    const config = cloneGroupGrokForbiddenReplay()
    Object.assign(config.rules[0]!, { request_match: 'json', threshold: 100, window_seconds: 3600, cooldown_seconds: 86400 })
    expect(groupGrokForbiddenReplayError(config)).toBeNull()
    Object.assign(config.rules[0]!, { threshold: 1, window_seconds: 1, cooldown_seconds: 1 })
    expect(groupGrokForbiddenReplayError(config)).toBeNull()
  })

  it('rejects IDs that collide after trimming, including disabled drafts', () => {
    const config = cloneGroupGrokForbiddenReplay()
    config.enabled = false
    config.rules.push({ ...config.rules[0]!, id: ' default ', keywords: [] })
    expect(groupGrokForbiddenReplayError(config)).toBe('duplicateRuleId')
  })

  it('applies character limits after trimming IDs, names and keywords', () => {
    const config = cloneGroupGrokForbiddenReplay()
    Object.assign(config.rules[0]!, {
      id: ` ${'😀'.repeat(64)} `,
      name: ` ${'😀'.repeat(128)} `,
      keywords: [` ${'😀'.repeat(256)} `],
    })
    expect(groupGrokForbiddenReplayError(config)).toBeNull()
    config.rules[0]!.name = ` ${'😀'.repeat(129)} `
    expect(groupGrokForbiddenReplayError(config)).toBe('ruleNameError')
  })

  it('normalizes a separate payload without changing or aliasing the draft', () => {
    const draft = cloneGroupGrokForbiddenReplay()
    draft.revision = 'server-revision'
    Object.assign(draft.rules[0]!, { id: ' default ', name: ' My rule ', keywords: [' Policy ', 'policy', ' DENIED ', 'Denied', ' Policy '] })
    const payload = normalizeGroupGrokForbiddenReplay(draft)
    expect(payload).toMatchObject({ revision: 'server-revision', rules: [{
      id: 'default', name: 'My rule', keywords: ['Policy', 'policy', 'DENIED', 'Denied'],
    }] })
    payload.rules[0]!.keywords.push('new')
    payload.rules[0]!.name = 'changed'
    expect(draft.rules[0]).toMatchObject({ id: ' default ', name: ' My rule ', keywords: [' Policy ', 'policy', ' DENIED ', 'Denied', ' Policy '] })
  })

  it('preserves Unicode keyword case for the server to normalize', () => {
    const draft = cloneGroupGrokForbiddenReplay()
    draft.rules[0]!.keywords = [' ΟΣ ', 'οσ', ' İ ']
    expect(normalizeGroupGrokForbiddenReplay(draft).rules[0]!.keywords).toEqual(['ΟΣ', 'οσ', 'İ'])
  })

  it('validates keyword character limits before any server case conversion', () => {
    const draft = cloneGroupGrokForbiddenReplay()
    draft.rules[0]!.error_match = 'keywords'
    draft.rules[0]!.keywords = [` ${'İ'.repeat(256)} `]
    expect(groupGrokForbiddenReplayError(draft)).toBeNull()
    expect(normalizeGroupGrokForbiddenReplay(draft).rules[0]!.keywords).toEqual(['İ'.repeat(256)])
    draft.rules[0]!.keywords = ['İ'.repeat(257)]
    expect(groupGrokForbiddenReplayError(draft)).toBe('keywordsError')
  })
})

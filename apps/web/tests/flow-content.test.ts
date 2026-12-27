import { describe, expect, it } from 'vitest'

import { ApiError } from '@/lib/api/client'
import { splitDetails } from '@/lib/errors'
import { providerDetailField, providerProblem } from '@/lib/pages/ai'
import { ruleDetailField, ruleProblem, toDraft } from '@/lib/pages/automation'
import { unpublishedUses } from '@/lib/pages/media'

import { enDict, thDict } from './dicts'

describe('where a refused form is wrong', () => {
  const form = { name: 'A', rows: [{ name: 'm', input: '1', output: '1' }], type: 'openai' as const, baseUrl: '', apiKey: 'k', isNew: true }

  it('names the provider field', () => {
    expect(providerProblem(form)).toBeNull()
    expect(providerProblem({ ...form, name: ' ' })?.field).toBe('name')
    expect(providerProblem({ ...form, rows: [{ name: '', input: '', output: '' }] })?.field).toBe('model.0')
    expect(providerProblem({ ...form, rows: [form.rows[0]!, { name: 'n', input: '1', output: '-1' }] })?.field).toBe('output.1')
    // The server counts bytes, not characters.
    expect(providerProblem({ ...form, rows: [form.rows[0]!, { name: 'ก'.repeat(34), input: '', output: '' }] })).toEqual({ problem: 'tooLong', field: 'model.1' })
    expect(providerProblem({ ...form, rows: [form.rows[0]!, { name: 'ก'.repeat(33), input: '', output: '' }] })).toBeNull()
    expect(providerDetailField('models')).toBeNull()
    expect(providerProblem({ ...form, type: 'local' })?.field).toBe('baseUrl')
    expect(providerProblem({ ...form, apiKey: '' })?.field).toBe('apiKey')
    expect(providerProblem({ ...form, apiKey: '', isNew: false })).toBeNull()
  })

  it('points at the condition or action of a rule', () => {
    const draft = { ...toDraft(null, 'brand'), name: 'A', actions: [{ type: 'create_draft' }, { type: 'send_notification' }] }
    expect(ruleProblem(draft)).toEqual({ problem: 'message', field: 'message.1' })
    expect(ruleProblem({ ...draft, conditions: [{ field: 'tag', op: 'has', value: 'x' }, { field: 'tag', op: 'has', value: '' }] })?.field).toBe('condition.1')
  })

  it('sorts server details into fields and the rest', () => {
    const error = new ApiError({ status: 422, code: 'validation_failed', message: '', details: { api_key: 'enter the key again', provider: 'cannot be changed' } })
    expect(splitDetails(error, providerDetailField, enDict)).toEqual({ fields: { apiKey: 'enter the key again' }, other: ['cannot be changed'] })
    expect(splitDetails(error, providerDetailField, thDict).other).toEqual([thDict.errors.fields.cannotChange])
    expect(splitDetails(new Error('x'), providerDetailField, enDict)).toEqual({ fields: {}, other: [] })
    expect(ruleDetailField('actions[2]')).toBe('action.2')
    expect(ruleDetailField('trigger_config.at_least')).toBe('atLeast')
    expect(ruleDetailField('trigger_config.weekdays')).toBeNull()
    // The server does not say which condition it means.
    expect(ruleDetailField('conditions')).toBeNull()
  })
})

describe('deleting a media file', () => {
  it('names each unpublished post once', () => {
    const row = (post_id: string, status: string, title = post_id) => ({ post_id, status, title, version_no: 1 })
    expect(unpublishedUses([row('a', 'DRAFT'), row('a', 'DRAFT'), row('b', 'APPROVED', ''), row('c', 'PUBLISHED'), row('d', 'CANCELLED')], 'Untitled')).toEqual(['a', 'Untitled', 'd'])
  })
})

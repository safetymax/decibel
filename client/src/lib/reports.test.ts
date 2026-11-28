import { describe, expect, it } from 'vitest'
import { groupReports, reasonLabel, type Report } from './reports'

const r = (id: number, message_id: number, reason: string): Report => ({ id, message_id, channel_id: 1, reporter: 'r' + id, author: 'a', body: 'b', reason, note: '', created_at: id })
describe('reports', () => {
  it('groups by message, keeping order', () => {
    const g = groupReports([r(5, 10, 'spam'), r(4, 11, 'hate'), r(3, 10, 'harassment')])
    expect(g.map((x) => [x.first.message_id, x.reports.map((y) => y.reason)])).toEqual([[10, ['spam', 'harassment']], [11, ['hate']]])
  })
  it('labels reasons', () => {
    expect(reasonLabel('nsfw')).toBe('Sexual or graphic content')
    expect(reasonLabel('weird')).toBe('weird')
  })
})

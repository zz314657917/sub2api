import { describe, expect, it } from 'vitest'
import { buildAnnualPixelCalendar } from '../annualPixelCalendar'

const report = { year: 2026, timezone: 'Asia/Shanghai', generated_at: '2026-02-06T16:01:00Z' }

describe('buildAnnualPixelCalendar', () => {
  it('uses Monday-first alignment and every real date, including leap day', () => {
    const { months } = buildAnnualPixelCalendar({ ...report, year: 2024 })
    expect(months).toHaveLength(12)
    expect(months[0].offset).toBe(0)
    expect(months[1].offset).toBe(3)
    expect(months[1].days.at(-1)?.date).toBe('2024-02-29')
    expect(months.flatMap(month => month.days)).toHaveLength(366)
  })

  it('distinguishes known zero, unknown, and future using generated_at in the site time zone', () => {
    const { asOf, months, recordedDays } = buildAnnualPixelCalendar({ ...report, daily_usage: [
      { date: '2026-02-07', requests: 0, tokens: 0 }, { date: '2026-02-08', requests: 2, tokens: 5 }
    ] })
    expect(asOf).toBe('2026-02-07')
    expect(months[1].days.slice(5, 8).map(day => day.state)).toEqual(['unknown', 'zero', 'future'])
    expect(months[1].days[7].usage).toBeUndefined()
    expect(recordedDays).toBe(1)
  })

  it('continues across months, breaks on missing and zero records, and picks the largest request total', () => {
    const calendar = buildAnnualPixelCalendar({ ...report, daily_usage: [
      { date: '2026-02-07', requests: 20, tokens: 0 },
      { date: '2026-02-06', requests: 3, tokens: 0 },
      { date: '2026-02-05', requests: 0, tokens: 0 },
      { date: '2026-02-04', requests: 0, tokens: 1 },
      { date: '2026-02-02', requests: 2, tokens: 7 },
      { date: '2026-02-01', requests: 1, tokens: 1 },
      { date: '2026-01-31', requests: 0, tokens: 900 }
    ] })
    expect(calendar.longestStreak).toBe(3)
    expect(calendar.activeDays).toBe(6)
    expect(calendar.busiestMonth).toEqual({ number: 2, requests: 26 })
    expect(calendar.months[0].days[30]).toMatchObject({ state: 'active', intensity: 1 })
    expect(calendar.months[1].days[6].intensity).toBe(4)
  })

  it('always lights the maximum at level four, including request totals affected by rounding', () => {
    const calendar = buildAnnualPixelCalendar({ ...report, daily_usage: [{ date: '2026-01-01', requests: 17, tokens: 1 }] })
    expect(calendar.months[0].days[0].intensity).toBe(4)
  })

  it('uses the earliest month on ties and does not invent a leader for zero or missing calls', () => {
    const row = (date: string, requests: number) => ({ date, requests, tokens: 0 })
    expect(buildAnnualPixelCalendar({ ...report, daily_usage: [row('2026-02-01', 7), row('2026-01-01', 7)] }).busiestMonth?.number).toBe(1)
    expect(buildAnnualPixelCalendar({ ...report, daily_usage: [row('2026-01-01', 0)] }).busiestMonth).toBeNull()
    expect(buildAnnualPixelCalendar({ ...report, daily_usage: [] }).recordedDays).toBe(0)
  })
})

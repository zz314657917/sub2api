import type { AnnualReportDailyUsage, UserAnnualReport } from '@/api/usage'

export type AnnualCalendarDay = {
  date: string
  number: number
  state: 'active' | 'zero' | 'unknown' | 'future'
  intensity: number
  usage?: AnnualReportDailyUsage
}

export type AnnualCalendarMonth = {
  number: number
  offset: number
  days: AnnualCalendarDay[]
}

function siteDate(generatedAt: string, timezone: string): string | null {
  const instant = new Date(generatedAt)
  if (!Number.isFinite(instant.getTime())) return null
  try {
    const parts = new Intl.DateTimeFormat('en', {
      timeZone: timezone, year: 'numeric', month: '2-digit', day: '2-digit'
    }).formatToParts(instant)
    return ['year', 'month', 'day'].map(type => parts.find(part => part.type === type)?.value).join('-')
  } catch {
    return null
  }
}

export function buildAnnualPixelCalendar({ year, timezone, generated_at, daily_usage }: Pick<UserAnnualReport, 'year' | 'timezone' | 'generated_at' | 'daily_usage'>) {
  const asOf = siteDate(generated_at, timezone)
  const byDate = new Map(daily_usage?.map(row => [row.date, row]))
  let recordedDays = 0
  let activeDays = 0
  let currentStreak = 0
  let longestStreak = 0
  let busiestMonth: { number: number; requests: number } | null = null

  // UTC is only used as a calendar scaffold to walk YYYY-MM-DD labels without DST.
  const months: AnnualCalendarMonth[] = []
  for (let month = 0; month < 12; month++) {
    const offset = (new Date(Date.UTC(year, month, 1)).getUTCDay() + 6) % 7
    const length = new Date(Date.UTC(year, month + 1, 0)).getUTCDate()
    let requests = 0
    const days = Array.from({ length }, (_, index): AnnualCalendarDay => {
      const number = index + 1
      const date = new Date(Date.UTC(year, month, number)).toISOString().slice(0, 10)
      const day: AnnualCalendarDay = { date, number, state: 'unknown', intensity: 0 }
      if (asOf && date > asOf) day.state = 'future'
      else {
        const usage = byDate.get(date)
        if (usage) {
          day.usage = usage
          day.state = usage.requests > 0 || usage.tokens > 0 ? 'active' : 'zero'
          recordedDays++
          requests += usage.requests
        }
      }
      if (day.state === 'active') {
        activeDays++
        longestStreak = Math.max(longestStreak, ++currentStreak)
      } else currentStreak = 0
      return day
    })
    // Keep the earliest month on ties, without inventing a leader for zero calls.
    if (requests > (busiestMonth?.requests ?? 0)) busiestMonth = { number: month + 1, requests }
    months.push({ number: month + 1, offset, days })
  }

  const maxRequests = Math.max(1, ...months.flatMap(month => month.days.map(day => day.usage?.requests ?? 0)))
  for (const month of months) {
    for (const day of month.days) {
      if (day.state === 'active') {
        const requests = day.usage?.requests ?? 0
        day.intensity = requests > 0 ? 1 + Math.floor((Math.log1p(requests) / Math.log1p(maxRequests)) * 3) : 1
      }
    }
  }
  return { months, asOf, recordedDays, activeDays, longestStreak, busiestMonth }
}

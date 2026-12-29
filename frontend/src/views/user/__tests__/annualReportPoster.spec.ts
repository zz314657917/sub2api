import QRCode from 'qrcode'
import { describe, expect, it, vi } from 'vitest'
import {
  annualReportBadges, availableDateRange, createPosterInvite, drawAnnualReportPoster, encodeAnnualReportPoster,
  formatPosterCall, formatPosterNumber, POSTER_HEIGHT, POSTER_WIDTH, type PosterContent
} from '../annualReportPoster'
import { robotWaving } from '../annualPixelArt'

function summary(requests: number, tokens: number, active_days = 0, night_requests = 0) {
  return { requests, tokens, active_days, night_requests, input_tokens: 0, output_tokens: 0, cache_creation_tokens: 0, cache_read_tokens: 0, actual_cost: 0 }
}

const partial = { start_date: '2026-12-01', end_date_exclusive: '2027-01-01', complete: false, status: 'partial' }

describe('annual report poster data', () => {
  it('awards one factual title and thresholds only at their boundaries', () => {
    expect(annualReportBadges(summary(0, 99_000_000, 30, 15))).toEqual({ title: 'none', tags: [] })
    expect(annualReportBadges(summary(999, 9_999_999, 29, 9))).toEqual({ title: 'first', tags: [] })
    expect(annualReportBadges(summary(999, 9_999_999, 30, 10))).toEqual({ title: 'active', tags: ['active', 'night'] })
    expect(annualReportBadges(summary(1000, 9_999_999, 30, 10))).toEqual({ title: 'requests', tags: ['requests', 'active', 'night'] })
    expect(annualReportBadges(summary(1000, 10_000_000, 30, 10))).toEqual({ title: 'token', tags: ['requests', 'active', 'night'] })
  })

  it('converts exclusive coverage to local civil dates without adding a day at New Year', () => {
    expect(availableDateRange(partial)).toBe('2026-12-01 — 2026-12-31')
    expect(availableDateRange({ ...partial, start_date: '2026-12-31' })).toBe('2026-12-31')
    expect(availableDateRange({ ...partial, start_date: '2026-12-45' })).toBeNull()
    expect(availableDateRange({ ...partial, end_date_exclusive: '' })).toBeNull()
    expect(availableDateRange({ ...partial, end_date_exclusive: partial.start_date })).toBeNull()
  })

  it('renders large numbers compactly and uses 万/亿 in Chinese', () => {
    expect(formatPosterNumber(235, 'zh-CN')).toBe('235')
    expect(formatPosterNumber(12_340_000, 'zh-CN')).toBe('1,234 万')
    expect(formatPosterNumber(100_000_000, 'zh-CN')).toBe('1 亿')
    expect(formatPosterNumber(12_340_000, 'en-US')).toBe('12.34M')
  })

  it('formats the retained timestamp with date and minutes in the report time zone', () => {
    expect(formatPosterCall('2026-12-22T16:43:00Z', 'Asia/Shanghai', 'en-US')).toBe('Dec 23, 2026, 00:43')
    expect(formatPosterCall('2026-12-22T16:43:00Z', 'Bad/TimeZone', 'en-US')).toBeNull()
    expect(formatPosterCall(null, 'Asia/Shanghai', 'en-US')).toBeNull()
  })

  it('encodes only the same-origin registration URL and drops invalid codes and QR failures', () => {
    const code = 'TEST_CASE-01'
    const origin = 'https://example.test'
    expect(createPosterInvite(origin, code)).toEqual({
      code,
      modules: QRCode.create(`${origin}/register?aff=TEST_CASE-01`, { errorCorrectionLevel: 'M' }).modules
    })
    expect(createPosterInvite(origin, '')).toBeNull()
    expect(createPosterInvite(origin, 'test&reveal=1')).toBeNull()
    expect(createPosterInvite(origin, 'TEST\n')).toBeNull()
    const create = vi.spyOn(QRCode, 'create').mockImplementationOnce(() => { throw new Error('QR unavailable') })
    expect(createPosterInvite(origin, code)).toBeNull()
    create.mockRestore()
  })
})

function posterCanvas() {
  const ctx = {
    fillStyle: '', textBaseline: '', imageSmoothingEnabled: true,
    fillRect: vi.fn(), fillText: vi.fn(), measureText: (value: string) => ({ width: Array.from(value).length * 19 }),
    createLinearGradient: () => ({ addColorStop: vi.fn() })
  }
  const blob = new Blob(['synthetic PNG'], { type: 'image/png' })
  const toBlob = vi.fn((callback: BlobCallback) => callback(blob))
  const canvas = { width: POSTER_WIDTH, height: POSTER_HEIGHT, getContext: vi.fn(() => ctx), toBlob }
  return { canvas: canvas as unknown as HTMLCanvasElement, ctx, blob, toBlob }
}

const poster = {
  brand: 'Yearbook', edition: '2026', heading: ['2026', 'Your AI journey'], nickname: '@A***',
  titleLabel: 'Title', title: 'Pioneer', titleNote: 'The first step',
  metrics: [{ label: 'Calls', value: '1000' }], favoriteModel: { label: 'Top model', value: 'orchid-v1' },
  lastCall: { label: 'Last call', value: 'Dec 29' }, logsBasis: 'Retained logs only', tags: ['Active'],
  scope: 'December 2026', partialNote: null, footer: { title: 'Keep exploring', note: 'A postcard', invite: null }
} satisfies PosterContent

describe('annual report pixel poster drawing', () => {
  it('draws the original sprite and only approved share fields, fitting a long model name', async () => {
    const { canvas, ctx, blob, toBlob } = posterCanvas()
    const shared = {
      ...poster, favoriteModel: { ...poster.favoriteModel, value: 'orchid-🌸'.repeat(30) },
      actual_cost: 'PRIVATE_FEE', daily_usage: ['PRIVATE_DAY'], model_usage: ['PRIVATE_RUNNER_UP'], email: 'PRIVATE_EMAIL'
    }
    drawAnnualReportPoster(canvas, shared)
    const drawn = ctx.fillText.mock.calls.map(([value]) => value as string)
    expect(drawn).toContain('@A***')
    expect(drawn).toContain('Retained logs only')
    expect(drawn.join(' ')).not.toContain('PRIVATE_')
    const model = drawn.find((line) => line.startsWith('orchid-'))
    expect(model?.endsWith('…')).toBe(true)
    expect(ctx.measureText(model ?? '').width).toBeLessThanOrEqual(944)
    expect(ctx.imageSmoothingEnabled).toBe(false)
    const sprite = robotWaving[0]
    expect(ctx.fillRect).toHaveBeenCalledWith(369 + sprite.x * 9, 480 + sprite.y * 9, sprite.w * 9, sprite.h * 9)
    await expect(encodeAnnualReportPoster(canvas)).resolves.toBe(blob)
    expect(toBlob).toHaveBeenCalledWith(expect.any(Function), 'image/png')
  })

  it('preserves a quiet zone and sharp integer cells around an optional invitation', () => {
    const { canvas, ctx } = posterCanvas()
    const invite = createPosterInvite('https://example.test', 'TEST_CASE-01')!
    drawAnnualReportPoster(canvas, { ...poster, footer: { ...poster.footer, invite } })
    const size = invite.modules.size
    const cell = Math.floor(174 / (size + 8))
    const offset = Math.floor((174 - size * cell) / 2)
    expect(offset).toBeGreaterThanOrEqual(4 * cell)
    // The three finder patterns put dark cells at the matrix corners indicated below.
    expect(ctx.fillRect).toHaveBeenCalledWith(87 + offset, 1660 + offset, cell, cell)
    expect(ctx.fillRect).toHaveBeenCalledWith(87 + offset + (size - 1) * cell, 1660 + offset, cell, cell)
    expect(ctx.fillRect).toHaveBeenCalledWith(87 + offset, 1660 + offset + (size - 1) * cell, cell, cell)
    expect(ctx.fillText).toHaveBeenCalledWith('TEST_CASE-01', expect.any(Number), expect.any(Number))
    ctx.fillText.mockClear()
    ctx.fillRect.mockClear()
    drawAnnualReportPoster(canvas, poster)
    expect(ctx.fillText).not.toHaveBeenCalledWith('TEST_CASE-01', expect.any(Number), expect.any(Number))
    expect(ctx.fillRect).not.toHaveBeenCalledWith(87 + offset, 1660 + offset, cell, cell)
  })
})

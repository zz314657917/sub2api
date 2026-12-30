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

  it('encodes only the fixed registration URL, preserving case and dropping invalid codes and QR failures', () => {
    const code = 'Test_CASE-01'
    expect(createPosterInvite(code)).toEqual({
      code,
      modules: QRCode.create('https://cn-api.3zapi.com/register?aff=Test_CASE-01', { errorCorrectionLevel: 'M' }).modules
    })
    expect(createPosterInvite('')).toBeNull()
    expect(createPosterInvite('test&reveal=1')).toBeNull()
    expect(createPosterInvite('TEST\n')).toBeNull()
    expect(createPosterInvite('abc')).toBeNull()
    expect(createPosterInvite('a'.repeat(33))).toBeNull()
    const create = vi.spyOn(QRCode, 'create')
    try {
      create.mockImplementationOnce(() => { throw new Error('QR unavailable') })
      expect(createPosterInvite(code)).toBeNull()
    } finally {
      create.mockRestore()
    }
  })
})

function groupQrImage() {
  const image = document.createElement('img')
  Object.defineProperties(image, {
    naturalWidth: { value: 224 },
    naturalHeight: { value: 232 }
  })
  return image
}

describe('annual report local QQ group image', () => {
  it.each(['load', 'error', 'timeout'] as const)('settles once on %s and shares the load across redraws', async (event) => {
    // Give each load outcome a fresh singleton, without requesting the local asset in jsdom.
    vi.resetModules()
    const { loadPosterGroupQr } = await import('../annualReportPoster')
    const image = groupQrImage()
    const ImageMock = vi.fn(function () { return image })
    vi.stubGlobal('Image', ImageMock)
    vi.useFakeTimers()
    try {
      const loading = loadPosterGroupQr()
      expect(loadPosterGroupQr()).toBe(loading)
      expect(ImageMock).toHaveBeenCalledTimes(1)
      expect(image.getAttribute('src')).toMatch(/^\/(?!\/).*annual-report-qq-group\.png$/)
      if (event === 'timeout') await vi.advanceTimersByTimeAsync(5_000)
      else image.dispatchEvent(new Event(event))
      await expect(loading).resolves.toBe(event === 'load' ? image : null)
      expect(image.onload).toBeNull()
      expect(image.onerror).toBeNull()
      expect(vi.getTimerCount()).toBe(0)
    } finally {
      vi.useRealTimers()
      vi.unstubAllGlobals()
    }
  })
})

function posterCanvas() {
  const ctx = {
    fillStyle: '', textBaseline: '', imageSmoothingEnabled: true,
    fillRect: vi.fn(), fillText: vi.fn(), drawImage: vi.fn(),
    measureText: (value: string) => ({ width: Array.from(value).length * 19 }),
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
  tags: ['Active'], scope: 'December 2026',
  footer: { title: 'Keep exploring', note: 'A postcard', invite: null, groupTitle: 'Join the QQ group' }
} satisfies PosterContent

describe('annual report pixel poster drawing', () => {
  it('draws the original sprite and only approved share fields, fitting a long model name', async () => {
    const { canvas, ctx, blob, toBlob } = posterCanvas()
    const shared = {
      ...poster, favoriteModel: { ...poster.favoriteModel, value: 'orchid-🌸'.repeat(30) },
      actual_cost: 'PRIVATE_FEE', daily_usage: ['PRIVATE_DAY'], model_usage: ['PRIVATE_RUNNER_UP'],
      email: 'PRIVATE_EMAIL', last_call_at: 'PRIVATE_LAST_CALL'
    }
    drawAnnualReportPoster(canvas, shared, null)
    const drawn = ctx.fillText.mock.calls.map(([value]) => value as string)
    expect(drawn).toContain('@A***')
    expect(drawn).toContain('December 2026')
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

  it('draws the left registration matrix with a quiet zone and places the group raster unscaled on the right', () => {
    const { canvas, ctx } = posterCanvas()
    const groupQr = groupQrImage()
    const invite = createPosterInvite('TEST_CASE-01')!
    drawAnnualReportPoster(canvas, { ...poster, footer: { ...poster.footer, title: 'Scan to register', invite } }, groupQr)
    const size = invite.modules.size
    const cell = Math.floor(188 / (size + 8))
    const offset = Math.floor((188 - size * cell) / 2)
    expect(offset).toBeGreaterThanOrEqual(4 * cell)
    // The three finder patterns put dark cells at these left-card matrix corners.
    expect(ctx.fillRect).toHaveBeenCalledWith(206 + offset, 1661 + offset, cell, cell)
    expect(ctx.fillRect).toHaveBeenCalledWith(206 + offset + (size - 1) * cell, 1661 + offset, cell, cell)
    expect(ctx.fillRect).toHaveBeenCalledWith(206 + offset, 1661 + offset + (size - 1) * cell, cell, cell)
    expect(ctx.fillText).toHaveBeenCalledWith('Scan to register', 300, 1646)
    expect(ctx.fillText).toHaveBeenCalledWith('TEST_CASE-01', 300, 1878)
    expect(ctx.fillText).toHaveBeenCalledWith(poster.footer.groupTitle, 780, 1646)
    expect(ctx.drawImage.mock.calls).toEqual([[groupQr, 668, 1661]])
  })

  it('keeps the right group code when personal invitations are absent', () => {
    const { canvas, ctx } = posterCanvas()
    const groupQr = groupQrImage()
    drawAnnualReportPoster(canvas, poster, groupQr)
    expect(ctx.fillText).toHaveBeenCalledWith('Keep exploring', 300, 1761)
    expect(ctx.fillText).not.toHaveBeenCalledWith('TEST_CASE-01', expect.any(Number), expect.any(Number))
    expect(ctx.drawImage.mock.calls).toEqual([[groupQr, 668, 1661]])
  })

  it('still draws and encodes the poster if the group image is unavailable', async () => {
    const { canvas, ctx, blob } = posterCanvas()
    const invite = createPosterInvite('TEST_CASE-01')!
    drawAnnualReportPoster(canvas, { ...poster, footer: { ...poster.footer, title: 'Scan to register', invite } }, null)
    expect(ctx.drawImage).not.toHaveBeenCalled()
    expect(ctx.fillText).not.toHaveBeenCalledWith(poster.footer.groupTitle, expect.any(Number), expect.any(Number))
    expect(ctx.fillText).toHaveBeenCalledWith('TEST_CASE-01', 540, 1878)
    await expect(encodeAnnualReportPoster(canvas)).resolves.toBe(blob)
  })
})

import QRCode from 'qrcode'
import groupQrUrl from '@/assets/annual-report-qq-group.png'
import type { UserAnnualReport } from '@/api/usage'
import { robotWaving, sunset } from './annualPixelArt'

export const POSTER_WIDTH = 1080
export const POSTER_HEIGHT = 1920

const DAY_MS = 86_400_000
const EDGE = 68
const INNER_WIDTH = POSTER_WIDTH - EDGE * 2
const FONT = 'system-ui, "PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif'
const REGISTRATION_URL = 'https://cn-api.3zapi.com/register'
const GROUP_QR_LOAD_TIMEOUT = 5_000
let groupQrPromise: Promise<HTMLImageElement | null> | undefined

export type PosterTitle = 'token' | 'requests' | 'active' | 'first' | 'none'
export type PosterTag = 'requests' | 'active' | 'night'

export function annualReportBadges(summary: UserAnnualReport['summary']): { title: PosterTitle; tags: PosterTag[] } {
  if (summary.requests <= 0) return { title: 'none', tags: [] }

  const tags: PosterTag[] = []
  if (summary.requests >= 1_000) tags.push('requests')
  if (summary.active_days >= 30) tags.push('active')
  // The daily rollup defines night as 00:00–05:59 in the site time zone.
  if (summary.night_requests >= 10) tags.push('night')

  const title = summary.tokens >= 10_000_000 ? 'token'
    : summary.requests >= 1_000 ? 'requests'
      : summary.active_days >= 30 ? 'active' : 'first'
  return { title, tags }
}

export function availableDateRange(coverage: UserAnnualReport['coverage']): string | null {
  const start = civilDateTimestamp(coverage.start_date)
  const endExclusive = civilDateTimestamp(coverage.end_date_exclusive)
  if (start === null || endExclusive === null || endExclusive <= start) return null
  const last = new Date(endExclusive - DAY_MS).toISOString().slice(0, 10)
  return last === coverage.start_date ? last : `${coverage.start_date} — ${last}`
}

function civilDateTimestamp(value: string): number | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return null
  const date = new Date(`${value}T00:00:00Z`)
  return Number.isFinite(+date) && date.toISOString().slice(0, 10) === value ? +date : null
}

export function formatPosterCall(value: string | null, timezone: string, locale: string): string | null {
  if (!value) return null
  const date = new Date(value)
  if (!Number.isFinite(+date)) return null
  try {
    return new Intl.DateTimeFormat(locale, {
      timeZone: timezone,
      year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23'
    }).format(date)
  } catch {
    return null
  }
}

export function formatPosterNumber(value: number, locale: string): string {
  if (locale.toLowerCase().startsWith('zh') && value >= 10_000) {
    const scale = value >= 100_000_000 ? 100_000_000 : 10_000
    const rounded = Math.round(value / scale * 100) / 100
    if (scale === 10_000 && rounded >= 10_000) return '1 亿'
    const amount = new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(rounded)
    return `${amount} ${scale === 100_000_000 ? '亿' : '万'}`
  }
  return new Intl.NumberFormat(locale, {
    notation: value >= 10_000 ? 'compact' : 'standard', maximumFractionDigits: 2
  }).format(value)
}

export interface PosterInvite {
  code: string
  modules: { size: number; data: Uint8Array }
}

export function createPosterInvite(code: string): PosterInvite | null {
  // Match the affiliate API's original-code format; do not guess a replacement code.
  if (typeof code !== 'string' || code.trim() !== code || !/^[a-z0-9_-]{4,32}$/i.test(code)) return null
  try {
    const link = `${REGISTRATION_URL}?aff=${encodeURIComponent(code)}`
    const { modules } = QRCode.create(link, { errorCorrectionLevel: 'M' })
    return { code, modules }
  } catch {
    return null
  }
}

export function loadPosterGroupQr(): Promise<HTMLImageElement | null> {
  groupQrPromise ??= new Promise((resolve) => {
    const image = new Image()
    const settle = (result: HTMLImageElement | null) => {
      clearTimeout(timeout)
      image.onload = image.onerror = null
      resolve(result)
    }
    const timeout = setTimeout(() => settle(null), GROUP_QR_LOAD_TIMEOUT)
    image.onload = () => settle(image.naturalWidth && image.naturalHeight ? image : null)
    image.onerror = () => settle(null)
    image.src = groupQrUrl
  })
  return groupQrPromise
}

export interface PosterContent {
  brand: string
  edition: string
  heading: [string, string]
  nickname: string
  titleLabel: string
  title: string
  titleNote: string
  metrics: { label: string; value: string }[]
  favoriteModel: { label: string; value: string }
  tags: string[]
  scope: string
  footer: { title: string; note: string; invite: PosterInvite | null; groupTitle: string }
}

export function drawAnnualReportPoster(canvas: HTMLCanvasElement, content: PosterContent, groupQr: HTMLImageElement | null): void {
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('The browser does not provide a 2D canvas context')
  ctx.textBaseline = 'middle'
  ctx.imageSmoothingEnabled = false
  drawBackground(ctx)

  setFont(ctx, 32, 750)
  const brandWidth = Math.min(548, Math.max(176, Math.ceil(ctx.measureText(content.brand).width) + 76))
  panel(ctx, EDGE, 80, brandWidth, 64, sunset.cream)
  sparkle(ctx, EDGE + 30, 112, 4, sunset.plum)
  text(ctx, content.brand, EDGE + 54, 112, brandWidth - 70, 32, 23, 750, sunset.ink)
  text(ctx, content.edition, POSTER_WIDTH - EDGE, 112, INNER_WIDTH - brandWidth - 24, 31, 22, 650, '#e8dbfb', 'right')

  text(ctx, content.heading[0], EDGE, 233, INNER_WIDTH, 104, 66, 850, sunset.cream)
  text(ctx, content.heading[1], EDGE, 334, INNER_WIDTH, 102, 62, 850, sunset.cream)
  text(ctx, content.nickname, EDGE, 416, INNER_WIDTH, 39, 25, 550, '#e8d5ed')

  panel(ctx, EDGE, 812, INNER_WIDTH, 174, sunset.cream, sunset.gold)
  text(ctx, content.titleLabel, EDGE + 30, 846, INNER_WIDTH - 60, 28, 22, 750, '#6f3d60')
  text(ctx, content.title, EDGE + 28, 897, INNER_WIDTH - 56, 62, 39, 850, sunset.ink)
  text(ctx, content.titleNote, EDGE + 30, 950, INNER_WIDTH - 60, 31, 23, 650, '#533357')

  const gap = 16
  const cardWidth = (INNER_WIDTH - gap) / 2
  content.metrics.forEach(({ label, value }, index) => {
    const x = EDGE + (index % 2) * (cardWidth + gap)
    const y = 1004 + Math.floor(index / 2) * 168
    panel(ctx, x, y, cardWidth, 152, '#30264d', '#503964')
    text(ctx, label, x + 24, y + 37, cardWidth - 48, 34, 22, 620, '#e5d5ed')
    text(ctx, value, x + 24, y + 99, cardWidth - 48, 66, 29, 820, '#fff1d6')
  })

  const tagMax = (INNER_WIDTH - 32) / 3
  let tagX = EDGE
  for (const label of content.tags) {
    setFont(ctx, 27, 650)
    const width = Math.min(tagMax, Math.ceil(ctx.measureText(label).width) + 40)
    panel(ctx, tagX, 1344, width, 46, '#523562')
    text(ctx, label, tagX + width / 2, 1367, width - 24, 27, 20, 650, '#fff1d4', 'center')
    tagX += width + 16
  }

  const detailY = content.tags.length ? 1436 : 1403
  sparkle(ctx, EDGE + 14, detailY, 3, sunset.mint)
  text(ctx, content.favoriteModel.label, EDGE + 36, detailY, INNER_WIDTH - 36, 29, 22, 680, sunset.mint)
  text(ctx, content.favoriteModel.value, EDGE, detailY + 53, INNER_WIDTH, 49, 26, 820, sunset.cream)

  rect(ctx, EDGE, 1544, INNER_WIDTH, 3, '#674873')
  text(ctx, content.scope, EDGE, 1588, INNER_WIDTH, 31, 22, 650, '#f2dff5')
  drawFooter(ctx, content.footer, groupQr)
}

function drawFooter(ctx: CanvasRenderingContext2D, footer: PosterContent['footer'], groupQr: HTMLImageElement | null): void {
  const y = 1618
  const height = 282
  const gap = 16
  const width = groupQr ? (INNER_WIDTH - gap) / 2 : INNER_WIDTH
  const center = EDGE + width / 2
  const labelWidth = width - 40

  if (footer.invite) {
    panel(ctx, EDGE, y, width, height, '#fff', '#dfbaaa')
    text(ctx, footer.title, center, 1646, labelWidth, 33, 22, 800, sunset.ink, 'center')
    const qrWidth = 188
    drawInviteMatrix(ctx, footer.invite.modules, center - qrWidth / 2, 1661, qrWidth)
    text(ctx, footer.note, center, 1855, labelWidth, 19, 16, 650, '#653b58', 'center')
    text(ctx, footer.invite.code, center, 1878, labelWidth, 27, 13, 750, '#843c48', 'center')
  } else {
    panel(ctx, EDGE, y, width, height, '#432a53', '#795474')
    sparkle(ctx, center, 1701, 6, sunset.gold)
    text(ctx, footer.title, center, 1761, labelWidth, 37, 22, 750, sunset.cream, 'center')
    text(ctx, footer.note, center, 1812, labelWidth, 29, 20, 520, '#ecd3e8', 'center')
  }

  if (groupQr) {
    const x = EDGE + width + gap
    const groupCenter = x + width / 2
    panel(ctx, x, y, width, height, '#fff', '#bba0cc')
    text(ctx, footer.groupTitle, groupCenter, 1646, labelWidth, 33, 22, 800, sunset.ink, 'center')
    // Use the supplied raster at native size and leave the panel white around it.
    ctx.drawImage(groupQr, groupCenter - Math.floor(groupQr.naturalWidth / 2), 1661)
  }
}

function drawBackground(ctx: CanvasRenderingContext2D): void {
  rect(ctx, 0, 0, POSTER_WIDTH, POSTER_HEIGHT, sunset.ink)
  const sky = ctx.createLinearGradient(0, 0, 0, 812)
  sky.addColorStop(0, '#191733')
  sky.addColorStop(.48, '#392456')
  sky.addColorStop(.7, sunset.violet)
  sky.addColorStop(.89, sunset.rose)
  sky.addColorStop(1, sunset.peach)
  rect(ctx, 0, 0, POSTER_WIDTH, 812, sky)

  // Deliberate square positions; no external artwork or runtime raster dependencies.
  for (let i = 0; i < 77; i++) {
    const x = (i * 197 + 31) % 1069
    const y = (i * i * 3 + i * 97 + 22) % 622
    if (y > 166 && y < 445 && x > EDGE && x < POSTER_WIDTH - EDGE) continue
    const size = i % 8 === 0 ? 4 : 2
    rect(ctx, x, y, size, size, i % 5 === 0 ? '#efc5ae' : '#ad8fbe')
  }
  sparkle(ctx, 179, 486, 4, sunset.cream)
  sparkle(ctx, 328, 529, 3, sunset.mint)
  sparkle(ctx, 936, 478, 6, sunset.gold)
  sparkle(ctx, 862, 539, 3, sunset.cream)
  for (const [x, y, width] of [[26, 543, 108], [226, 593, 110], [803, 511, 93], [944, 575, 104]]) {
    rect(ctx, x, y, width, 9, '#a9729e')
    rect(ctx, x + 23, y - 9, width - 38, 9, '#c0809f')
  }

  for (const [x, y, width, height] of [[657, 501, 92, 12], [633, 513, 140, 24], [611, 537, 184, 25], [598, 562, 210, 52], [613, 614, 180, 18]]) {
    rect(ctx, x, y, width, height, sunset.gold)
  }
  rect(ctx, 598, 595, 210, 7, sunset.peach)
  rect(ctx, 613, 618, 180, 8, sunset.peach)

  ridge(ctx, [643, 628, 610, 591, 600, 617, 627, 639, 650, 654, 640, 627, 611, 597, 579, 593, 605, 618, 631, 643], sunset.rose)
  ridge(ctx, [681, 668, 659, 667, 676, 689, 680, 687, 699, 703, 692, 681, 676, 679, 668, 658, 650, 661, 671, 676], sunset.violet)
  ridge(ctx, [739, 749, 737, 723, 706, 691, 675, 660, 660, 668, 679, 692, 703, 713, 722, 727, 741, 753, 743, 739], sunset.deep, '#d79891')
  ridge(ctx, [766, 758, 768, 778, 785, 778, 783, 791, 789, 782, 781, 790, 796, 788, 781, 774, 778, 772, 764, 771], sunset.ink)

  // A clear, static final pose, drawn from the same pixels as the interactive robot.
  for (const p of robotWaving) rect(ctx, 369 + p.x * 9, 480 + p.y * 9, p.w * 9, p.h * 9, p.color)
  rect(ctx, 527, 571, 6, 90, '#654765')
  rect(ctx, 533, 573, 65, 20, sunset.mint)
  rect(ctx, 553, 593, 45, 10, '#56aab4')
  rect(ctx, 425, 738, 108, 3, '#a9789b')
  rect(ctx, 487, 759, 83, 3, '#a9789b')
}

function rect(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, fill: string | CanvasGradient): void {
  ctx.fillStyle = fill
  ctx.fillRect(x, y, w, h)
}

function ridge(ctx: CanvasRenderingContext2D, heights: number[], color: string, edge?: string): void {
  const width = POSTER_WIDTH / heights.length
  for (const [i, y] of heights.entries()) {
    rect(ctx, i * width, y, width, 812 - y, color)
    if (edge) rect(ctx, i * width, y, width, 4, edge)
  }
}

function sparkle(ctx: CanvasRenderingContext2D, x: number, y: number, p: number, color: string): void {
  rect(ctx, x - p, y - 4 * p, p * 2, p * 8, color)
  rect(ctx, x - 4 * p, y - p, p * 8, p * 2, color)
  rect(ctx, x - 2 * p, y - 2 * p, p * 4, p * 4, color)
}

function panel(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, color: string, edge?: string): void {
  if (edge) {
    rect(ctx, x + 8, y, w - 16, h, edge)
    rect(ctx, x, y + 8, w, h - 16, edge)
  }
  rect(ctx, x + 8, y + 4, w - 16, h - 8, color)
  rect(ctx, x + 4, y + 8, w - 8, h - 16, color)
}

function setFont(ctx: CanvasRenderingContext2D, size: number, weight: number): void {
  ctx.font = `${weight} ${size}px ${FONT}`
}

function text(ctx: CanvasRenderingContext2D, value: string, x: number, y: number, width: number, size: number, minSize: number, weight: number, color: string, align: CanvasTextAlign = 'left'): void {
  const safeValue = value.replace(/[\r\n\t]/g, ' ')
  setFont(ctx, size, weight)
  const measured = ctx.measureText(safeValue).width
  if (measured > width) setFont(ctx, Math.max(minSize, Math.floor(size * width / measured)), weight)

  let visible = safeValue
  if (ctx.measureText(visible).width > width) {
    const chars = Array.from(safeValue)
    let low = 0
    let high = chars.length
    while (low < high) {
      const mid = Math.ceil((low + high) / 2)
      if (ctx.measureText(`${chars.slice(0, mid).join('')}…`).width <= width) low = mid
      else high = mid - 1
    }
    visible = `${chars.slice(0, low).join('')}…`
  }
  ctx.fillStyle = color
  ctx.textAlign = align
  ctx.fillText(visible, x, y)
}

function drawInviteMatrix(ctx: CanvasRenderingContext2D, { size, data }: PosterInvite['modules'], x: number, y: number, width: number): void {
  const quietZone = 4
  const cell = Math.floor(width / (size + quietZone * 2))
  const offset = Math.floor((width - size * cell) / 2)
  ctx.fillStyle = '#171225'
  for (let row = 0; row < size; row++) {
    for (let col = 0; col < size; col++) {
      if (data[row * size + col]) ctx.fillRect(x + offset + col * cell, y + offset + row * cell, cell, cell)
    }
  }
}

export function encodeAnnualReportPoster(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => canvas.toBlob((blob) => {
    if (blob) resolve(blob)
    else reject(new Error('The browser could not encode the poster'))
  }, 'image/png'))
}

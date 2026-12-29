export type AnnualPixelChapter = 'cover' | 'meeting' | 'footprint' | 'compute' | 'model' | 'highlights' | 'identity' | 'save'

// Original yearbook sprite from the approved concept: amber trim, two aqua eyes,
// dark purple casing, coral sleeve, and a little star on the antenna.
const robotPalette: Record<string, string> = {
  k: '#291d46', w: '#fff5cd', y: '#ffbc61', b: '#6b55a2', c: '#69f1de', p: '#fa836d'
}
const helmet = [
  '       y       ',
  '      ywy      ',
  '       y       ',
  '       k       ',
  '   kkkkkkkkk   ',
  '  kwwwwwwwwwk  ',
  ' kwwyyyyyyywwk ',
  ' kwkkkkkkkkkwk ',
  ' kwkbbbkbbbkwk ',
  ' kwkbcbbbcbkwk ',
  ' kwkbcbbbcbkwk ',
  ' kwkkkkkkkkkwk ',
  '  kywwwwwwwyk  ',
  '   kpppppppk   '
]
const boots = [
  '    kkkkkkk    ',
  '    kbbkbbk    ',
  '   kwwwkwwwk   '
]

export interface PixelBlock { x: number; y: number; w: number; h: number; color: string }

function sprite(body: string[]): PixelBlock[] {
  return [...helmet, ...body, ...boots].flatMap((row, y) => [...row.matchAll(/(\S)\1*/g)].map((run) => ({
    x: run.index ?? 0, y, w: run[0].length, h: 1, color: robotPalette[run[1]]
  })))
}

export const robotStanding = sprite(['  kpkywwwkykk  ', ' kpkkywcwykwk  ', ' pp kywwwkyk   '])
export const robotWaving = sprite([' kwkkywwwkykk  ', '  pkyywcyykwk  ', '   pkywwwkyk   '])

export function pixelPaths(blocks: PixelBlock[]): { color: string; d: string }[] {
  const paths = new Map<string, string>()
  for (const { x, y, w, h, color } of blocks) {
    paths.set(color, (paths.get(color) ?? '') + `M${x} ${y}h${w}v${h}h-${w}Z`)
  }
  return Array.from(paths, ([color, d]) => ({ color, d }))
}

export const starPath = 'M-1-4h2v3h3v2H1v3h-2V1h-3v-2h3Z'

// Shared sunset colors connect the closing scene with the exported postcard.
export const sunset = {
  ink: '#211937', deep: '#34234f', plum: '#55356c', violet: '#875391', rose: '#c5789a',
  peach: '#f3a28c', gold: '#ffcf8d', cream: '#fff1c8', mint: '#7de2d5'
} as const

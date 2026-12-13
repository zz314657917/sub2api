import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'

const endpoint = '/api/v1/public/model-observatory'
const imagePath = /^\/api\/v1\/public\/model-observatory\/images\/[0-9a-f]{64}\.png$/
const interval = 60_000
interface Result { failed?: boolean; model: string; round: number; tested_at: string; latency_ms: number; image_url: string }
interface Group { label: string; key: string; results: Result[] }

function isResult(value: unknown): value is Result {
  if (!value || typeof value !== 'object') return false
  const r = value as Partial<Result>
  return typeof r.image_url === 'string' && (r.failed === true ? r.image_url === '' : imagePath.test(r.image_url)) &&
    typeof r.model === 'string' && r.model.trim().length > 0 &&
    typeof r.tested_at === 'string' && Number.isFinite(Date.parse(r.tested_at)) &&
    typeof r.round === 'number' && Number.isSafeInteger(r.round) && r.round > 0 &&
    typeof r.latency_ms === 'number' && Number.isFinite(r.latency_ms) && r.latency_ms >= 0
}

function publicGroups(data: { enabled?: boolean; groups?: unknown } | null): Group[] {
  if (data?.enabled !== true || !Array.isArray(data.groups)) return []
  const labels = new Map<string, number>()
  return data.groups.flatMap(group => {
    if (typeof group?.label !== 'string' || !group.label) return []
    // The public DTO intentionally contains no IDs. Disambiguate repeated display names.
    const occurrence = (labels.get(group.label) ?? 0) + 1
    labels.set(group.label, occurrence)
    const results: Result[] = Array.isArray(group.results) ? group.results.filter(isResult) : []
    return [{ label: group.label, key: JSON.stringify([group.label, occurrence]),
      results }]
  })
}

/** One anonymous, conditional request per visible section, never one request per model. */
export function useModelObservatory(section: Ref<HTMLElement | null>) {
  const groups = ref<Group[]>([])
  const stale = ref(false)
  let visible = false
  let disposed = false
  let observer: IntersectionObserver | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let request: AbortController | undefined
  let lastStarted = -Infinity
  let etag = ''

  function active() { return !disposed && visible && document.visibilityState === 'visible' }
  function schedule() {
    clearTimeout(timer)
    if (!active() || request) return
    const remaining = lastStarted + interval - Date.now()
    if (remaining > 0) timer = setTimeout(schedule, remaining)
    else void refresh()
  }
  async function refresh() {
    const controller = new AbortController()
    request = controller
    lastStarted = Date.now()
    try {
      const response = await fetch(endpoint, { credentials: 'omit', mode: 'same-origin', redirect: 'error', cache: 'no-store',
        headers: etag ? { 'If-None-Match': etag } : {}, signal: controller.signal })
      if (disposed) return
      if (response.status === 304) { stale.value = false; return }
      if ([401, 403, 404, 410].includes(response.status)) { groups.value = []; etag = ''; stale.value = false; return }
      if (!response.ok) throw new Error('Manifest unavailable')
      const payload = await response.json()
      if (disposed) return
      groups.value = publicGroups(payload?.code === 0 ? payload.data : null)
      etag = response.headers.get('ETag') ?? ''
      stale.value = false
    } catch {
      if (!disposed) stale.value = true // Keep the actual time of the last successful data.
    } finally {
      request = undefined
      schedule()
    }
  }
  function measure() {
    const rect = section.value?.getBoundingClientRect()
    visible = !!rect && rect.bottom > 0 && rect.top < window.innerHeight
    schedule()
  }
  onMounted(() => {
    if (!section.value) return
    if (typeof IntersectionObserver !== 'undefined') {
      observer = new IntersectionObserver(entries => { visible = entries[entries.length - 1]?.isIntersecting ?? false; schedule() })
      observer.observe(section.value)
    } else {
      window.addEventListener('scroll', measure, { passive: true }); window.addEventListener('resize', measure); measure()
    }
    document.addEventListener('visibilitychange', schedule)
  })
  onBeforeUnmount(() => {
    disposed = true; clearTimeout(timer); request?.abort(); observer?.disconnect()
    document.removeEventListener('visibilitychange', schedule)
    window.removeEventListener('scroll', measure); window.removeEventListener('resize', measure)
  })
  return { groups, stale }
}

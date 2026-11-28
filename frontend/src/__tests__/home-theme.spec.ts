import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import UsageExample from '../components/home/landing/UsageExample.vue'
import HomeFaq from '../components/home/landing/HomeFaq.vue'
import HomeClosing from '../components/home/landing/HomeClosing.vue'
import homeZh from '../i18n/locales/zh/home'

const state = vi.hoisted(() => ({
  settings: { model_plaza_enabled: true, login_agreement_documents: [{ id: 'privacy/2026', title: 'Privacy policy' }] },
  backendModeEnabled: false, isAdmin: false
}))
const locale = ref('zh')
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale, t: (key: string) => key }) }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ cachedPublicSettings: state.settings, backendModeEnabled: state.backendModeEnabled }),
  useAuthStore: () => ({ isAdmin: state.isAdmin })
}))
const global = { stubs: { ModelIcon: true, RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
const read = (name: string) => readFileSync(resolve(process.cwd(), name), 'utf8')
const home = read('src/views/HomeView.vue')
const landing = (name: string) => read(`src/components/home/landing/${name}`)
afterEach(() => { locale.value = 'zh'; state.settings.model_plaza_enabled = true; state.backendModeEnabled = false })

describe('production landing contracts', () => {
  it('renders the accepted eight sections in order and keeps the real SPA entry', () => {
    const template = home.split('</template>')[0]
    const sections = ['class="home-mimo-hero', '<GatewayConstellation', '<DesktopDemo', '<PriceComparison', '<UsageExample', '<ModelObservatory', '<HomeFaq', '<HomeClosing']
    const offsets = sections.map(marker => template.indexOf(marker))
    expect(offsets.every(offset => offset >= 0)).toBe(true)
    expect(offsets).toEqual([...offsets].sort((a, b) => a - b))
    for (const source of [home, read('vite.config.ts'), ...sections.slice(1).map(s => landing(`${s.slice(1)}.vue`))]) {
      expect(source).not.toMatch(/outputs\/home-hero-preview|serve-integrated|integrated-main|previewModels/)
    }
    // Product illustrations must never call account, key, billing or usage endpoints.
    for (const name of ['PriceComparison', 'UsageExample', 'GatewayConstellation', 'ModelObservatory', 'DesktopDemo']) {
      expect(landing(`${name}.vue`)).not.toMatch(/@\/api\/|\bfetch\(|\baxios\./)
    }
    expect(home).not.toMatch(/home-formula-panel|home-support-button|home-model-carousel|<PixelIcon/)
  })

  it('keeps the shared public treatment, responsive auth, and motion fallbacks', () => {
    expect([homeZh.heroTitleTop, homeZh.heroTitleBottom]).toEqual(['AI Coding', '一站式大模型服务'])
    expect(homeZh.trustSignals).toEqual({ compatible: '兼容 OpenAI 与 Anthropic 接口', routing: '按量计费，无需订阅', traceable: '用量与账单可查' })
    expect(home).toContain('<PublicTopNav />')
    expect(home).toContain('<PublicRevealBackdrop variant="hero" />')
    expect(home).toContain(':data-title="heroTitleBottom"')
    expect(home).toContain('home-subtitle-slide')
    expect(home).toContain('.home-auth-panel:not(.is-mobile-open)')
    expect(home).toContain('@media (prefers-reduced-motion: reduce)')
    const backdrop = read('src/views/public/components/PublicRevealBackdrop.vue')
    expect(backdrop).toContain("window.matchMedia('(hover: hover) and (pointer: fine)')")
    expect(backdrop).toContain("window.matchMedia('(prefers-reduced-motion: reduce)')")
    expect(backdrop).toContain("ctx.globalCompositeOperation = 'destination-out'")
    const css = read('src/views/public/public-page.css')
    for (const token of ['--public-bg: #faf9f5', '--public-text: #141413', '--public-accent: #cc785c', '--public-font-sans', '--public-font-mono']) expect(css).toContain(token)
    const motion = landing('landingMotion.ts')
    expect(motion).toContain('prefers-reduced-motion: reduce')
    expect(motion).toContain('disconnect()')
    const settingsForm = read('src/views/admin/SettingsView.vue')
    for (const key of ['home_hero_title_top', 'home_hero_title_bottom', 'home_hero_subtitles']) {
      expect(settingsForm).toContain(`v-model="form.${key}"`)
      expect(home).toContain(`cachedPublicSettings?.${key}`)
    }
    expect(landing('DesktopDemo.vue')).toContain('href="/downloads/luoyeai-windows-x64.exe"')
    expect(landing('DesktopDemo.vue')).toContain('href="/downloads/luoyeai-android-arm64.apk" download="LuoyeAI-0.1.6-Android-arm64.apk"')
  })

  it('filters the illustrative bill and recomputes all totals without fetching private records', async () => {
    const w = mount(UsageExample, { global })
    try {
      const keys = w.findAll('.usage-keys button')
      for (const [key, count, tokens, cost] of [[0, 5, '111,105', '0.1831'], [1, 3, '95,673', '0.1564'], [2, 2, '15,432', '0.0267'], [0, 5, '111,105', '0.1831']] as const) {
        await keys[key].trigger('click')
        expect(keys[key].attributes('aria-pressed')).toBe('true')
        const rows = w.findAll('tbody tr')
        expect(rows).toHaveLength(count)
        if (key !== 0) expect(rows.every(r => r.get('.col-key').text() === keys[key].text())).toBe(true)
        expect(w.findAll('.usage-totals dd').map(dd => dd.text())).toEqual([String(count), tokens, `✪ ${cost}`])
      }
      expect(w.findAll('tbody .col-duration').map(td => td.text())).toEqual(['2.4s', '1.7s', '2.1s', '1.6s', '2.8s'])
      expect(w.get('.usage-sample').text()).toBe('账单示例')
      locale.value = 'en'; await w.vm.$nextTick()
      expect(w.get('.usage-sample').text()).toBe('Sample bill')
      expect(w.get('.usage-foot').text()).toContain('not actual charges')
    } finally { w.unmount() }
  })

  it('allows one FAQ answer at a time; privacy is the configured document, not a fixed slug', async () => {
    const w = mount(HomeFaq, { global })
    try {
      expect(w.findAll('details[open]')).toHaveLength(1)
      await w.findAll('summary')[4].trigger('click')
      expect(w.findAll('details[open]')).toHaveLength(1)
      expect(w.get('details[open] a').attributes('href')).toBe('/legal/privacy%2F2026')
      await w.findAll('summary')[4].trigger('click')
      expect(w.findAll('details[open]')).toHaveLength(0)
    } finally { w.unmount() }
  })

  it('uses real legal IDs, hides disabled model links, and switches the closing CTA by role', async () => {
    state.settings.model_plaza_enabled = false
    const w = mount(HomeClosing, { global, props: { authenticated: false, dashboardPath: '/dashboard', siteName: 'Test site', legalDocuments: [{ documentId: 'a/b', title: 'Test terms' }] } })
    try {
      expect(w.findAll('footer a').map(a => [a.text(), a.attributes('href')])).toContainEqual(['Test terms', '/legal/a%2Fb'])
      expect(w.find('a[href="/models"]').exists()).toBe(false)
      await w.get('button.closing-primary').trigger('click')
      expect(w.emitted('register')).toHaveLength(1)
      await w.setProps({ authenticated: true, dashboardPath: '/admin/dashboard', legalDocuments: [] })
      expect(w.get('.closing-primary').attributes('href')).toBe('/admin/dashboard')
      expect(w.find('a[href^="/legal/"]').exists()).toBe(false)
    } finally { w.unmount() }
  })
})

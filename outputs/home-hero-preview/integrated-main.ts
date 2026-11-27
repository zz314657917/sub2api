import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import HomeView from '@/views/HomeView.vue'
import i18n, { loadLocaleMessages } from '@/i18n'
import { useAppStore } from '@/stores/app'
import '@/style.css'
import '@/styles/pixel-ui.css'
import '@/styles/console-ui.css'
import './scroll-preview.css'

const app = createApp(HomeView)
// Keep the card shell still. Animate only its content groups, once per mount.
const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
const reveals = 'IntersectionObserver' in window ? new IntersectionObserver(entries => {
  for (const { target, isIntersecting } of entries) {
    if (!isIntersecting) continue
    reveals?.unobserve(target)
    if (target.classList.contains('preview-await')) {
      target.classList.remove('preview-await')
      if (!reduced.matches) target.classList.add('preview-enter')
      continue
    }
    if (reduced.matches || target.matches(':focus-within')) continue
    Array.from(target.children).forEach((child, i) => {
      const animation = child.animate([
        { opacity: 0, transform: 'translateY(12px)' },
        { opacity: 1, transform: 'translateY(0)' },
      ], { duration: 440, delay: i * 60, easing: 'cubic-bezier(.2,.7,.2,1)', fill: 'backwards' })
      const finish = () => animation.finish()
      child.addEventListener('focusin', finish, { once: true })
      animation.finished.finally(() => child.removeEventListener('focusin', finish))
    })
  }
}) : null
app.directive('reveal', {
  mounted(el, binding) {
    if (!reveals || reduced.matches) return
    if (binding.modifiers.self) el.classList.add('preview-await')
    reveals.observe(el)
  },
  unmounted(el) { reveals?.unobserve(el) },
})
app.use(createPinia())
const appStore = useAppStore()
appStore.initFromInjectedConfig()
await loadLocaleMessages('zh')
i18n.global.locale.value = 'zh'
// Preview-only hero copy; the real locale file is untouched.
i18n.global.mergeLocaleMessage('zh', {
  home: {
    heroTitleTop: 'AI Coding',
    heroTitleBottom: '一站式大模型服务',
    gatewayExplain: { description: '写代码、画图、做视频，为创意插上翅膀。' },
    trustSignals: { compatible: '兼容 OpenAI 与 Anthropic 接口', routing: '按量计费，无需订阅', traceable: '用量与账单可查' },
  },
})
const router = createRouter({
  history: createWebHistory(),
  // Named like the real route so legal links resolve; the preview still renders the homepage.
  routes: [{ path: '/legal/:documentId', name: 'LegalDocument', component: HomeView }, { path: '/:pathMatch(.*)*', component: HomeView }],
})
app.use(router)
app.use(i18n)
await router.isReady()
app.mount('#app')
const desktopClient = document.querySelector('#desktop-client')
const desktopLight = desktopClient && 'IntersectionObserver' in window ? new IntersectionObserver(([entry], observer) => {
  if (entry.intersectionRatio < 0.25 || reduced.matches) return
  entry.target.classList.add('desktop-light-entered')
  observer.disconnect()
}, { threshold: 0.25 }) : null
if (desktopClient) desktopLight?.observe(desktopClient)

const syncScrollCue = () => document.documentElement.classList.toggle('preview-scrolled', window.scrollY > 0)
syncScrollCue()
window.addEventListener('scroll', syncScrollCue, { passive: true })
import.meta.hot?.dispose(() => {
  desktopLight?.disconnect()
  window.removeEventListener('scroll', syncScrollCue)
})

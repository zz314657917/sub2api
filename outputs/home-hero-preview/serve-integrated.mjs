import path from 'node:path'
import { createReadStream } from 'node:fs'
import { stat } from 'node:fs/promises'
import { pipeline } from 'node:stream/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { createRequire } from 'node:module'

const root = path.dirname(fileURLToPath(import.meta.url))
const repo = path.resolve(root, '../..')
const frontend = path.join(repo, 'frontend')
const require = createRequire(path.join(frontend, 'package.json'))
const { createServer } = await import(pathToFileURL(path.join(path.dirname(require.resolve('vite/package.json')), 'dist/node/index.js')).href)
const { default: vue } = await import(pathToFileURL(require.resolve('@vitejs/plugin-vue')).href)
const { default: tailwind } = await import(pathToFileURL(require.resolve('tailwindcss')).href)
const { default: autoprefixer } = await import(pathToFileURL(require.resolve('autoprefixer')).href)
const { default: tailwindConfig } = await import(pathToFileURL(path.join(frontend, 'tailwind.config.js')).href)
const fsUrl = file => '/@fs/' + path.join(root, file).replaceAll('\\', '/')
const homePath = path.join(frontend, 'src/views/HomeView.vue').replaceAll('\\', '/')
const starPath = path.join(root, 'HeroPreview.vue').replaceAll('\\', '/')
const settings = {
  site_name: '3Z API', site_logo: '', site_subtitle: '',
  home_content: '', home_hero_title_top: '', home_hero_title_bottom: '', home_hero_subtitles: '',
  home_announcement_text: 'gpt-6.2-astra 已上线', home_announcement_url: '/models',
  api_base_url: 'https://ai.3zapi.com', doc_url: '', contact_info: '',
  registration_enabled: true, email_verify_enabled: false,
  force_email_on_third_party_signup: false, registration_email_suffix_whitelist: [],
  promo_code_enabled: false, invitation_code_enabled: false, password_reset_enabled: true,
  turnstile_enabled: false, turnstile_site_key: '',
  linuxdo_oauth_enabled: false, github_oauth_enabled: false, google_oauth_enabled: false,
  wechat_oauth_enabled: false, oidc_oauth_enabled: false,
  login_agreement_enabled: false,
  // Titles mirror the documents published on the live site; bodies are not needed here.
  login_agreement_documents: [
    { id: 'usage-policy', title: '使用规范', content_md: '' },
    { id: 'supported-regions', title: '服务条款', content_md: '' },
    { id: 'service-specific-terms', title: '隐私政策', content_md: '' },
    { id: 'custom-mpguo7j9', title: '支持的国家和地区', content_md: '' },
  ],
  model_plaza_enabled: true, backend_mode_enabled: false,
  custom_menu_items: [], custom_endpoints: [], payment_enabled: false,
}
const server = await createServer({
  configFile: false, envFile: false, root: frontend,
  plugins: [
    {
      name: 'homepage-with-constellation-preview', enforce: 'pre',
      transform(source, id) {
        const normalized = id.replaceAll('\\', '/')
        if (normalized === homePath) {
          const gatewayStart = source.indexOf('    <section class="home-gateway-section')
          const faqStart = source.indexOf('    <section class="home-faq-section')
          const footerClose = '    </footer>\n'
          const footerEnd = source.indexOf(footerClose, faqStart)
          const quickLink = '<router-link to="/tutorial/getting-started" class="home-action-button is-secondary">'
          const quickStart = source.indexOf(quickLink)
          const quickEnd = source.indexOf('</router-link>', quickStart)
          if ([gatewayStart, faqStart, footerEnd, quickStart, quickEnd].some(index => index < 0)) throw new Error('Homepage merge anchors changed.')
          const hero = source.slice(0, gatewayStart)
            .replace('<h1 class="home-mimo-title"', '<a v-if="appStore.cachedPublicSettings?.home_announcement_text?.trim()" class="home-announcement" :href="appStore.cachedPublicSettings.home_announcement_url || \'#price-comparison\'"><span class="home-announcement-orbit" aria-hidden="true"></span><span>{{ appStore.cachedPublicSettings.home_announcement_text }}</span><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg></a>\n          <h1 class="home-mimo-title"')
            .replace(/^          <div class="home-integration-preview"[^\n]*\n[\s\S]*?^          <\/div>\r?\n/m, '')
            .replace(source.slice(quickStart, quickEnd + '</router-link>'.length), '')
            .replace('</main>', '<a class="hero-scroll-cue" href="#gateway-intro" aria-label="向下了解统一模型网关"><svg viewBox="0 0 36 16" aria-hidden="true"><path d="m4 5 14 6 14-6" /></svg></a></main>')
          const body = `    <section id="gateway-intro" class="home-star-models gateway-sky" aria-labelledby="gateway-title">
        <div class="desktop-stars"><ConstellationPreview catalog-mode><span></span></ConstellationPreview></div>
        <div class="gateway-intro-copy">
          <p class="home-gateway-kicker">{{ t('home.gatewayExplain.kicker') }}</p>
          <h2 id="gateway-title" class="home-gateway-title">{{ t('home.gatewayExplain.title') }}</h2>
          <p class="home-gateway-description">{{ t('home.gatewayExplain.description') }}</p>
        </div>
      <dl class="gateway-overview" aria-label="公开目录中的大语言模型、视觉生成模型与服务商" title="公开目录快照 · 点击服务商图标查看模型列表">
        <div v-for="item in gatewayStats" :key="item.label"><dt>{{ item.label }}</dt><dd>{{ item.count }}</dd></div>
      </dl>
      <a class="gateway-catalog-link" href="https://ai.3zapi.com/models">查看全部模型 <span aria-hidden="true">→</span></a>
    </section>
    <section id="desktop-client" aria-label="落叶AI客户端">\n      <DesktopDemoPreview />\n    </section>\n\n    <PriceComparisonPreview />\n\n    <UsagePreview id="usage-preview" />\n\n    <HomeExtraPreview kind="observatory" />\n\n    <FaqPreview />\n\n    <ClosingPreview :authenticated="isAuthenticated" :dashboard-path="dashboardPath" :site-name="siteName" :legal-documents="footerLegalDocuments" @register="openAuthPanel" />\n`
          const style = `\n<style scoped>\n.home-star-models { background:#faf9f5; scroll-margin-top:100px; } .gateway-sky { position:relative; isolation:isolate; overflow:hidden; display:grid; justify-items:center; align-content:center; row-gap:clamp(40px,5vw,72px); min-height:clamp(580px,47vw,660px); padding:54px 0 66px; border-radius:18px; } .gateway-intro-copy { width:min(calc(100% - 40px),54rem); } @media(max-width:680px){.gateway-sky{padding:52px 0 32px;row-gap:32px}} .gateway-intro-copy{position:relative;z-index:1;max-width:54rem;text-align:center;text-wrap:balance;background:radial-gradient(ellipse,#faf9f5 55%,transparent 78%)} .gateway-intro-copy .home-gateway-description{max-width:36em} #desktop-client{background:#faf9f5;scroll-margin-top:100px} .desktop-stars{position:absolute;inset:0;overflow:hidden;pointer-events:none}.desktop-stars :deep(.constellation){height:100%;min-height:0}.desktop-stars :deep(.model-star){opacity:.36}.desktop-stars :deep(.section-tail){display:none}\n</style>\n`
          const imports = ['ConstellationPreview:HeroPreview', 'DesktopDemoPreview', 'PriceComparisonPreview', 'UsagePreview', 'HomeExtraPreview', 'FaqPreview', 'ClosingPreview']
            .map(entry => entry.split(':')).map(([name, file = name]) => `import ${name} from '${fsUrl(file + '.vue')}'`).join('\n')
          return (hero + body + source.slice(footerEnd + footerClose.length))
            .replace('<script setup lang="ts">', `<script setup lang="ts">\nimport { gatewayStats } from '${fsUrl('previewModels.ts')}'\n${imports}`) + style
        }
        if (normalized === starPath) {
          const start = source.indexOf('    <section id="constellation"')
          const end = source.indexOf('\n    </section>', start)
          const templateEnd = source.indexOf('</template>') + '</template>'.length
          if (start < 0 || end < 0) throw new Error('Constellation template changed.')
          return ('<template>\n' + source.slice(start, end + '\n    </section>'.length) + '\n</template>' + source.slice(templateEnd))
            .replace('<style>', '<style scoped>')
            .replace('aria-labelledby="headline"', 'aria-labelledby="constellation-headline"')
            .replace('<h1 id="headline">', '<h2 id="constellation-headline">')
            .replace('</h1>', '</h2>')
            .replace(/\bh1\b/g, 'h2')
        }
      },
      configureServer(vite) {
        vite.middlewares.use(async (req, res, next) => {
          const pathname = new URL(req.url, 'http://127.0.0.1').pathname
          const android = pathname === '/downloads/luoyeai-android-arm64.apk'
          if (android || pathname === '/downloads/luoyeai-windows-x64.exe') {
            if (!['HEAD', 'GET'].includes(req.method)) { res.writeHead(405, { Allow: 'GET, HEAD' }); res.end(); return }
            const name = android ? 'LuoyeAI-mobile-0.1.6-arm64-localtest-7942A7EC81AC7572.apk' : 'LuoyeAI-0.8.1-Windows-x64-Setup.exe'
            const file = android ? path.join('F:/java/cc-haha-main/desktop/build-artifacts/LuoyeAI-Windows-Android', name) : path.join(repo, 'deploy/data/public/downloads/luoyeai-windows-x64.exe')
            try {
              const { size } = await stat(file)
              res.writeHead(200, { 'Content-Type': android ? 'application/vnd.android.package-archive' : 'application/octet-stream', 'Content-Length': size, 'Content-Disposition': `attachment; filename="${name}"` })
              if (req.method === 'HEAD') res.end()
              else await pipeline(createReadStream(file), res)
            } catch { if (!res.headersSent) { res.writeHead(404); res.end() } else res.destroy() }
            return
          }
          if (/^\/(api|v1|v1beta|setup)(\/|$)/.test(pathname)) {
            const isSettings = req.method === 'GET' && pathname === '/api/v1/settings/public'
            res.writeHead(isSettings ? 200 : 403, { 'Content-Type': 'application/json' })
            res.end(JSON.stringify(isSettings ? { code: 0, data: settings } : { code: 403, message: 'Local preview: backend actions disabled.' }))
            return
          }
          if (['/', '/home', '/login', '/register'].includes(pathname)) {
            const template = `<!doctype html><html lang="zh-CN"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1"><link rel="icon" href="data:,"><title>3Z API · 首页星群整合预览</title></head><body><div id="app"></div><script>window.__APP_CONFIG__=${JSON.stringify(settings)};</script><script type="module" src="${fsUrl('integrated-main.ts')}"></script></body></html>`
            const html = await vite.transformIndexHtml(req.url, template)
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store' })
            res.end(html)
            return
          }
          next()
        })
      },
    },
    vue(),
  ],
  resolve: {
    alias: {
      '@': path.join(frontend, 'src'),
      'vue-i18n': require.resolve('vue-i18n/dist/vue-i18n.runtime.esm-bundler.js'),
    },
    dedupe: ['vue', 'pinia', 'vue-router'],
  },
  define: { __INTLIFY_JIT_COMPILATION__: true, 'import.meta.env.VITE_API_BASE_URL': JSON.stringify('/api/v1') },
  css: { postcss: { plugins: [tailwind({ ...tailwindConfig, content: [path.join(frontend, 'index.html'), path.join(frontend, 'src/**/*.{vue,js,ts,jsx,tsx}')] }), autoprefixer()] } },
  cacheDir: path.join(repo, '.cache/home-constellation-integrated-vite'),
  server: { host: '127.0.0.1', port: 62111, strictPort: true, fs: { allow: [root, frontend] } },
})
await server.listen()
console.log(`Homepage + constellation preview: http://127.0.0.1:62111/home (PID ${process.pid})`)
for (const signal of ['SIGINT', 'SIGTERM']) process.once(signal, async () => { await server.close(); process.exit(0) })

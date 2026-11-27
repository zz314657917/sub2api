<template>
  <section class="closing" aria-labelledby="closing-title">
    <div class="closing-card" v-reveal>
      <div class="closing-copy">
        <h2 id="closing-title">{{ copy.title }}</h2>
        <p>{{ copy.description }}</p>
      </div>
      <div class="closing-actions">
        <RouterLink v-if="authenticated" :to="dashboardPath" class="closing-primary">{{ copy.dashboard }}</RouterLink>
        <button v-else type="button" class="closing-primary" @click="emit('register')">{{ registrationEnabled ? copy.register : copy.login }}</button>
        <RouterLink v-if="canOpenModels" to="/models" class="closing-secondary">{{ copy.models }}</RouterLink>
      </div>
    </div>
  </section>

  <footer class="site-footer">
    <div class="site-footer-inner">
      <div class="site-footer-brand">
        <strong>{{ siteName }}</strong>
        <p>{{ copy.tagline }}</p>
      </div>
      <nav class="site-footer-groups" :aria-label="copy.links">
        <div>
          <h3>{{ copy.product }}</h3>
          <ul>
            <li v-if="canOpenModels"><RouterLink to="/models">{{ copy.pricing }}</RouterLink></li>
            <li><RouterLink to="/tutorial/getting-started">{{ copy.start }}</RouterLink></li>
            <li><RouterLink to="/tutorial">{{ copy.tutorials }}</RouterLink></li>
          </ul>
        </div>
        <div>
          <h3>{{ copy.help }}</h3>
          <ul>
            <li><a href="#faq">{{ copy.faq }}</a></li>
            <li><button type="button" @click="openSupportPopup">{{ copy.support }}</button></li>
            <li><RouterLink :to="dashboardPath">{{ copy.console }}</RouterLink></li>
          </ul>
        </div>
        <div v-if="legalDocuments.length">
          <h3>{{ copy.legal }}</h3>
          <ul>
            <li v-for="doc in legalDocuments" :key="doc.documentId"><RouterLink :to="`/legal/${encodeURIComponent(doc.documentId)}`">{{ doc.title }}</RouterLink></li>
          </ul>
        </div>
      </nav>
    </div>
    <p class="site-footer-bottom">&copy; {{ year }} {{ siteName }}. {{ copy.rights }}</p>
  </footer>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useAppStore } from '@/stores'
import { openSupportPopup } from '@/utils/supportPopup'
import { vReveal } from './landingMotion'
import { useSectionCopy } from './sectionCopy'
import { useCanOpenModelPlaza } from './useCanOpenModelPlaza'

const app = useAppStore()
const registrationEnabled = computed(() => app.cachedPublicSettings?.registration_enabled !== false)
const canOpenModels = useCanOpenModelPlaza()
const copy = useSectionCopy('closing')

defineProps<{ authenticated: boolean; dashboardPath: string; siteName: string; legalDocuments: { documentId: string; title: string }[] }>()
const emit = defineEmits<{ register: [] }>()
const year = new Date().getFullYear()
</script>

<style scoped>
.closing { position: relative; padding: 0 24px 80px; background: #f5f0e8; }
.closing-card { display: flex; align-items: center; justify-content: space-between; gap: 32px; max-width: 928px; margin: 0 auto; padding: 36px 44px; border: 1px solid #ded5ca; border-radius: 22px; background: #faf9f5; box-shadow: 0 20px 55px #4b342810; }
.closing h2 { margin: 0; color: #141413; font-size: 28px; font-weight: 500; letter-spacing: -0.8px; line-height: 1.3; }
.closing-copy p { margin: 9px 0 0; color: #6c6a64; font-size: 14px; line-height: 1.8; }
.closing-actions { display: flex; flex: 0 0 auto; align-items: center; gap: 22px; }
.closing-primary { display: inline-flex; align-items: center; justify-content: center; min-height: 48px; padding: 0 26px; border: 0; border-radius: 999px; background: #cc785c; color: #fffaf5; font: inherit; font-size: 15px; font-weight: 600; text-decoration: none; cursor: pointer; transition: background 150ms; }
.closing-primary:hover { background: #a9583e; }
.closing-secondary { color: #3d3d3a; font-size: 14px; text-decoration: underline; text-underline-offset: 4px; }
.closing-secondary:hover { color: #a9583e; }
.closing a:focus-visible, .closing button:focus-visible, .site-footer a:focus-visible, .site-footer button:focus-visible { outline: 2px solid #cc785c; outline-offset: 3px; border-radius: 6px; }
.site-footer { position: relative; padding: 56px 28px 28px; background: #efe9df; border-top: 1px solid #e0d7cb; }
.site-footer-inner { display: flex; justify-content: space-between; gap: 48px; max-width: 1152px; margin: 0 auto; }
.site-footer-brand strong { color: #25231f; font-size: 17px; font-weight: 650; }
.site-footer-brand p { margin: 10px 0 0; color: #8e8b82; font-size: 13px; line-height: 1.7; }
.site-footer-groups { display: flex; gap: 72px; }
.site-footer h3 { margin: 0 0 14px; color: #8e8b82; font-size: 12px; font-weight: 500; letter-spacing: 1px; }
.site-footer ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 11px; }
.site-footer li a, .site-footer li button { padding: 0; border: 0; background: transparent; color: #3d3d3a; font: inherit; font-size: 13.5px; text-decoration: none; cursor: pointer; }
.site-footer li a:hover, .site-footer li button:hover { color: #a9583e; }
.site-footer-bottom { max-width: 1152px; margin: 44px auto 0; padding-top: 20px; border-top: 1px solid #e0d7cb; color: #8e8b82; font-size: 12px; }
@media(max-width:760px) { .closing-card { flex-direction: column; align-items: flex-start; gap: 22px; padding: 28px 24px; } .site-footer-inner { flex-direction: column; gap: 32px; } .site-footer-groups { gap: 40px; } }
@media(max-width:640px) { .closing { padding: 0 20px 52px; } .closing h2 { font-size: 24px; } .closing-copy p { font-size: 13px; } .closing-actions { flex-wrap: wrap; gap: 16px; } .site-footer { padding: 40px 20px 24px; } .site-footer-groups { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 28px 24px; } .site-footer-bottom { margin-top: 32px; } }
</style>

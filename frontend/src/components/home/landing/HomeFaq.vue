<template>
  <section id="faq" class="faq" aria-labelledby="faq-title">
    <div class="faq-shell">
      <h2 id="faq-title">{{ copy.title }}</h2>
      <details v-for="([question, answer, label], i) in copy.entries" :key="i" :open="opened === i">
        <summary @click.prevent="opened = opened === i ? -1 : i">{{ question }}<span class="mark" aria-hidden="true"></span></summary>
        <div class="answer">
          <p>{{ answer }}</p>
          <a v-if="links[i]?.startsWith('#')" :href="links[i]">{{ label }} →</a>
          <RouterLink v-else-if="links[i]" :to="links[i]!">{{ label }} →</RouterLink>
        </div>
      </details>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useAppStore } from '@/stores'

import { useSectionCopy } from './sectionCopy'
import { useCanOpenModelPlaza } from './useCanOpenModelPlaza'

const canOpenModels = useCanOpenModelPlaza()
const copy = useSectionCopy('faq')
const opened = ref(0)
const app = useAppStore()
const links = computed(() => {
  const privacy = app.cachedPublicSettings?.login_agreement_documents?.find(doc => /^(隐私政策|privacy policy)$/i.test(doc.title?.trim() ?? ''))
  return ['/tutorial/getting-started', '#desktop-client', canOpenModels.value ? '/models' : undefined, '#observatory', privacy?.id ? `/legal/${encodeURIComponent(privacy.id)}` : undefined]
})
</script>

<style scoped>
.faq { scroll-margin-top: 80px; padding: 68px 24px 56px; background: #f5f0e8; color: #25231f; border-top: 1px solid #e6dfd8; }
.faq-shell { max-width: 928px; margin: 0 auto; }
.faq h2 { margin: 0 0 26px; font-size: clamp(30px, 3vw, 42px); line-height: 1.3; font-weight: 400; letter-spacing: -.04em; }
.faq details { border-bottom: 1px solid #d8d0c5; }
.faq details:first-of-type { border-top: 1px solid #d8d0c5; }
.faq summary { display: flex; align-items: center; justify-content: space-between; gap: 20px; padding: 18px 2px; font-size: 17px; line-height: 1.5; font-weight: 400; cursor: pointer; list-style: none; }
.faq summary::-webkit-details-marker { display: none; }
.faq summary:hover, .faq details[open] summary { color: #88472f; }
.mark { position: relative; flex: 0 0 14px; height: 14px; }
.mark::before, .mark::after { content: ''; position: absolute; inset: 6px 0 auto; height: 1px; background: currentColor; }
.mark::after { transform: rotate(90deg); }
.faq details[open] .mark::after { display: none; }
.answer { max-width: 66ch; padding: 0 2px 20px; color: #5a5852; font-size: 15px; line-height: 1.8; }
.answer p { margin: 0; }
.answer a { display: inline-block; margin-top: 8px; color: #88472f; text-underline-offset: 4px; text-decoration: underline; }
.faq :is(summary,a):focus-visible { outline: 2px solid #a9583e; outline-offset: 3px; }
@media (max-width: 640px) { .faq { padding: 44px 20px 36px; } .faq h2 { margin-bottom: 18px; } .faq summary { font-size: 16px; padding-block: 15px; } .answer { font-size: 14px; } }
</style>

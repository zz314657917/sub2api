<template>
  <section id="observatory" class="extra" aria-labelledby="obs-heading">
    <div class="wrap">
      <header v-reveal>
        <small>{{ copy.kicker }}</small>
        <h2 id="obs-heading">{{ copy.title }}</h2>
        <p>{{ copy.description }}</p>
      </header>
      <p class="strip"><code>gpt-6.2-astra</code></p>
      <div class="records">
        <article v-for="(record, i) in records" :key="record.round" v-reveal.self :style="{ '--entry-delay': `${i * 45}ms` }">
          <header><small>CH. 0{{ i + 1 }}</small><h3>{{ copy.names[i] }}</h3><p>{{ copy.labels[i] }}</p></header>
          <a :href="record.image" :aria-label="copy.view(copy.names[i], record.round)">
            <img :src="record.image" loading="lazy" width="329" height="206" :alt="copy.alts[i]">
          </a>
          <div class="details"><span>{{ copy.round(record.round) }}</span><p>{{ copy.time }} <b>{{ record.seconds }}</b> {{ copy.seconds }}</p></div>
        </article>
      </div>
      <p class="note">{{ copy.note }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { vReveal } from './landingMotion'
import { useSectionCopy } from './sectionCopy'

const copy = useSectionCopy('obs')
const records = [[655, 87.54], [62, 31.73], [1607, 90.76], [77, 249.19], [518, 86.87]].map(([round, seconds], i) => ({
  round, seconds, image: new URL(`./media/observatory/group-${i + 1}.png`, import.meta.url).href,
}))
</script>

<style scoped>
.extra { padding:64px 24px; background:#f7f4ed; color:#282720; border-top:1px solid #e6dfd8; scroll-margin-top:100px }
.wrap { max-width:1152px; margin:auto }
.extra small,.extra code { color:#85523f; font-size:12px; letter-spacing:.06em }
.extra h2 { margin:12px 0 8px; font-size:clamp(30px,3.5vw,46px); font-weight:400; line-height:1.25 }
.extra p { color:#625e55; line-height:1.7; margin:0 }
.extra .strip { margin:22px 0 12px; font-size:13px }
.strip code { background:#eee2d4; padding:5px 9px; border-radius:6px }
.records { display:grid; grid-template-columns:repeat(5,minmax(0,1fr)); gap:12px }
.records article { display:flex; flex-direction:column; background:#fffcf6; border:1px solid #ddd5c8; border-radius:14px; overflow:hidden }
.records header,.details { padding:14px }
.records header { flex:1 }
.records h3 { font-weight:600; font-size:16px; margin:6px 0 0 }
.records header p,.details,.extra .note { font-size:12px }
.records img { display:block; width:100%; height:auto }
.records a:focus-visible { outline:3px solid #ad6946; outline-offset:-3px }
.details span { color:#42604e }
.details p { margin:5px 0 }
.details b { font-size:24px; font-variant-numeric:tabular-nums }
.extra .note { margin-top:16px }
@media(max-width:1000px) { .records { grid-template-columns:repeat(3,minmax(0,1fr)) } }
@media(max-width:700px) { .records { grid-template-columns:repeat(2,minmax(0,1fr)) } .extra { padding-block:44px } }
@media(max-width:680px) { .extra { padding-inline:20px } }
@media(max-width:500px) { .records { grid-template-columns:1fr } }
</style>

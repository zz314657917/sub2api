<template>
  <section id="observatory" ref="section" :class="{ idle: !current }" aria-labelledby="obs-heading">
    <div v-if="current" class="wrap">
      <header>
        <div class="date"><Icon name="beaker" size="sm" />{{ copy.kicker }}</div>
        <h2 id="obs-heading">{{ copy.title }}</h2>
        <p>{{ stale ? copy.stale : copy.description }}</p>
      </header>
      <div class="album">
        <article aria-live="polite">
          <div class="title">
            <ModelIcon :model="current.model" size="28px" />
            <div><h3>{{ current.model }}</h3><span>{{ current.label }} · {{ copy.round(current.round) }}</span></div>
            <span class="state" :class="{ fail: current.failed }">
              <Icon :name="current.failed ? 'xCircle' : 'checkCircle'" size="sm" />
              {{ current.failed ? copy.failed : copy.success }}
            </span>
          </div>
          <div v-if="current.failed" class="empty"><Icon name="image" size="xl" />{{ copy.failed }}</div>
          <div v-else-if="broken.has(current.image_url)" class="empty">
            {{ copy.missing }}<button @click="broken.delete(current.image_url)">{{ copy.retry }}</button>
          </div>
          <a v-else class="shot" :href="current.image_url" target="_blank" rel="noopener noreferrer">
            <img :key="current.image_url" :src="current.image_url" loading="lazy" decoding="async"
              :alt="copy.view(current.label, current.model, current.round)" @error="broken.add(current.image_url)">
            <span><Icon name="zoomIn" size="sm" /></span>
          </a>
          <div class="meta">
            <span><Icon name="calendar" size="sm" /><time :datetime="current.tested_at">{{ formatter.format(new Date(current.tested_at)) }}</time></span>
            <span><Icon name="clock" size="sm" />{{ copy.time }} {{ (current.latency_ms / 1000).toFixed(2) }} {{ copy.seconds }}</span>
          </div>
        </article>
        <aside>
          <div class="tools">
            <h3>{{ copy.records }} <small>{{ shown.length }}</small></h3>
            <label>
              <span>{{ selectedGroup?.label ?? copy.all }}</span><Icon name="chevronDown" size="sm" />
              <select v-model="filter" :aria-label="copy.all" @change="selected = ''">
                <option value="">{{ copy.all }}</option>
                <option v-for="g in available" :key="g.key" :value="g.key">{{ g.label }}</option>
              </select>
            </label>
          </div>
          <div class="list">
            <button v-for="r in shown" :key="r.key" class="item" :aria-pressed="current.key === r.key" @click="selected = r.key">
              <img v-if="!r.failed && !broken.has(r.image_url)" :src="r.image_url" loading="lazy" alt="" @error="broken.add(r.image_url)">
              <span v-else class="placeholder"><ModelIcon :model="r.model" size="22px" /></span>
              <span class="name">{{ r.model }}<small>{{ r.label }}</small></span>
              <span class="stamp"><span :class="{ fail: r.failed }">{{ r.failed ? copy.failed : copy.success }}</span>
                <small>{{ shortTime.format(new Date(r.tested_at)) }}</small>
              </span>
            </button>
          </div>
        </aside>
      </div>
      <footer><span><Icon name="infoCircle" size="sm" />{{ copy.note }}</span></footer>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { useSectionCopy } from './sectionCopy'
import { useModelObservatory } from './useModelObservatory'

const section = ref<HTMLElement | null>(null)
const copy = useSectionCopy('obs')
const { locale } = useI18n({ useScope: 'global' })
const formatter = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'short' }))
const shortTime = computed(() => new Intl.DateTimeFormat(locale.value, { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }))
const { groups, stale } = useModelObservatory(section)
const filter = ref('')
const selected = ref('')
const broken = reactive(new Set<string>())
const available = computed(() => groups.value.filter(g => g.results.length))
const selectedGroup = computed(() => available.value.find(g => g.key === filter.value))
const rows = computed(() => available.value.flatMap(g => g.results.map((r, index) => ({
  ...r, label: g.label, group: g.key, key: r.image_url || JSON.stringify([g.key, r.model, r.tested_at, index])
}))).sort((a, b) => Date.parse(b.tested_at) - Date.parse(a.tested_at)))
const shown = computed(() => rows.value.filter(r => !selectedGroup.value || r.group === filter.value))
const current = computed(() => shown.value.find(r => r.key === selected.value) ?? shown.value[0])
watch(rows, list => {
  if (!selectedGroup.value) filter.value = ''
  const urls = new Set(list.map(r => r.image_url))
  for (const url of broken) if (!urls.has(url)) broken.delete(url)
  if (!list.some(r => r.key === selected.value)) selected.value = ''
})
</script>

<style scoped>
#observatory{--line:#e3dbcf;--muted:#746c61;--rust:#9b4729;--paper:#fffdf8;background:radial-gradient(ellipse at 17% 84%,#f3e6d8,transparent 54%),#f8f6f0;color:#24221d;padding:54px 26px 42px;scroll-margin-top:90px;font-size:14px;font-variant-numeric:tabular-nums}
.wrap{max-width:1120px;margin:auto}
header{margin-bottom:28px}
.date,.title,.state,.meta,.meta span,.tools,label,.item,.clear,footer,footer span,footer a,.empty button{display:flex;align-items:center;gap:8px}
.date{color:var(--rust);font-weight:600;font-size:13px}
time{font-weight:400;color:var(--muted);margin-left:10px}
h2{font-size:44px;font-weight:550;letter-spacing:0;line-height:1.25;margin:12px 0}
header p{font-size:16px;line-height:1.7;color:#5b564e;margin:0;text-wrap:balance}
.album{display:grid;grid-template-columns:1.42fr 1fr;background:var(--paper);border:1px solid #dbd4c7;border-radius:8px;overflow:hidden;box-shadow:0 14px 42px #5232100a}
article,aside{min-width:0}
article{padding:25px;align-self:center}
.title{gap:13px;margin-bottom:20px;color:var(--muted);font-size:13px}
h3{font-size:19px;font-weight:600;line-height:1.5;margin:0;color:#25231e}
.state{margin-left:auto;gap:5px;white-space:nowrap;color:#206049;background:#eaf4eb;border-radius:20px;padding:6px 10px}
.fail{color:#99401e}
.state.fail{background:#f9ece3}
button,label,select{cursor:pointer}
button:focus-visible,label:focus-within{outline:2px solid var(--rust);outline-offset:-2px}
.shot,.empty{display:block;width:100%;aspect-ratio:16/10;border-radius:8px;position:relative;overflow:hidden}
.shot{cursor:zoom-in}
img{display:block;width:100%;height:auto}
.shot img{position:absolute;inset:0;height:100%;object-fit:contain}
.shot span{position:absolute;right:12px;top:12px;width:34px;height:34px;display:grid;place-items:center;background:#fffdf8ee;border-radius:50%}
.empty{display:flex;flex-direction:column;justify-content:center;align-items:center;gap:9px;background:#f4f1ea;color:var(--muted)}
.empty b{font-size:18px;color:#49443c}
.empty p{margin:0}
.empty button,.clear,footer a{color:var(--rust)}
.empty button,.clear{padding:8px}
.meta,.tools,footer{justify-content:space-between}
.meta{margin-top:18px;font-size:13px;color:#615b52}
aside{border-left:1px solid var(--line);background:#fdfbf6;padding:20px 13px 10px;display:flex;flex-direction:column}
.tools{margin:0 8px 12px}
.tools small{color:var(--muted);font-size:14px;font-weight:400;margin-left:4px}
label{position:relative;background:var(--paper);border:1px solid var(--line);padding:7px 11px;border-radius:9px;font-size:13px;max-width:62%}
label span{overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
select{position:absolute;inset:0;width:100%;opacity:0}
.list{max-height:448px;overflow:auto;scrollbar-width:thin;scrollbar-color:#d5cebf transparent}
.item{width:100%;padding:4px 10px;gap:13px;text-align:left;border-radius:8px;border:1px solid transparent}
.item:hover{background:#f6f2e9}
.item[aria-pressed=true]{background:#fcf1e6;border-color:#d7ac8c}
.item img,.placeholder{width:63px;aspect-ratio:16/9;object-fit:cover;object-position:top;border-radius:6px;flex-shrink:0}
.placeholder{display:grid;place-items:center;background:#efede6}
.name{font-weight:600;font-size:15px}
.item small{display:block;font-size:12px;color:var(--muted);margin-top:1px;font-weight:400}
.stamp{margin-left:auto;text-align:right;color:#226046;font-size:12px}
.clear{align-self:center;margin-top:12px;font-size:13px}
footer{font-size:13px;color:#665e53;margin-top:20px}
@media(max-width:1020px){.album{grid-template-columns:1.22fr 1fr}article{padding:18px}aside{padding:15px 8px}.item{gap:8px;padding:8px}.item img,.placeholder{width:54px}.name{font-size:14px}.list{max-height:354px}}
@media(max-width:830px){#observatory{padding:40px 16px;scroll-margin-top:122px}.wrap{max-width:630px}.album{display:block}aside{border-left:0;border-top:1px solid var(--line)}h2{font-size:32px}header p{font-size:14px}header{margin-bottom:20px}footer{flex-wrap:wrap;font-size:12px}.list{max-height:248px;scroll-snap-type:y proximity}.meta{font-size:12px}.title{margin-bottom:14px;gap:8px}.tools h3,h3{font-size:16px}.state{font-size:12px;padding:5px 7px}.item img,.placeholder{width:64px}.item{min-height:62px;scroll-snap-align:start}.title,.item small{font-size:12px}.empty{font-size:12px;gap:4px}}
@media(max-width:380px){article{padding:12px}.title .state svg,.meta svg{display:none}h3,.tools h3{font-size:14px}.item{padding:7px 4px;gap:6px}.item img,.placeholder{width:44px}.name{font-size:12px}.item small{font-size:11px}.stamp{font-size:11px}label{font-size:12px;padding:7px}.tools{margin-inline:2px}}
.item .name,.title div{min-width:0;overflow-wrap:anywhere}
.item .stamp{flex-shrink:0}
#observatory.idle{padding:0;min-height:1px}
.shot{display:block}
</style>

<template>
  <div class="desk-layout">
    <div class="desk-copy"><small>{{ copy.kicker }}</small><h2>{{ copy.title }}</h2><p>{{ copy.description }}</p>
      <ol :aria-label="copy.stepsLabel"><li v-for="step in copy.steps" :key="step">{{ step }}</li></ol>
      <div class="flex flex-wrap gap-3">
        <a class="desktop-download" href="/downloads/luoyeai-windows-x64.exe" download="LuoyeAI-0.9.1-Windows-x64-Setup.exe">{{ copy.download }} <span>v0.9.1</span></a>
        <a class="desktop-download" href="/downloads/luoyeai-android-arm64.apk" download="LuoyeAI-0.1.8-Android-arm64.apk">{{ copy.androidDownload }} <span>v0.1.8</span></a>
      </div>
    </div>
    <figure v-reveal.self ref="win" class="window" :aria-label="copy.demo">
      <div class="devices" :class="{ handoff: stage >= phoneStage }" :style="{ '--lift': lift }">
      <div class="notebook"><div class="frame"><img class="backdrop" src="./media/desktop-welcome.png" loading="lazy" width="1242" height="799" :alt="copy.welcome">
        <template v-if="stage > 0"><img class="conversation backdrop" src="./media/desktop-conversation.png" :alt="copy.conversation">
          <div ref="thread" class="thread" :class="{ still: !running }" :aria-label="copy.thread">
            <p class="prompt">{{ copy.lines[1] }}</p>
            <p v-if="stage === 2" class="thinking"><i aria-hidden="true"></i>{{ copy.thinking }}</p>
            <p v-if="stage >= 3" class="reply">{{ typedReply }}</p>
            <p v-if="stage >= 4" class="prompt">{{ copy.lines[4] }}</p>
            <p v-if="stage === 5" class="thinking"><i aria-hidden="true"></i>{{ copy.thinking }}</p>
            <img v-if="stage >= 6" class="result" src="./media/leaf-first-frame.jpg" :alt="copy.frame">
            <p v-if="stage >= 7" class="prompt">{{ copy.lines[7] }}</p>
            <p v-if="stage === 8" class="thinking"><i aria-hidden="true"></i>{{ copy.thinking }}</p>
            <img v-if="stage > videoStage" class="result" src="./media/leaf-ending.jpg" :alt="copy.ending">
            <video v-else-if="stage === videoStage" ref="video" class="result" src="./media/leaf.mp4" poster="./media/leaf-first-frame.jpg" muted playsinline :aria-label="copy.clip" @ended="stage=holdStage" @error="stage=holdStage"></video>
          </div>
        </template>
      </div><div class="base" aria-hidden="true"></div></div>
      <div class="phone" :inert="stage < phoneStage" :aria-hidden="stage < phoneStage">
        <div class="glass"><div class="earpiece" aria-hidden="true"></div>
          <header class="phone-title">
            <span class="nav-disc" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="m14.5 5-7 7 7 7"/></svg></span>
            <div><strong>{{ copy.leaf }}</strong><small>{{ copy.shop }}</small></div>
            <span class="nav-disc" aria-hidden="true"><svg viewBox="0 0 24 24" fill="currentColor" stroke="none"><circle cx="5" cy="12" r="1.7"/><circle cx="12" cy="12" r="1.7"/><circle cx="19" cy="12" r="1.7"/></svg></span>
          </header>
          <div ref="history" class="history" tabindex="0" :aria-label="copy.history" @pointerdown="takeOver" @wheel.passive="takeOver" @keydown="takeOver">
            <p class="bubble">{{ copy.lines[1] }}</p><p>{{ copy.lines[3] }}</p>
            <p class="bubble">{{ copy.lines[4] }}</p><img src="./media/leaf-first-frame.jpg" loading="lazy" width="1152" height="768" :alt="copy.frame">
            <p class="bubble">{{ copy.lines[7] }}</p><small>{{ copy.clipLength }}</small><img src="./media/leaf-ending.jpg" loading="lazy" width="1152" height="768" :alt="copy.ending">
          </div>
          <div class="composer" aria-hidden="true"><div class="draft">{{ copy.draft }}</div><div class="tools">
            <svg viewBox="0 0 24 24"><path d="M12 5v14M5 12h14"/></svg>
            <span class="model"><svg viewBox="0 0 24 24"><path d="m12 3 8 3v5c0 5-4 8-8 10-4-2-8-5-8-10V6z"/></svg><span>{{ copy.model }}</span><svg viewBox="0 0 24 24"><path d="m6 9 6 6 6-6"/></svg></span>
            <svg viewBox="0 0 24 24"><rect x="9" y="3" width="6" height="12" rx="3"/><path d="M5 11a7 7 0 0 0 14 0m-7 7v3"/></svg>
            <span class="send"><svg viewBox="0 0 24 24"><path d="M12 19V5m-6 6 6-6 6 6"/></svg></span>
          </div></div>
        </div>
      </div></div>
      <figcaption><span>{{ stage < phoneStage ? copy.caption : copy.phoneCaption }}</span><div><button v-if="stage < phoneStage" type="button" @click="skip">{{ copy.skip }}</button> <button type="button" @click="toggle">{{ stage === doneStage ? copy.replay : paused ? copy.resume : copy.pause }}</button></div></figcaption>
    </figure>
  </div>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useSectionCopy } from './sectionCopy'
import { vReveal } from './landingMotion'

const copy = useSectionCopy('desktop')
const charMs = 55 / 1.5
const durations = computed(() => [1800, 1800, 3000, copy.value.lines[3].length * 55 + 4500, 1000, 3000, 3500, 2400, 3000].map(ms => ms / 1.5))
const videoStage = 9, holdStage = 10, phoneStage = 11, doneStage = 12
const win = ref<HTMLElement>(), thread = ref<HTMLElement>(), history = ref<HTMLElement>(), video = ref<HTMLVideoElement>()
const stage = ref(0), paused = ref(false), running = ref(false), stageMs = ref(0), lift = ref(0)
let observer: IntersectionObserver | undefined, motion: MediaQueryList | undefined
let visible = false, tick = 0, last = 0, elapsed = 0
const typedReply = computed(() => stage.value === 3 && !motion?.matches
  ? copy.value.lines[3].slice(0, 1 + Math.floor(stageMs.value / charMs)) : copy.value.lines[3])

function ease(t: number) { t = Math.min(1, Math.max(0, t)); return t * t * (3 - 2 * t) }
function bottom(el?: HTMLElement) { if (el) el.scrollTop = el.scrollHeight }
function scrollPhone(t: number) {
  const el = history.value
  if (!el) return
  lift.value = ease(t / 800)
  el.scrollTop = (el.scrollHeight - el.clientHeight) * (1 - ease((t - 1600) / 2500) + ease((t - 5600) / 2500))
}
function advance(now: number) {
  elapsed += now - last
  last = now
  if (stage.value === phoneStage) {
    scrollPhone(elapsed)
    if (elapsed >= 8150) { stage.value = doneStage; return }
  } else {
    if (stage.value === 3 && Math.floor(elapsed / charMs) !== Math.floor(stageMs.value / charMs)) {
      stageMs.value = elapsed
      nextTick(() => bottom(thread.value))
    }
    if (elapsed >= (durations.value[stage.value] ?? 550)) { stage.value++; return }
  }
  tick = requestAnimationFrame(advance)
}
function stop() {
  if (tick) cancelAnimationFrame(tick)
  running.value = false
  video.value?.pause()
}
function sync() {
  stop()
  if (document.hidden || !visible || paused.value || stage.value === doneStage) return
  running.value = true
  if (stage.value === videoStage) {
    const v = video.value
    v?.play()?.catch(() => {
      if (video.value === v && running.value && v.paused) { paused.value = true; stop() }
    })
  } else {
    last = performance.now()
    tick = requestAnimationFrame(advance)
  }
}
watch(stage, async id => {
  stop()
  if (id === phoneStage && motion?.matches) { stage.value = doneStage; return }
  elapsed = stageMs.value = 0
  if (id < phoneStage) lift.value = 0
  else if (id === doneStage) lift.value = 1
  await nextTick()
  bottom(thread.value)
  if (id === phoneStage || (id === doneStage && motion?.matches)) bottom(history.value)
  sync()
})
function takeOver() { if (stage.value === phoneStage) { stage.value = doneStage; paused.value = false } }
function skip() { paused.value = false; stage.value = motion?.matches ? doneStage : phoneStage }
function toggle() {
  if (stage.value === doneStage) { paused.value = false; stage.value = 0 }
  else { paused.value = !paused.value; sync() }
}
function reduced() { if (motion?.matches) { stop(); stage.value = doneStage; lift.value = 1 } }
onMounted(() => {
  motion = window.matchMedia?.('(prefers-reduced-motion: reduce)')
  reduced()
  motion?.addEventListener?.('change', reduced)
  if ('IntersectionObserver' in window && win.value) {
    let started = false
    observer = new IntersectionObserver(([e]) => {
      if (e.intersectionRect.height >= Math.min(e.boundingClientRect.height, e.rootBounds?.height ?? innerHeight) / 2) started = true
      const now = started && e.isIntersecting
      if (visible !== now) { visible = now; sync() }
    }, { threshold: [0, 0.25, 0.5] })
    observer.observe(win.value)
  } else {
    // Show the last frame, but allow the visitor to replay explicitly.
    visible = true
    stage.value = doneStage
  }
  document.addEventListener('visibilitychange', sync)
})
onBeforeUnmount(() => {
  visible = false
  stop()
  observer?.disconnect()
  motion?.removeEventListener?.('change', reduced)
  document.removeEventListener('visibilitychange', sync)
})
</script>
<style scoped>
.desk-layout{position:relative;z-index:1;display:grid;width:min(1400px,94%);margin:auto;padding:64px 0;grid-template-columns:minmax(0,.68fr) minmax(0,1.32fr);gap:clamp(24px,3vw,48px);align-items:center;color:#26251f;pointer-events:none}.desk-copy,.window{pointer-events:auto}.desk-copy{padding:18px 0;background:radial-gradient(ellipse at center,#faf9f5 40%,transparent 75%)}.desk-copy small{color:#99563e;font-size:13px}.desk-copy h2{font-size:clamp(32px,3.8vw,54px);font-weight:550;letter-spacing:-.05em;line-height:1.2;margin:12px 0}.desk-copy p{color:#656258}.desk-copy ol{list-style:none;padding:0;display:flex;flex-wrap:nowrap;white-space:nowrap;gap:clamp(4px,.6vw,8px);margin:20px 0}.desk-copy li{font-size:13px}.desk-copy li+li:before{content:'→';color:#99563e;margin-right:clamp(4px,.6vw,8px)}.desktop-download{display:inline-flex;align-items:center;gap:10px;padding:11px 18px;border-radius:10px;color:white;background:#292721;text-decoration:none}.desktop-download span{font-size:12px;color:#e5dfd6}.desk-copy .mobile-downloads{display:flex;align-items:center;flex-wrap:wrap;gap:6px 12px;margin-top:12px;font-size:13px}.mobile-downloads a{color:#87492e;text-decoration:underline;text-underline-offset:3px}.window{min-width:0;border-radius:14px;overflow:hidden;border:1px solid #cec6b9;background:white;box-shadow:0 18px 50px #50442e20;margin:0}.frame{position:relative;container-type:inline-size}.backdrop{display:block;width:100%;height:auto}.conversation{position:absolute;inset:0}.thread{position:absolute;inset:14% 1% 19.3% 27%;display:flex;flex-direction:column;align-items:flex-start;overflow:auto;overscroll-behavior:contain;gap:1.25cqw;padding:2.5% 3.4%;background:white;font-size:clamp(11px,1.35cqw,17px);line-height:1.45;scrollbar-width:thin}.thread>*{flex-shrink:0;margin:0}.prompt{align-self:flex-end;max-width:86%;background:#eeebe6;color:#292622;border-radius:12px;padding:.65em .95em}.thinking{display:flex;align-items:center;gap:.6em;color:#72695d;font-size:.94em}.thinking i{width:.95em;height:.95em;border:2px solid #e5d7cf;border-top-color:#bd755c;border-radius:100%}.reply{max-width:86%;color:#39362f;line-height:1.65}.result{display:block;width:72%;height:auto;aspect-ratio:3/2;object-fit:contain;background:#f4f1eb;border-radius:6px}.window figcaption{display:flex;align-items:center;justify-content:space-between;border-top:1px solid #e5dfd5;padding:8px 16px;color:#71695d;font-size:12px}.window figcaption button{border-radius:6px;padding:5px 12px;color:#704630;background:#eee5da;cursor:pointer}.window button:focus-visible{outline:2px solid #aa6041}@media(max-width:760px){.desk-layout{grid-template-columns:1fr;gap:20px;padding:40px 0}.desk-copy{padding:0}.thread{gap:6px}.result{width:78%}}
.window{border:0;border-radius:0;background:none;box-shadow:none;overflow:visible}
.devices{position:relative;isolation:isolate;container-type:inline-size;aspect-ratio:1.62;--lift:0}
.notebook{position:absolute;z-index:2;top:50%;left:2.5%;width:87%;transform-origin:15% 50%;transform:translateY(-50%) scale(calc(1 - .12 * var(--lift)));filter:drop-shadow(0 12px 12px #4d443123)}
.frame{border:clamp(4px,.65vw,10px) solid #343434;border-radius:12px 12px 5px 5px;overflow:hidden;background:#343434}
.base{position:relative;width:106%;height:clamp(5px,.8vw,11px);margin-left:-3%;border-radius:2px 2px 36% 36% / 2px 2px 85% 85%;background:linear-gradient(#d8d6d3,#b4b3b1 60%,#888886)}
.base:before{content:'';display:block;width:13%;height:44%;margin:auto;background:#999997;border-radius:0 0 4px 4px}
.phone{position:absolute;z-index:1;right:1%;top:50%;width:clamp(165px,33%,280px);aspect-ratio: .53;padding:5px;border-radius:32px;background:linear-gradient(130deg,#898783,#30302f 38%,#282728 72%,#96938e);box-shadow:0 10px 25px #372e262c;transform-origin:right center;transform:translate(calc(-12cqw * var(--lift)),-50%) scale(calc(.66 + .34 * var(--lift)));pointer-events:none}
.handoff .phone{z-index:3;pointer-events:auto}
.glass{height:100%;display:flex;flex-direction:column;overflow:hidden;border-radius:27px;background:white;color:#1a1918;font:clamp(11px,1.55cqw,14px)/1.56 -apple-system,BlinkMacSystemFont,'PingFang SC','Microsoft YaHei',sans-serif}
.earpiece{width:18%;height:5px;flex:none;margin:6px auto 5px;border-radius:10px;background:#252525}
.phone-title{display:grid;grid-template-columns:auto 1fr auto;align-items:center;gap:.5em;padding:.3em .95em .6em;text-align:center}.phone-title strong,.phone-title small{display:block}.phone-title strong{font-size:1em;font-weight:600}.phone-title small,.history small{font-size:.78em;color:#6e6962}.nav-disc{display:grid;place-items:center;width:2.65em;height:2.65em;border-radius:50%;border:1px solid #e8e5df;background:#faf9f7;box-shadow:0 1px 3px #211e1914}.glass svg{width:1.3em;height:1.3em;flex:none}.glass svg:not([fill]){fill:none;stroke:currentColor;stroke-linecap:round;stroke-linejoin:round;stroke-width:2}
.history{overflow-y:auto;overscroll-behavior:contain;scrollbar-width:thin;min-height:0;flex:1;padding:.75em 1em 1em}.history>*{margin:0 0 1em}.history>:last-child{margin-bottom:0}.history img{display:block;width:100%;height:auto;border-radius:.65em}.history .bubble{width:fit-content;max-width:83%;margin-left:auto;background:#eeece7;padding:.625em .875em;border-radius:1.25em 1.25em .375em 1.25em;line-height:1.44}.history small{display:block;margin-bottom:.35em}
.composer{position:relative;flex:none;margin:.35em .75em .8em;padding:.375em .375em .25em;border:1px solid #e8e5df;border-radius:1.375em;background:#faf9f7;box-shadow:0 2px 7px #1a191810,0 1px 2px #1a19180d}.draft{padding:.45em .6em .7em;color:#6e6962}.tools{display:flex;align-items:center;gap:.55em;padding:.12em .2em .15em .45em}.model{margin-left:auto;display:flex;align-items:center;gap:.24em;white-space:nowrap;font-size:.79em;color:#57534e}.model{min-width:0}.model span{overflow:hidden;text-overflow:ellipsis}.model svg{width:1em;height:1em}.send{display:grid;place-items:center;flex:none;width:2.15em;height:2.15em;border-radius:50%;color:white;background:#1a1918}
.window figcaption{border:0;padding:12px 3px 0;gap:10px;flex-wrap:wrap}.window figcaption small{margin-left:8px;color:#797165;font-size:11px}.window figcaption button{min-height:34px}
@media(max-width:760px){.devices{height:clamp(365px,96vw,495px);aspect-ratio:auto}.phone{width:clamp(180px,53%,246px);transform:translate(calc(-22cqw * var(--lift)),-50%) scale(calc(.57 + .43 * var(--lift)))}.notebook{opacity:calc(1 - .9 * var(--lift))}.glass{font-size:13px}.frame{border-radius:8px 8px 3px 3px}}
@media(prefers-reduced-motion:no-preference){
  .thread>*{animation:message-in .227s ease-out backwards}
  .thread>.prompt{animation-duration:.147s}
  .thinking i{animation:thinking-spin .85s linear infinite}
  .thread.still>*,.thread.still .thinking i{animation-play-state:paused}
}
@keyframes message-in{from{opacity:0;transform:translateY(8px)}to{opacity:1;transform:translateY(0)}}
@keyframes thinking-spin{to{transform:rotate(360deg)}}
</style>

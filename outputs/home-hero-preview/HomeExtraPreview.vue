<template>
  <section v-if="kind === 'observatory'" id="observatory" class="extra" aria-labelledby="obs-heading"><div class="wrap">
    <header v-reveal><small>模型实测</small><h2 id="obs-heading">高智商，看得见</h2><p>实时监测模型状态，异常、降智、线路波动及时发现和调整。</p></header>
    <p class="strip"><code>gpt-6.2-astra</code></p>
    <div class="records"><article v-for="(r,i) in records" :key="r.label" v-reveal.self :style="{ '--entry-delay': `${i * 45}ms` }"><header><small>CH. 0{{ i+1 }}</small><h3>{{ r.name }}</h3><p>{{ r.label }}</p></header><a :href="r.image" :aria-label="`查看${r.name}（${r.label}）第 ${r.round} 轮图片`"><img :src="r.image" loading="lazy" width="329" height="206" :alt="r.alt"></a><div class="details"><span>生成成功 · 第 {{ r.round }} 轮</span><p>生成耗时 <b>{{ r.seconds }}</b> 秒</p></div></article></div>
    <p class="note">本站实测快照 · 11 月 23–24 日。单次绘图不代表模型的完整能力。</p>
  </div></section>
  <section v-else id="desktop-client" class="extra" aria-labelledby="client-heading"><div class="wrap client"><div v-reveal><small>DESKTOP / 02</small><h2 id="client-heading">落叶AI桌面端</h2><p>发布后，可在这里下载客户端安装包。</p><button type="button" disabled>下载暂未开放</button></div><figure><div class="bar"><i></i><i></i><i></i><span>落叶AI桌面端</span></div><div class="face"><b>落叶AI</b><span>桌面客户端</span></div><figcaption>客户端展示位 · 非实机截图</figcaption></figure></div></section>
</template>
<script setup lang="ts">
defineProps<{kind:'observatory' | 'desktop'}>()
const records = [
  ['官方GPT','稳定不降智','655','11/24 23:43','87.54','海边骑行的鹈鹕和黄色小动物'],
  ['官方GPT不降智-八倍速','强制ultra-fast','62','11/24 23:42','31.73','海边骑行的熊猫和黄色小动物'],
  ['官方GPT-Pro分组','稳定','1607','11/24 23:50','90.76','鹈鹕载着黄色小动物在海边骑行'],
  ['官方GPT','官key满血','77','11/23 14:49','249.19','熊猫与黄色小动物骑行在海岸公路'],
  ['特价GPT分组','动态定价','518','11/24 23:17','86.87','戴帽子的熊猫载着黄色小动物骑行'],
].map(([name,label,round,time,seconds,alt],i)=>({name,label,round,time,seconds,alt,image:new URL(`./observatory/group-${i+1}.png`, import.meta.url).href}))
</script>
<style scoped>
.extra{padding:64px 24px;background:#f7f4ed;color:#282720;border-top:1px solid #e6dfd8;scroll-margin-top:100px}.wrap{max-width:1200px;margin:auto}.extra small,.extra code{color:#85523f;font-size:12px;letter-spacing:.06em}.extra h2{margin:12px 0 8px;font-size:clamp(30px,3.5vw,46px);font-weight:550;line-height:1.25}.extra p{color:#625e55;line-height:1.7;margin:0}.extra .strip{margin:22px 0 12px;font-size:13px}.strip code,.client button{background:#eee2d4;padding:5px 9px;border-radius:6px}.records{display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:12px}.records article{display:flex;flex-direction:column;background:#fffcf6;border:1px solid #ddd5c8;border-radius:14px;overflow:hidden}.records header,.details{padding:14px}.records header{flex:1}.records h3{font-weight:600;font-size:16px;margin:6px 0 0}.records header p,.details,.extra .note{font-size:12px}.records img{display:block;width:100%;height:auto}.records a:focus-visible{outline:3px solid #ad6946;outline-offset:-3px}.details span{color:#42604e}.details p{margin:5px 0}.details b{font-size:24px;font-variant-numeric:tabular-nums}.extra .note{margin-top:16px}.client{display:grid;grid-template-columns:4fr 5fr;align-items:center;gap:36px;padding:clamp(24px,4vw,56px);border:1px solid #ded4c7;border-radius:20px;background:#faf7f0}.client button{margin-top:18px;padding:10px 20px;border-radius:24px;color:#704d3c;cursor:not-allowed}.client figure{margin:0;background:#2c2b27;color:#faf4e8;border-radius:12px;overflow:hidden}.bar,.client figcaption{padding:10px 14px;font-size:11px;color:#d1cbc0}.bar{display:flex;gap:5px;align-items:center;border-bottom:1px solid #ffffff22}.bar i{width:7px;height:7px;border-radius:50%;background:#c48262}.bar i:nth-child(2){background:#cfb484}.bar i:nth-child(3){background:#91a392}.bar span{margin-left:auto}.face{display:grid;place-content:center;text-align:center;min-height:190px;background:radial-gradient(ellipse at 75% 95%,#604936,transparent 60%)}.face b{font-size:38px}.face span{font-size:13px;color:#d1b99f}@media(max-width:1000px){.records{grid-template-columns:repeat(3,minmax(0,1fr))}}@media(max-width:700px){.records{grid-template-columns:repeat(2,minmax(0,1fr))}.client{grid-template-columns:1fr}.extra{padding:44px 20px}}@media(max-width:500px){.records{grid-template-columns:1fr}}
#observatory .wrap{max-width:1152px}
#obs-heading{font-weight:400}
@media (680px < width <= 700px){#observatory{padding-inline:24px}}
</style>

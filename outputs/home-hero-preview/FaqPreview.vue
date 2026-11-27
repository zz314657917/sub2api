<template>
  <section id="faq" class="faq" aria-labelledby="faq-title">
    <div class="faq-shell">
      <h2 id="faq-title">常见问题</h2>
      <details v-for="(item, i) in items" :key="item.question" :open="opened === i">
        <summary @click.prevent="opened = opened === i ? -1 : i">{{ item.question }}<span class="mark" aria-hidden="true"></span></summary>
        <div class="answer">
          <p>{{ item.answer }}</p>
          <a v-if="item.anchor" :href="item.anchor">{{ item.label }} →</a>
          <RouterLink v-else-if="item.to" :to="item.to">{{ item.label }} →</RouterLink>
        </div>
      </details>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useAppStore } from '@/stores'

const opened = ref(0)
const app = useAppStore()
const items = computed(() => {
  const privacy = app.cachedPublicSettings?.login_agreement_documents?.find(doc => doc.title?.trim() === '隐私政策')
  return [
    { question: '我在用 Codex 或 Claude Code，要改哪些配置？', answer: '先在控制台创建 API 密钥，再按所用工具的教程填写接口地址、密钥和模型名。两种工具的配置方式不同，选对应的示例即可。', label: '查看接入教程', to: '/tutorial/getting-started' },
    { question: '用落叶 AI 桌面端，需要写代码吗？', answer: '不需要。填入默认密钥后，就可以在对话框里描述想做的事。Windows x64 用户可以在上方客户端区下载安装包。', label: '查看演示与下载', anchor: '#desktop-client' },
    { question: '同一个模型，为什么不同分组价格不一样？', answer: '不同分组的计费倍率可能不同。比较价格时，先选同一个模型，再看各组的输入和输出单价。', label: '查看模型与价格', to: '/models' },
    { question: '怎么判断哪个分组适合我？', answer: '如果你主要用来画图，可以先对照各组的实测图片和生成耗时，再用自己常用的提示词试一次。单次结果不代表每次的表现。', label: '对照分组实测', anchor: '#observatory' },
    { question: '落叶 AI 是官方平台吗？我的请求会发给谁？', answer: '不是。落叶 AI 是第三方 API 网关，你的请求会由网关转发给对应的模型服务。', label: '查看隐私政策', to: privacy ? `/legal/${encodeURIComponent(privacy.id)}` : undefined },
    { question: '在哪里看每次调用花了多少？', answer: '登录控制台后打开用量记录，按时间、模型或密钥筛选，就能找到对应的调用和扣费。' },
  ]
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

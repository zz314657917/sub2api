import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

// Section copy follows the application locale without modifying its lazy-loaded bundles.
const zh = {
  desktop: {
    kicker: '桌面客户端', title: '落叶AI桌面端', description: '在对话里写提示词、生成图片，再把图片做成短片。',
    stepsLabel: '客户端使用步骤', steps: ['注册', '下载客户端', '填入密钥', '开始使用'], download: '下载 Windows x64 版', androidDownload: '下载 Android ARM64 版',
    demo: '桌面与手机界面演示', welcome: '落叶AI桌面端欢迎页', conversation: '桌面端对话窗口与项目列表', thread: '街角书店创作对话', thinking: '思考中…',
    frame: '书店首帧：墨绿色橱窗下摆着木长凳，门前的水洼映着壁灯', ending: '成片末帧：橙叶浮在水洼中', clip: '六秒样片：橙叶落进水洼，涟漪荡开灯影',
    leaf: '一叶落水', shop: '街角书店', history: '一叶落水对话记录，可上下滚动', clipLength: '成片 · 00:06', draft: '接着说…', model: '电脑默认模型',
    caption: '桌面创作 · 界面演示', phoneCaption: '手机对话 · 界面演示', skip: '直接看手机端', replay: '重播', resume: '继续', pause: '暂停',
    lines: {
      1: '我想拍一片叶子落进水里的瞬间，背景是街角书店。第一帧该怎么画？',
      3: '让墨绿色的书店橱窗占画面一半，窗下摆一条木长凳。左上角留一点树枝，前景留给门前的水洼，正好映出墙上那盏暖灯。',
      4: '就按这个构图，先画一张。',
      7: '用这张图做个 6 秒短片吧。镜头别动，让一片橙叶从左上慢慢飘下来。落水时溅起一点水花，最后叶子浮着，水纹一圈圈推开灯影。',
    },
  },
  price: {
    kicker: '模型价格对比示例', title: '同样的用量，要花多少钱？', description: '以下以每百万 Token 为单位，演示如何比较输入和输出费用，不是当前报价。',
    group: '模型 / 分组', reference: '参考价示例 · USD', local: '分组价示例 · CNY', saving: '预计节省', input: '输入', output: '输出',
    discount: (n: string) => `约省 ${n}%`, note: (fx: number) => `节省比例按示例汇率（1 美元 ≈ ${fx} 元人民币）估算，最新价格以模型广场为准。`,
    cta: '查看完整价格表', gpt: '特价 GPT 分组', claude: 'Claude MAX 分组',
  },
  usage: {
    kicker: '调用之后，看看花了多少', title1: '每次调用，', title2: '都有一条记录。', description: '每条用量记录列出模型、Token、耗时和费用。',
    points: [['按密钥分开看', '每个项目用一把密钥，分别查看用量。'], ['按模型和时间筛选', '找到某个模型在指定时段的花费。'], ['导出 CSV', '需要对账时，直接导出明细。']],
    cta: '查看模型与价格', filter: '按密钥筛选示例数据', all: '全部密钥', sample: '账单示例', requests: '请求', tokens: 'Token', cost: '费用', caption: '用量明细示例',
    time: '时间', model: '模型', key: '密钥', input: '输入', output: '输出', duration: '耗时', note: '示例数据，不代表实际价格', prices: '价格以模型广场为准',
  },
  obs: {
    kicker: '模型实测 · 快照示例', title: '看一看各分组的出图结果', description: '点开图片，可以对照不同分组生成的画面和各自的耗时。',
    names: ['GPT 分组', 'GPT 高速分组', 'GPT Pro 分组', 'GPT 分组', '特价 GPT 分组'],
    labels: ['标准线路', 'Ultra-fast', 'Pro', 'API Key 线路', '动态定价'],
    alts: ['海边骑行的鹈鹕和黄色小动物', '海边骑行的熊猫和黄色小动物', '鹈鹕载着黄色小动物在海边骑行', '熊猫与黄色小动物骑行在海岸公路', '戴帽子的熊猫载着黄色小动物骑行'],
    view: (name: string, round: number) => `查看${name}第 ${round} 轮图片`, round: (n: number) => `生成成功 · 第 ${n} 轮`, time: '生成耗时', seconds: '秒',
    note: '本站绘图实测快照示例 · 2026 年 11 月 23–24 日。单次结果不代表模型的完整能力，也不是实时线路状态。',
  },
  faq: {
    title: '常见问题', entries: [
      ['我在用 Codex 或 Claude Code，要改哪些配置？', '先在控制台创建 API 密钥，再按所用工具的教程填写接口地址、密钥和模型名。两种工具的配置方式不同，选对应的示例即可。', '查看接入教程'],
      ['用落叶 AI 桌面端，需要写代码吗？', '不需要。填入密钥后，就可以在对话框里描述想做的事。Windows x64 用户可以在上方客户端区下载安装包。', '查看演示与下载'],
      ['同一个模型，为什么不同分组价格不一样？', '不同分组的计费倍率可能不同。比较价格时，先选同一个模型，再看各组的输入和输出单价。', '查看模型与价格'],
      ['怎么判断哪个分组适合我？', '如果你主要用来画图，可以先对照各组的示例图片和生成耗时，再用自己常用的提示词试一次。单次结果不代表每次的表现。', '对照分组实测'],
      ['落叶 AI 是官方平台吗？我的请求会发给谁？', '不是。落叶 AI 是第三方 API 网关，你的请求会由网关转发给对应的模型服务。', '查看隐私政策'],
      ['在哪里看每次调用花了多少？', '登录控制台后打开用量记录，按时间、模型或密钥筛选，就能找到对应的调用和扣费。'],
    ],
  },
  closing: {
    title: '开始使用', description: '创建 API 密钥，填入接口地址，即可发出第一条请求。', dashboard: '前往仪表盘', register: '注册账号', login: '登录', models: '查看模型与价格',
    tagline: '兼容 OpenAI 与 Anthropic 接口的 API 网关。', links: '页脚链接', product: '产品', pricing: '模型与价格', start: '快速开始', tutorials: '教程', help: '帮助',
    faq: '常见问题', support: '联系客服', console: '控制台', legal: '条款', rights: '保留所有权利。',
  },
}

const en: typeof zh = {
  desktop: {
    kicker: 'Desktop client', title: 'Luoye AI Desktop', description: 'Write a prompt, create an image, then turn it into a short film — all in one conversation.',
    stepsLabel: 'Client setup steps', steps: ['Sign up', 'Download', 'Add your key', 'Start a chat'], download: 'Download for Windows x64', androidDownload: 'Download for Android ARM64',
    demo: 'Desktop and mobile interface demo', welcome: 'Luoye AI desktop welcome screen', conversation: 'Desktop chat window and project list', thread: 'Creating a bookshop scene', thinking: 'Thinking…',
    frame: 'Opening frame: a bench under a dark green shop window, with a wall lamp reflected in a puddle', ending: 'Final frame: an orange leaf floating in the puddle', clip: 'Six-second clip of an orange leaf falling into a puddle and rippling the lamplight',
    leaf: 'A falling leaf', shop: 'Corner bookshop', history: 'Scrollable chat history for A falling leaf', clipLength: 'Film · 00:06', draft: 'Continue the conversation…', model: 'Desktop model',
    caption: 'Desktop creation · Interface demo', phoneCaption: 'Mobile chat · Interface demo', skip: 'Skip to mobile', replay: 'Replay', resume: 'Resume', pause: 'Pause',
    lines: {
      1: 'I want to film a leaf falling into a puddle outside a corner bookshop. How should I frame the opening shot?',
      3: 'Fill half the frame with the dark green shop window and put a wooden bench beneath it. Leave a branch in the top left and a puddle in the foreground, reflecting the warm light of the wall lamp.',
      4: 'Let’s draw the opening frame like that.',
      7: 'Make this a six-second film. Keep the camera still as an orange leaf drifts in from the top left. It splashes down, then floats as ripples spread through the reflected light.',
    },
  },
  price: {
    kicker: 'Sample price comparison', title: 'What does the same usage cost?', description: 'Compare input and output costs per million tokens. These are examples, not current quotes.',
    group: 'Model / group', reference: 'Sample reference · USD', local: 'Sample group rate · CNY', saving: 'Estimated savings', input: 'Input', output: 'Output',
    discount: n => `About ${n}% less`, note: fx => `Savings use an illustrative exchange rate of USD 1 ≈ CNY ${fx}. Check the model catalog for current prices.`,
    cta: 'View all prices', gpt: 'Value GPT group', claude: 'Claude MAX group',
  },
  usage: {
    kicker: 'After the request', title1: 'See the cost', title2: 'of each request.', description: 'Each usage record lists the model, token counts, duration and charge.',
    points: [['Separate projects by key', 'Use a different key for each project to track its usage.'], ['Filter by model and time', 'See what a model cost over a particular period.'], ['Export a CSV', 'Download the details to reconcile your bill.']],
    cta: 'View models and prices', filter: 'Filter sample data by API key', all: 'All keys', sample: 'Sample bill', requests: 'Requests', tokens: 'Tokens', cost: 'Cost', caption: 'Sample usage records',
    time: 'Time', model: 'Model', key: 'Key', input: 'Input', output: 'Output', duration: 'Duration', note: 'Illustrative data, not actual charges', prices: 'See the model catalog for prices',
  },
  obs: {
    kicker: 'Model tests · Sample snapshots', title: 'Compare images from different groups', description: 'Open an image to inspect the result and compare how long each group took.',
    names: ['GPT group', 'High-speed GPT group', 'GPT Pro group', 'GPT group', 'Value GPT group'], labels: ['Standard route', 'Ultra-fast', 'Pro', 'API key route', 'Dynamic pricing'],
    alts: ['A pelican and a small yellow animal cycling by the sea', 'A panda and a small yellow animal cycling by the sea', 'A pelican carrying a small yellow animal on a seaside bike ride', 'A panda and a small yellow animal on a coastal road', 'A panda in a hat cycling with a small yellow animal'],
    view: (name, round) => `Open image from ${name}, round ${round}`, round: n => `Completed · Round ${n}`, time: 'Generation time', seconds: 's',
    note: 'Sample snapshots from image tests on November 23–24, 2026. A single result does not represent overall model capability or live route status.',
  },
  faq: {
    title: 'Frequently asked questions', entries: [
      ['What do I need to change in Codex or Claude Code?', 'Create an API key in the console, then follow the guide for your tool to set the endpoint, key and model name. The two tools use different configurations.', 'Read the setup guide'],
      ['Do I need to write code to use Luoye AI Desktop?', 'No. Enter your API key and describe what you want in the chat. Windows x64 users can download the installer in the desktop section above.', 'See the demo and download'],
      ['Why do groups charge different prices for the same model?', 'Groups can use different billing multipliers. Choose the same model, then compare the input and output rates for each group.', 'View models and prices'],
      ['How do I choose a group?', 'For image generation, compare the example images and generation times, then try a prompt you use regularly. Results vary between runs.', 'Compare sample results'],
      ['Is Luoye AI an official provider? Where do my requests go?', 'No. Luoye AI is a third-party API gateway that forwards requests to the corresponding model service.', 'Read the privacy policy'],
      ['Where can I see how much a request cost?', 'Sign in to the console and open your usage records. Filter by time, model or key to find the request and its charge.'],
    ],
  },
  closing: {
    title: 'Get started', description: 'Create an API key and set the endpoint to send your first request.', dashboard: 'Go to dashboard', register: 'Create an account', login: 'Sign in', models: 'View models and prices',
    tagline: 'An API gateway compatible with OpenAI and Anthropic APIs.', links: 'Footer links', product: 'Product', pricing: 'Models and prices', start: 'Quick start', tutorials: 'Tutorials', help: 'Help',
    faq: 'FAQ', support: 'Contact support', console: 'Console', legal: 'Legal', rights: 'All rights reserved.',
  },
}

export function useSectionCopy<K extends keyof typeof zh>(section: K) {
  const { locale } = useI18n({ useScope: 'global' })
  return computed(() => (locale.value === 'zh' ? zh : en)[section])
}

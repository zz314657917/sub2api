import { imageModelFamilies } from '@/utils/imageModelCatalog'
import { imageReference, postSample, querySample, referenceImage, type ImageBody, type ImageSample } from './imageGuideContract'
import type { MediaApiGuide } from './mediaApiGuideTypes'

type Fields = MediaApiGuide['fields']
const scene = '一束黄色郁金香，柔和的窗边自然光。'
const edit = { prompt: '保留花朵的形状，把花瓣改为淡蓝色。', image_urls: [referenceImage] }
function page(family: string, model: string, label: string, fields: Fields, options: { body?: ImageBody; edit?: boolean; variants?: ImageSample[] } = {}) {
  const examples: [ImageSample, ...ImageSample[]] = [['生成', { model, prompt: scene, ...options.body }]]
  if (options.edit) examples.push(['参考图编辑', { model, ...edit }])
  examples.push(...options.variants ?? [])
  if (!fields.some(([name]) => name === 'prompt')) fields.unshift(['prompt', '描述目标画面；使用参考图时说明要保留和修改的地方。'])
  return imageReference(family, label, model.replace(/\./g, '-'), fields, examples)
}
const refLimit = (n: number): Fields[number] => ['image_urls', `可选，最多 ${n} 张参考图。使用可直接下载的公网图片 URL。`]
export const extendedImageGuides = [
  ...imageModelFamilies['Nano Banana'].filter(m => m.includes('lite-image')).map(m => page('Nano Banana', m, `Nano Banana 2 Lite${m.endsWith('-ext') ? ' Ext' : ''}`, [['resolution', '1K。'], ['n', '整数 1–4。'], refLimit(14)], { edit: true })),
  page('Grok Imagine', 'grok-imagine-1.5-ext', 'Grok Imagine 1.5 Ext', [['size', '1:1、16:9、9:16、3:2 或 2:3。'], ['n', '整数 1–10。'], refLimit(5)], { edit: true }),
  ...imageModelFamilies.FLUX.map(m => {
    const v3 = m.startsWith('flux-3'), kontext = m.includes('kontext')
    const fields: Fields = [refLimit(v3 ? 10 : kontext ? 4 : 8), ['n', '仅 1 张。']]
    if (v3) fields.push(['size / aspect_ratio', '只选一个，例如 16:9。'], ['resolution', '768sq、768、1k、1.5k、2k 或 4k。'], m.endsWith('klein') ? ['steps / seed', '步数 1–16；seed 是 0–4294967295 的整数。输出可选 PNG 或 JPEG。'] : ['grounding', '可选，布尔值。'])
    else fields.push(['output_format', 'png、jpeg 或 webp。'], kontext ? ['size', '画幅比例或宽x高，例如 1024x1536。'] : ['width / height', '同时提供，两边至少 64，总像素不超过 4194304。'])
    if (m.endsWith('flex')) fields.push(['steps / guidance', '步数 1–50；引导强度 1.5–10。'])
    return page('FLUX', m, m.replace('flux-', 'FLUX ').replace(/-/g, ' '), fields, { edit: true })
  }),
  page('Kling', 'kling-v4-image', 'Kling V4', [refLimit(10), ['resolution', '2K、4K 或 8K。'], ['sequential_image_generation', '组图传 auto，n 为 1，并传 sequential_image_generation_options.max_images（2–4）。']], { edit: true, variants: [['组图', { model: 'kling-v4-image', prompt: scene, sequential_image_generation: 'auto', sequential_image_generation_options: { max_images: 3 } }]] }),
  page('Kling', 'kling-v4-long-image', 'Kling V4 长图', [['skill', '必填。webpage 生成网页长图，可用 image_with_roles 指定 style、subject。ecommerce 生成商品长图，必须提供 image_urls（1–3 张）。'], ['length', '仅 ecommerce：short、medium 或 long。']], { body: { skill: 'webpage', prompt: '设计一个郁金香展览的网页长图。' }, variants: [['商品长图', { model: 'kling-v4-long-image', skill: 'ecommerce', ...edit }]] }),
  page('Muse', 'muse-image-ext', 'Muse Image Ext', [refLimit(9), ['size', '可选，auto 或常见比例，如 1:1、16:9。无需 resolution。']], { edit: true }),
  ...imageModelFamilies.MAI.map(m => page('MAI', m, m.replace('mai-image-', 'MAI Image ').replace('-flash', ' Flash'), [refLimit(5), ['resolution', '1K 或 2K。'], m.includes('2.6') ? ['web_grounding', '可选，布尔值。可用 size: auto。'] : ['background', 'auto 或 opaque。size 不接受 auto。']], { edit: true })),
  ...imageModelFamilies.MiniMax.map(m => page('MiniMax', m, `MiniMax H3${m.endsWith('highspeed') ? ' Highspeed' : ''}`, [refLimit(16), ['size / resolution', '精确宽x高与 resolution 不可并用。可以只传比例；分辨率档位 1K、2K、4K。'], ['prompt_optimizer', '仅纯文本且明确指定尺寸时可以关闭。'], ['n', '1–10。']], { edit: true })),
  page('HY', 'hy-image-v3.5-preview', 'HY Image 3.5 Preview', [refLimit(5), ['width / height', '成对使用，各 256–8192，最多 8294400 像素。'], ['resolution', '1K、2K 或 4K。']], { edit: true }),
  ...imageModelFamilies.Qwen.map(m => page('Qwen', m, m.replace('qwen-image-', 'Qwen Image ').replace('-pro', ' Pro'), [['n', '1–6。'], ['resolution', '1K 或 2K。'], m.includes('3.0') ? ['prompt_extend_mode', '需同时打开 prompt_extend。编辑时只能用 direct；agent 只用于文生图。最多 3 张参考图。'] : ['image_urls', '参考图须使用公网图片 URL，不接受 Data URI。']], { edit: true })),
  page('Z-Image', 'z-image-turbo', 'Z-Image Turbo', [['prompt', '文生图，最多 800 字符。不传 image_urls。'], ['prompt_extend', '可选，布尔值。'], ['resolution', '1K 或 2K。']]),
  ...imageModelFamilies.Wan.map(m => page('Wan', m, `Wan 2.7 Image${m.endsWith('-pro') ? ' Pro' : ''}`, [refLimit(9), ['n', '单图模式 1–4；enable_sequential: true 时最多 12。'], ['resolution', m.endsWith('-pro') ? '1K 或 2K；只有无参考图的非组图请求可选 4K。' : '1K 或 2K。'], ['bbox_list', '局部编辑时可提供与参考图逐一对应的边框列表。']], { edit: true, variants: [['组图', { model: m, prompt: '一朵花从花苞到盛开的四个阶段。', enable_sequential: true, n: 4 }]] })),
]

const mjBase = '/v1/midjourney/generations'
const parent = '替换为已完成的本站 mj_ 父任务 ID'
const upscaled = '替换为已完成的 upscale 任务 ID（mj_ 开头）'
const imagined = '替换为已完成的 imagine 任务 ID（mj_ 开头）'
const actions: [string, string, ImageBody][] = [
  ['imagine', '生成候选图', { prompt: scene }], ['edits', '指令编辑', edit], ['blend', '融合参考图', { image_urls: [referenceImage, 'https://example.com/second.png'], dimensions: 'SQUARE' }],
  ['describe', '图片描述', { image_urls: [referenceImage] }], ['video', '图生视频', { ...edit, prompt: '镜头缓慢推近，花瓣随风摇动。' }],
  ['upscale', '放大', { task_id: parent, index: 1 }], ['variation', '变体', { task_id: parent, index: 1 }], ['high-variation', '强变体', { task_id: parent, index: 1 }], ['low-variation', '弱变体', { task_id: parent, index: 1 }], ['reroll', '重新生成', { task_id: '替换为已完成的 imagine 或 reroll 任务 ID（mj_ 开头）' }],
  ['zoom', '缩放', { task_id: upscaled, zoom_ratio: 2 }], ['pan', '扩展画幅', { task_id: upscaled, direction: 'left' }], ['remix-subtle', '轻度混合', { task_id: imagined, index: 1 }], ['remix-strong', '强混合', { task_id: imagined, index: 1 }], ['inpaint', '打开局部重绘', { task_id: upscaled }], ['modal', '提交局部重绘', { task_id: '替换为 inpaint 返回的 mj_ 任务 ID', prompt: '把选区改为浅蓝色', mask_url: 'https://example.com/mask.png' }],
]
export const midjourneyActionsGuide: MediaApiGuide = {
  category: 'image', family: 'Midjourney', label: 'Midjourney 动作与任务查询', model: 'midjourney', key: 'guide-midjourney-actions', slug: 'midjourney-actions',
  endpoints: [...actions.map(([name, label]) => ({ method: 'POST' as const, path: `${mjBase}/${name}`, label })), { method: 'GET', path: '/v1/midjourney/tasks/{task_id}', label: '读取本站任务状态' }],
  fields: [['Idempotency-Key（请求头）', '每个 POST 都必填。先在终端设置 ACTION_KEY（例如 ACTION_KEY=$(uuidgen)）；不同操作用不同值。重试须复用同分组、同一密钥、原值和相同参数。键长 1–128，只用字母、数字、-_.:。'], ['task_id', '子动作使用本站 mj_ 任务 ID。zoom、pan 和 inpaint 必须接已完成的 upscale；remix-subtle 和 remix-strong 接已完成的 imagine；reroll 接已完成的 imagine 或 reroll。旧生成入口不提供父任务 ID。示例中的 ID 和示意图地址须替换。'], ['image_urls', '公网 HTTPS 或支持的图片 Data URI。blend 传 2–4 张；describe 和独立 video 传 1 张。'], ['index / custom_id', '子动作按父任务可用按钮操作；常规候选序号 1–4，视频候选 0–3。可用 custom_id 时请使用父响应 buttons 中的本地值。'], ['局部重绘', 'imagine → upscale → inpaint → modal；用放大图打开选区，再用 inpaint 的 task_id、提示词和 PNG 蒙版提交。']],
  result: '动作完成时读取 task_id、status 和 data[].url；描述读取 data[].text，视频读取 data[].video_url。inpaint 返回 modal 和 expires_at，须在 30 分钟内提交。查询消耗过的交互会返回 consumed 和 child_task_id；超时为 expired。本站任务及幂等窗口为 24 小时。若提交结果未知返回 409，不要换键重投。',
  samples: [...actions.map(([name, label, body]) => postSample(label, `${mjBase}/${name}`, body, true)), querySample('/v1/midjourney/tasks', parent)],
}

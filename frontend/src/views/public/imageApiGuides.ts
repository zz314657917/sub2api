import type { MediaApiGuide } from './mediaApiGuideTypes'

const base = 'https://ai.3zapi.cc'
const generate = '/v1/images/generations'
const task = '/v1/tasks/{task_id}'
const auth = '-H "Authorization: Bearer $SUB2API_KEY"'
const finalOrTask = '若 data 中已有图片，逐项读取 data[].url。若返回 task_id，使用该 ID 查询任务，不要重复提交；完成后读取图片链接，失败则查看任务错误。'
const grokResult = '同步返回图片时，直接读取 data[].url。若收到 HTTP 202 和 data.id，保存该 ID 查询任务；completed 时读取 data.result.images[].url[] 并及时下载，failed 时停止查询并查看错误。'
const seedreamResult = '由网关等待任务结果。成功后从 data[].url 读取图片链接。'

type Fields = MediaApiGuide['fields']
type RequestBody = { prompt: string; n?: number; quality?: string; image_urls?: string[] }

function guide(options: {
  family: string; label: string; model: string; slug?: string; path?: string
  fields: Fields; body: RequestBody; edit?: RequestBody; result?: string
  polling?: 'conditional' | 'async' | 'none'; promptHelp?: string
}): MediaApiGuide {
  const { family, label, model, slug = model, path = generate, polling = 'conditional' } = options
  const endpoints: MediaApiGuide['endpoints'] = [{ method: 'POST', path, label: options.edit ? '生成或编辑图片' : '生成图片' }]
  if (polling !== 'none') endpoints.push({ method: 'GET', path: task, label: '查询任务（返回任务 ID 时）' })

  function post(lang: string, body: RequestBody) {
    const json = JSON.stringify({ model, ...body }, null, 2)
    return { lang, source: `curl -sS -X POST '${base}${path}' \\\n  ${auth} \\\n  -H 'Content-Type: application/json' \\\n  -d '${json}'` }
  }
  const samples = [post(options.edit ? '文生图' : 'cURL', options.body)]
  if (options.edit) samples.push(post('参考图编辑', options.edit))
  if (polling === 'async') samples.push({
    lang: '查询任务',
    source: `TASK_ID='替换为提交响应中的 data.id'\ncurl -sS "${base}/v1/tasks/$TASK_ID" \\\n  ${auth}`,
  })
  return {
    key: `guide-${slug}`, category: 'image', family, label, model, slug, endpoints,
    fields: [['prompt', options.promptHelp ?? '必填，用非空文本描述要生成的画面。'], ...options.fields],
    result: options.result ?? finalOrTask, samples,
  }
}

const size: Fields[number] = ['size', '可选，画幅比例或支持的宽x高像素尺寸，例如 1:1 或 1024x1024。']
const resolution: Fields[number] = ['resolution', '可选，清晰度档位：1k、2k 或 4k（小写）。']
const refs: Fields[number] = ['image_urls', '可选，参考图数组；每项为可访问的图片 URL 或完整的图片 Data URI。']
const idempotency: Fields[number] = ['Idempotency-Key（请求头）', '建议每个新请求使用独立 UUID；超时重试时复用原值和原请求体。']

function gemini(model: string, label: string, flash: boolean, prompt: string) {
  const fields: Fields = [
    flash ? ['size', '可选，支持常用比例、1:4、4:1、1:8、8:1 或支持的像素尺寸。'] : size,
    resolution, ['n', '必填，显式传整数 1，不支持批量出图。'],
    ['image_urls', '可选，最多 14 张参考图，支持 URL 或完整的图片 Data URI；按重要性排序。'],
  ]
  if (flash) fields.push(
    ['google_search', '可选，布尔值；需要网页信息时设为 true。'],
    ['google_image_search', '可选，布尔值；仅在 google_search 为 true 且需要图片搜索时开启。'],
  )
  return guide({ family: 'Gemini', label, model, slug: model.replace('.', '-'), fields, body: { prompt, n: 1 } })
}

export const imageApiGuides: MediaApiGuide[] = [
  guide({
    family: 'GPT Image', label: 'GPT Image 2 图像生成', model: 'gpt-image-2',
    fields: [size, resolution, ['n', '可选，正整数；建议先传 1，多张可能拆分为多个任务。'], refs],
    body: { prompt: '蓝天下的一只红色风筝' },
  }),
  guide({
    family: 'GPT Image', label: 'GPT Image 2 官方图像生成', model: 'gpt-image-2-official',
    fields: [
      size, resolution, ['n', '可选，整数 1–4。'], refs,
      ['quality', '可选，auto、low、medium 或 high。'],
      ['background', '可选，auto 或 opaque；不要使用 transparent。'],
      ['moderation', '可选，审核强度为 auto 或 low。'],
      ['output_format', '可选，png、jpeg 或 webp。'],
      ['output_compression', '可选，整数 0–100；仅用于 jpeg 或 webp。'],
      ['mask_url', '可选，局部编辑用的 HTTPS 蒙版地址。须同时传 image_urls；蒙版要与首张参考图同尺寸并带 Alpha 通道。'],
    ],
    body: { prompt: '白色背景上的磨砂玻璃香水瓶，柔和侧光' },
  }),
  gemini('gemini-3-pro-image-preview', 'Gemini 3 Pro Image Preview 图像生成', false, '用水彩描绘清晨的山谷'),
  gemini('gemini-3-pro-image-preview-official', 'Gemini 3 Pro Image Preview 官方图像生成', false, '鸟瞰傍晚的海港城市'),
  gemini('gemini-3.1-flash-image-preview', 'Gemini 3.1 Flash Image Preview 图像生成', true, '为夏日音乐节画一张复古海报'),
  gemini('gemini-3.1-flash-image-preview-official', 'Gemini 3.1 Flash Image Preview 官方图像生成', true, '绘制一枚蓝色玻璃质感的云朵图标'),
  guide({
    family: 'Midjourney', label: 'Midjourney 图像生成', model: 'midjourney', path: '/v1/midjourney/generations',
    promptHelp: '必填，可使用原生提示词参数；冲突时以结构化字段为准。',
    fields: [
      ['size', '可选，画幅比例，例如 1:1、16:9 或 9:16，对应 --ar。'],
      ['version', '可选，推荐版本字符串 5、5.1、5.2、6 或 6.1。'],
      ['speed', '可选，relax（默认）、fast 或 turbo。'],
      ['quality', '可选，0.25、0.5、1 或 2；须与版本兼容。'],
      ['stylize', '可选，风格化强度，整数 0–1000。'], ['chaos', '可选，候选差异强度，整数 0–100。'],
      ['weird', '可选，实验性风格强度，整数 0–3000。'], ['stop', '可选，停止进度，整数 10–100；仅上述推荐版本转发。'],
      ['niji', '可选，布尔值；在兼容版本启用动漫风格。'], ['raw', '可选，布尔值；减少默认风格化。'],
      ['tile', '可选，布尔值；用于无缝平铺纹理。'], ['image_urls', '可选，最多 4 张参考图，支持 URL 或完整的图片 Data URI。'],
    ], body: { prompt: '雨后街巷的霓虹倒影，广角摄影' },
  }),
  guide({
    family: 'Grok Imagine', label: 'Grok Imagine 2.0 Ext 图像生成', model: 'grok-imagine-2.0-ext', slug: 'grok-imagine-2-0-ext',
    fields: [
      ['n', '可选，整数 1–12，默认 1。仅支持文生图，不接受参考图。'],
      ['size', '可选，1:1、2:3、3:2、3:4、4:3、9:16、16:9 或对应像素尺寸。'],
      ['resolution', '可选，只传字符串 quality；不是像素档位，也不要另传 quality 字段。'],
      ['response_format', '可选，仅支持 url，不支持 Base64。'], idempotency,
    ], body: { prompt: '白瓷盘中的一只红苹果，棚拍产品图' }, polling: 'async', result: grokResult,
  }),
  guide({
    family: 'Grok Imagine', label: 'Grok Imagine Image 2.0 图像生成与编辑', model: 'grok-imagine-image-2.0', slug: 'grok-imagine-image-2-0',
    promptHelp: '必填，最多 8000 字符；可用 <IMAGE_0>、<IMAGE_1>、<IMAGE_2> 指代对应参考图。',
    fields: [
      ['n', '可选，整数 1–10，默认 1。'], ['aspect_ratio', '可选，例如 auto、1:1、16:9、9:16 或 9:19.5；使用 aspect_ratio 而非 size。'],
      ['resolution', '可选，1k 或 2k。'], ['quality', '可选文生图参数，low 或 medium；编辑时必须省略。'],
      ['image_urls', '可选，不传即文生图；编辑时传 1–3 个公网图片 URL。'], idempotency,
    ], body: { prompt: '雨夜的街道，电影感灯光', quality: 'medium' },
    edit: { prompt: '保留花朵主体，将背景改成浅蓝色', image_urls: ['https://upload.wikimedia.org/wikipedia/commons/3/3f/JPEG_example_flower.jpg'] },
    polling: 'async', result: `${grokResult} 也可保存响应中的 data.poll_url 用于查询。`,
  }),
  guide({
    family: 'Seedream', label: 'Seedream 5.0 Pro 图像生成', model: 'seedream-5-0-pro',
    promptHelp: '必填，描述目标画面；英文提示词建议不超过 600 个单词。',
    fields: [
      ['size', '可选，画幅比例或精确像素尺寸；精确像素优先于 resolution。'], ['resolution', '可选，1K、1.5K 或 2K。'],
      ['n', '固定为 1，只生成单图；不支持 stream 或 tools。'], ['image_urls', '可选，最多 10 张公网图片 URL 或完整的图片 Data URI。'],
      ['output_format', '可选，png 或 jpeg。'], ['watermark', '可选，布尔值，控制水印。'], ['nsfw_check', '可选，布尔值，控制内容检查。'],
    ], body: { prompt: '航拍夜色中的海边灯塔', n: 1 }, polling: 'none', result: seedreamResult,
  }),
  guide({
    family: 'Seedream', label: 'Seedream 5.0 Lite 图像生成', model: 'seedream-5-0-lite',
    fields: [
      ['size', '可选，常用画幅比例或 auto。'], ['resolution', '可选，2K、3K 或 4K；不支持 1K。'],
      ['n', '可选，整数 1–15；参考图数量与 n 之和不得超过 15。'], refs,
      ['sequential_image_generation', '可选，disabled 或 auto；n 大于 1 时默认为 auto。'],
      ['output_format', '可选，jpeg 或 png。'], ['watermark', '可选，布尔值，控制水印。'],
    ], body: { prompt: '阳光下花园里奔跑的金毛犬' }, polling: 'none', result: seedreamResult,
  }),
]

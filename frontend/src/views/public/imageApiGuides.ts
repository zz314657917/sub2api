import type { MediaApiGuide } from './mediaApiGuideTypes'
import { imageSeriesReferences } from './imageSeriesReferences'
import { imageReference, postSample, generate, referenceImage, type ImageSample } from './imageGuideContract'
import { extendedImageGuides, midjourneyActionsGuide } from './imageOperationGuides'


type Fields = MediaApiGuide['fields']
type RequestBody = { prompt: string; n?: number; quality?: string; image_urls?: string[] }

function guide(options: {
  family: string; label: string; model: string; slug?: string; path?: string
  fields: Fields; body: RequestBody; edit?: RequestBody; promptHelp?: string
}): MediaApiGuide {
  const { family, label, model, slug = model, path = generate } = options
  const endpoints: MediaApiGuide['endpoints'] = [{ method: 'POST', path, label: options.edit ? '生成或编辑图片' : '生成图片' }]
  if (path === generate) {
    const examples: [ImageSample, ...ImageSample[]] = [[options.edit ? '文生图' : 'cURL', { model, ...options.body }]]
    if (options.edit) examples.push(['参考图编辑', { model, ...options.edit }])
    return imageReference(family, label, slug, [['prompt', options.promptHelp ?? '必填，用非空文本描述要生成的画面。'], ...options.fields], examples, { tutorial: slug })
  }

  const samples = [postSample('cURL', path, { model, ...options.body })]
  return {
    key: `guide-${slug}`, category: 'image', family, label, model, slug, endpoints,
    fields: [['prompt', options.promptHelp ?? '必填，用非空文本描述要生成的画面。'], ...options.fields],
    tutorial: slug, result: '普通请求由网关等待出图，成功后直接读取 data[].url。需要从候选图继续操作时，使用目录中的「Midjourney 动作与任务查询」。', samples,
  }
}

const size: Fields[number] = ['size', '可选，画幅比例或支持的宽x高像素尺寸，例如 1:1 或 1024x1024。']
const resolution: Fields[number] = ['resolution', '可选，清晰度档位：1k、2k 或 4k（小写）。']

function gemini(model: string, label: string, flash: boolean, prompt: string) {
  const fields: Fields = [
    flash ? ['size', '可选，支持常用比例、1:4、4:1、1:8、8:1 或支持的像素尺寸。'] : size,
    resolution, ['n', '单次输出一张；示例显式传整数 1。'],
    ['image_urls', `可选，最多 14 张，单张不超过 ${flash ? 10 : 30} MB；支持图片 URL 或完整的图片 Data URI。`],
  ]
  if (flash) fields.push(
    ['google_search', '可选，布尔值；需要网页信息时设为 true。'],
    ['google_image_search', '可选，布尔值；仅在 google_search 为 true 且需要图片搜索时开启。'],
  )
  return guide({ family: 'Nano Banana', label, model, slug: model.replace('.', '-'), fields, body: { prompt, n: 1 } })
}

function grokExtGuide(): MediaApiGuide {
  const model = 'grok-imagine-2.0-ext', tasks = '/v1/images/tasks'
  const body = { prompt: '一辆红色自行车停在白墙前', n: 1 }
  const g = guide({ family: 'Grok Imagine', label: 'Grok Imagine 2.0 Ext 图像生成与编辑', model, slug: 'grok-imagine-2-0-ext', body,
    edit: { prompt: '保留花朵形状，把花瓣改为浅蓝色', image_urls: [referenceImage], n: 1 }, fields: [
      ['n', '文生图可选 1–12，默认 1；带参考图时只能为 1。分割和区域编辑流程从单图异步请求开始。'],
      ['image_urls', '使用公网图片 URL。带参考图时省略 resolution。'],
      ['size', '可选，例如 1:1、2:3、3:2、3:4、4:3、9:16 或 16:9。'],
      ['resolution', '仅文生图可传字符串 quality。'], ['response_format', '可选，仅 url。'],
      ['分割与区域编辑', '需启用异步图像任务和对象存储。用异步提交生成单图，每步收到 202 后，用原密钥查询 poll_url 直至 completed。将分割示例 URL 中的 GENERATION_TASK_ID 换成生成任务 ID，将区域编辑 URL 中的 SEGMENT_TASK_ID 换成分割任务 ID。'],
      ['object_indices / boxes / selection_regions', '区域编辑至少传一个非空选区，可组合。object_indices 使用分割响应 result.objects 中的 index，不是数组的位置；示例的 4 需替换。也可给矩形或归一化多边形；像素框需另传 mask_size：[高, 宽]。'],
      ['Idempotency-Key（异步动作）', '建议单图异步生成带此请求头；分割和区域编辑必须带。每步先设置新的 ACTION_KEY（例如 ACTION_KEY=$(uuidgen)），同一步重试保留原键、原参数、原密钥和分组。24 小时内恢复原任务，不重复提交；参数冲突或受理结果未知返回 409，不要换键重投。此约定不适用于普通同步生成。'],
    ] })
  g.endpoints.push({ method: 'POST', path: `${tasks}/{task_id}/segment`, label: '分割已完成的生成图像' }, { method: 'POST', path: `${tasks}/{task_id}/region_edit`, label: '编辑已完成分割的选区' })
  g.samples = g.samples.map(s => s.lang === '异步提交' ? postSample(s.lang, `${generate}/async`, { model, ...body }, true) : s)
  g.samples.push(postSample('分割', `${tasks}/GENERATION_TASK_ID/segment`, {}, true), postSample('区域编辑', `${tasks}/SEGMENT_TASK_ID/region_edit`, { prompt: '把选中的车轮改成蓝色', object_indices: [4] }, true))
  g.result += ' 分割查询从 result.objects 读取对象，可能附带 box_xyxy、score、mask_size、mask_url 或 mask_rle；cache_status 为 miss 时不能继续区域编辑。区域编辑完成后从 result.data[].url 取图。要继续改这张新图，用本次编辑返回的新 task_id：可直接用 boxes 或 selection_regions 再编辑；如需按对象选择，先重新分割，旧 object_indices 不继承。GET 只读，不会重新提交或产生新的调用费用。'
  g.responses?.[0].examples.push({ label: '分割完成（主要字段）', value: { task_id: 'imgtask_grok_example', status: 'completed', result: { objects: [{ index: 4, name: 'wheel' }] } } })
  return g
}

export const imageApiGuides: MediaApiGuide[] = [
  guide({
    family: 'GPT Image', label: 'GPT Image 2 图像生成', model: 'gpt-image-2',
    fields: [size, resolution, ['n', '建议先传 1；本站将多张请求拆成单张任务。'], ['image_urls', '最多 15 张参考图，单张不超过 20 MB，合计不超过 256 MB。支持图片 URL 或完整图片 Data URI。']],
    body: { prompt: '蓝天下的一只红色风筝' },
  }),
  guide({
    family: 'GPT Image', label: 'GPT Image 2 官方图像生成', model: 'gpt-image-2-official',
    fields: [
      size, resolution, ['n', '可选，整数 1–4。'], ['image_urls', '最多 16 张参考图，单张不超过 20 MB，合计不超过 256 MB。推荐使用可直接下载的公网图片 URL。'],
      ['quality', '可选，auto、low、medium 或 high。'],
      ['background', '可选，auto 或 opaque；不要使用 transparent。'],
      ['moderation', '可选，审核强度为 auto 或 low。'],
      ['output_format', '可选，png、jpeg 或 webp。'],
      ['output_compression', '可选，整数 0–100；仅用于 jpeg 或 webp。'],
      ['mask_url', '可选，局部编辑用的 HTTPS 蒙版地址。须同时传 image_urls；蒙版要与首张参考图同尺寸并带 Alpha 通道。'],
    ],
    body: { prompt: '白色背景上的磨砂玻璃香水瓶，柔和侧光' },
  }),
  gemini('gemini-3-pro-image-preview', 'Nano Banana Pro', false, '用水彩描绘清晨的山谷'),
  gemini('gemini-3-pro-image-preview-official', 'Nano Banana Pro 官方版', false, '鸟瞰傍晚的海港城市'),
  gemini('gemini-3.1-flash-image-preview', 'Nano Banana 2', true, '为夏日音乐节画一张复古海报'),
  gemini('gemini-3.1-flash-image-preview-official', 'Nano Banana 2 官方版', true, '绘制一枚蓝色玻璃质感的云朵图标'),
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
  grokExtGuide(),
  guide({
    family: 'Grok Imagine', label: 'Grok Imagine Image 2.0 图像生成与编辑', model: 'grok-imagine-image-2.0', slug: 'grok-imagine-image-2-0',
    promptHelp: '必填，最多 8000 字符；可用 <IMAGE_0>、<IMAGE_1>、<IMAGE_2> 指代对应参考图。',
    fields: [
      ['n', '可选，整数 1–10，默认 1。'], ['aspect_ratio', '可选，例如 auto、1:1、16:9、9:16 或 9:19.5；使用 aspect_ratio 而非 size。'],
      ['resolution', '可选，1k 或 2k。'], ['quality', '可选文生图参数，low 或 medium；编辑时必须省略。'],
      ['image_urls', '可选，不传即文生图；编辑时传 1–3 个公网图片 URL。'],
    ], body: { prompt: '雨夜的街道，电影感灯光', quality: 'medium' },
    edit: { prompt: '保留花朵主体，将背景改成浅蓝色', image_urls: ['https://upload.wikimedia.org/wikipedia/commons/3/3f/JPEG_example_flower.jpg'] },
  }),
  guide({
    family: 'Seedream', label: 'Seedream 5.0 Pro 图像生成', model: 'seedream-5-0-pro',
    promptHelp: '必填，描述目标画面；英文提示词建议不超过 600 个单词。',
    fields: [
      ['size', '可选，画幅比例或精确宽x高。精确尺寸优先于 resolution，总像素为 921600–4624220，宽高比为 1/16–16。'], ['resolution', '可选，1K、1.5K 或 2K。'],
      ['n', '固定为 1，只生成单图；不支持 stream 或 tools。'], ['image_urls', '可选，最多 10 张公网图片 URL 或完整的图片 Data URI。'],
      ['output_format', '可选，png 或 jpeg。'], ['watermark', '可选，布尔值，控制水印。'], ['nsfw_check', '可选，布尔值，控制内容检查。'],
    ], body: { prompt: '航拍夜色中的海边灯塔', n: 1 },
  }),
  guide({
    family: 'Seedream', label: 'Seedream 5.0 Lite 图像生成', model: 'seedream-5-0-lite',
    fields: [
      ['size', '可选，常用画幅比例。不支持 9:21；auto 必须同时提供参考图。'], ['resolution', '可选，2K、3K 或 4K；不支持 1K。'],
      ['n', '可选，整数 1–15；参考图数量与 n 之和不得超过 15。'], ['image_urls', '支持 JPEG/PNG 图片 URL 或图片 Data URI，每张最多 10 MB、3600 万像素。'],
      ['sequential_image_generation_options.max_images', '组图模式下的输出数量上限，仍受输入和输出合计 15 张的限制。'], ['nsfw_check', '可选，布尔值，控制内容检查。'],
      ['sequential_image_generation', '可选，disabled 或 auto；n 大于 1 时默认为 auto。'],
      ['output_format', '可选，jpeg 或 png。'], ['watermark', '可选，布尔值，控制水印。'],
    ], body: { prompt: '阳光下花园里奔跑的金毛犬' },
  }),
  ...imageSeriesReferences, ...extendedImageGuides, midjourneyActionsGuide,
]

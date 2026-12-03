import type { MediaApiGuide } from './mediaApiGuideTypes'
import { imageReference, referenceImage } from './imageGuideContract'

type Fields = MediaApiGuide['fields']
type Field = Fields[number]
type Body = { model: string; prompt: string; [parameter: string]: unknown }

// Each page follows one generation specification. The first sample supplies the catalog ID;
// sibling models and versions have their own copyable request bodies on the same page.
function reference(
  family: 'Nano Banana' | 'GPT Image' | 'Seedream', label: string, slug: string,
  fields: Fields, examples: [[string, Body], ...[string, Body][]],
): MediaApiGuide {
  const model = examples[0][1].model
  let result = ''
  if (model === 'seedream-5-5' || model === 'seedream-5-0-flash') {
    examples.push(['图层拆分', { model, prompt: '', image_urls: [referenceImage], layer_decomposition: true }])
    result = '拆层时每项可含 layer 对象：z_index、size、bounding_box 和 text_recognition 均为可选。'
  }
  if (model === 'gpt-image-2.6-flare') {
    examples.push(['GIF', { model, prompt: '灯塔的光束缓慢旋转', output_format: 'gif', frame_count: 9, size: '512x512' }], ['SVG', { model, prompt: '简洁的蓝色帆船图标', output_format: 'svg', svg: { model: 'gpt-5.4-mini', reasoning: { effort: 'low' } } }])
    result = 'GIF 和 SVG 同样从 url 下载。'
  }
  return imageReference(family, label, slug, fields, examples, { result })
}

const prompt: Field = ['prompt', '必填。描述目标画面；编辑时写明要保留和修改的部分。']
const check: Field = ['nsfw_check', '布尔值，默认 false；设为 true 会在提交前额外检查提示词和参考图。']
const watermark: Field = ['watermark', '布尔值，默认 false；设为 true 添加水印。']
const ratios = '1:1、2:3、3:2、3:4、4:3、4:5、5:4、9:16、16:9、21:9'
const seedreamRatios = '1:1、4:3、3:4、16:9、9:16、3:2、2:3、2:1、1:2、21:9'
const extreme = '1:4、4:1、1:8、8:1'
const scene = '画一座雨后的海边灯塔，暖色灯光倒映在水面上。'

const gptSize: Field = ['size', `静态图支持 auto、${ratios}、2:1、1:2、3:1、1:3、9:21 或宽x高。精确尺寸两边须是 16 的倍数且各不超过 3840；长短边比不超过 3，总像素 655360–8294400。编辑时省略可依首张参考图比例选尺寸。`]
const gptResolution: Field = ['resolution', '1k（默认）、2k 或 4k，用于将比例换算为像素；精确尺寸忽略此字段。']
const gptQuality: Field = ['quality', 'auto（默认）、low、medium、high、xhigh 或 max。']
const compression: Field = ['output_compression', '整数 0–100，仅用于 jpeg 或 webp。']
const moderation: Field = ['moderation', 'low（默认）或 auto，与额外的 nsfw_check 独立。']
const version: Field = ['version', 'flare（默认，偏速度）或 sunburst（偏精细编辑）；这是版本字段，不是 model ID。']
const extRefs = '公网图片 URL 或完整图片 Data URI，最多 16 张。不传即文生图。'
const mask = '须同时提供 image_urls；使用可下载的蒙版 URL 或 PNG Data URI。蒙版须为带 Alpha 的 PNG，与首张参考图同尺寸；完全透明处标记编辑区域。'

function gptTokenPage(series: '2.5' | '2.6', flare: string, sunburst: string) {
  const animated = series === '2.6'
  const fields: Fields = [
    ['model', `必填。${flare} 偏重速度；${sunburst} 偏重细节和编辑一致性。`],
    animated ? ['prompt', '必填，最多 32000 字符。'] : prompt, gptSize, gptResolution, gptQuality,
    ['n', animated ? '整数 1–4，默认 1。GIF 按动画计数；SVG 固定为 1。' : '整数 1–4，默认 1。'],
    ['output_format', animated ? 'png（默认）、jpeg、webp、gif 或 svg。不支持流式或部分图片输出。' : 'png（默认）、jpeg 或 webp。不支持部分图片流式输出。'],
    compression, ['background', animated ? 'auto、opaque 或 transparent。静态位图透明须用 PNG/WebP。SVG 无参考图默认透明；有参考图时默认不透明，可显式要求透明。' : 'auto、opaque 或 transparent；透明背景须用 png 或 webp。'],
    moderation, check,
    ['image_urls', animated ? `静态编辑、GIF 和 SVG 均可用。${extRefs}` : '最多 16 个可直接下载的公网 HTTP(S) 图片 URL；本地图片先上传。默认下载上限 20 MB，超时 60 秒。'],
    ['mask_url', mask + (animated ? '不得和 markup 并用；GIF、SVG 不支持。' : '文档所列蒙版大小上限不一致，建议小于 4 MB。')],
  ]
  if (animated) fields.push(
    ['markup_url / markup', '仅静态编辑，不能与蒙版并用。另传与首图同尺寸的透明 PNG 标注层（HTTPS 或 Data URI）。首图和标注层各不超过 16777216 像素，标注层不超过 50 MB。markup 可为字符串或含 image_url 的对象，不支持 file_id。'],
    ['complexity', 'low、medium 或 high（默认），控制规划复杂度，与 quality 分开。'],
    ['safety_identifier', '可选，最多 128 字符的稳定终端用户标识。'],
    ['frame_count', '仅 GIF：2–16 帧，默认 9。size 是每帧宽x高，不接受比例；auto 或省略为 512x512。两边须是 16 的倍数，整张帧图每边 ≤3840、总像素 ≤8294400、长短边比 ≤3。512x512 可用全部帧数，768x768 最多 12 帧。'],
    ['frame_duration_ms', '仅 GIF：整数，至少 20 毫秒，默认 200，按 10 毫秒取整。'],
    ['svg', '仅 SVG，必须指定 svg.model，如 gpt-5.4-mini；可选 reasoning.effort，支持的取值取决于 svg.model。GIF 和 SVG 均不传蒙版、标注层或压缩参数。'],
  )
  return reference('GPT Image', `GPT Image ${series}`, `gpt-image-${series.replace('.', '-')}`, fields, [
    ['Flare', { model: flare, prompt: scene, size: '16:9', quality: 'medium' }],
    ['Sunburst', { model: sunburst, prompt: '设计一张灯塔展览海报，标题为「潮汐之间」。', size: '3:4', quality: 'high' }],
  ])
}

function seedream4Page(series: '4.0' | '4.5', model: string, aliases: string) {
  const original = series === '4.0'
  return reference('Seedream', `Seedream ${series}`, model.replace('.', '-'), [
    ['model', `必填，${model}。兼容别名：${aliases}。`],
    original ? ['prompt', '必填，最多 1000 字符。'] : prompt,
    ['size', `默认 1:1；支持 ${seedreamRatios}、9:21。auto 须提供参考图，跟随参考图比例。2x1 和 1x2 也可表示 2:1 和 1:2。`],
    ['resolution', original ? '1K、2K（默认）或 4K。' : '2K（默认）或 4K，不支持 1K。'],
    ['n', '整数 1–15，默认 1。纯文本只能出一张；多图须有参考图，参考图数加输出数不能超过 15。'],
    ['image_urls', '公网图片 URL 或完整图片 Data URI。仅 JPEG、PNG；单张最多 10 MB、3600 万像素，两边均大于 14 像素，宽高比 1/3–3。'],
    [original ? 'optimize_prompt_options' : 'optimize_prompt_options.mode', 'standard（默认，偏质量）或 fast（偏速度）。'],
    ['sequential_image_generation', 'disabled（默认）生成单图；auto 启用组图，至少需要一张参考图。n 大于 1 时自动启用。'],
    ['sequential_image_generation_options.max_images', '仅 auto 组图模式，整数 1–15，仍受参考图数与输出数合计上限约束。'],
    check, watermark,
  ], [['文生图', { model, prompt: scene, resolution: '2K', size: '16:9', n: 1 }]])
}

const exactSeedream = '精确宽x高须为 921600–4624220 总像素，宽高比 1/16–16。'
const seedreamInputs = '支持公网 URL 或完整图片 Data URI（格式名小写）；格式为 JPEG、PNG、WebP、BMP、TIFF、GIF、HEIC 或 HEIF。'

export const imageSeriesReferences: MediaApiGuide[] = [
  reference('Nano Banana', 'Nano Banana（原版）', 'nano-banana', [
    ['model', '必填。标准版 gemini-2.5-flash-image-preview（别名 nano-banana-ext）；官方版 gemini-2.5-flash-image-preview-official（别名 nano-banana）。'],
    ['prompt', '必填，最多 1000 字符。'], ['size', `auto 或 ${ratios}。auto 文生图为 1:1 或 16:9，编辑时跟随参考图比例。`],
    ['resolution', '仅 1K，默认 1K。'], ['n', '整数，固定为 1，默认 1。'],
    ['image_urls', '最多 14 张，每张最多 10 MB。支持 JPEG、PNG、WebP 的公网 URL 或完整图片 Data URI。'],
    ['official_fallback', '仅标准版可用。布尔值，默认 false；true 允许失败时转官方版。'], check,
  ], [
    ['标准版', { model: 'gemini-2.5-flash-image-preview', prompt: scene, resolution: '1K', n: 1 }],
    ['官方版', { model: 'gemini-2.5-flash-image-preview-official', prompt: scene, size: '16:9', n: 1 }],
  ]),
  reference('Nano Banana', 'Nano Banana 2.1', 'nano-banana-2-1', [
    ['model', '必填。官方版 gemini-nano-banana-2.1；扩展版 gemini-nano-banana-2.1-ext。两者均非 Nano Banana 2 的别名。'], prompt,
    ['size', `默认 auto；支持 ${ratios}、${extreme}，也可写作 16x9。auto 编辑时跟随参考图比例。`],
    ['resolution', `1K（默认）、2K 或 4K，兼容小写。Ext 的 ${extreme} 仅可用 1K。不使用 0.5K、512 或 3K。`],
    ['n', '默认 1。官方版可传整数 1–4；Ext 仅支持 1，2–4 会在执行阶段失败。'],
    ['image_urls', '公网 URL 或完整图片 Data URI，推荐 PNG、JPEG、WebP。官方版每张最多 20 MB；Ext 每张最多 40 MB、合计最多 60 MB。未公布固定张数上限。'],
    ['official_fallback', '仅 Ext 可用，默认 false；允许切换到官方版。'], check,
  ], [
    ['官方版', { model: 'gemini-nano-banana-2.1', prompt: scene, resolution: '2K', n: 2 }],
    ['Ext', { model: 'gemini-nano-banana-2.1-ext', prompt: scene, size: '4:1', resolution: '1K', n: 1 }],
  ]),
  gptTokenPage('2.5', 'gpt-image-2.5-flare', 'gpt-image-2.5-sunburst'),
  reference('GPT Image', 'GPT Image 2.5 Ext', 'gpt-image-2-5-ext', [
    ['model', '必填，gpt-image-2.5-ext；两个版本共用同一 ID。'], version, ['prompt', '必填，去掉首尾空白后不能为空。'],
    ['size', `auto（默认）或 ${ratios}。`], ['resolution', '1K（默认）、2K 或 4K。'],
    ['n', '整数 1–4，默认 1。'], ['image_urls', extRefs], check,
  ], [
    ['Flare', { model: 'gpt-image-2.5-ext', version: 'flare', prompt: scene, resolution: '2K' }],
    ['Sunburst', { model: 'gpt-image-2.5-ext', version: 'sunburst', prompt: scene, n: 2 }],
  ]),
  gptTokenPage('2.6', 'gpt-image-2.6-flare', 'gpt-image-2.6-sunburst'),
  reference('GPT Image', 'GPT Image 2.6 Ext', 'gpt-image-2-6-ext', [
    ['model', '必填，gpt-image-2.6-ext；两个版本共用同一 ID。'], version, prompt,
    ['size / aspect_ratio', `auto（默认）或 ${ratios}。不接受精确像素或 width、height。两字段同传须一致；auto 文生图为 1:1，编辑取首张可读参考图最接近的支持比例。`],
    ['resolution', '1k（默认）、2k 或 4k，兼容大写。'], ['n', '只传整数 1（默认）；2–4 可能提交成功但在执行阶段失败。'],
    ['quality', 'auto、low、medium、high、xhigh 或 max。省略时不转发，由模型选择。'],
    ['complexity', 'low、medium 或 high；省略时由模型选择。'],
    ['output_format', 'png（默认）、jpeg（亦可写 jpg）、webp 或 gif。GIF 仅文生图，size 须省略或为 auto。SVG 虽列在枚举中但尚不可用。'],
    ['image_urls', `${extRefs} 每张最多 20 MB；PNG、JPEG、WebP 可用于所有档位，GIF、BMP 参考图仅限 1k。不支持 markup 标注编辑。`], check,
  ], [
    ['Flare', { model: 'gpt-image-2.6-ext', version: 'flare', prompt: scene, size: '16:9', n: 1 }],
    ['Sunburst · GIF', { model: 'gpt-image-2.6-ext', version: 'sunburst', prompt: '灯塔的光束缓慢旋转，首尾无缝循环。', output_format: 'gif', n: 1 }],
  ]),
  seedream4Page('4.0', 'seedream-4.0', 'seedream-4-0、Seedream-4.0'),
  seedream4Page('4.5', 'seedream-4.5', 'seedream-4-5、Seedream-4.5'),
  reference('Seedream', 'Seedream 5.0 Flash', 'seedream-5-0-flash', [
    ['model', '必填，seedream-5-0-flash。'], ['prompt', '生成或编辑必填，英文建议不超过 600 词。拆层时可省略，让模型选择元素。'],
    ['size', `默认 auto；可传档位、${seedreamRatios} 或精确宽x高。${exactSeedream} 拆层仅支持 auto 或档位。`],
    ['resolution', '1K（默认）、1.5K 或 2K，兼容小写。size 中的档位优先；精确像素时忽略 resolution。'],
    ['n', '固定为整数 1。不支持 sequential_image_generation、stream 或 tools。'],
    ['image_urls', `最多 10 张；每张最多 30 MB、3600 万像素，两边均大于 14 像素，宽高比 1/16–16。${seedreamInputs}`],
    ['background', 'opaque（默认）或 transparent。透明输出须恰好一张自带 Alpha 的参考图，且 output_format 为 png。'],
    ['output_format', 'jpeg（默认）或 png，别名 response_format；拆层时仅控制底图格式。'],
    ['layer_decomposition', '默认 false。拆层须恰好一张 PNG 或 JPEG，262144–36000000 像素、最多 30 MB；输出底图和最多 16 个透明 PNG 图层。'],
    ['optimize_prompt_options.mode', '仅支持 standard，也是默认值。'], check, watermark,
  ], [['文生图', { model: 'seedream-5-0-flash', prompt: scene, size: '16:9', resolution: '1.5K' }]]),
  reference('Seedream', 'Seedream 5.5', 'seedream-5-5', [
    ['model', '必填，seedream-5-5。'], ['prompt', '生成或编辑必填；拆层可省略以自动分层。以文字识别为主时建议不传提示词。'],
    ['size', `生成默认 2K；auto 同 2K，也可传档位、${seedreamRatios} 或精确宽x高。${exactSeedream} 拆层默认 auto，只可传 auto 或档位。`],
    ['resolution', '1K、1.5K 或 2K。生成时搭配比例使用，精确像素时省略；拆层时是 size 的别名，同时传以 size 为准。'],
    ['n', '仅整数 1，不支持 sequential_image_generation、stream 或 tools。拆层数量由 max_images 控制，不用 n。'],
    ['image_urls', `生成最多 10 张，拆层恰好 1 张。每张最多 30 MiB、3600 万像素。${seedreamInputs} 不支持 AVIF、JP2。`],
    ['background', '仅生成可用：auto（默认）、opaque 或 transparent；透明输出须用 PNG，无需带 Alpha 的参考图。拆层时省略。'],
    ['output_format', 'png（默认）或 jpeg；拆层时仅控制底图格式，图层始终为透明 PNG。'],
    ['optimize_prompt_options.mode', '仅 standard（默认）；不支持 fast，也不能关闭优化。'],
    ['layer_decomposition', 'true 启用拆层；不能指定比例或精确像素。'],
    ['layer_decomposition_options.max_images', '仅拆层：整数 2–100，默认 30。上限包含底图，实际返回数可能更少。'],
    ['layer_decomposition_options.text_recognition', '仅拆层：布尔值，默认 false；true 请求富文本 OCR，不保证识别出文字。'], check, watermark,
  ], [['透明背景', { model: 'seedream-5-5', prompt: '绘制一只没有背景的蓝色玻璃海豚。', size: '2K', background: 'transparent', output_format: 'png' }]]),
]

import type { MediaApiGuide } from './mediaApiGuideTypes'
import { imageModelAliases } from '@/utils/imageModelCatalog'

const base = 'https://ai.3zapi.cc'
export const generate = '/v1/images/generations'
const auth = '-H "Authorization: Bearer $SUB2API_KEY"'
export const referenceImage = 'https://upload.wikimedia.org/wikipedia/commons/3/3f/JPEG_example_flower.jpg'
export type ImageBody = { model?: string; [field: string]: unknown }
export type ImageSample = [string, ImageBody]
export function postSample(lang: string, path: string, body: ImageBody, idempotent = false) {
  const idem = idempotent ? ' \\\n  -H "Idempotency-Key: ${ACTION_KEY:?set ACTION_KEY for this action}"' : ''
  return { lang, source: `curl -sS -X POST '${base}${path}' \\\n  ${auth}${idem} \\\n  -H 'Content-Type: application/json' \\\n  -d '${JSON.stringify(body, null, 2)}'` }
}
export function querySample(path: string, hint: string) {
  return { lang: '查询任务', source: `TASK_ID='${hint}'\ncurl -sS "${base}${path}/$TASK_ID" \\\n  ${auth}` }
}
export function imageReference(family: string, label: string, slug: string, fields: MediaApiGuide['fields'], examples: [ImageSample, ...ImageSample[]], options: { tutorial?: string; result?: string } = {}): MediaApiGuide {
  const model = examples[0][1].model as string
  return {
    key: `guide-${slug}`, slug, family, label, model, category: 'image', tutorial: options.tutorial,
    aliases: Object.entries(imageModelAliases).filter(([, canonical]) => examples.some(([, body]) => body.model === canonical)).map(([alias]) => alias),
    responses: [
      { code: '200', description: '同步结果 / 查询完成（主要字段）', examples: [
        { label: '同步完成', value: { created: 1700000000, data: [{ url: 'https://example.com/result.png' }] } },
        { label: '查询完成', value: { task_id: 'imgtask_example', status: 'completed', result: { data: [{ url: 'https://example.com/result.png' }] } } },
      ] },
      { code: '202', description: '已受理（主要字段）', examples: [{ label: '异步受理', value: { task_id: 'imgtask_example', status: 'processing', poll_url: '/v1/images/tasks/imgtask_example' } }] },
    ],
    fields, endpoints: [
      { method: 'POST', path: generate, label: '提交图像请求' },
      { method: 'POST', path: `${generate}/async`, label: '异步提交（需启用任务存储）' },
      { method: 'GET', path: '/v1/images/tasks/{task_id}', label: '查询本站异步任务' },
    ],
    result: `同步成功时遍历 data[].url 并及时下载文件。${options.result ?? ''}如站点已启用图像任务存储，可改用异步入口。HTTP 202 表示已受理，不是已出图。用原 API 密钥查询响应顶层的 poll_url；processing 时按 Retry-After 再查，completed 时读取 result.data[].url，failed 时查看 error。不要为查询进度重新提交。普通图像提交不保证幂等；若响应超时且未取得任务 ID，请先核查调用记录，不要盲目重投。`,
    samples: [...examples.map(([lang, body]) => postSample(lang, generate, body)), postSample('异步提交', `${generate}/async`, examples[0][1]), querySample('/v1/images/tasks', '替换为异步响应顶层的 task_id')],
  }
}

import type { MediaApiGuide } from './mediaApiGuideTypes'

const path = '/v1/videos/generations'
const taskPath = `${path}/{task_id}`
const url = `https://ai.3zapi.cc${path}`
const auth = '-H "Authorization: Bearer $SUB2API_KEY"'

export const museApiGuide: MediaApiGuide = {
  key: 'muse-video',
  category: 'video',
  family: 'Muse',
  label: 'Muse 视频生成',
  model: 'muse-video',
  slug: 'muse-video', tutorial: 'muse-video',
  endpoints: [
    { method: 'POST', path, label: '创建视频任务' },
    { method: 'GET', path: taskPath, label: '查询任务状态' },
    { method: 'GET', path: `${taskPath}/content`, label: '下载生成的视频' },
  ],
  fields: [
    ['prompt', '描述要生成的画面、动作和镜头。'],
    ['duration', '视频时长，单位为秒。示例使用 3 秒。'],
    ['resolution', '视频分辨率。示例使用 720p。'],
  ],
  result: '创建、查询和下载都使用同一把 muse 分组密钥。创建后，将返回的 task_id 设为终端变量 TASK_ID。每隔 5–10 秒查询一次：status 为 done 时停止轮询并下载 MP4；为 failed 时停止轮询并查看返回的错误。查询超时可用原任务 ID 再查，不必重新创建。',
  samples: [
    {
      lang: '创建任务',
      source: `# 使用 muse 分组密钥；创建视频可能产生费用\ncurl -fsS -X POST '${url}' \\\n  ${auth} \\\n  -H 'Content-Type: application/json' \\\n  -d '{"model":"muse-video","prompt":"海浪拍打沙滩，镜头缓慢向前移动","duration":3,"resolution":"720p"}'`,
    },
    {
      lang: '查询状态',
      source: `TASK_ID='替换为创建时返回的 task_id'\ncurl -fsS "${url}/$TASK_ID" \\\n  ${auth}`,
    },
    {
      lang: '下载视频',
      source: `# 在同一终端中，确认 status 为 done 后执行\ncurl -fSL "${url}/$TASK_ID/content" \\\n  ${auth} \\\n  -o muse-video.mp4`,
    },
  ],
}

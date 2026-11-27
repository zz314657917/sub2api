export const DEFAULT_CODEX_MODEL = 'gpt-6.2-sol'

// Public catalog snapshot (2026-11-21). Count distinct listed names, not billing rows.
// muse-video is listed, but its provider is not identified in the catalog.
const unattributedVideo = ['muse-video']
export const gatewayProviders = [
  { name: 'OpenAI', icon: 'gpt-4', chat: ['gpt-6.2-sol','gpt-6.2-astra','gpt-6.1-terra','gpt-6.1-sol','gpt-6-luna','gpt-6-astra','gpt-5.6-terra','gpt-5.6-sol','gpt-5.6-luna'], image: ['gpt-image-2','gpt-image-2-official','gpt-image-2.6-flare','gpt-image-2.6-sunburst'] },
  { name: 'Anthropic', icon: 'claude', chat: ['claude-fable-5-2','claude-fable-5-1','claude-fable-5','claude-opus-5-5','claude-sonnet-5-5','claude-haiku-5-5'], image: [] },
  { name: 'Google', icon: 'gemini', chat: [], image: ['Nano-banana-2','Nano-banana-2.1','Nano-banana-Pro','gemini-3.1-flash-image','gemini-3.1-flash-image-preview-official','gemini-3-pro-image','gemini-3-pro-image-preview-official'] },
  { name: 'DeepSeek', icon: 'deepseek', chat: ['deepseek-v4.1-flash','deepseek-v4-pro'], image: [] },
  { name: '阿里云百炼', icon: 'qwen', chat: ['qwen4-max','qwen3.8-max'], image: [] },
  { name: 'xAI', icon: 'grok', chat: ['grok-4.7'], image: ['grok-imagine-image-2.0','grok-imagine-2.0-ext'] },
  { name: 'Moonshot', icon: 'kimi', chat: ['kimi-k3.1-pro','kimi-k3'], image: [] },
  { name: '智谱', icon: 'glm-4', chat: ['glm-5.3','glm-5.3-flash'], image: [] },
  { name: 'MiniMax', icon: 'minimax', chat: ['minimax-m3.1-flash'], image: [] },
  { name: '字节跳动', icon: 'doubao', chat: [], image: ['seedream-5-0-pro','seedream-5-0-lite'], video: ['doubao-seedance-1.0-pro-fast','doubao-seedance-1.0-pro-quality','doubao-seedance-1.5-pro','doubao-seedance-2.0','doubao-seedance-2.0-face','doubao-seedance-2.0-fast','doubao-seedance-2.0-fast-face','Doubao-Seedance-2.0-mini','Doubao Seedance 2.5'] },
  { name: '小米 MiMo', icon: 'mimo', chat: ['mimo-v2.6-pro'], image: [] },
]
export const gatewayListings = [...gatewayProviders, { name:'Muse 视频', icon:'', chat:[], image:[], video:unattributedVideo }]
export const gatewayStats = [
  { label: '大语言模型', count: new Set(gatewayProviders.flatMap(p => p.chat)).size },
  { label: '视觉生成模型', count: new Set([...gatewayProviders.flatMap(p => [...p.image, ...(p.video ?? [])]), ...unattributedVideo]).size },
  { label: '服务商', count: gatewayProviders.length },
]

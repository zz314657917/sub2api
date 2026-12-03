// Protocol IDs for the compatible image gateway. This list is not an account entitlement.
export const imageModelFamilies = {
  'Nano Banana': ['gemini-2.5-flash-image-preview', 'gemini-2.5-flash-image-preview-official', 'gemini-3-pro-image-preview', 'gemini-3-pro-image-preview-official', 'gemini-3.1-flash-image-preview', 'gemini-3.1-flash-image-preview-official', 'gemini-3.1-flash-lite-image', 'gemini-3.1-flash-lite-image-ext', 'gemini-nano-banana-2.1', 'gemini-nano-banana-2.1-ext'],
  'GPT Image': ['gpt-image-2', 'gpt-image-2-official', 'gpt-image-2.5-flare', 'gpt-image-2.5-sunburst', 'gpt-image-2.5-ext', 'gpt-image-2.6-flare', 'gpt-image-2.6-sunburst', 'gpt-image-2.6-ext'],
  Seedream: ['seedream-4.0', 'seedream-4.5', 'seedream-5-0-lite', 'seedream-5-0-pro', 'seedream-5-0-flash', 'seedream-5-5'],
  'Grok Imagine': ['grok-imagine-1.5-ext', 'grok-imagine-2.0-ext', 'grok-imagine-image-2.0'],
  Midjourney: ['midjourney'],
  FLUX: ['flux-kontext-pro', 'flux-kontext-max', 'flux-2-pro', 'flux-2-max', 'flux-2-flex', 'flux-3-image', 'flux-3-image-klein'],
  Kling: ['kling-v4-image', 'kling-v4-long-image'],
  Muse: ['muse-image-ext'], MAI: ['mai-image-2.6', 'mai-image-2.6-flash', 'mai-image-2.7', 'mai-image-2.7-flash'],
  MiniMax: ['minimax-h3-image', 'minimax-h3-image-highspeed'], HY: ['hy-image-v3.5-preview'],
  Qwen: ['qwen-image-2.0', 'qwen-image-2.0-pro', 'qwen-image-3.0', 'qwen-image-3.0-pro'], 'Z-Image': ['z-image-turbo'], Wan: ['wan2.7-image', 'wan2.7-image-pro'],
}
export const imageModelAliases: Record<string, string> = {
  'nano-banana-ext': 'gemini-2.5-flash-image-preview', 'nano-banana': 'gemini-2.5-flash-image-preview-official',
  'nano-banana-pro-ext': 'gemini-3-pro-image-preview', 'nano-banana-pro': 'gemini-3-pro-image-preview-official',
  'nano-banana-2-ext': 'gemini-3.1-flash-image-preview', 'nano-banana-2': 'gemini-3.1-flash-image-preview-official',
  'nano-banana-2-lite': 'gemini-3.1-flash-lite-image', 'nano-banana-2-lite-ext': 'gemini-3.1-flash-lite-image-ext',
  'nano-banana-2.1': 'gemini-nano-banana-2.1', 'nano-banana-2.1-ext': 'gemini-nano-banana-2.1-ext',
  'gpt-image-2-ext': 'gpt-image-2', 'seedream-4-0': 'seedream-4.0', 'seedream-4-5': 'seedream-4.5', 'seedream-5.0-lite': 'seedream-5-0-lite',
}
export const imageModelOptions = [...Object.values(imageModelFamilies).flat(), ...Object.keys(imageModelAliases)]

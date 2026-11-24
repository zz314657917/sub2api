export const imagePricingPlatforms = new Set([
  "antigravity",
  "gemini",
  "grok",
  "openai",
]);

export const supportsImagePricingPlatform = (platform: string): boolean =>
  imagePricingPlatforms.has(platform);

export const defaultAllowImageGenerationForPlatform = (platform: string): boolean =>
  platform === "grok" || platform === "gemini" || platform === "antigravity";

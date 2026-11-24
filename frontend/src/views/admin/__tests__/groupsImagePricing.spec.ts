import { defaultAllowImageGenerationForPlatform } from "../groupsImagePricing";
import { describe, expect, it } from "vitest";

import {
  imagePricingPlatforms,
  supportsImagePricingPlatform,
} from "../groupsImagePricing";

describe("groups image pricing platform support", () => {
  it("includes Grok media groups", () => {
    expect(supportsImagePricingPlatform("grok")).toBe(true);
    expect(imagePricingPlatforms.has("grok")).toBe(true);
  });

  it("keeps non-media group platforms out of the image pricing controls", () => {
    expect(supportsImagePricingPlatform("anthropic")).toBe(false);
  });
});

it("defaults image generation on only for Grok, Gemini, and Antigravity", () => {
  for (const platform of ["grok", "gemini", "antigravity"]) {
    expect(defaultAllowImageGenerationForPlatform(platform)).toBe(true);
  }
  for (const platform of ["openai", "composite", "anthropic"]) {
    expect(defaultAllowImageGenerationForPlatform(platform)).toBe(false);
  }
});

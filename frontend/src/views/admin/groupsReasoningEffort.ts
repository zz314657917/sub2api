import type { GroupReasoningEffortPolicy } from '@/types'
import { supportsGroupOpenAIFast } from './groupsOpenAIFast'

export const reasoningEfforts = ['minimal', 'low', 'medium', 'high', 'xhigh', 'max'] as const

export function normalizeGroupReasoningEffort(
  group?: { platform: string } & GroupReasoningEffortPolicy,
): Required<GroupReasoningEffortPolicy> {
  const supported = group && supportsGroupOpenAIFast(group.platform)
  const effort = supported ? group.max_reasoning_effort?.trim().toLowerCase() : ''
  return {
    max_reasoning_effort: reasoningEfforts.find(value => value === effort) ?? '',
    max_reasoning_effort_over_limit: supported && group.max_reasoning_effort_over_limit === 'deny'
      ? 'deny' : 'downgrade',
  }
}

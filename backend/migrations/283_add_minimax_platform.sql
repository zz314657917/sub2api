-- Migration 253 already permits MiniMax providers in both monitors and templates.
ALTER TABLE composite_model_routes DROP CONSTRAINT composite_model_routes_target_platform_check;
ALTER TABLE composite_model_routes ADD CONSTRAINT composite_model_routes_target_platform_check
    CHECK (target_platform IN ('anthropic','openai','gemini','antigravity','grok','kimi','zhipu','deepseek','minimax'));

ALTER TABLE channel_monitors DROP CONSTRAINT channel_monitors_check_mode_check;
ALTER TABLE channel_monitors ADD CONSTRAINT channel_monitors_check_mode_check
    CHECK (check_mode IN ('probe','quota','quota_probe')
        AND (provider <> 'antigravity' OR check_mode = 'quota'));

-- Update only the unedited body published by migration 272. Keep custom tutorials and publication state intact.
UPDATE tutorial_pages
SET content_md = replace(replace(content_md,
    $ark_old$复制创建响应的 `id`，替换下面的占位值。等待几秒再查询；直到 `status` 为 `succeeded`，从 `content.video_url` 获取视频。失败或取消就停止查询。创建超时不代表失败，不要直接重发创建请求，以免生成两单。$ark_old$,
    $ark_new$复制创建响应的 `id`，替换下面的占位值。本站不支持 `callback_url`，请用同一把密钥定时查询。`status` 为 `succeeded` 时，从 `content.video_url` 获取视频，`usage.completion_tokens` 是本次视频的用量。失败、取消或过期就停止查询。创建超时不代表失败，不要直接重发创建请求，以免生成两单。$ark_new$),
    $old$等待 `completed` 后查看返回的结果链接；若为 `failed`，查看错误信息，不要循环创建新任务。$old$,
    $new$用上面的 GET 接口查询，不要传回调地址。状态为 `completed` 时，从 `result_url` 获取视频；如果没有链接，请保留任务 ID 并联系管理员，不要重新提交。状态为 `failed` 时查看本站返回的错误信息。任务响应不提供账单金额；如需核对本站实际扣款，请登录本站查看用量记录。$new$),
    updated_at = NOW()
WHERE slug = 'seedance-video'
  AND md5(replace(content_md, E'\r\n', E'\n')) = '35249ec88cca962bbe957d7742eac0d2';

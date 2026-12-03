-- Fingerprints of stock bodies after migrations 224–234 and 257, normalized to LF.
-- Keep old slugs and never replace edited Markdown, titles, publication or permission settings.
WITH stock(slug, body_hash, model, guide_slug) AS (VALUES
    ('gpt-image-2', 'b183435185a6c599f357538cae52274c', 'gpt-image-2', 'gpt-image-2'),
    ('gpt-image-2-official', '39512b410b4de468118915a689dc4bdd', 'gpt-image-2-official', 'gpt-image-2-official'),
    ('gemini-3-pro-image-preview', '5d1eb4116ec98b823cc6fc90f6b99b84', 'gemini-3-pro-image-preview', 'gemini-3-pro-image-preview'),
    ('gemini-3-pro-image-preview-official', '328201447ddec3d7676126a6525104f0', 'gemini-3-pro-image-preview-official', 'gemini-3-pro-image-preview-official'),
    ('gemini-3-1-flash-image-preview', '2371cd209d55b537bb45c5f3900c8090', 'gemini-3.1-flash-image-preview', 'gemini-3-1-flash-image-preview'),
    ('gemini-3-1-flash-image-preview-official', 'c7ac27e3f61faebc83f9d0e343271330', 'gemini-3.1-flash-image-preview-official', 'gemini-3-1-flash-image-preview-official'),
    ('midjourney', '9b47dbce6af207d6227d44e12eddd60f', 'midjourney', 'midjourney'),
    ('doubao-seedance-4-0', 'e8161471ed38cd0aa948929b6e7d48e6', 'seedream-4.0', 'seedream-4-0'),
    ('doubao-seedance-4-5', 'd2b2ad8e131dd1e531b81e453ef99500', 'seedream-4.5', 'seedream-4-5'),
    ('grok-imagine-2-0-ext', 'ad5b53e8338a2c72b340d5fcf68a8a38', 'grok-imagine-2.0-ext', 'grok-imagine-2-0-ext'),
    ('grok-imagine-image-2-0', 'c13d085f45293766463547fa42de3dfe', 'grok-imagine-image-2.0', 'grok-imagine-image-2-0'),
    ('seedream-5-0-pro', '1eb4e1b01e9dc5ef42875c37350f6b53', 'seedream-5-0-pro', 'seedream-5-0-pro'),
    ('seedream-5-0-lite', '3ab974f4d414a67261ddec152988dd08', 'seedream-5-0-lite', 'seedream-5-0-lite'),
    -- On CRLF installs, the exact-fragment substitution in 257 did not match these two bodies.
    ('seedream-5-0-pro', '06107f71783c1aecd7a0cb6aa313f228', 'seedream-5-0-pro', 'seedream-5-0-pro'),
    ('seedream-5-0-lite', 'e07d9435b308432007641ba14eb9b338', 'seedream-5-0-lite', 'seedream-5-0-lite')
)
UPDATE tutorial_pages AS p
SET content_md = format($md$# %s

使用有权调用 `%s` 的分组密钥，将它设为环境变量 `SUB2API_KEY`。是否可用取决于密钥、分组和站点配置。

```bash
curl -sS -X POST 'https://ai.3zapi.cc%s' \
  -H "Authorization: Bearer $SUB2API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"%s","prompt":"画一束窗边的郁金香"}'
```

同步成功后遍历 `data[].url`，及时下载文件。若响应超时且不知道是否成功，请先核查调用记录，不要盲目重投。

%s

[查看该模型的参数和完整示例](/tutorial/api-reference/models/guide-%s)
$md$, p.title, stock.model,
    CASE WHEN stock.model = 'midjourney' THEN '/v1/midjourney/generations' ELSE '/v1/images/generations' END,
    stock.model,
    CASE WHEN stock.model = 'midjourney' THEN '此兼容入口返回最终图片。若需放大、变化、重绘或查询本地任务，请从[动作指南](/tutorial/api-reference/models/guide-midjourney-actions)中的 imagine 开始。'
    ELSE '如已启用异步图像任务，可将同一请求体提交至 `POST /v1/images/generations/async`。HTTP 202 表示已受理；保存顶层 `task_id` 和 `poll_url`，用原密钥 `GET /v1/images/tasks/{task_id}`。`processing` 时继续查询，`completed` 时读取 `result.data[].url`，`failed` 时查看 `error`。' END,
    stock.guide_slug),
    description = CASE WHEN p.description = '使用 Grok Imagine 2.0 Ext 异步文生图。' THEN '使用 Grok Imagine 2.0 Ext 生成图像。' ELSE p.description END,
    updated_at = NOW()
FROM stock
WHERE p.slug = stock.slug AND md5(replace(p.content_md, chr(13), '')) = stock.body_hash;

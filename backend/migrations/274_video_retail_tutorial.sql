-- Replace only the unedited Seedance tutorial body left by migration 273.
UPDATE tutorial_pages
SET content_md = $video_retail_md$# Seedance 视频生成：创建任务与获取视频

视频不是立即返回的：先提交一次任务，保存返回的 `id`，再用同一把密钥查询结果。官方满血版按视频 Token 计费，特价版按秒计费；两者的请求不能混用。

## 1. 准备本站密钥

登录本站，打开「API 密钥」→「创建密钥」，厂商选 **OpenAI**，再选有对应视频权限和额度的分组。没有可选分组时，请先联系管理员开通。使用你自己的本站密钥，不需要供应商密钥。

[[link-button href="/keys" label="打开 API 密钥页面"]]

下面是 Bash 示例。在自己的终端输入密钥，不要放进网页前端或截图里。提交成功可能产生费用。

```bash
BASE_URL='https://ai.3zapi.com'
read -rs -p '请输入本站 API 密钥：' SUB2API_KEY; printf '\n'
```

## 2. 提交前查你的本站单价

```bash
curl -sS "$BASE_URL/v1/sub2api/video/prices" -H "Authorization: Bearer $SUB2API_KEY"
```

按 `provider`、`model`、`resolution` 和 `has_reference_video` 选择规格。`quoted` 时 `unit_price` 是十进制字符串，单位为 `site_balance_unit`（本站余额单位），按 `billing_unit` 所示每百万输出视频 Token（`million_completion_tokens`）或每计费秒（`second`）。这是 `observed_at` 时刻的本站售价，不锁价，不保证余额或即时库存，也不是你卖给终端客户的价格。

V2 旧目录可能无法证实每秒单价，返回 `{"quote_status":"unquotable","billing_unit":null,"unit_price":null}`（节选）。`null` 不代表免费，不能用它自动报价；结算后仍可查实扣。明确为零的有效报价是字符串 `"0"`。

## 3. 官方满血版：先生成一段 5 秒视频

以下示例用 Seedance 2.0 Fast 生成 720p 视频。如果分组提供的是模型别名，把 `model` 换成管理员发布的名字。

```bash
curl -sS "$BASE_URL/api/v3/contents/generations/tasks" \
  -H "Authorization: Bearer $SUB2API_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"doubao-seedance-2-0-fast-260128","content":[{"type":"text","text":"海浪轻轻拍打沙滩，镜头缓慢向前移动"}],"resolution":"720p","duration":5,"ratio":"16:9"}'
```

复制创建响应的 `id`，替换下面的占位值。本站不支持 `callback_url`，请用同一把密钥定时查询。`status` 为 `succeeded` 时，从 `content.video_url` 获取视频，`usage.completion_tokens` 是本次视频的用量。失败、取消或过期就停止查询。创建超时不代表失败，不要直接重发创建请求，以免生成两单。

```bash
TASK_ID='替换为创建响应的 id'
curl -sS "$BASE_URL/api/v3/contents/generations/tasks/$TASK_ID" -H "Authorization: Bearer $SUB2API_KEY"
```

| 版本 | model | 可选 resolution |
|---|---|---|
| 2.0 标准 | `doubao-seedance-2-0-260128` | `480p`、`720p`、`1080p`、`4k` |
| 2.0 Fast | `doubao-seedance-2-0-fast-260128` | `480p`、`720p` |
| 2.0 Mini | `doubao-seedance-2-0-mini-260615` | `480p`、`720p` |
| 2.5 标准 | `doubao-seedance-2-5-260628` | `480p`、`720p`、`1080p`、`4k` |

以分组实际开放规格为准。分辨率写在顶层 `resolution`，不要写进提示词。带参考视频时，把下面的对象加入 `content` 数组，并替换为自己有权使用的素材地址。网关会自动选择有参考视频的档位，**不用给模型名加 `-input`**；只传图片不算参考视频。

```json
{"type":"video_url","role":"reference_video","video_url":{"url":"asset://替换为素材ID"}}
```

## 4. 按秒特价版：使用 V2 接口

仅在管理员已开放并定价时使用。以下是 2.5 Flash 特价版 720p 无参考视频的示例；请使用管理员从账号目录同步并开放的模型 ID。示例 ID 是 `sd_2.5_flash_special`，其中 `2.5` 的点不能改成下划线；不要用广场展示名代替。这条接口用 `prompt`，不用官方满血版的 `content`。

```bash
REQUEST_KEY="$(uuidgen)"
curl -sS "$BASE_URL/v2/model-center/tasks" \
  -H "Authorization: Bearer $SUB2API_KEY" -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $REQUEST_KEY" \
  -d '{"model":"sd_2.5_flash_special","prompt":"海浪轻轻拍打沙滩","resolution":"720p"}'
```

每个新任务使用一个新的 `Idempotency-Key`。同一任务需要重试时，保留原来的键和完全相同的请求正文，不重新执行生成键的命令。查询使用创建响应的 `id`，不是 `task_id`：

```bash
TASK_ID='替换为 V2 创建响应的 id'
curl -sS "$BASE_URL/v2/model-center/tasks/$TASK_ID" -H "Authorization: Bearer $SUB2API_KEY"
```

用上面的 GET 接口查询，不要传回调地址。状态为 `completed` 时，从 `result_url` 获取视频；如果没有链接，请保留任务 ID 并联系管理员，不要重新提交。状态为 `failed` 时查看本站返回的错误信息。任务响应不提供本站实扣金额，请用下方账单接口核对。

## 5. 用原密钥查本站实扣

先查单价，选一个版本提交一次，再用该版本的原生 GET 查询视频。把创建响应里的 `id` 赋给 `TASK_ID`，用同一把密钥查账单，两条命令只需选对应版本的一条：

```bash
curl -sS "$BASE_URL/v1/sub2api/video/ark/tasks/$TASK_ID/receipt" -H "Authorization: Bearer $SUB2API_KEY"
curl -sS "$BASE_URL/v1/sub2api/video/globalaiopc_v2/tasks/$TASK_ID/receipt" -H "Authorization: Bearer $SUB2API_KEY"
```

尚未结算与已落账的响应示例（金额仅为示例）：

```json
{"id":"example-id","provider":"ark","billing_status":"pending","actual_cost":null,"amount_unit":"site_balance_unit","usage":null}
```

```json
{"id":"example-id","provider":"ark","billing_status":"settled","actual_cost":"2.34","amount_unit":"site_balance_unit","usage":{"completion_tokens":100000}}
```

`no_charge` 或 `refunded` 表示已确认金额为 `"0"`；`unavailable` 表示历史证据不足，金额仍为 `null`。V2 已落账时可读 `actual_cost`，没有可核实的实测计费秒数时 `usage` 为 `null`，不能用请求时长代替。账单不提供视频，不会推动结算或退款；Ark 仍需原生状态 GET 推动结算，重复刷新账单不会补单。原密钥余额用尽也可查自有旧单，同一用户的另一把密钥不能查。
$video_retail_md$,
    updated_at = NOW()
WHERE slug = 'seedance-video'
  AND md5(replace(content_md, E'\r\n', E'\n')) = '002488d6a065c6ccb30e08b0a2ddd499';

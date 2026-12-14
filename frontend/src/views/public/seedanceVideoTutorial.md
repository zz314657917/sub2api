# Seedance 视频生成：创建任务与获取视频

视频不会立即返回：先提交任务，保存返回的 `id`，再用同一把密钥查询结果。官方折扣版（`3zapi`）和特价版（`3zapi_v2`）使用独立接口与计费规则；广场价格仅供参考，实际可用规格和价格请用调用密钥查询。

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

按 `provider`、`model`、`resolution` 和 `has_reference_video` 选择规格。`quoted` 时 `unit_price` 是十进制字符串，单位为 `site_balance_unit`（本站余额单位），按 `billing_unit` 计价。未开通线路、无匹配规格或未配置计费时，分别检查同密钥可见报价和本站返回错误类型，不要用目录价格推断可用性。官方折扣版若报价标记 `pricing_mode: actual_credits`，且 `billing_unit: million_total_tokens`，单价表示每百万输入与输出 Token 合计的本站参考售价；仅在该规格可核实时提供。原生 Token 计价若标记 `million_completion_tokens`，则表示每百万输出 Token。按秒特价版沿用对应计费单位。价格仅是 `observed_at` 时刻参考价，不锁价、不保证余额或即时库存。实扣线路按所选规格和生成时长自动预留余额，结算后退还差额，金额异常时转待核账。最终以任务账单为准。

V2 旧目录可能无法证实每秒单价，返回 `{"quote_status":"unquotable","billing_unit":null,"unit_price":null}`（节选）。`null` 不代表免费，不能用它自动报价；结算后仍可查实扣。明确为零的有效报价是字符串 `"0"`。

## 3. 官方折扣版：先生成一段 5 秒视频

以下示例用 Seedance 2.0 Fast 生成 720p 视频。如果分组提供的是模型别名，把 `model` 换成管理员发布的名字。

```bash
curl -sS "$BASE_URL/api/v3/contents/generations/tasks" \
  -H "Authorization: Bearer $SUB2API_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"doubao-seedance-2-0-fast-260128","content":[{"type":"text","text":"海浪轻轻拍打沙滩，镜头缓慢向前移动"}],"resolution":"720p","duration":5,"ratio":"16:9"}'
```

复制创建响应的 `id`，替换下面的占位值。本站不支持 `callback_url`，请用同一把密钥定时查询。`status` 为 `succeeded` 时，从 `content.video_url` 获取视频。按实扣结算的线路不返回 `usage`；旧版原生任务可能返回 `usage.completion_tokens`，它是输出 Token 数，不是扣费金额。失败、取消或过期就停止查询。只有明确已开通的线路支持本站幂等重放。对这类线路，创建请求建议带唯一 `Idempotency-Key`：重试必须保留原键和完全相同的原始 JSON 请求体；无键时，相同原始请求体会重放之前的提交。要再次生成相同内容，请使用一个新的显式键。未开通该线路的旧版调用不保证幂等；超时先用原密钥核对状态，不要另起任务。

创建返回 HTTP 409 时，请区分 `conflict`（核对幂等键、请求正文和原任务绑定）与 `submission_unconfirmed`（保留返回的任务 ID，联系管理员核实，不要另起任务）。

```bash
TASK_ID='替换为创建响应的 id'
curl -sS "$BASE_URL/api/v3/contents/generations/tasks/$TASK_ID" -H "Authorization: Bearer $SUB2API_KEY"
```

| 版本 | model | 官方文档列出的 resolution |
|---|---|---|
| 2.0 标准 | `doubao-seedance-2-0-260128` | `480p`、`720p`、`1080p`、`4k` |
| 2.0 Fast | `doubao-seedance-2-0-fast-260128` | `480p`、`720p` |
| 2.0 Mini | `doubao-seedance-2-0-mini-260615` | `480p`、`720p` |
| 2.5 标准 | `doubao-seedance-2-5-260628` | `480p`、`720p`、`1080p`、`4k` |

只有管理员核验并开通的规格才可用；文档列出的官方规格不代表你的密钥或分组已开通。分辨率放在顶层 `resolution`，不要写进提示词。上述版本时长为 4–15 秒，2.5 标准为 4–30 秒；创建时均须有文本提示，素材类型和互斥约束以接口参数为准。带参考视频时，把下面的对象加入 `content` 数组，并替换为自己有权使用的素材地址。网关会自动选择有参考视频的档位，**不用给模型名加 `-input`**；只传图片不算参考视频。

```json
{"type":"video_url","role":"reference_video","video_url":{"url":"asset://替换为素材ID"}}
```

## 4. 按秒特价版：使用 V2 接口

仅在管理员已开放并定价时使用。以下是 2.5 Flash 特价版 720p 无参考视频的示例；请使用管理员从账号目录同步并开放的模型 ID。示例 ID 是 `sd_2.5_flash_special`，其中 `2.5` 的点不能改成下划线；不要用广场展示名代替。这条接口用 `prompt`，不用官方折扣版的 `content`。

```bash
REQUEST_KEY="$(uuidgen)"
curl -sS "$BASE_URL/v2/model-center/tasks" \
  -H "Authorization: Bearer $SUB2API_KEY" -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $REQUEST_KEY" \
  -d '{"model":"sd_2.5_flash_special","prompt":"海浪轻轻拍打沙滩","resolution":"720p","duration":5}'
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
curl -sS "$BASE_URL/v1/sub2api/video/3zapi/tasks/$TASK_ID/receipt" -H "Authorization: Bearer $SUB2API_KEY"
curl -sS "$BASE_URL/v1/sub2api/video/3zapi_v2/tasks/$TASK_ID/receipt" -H "Authorization: Bearer $SUB2API_KEY"
```

尚未结算与已落账的响应示例（金额仅为示例）：

```json
{"id":"example-id","provider":"3zapi","billing_status":"pending","actual_cost":null,"amount_unit":"site_balance_unit","usage":null}
```

```json
{"id":"example-id","provider":"3zapi","billing_status":"settled","actual_cost":"2.34","amount_unit":"site_balance_unit","usage":null}
```

`no_charge` 或 `refunded` 表示已确认金额为 `"0"`；`unavailable` 表示历史证据不足，金额仍为 `null`。已开通官方折扣版线路使用 `3zapi` 和站内任务 ID 查账；旧版原生任务仍用其原有任务 ID。实扣线路和特价版账单的 `usage` 为 `null`，请直接读取 `actual_cost`。账单不提供视频，不会推动结算或退款；请通过任务状态 GET 查询生成结果，重复刷新账单不会补单。原密钥余额用尽也可查自有旧单，同一用户的另一把密钥不能查。

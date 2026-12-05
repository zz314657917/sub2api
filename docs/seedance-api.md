# Seedance 原生 API

官方折扣版（`provider: 3zapi`）使用 `content[]` 创建异步视频任务，无需转换为 `messages` 或 `prompt`。通过 HTTP 接口可以创建、查询和删除任务。已有 `/v1/videos/generations` 接口不变。

## 管理员配置

1. 创建 **OpenAI → API Key** 账号，填写 Ark API Key 和 Base URL，例如 `https://ark.cn-beijing.volces.com/api/v3`。兼容服务可填写自己的 `/api/v3` 或 `/v3` 地址。
2. 在账号的「端点能力」勾选 **Seedance (Ark)**。它默认关闭；仅提供 Ark 视频的账号可取消文本和 Embeddings。批量编辑时，须先启用「端点能力」修改，再选择要应用到全部目标账号的完整集合；不启用则保留各账号原配置。
3. 将账号加入调用方使用的 OpenAI 分组，并启用分组的「允许图片生成」（`allow_image_generation`）：原生视频的创建也检查这项媒体权限。使用按模型路由的 Key 时，最终解析出的目标必须是具备该权限的 OpenAI 分组。如果另行限制了账号的支持能力（`extra.supported_capabilities`），必须包含 **视频**；未限制则不用额外配置。
4. 配置客户端别名到**实际上游模型**的映射。可以直接映射到下表中的原生模型 ID；如果映射到 `ep-*` 推理接入点，还须在**每个可被选中的账号**上明确绑定接入点的原生模型 ID。以账号管理 API 的字段为例（仅示意这两个字段，更新时保留其他凭证与设置）：

   ```json
   {
     "credentials": {"model_mapping": {"seedance-video": "ep-example"}},
     "extra": {"seedance_endpoint_models": {"ep-example": "doubao-seedance-2-0-260128"}}
   }
   ```

   该示例向上游发送的 `model` 仍为 `ep-example`。接入点绑定按账号、完整接入点 ID 匹配，不支持通配符或按别名猜版本；切换接入点模型时同步更新绑定。模型广场展示行的 `-input` 不是原生模型名。

### 配价清单（24 档）

每个开放的规格都要有自己的**完整计费键**：`ark-seedance-<系列>-<分辨率>-<后缀>`。例如 `ark-seedance-2.0-standard-4k-no-refvideo`。每行有两个后缀，`no-refvideo` 表示没有参考视频（仅图片也在此档），`refvideo` 表示 `content[]` 包含合法的 `video_url`，角色为 `reference_video`。参考视频可使用 HTTP(S) 地址或 `asset://素材ID`。

下列数值是仓库默认模型广场的**对客参考价（人民币 / 百万视频 token）**，不是自动生效的定价、采购成本或毛利。请按已确认的价格及站内单位换算后配置；若只开放部分规格，未报价的规格应继续拒绝创建。

| 原生模型 ID | 系列 | 分辨率 | `no-refvideo` | `refvideo` |
|---|---|---|---:|---:|
| `doubao-seedance-2-0-260128` | `2.0-standard` | `480p` | 39.1 | 23.8 |
| 同上 | `2.0-standard` | `720p` | 39.1 | 23.8 |
| 同上 | `2.0-standard` | `1080p` | 43.35 | 26.35 |
| 同上 | `2.0-standard` | `4k` | 23.4 | 14.4 |
| `doubao-seedance-2-0-fast-260128` | `2.0-fast` | `480p` | 22.2 | 13.2 |
| 同上 | `2.0-fast` | `720p` | 22.2 | 13.2 |
| `doubao-seedance-2-0-mini-260615` | `2.0-mini` | `480p` | 11.5 | 7 |
| 同上 | `2.0-mini` | `720p` | 11.5 | 7 |
| `doubao-seedance-2-5-260628` | `2.5-standard` | `480p` | 59.50 | 35.70 |
| 同上 | `2.5-standard` | `720p` | 59.50 | 35.70 |
| 同上 | `2.5-standard` | `1080p` | 65.45 | 39.10 |
| 同上 | `2.5-standard` | `4k` | 26.35 | 16.15 |

**在哪里配：** 在有效 OpenAI 分组的模型定价中填完整键，选择 **token 模式**，明确填写平坦的「输出单价」，不要配阶梯。如果分组**没有该键**，才查其所属有效渠道的 OpenAI 模型定价；如果分组有该键但模式错误、输出价为空、重复或含阶梯，将拒绝创建，不会改用渠道价。通配符、通用模型价、广场价和按秒/按次价都不能兜底。明确填 `0` 才是免费。计费键不是用户可请求的模型；若渠道限制可路由模型，须另按原配置放行实际模型或别名。

**单位换算：** 先确认 1 元人民币折合多少站内余额单位（不能从表单货币符号推断）。若换算率是 `k` 站内单位/元，表单「输出单价 / 百万 token」填 `参考价 × k`；分组/渠道编辑器保存时自动除以 `1,000,000`。直接配置管理 API 的 `output_price` 才填写**每个**输出 token 的站内单价。上述 2.5 标准版的参考价已含八五折，2.0 标准版 4K 已含九折，2.0 Fast 已含六折，Mini 已含五折，其余 2.0 标准版已含八五折，不要再叠加一次客户折扣。

以 **1:1 的单位换算**、有效倍率 **1×** 为验收前提：2.0 标准 4K 的两项在表单填 `23.4` / `14.4`，在 API 分别为 `0.0000234` / `0.0000144`。`100,000` 个 `completion_tokens` 应收 `2.34` / `1.44` 站内单位；若有参考视频且有效倍率为 `1.5×`，应收 `2.16`，而不是查询时再乘倍率。

## 调用

将 `SUB2API_BASE_URL` 设为网关站点地址（不含版本路径），`SUB2API_KEY` 设为本站签发的 API 密钥。兼容原生任务接口的 SDK 可将 Base URL 设为 `$SUB2API_BASE_URL/api/v3`。

```bash
curl "$SUB2API_BASE_URL/api/v3/contents/generations/tasks" \
  -H "Authorization: Bearer $SUB2API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "seedance-video",
    "content": [{"type": "text", "text": "海浪轻轻拍打沙滩"}],
    "duration": 5,
    "resolution": "720p",
    "ratio": "16:9",
    "generate_audio": true
  }'

# 将创建响应中的原生 id 赋给 TASK_ID；查询直到任务进入终态。
curl "$SUB2API_BASE_URL/api/v3/contents/generations/tasks/$TASK_ID" \
  -H "Authorization: Bearer $SUB2API_KEY"

curl -X DELETE "$SUB2API_BASE_URL/api/v3/contents/generations/tasks/$TASK_ID" \
  -H "Authorization: Bearer $SUB2API_KEY"
```

三个操作也支持 `/v3`、`/v1` 和无版本前缀：将示例中的 `/api/v3` 替换为相应前缀即可。`GET /contents/generations/tasks` 列表不开放；查询和删除须指定原生任务 ID。

创建只返回原生 `id`。查询保留任务 `id`、原生 `status`，成功时可读取 `content.video_url`、可选的 `content.last_frame_url` 和 `usage.completion_tokens`。网关只返回已知的视频规格、时间等字段；私有 `ep-*`、供应商扩展字段、原始错误和响应头不透传。任务失败时 `error.code` 为 `task_failed`，不要依赖供应商诊断文案。删除成功时响应体为空。

`callback_url` 等供应商直发回调不受支持，带回调配置的创建请求会在提交上游前返回 HTTP 400。请用原网关密钥轮询任务。

`model` 和非空 `content[]` 必填。分辨率仅用顶层 `resolution` 指定；省略时网关按 `720p` 报价并明确发送 `720p`，4K 向上游发送 `4k`。提示词中的 `--rs` / `--resolution` 会被拒绝，以免规格与实收价格不同。Draft（含 `draft_task`）、Flex 等非默认服务档位，以及 Fast/Mini 的 1080p 或 4K 不在上述报价内，不会提交上游。创建请求不因上游错误自动重试：上游可能已受理但响应未送达，重复提交可能创建另一个付费任务。

## 任务归属与计费

- 保存报价中的 `provider` 和创建响应中的 `id`。查询视频结果使用原生 `id`，查账时同时使用这两个值。任务归属记录不会延长视频结果的保留期。
- 查询和删除须由创建任务的用户使用原网关 API Key，且该 Key 当前仍有权访问创建时绑定的分组。网关只使用原提交账号；账号不可用时不会改用其他账号。
- 官方折扣版（`3zapi`）创建时不预扣，但会在转发前锁定 SKU、基础输出单价、有效倍率和最终单价。用户/分组覆盖、会员和峰时倍率沿用原有规则，只计算一次。查询收到 `status: "succeeded"` 时以首份有效成功用量结算：`实收 = usage.completion_tokens × 锁定的最终单价`。不另加参考素材 token，不按秒估算。改价、改倍率、跨时段或重复查询都不会改变已建任务的应收或重复扣款。
- 零用量是有效账单，缺失、负数、非整数不是。失败、取消和过期均不收这笔费用；删除遵循上游语义，不自动退款。任务表保留请求哈希、创建时的模型映射、内部报价快照与终态证据（`id`、`status`、`usage.completion_tokens`），不保存完整请求或素材 URL，不向调用者返回内部快照。
- 历史任务沿用原定价。新任务的报价记录无法核实时，停止扣款并由管理员核查，不会按旧价或当前价重算。
- 网关不在后台追单。折扣版任务生成成功后，仍需用创建时的密钥查询成功结果才会触发结算；查询账单不会触发结算。

### 经销商：先查本站单价，完成后查实扣

使用本站 Bearer API Key。先查价，再从查到的规格中选择一项提交一次。报价中的 `provider` 决定提交接口和账单路径：`3zapi` 是官方折扣版，提交示例见上文；`3zapi_v2` 是官方特价版，使用当前开放的父模型 ID 和幂等键。同一特价版任务如需重试，复用原 `Idempotency-Key` 和完全相同的正文。

**V2 按时长自动预留的规格**：创建请求必须显式传入 `duration`（正整数，单位为秒），不能省略或依赖默认值。本站提交上限为 15 秒；具体可选时长以所选模型为准，并非每个模型都支持 15 秒。创建时按请求时长冻结本单预计金额，不是冻结整个安全上限；最终实扣以任务账单为准。下例假设所选规格支持 5 秒。

```bash
curl -sS "$SUB2API_BASE_URL/v1/sub2api/video/prices" -H "Authorization: Bearer $SUB2API_KEY"
# V2 提交示例；只在 Key 有权使用此规格时执行。
REQUEST_KEY="$(uuidgen)"
curl -sS "$SUB2API_BASE_URL/v2/model-center/tasks" \
  -H "Authorization: Bearer $SUB2API_KEY" -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $REQUEST_KEY" \
  -d '{"model":"sd_2.5_flash_special","prompt":"海浪轻轻拍打沙滩","resolution":"720p","duration":5}'
```

`observed_at` 时刻的售价不是锁价，不承诺余额或即时库存。`quoted` 的 `unit_price` 是十进制字符串，单位为本站余额单位，每百万输出视频 Token 或每计费秒。`unquotable` 时不要自动报价；V2 旧目录不能证实每秒单价时返回 `billing_unit:null`、`unit_price:null`，不是免费。明确的零价是 `"0"`。本站售价是你的采购成本，不是你卖给下游客户的售价。

用创建响应中的 `id` 设置 `TASK_ID`。用相同 Key 查询对应版本的原生任务状态和视频，再读账单：

```bash
# 官方折扣版（3zapi）
curl -sS "$SUB2API_BASE_URL/api/v3/contents/generations/tasks/$TASK_ID" -H "Authorization: Bearer $SUB2API_KEY"
curl -sS "$SUB2API_BASE_URL/v1/sub2api/video/3zapi/tasks/$TASK_ID/receipt" -H "Authorization: Bearer $SUB2API_KEY"
# 官方特价版（3zapi_v2；此处的 TASK_ID 必须是特价版返回的 id）
curl -sS "$SUB2API_BASE_URL/v2/model-center/tasks/$TASK_ID" -H "Authorization: Bearer $SUB2API_KEY"
curl -sS "$SUB2API_BASE_URL/v1/sub2api/video/3zapi_v2/tasks/$TASK_ID/receipt" -H "Authorization: Bearer $SUB2API_KEY"
```

尚未结算与已落账的示例（金额仅为示例）：

```json
{"id":"example-id","provider":"3zapi_v2","billing_status":"pending","actual_cost":null,"amount_unit":"site_balance_unit","usage":null}
```

```json
{"id":"example-id","provider":"3zapi_v2","billing_status":"settled","actual_cost":"2.34","amount_unit":"site_balance_unit","usage":null}
```

`no_charge`、`refunded` 表示已确认金额为 `"0"`；`unavailable` 表示证据不足。只能查原 Key 自己的账单，即使余额已用尽或 Key 已换分组。V2 即使不能报价，也能查询最终实扣；没有可核实的计费秒数时 `usage` 为 `null`。折扣版仍需通过 GET 查询原生任务状态来推进结算，查询账单不会补单或退款。

### 开放新规格前的灰度顺序

1. 保持新建流量关闭，先让**所有处理创建及查询/结算的实例**都支持版本化快照，避免旧节点处理新任务；回滚时也不要让旧节点接手未结清的新任务。
2. 核对每个实际 Ark 账号的端点绑定、开放的 SKU、币种换算、同币种的采购成本及各用户的有效倍率。若目标毛利率为 10%，逐档按 `(实收 − 同币种实际成本) / 实收` 核算；八五折或九折是对客折扣，不是毛利保证。
3. 在隔离分组用模拟上游核对两档 4K 及非 1× 倍率；逐单比较任务 `billing_model`（SKU）、首份成功 `completion_tokens`、快照最终单价、用量日志的 `billing_tier`、`rate_multiplier`、`actual_cost` 和余额扣款。
4. 经授权后才开放有限流量，并用同一批任务的**真实 Ark 账单**核对实际用量、币种、成本和实收，监控未结算任务，再决定是否扩大流量。本地模拟不能证明真实扣费、实际毛利或无漏收。

协议参考：[火山官方 Go SDK](https://github.com/volcengine/volcengine-go-sdk/blob/master/service/arkruntime/model/content_generation.go)、[创建任务](https://www.volcengine.com/docs/82379/1520757)、[查询任务](https://www.volcengine.com/docs/82379/1521309)。

# 后端开发笔记

最后更新：2026-10-30

## 转发前选路与空流重试（2026-10-27／28）

- `b3091c1c9`：多分组存在兼容且有资格的路由、但受冷却／共享熔断暂阻时，初次选路后最多三次重选，等待1／2／4秒；取消停止后续尝试。模型／请求类型不匹配仍 `403 NO_MATCHING_GROUP_ROUTE`，暂时耗尽为 `503 GROUP_ROUTE_TEMPORARILY_UNAVAILABLE`、`Retry-After: 5`。七秒只代表新增等待上限，不保证路由已恢复。
- 选路仍执行专属组权限、订阅和固定账号检查；本地选路失败不写上游健康／冷却，不缓存 terminal failure。未使用的半开租约用有界非取消 context 释放一次；整个重选发生在 provider 转发前，不重放上游请求或重复计费。
- `416410eac`：Responses sync/ticker/passthrough 只缓冲明确已知的空文本、空 reasoning／refusal／内容片段和可重试前置错误帧；unknown、malformed、缺失／null／类型异常字段、空白文本、工具公告／完成及 encrypted reasoning 仍是输出边界，已有输出不重放。
- OpenAI API-key／OAuth／setup-token 的合资格 HTTP overload 使用请求级标记，安全 `Retry-After` 等待最多8秒；保留重试次数、账号选择、并发、headers 和取消语义。不记账号健康失败、不临时禁用、不伪造成功采样；真实 auth／quota／429、WS、原生 Anthropic、CN 等继续原策略。
- 重新核对 [路由 QA](../docs/workflow/qa-reports/group-route-retry-20261027.md)、[B2 QA](../docs/workflow/qa-reports/upstream-b2-retry-20261028.md)，回归资格拒绝、取消、输出后不重放、slot／body／usage 及部分图片结果；不能只测“重试后成功”。

## 断开后的计费与资源收尾（2026-10-28）

- `8f0d51ba8` 覆盖 Gemini／Anthropic／OpenAI 的指定流式链路：断开或异常中断后保留可信累计 usage／partial error，无 usage 不造账，failover 不携带可计费 partial result。Gemini 图片仅统计已完整写给客户端的交付，partial write 不默认计一张。
- 取消的首响应尝试要求显式 Committed 证据，不凭 prelude Size 或本地 started 标记计费；已输出内容不重放。Anthropic／OpenAI 的读取具有 idle 与 total 上限，terminal 后关闭 body，退出 join reader，同一实际 body 只关闭一次。
- worker stopped／nil 时使用有界同步兜底；原显式 overflow drop/sample 策略与 mandatory images 记录保留。trial、account/user slot 和队列按各自所有权收尾一次，不能为补计费重复释放或重放业务。
- 本地验收及重新核对入口为 [断开计费 QA](../docs/workflow/qa-reports/stream-disconnect-billing-20261028.md)；关注输出／usage／关闭次数／取消与异常分支。原 service-unit4及每标签 WebSocket7失败和 keepalive flaky 保留；loopback／fixture／overlay 不能替代真实 provider、数据库或 race detector。
- A1–A7 `691a1f8d5` 同时收口频率冷却、缓存读取、UTF-16 指纹、分页和媒体等选择性修复，见 [A 批 QA](../docs/workflow/qa-reports/upstream-a-fixes-20261028.md)。上述三个批次后续已提交推送，报告中的“未提交／推送”是发布前快照；当前发布身份见 [任务快照](tasks/current-task.md)。本次知识补写不执行构建、测试、容器、迁移或部署。

## 渠道监控 V1 与计划调度边界（2026-10-26）

- `445d5ed38` 选择性适配 upstream V1 九平台监控，支持 Chat/Responses、探活/配额/组合模式、关联账号、路径兼容与间隔抖动；MiniMax 仅探活，Antigravity 仅配额。不迁入 V2/OpenCode 或新的账号架构。
- 配额明细只允许管理端展示；公共/用户监控页继续隐藏，不能因为新增 quota 字段而直接透传管理端响应。
- 监控迁移 `253_channel_monitor_upstream.sql` 与 Pelican 迁移 `252_pelican_preferred_accounts.sql` 已进入提交，但任务记录没有数据库执行证据；部署前须单独确认目标数据库迁移与真实 provider/DB 联调。
- `55b3b1dce` 中的 `preferred_account_ids` 按计划保存选择顺序，逐个检查资格并获取并发名额，耗尽后有限自动回退；空列表维持自动调度。保留分组/平台/模型/额度/代际检查与四计划并行，provider 尝试后不换号重试，不改账号全局优先级。
- 依据 `docs/workflow/qa-reports/channel-monitor-upstream-20261026.md` 与 `pelican-plans-publish-20261026.md`。定向测试、迁移静态检查、构建和模拟 API 浏览器证据不能替代迁移执行或真实运行验收；宽 unit 的既有失败仍在对应报告中保留，本次知识补写不重跑业务测试。

## 分层约定

- `cmd/server` 负责启动和依赖注入，不放业务逻辑。
- `server/routes` 负责路由注册和中间件组合。
- `handler` 负责 HTTP 接入、参数校验、认证上下文、状态码和 DTO。
- `service` 承载业务规则、调度、计费、支付和 provider 兼容逻辑。
- `repository` 负责 Ent、SQL、缓存、上游 HTTP client 和数据聚合。
- 外部 provider 或第三方系统逻辑尽量集中在 service/repository/integration 边界，不散落到 handler。

## 常见修改链路

新增或调整用户接口：

1. `backend/internal/server/routes/user.go`
2. `backend/internal/handler/*`
3. `backend/internal/handler/dto/*`
4. `backend/internal/service/*`
5. `backend/internal/repository/*`
6. 前端 `frontend/src/api/user.ts` 或对应 API client
7. 前端类型、页面和测试

新增或调整管理端设置：

1. `backend/internal/handler/admin/setting_handler.go`
2. `backend/internal/handler/dto/settings.go`
3. `backend/internal/service/setting_service.go`
4. `backend/internal/service/settings_view.go`
5. 前端 `frontend/src/api/admin/settings.ts`
6. `frontend/src/views/admin/SettingsView.vue`
7. 对应 service、handler、前端测试

账号调度/共享池相关：

- 用户路由集中在 `/user/accounts`。
- handler：`backend/internal/handler/user_account_handler.go`
- service：`backend/internal/service/user_account_service.go`、`account*` 相关文件。
- repository：`backend/internal/repository/account_repo.go` 及 usage/ledger 相关测试。
- 前端页面通常在 `frontend/src/views/user/MyAccountsView.vue`、dashboard、channel status 或 API client。

OpenAI / Codex / provider 兼容：

- Gateway handler：`gateway_handler.go`、`openai_gateway_handler.go`、`openai_chat_completions.go`、`openai_images.go`。
- 账号与模型映射：`account.go`、`account_service.go`、`account_test_service_*`、provider-specific service。
- 测试通常覆盖 endpoint normalization、stream failover、quota、passthrough、image controls。

图片生成：

- 用户路由在 `/user/image-creator`。
- handler：`image_creator_handler.go`
- service：`image_creator_service.go`
- repository：`image_creator_repo.go`
- 前端：`frontend/src/views/user/ImageCreatorView.vue`、`frontend/src/api/imageCreator.ts`
- 聊天生图工作台复用同一后端任务链路；当前用户侧没有图片任务取消/删除接口，删除 `/chat-images` 本地会话不会取消后端 `pending` / `running` 任务，详见 `knowledge/chat-image-studio.md`。

## EasyPay 回调安全边界

- `EasyPay.VerifyNotification` 只接受真实异步通知字段；`notify_url`、`return_url`、`cid`、`device`、`clientip` 等下单专用或未知字段必须在验签前拒绝，不能纳入兼容性放宽。
- 客户端提交的支付返回地址只保留合法的 HTTP/HTTPS 地址、主机、路径等规范化部分，必须移除 fragment 和 query；签名参数由服务端重新生成，禁止把用户 query 带入 `return_url`。
- 该约束防止利用 EasyPay 值拼接签名，把已签名的下单 URL 重放为伪造支付成功回调。异常上游通知被严格拒绝后，真实已支付订单仍通过 `QueryOrder` 对账恢复，不应通过放宽通知字段处理。
- 修改这条链路时至少回归 `backend/internal/payment/provider/easypay_notify_security_test.go` 与 `payment_resume_service_test.go`，并明确区分静态/单测证据和真实支付渠道回调验证。

## 测试策略

- 单个 service/handler 改动优先跑关联测试文件。
- 改共享接口或 DTO 时补 API contract 或前后端测试。
- 改 interface 时搜索所有 stub/mock，补全新方法。
- 改 migration 或 Ent schema 时跑生成和相关 repository 测试。
- 改 provider 调度时至少覆盖成功、不可调度、quota/limit、错误透传和 failover。

## 风险点

- Go interface 新增方法会影响大量测试 stub。
- 模型映射和账号批量更新容易跨 provider 误伤，特别是 OpenAI/Codex 与 Gemini/Antigravity 混选。
- 计费、余额、共享池、排行榜奖励属于资金或额度相关逻辑，改动前后都要补测试证据。
- 中间件和 backend mode guard 影响面大，不能只看单个 handler。

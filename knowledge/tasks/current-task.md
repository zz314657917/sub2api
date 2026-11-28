# 当前任务快照

## 2026-11-20 入门教程与 Seedream 示例

提交 `c34e9a6` 按当前配置流程更新了已发布的入门教程和内置备用内容，修正了教程库中供用户复制的 Seedream Bash 示例，并保留 CMS 自定义文案。

## 2026-11-17 上游八项适配（独立自检修复后已提交推送）

- 用户授权“起个智能体自检一下 没问题 提交推送”。独立智能体首次发现B1保留行后
  额度请求乱序竞态；已补active/passive共享请求归属，保护数据/缓存/error/finally及卸载。
  新测试旧版本9失败、修复后32/32通过；同一智能体独立32测试和21组探针复核PASS。
- 从干净HEAD `a1a1982de` 仅提取本批17源码/测试，加发布报告共18路径，提交为
  `d64f0d7c41c297745c79944873d888c400d4f498`，已正常推送 `origin/main` 并回读完整SHA一致。
  主目录其他dirty及同文件其他任务改动保留；提交未整文件收录那些改动，暂存区为空。
- 实际提交候选：apicompat299、新增Go default/unit各41、相关192、Vue50，
  双构建/typecheck/限定ESLint通过；Go数量包含父/子测试事件，重复模式不累计。
  无真实provider/DB/Redis/浏览器验收，未部署或更新容器。
- 报告 `docs/workflow/qa-reports/upstream-eight-publication-20261117.md`；证据
  `E:/codex-runtime/sub2api/upstream-eight-20261116/publication-20261117/receipt.json`。
  下节“未提交部署”是此前本地集成阶段记录。

## 2026-11-16 上游八项适配（本地合入完成，未提交部署）

- 用户“合”承接审计，完成A1原生WS后续轮次不重放首帧、A2 Codex元数据不提交输出、
  A3 Responses前导提示seed、A4 namespace/加密参数保留、A5 Desktop页面快照与混合bootstrap、
  A6 Responses非法UTF-8前置400、B1账号/额度刷新保留、B2 Key列表/用量独立加载与过期请求保护。
- 在原dirty快照隔离实施，精确17路径合回；保护5008原路径、HEAD和逻辑暂存区。
  未引入迁移、计费、新模型或依赖变更；未暂存、提交、推送、容器更新或部署。
- 候选Go新增handler/service default/unit各41、完整apicompat315、相关194、
  Vue41及双构建/typecheck/限定lint通过；主目录fresh focused Go、Vue41、
  Go build/typecheck通过。Go数量包含父/子测试事件，重复模式不累计。
- 开发worker受宿主读取策略阻止，主控接管实现和运行；独立gpt-6.1-sol仅审冻结材料PASS，
  不声称独立执行。原生WS真实loopback两轮生产入口覆盖；无真实provider/DB/Redis/浏览器验收。
- 源manifest `41f460c1695c`；
  报告 `docs/workflow/qa-reports/upstream-eight-20261116.md`，
  证据 `E:/codex-runtime/sub2api/upstream-eight-20261116`。


## 2026-11-04 视频模型广场官方美元价乘7（已本地提交）

- 按 APIMart 官方列的美元 `original_price` 更新视频报价，展示倍率统一为7；
  七分组、十三变体、57规格。原v15线上快照启用39规格保持，Mini/2.5
  沿用原ID；Veo fast修为每次，其余每秒。非视频报价及实际扣费逻辑未改。
- 业务只改 `backend/internal/service/model_market_catalog.go` 与对应测试；
  目录版本16覆盖v11-v15，保留既有启停、说明、排序、绑定和自定义规格。
  未扩展 `/v1/models` 模型清单或新增支持能力。
- 官方公开接口fresh HTTP200；Go1.26.10下17仓库测试/12子测试及一个隔离
  SettingService快照探针通过；默认和迁移目录各57/57报价经真实Vue展示函数
  核对通过；前端公开页16测试、gofmt/定向diff通过。其他18原dirty字节、
  HEAD在收尾文档前核对一致，保留其后并行任务快照更新。
- 报告 `docs/workflow/qa-reports/video-market-official-x7-20261104.md`；
  证据 `output/playwright/video-price-20261103-7f41/price-verification.json`。
  用户“整理下 提交”后，仅两份报价源码/测试和验收报告共3文件提交为
  `66bcaa40160ff65bab994c86caa36cf7cd8cb897`。基于`516012c9`的4928文件
  独立快照使用基线依赖，fresh Go17/子测试12/探针1、Vue16、默认和迁移
  各57/57报价核对通过；测试前后快照字节一致，随后仅补充报告。
  提交证据为`E:/codex-runtime/sub2api/video-market-official-x7-20261104/publication-20261104/`。
  未推送、容器更新、部署或线上写配置；网站尚未生效。后续部署须另授权。

## 2026-11-04 上游五项适配（已提交推送）

- 用户追加“整理下 提交 推送”后，仅18源码/测试及本批验收报告共19路径
  提交为`516012c948539369d0f25a76c634c78f2f62a8dc`，已正常推送
  `origin/main`且完整SHA回读一致；同时推送main既有用量展示提交`77b338b7`。
  精确提交tree`06dcf6c1da4c52863ca14ca928ff558f617e5aa6`的4927文件
  快照使用HEAD原依赖，通过新增Go默认/unit各55、middleware303、
  前端154、typecheck/lint及前后端构建；源码首尾逐hash一致。
  12395路径在提交推送前后保持，暂存区为空；上一批三项、Pelican、模型广场
  和共享文档未纳入提交。发布证据为任务目录`publication-20261104/`，
  未更新容器或部署。下文“不提交推送”是此前本地适配阶段的范围记录。
- 用户“继续合入”承接审计五项：PR8471 认证取消/非法UTF8、
  PR8477 Anthropic透传thinking过滤、PR8432图片账号测试格式、
  PR7761调度能力投影、PR8436 CSV千条分页/429有界重试。
  本批不提交、推送、部署；其他候选与Gemini专项继续暂缓。
- Task ID沿用开始日 `upstream-five-fixes-20261103`；主树HEAD
  `77b338b71929966688ddc5528783a902572346b3`，12388原路径冻结
  `before.json` SHA `a8d2bcc9`，原dirty后三项、Pelican和逻辑index保留。
  候选 `E:/codex-worktrees/sub2api/upstream-five-fixes-20261103`，
  证据 `E:/codex-runtime/sub2api/upstream-five-fixes-20261103`。
- 完整合同SHA `3ecd5d04` 独立PASS；前后端Developer已完成关闭。
  Source18冻结`2f7aa4b5`、原candidate12394输入`26b1690d`；独立QA
  seal`8b0f8ba9`绑定390证据，主控逐hash复核PASS。新增Go55事件/tag、
  middleware303、前端117+独立40和后端独立33、构建/typecheck/lint通过；
  11个既有routing失败保留，panic导致未run部分已独立补跑确保无missing。
- 并行catalog两轮变化原FAIL保留；R2独立42控制PASS只认可
  `model_market_catalog.go`=`0eafb45b`、其test=`95334346`，不入本批
  交付。原QA先封印后仅两输入copy候选，组合12394清单`b5d6d3bf`；
  组合后端实测和首尾输入身份核对已完成。
- 组合独立QA实际运行已完成，新55/tag、middleware303、受影响526/526、
  build通过且11原失败相同；主控补跑默认ModelMarket17顶层29事件，
  首尾12394身份一致。原QA断流未另写组合seal，主控最终裁决基于独立
  原始日志和补充验证，不虚构追加独立审签；额外未返回角色已关闭。
- 精确18已合回，integration-before/after保护PASS。fresh主目录新增Go
  default/unit各55事件、middleware303、ModelMarket29、前端117均通过；
  后端build、前端typecheck/lint/build、gofmt和定向diff检查通过。
  完整性证据为外部`final-protection.json`和`controller-final.json`，
  绑定交付18、组合输入、正式QA seal与fresh结果，保留HEAD/逻辑index。
- 本地适配验收完成；报告
  `docs/workflow/qa-reports/upstream-five-fixes-20261103.md`。
  11项既有routing失败保留，未做真实provider/DB/Redis/浏览器验收；
  所有本任务角色已关闭，未提交、推送、更新容器或部署。

## 2026-11-03 上游后三项适配（本地完成）

- 用户“暂时没gemini 处理后三项吧”对应审计第5-7项：Vertex模型查询、
  渠道图片价留空继承目录、x/net v0.62.0；其他Gemini项不迁入。
- 基准 `da49bba7c548331267e63fdd0f2d45d48ad649c4`，上游 `4a4a83ee5`；
  前批六项、Group Fast、Pelican布局已经在origin/main，旧未推送说明为历史。
- 合同 `docs/workflow/tasks/upstream-last-three-20261103.md` 最终
  `d6cbc625` 独立PASS。隔离候选 `E:/codex-worktrees/sub2api/upstream-last-three-20261103`；
  证据和原字节基线 `E:/codex-runtime/sub2api/upstream-last-three-20261103`。
  两个Developer和独立QA均已完成并关闭。最终source14清单 `083e1878`、
  backend2761输入清单 `ee028398`，独立QA seal `f3755994` 绑定261证据。
- 精确14已合入主目录，其他12374现有路径、并行前端提交 `77b338b7`、
  两个Pelican未提交改动、HEAD和逻辑index均保留。fresh主目录default
  service263/handler61、unit service443加原routing失败/handler75，
  long-context原pricing-not-found失败一致；build、module list/verify、
  gofmt、scoped diff通过，所有2761后端输入与QA冻结原字节相同。
- 独立QA affected5189通过加2原失败，无missing/skip；原routing、
  longcontext、absent-group及两侧均复现的streaming不稳定断言完整保留。
  nil旧断言仅两处按批准兼容变更调整，有原断言overlay红基线。
  报告 `docs/workflow/qa-reports/upstream-last-three-20261103.md`；
  最终主控 `controller-final.json` PASS。本次图片留空开始继承目录，
  显式输入/输出0均保留免费；未改历史账单或访问生产配置。
- 本批仅本地适配和验证；未提交、推送、部署、真实provider/DB访问或历史账单重算。

## 2026-11-03 上游六项缺口适配（已本地提交）

- 用户后续要求“起个智能体检查一遍没问题提交”：独立复查发现的外层退款事务和未保存 Key 状态两处回归已修复并再次独立 PASS。限定24路径提交为 `582ad5ab092441068c61c4f96eec148d8d022106`（tree `1f820de126db7793d70c2df2fcd8f508a80a5eff`）；精确 Git tree 的4902文件测试前后逐blob核对，相关回归 default620/unit671、新66/87、mounted19、backend build/typecheck/lint/gofmt通过。并行 group-fast 37路径与其他 dirty 原字节保留，同名网关只暂存本批冻结blob；暂存区为空，未推送或部署。原四项基线失败和live未验边界保留。证据 `E:/codex-runtime/sub2api/upstream-gap-fixes-20261103/precommit-controller/commit-result.json`；下文未提交说明为先前阶段快照。

- 用户授权“继续合入”：本批六项为删除上游账号结算、非流式图片张数、管理员订阅并发调整、未来重置前配额暂停、账号成本长上下文开关、Key 额度重置状态同步。图片价格留空语义另列兼容批次，本批不改；未授权本批提交、推送或部署。
- 合同 `docs/workflow/tasks/upstream-gap-fixes-20261103.md` 最终 SHA `b731e0c4` 已独立 PASS；矩阵同名模型通过原生独立角色调用，原 CLI 网关分组停用记录保留。候选 `E:/codex-worktrees/sub2api/upstream-gap-fixes-20261103`，独立 QA 红基线为同名 `-qa-baseline`；主树 4885 原文件/HEAD/index 已冻结，保留 Pelican 两文件和原文档 dirty。
- 最终 R2 freeze `d5c30bd3` 绑定十一源、十个实际变化路径，已精确合回主目录。R1 扩展回归发现的17个旧语义冲突，经独立增补合同 `a51b65f6` 只对齐两个旧测试；原248声明及客户扣费/自愈保护保留，原生产 overlay 双标签精确复现17 FAIL，候选290/290。
- 独立 QA 恢复角色未参与代码或测试编写，实际 service73/65、repository12、mounted7、完整相关unit671/default620通过；Controller复核128证据哈希、十一源及六探针。fresh主目录相关unit671/default620、新Go重复三次231、backend/frontend build、typecheck、lint及格式检查通过。原三项Go失败（长上下文图片输入、Quota header、Quota nil-service panic）及Vue create-query旧失败保留；完整三份Vue为37 PASS/1既有FAIL，未宣称广域全绿。
- 原4885 tracked文件保护通过，无关Pelican/文档字节和HEAD保留；复制动作时index字节不变，fresh Git检查后原始index哈希变化如实保留FAIL，只读核对4885条path/mode/blob与原HEAD完全一致、暂存仍为空，未恢复覆盖index。最终报告 `docs/workflow/qa-reports/upstream-gap-fixes-20261103.md`。所有角色已关闭，无本任务服务/浏览器保留；未提交推送部署，也未做live DB/provider/browser验收。证据 `E:/codex-runtime/sub2api/upstream-gap-fixes-20261103/`，审计原件为相邻 `upstream-gap-audit-20261103/`。

## 2026-11-02 自检阻断修复与提交推送（已完成）

- 用户“修”承接此前“没问题就提交推送”：前端 frozen lock/生产高危依赖修复已提交 e2f3d140edc3d135576665c5e0f85938c5323b0c，连同前九个精确提交正常推送 origin/main，完整 SHA 回读一致。vue-i18n/compiler11.4.14、URI0.5.1、redirect1.16.2；三处前端 CI Node24。现有升级、SheetJS integrity、其他 dirty 和旧预览删除状态保留。
- 独立合同/QA/新鲜绕过审查完成；frozen install、UI139/critical129/locale20/独立2、typecheck/full lint/实际build PASS。high0/critical0，仍 moderate12/low2。4883 被测源码与提交 tree4d71401e 原字节一致，35证据复核；后端2743源与此前1718/1726/323等通过候选相同，复用证据。真实 index 为空，其他八个 dirty 历史文档未提交。
- 另记录既有审计服务 error-only JSON 时 checker 误放行，未纳入依赖修复；不可宣称整体审计控制完全关闭。详情 docs/workflow/qa-reports/frontend-dependency-repair-20261102.md；普通证据 E:/codex-runtime/sub2api/frontend-dependency-repair-20261102。未更新容器或部署，未做真实 provider/DB/browser 验收；QA临时服务/拥有进程归零。下文未推送/阻断说明为历史状态。

## 2026-10-31 教程小白流程重写（本地完成）

- 已提交推送：用户授权“整理下提交 推送”后，仅页面、对应测试和助手截图三文件提交为 `c8637c95ba16111b65d87c84d29b8be135b5cacb`，推送 `origin/main` 并回读 SHA 一致。精确提交 tree `f757b13aa332398feeadb7005026dfbe741a5c9a` 独立快照使用已提交 manifest/lock 与本机已装依赖，通过42测试、ESLint、vue-tsc/生产构建；12337其他原文件字节在提交推送前后保持、暂存区为空。证据 `E:/codex-runtime/sub2api/tutorial-beginner-20261031/publication/`；本地报告和共享交接文件未纳入提交，未更新容器或部署。下文未提交说明为此前快照。
- 用户补充官方下载优先：四步现为“官方 ChatGPT 下载安装 → 复制密钥 → 下载配置助手并粘贴保存 → 发送消息”。第一步链接 https://chatgpt.com/download/，助手下载移到第三步；42 项测试/定向 ESLint/生产构建及更新后的 42 项浏览器检查通过。官方站点程序访问返回 403，未验证外站实际下载或安装。补充 session tutorial-official-download-20261031 已 close。
- 教程首屏默认 Windows 助手四步图文：下载助手、复制密钥、粘贴保存、发送第一条消息。实际助手截图裁去本机路径，支持放大/Escape/键盘操作；手动配置与 Claude 原流程保留，CMS Codex/快速开始文章顶部加新手入口。
- 仅修改 TutorialView.vue、对应 TutorialView.spec.ts，新增 public/tutorial/config-helper/windows-setup.png；未改 CMS 数据库或配置助手 EXE。
- 42 项 Vue/公开页面测试、定向 ESLint、vue-tsc/生产构建、1440/390/320px 共 37 项浏览器检查通过；已记录的其他 30 个 dirty 文件字节及 HEAD 保持。浏览器使用只读 fixture，不代表真实密钥、付费 API 或客户机器安装验收。
- 本任务独立浏览器 session/profile 已 close，浏览器/daemon/临时 62080 服务残留 0；截图 frontend/output/playwright/tutorial-beginner-20261031-{desktop,mobile,small-mobile}.png，证据 E:/codex-runtime/sub2api/tutorial-beginner-20261031/，报告 docs/workflow/qa-reports/tutorial-beginner-20261031.md。
- 未提交、推送、更新容器或部署。

## 2026-10-30 近期修改与提交自检（已提交推送）

- 最新发布：用户授权“推送”后，仅六个自检修复/测试文件与本任务验收报告提交为 `a2635da1f33924cfd07cb8879975c159d9ad2b11`，并推送至 `origin/main`；远端 SHA 已回读一致。实际提交 tree `bd4b2e47a42953f390a50b449ae59a40a39cd423` 使用已提交原始依赖独立验证：default1977/unit1982、六新增声明每tag各3次786 PASS、backend build通过；260/263个适用声明无missing/duplicate/skip。此前OAuth/依赖等未提交改动未混入，12335原路径字节在提交前后保持；暂存区为空，未部署。发布证据 `E:/codex-runtime/sub2api/recent-selfcheck-20261030/fix/publish-20261030/`。下文未提交说明为发布前历史快照。

- 用户要求独立智能体审查近期修改/提交并查漏补缺；审查输入为10/27至10/30的15次提交及冻结未提交改动，重点网关计费、收尾、重试、调度和近期前端逻辑。
- 两项P2已本地修复：Anthropic兼容流已提交后in-band error保留usage并禁止重放；OpenAI普通/透传bare error及时终结、保留重试分类，DONE不误成功。独立QA拦下的malformed overload误重试也已补两处JSON object校验，原负面断言保持。
- 最终freeze `168e10a8439ad87544a3a126ab748f45c81955c8d30c7b5b11adf21900663779`；独立QA及主目录fresh定向default2184/unit2189、build/gofmt通过，276/279适用声明无missing/skip；独立155叶子控制每tag重复3次通过。前端17文件201测试/typecheck/build、纯HEAD build/typecheck通过。六源精确合回，原4873冻结输入除本任务源和本段/status插入外、HEAD/index保持。
- `TestParseSSEUsage_SelectiveParsing`仍为已确认既有FAIL（原测试3259行expected9/actual1，before/candidate双tag一致，源自9/12提交）；未改断言或把扩展组称为全绿。未做真实provider/DB/容器验收，未提交推送部署；本任务worker已关闭。
- 报告：`docs/workflow/qa-reports/recent-selfcheck-20261030.md`；证据：`E:/codex-runtime/sub2api/recent-selfcheck-20261030/`。原Reviewer/Developer/QA失败保留，后续旧解析测试修复应独立处理。

## 2026-10-30 鹈鹕测试右侧横排布局预览（演示完成）

- 用户要求参考横排画廊并澄清须嵌在原鹈鹕测试右侧。预览位于 `outputs/pelican-row-preview-20261030/`，地址 `http://127.0.0.1:62080/pelican-tests`，当前 Node/Vite 服务 PID 67184 保留供查看；启动方式见该目录 `README.md`。
- 复用原 `PelicanTestsView`、`AppLayout`、侧栏、顶栏、管理入口与底部分页，仅在独立 Vite 服务内存中替换右侧画廊与计划留存输入的演示默认值/范围。当前三组六模型共30条演示记录，API 全部本地拦截，写操作拒绝；正式页面源码、API、真实数据和容器未修改，未提交推送。
- 真实浏览器桌面1440px/手机390px明暗、独立横滚、单组模型筛选、搜索空态、作品放大/Escape、原设置入口通过；无页面错误或真实后端请求。证据 `integrated-verification.json`，截图 `integrated-desktop.png`、`integrated-mobile.png` 及深色版本。验收 session `pelican-integrated-20261030`、profile `E:/codex-playwright-profiles/pelican-integrated-20261030`，daemon34596/Chrome39408已关闭，任务浏览器进程归零；预览HTTP200。
- 后续用户要求每模型默认5张、最多20张及压缩卡片。预览已将状态移到模型名最右侧，删除独立状态/计划行，卡片248.58→214.98px。新增留存数量限制及演示计划编辑器默认5/最大20，真实键盘输入20有效/21无效；过滤、放大、桌面/手机明暗通过。最新证据 `compact-verification.json`、`compact-desktop.png`/`compact-mobile.png`，原证据保留；session/profile `pelican-compact-20261030` 已close且任务浏览器进程0，预览HTTP200。真实后端留存策略未改。

## 2026-10-30 醍醐广场图片弹窗上下留白（已本地提交，未推送）

- 用户截图中的放大弹窗使用固定 iframe 高度，单幅横向 SVG 被居中形成上下留白。仅改 `PelicanSandboxFrame.vue`、`sanitizePelicanHtml.ts` 和两个对应测试；独立 SVG 按 viewBox 比例调整 iframe，空包装层移除固定高度，完整 HTML 保留原可滚动布局，交互沙箱继续禁用脚本。
- 相关 Vitest 46/46、typecheck、定向 ESLint、四文件 diff-check 和前端生产构建通过；构建输出到 `E:/codex-runtime/sub2api/pelican-dialog-20261030/dist`，未覆盖后端静态产物。全树 diff-check 仍有既有快照的两处 Markdown 尾空白，本轮未修改。
- 用实际组件加演示 SVG 在独立 Edge profile 验收：桌面画布 560×367.5，手机 340×223.125，图像上边缘 0、下边缘贴合，无横纵溢出；重新播放、竖图约 193.33×580、完整 HTML 648px 可滚动视口通过。并非原截图作品或线上部署验收。
- 证据 `frontend/output/playwright/pelican-dialog-20261030/`（截图、browser-verification.txt、browser-processes.json、cleanup.json）。62080 被既有任务预览占用，临时组件验收使用 62081；专用 session `pelican-dialog-20261030`、profile `E:/codex-runtime/sub2api/pelican-dialog-20261030/playwright_chromiumdev_profile`。已执行 CLI close 并关闭任务专用临时服务，归属浏览器/profile/daemon/服务进程残留为 0。用户授权“提交”后仅四个源码/测试文件提交为 `424b96a6e9602d2922a1b8f524644ca2a427fa5b`，暂存区为空，其他 26 个 tracked dirty 字节核对未变；未推送或部署，共享任务快照继续保留本地。

## 2026-10-30 模型不可用切号与冷却（已适配本地，验收完成）

- 2026-10-30 用户追加“整理下提交”后，已本地提交 `8f202b73282465a9b4e9d5bcfeb1c267362e72c4`（父 `424b96a6`）：仅八源码＋六专属文档，共14文件。使用已提交原始依赖构建的精确提交快照 service108/117、cross225及backend build通过；提交tree与校验暂存tree一致，12295原路径字节保留、暂存区为空。并行共享流程/预览变化单独观察保留，未纳入提交；未推送、更新容器或部署。证据 `E:/codex-runtime/sub2api/model-unavailable-failover-20261030/publication-20261030/commit-result.json`，提交验收 `docs/workflow/qa-reports/model-unavailable-failover-20261030-commit.md`。下行未提交说明为先前阶段历史。
- 用户授权“适配进本地”：OpenAI HTTP 模型不可用400/404切号，账号+实际模型冷却30分钟，包含截图 Luna unsupported-by。原合同独立PASS，R1/R2原FAIL、冻结与诊断证据保留；不提交、推送、部署。
- 候选 `E:/codex-worktrees/sub2api/model-unavailable-failover-20261030`、不可变 `-baseline`；证据 `E:/codex-runtime/sub2api/model-unavailable-failover-20261030`。R2 freeze33f54374绑定七文件，classifier四缺陷已关，service102/111、handler各145通过+原WS失败、build/format通过；whole-candidate4809只七delta。独立QA发现合法topK1下冷却A占满候选截断，下一请求503；主控拒绝改测试topK2当最终通过，要求真实修复。
- scheduler补充合同 `docs/workflow/tasks/model-unavailable-failover-20261030-scheduler-addendum.md` 独立PASS dc13191e/protect-r3 9c4bdbe1；仅新增scheduler.go第八路径，原四R2生产字节必须不变，三个新增测试可增回归。原Developer `01a18af8-5f8a-7a71-9af1-cea16bd6a663`实施R3；原QA `01a18af8-b6d2-7520-aee2-7e2e363d2546`准备topK1真实下一请求/default7+8账号探针，未冻八文件前不得最终验收；原Reviewer `01a18aee-2aa2-76f2-a9e6-20155e178188`复用。
- 主树保护如实FAIL：并行HEAD132e980b（唯一parent原8f0，只提交UsageView/test）及DashboardView/test dirty，共四前端变化，backend/原前置不变。`reconciliation/observed.json` SHA7ff1995e精确绑定4文件/HEAD/index；protect-r4 SHA23e879d9待独立Reviewer审，原protect/snapshot/FAIL不改。通过保护、freeze8、独立QA封印、主控核对四R2生产/完整delta后才精确合入，再跑main-final-r3；任何新漂移继续失败，不覆盖并行成果。
- 最新保护结论优先：并行Dashboard既有字节进入新提交f88b54e0（唯一parent132e980b），R1身份过期FAIL已保留；observed-r2 04962d29/protect-r5 bba82a09独立PASS且主控fresh12250保护PASS，4前端字节与旧观察相同。Reviewer已关闭，可必要时恢复。Developer R3原topK1/default7三case先RED，v3全handler双tag各30绿，service108/117绿，合同余项收尾；未freeze8、未独立最终QA或主树合入。
- 当前最终验收优先：freeze8 SHA02848061，原四R2生产不变，whole-candidate4809 exact8 PASS。独立QA seal f2ed28d1/report2203c671 PASS，主控核184证据/两树各2731后端字节及source8全部通过；handler30/tag、service108/117、cross225/build/format，原1WS断言保持。Developer/QA关闭。合入前protect-r5如实FAIL于新增Pelican4前端变化，尚未复制主树业务。原Reviewer恢复审observed-r3 3e4f4eae/protect-r6 622863af，精确8前端hash+仅同字节有限commit保护，其他改动仍拒绝；review-r3 PASS后才能integrate，再运行main-final-r3和final保护。已备verify-qa-r3-seal审计PASS不可覆盖；所有旧FAIL/脚本/观察保留。
- 最新集成结论：R6/R7 FAIL及原件保留，R8 2d4e84cf/observed-r3 3e4f4eae独立PASS，逐提交/逐路径/逐blob检查、拒绝merge/中间未观察内容/非空staged。R8九例合成Git验证PASS；扩11例元数据/删除控制运行中。main-r3-integration-r2已精确合回8文件，12250保护PASS并保留并行Pelican同观察字节提交424b96a6；不写HEAD/index。main-final-r3.mjs main-r3（session95241）主树fresh service108/117已过，handler/cross/build/format继续；结束后必须protect-r8 final、更新本任务报告/status/main-log，保留所有并行文档。所有本任务worker已关闭；未提交推送部署。
- 最终完成结论优先于上行过程：2026-10-30 13:45 CST `controller-final-result.json` PASS；八文件已合入主目录，模型不可用400/404切号，正常持久策略下账号+模型冷却30分钟，并在top-K截断前过滤冷却账号。fresh main service108/117、cross225、截图404三owner探针、backend build/gofmt/定向diff-check通过；handler双tag各145通过，仅保留基线同一WS失败（同断言、StatusPolicyViolation和API key group is unavailable），无新增失败/缺失/skip。最终12250原路径保护与11项真实identity-block控制PASS，source8/QA seal未变，八前端观察字节、并行HEAD/index及空暂存区均保留。验收报告 `docs/workflow/qa-reports/model-unavailable-failover-20261030.md`；全部任务worker/工具进程结束，未提交、推送、更新容器或部署，未验证真实provider/应用DB。旧FAIL与过程证据保留。

## 2026-10-30 上游优先修复第一批（本地合入与验收完成）

- 最终结论：2026-10-30 18:35 CST epoch5/final.json PASS；四项修复exact10已合回主目录，主目录fresh365/399、新15声明各tag3次618、Vue8/typecheck/build、cross1332/tag、protocol372/402/backend build及补充并行业务188/tag通过；package身份/gofmt/纯delta/全部非目标原字节/HEAD e6318739/index/260静态产物保护PASS。独立QA seal93190a35及1740证据已现场核验，探针110/tag、mounted3、前端137、控制台53、模型87/tag、评分消费101/tag通过；所有worker关闭。原失败和诊断保留，无旧断言改写或新豁免。本批无剩余实施工作，未提交、推送、更新容器或部署，未验真实provider/DB/browser/race。报告docs/workflow/qa-reports/upstream-priority-fixes-20261030.md；下方均为过程历史，最终状态以本条为准。
- 当前结论优先：epoch5独立QA封印93190a357224340f6638d57b4b900fd8d20937e8f1529fa56c9e084c564fc7ea、主控1740证据/10源及双方现场validate PASS，所有本任务worker已关闭。epoch5.py integrate已持Windows写锁精确合回10文件，main前后保护PASS，非目标/HEAD e6318739/index均不变。主目录fresh五组main-final正在执行，尚未最终完成；没有提交、推送、部署。证据epoch5/integration.json及controller-qa-receipt.json。
- 用户在最新核对后要求“继续”：OAuth非流式Responses三项、Codex模型缓存singleflight二次检查、渠道搜索配置维度保留、已有管理员禁用/删除校验400。固定主树8f0d51ba8/upstreamd851a3847；不含Gemini/MCP/依赖、提交推送或部署。
- 合同 `docs/workflow/tasks/upstream-priority-fixes-20261030.md`；候选 `E:/codex-worktrees/sub2api/upstream-priority-fixes-20261030`、不可变 `-baseline`；证据 `E:/codex-runtime/sub2api/upstream-priority-fixes-20261030`。12250主树文件/HEAD/index与13 tracked dirty前置已冻结，独立gpt-6.1-sol合同Reviewer和基线检查进行中，尚未产品修改。
- 并行model-unavailable-failover任务正在共用流程文档/未来OpenAI owner。本任务只维护status的Concurrent task条目，不覆盖其他任务frontmatter或产品字节；合入前若产品漂移必须独立核对纯增量，禁止整文件覆盖。本地WebSearch仅Anthropic，不搬六平台开关；管理员不新增最后管理员角色策略。
- R2合同独立FAIL为工具固定集合/源码证据绑定/并行覆盖窗口，原件保存在contract-r2-input。已整改并真实验证Windows文件句柄拒绝其他writer/rename；迟到R1报告亦已保留，补齐遗漏SSE/compact/首响应/dto检查，明确原缺terminal raw-SSE与API-key fallback兼容，不迁移旧断言。13前置双root与完整baseline不可变现场PASS；原cross两tag各1300PASS，扩大baseline-expanded及-cross运行中；同Reviewer R3复审中，未开始业务实施。
- 当前结论优先于上行过程：R3只余封印自引用FAIL，R4最小整改独立PASS，五输入实SHA核对并归档approved-input；合同仅两批准元数据改变。扩大baseline159/193/build与cross-r2两tag1332均PASS。OAuth Developer01a18b11-a5bc-7f33-a962-7b07ae57bff7、config Developer01a18b11-d1e2-7be3-bed8-7affb6d93120在candidate分写2/8文件；独立QA01a18b11-f9f8-76b3-be04-a69ab42ef46a只读baseline准备外置qa-prep探针，冻结后才验QA副本。orchestration.json记录身份，Reviewer已关闭；main-build-dispatch-scope PASS，主树无业务合入。
- 两Developer已交付停止并关闭；exact10 freeze SHA31b498c3d5efeb693e1052d8f4a56b5a0de96c1debb7d99d8462559a414b03ec，-qa已建并逐项校验，主控纯delta/gofmt/diff PASS。新增Go15声明：OAuth双tag各522含子项PASS、config双tag各96；真实Vue8例/typecheck PASS。原red/fixture失败/误选proxy旧panic与baseline复现均保留。R5前端构建仅追加外部outDir独立PASS，toolsabf47e87，防覆盖主树260既有静态产物。candidate全组session91091；独立QA已获冻结通知开始固定副本行为验收。尚无最终seal或主树业务合回。
- candidate完整固定365/399、新15声明双tag各618含子项(各声明3次)、Vue8/typecheck/build、cross两tag1332、protocol372/402及backend build全部PASS；verify和额外package identity审计PASS。原main保护FAIL于并行Usage提交132e980b4、Dashboard提交f88b54e0（精确父链8f→132→f88、四前端）及12个新pelican-row-preview资产，目标10/原前置未变。原FAIL、capture/prepare的并行HEAD、CRLF/blob及clean-file换行差异原件保留。
- 外部reconcile.py capture/prepare现成功；reconciliation/observed.json/anchors/combination与完整-combined-qa-before保存精确新组合，所有tracked backend/frontend逐项复制当前观察原字节+freeze10（无无关untracked），独立缓存。当前HEADf88b54e0、全主树观察含新12预览资产；不能泛化豁免或覆盖未知变化。原Reviewer01a18afe-ded6-7073-a613-25d4341fab7d已恢复，正审reconcile/addendum六输入，输出reconciliation/review.md/json；未PASS不主树复制。原QA01a18b11-f9f8-76b3-be04-a69ab42ef46a已收到combined-qa新root通知，要求fresh probes+固定qa系列/verify及原seal路径，旧-qa结果只历史。尚无final seal/主树合入。
- 保护R1与R2均独立PASS；R2仅MAIN视图排除原12250文件之外且无产品引用的独立pelican-row-preview生成目录，并规范化原已允许4workflow共享文档；原脚本/审批全不改，原产品/未知文件/HEAD/index继续严格。现场R2再次正确FAIL于四Pelican源码/二测试中的精确四路径变化（Sandbox、sanitize及各测试），没有泛化豁免。
- 新reconcile_r3.py仅继承原受审R2 adapter，原链锚点逐项重核；新-combined-r3-qa已准备，全tracked backend/frontend当前字节+freeze10+原有不变PelicanArtwork.vue这一必要untracked前置，其他无关untracked未拷贝。R3观察/anchors/combination/new-before在reconciliation/r3，原Reviewer正做有限六输入复审；原QA已收到新root，需fresh探针及canonical/verify封印。原combined-go-r1两failed测试误假设已写502，QA正以baseline overlay控制证明真实FailoverError/未Written/no replay/无turn-state语义，原FAIL保留，尚未产品改动。

- 最新组合epoch4：并行模型不可用八文件已合回、HEAD424b96a6，原保护正确拒绝旧组合。新三树 `E:/codex-worktrees/sub2api/upstream-priority-fixes-20261030-epoch4[-baseline|-qa]` 仅叠加本批纯增量，freeze10 SHA9b94c40fe9b451d177970c63910b9d0439c80d995deec59b8e4d6b367a91f041，其他七个并行后端路径不变。六输入补充独立PASS，主控fresh baseline四组和原QA新root探针已启动；仍未主树业务集成。
- 上轮前端typecheck/build缺少原有untracked type-only依赖pelicanDemo.ts的FAIL保留；现精确补入epoch4三树及3754条前置，新before仍保持未应用任务delta语义，proof在epoch4/type-prerequisite-proof.json。必须fresh类型检查/构建、candidate五组/verify、独立QA探针/五组/封印后才用受审epoch4.py integrate；主树再fresh五组/final。旧工具/冻结/失败不改，不提交推送部署。

- epoch4基线四组fresh全PASS159/193、cross1332/tag、protocol372/402及前后端build/typecheck；candidate365/399、新15声明618含子项/tag各3次、Vue8/typecheck/build PASS，余组继续。主树仅并行模型八源码原字节提交为8f202b73（parent424b），新增六专属文档；原scope正确FAIL，metadata_reconcile.py capture证明产品字节完全未变、提交精确8+6、文档同blob。有限补充独立PASS，主树新观察预检PASS；候选/QA/baseline与原证据绑定不变，后续仅集成/main-final使用此受审adapter。

- QA交接已完成：原独立QA交付epoch4/qa/report.md与seal.json（SHA cf089bf8aaf0f7dda80723c5c5cd265a5b877b674ad94c694e39f97aee44351a），主控现场逐项核957证据/40 verification证据/10冻结源码全部PASS，测试员已关闭。固定五组及Go探针110/tag、mounted3、前端113、模型不可用87/tag通过；此PASS不豁免candidate-cross/default原首响应取消FAIL。未修改旧测试的基线/候选各50次定向诊断均PASS，尚不足以覆盖该canonical失败，主控需继续归因并完成完整候选复验后才可集成。此前seal缺失时过早集成在读文件阶段停止，未写业务；不需要用户另行批准QA交接。最新只读HEAD为7f1202a2551919b5f7e5bca21df8052e9e224fe3，后续集成前须核新并行变化，不能沿用8f202b73观察覆盖。

- 继续收尾：当前HEAD e6318739包含控制台7f1202a2、radar291a9bf7、预览归档db71cbcf及下载工具四个并行提交；新epoch5三树已准备（3772明确前置、freeze10全部SHA与epoch4相同）。prepare逐父链/逐变化blob及十owner原字节核对PASS；最初发现下载工具新提交时在创建副本前正确停止，原件保留。原Reviewer正审epoch5七输入，未PASS不运行新门禁；原独立QA已准备接新root。
- 原独立QA完成取消时序诊断：外置overlay注入80ms transport排队，baseline/candidate原断言均同第35行FAIL且底层联网0；等待handler-start后再取消正控制均PASS。证明旧fixture未同步启动的缺口，不能断言历史那一次唯一原因；未改产品/旧断言，原seal957证据不变。epoch5仍须fresh全canonical PASS，旧FAIL不豁免；新失败停止归因，不循环求绿。诊断 `qa-prep/cancellation-root-cause/report.md`。

- epoch5七输入独立PASS，fresh baseline四组PASS；candidate完整五组/verify/package身份审计/gofmt/纯delta PASS：365/399、新15声明618/tag且每声明各3次、Vue8/typecheck/build、cross1332/tag、protocol372/402、backend build，无fail/skip/missing。原取消测试在新两tag固定cross均PASS，旧epoch4 FAIL/诊断保留不追改。原QA正在新root执行fresh探针/并行组/五组；主控补充并行后端ModelUnavailable/PelicanReference/SpendBreakdown。fixture因Git checkout CRLF导致原QA preflight raw-hash比较FAIL（未测未改源码），已保留并采用冻结raw SHA+Git clean blob OID+LF归一精确内容三重核对，fixture原字节不改。新QA seal完成前不调用集成。

## 2026-10-28 上游三批修复（已分批提交推送，未部署）

- 用户明确授权“分批提交推送”。从本地与 origin/main 一致的 `646d791eb` 起，仅按各批冻结 baseline → candidate 的纯增量依次提交并推送，没有带入原有依赖、CI、frontend 或其他业务 dirty。
- A1–A7：`691a1f8d5256b87364a67929b943378243e37311`，24 源码/测试 + 3 专属文档；B2：`416410eacfc68a434187d03087cc85e85b0f3481`，15 + 3；流式断开计费与收尾：`8f0d51ba8910e80c1ed2a33acf828b895977a9a9`，24 + 4。每批提交树与实际测试快照一致，逐批推送并以 ls-remote 核对完整 SHA。
- 三个独立提交快照均使用 HEAD 中原 go.mod/go.sum，readonly 依赖构建通过。定向 default/unit 分别为 A 304/304、A+B2 934/934、组合 1300/1300，无失败/跳过；32/51/103 个累计新声明逐项执行，无遗漏。最终补充 worker/ping 19/29、协议 293/323、首响应 28/28 通过。不是全宽测试全绿结论；下方历史宽回归原失败和真实 provider/DB/race 未验证边界仍保留。
- 精确暂存、源码格式、提交树校验完成；B2 原报告第 3 行的 Markdown 双空格换行原样保留并单独核验。全部三批发布前后 12,250 个原工作区文件字节未改，暂存区为空。发布证据 `E:/codex-runtime/sub2api/publish-20261028/`，含 plan、stage、declarations、各批 commit.json 和真实测试日志。
- 下方“未提交/推送”是发布前历史快照；当前代码已在 origin/main。混合流程文档仍只在本地维护，其他 dirty/untracked 保留。本轮没有更新容器、部署、迁移或发真实供应商请求。

## 2026-10-28 流式断开计费与收尾（已本地合入，未提交部署）

- 最终结论优先于下方过程快照：本批24冻结文件已精确合回，本地验收PASS。独立QA seal7f67e0dd绑定24源码/198证据；主树fixed比较、新52声明每tag3次、prior934/934、协议293/323、首响应28/28、build/gofmt/diff及最终全树保护均PASS；保留原service-unit4与各tagWS7失败、keepalive原flaky、原探针/合同/保护FAIL及执行会话中断，不宣称全测试全绿。
- 最终独立身份补充与正式 `reconciliation/final-protection.json` PASS：原R2脚本/评审/成功integration/prepost均不变，现场核24源码、四树45前置、198证据、原/观察两套12230主树范围、candidate/QA/baseline及六前端字节。并行HEAD646d791eb/indexe43a7bad保留，本批不暂存/提交/推送/部署。报告 `docs/workflow/qa-reports/stream-disconnect-billing-20261028.md`；外部 `main-final-verification.json` 与 `reconciliation/final-protection.json`。所有worker已停止编辑关闭；真实provider/DB/容器和race instrumentation未验证。

- 用户要求继续合入 Gemini/Anthropic/OpenAI 多条流式链路的断开、异常中断计费与收尾修复。固定主树1536c4849、上游f178e5ae3；保留已验收A1-A7/B2及所有并行dirty，不包含提交、推送或部署。
- 合同 `docs/workflow/tasks/stream-disconnect-billing-20261028.md`；候选 `E:/codex-worktrees/sub2api/stream-disconnect-billing-20261028`，不可变基线后缀 `-baseline`，证据 `E:/codex-runtime/sub2api/stream-disconnect-billing-20261028`。12230原文件/HEAD/index和45后端前置已冻结。
- 独立合同R1因验收命令身份/零超时pump边界FAIL，原件保留；修订后R2 PASS，批准合同087bf6a5，工具81f6bb3c/config98715124/verifierb5fe904d。断开排水固定idle配置正值或180秒，加180秒总上限，退出关闭body，Gemini只计已送达图片。
- 主控基线build通过；service default1547通过+5失败事件、unit1615+9，handler两tag各309+7，零skip。准备派发四个独立写集Developer和独立基线QA，实施后另行冻结组合并验收；尚未主树业务集成。
- 四个独立gpt-6.1-sol Developer已在候选实施（Gemini/Anthropic/OpenAI/handler-worker），另一个独立QA已完成五条基线命令，名称/集合/数量与主控一致。QA原compare因Testify断言尾部的随机应用日志FAIL已归档；controller仅修复断言边界，所有命令/断言反例仍拒绝，原合同Reviewer正在做工具补充审查。真实首响应Committed边界、body只关闭一次、无usage不伪造记录已明确给实现和QA；尚未冻结/最终验收/主树集成。
- 工具补充独立PASS，verifier最终SHA012e8d08；Reviewer已关闭，可按需恢复。活跃worker IDs/恢复顺序已写外部 `orchestration.json`，不得重复启动。main-during-build-scope PASS，12230原文件仅四流程快照变化，HEAD/index不变。OpenAI原OAuth取消/B2定向default已3轮通过，其他写集仍在收尾，不能据此宣称组合或最终QA通过。
- 本轮恢复原worker：Gemini已交付停止编辑；OpenAI R2补无Committed接口但正Size/localStarted的保守门槛；Anthropic R2由主控纯delta确认断开后in-band error丢usage及合法EOF尾frame漏采，回原Developer补red/green；handler/worker正完成最终回归。独立QA已在不可变baseline准备相同边界oracle，冻结后才验候选。`main-before-finalization-scope.json`再次PASS，12230原文件及HEAD/index受保护；尚未全量freeze、独立最终验收或主树业务集成。
- 四组交付停止后freeze23 SHA0477fa96、-qa建立；首次组合canonical比较FAIL，unit新增5失败事件来自原3条protocol-ping测试与新行为矛盾。保留`candidate-comparison.json`、原freeze/qa快照及旧合同工具到`contract-reviews/pre-ping-addendum/`。R3仅增`v0215_protocol_ping_test.go`窄断言迁移，tasktools9ce7044e/config3f1af0fb/targets966533a0且原23target记录不变，原Reviewer复审中；未授权改prod绕过测试。QA暂停等fresh freeze，主树未业务集成。
- 原Reviewer调用403后同模型恢复完成R3独立PASS：合同e1db7243，允许三旧ping测试迁移，生产23不得变。原-qa已全4795文件核对后Git move到`-qa-r2-preserved`；原freeze/命令FAIL保留。52新声明每tag3次和prior934、协议293/323、首响应28/28全部PASS；原Anthro在新增单test路径实施，完成后freeze24/fresh-qa和独立最终QA。尚未主树业务合入。
- R3交付，仅ping test哈希26603d45，其余23文件不变；freeze24 SHAab0580e9，fresh -qa已建，四Developer已停止并关闭。candidate-r3宽unit新失败于未改Antigravity定时test；controller `keepalive-diagnostic-r1`在immutablebaseline同名同断言复现count10=9过1败，candidate10过，两test/owner字节一致。原FAIL保留不豁免，candidate-r4完整组合运行中；独立QA已获准fresh验收并要求自行复现该flaky与补齐外部runtime矩阵。尚无最终seal/主树业务集成。

- candidate-r4组合PASS；独立QA已封存PASS，seal SHA7f67e0dd5082bea5a42c0e89b2b5b836ac915eebe991be33275e5a59a86b2177绑定24源码及198证据，主控逐项核验PASS。外部双tag各188通过、stress各163x10通过；52新声明每tag3次、A1-A7/B2各934、协议293/323、首响应各28、build/format均通过。宽测试保留原service-unit4与WS7失败；原探针fixture错误及修正/旧FAIL完整保存，未放宽核心断言；race instrumentation unavailable。QA停止编辑并关闭。
- 合入前主树保护检查如实FAIL：并行onboarding提交e004ab272（4前端路径）及Leaderboard2个dirty，新HEAD/index独立于本任务变化。全12230路径仅该6前端+4流程变化，backend目标/45前置不变；原快照与FAIL保留。外部reconciliation/main-observed-current.json SHA0af9c9c4、anchors/reconcile.py/补充合同已交原Reviewer独立审查；必须保护门禁PASS后才复制freeze24并执行主树fresh组合。尚未业务合回、提交、推送或部署。

- 保护R1三项脚本缺口FAIL与六原件已归档到reconciliation/r1-fail；R2独立PASS关闭原工具/产品review绑定、final评审身份串联和null证据漏检。绑定script278ca04d/addendum6e335213/anchors9878ab8f/snapshot0af9c9c4，现场check/integrate/pre/post均PASS，freeze24已精确复制到主树。45前置、198封存证据、原12230文件及并行6前端和新HEAD/index全部保护；main-final组合复验进行中。原Reviewer/QA均停止编辑并关闭；未提交、推送或部署。

- 主树fresh组合已PASS：固定宽回归/原断言比较、52新声明每tag3次、prior各934、协议293/323、首响应各28、build/gofmt与198证据审计全过；原service-unit4和WS7失败保持。执行会话中断已单独保留，仅未完成步骤以main-final-resume新label续跑，无源码变更。最后保护检查正确FAIL于并行Leaderboard提交646d791eb（唯一parent=e004ab272，仅原2dirty路径），六前端SHA与原观察快照/Git blob全同。未改R2原脚本/review/anchors/成功integration/prepost，另写final_identity.py/proof/addendum交原Reviewer，仅允许final expected HEAD/index精确更新且重验全部原字节/源/前置/198证据和原审批链；待PASS后收口，不重放产品复制或已完成测试。

## 2026-10-28 上游 B2 空流与过载重试（进行中）

- 用户在 A1–A7 完成本地验收后要求“继续”；本批适配 `c591412c4` 的空流安全边界与请求级过载等待。保留现有身份归一化、重试次数、账号资格/并发和计费归属；Terra 与大功能仍需独立合同，不包含提交、推送或部署。
- 合同 `docs/workflow/tasks/upstream-b2-retry-20261028.md` 处于独立审查阶段；候选 `E:/codex-worktrees/sub2api/upstream-b2-retry-20261028`，证据 `E:/codex-runtime/sub2api/upstream-b2-retry-20261028`。以主树当前 dirty 后端作为冻结前置，包含已验收第一批；不回退到仅HEAD的旧源码。
- 已保护主树12225文件/HEAD/index，候选带33个原字节后端前置。基线build通过；service default577通过+1原失败、unit622通过+2原失败，handler双标签各227通过+7原WS失败，零skip。独立合同r1发现HTTP owner缺口，已保留FAIL并补齐15路径、协议/冲突表、分支usage/slot矩阵，正在r2复审；业务代码尚未修改。
- 独立合同r2 PASS关闭CR1–CR3，绑定draft SHA `e2ed9f68...`、工具 `f59b6622...`；批准文件及审查原件已封存到外部 `contract-reviews/`。独立gpt-6.1-sol Developer在候选实施15路径；另一独立QA先在 `upstream-b2-retry-20261028-baseline` 复现原有失败，候选冻结后才做最终验收。没有主树业务集成。
- 两个模型调用均在产出前遇到网关524，已向原Developer `01a18072-6287-7f92-8055-0982189cbfed` 和QA `01a18072-b7b6-7243-b93a-9052cfdd453f` 发送同模型恢复；Developer仅落盘 `developer/initial-scope.json`（候选4780文件无B2改动），尚无本批实现或独立基线报告。必须先检查任务/进程/证据再重试，不重复启动，不替换模型。
- 同模型恢复后已推进：`developer/red-original/summary.json` 在原实现复现sync/ticker/passthrough共12个空帧/前置错误帧语义失败，Developer正在候选实现。QA已独立封存原基线4780文件/33前置并开始固定命令复跑；先前524为模型调用问题，不能当作产品失败。尚无最终QA或主树业务集成。
- 独立基线QA现已完成：四条命令的17项原失败断言和执行集合精确一致、零skip/missing，build通过，基线/33前置/HEAD/index不变。六个外置探针声明已准备，尚未绑定候选执行。Developer handler focused r4为52通过；service focused仍在收尾。等待冻结15路径后主控审diff并创建独立QA工作区，尚未主树业务集成。
- 候选现已freeze15，SHA `29edfa287e10246ea0cbf1fcd80d70a606cbfe9763a80f2f2a3c8664b0331eb3`；fixed比较PASS（service1155/1200、handler各279，原17断言一致、无missing/skip），new19声明双tag各3轮、scope4780/格式/build通过。主控已审纯B2 diff并创建独立 `-qa` 副本，原QA开始最终验收；主树未合入。
- 主树原保护检查明确FAIL于并行前端6文件+1PNG，后端/HEAD/index未漂移；原快照、固定工具和FAIL保留。7文件精确新快照 `reconciliation/main-observed.json` SHA166675fe和窄保护补充合同正独立审查，只有独立PASS及全量字节复核后才能集成，不能覆盖并行成果或泛化豁免。
- 候选独立fixed比较及外置probe双tag各44通过；保护补充R1因CP01-04未闭合被独立FAIL，已保留原件并写R2脚本，绑定13原输入anchors2745e875、并行7文件的新快照691fcb6f（只增加一次dialog文案修改，旧字节保留），复制后和final均重验15目标/33前置/seal所有证据与双基线保护。R2只读anchor通过，独立复审与最终QA seal仍待完成；主树未合入。
- B2 已完成本地精确合入：QA seal `8447f83782308e296301c3c9b417cd3ce5ca803ebd625f4b95098710f96dee99` PASS，15目标/33前置/71证据绑定；R2保护复审和最终主树scope均PASS。主树B2固定回归原17失败保持一致、new19双tag各3轮、A1-A7交叉回归、build/gofmt/diff均通过；HEAD/index、并行frontend7和其他dirty保留。报告 `docs/workflow/qa-reports/upstream-b2-retry-20261028.md`。未提交、推送、部署。

## 2026-10-28 上游 A1–A7 选择性合入（本地完成，未提交部署）

- 用户在 44 提交差距报告后授权“开始合入”；本批仅 A1–A7：国产频率429短冷却、DeepSeek缓存读取、Claude UTF16指纹、分页溢出、图片上传截断、Gemini URI图片计数、Antigravity非流式工具错误。Terra/Codex重试/大功能、依赖更新、提交推送和部署不在本批。
- 固定主树 `b3091c1c9a28884cf4b00fe97e87fc2f295b0512`、上游 `f178e5ae3`；合同 `docs/workflow/tasks/upstream-a-fixes-20261028.md`。候选 `E:/codex-worktrees/sub2api/upstream-a-fixes-20261028`，证据 `E:/codex-runtime/sub2api/upstream-a-fixes-20261028`。
- 独立gpt-6.1-sol合同r2复审PASS，绑定draft SHA dddec9de；A4保留实际repository分页调用链，原CR-001 FAIL保留。三个独立写集Developer与另一独立QA均完成；freeze SHA ebd4262de3bec577ac4eb6967c35d21bbb74f5c3db2d83784c47e33416b58bfd绑定24文件。
- 独立QA seal21e95377绑定24源码及122证据，外置探针双标签各260通过。原实现red、QA常量/语法/成本oracle错误及修正后重跑保留，无产品失败豁免。主控核验全部封印后精确合回。
- 最终phase=done、PASS：主树真实组合default1261/unit1498/packages104、完整后端build、32新声明双标签各3轮、完整协议211和Gemini各12全部通过，零遗漏/失败/跳过；24文件与QA封印相等。原12212文件仅本批11生产+4流程快照变化，新增13目标测试，原无关dirty/HEAD/index保留。报告 `docs/workflow/qa-reports/upstream-a-fixes-20261028.md`；外置最终证据 `controller-final-verification.json`、`main-final-scope.json`。没有提交、推送、部署或真实provider/DB/容器验收。

## 2026-10-27 多分组路由暂时不可用时重试三次（本地完成，未部署）

- 用户要求为频繁的 `403 NO_MATCHING_GROUP_ROUTE` 增加三次自动重试，并核对上游修复。仅在存在兼容且有资格的多分组路由、但受冷却或共享熔断暂时阻断时重选：初次加最多三次，间隔1/2/4秒；保持冷却、权限、订阅、固定账号和旧单组边界，不重放上游请求或重复计费。
- 暂时耗尽返回 `503 GROUP_ROUTE_TEMPORARILY_UNAVAILABLE` 和 `Retry-After: 5`；模型/请求类型不匹配仍为403。取消立即停止后续尝试；本地失败不写上游健康/冷却，未使用半开租约使用有界非取消context恰好释放一次。七秒仅为新增等待上限，不保证熔断已经恢复。
- 已拉取并再次以 `git ls-remote` 核对上游 `f178e5ae32659e8901644a9f2378a0439ffa36ae`（2026-10-27）；上游没有该fork的多分组选路实现及精确错误，未找到对应修复。CN frequency429冷却修复不属于此问题。
- 合同 `docs/workflow/tasks/group-route-retry-20261027.md` 修订版独立PASS，原CR-001/002收尾副作用和专属组权限问题已关闭。隔离Developer与独立QA均为gpt-6.1-sol；冻结四个源码/测试路径精确合回，未修改原单次resolver及首响应有限尝试计划。报告 `docs/workflow/qa-reports/group-route-retry-20261027.md`；独立seal SHA256 `C59211FACA8DA24FFAAF7683C55AD27B19ECE4E3358CE066E3A44C795905DC79`。
- 独立QA：default28/unit29/routes21/repository6和构建/格式通过；新增13声明双标签各3轮、外置141场景/标签（含26 localhost HTTP场景）通过，无遗漏或跳过。初轮探针对map释放顺序断言过严的原源码/失败日志保留，修正为多重集合比较后双标签重跑通过；产品未因此修改。
- 主树真实依赖复验default28/unit29/routes21、完整后端build通过；主控核验QA seal绑定的37份证据和原报告未改写。证据根 `E:/codex-runtime/sub2api/group-route-retry-20261027`，最终复核 `controller-final-review.md`、`main-verification.json`、`main-final-scope.json`。原有非目标改动及HEAD/index保留。未提交、推送、更新容器、部署或真实provider/DB联调，线上仍为旧行为。

## 2026-10-26 Kimi K3.1 Pro 国内标准计费（已提交，未推送）

- 用户要求为“kimi3.1pro”加入国内标准计费。已核对官方 `kimi-k3.1-pro` 国内价卡：每百万输入13、输出68、缓存读1.30、5分钟写13、1小时写26元，沿用站内人民币1:1额度，不做美元换算或新增峰谷规则。
- 合同 `docs/workflow/tasks/kimi31-pro-cny-20261026.md` 独立PASS；候选 `E:/codex-worktrees/sub2api/kimi31-pro-cny-20261026`，证据 `E:/codex-runtime/kimi31-pro-cny-20261026`。仅定价服务、单个catalog条目及新测试，有限别名、不套高速版；保留自定义价/显式0、原K3和其他型号。
- 独立合同、Developer及原独立QA均完成。冻结六文件按QA seal精确合回；目录仅新增canonical，旧246项不变。主树fresh default309通过、unit373项372通过且仅独立复现的原`long-image-model`失败，名称与`billing_service_test.go:718`断言一致；六新声明每标签各3次全过，外置独立探针每标签115项通过，build/gofmt/本批diff通过，无missing/skip。
- 原主树HEAD `445d5ed38`和index保持，12198原路径中12191字节不变，差异仅3原业务及4预期流程/快照文件，另3新Go文件。go.mod/go.sum前置未合回，非目标改动保留。报告`docs/workflow/qa-reports/kimi31-pro-cny-20261026.md`；证据`E:/codex-runtime/kimi31-pro-cny-20261026`。
- 未提交、推送、部署、迁移或真实供应商/数据库调用。OpenAI原usage仅聚合缓存写、没有1h拆分；Gateway用户结算可使用归一化TTL明细，但现有账号成本投影只传聚合写，不能将价卡测试等同真实Chat/Responses1h协议或TTL账号统计验收。
- 后续用户授权“整理下提交”：仅提交6业务/测试及4专属流程文档，提交`22acdfa5de9c16b66a96f2f5eb3ef8b77f931d96`。精确暂存快照使用提交中的原依赖版本，Kimi31及旧K3双tag各149项通过、完整后端build通过；提交树与测试快照一致，12201个原工作区文件字节保留、暂存区为空。证据`E:/codex-runtime/kimi31-pro-cny-20261026/publish/commit.json`。未推送、部署；混合流程/交接文档只本地更新。

## 2026-10-26 渠道监控以上游为准补齐（已提交推送，未部署）

- 用户在上游差异核对后选择“按上游的优先”。固定上游 `ba81c7fd7`，主树基线 `d2cd2835e`；保留现有用户容量池/可用率页面，选择性适配 V1 九平台、Chat/Responses、探活/配额/组合、关联账号、路径兼容和间隔抖动。MiniMax 仅探活、Antigravity 仅配额；不迁入 OpenCode/V2/账号架构，配额明细只管理端显示。
- 合同独立 r2 PASS，前后端Developer及独立QA PASS；候选 `E:/codex-worktrees/sub2api/channel-monitor-upstream-20261026`，证据 `E:/codex-runtime/channel-monitor-upstream-20261026`。精确合回74业务路径，保留12121个非目标原文件字节，HEAD/index不变；并行紧凑布局和排行榜提交已审核保留，前端采用r3冻结。
- 主树fresh后端default宽269及声明补跑、全部监控声明default78/unit95、迁移静态测试、全量build/gofmt/diff，前端114项/typecheck/lint/build通过。宽unit仍仅原有OpenAI quota路径断言及nil panic两项失败，独立QA在未改主树复现；被panic阻断的监控用例全部补跑，无遗漏/skip，不宣称宽unit全通过。
- 独立QA外置Ent SQL/解绑NULL/history/模板/cache/singleflight/脱敏/路径与协议probes双tag通过；真实浏览器配模拟API共33检查通过，任务profile/daemon/mock进程和18864监听归零。报告 `docs/workflow/qa-reports/channel-monitor-upstream-20261026.md`。
- 新增迁移253仅源码，原任务草稿129已归档删除；未执行数据库迁移、真实provider/DB联调、提交、推送、部署或更新容器。后续真实环境联调需另行验收。
- 后续用户授权“整理下 提交 推送”：精确提交73业务路径及4份专属合同/评审/结果/验收文档，提交 `445d5ed3855cb07ae7a8f9761c41e2aa2e11b452`，正常推送 `origin/main` 并现场核对远端完整哈希一致。提交前独立暂存快照backend build/default78/unit95/迁移静态测试、frontend114/typecheck/build通过，无遗漏/skip；保留并行已推送 `93bb81fb6` 为父提交，组合typecheck/build再次通过。其他工作区字节保持、暂存区为空，混合流程文档只本地更新；证据 `E:/codex-runtime/channel-monitor-upstream-20261026/publish`。仍未迁移、部署或更新容器。

## 2026-10-26 排行榜前三领奖台卡片（已提交推送，未部署）

- 按用户参考图将前三改为“第二名—第一名—第三名”卡片，冠军居中抬高、金色边框和皇冠，亚军银色/季军铜色头像框；显示头像、昵称、Token、请求数及当前周期总 Token 占比。保留称号、名次变化、当前用户标记与键盘/悬浮明细；第四名起保留横条，少于三人仍按真实名次定位。
- 仅修改排行榜组件、两语言词条和受影响的现有组件断言；主树已有其他脏改保留。40 项现有测试、typecheck、定向 ESLint、隔离输出 production build 和本批 diff 检查通过，构建未覆盖后端静态资源。
- 真实 Vue 页面配模拟 API 验证深/浅两主题 320/390/768/1024/1440/1920px 共12组无横向溢出，四周期切换、明细提示、0/1/2人通过且无页面异常；未真实后端/用户数据联调。截图 `output/playwright/leaderboard-podium-cards-dark-1920.png` 和 `leaderboard-podium-cards-dark-390.png`，证据 `E:/codex-runtime/leaderboard-podium-20261026`。
- 验收使用 `http://127.0.0.1:62080/leaderboard`；任务独立 Chromium profile/CLI daemon 已关闭并确认归零，任务预览 PID 93484 已停止。未提交、推送、部署或更新容器。
- 后续用户授权“整理下提交 推送”：精确提交四个源码/测试路径和专属复核报告，提交 `079c686aa`，从并行任务已同步的 `4cbe4b025` 正常推送到 `origin/main`；现场 `ls-remote` 与本地提交完整哈希一致。其他源码和混合文档脏改保留，混合快照只本地更新。提交前 fresh 排行榜40项、额外用量33项、typecheck及定向lint通过，证据 `E:/codex-runtime/leaderboard-podium-publish-20261026`；未部署或更新容器。

## 2026-10-24 DeepSeek Pro 按用户截图价卡修正（本地完成，未部署）

- 用户明确站点充值1:1：Pro直接按人民币数值记站内额度，平峰输入4.50/输出13.50/缓存0.15每百万tokens，高峰2倍，撤销此前错误美元折算；移除2026-09-14后转Flash计价。同步基础查询、fallback、请求及最终Pro账号成本；`0813`等既有版本别名生效，Flash和自定义价优先级保留。
- 最新default相关宽回归335顶层/1190含子项通过，unit1543通过且仅5项原有失败，名称与断言机器比对完全一致；新增双网关真实记账代码的内存repository回归验证平峰18.15/高峰36.30及分组倍率扣款，build/gofmt通过。报告 `docs/workflow/qa-reports/deepseek-pro-price-20261024.md`，最新证据 `E:/codex-runtime/deepseek-pro-price-20261024/rmb-one-to-one`。未真实后端/DB/provider联调，法定节假日日历仍未实现；未提交/推送/部署。

## 2026-10-24 鹈鹕计划编辑弹窗与优先账号（本地完成，未部署）

- 后续入口简化：鹈鹕“管理测试计划”和账号“定时测试”加载后直接打开第一条计划编辑弹窗，空列表直接新建；弹窗内下拉切换计划或新建，可返回列表操作。账号定时计划新增/编辑统一表单弹窗，保存中禁止重复提交/关闭，失败保留草稿，切账号隔离旧请求。
- 本轮前端87项/typecheck/lint/build通过；1440/390px真实浏览器模拟API验证入口、切换、账号回填和保存目标，无横向溢出、无页面异常。鹈鹕使用真实页面，账号定时测试使用真实组件独立预览；未真实后端联调。证据 `E:/codex-runtime/pelican-plan-entry-20261024`，未提交/推送/部署。
- 编辑/新建计划使用嵌套弹窗，保存失败保留草稿，保存中内外层禁止关闭；取消/Escape返回编辑按钮并保留列表滚动位置。下拉按选择顺序追加测试账号，先选最高，可移除；编辑回显、切组清空、失效账号需手动移除。
- `preferred_account_ids` 按计划持久化，优先账号按顺序检查并获取并发名额，耗尽后有限自动回退；空列表保持自动调度。保留分组/平台/模型/资格/额度/代际检查及4计划并行，provider尝试后不换号重试，不改变账号全局优先级。
- 独立合同r3、前后端Developer及独立QA PASS；冻结19文件精确整合。独立后端三包及13外部边界场景、前端72项/typecheck/lint/build、模拟API真实浏览器29检查通过；1440/390px无横向溢出。主树fresh三包Pelican、后端build、前端72项和typecheck均通过，HEAD/index未变，非目标原始改动保留。
- 报告 `docs/workflow/qa-reports/pelican-plan-accounts-20261024.md`；证据 `E:/codex-runtime/pelican-plan-accounts-20261024`。浏览器/profile/daemon和预览62084监听均归零。迁移252仅新增未执行；10项DB测试跳过，真实数据库/provider及前后端真实联调未验收。未提交、推送、更新容器或部署。

## 2026-10-23 新模型计费补合（本地合入完成，未提交/推送/部署）

- 最终：原独立QA r2 limited PASS，原样Opus失败探针及完整合同复验通过，QA-BILL-001关闭；主控核验11文件与33份QA证据后精确补丁合入。`gateway_service.go`原dirty patch与候选可交换得到完全相同组合，旧hunks保留；其余10目标与QA字节一致，12148非目标原文件不变、HEAD/index未变。
- 主树最终组合fresh：default333、unit556且仅原5失败/断言一致、新12两tag各3轮36/405、protocol265、完整backend build、gofmt/本批diff通过。全树diff仍有本文件历史段2处既有尾空格，无新增问题。报告`docs/workflow/qa-reports/new-model-billing-20261022-integration.md`；证据`main-verification.json`、`main-failure-comparison.json`、`main-final-scope.json`、`main-format-checks.json`。
- 本批DeepSeek默认价格/峰谷/时点/最终模型账号成本，Grok4.7Fast、Gemini3.6/3.7/3.8/4Argon/Cyber、Sonnet/Haiku5.5和Opus5.5 Priority/别名已补齐；目录8新增3更新、235旧key不变。保留管理员价格、显式0、分组峰倍率、GPT61既有豁免。QA首轮FAIL及修复red/green证据原样保留。
- DeepSeek按固定上游Pro公告策略，官网名义卡歧义及无法定假日日历限制仍在；Gemini优惠期限有记录但无自动到期调价。仅内存repository/真实recorder代码路径验证，未真实provider/数据库/浏览器/运行服务验收；未提交、推送或部署。本地授权实施已完成，phase=done。

以下为过程快照，最终状态以上四条为准：

- 用户要求“把相关的计费也合并过来啊 新模型的那些”。基线`ed996b332`、上游pin`dba770d56`，候选`E:/codex-worktrees/sub2api/new-model-billing-20261022`，证据`E:/codex-runtime/new-model-billing-20261022`。主树12160原文件哈希和HEAD/index已保护，不带入其他dirty前置。
- 合同`docs/workflow/tasks/new-model-billing-20261022.md`覆盖DeepSeek默认新价/峰谷/请求时点贯通客户与账号成本、Grok4.7Fast、Gemini3.6/3.7/3.8/4Argon及Claude Sonnet/Haiku5.5、Opus5.5 priority/tier补漏。GLM/Kimi/GPT61已有价格与订阅免长上下文政策保留；有限价卡变更，不整体替换目录或引入provider架构。
- 独立catalog审计已交付`catalog-audit.md`。DeepSeek官方pricing/news260910/news261017已HTTP200保存：Pro公告切换与现价表名义价有歧义，合同按pin上游公告规则适配；上游无中国法定假日日历，与官网假日全天低谷仍有差异，明确不声称完整当前官方计费合规。
- clean baseline default321通过，unit544通过但五既有失败（管理员model-pattern fixture、synthetic long-image-model、BillingMode空/token、两项trial service unavailable），protocol265及build通过。原宽命令/全部断言保留`baseline*.log/json`，未预先批准豁免；独立review须现场复现后决定。
- 首轮独立contract FAIL要求dirty主树组合结果复验门禁；已补集成前字节/dirty patch/seal、输入漂移停止、集成前后diff、全原命令组合内容复验，并保留旧FAIL。当前独立复审在跑，尚未派Developer、未改业务代码、未提交推送/部署。
- 最新独立复审PASS绑定draft`d34417c675b400330e5b721282e51f93c858cbe610ca8afe9c9f66b0cc51770e`，完整unit原命令独立复现五旧失败且断言一致、零skip。合同仅frontmatter批准后已派gpt-6.1-sol Developer在隔离候选按十一allowlist实施，主控不并行编辑业务路径；尚无QA或主树集成。
- Developer新测试default/unit各三轮30顶层/279含子项通过，但原default宽命令出现新增GPT61 settlement matrix失败：API-key、无resolver、account=true/group=false、n272001的普通/priority及缓存四组合。baseline原全过，不能豁免；主控已交回原Developer在原allowlist修复no-resolver门禁、保留r1失败并重跑全部原命令。phase=fix，未启动QA、未主树集成。
- Developer最终DONE并freeze十一文件（`dev-implementation/freeze.json`，sha`fc79716697efcbb76644213271591d5ad889aa42a1748edc534f1381d92eb80e`），主控全hash一致。r1 GPT61及r2显式别名额外回归均已修，原日志保留。最终default331过/unit554过且仅旧5、new10两tag各三轮30/279过、protocol265/build/gofmt/diff过。原独立QA已恢复执行完整原命令与外置oracle/probe，phase=qa，尚未主树集成/提交推送/部署。
- 2026-10-23独立QA正式FAIL `QA-BILL-001`：Opus5.5-high完整Priority显式零卡，无cache-write时0；I70000/O10000/R20000/W5=8000时应0、实际.968，default/unit和resolver/legacy均复现。strict/TTL门禁使IOR退到generic2x，不能作为第六项旧失败豁免。原报告/seal/原样探针保留在`qa/`；已交回原Developer在原11路径修复并补回归，输出`dev-fix-r3/`，之后原QA复测至`qa-r2/`。phase=fix，未集成。
- 主控现场复跑dirty主树集成前四命令：default321、unit544且原5名称/断言equal、protocol265、build通过，`main-before-*.log/json`留存；目标文件无漂移。全树`git diff --check`另见已有混合文档的EOF/trailing-whitespace，生产计费源码尚未合入；不为此改无关旧文档行。
- 原Developer r3修复并封存`dev-fix-r3/freeze-r3.json`，sha`3c8e4e80ff5679b5f9c76705fba5bbfa7320225a1be983f269d306f4cef3da27`，主控11hash全符且旧QA7关键工件不变。增量仅billing_service及2新测试；default333/unit556仅exact旧5且断言一致，新12两tag各三轮36/405、protocol265/build/format过。完整zero卡5m例外与1h标准桶保护、OpenAI实际记账/重复requestID回归均已增加；已派原QA原样重测至`qa-r2`，phase=qa，尚未集成。

## 2026-10-22 整理提交推送与平台筛选补漏（已完成，未部署）

- 用户授权“整理下 提交 推送”，并明确要求补上前端平台筛选遗漏。DeepSeek、Kimi、智谱已同时加入账号筛选下拉框与筛选记忆白名单；六项新增组件回归覆盖主/共享页面选择、请求参数、scope切换与重挂载恢复，不按模型名重写账号平台。
- 新提交 `1337699e1`：八路径DeepSeek兼容及专属验证报告；`ed996b332`：三路径平台筛选补漏及专属报告。与此前`ff1623ee7`、`cb1c1516a`一并推送`origin/main`，推送范围`9ffedc2fc..ed996b332`。其他混合workflow/knowledge及无关源码脏改没有纳入；本快照仍只本地更新。
- 精确隔离发布快照来自`cb1c1516a`加十一源码/测试路径，不带入其他dirty文件。fresh验证：前端11文件120项、typecheck、精确lint、production build及embed server build通过；15新DeepSeek测试default/unit各三轮通过，服务169/178、协议327、handler31、Codex导入40及完整后端build通过，零skip。独立静态评审未发现阻断或未发布源码依赖。
- 宽Codex保持原default两失败/unit三失败，fresh失败集合与前任务一致、无新增；不得称全库全过。未部署、未浏览器/真实provider/数据库/运行服务验收。
- 发布证据`E:/codex-runtime/sub2api-publish-20261022`：`publish-paths.json`、`verification.json`、`known-failures.json`、`independent-review.md`、`commits.json`及命令日志。专属报告`docs/workflow/qa-reports/deepseek-compat-publish-20261022.md`、`account-platform-filter-publish-20261022.md`。beta测试文件含其他未提交业务测试，未单独发布，不为本批扩大依赖。

## 2026-10-22 DeepSeek 兼容补合（本地完成，未提交/推送/部署）

- 用户授权“把deepseek相关的合过来”。上游pin `dba770d56`；八路径已按独立QA封存哈希合回主树，截图所述DeepSeek账号能力误筛已修。另合原生Responses协议、图片单URL、出站重复[1m]归一、DeepSeek模型目录，并补CN生图入口/调度双门禁，普通图片输入保留。
- 最终r3合同独立gpt-6.1-sol复审PASS，draft529FB0086F13AF0A6CF87918A86FD152F7225D5E2567B71A7760BF7DCBDE83FA。独立QA原探针及完整原命令PASS；初轮Kimi/Zhipu路由、生图误放行FAIL及修订记录均保留，无新增失败豁免。
- 主树fresh复验：15新测试default/unit各3遍，调度146/155、协议243、handler21+12、后端build、gofmt/diff通过；宽Codex仅保留实施前独立复现的default2/unit3旧失败，不能称全库全过。原Gemini心跳失败未豁免，本轮完整回归通过且未改其源码。
- 主树HEAD仍`cb1c1516a`、index不变；12,146非目标原文件原字节不变，八目标与QA seal一致，只新增2个批准测试文件。前批A1–A7/N1–N4提交`ff1623ee7`、`cb1c1516a`保持；本批没有提交/推送/部署。
- 报告 `docs/workflow/qa-reports/deepseek-compat-20261022-integration.md`；证据 `E:/codex-runtime/deepseek-compat-20261022` 的`qa-report.md`、`qa-seal.json`、`main-summary.json`、`main-final-scope.json`。候选 `E:/codex-worktrees/sub2api/deepseek-compat-20261022` 保留，所有本轮worker已关闭。
- 当前已授权本地兼容批次无需继续实施；仅合成handler/调度/localhost验证，未真实供应商/截图原账号/数据库/运行服务验收。价格/高峰计费、前端Codex配置、原生Responses自定义客户端工具和provider-profile架构未纳入；外置`upstream-audit.md`列后续差距。不采用遗漏用户`deepseek-v4.1-flash`的旧白名单。

## 2026-10-22 本地验证阻断修复（已完成，未提交/推送/部署）

- 用户授权“修一下”：仅修默认 beta 测试 unit-only helper 引用和本地前端 Airwallex/vue-tsc 缺失，不包含 WS 桥接、提交推送或部署。
- 合同 `docs/workflow/tasks/local-validation-blockers-20261022.md` 独立复审 PASS；首轮 FAIL 已保留。候选 `E:/codex-worktrees/sub2api/local-validation-blockers-20261022` 含现有前后端改动原字节，证据 `E:/codex-runtime/local-validation-blockers-20261022`。
- beta 编译阻断已复现；默认 beta 测试改为等价局部 Config fixture，不改业务逻辑，独立 QA 封存 hash `7033a8d94be2d537a00556856472409b4f9356f9ef57d1bd0d0ec65aa38aae2f` 后仅精确集成该文件。默认和 unit 各3次通过。
- pnpm baseline typecheck 意外从缓存恢复两个包，单独保留原日志；显式 frozen/offline/ignore-scripts install exit0。实际 Airwallex、vue-tsc 解析，typecheck、5个 AccountsView 套件35项、隔离 canonical production build 全部通过。主树生成文件264项哈希不变；manifest/lock不变。
- 集成后后端 service default236/724、unit244/738、Antigravity84/151、完整 build 通过；前端主树 typecheck/35测试与隔离 production build 通过。最终保护 scope 仅目标测试及状态/快照文档变化，12152非目标文件不变、HEAD/index未变，无未预期路径。报告 `docs/workflow/qa-reports/local-validation-blockers-20261022.md`。
- 本地修复已结束；无提交/推送/部署、浏览器/供应商/数据库/runtime验收；HTTP→WS bridge 仍未修。

## 2026-10-22 上游四项修复（本地合入完成，未提交/推送/部署）

- 最终结论：N1–N4的8个源码/测试路径独立QA PASS后按seal精确合回主树；集成瞬间12148非目标原文件不变，HEAD/index未变。报告 `docs/workflow/qa-reports/upstream-four-fixes-20261022-integration.md`，证据根 `E:/codex-runtime/upstream-four-fixes-20261022`。
- 独立候选default236/724、unit244/738、新15项每tag重复3次、Antigravity84/151、前端35+17×3+独立API adapter探针19以及typecheck/build/lint均PASS。主树复验unit244/738、前端35、Antigravity84/151、完整后端build及精确lint/gofmt/diff PASS，8目标seal一致，11个Gemini前置逐名通过。
- 主树default仍被合入前已复现的旧beta helper编译错误阻断，前端typecheck缺Airwallex SDK（合入前后原错误相同）、production build缺vue-tsc入口；清单/锁及旧beta测试原字节不变。`main-final-summary.json`的`main_all_checks_pass=false`保留，不称全量通过。
- 本轮仅本地集成，未提交/推送/部署或真实provider/browser/DB验收。N1明确仅HTTP SSE，WS桥接staging仍未修；B批协议、断流结算、调度、配额、支付/迁移等留待另行选择。本轮无需继续实施。

以下保留过程，最终裁决以上四条为准：

- 用户授权继续本地合入N1–N4：queued/metadata重试、Cloudflare1010不误伤账号、Gemini工具schema、账号平台/状态筛选记忆。合同 `docs/workflow/tasks/upstream-four-fixes-20261022.md`；不包含协议B批、断流结算、调度、价格、支付、迁移、提交推送或部署。
- 隔离候选 `E:/codex-worktrees/sub2api/upstream-four-fixes-20261022`，基线HEAD `9ffedc2fc2479e1ceba7f9e0dda08d12dacc0ab4`，带入25个与上批独立QA seal一致的只读前置文件；只有本轮N3目标将叠加新修改。其他共享脏文件不带入、不覆盖。
- 主树12152文件保护与候选pristine已保存于 `E:/codex-runtime/upstream-four-fixes-20261022`；修订合同独立PASS绑定draft SHA256 `d06f44acc528e76fea31a1d026f9eb05a7f3d028dc81d556c25f2350ad322617`，已批准。N1明确仅HTTP SSE，WS桥接staging留待另批；N3区分schema enum及literal对象，N4覆盖同实例主/共享切换。原合同FAIL历史外置保留。
- 隔离基线default221/unit229顶层、前端既有18测试、typecheck、前后端production build均PASS。frozen/offline安装依赖后因ignored-build-scripts策略exit1，原日志保留；直接node验证已通过，清单/锁未变。前后端Developer按6+2路径独立开发，尚未独立QA或合回主树。
- Developer现已DONE并封存6+2路径，主控核对全部freeze哈希及增量范围。后端15新测试每tag重复3次、canonical default236/724及unit244/738、Antigravity84/151与生产build通过；前端17新×3+18回归、typecheck/build/lint通过。独立QA正在重测，尚未合回主树。主树合入前现场复现原default beta helper编译失败及typecheck缺Airwallex SDK，日志 `main-before-default.log` / `main-before-typecheck.log`；未overlay或修旧文件。
- 前端独立临时PASS：合同35、新17重复3轮、独立API adapter探针19以及typecheck/build/lint通过；探针首轮Pagination fixture错误仅修外置QA脚本并保留原失败。后端QA正在跑原合同命令；主控确认24/25前置整文件不变，N3前置只schema区域变化；主树合入前unit229通过。尚无aggregate QA seal，不得集成。
- pge-doctor20项无错误、两份旧大文档压缩警告；已执行compact只读预览，活动合同阶段不归档/重写旧历史。下一步：独立PASS后批准合同、开发分离写集、独立QA并按目标前置哈希集成。

## 2026-10-21 v0.2.17 第一批八项小修（本地合入完成，未提交/推送/部署）

- 最终：A1–A8的25个源码/测试路径已按独立QA封存精确合回主树，12,123个非目标文件哈希未变，HEAD/index未变，包清单与锁文件未变。报告`docs/workflow/qa-reports/upstream-v0217-small-fixes-20261021-integration.md`；证据`integration-result.json`及`main-final-protection.json`。
- 前端原QA重测PASS：原失败探针2/2、合同102/102、既有回归79/79及typecheck/build/lint；r1 FAIL/探针和r2修复历史保留。后端有限PASS：完整宽unit仍只有经独立批准/复现的原路由失败，不称全通过。25路径最终seal一致。
- 主树集成后：前端13文件181测试、unit23顶层/407含子用例、Antigravity84/151、Codex40/42、后端完整build与14路径lint通过。主树default仍有原beta helper编译阻断；全量前端typecheck/build又受既有不完整node_modules（Airwallex SDK断链、缺.bin/vue-tsc入口）阻断，离线frozen安装返回Already up to date并未修好；原始`main-final-summary.json`为false，不宣称主树全量构建通过。源码/锁文件未因此修改。
- 本轮本地选择性合入已完成；未提交、推送、部署或真实支付/provider/数据库/浏览器验收。GPT61窗口与附加费答疑见外置`gpt61-policy-diagnosis.md`：500k不是收费门槛，豁免按上游OAuth/setup-token凭据，仍有正常token费；API-key非豁免默认272000整次请求倍率。用户运行服务版本未确认。

以下为本轮执行过程记录，最终裁决以上述四条为准：

- 用户在差距审计后授权“合”，当前只实施A1–A8：Gemini负token/单次错误策略、Codex workspace导入隔离、RPM旧请求保护、模型同步错误透传、监控详情自动刷新、Stripe订单快照secret、标签页可见倒计时更新。不含B/C专项或新模型。
- 基线HEAD/origin `9ffedc2fc2479e1ceba7f9e0dda08d12dacc0ab4`；17处既有脏改和12144文件保护哈希已保存。候选 `E:/codex-worktrees/sub2api/upstream-v0217-small-fixes-20261021`，仅带入两份UsageProgressBar原始脏文件作只读意图前置，其余按干净基线。
- 合同 `docs/workflow/tasks/upstream-v0217-small-fixes-20261021.md` 已独立PASS，原draft SHA256 `86f1325b4691c3bf06a84cfe16b796eb6d931f822772a7b3a5ad25fced05b94f`；前后端Developer已按分离写集派发，QA稍后由独立角色执行。干净候选canonical default/unit专项、前端typecheck和4文件20测试基线PASS。证据 `E:/codex-runtime/upstream-v0217-small-fixes-20261021`；不得未经QA封存合回主树。
- 当前未提交、推送、部署或操作真实供应商/数据库。下一步：合同PASS后派发开发，再独立验收及逐文件前置字节校验集成；遇无关测试编译阻断不可overlay或顺手修。
- 2026-10-21 继续：首次两个Developer均遭模型路由403拒绝且未写业务代码；保持gpt-6.1-sol重试后已恢复，仍在隔离候选实施，尚未独立QA或集成。主控保护复查12144文件，仅四份预期流程/交接文档变化，HEAD/index未变。
- GPT61答疑复核：500000仅API-key manifest缺失/null窗口默认值，显式值及OAuth manifest保留；不是收费门槛。OAuth/setup-token最终发送GPT61时仅豁免模型价卡长上下文倍率，正常token费用及管理员自定义价格保留；API-key仍可按总输入含cache超过272000触发整次请求倍率。候选canonical unit专项15顶层/358含子用例PASS、零skip，证据`gpt61-controller-recheck.json`。当前Docker仅有MySQL/Redis，无运行Sub2API容器，未确认用户访问服务版本；不据此擅改阈值或部署。
- Developer已结束并冻结25个源码/测试路径。前端85用例三轮及79回归、typecheck/lint/build通过；后端14新测试各三轮、default122/723、Antigravity84/151、admin40/42和build通过。宽unit203/927通过但原路由用例`TestAPIKeyResolveForModelRequestAllowsGeminiModelsOnOpenAIGroup`失败；干净base宽unit195/878同一唯一失败、default114/674通过，未改路由。保留Developer BLOCKED原报告；验收边界澄清独立review PASS并批准，仅允许该精确既有失败、禁止skip/overlay/收窄表达式，必须由独立QA复现。当前进入qa，尚未集成。
- 前端独立QA外置probe复现A6生命周期竞态：列表完成、容量请求pending期间卸载，容量结算后仍启动详情请求（预期1次实际2次）。已要求QA保留FAIL证据并交回原Developer限定修复及原QA重测；产品仍未集成，不能将前述Developer通过当作最终QA通过。证据`frontend-qa-probe-results.json`。
- 前端QA已交付FAIL报告，两种late-success/真实abort-rejection时序均失败；原报告外置备份`frontend-qa-failure-r1.md`。已恢复原Developer，仅允许A6组件及其已批准测试两路径修复，其他12前端路径冻结；修后须新freeze-r2及原QA重测原探针/完整合同。当前phase=fix，backend独立QA已有限PASS并写`backend-qa-seal.json`封存11路径，完整宽unit仍保留同一已批准基线失败，不能称unit全通过；尚未集成。
- r2已DONE并冻结14前端路径，只有A6两路径变化。refresh存活/代检查、按ID在途请求保护及普通详情/refresh-owned区分已实现；7d首个extra-model pending跨自动/手动refresh先复现再修复。Developer最终合同102/102、回归79/79、原QA探针2/2及typecheck/build/lint/scope通过；旧证据未覆盖。phase=retest，原QA正在对`frontend-freeze-r2.json`独立重测，尚未集成。

## 2026-10-17 v0.2.16 选定批次已验证、提交并推送

- 用户本轮授权“验证一下，没问题就提交推送”。现场另一项重试任务已独立发布 `fa6c4f4d8`；本批以该新基线生成精确隔离快照，保留重叠网关文件的已发布重试逻辑，仅增加原三行 nil/nonOpenAI guard。
- 提交 `9ffedc2fc2479e1ceba7f9e0dda08d12dacc0ab4` 已推送 `origin/main`，远端SHA与本地HEAD一致。仅含27业务/测试路径和18份任务专属记录；混合workflow/knowledge、其他脏改和数字商店隔离分支未纳入。提交前后12126个既有文件原字节不变，推送前后工作区/HEAD/index均未变，暂存区为空。
- 待提交源码快照实际通过：前端31文件171测试、typecheck、精确ESLint、production build；后端unit106顶层/681含子测试、default70/596、协议全包262/387、重试/handler兼容110/250、额外计费fixture1/1，零FAIL/零SKIP；完整生产build及嵌入本次前端产物的embed服务build、gofmt/diff全部通过。先前50个改动文件测试名逐一核实执行。
- 默认标签此前阻断属于未提交的共享beta测试文件，本轮原字节保留且未纳入提交；准备发布的干净快照默认专项已通过，不宣称共享脏树或全库所有标签通过。GPT-6.1 Sol两政策属于已发布祖先 `592d41387`，本轮复验通过，没有重复实现或修改历史账单。
- 验收报告 `docs/workflow/qa-reports/upstream-v0216-publish-20261017.md`。新证据目录 `E:/codex-runtime/upstream-v0216-20261015/publish-20261017/`，最终 `commit-result.json` / `push-result.json`。提交后保护脚本首次未考虑18份原忽略文档新进入Git跟踪而停止；核实只有这些预期新增路径、原文件零漂移后修正计数并完成记录，没有重复提交、覆盖源码或放宽业务检查。
- 当前授权请求已完成，未部署、更新容器、操作生产数据库或调用真实供应商。若后续授权部署，先读取容器guard并现场核对运行镜像/挂载/并发锁/回滚；不得将剩余脏树直接整体打包。本快照仅本地追加，保留此前混合修改。

## 2026-10-17 v0.2.16 选定批次本地合入完成

- 继续用户已授权的本地选择性合入，仍未授权本轮提交、推送或部署。主树 HEAD `de33a18798a62759f5ce5e03cdd4ba6cdf9d6d1d`，原有脏改保留；前端已合入15文件的QA封存哈希再次全部匹配。
- 原五文件修复后，canonical unit编译进一步暴露 `auth_service_email_bind_test.go` 缺helper与UserRepository stub漂移。独立Developer按Stop Rule停止；六文件test-only修订已独立复审PASS，只补现有接口和测试夹具，禁止生产改动、削弱断言或overlay。
- 六文件兼容已获独立QA PASS：受影响10顶层/33含子测试、相关66/131、漏匹配Gemini策略2/8、邮箱绑定13/13、GPT-6.1 Sol21/364全部PASS且零skip；完整生产build/gofmt/diff通过。QA范围脚本的既有CRLF误报已用HEAD及pristine原字节证据查清，未修改工具文件。六文件QA seal SHA256 `4610fe32d5c0606773db999ea872f321f74e336ead4ce42eefbf3278c8e7ce20`。
- 主控已定向合入六个测试文件，12111个非目标文件哈希未变，前端15文件不变，HEAD/index不变。报告 `docs/workflow/qa-reports/upstream-v0216-test-compat-20261015-integration.md`。主树生产文件本轮仍未修改。
- 网关合同前置接线修订独立PASS，同基线候选 `E:/codex-worktrees/sub2api/upstream-v0216-gateway-20261015` 已装入六个只读前置并验证seal。独立Developer已DONE：默认专项66顶层/572含子测试、协议包262/387、unit11/114、额外精确策略2/8、新9用例各三次27/393，零skip；build/gofmt/diff通过。主控已审6文件diff/日志/scope，前置哈希未变。报告 `docs/workflow/worker-results/upstream-v0216-gateway-20261015.md`。
- 不同QA已独立PASS并封存网关六文件，seal SHA256 `253018f19e5f1733b69ede2226cade9bacdcb8cb9a3d6e7055d9f55c250c067b`；主控已精确复制到main，12112个非目标文件哈希不变。网关nil/nonOpenAI自动image bridge、tool-result图片、缺缓存请求错误三项已完成；前端六项继续保持封存字节。
- 主树完整生产build通过；canonical unit联合专项76顶层/624含子测试、协议包262/387通过且零skip；改动文件全部50测试名及全部9新用例均逐一核实执行，无overlay。最终对照初始12111/当前12118文件，27业务/测试路径与三批seal一致，非预期变化为空，HEAD/index不变。报告 `docs/workflow/qa-reports/upstream-v0216-gateway-20261015-integration.md`，证据 `main-final-check-summary.json` / `final-backend-main-audit.json`。
- 主树前置集成后 canonical `-tags unit` 的 `TestShouldFailoverGeminiUpstreamError` 实际PASS；default GPT61专项仍在原有无关脏文件 `gateway_beta_test.go:138` 缺 `newTestGatewayServiceForBeta` 编译失败。该文件保持原样，最终报告须区分候选默认/主树unit通过与主树默认阻断，不能使用overlay掩盖。
- 证据根目录仍为 `E:/codex-runtime/upstream-v0216-20261015`；兼容日志 `compat-dev-r2-*` / `compat-qa-*`，网关日志 `gateway-dev-*` / `gateway-qa-*`，主树 `main-backend-*`。GPT61两政策已在本地既有提交，本轮回归通过，不重复实现。
- 本批无需继续实施。若用户另行要求提交/推送/部署，按27业务/测试路径及任务专属记录精确处理，保留混合流程/知识文件及所有无关脏改；部署须先走容器guard。当前未提交、推送、部署或调用真实供应商，所有worker已关闭。默认beta夹具仍需独立范围决定，不能顺手覆盖原脏改。

## 2026-10-15 上游 v0.2.16 前端批次已合入，网关受阻

- 当前任务 `upstream-v0216-frontend-20261015`；用户已授权本地合入，未授权本轮提交、推送或部署。主树基线 `de33a18798a62759f5ce5e03cdd4ba6cdf9d6d1d`，原有 12111 文件已保存保护哈希；无关脏改不覆盖。
- 前端六项修复已定向写入主工作区，共9个业务文件和6份新测试：支付倒计时、倍率校验（保留本地零倍率）、Select IME、运维时区、账号分组换行、Gemini OAuth错误透传。独立合同、Developer、不同QA均通过；41必测及139相关回归（171不同测试）、类型/lint/生产build通过。15文件与封存字节一致，集成前后12102非目标文件哈希不变，HEAD/index不变；未提交/推送/部署。报告 `docs/workflow/qa-reports/upstream-v0216-frontend-20261015-integration.md`。
- 验收候选保留于 `E:/codex-worktrees/sub2api/upstream-v0216-frontend-20261015`，临时HEAD `a19b132ec` 加后续修复；此前提前cherry-pick只作为候选证据，独立复审明确只批准后续恢复、不追认历史。所有角色已结束。
- GPT-6.1 Sol 默认500k与上游订阅凭据免模型长上下文附加费已存在于 `592d41387`，本轮不重复实现。隔离原样Go专项21顶层/364含子测试与OpenAI包测试通过；主树生产 `go build -p 1 ./...` 通过。
- 网关任务 `upstream-v0216-gateway-20261015` 合同已独立PASS，但执行BLOCKED：基线 `-tags unit` service测试存在 stringPtr重声明、billing旧签名和Proxy/FallbackMode字段漂移等编译失败，尚未派开发、未改网关代码。证据 `docs/workflow/qa-reports/upstream-v0216-gateway-20261015-preflight.md`。
- 当前前置任务 `upstream-v0216-test-compat-20261015` 合同及独立review PASS；独立Developer正在隔离树 `E:/codex-worktrees/sub2api/upstream-v0216-test-compat-20261015` 修复五个旧service测试文件。下一步由不同QA验证、封存后才恢复网关三项行为适配。禁止在旧allowlist直接编辑无关测试或生产文件。
- 前端原始保护、目标备份及15文件封存证据在 `E:/codex-runtime/upstream-v0216-20261015/`，manifest SHA256 `46d500c35b56db9450f7a530c6f9d9de83821287ad07ee95229ab88d7e5b53f1`。真实浏览器布局、支付/provider、生产环境和容器未验收。

## 2026-10-13 鹈鹕预览单 SVG 宽度自适应

- 单 SVG 及其无其他内容的包装层在预览中解除固定宽高、max-width 和外侧边距，按有效 viewBox 原比例铺满，最大高度580px；保持完整画布和图形坐标。详情文档、多段HTML及装饰性SVG不改布局。此前卡片底部三行重复信息清理仍保留。
- 32项前端定向测试及精确ESLint、diff检查通过；真实Chrome使用源模块生成受控固定400px样例，534px→534×300.375、390px→390×219.375、1200px→1031.109×579.984，均无水平溢出。未读取或修改实际作品记录，未验证部署后的用户作品。
- Playwright session `pelican-svg-fit-20261013`，profile `E:/codex-playwright-profiles/pelican-svg-fit-20261013`，daemon69896/Chrome68432；初始snapshot因浏览器checkVisibility兼容错误失败，run-code实际布局断言成功。session已close，归属进程查询为空；Vite15120及62083监听已清理。复现脚本 `E:/codex-runtime/pelican-svg-fit-20261013/check.js`。
- 按用户授权仅提交4个前端业务/测试文件，提交 `547615718cdcdbba229056694c7650b4b0fc56fc` 已推送 origin/main，远端HEAD与本地一致；未更新容器，无关脏改保留。

## 2026-10-13 GPT-6.1 Sol 上游更新已提交推送主线（未部署）

- 按用户授权行为适配上游 `071858126` / `43768680d`，本地 `main` 提交 `592d413876d8aa37b3cb1b98d1851b7e07767ead`；只含6个 Go 文件和5份任务专属记录。数字商店分支及其他脏改保留，混合工作流/本快照不纳入该提交。
- API-key manifest 仅为已识别 GPT-6.1 Sol 缺失/null `context_window` 补500000，保留显式窗口、最大窗口和压缩阈值；OAuth manifest 原字节透传，不覆盖权益或客户端设置。ETag匹配实际body。
- 以解析后上游 OpenAI OAuth/setup-token 凭据和最终发送模型识别订阅豁免，合格shadow复用母账号身份但不改变选中账号归属；模型价卡长上下文附加费同步从客户费用和模型文件账号统计中豁免。API-key阶梯、管理员自定义定价、统计高优先级规则、倍率、覆盖与去重不变；没有修改历史账单或账号开关。
- 独立合同/QA PASS，Developer DONE；隔离树原样专项、15项新增测试各十次、OpenAI包和完整生产build通过。主树完整build及OpenAI包通过；原样service测试保留既有 `gateway_beta_test.go:138 undefined newTestGatewayServiceForBeta` 编译失败，外置overlay仅用该无关测试的基线版本，101项顶层/474项含子测试PASS，本次源码/测试未替换。
- 六个业务文件与QA候选封存哈希一致；定向集成保护12100个无关文件，提交前后12111个当前文件哈希零漂移，暂存区为空。报告 `F:/mcplugins/sub2api/docs/workflow/qa-reports/gpt61-context-subscription-20261012-integration.md`，独立QA同目录 `gpt61-context-subscription-20261012.md`；证据 `E:/codex-runtime/gpt61-context-subscription-20261012`。
- 随后按用户“没问题就提交推送”授权，于2026-10-13 00:31推送 `origin/main`：只发布 `167ea0692..592d41387`，远端main与本地HEAD均为 `592d413876d8aa37b3cb1b98d1851b7e07767ead`。推送前再次核对11路径和6个owner哈希；暂存区为空，推送前后工作区Git状态不变。证据 `E:/codex-runtime/gpt61-context-subscription-20261012/mainline-push.json`。
- 当前请求已完成；未更新容器、调用真实供应商或操作数据库。真实权益/收费/事务/客户端及全量tagged/race未验证。后续只有另获部署授权才继续部署，必须先走容器guard并验证运行态；混合工作流和本快照仅本地追加，不另提交其他任务脏改。

## 2026-10-12 鹈鹕计划并行测试（验收通过）

- 用户要求不同计划能够同时测试。根因是 service 全局 `planGate` 容量为1；本轮合同允许每进程最多4个不同计划并行，计划内模型仍串行，保留数据库同计划 Claim、防旧代写入、额度和账号槽位限制。
- 合同 `docs/workflow/tasks/pelican-plan-concurrency-20261012.md` 独立审查 PASS；开发在 `E:/codex-worktrees/sub2api/pelican-plan-concurrency-20261012`，基线 `a62b9246397f1caf41f0011db353698164e848f7`。
- 独立 Developer/QA 均 PASS：全部 Pelican service 测试、7项并发测试与旧 runner 改造重复20次、构建和diff检查通过。并发容量、满额零 Claim/额度副作用、失败槽复用、同计划冲突、停机/父取消与模型串行均有受控执行器证据。
- 三个业务/测试文件已定向整合主工作区，与验收候选字节哈希一致；主工作区 `go build -p 1 ./internal/service` 通过，无关保护哈希未变。报告 `docs/workflow/qa-reports/pelican-plan-concurrency-20261012.md`。race detector 因CGO/GCC环境不可用，未宣称真实provider/数据库/浏览器/容器验收。
- 随后按用户授权提交推送 `167ea0692`：仅3个业务/测试文件和4份任务专属记录，远端 main 已核对与本地HEAD一致。未部署或调用真实供应商；其他脏改和数字商店隔离保留。

## 2026-10-12 首页登录态布局调整

- 快速接入配置移到已登录右侧账户卡下方；未登录 AuthAccessPanel 不变且不显示配置卡。充值余额下增加按角色跳转的仪表盘入口，移除首屏左侧重复入口；Base URL 追加 /v1 时去重并沿用原地址末尾斜杠清理。
- 首页/公共页30项和新增登录态/路由/URL行为7项通过；隔离副本复用已有依赖，typecheck及production build通过。主树依赖缺少vitest/vue-tsc入口，未修改其node_modules或锁文件。
- Playwright模拟API检查1366x768与390x844登录前后布局无横向溢出，截图 output/playwright/home-layout-1012-*.png；未验证真实登录API或部署。session home-layout-1012，profile playwright_chromiumdev_profile-cg0aKx，daemon38016/Chrome42676已close并确认归零，62080任务预览已关闭。
- 只提交HomeView.vue和两个首页测试文件；本快照已有其他任务脏改，不纳入提交。未推送或更新容器。

## 2026-10-12 v0.2.15 已验收批次提交推送（未部署）

- 已按用户授权提交推送 `06e63bdc5cf2a52407fbfcab566eba17c0dc90a7`；推送后远端 main 与本地一致。包含原验收清单64个业务/测试路径和20份任务专属文档，不提交混合工作流/知识文件或其他未验收改动。
- 按原 before→after 差异构建精确暂存快照，保留既有TPS提交；必要 Type:message 和 group modal 卸载清理一并纳入。提交前后4,604个原跟踪文件字节哈希不变（此后其他并发任务继续改动交接文件）。
- 隔离快照后端 apicompat/antigravity/ws_v2 全包、六个外部fixture overlay的TestV0215、无overlay生产构建PASS；前端28文件/129测试PASS。完整typecheck仍缺Airwallex SDK，不宣称全量前端/全库/部署PASS。
- 数字商店分支仍为 `1e8b17dd7`，未合main；未部署或操作数据库。报告 `F:/mcplugins/sub2api/docs/workflow/qa-reports/upstream-v0215-publish-20261012.md`；精确补丁与保护证据 `E:/codex-runtime/upstream-v0215-publish-20261012`。

## 2026-10-10 数字商店隔离（不合入 main）

- 用户要求将数字商店单独移到分支、暂不合主线。已保存到本地 `codex/digital-store-isolated-20261010`，提交 `1e8b17dd71052f66d9f5a5e70897ebc031903024`；工作树 `E:/codex-worktrees/sub2api/digital-store-isolated-20261010`。
- 从 main 工作区移出 38 个跟踪文件的商店改动及 28 个原未跟踪源码/测试文件；包括支付接线、微信恢复、库存履约、退款保护、设置、审计、路由、页面和迁移246。其余 12,033 个文件哈希不变，main HEAD `ec2a9a2c9` 和原空暂存区不变。已有提交的商店开关占位、入口隐藏和历史记录不重写，易支付修复 `dba7df2f1` 保留。
- 两棵树后端 `go build ./cmd/server` PASS；main `go test ./internal/payment/provider -run 'TestEasyPayNotify' -count=1` PASS。仅验证分离完整性与构建，不代表商店真实交易或完整前端验收通过。
- 随后按用户授权推送至 `origin/codex/digital-store-isolated-20261010`；远端分支 HEAD 与本地提交 `1e8b17dd7` 一致，远端 main 仍为 `ec2a9a2c9`。未合并、更新容器或操作数据库；历史本地部署可能仍带商店，不能把源码隔离当作运行态下线。备份、精确补丁及哈希清单 `E:/codex-runtime/store-isolation-20261010`。
- 后续商店开发仅在上述隔离树继续；未经用户重新授权不要 cherry-pick/merge 到 main。其他上游未提交改动仍留主工作区。

## 2026-10-09 模型价格与长上下文修复（本地主树已合入，未部署）

- 按截图11项核对并定向适配上游 above 阶梯、GPT-6.1 Sol 独立回退/别名、Grok4.7 inclusive200k、Astra Ultrafast6x；修正 Gemini 元数据卡原生旧边际冲突及六张Pro卡缓存写入数据。只合入9个业务/测试文件，未提交、推送、部署或修改历史账单，其他商店/支付脏改保留。
- 独立合同PASS；原QA首次发现Gemini缓存缺口，经Developer最小修复，原样9个独立测试、10个新默认tag测试、237个相关回归、22个OpenAI测试及生产build全部通过。共享树定向需外置overlay避开既有gateway_beta_test.go编译漂移，OpenAI测试/完整生产build通过；全量仍有既有失败，不宣称全量或线上验收PASS。
- 截图中Fable5.1、Opus5.5、GLM5.3/Flash原本已有正确独立代码回退价；新增四张内置JSON补足离线覆盖。deepseek-v3.2-exp、普通gemini-3.1-flash仍缺可靠精确价，需供应商型号/价目，禁止用近似型号或市场展示串猜价。
- 证据：`F:/mcplugins/sub2api/docs/workflow/qa-reports/pricing-long-context-20261009-integration.md`；独立QA同目录`pricing-long-context-20261009-qa.md`。隔离候选保留于`E:/codex-worktrees/sub2api/pricing-long-context-20261009-controller`；共享status仍属于另一任务，勿整树覆盖。
- 下一步：取得缺价两项可靠来源后补卡；如用户另行授权部署，再按容器guard更新并核对真实usage成本/flag。截图请求不在本地DB，未核实或追补其历史差额。

## 2026-10-12 鹈鹕多模型验收与本地主线整合

- 独立合同与最终 QA PASS；已将15个业务/测试/迁移文件定向整合到 main，提交 `70dcfd3a3`，与 `E:/codex-worktrees/sub2api/pelican-multi-model-20261007` 验收候选哈希一致。主工作区 service/repository/handler 生产包构建通过；随后按用户授权推送 origin/main，远端 HEAD 已核对与本地一致，未部署。
- 本轮真实独占 PostgreSQL 的 canonical Go 多模型专项通过，无 PG skip；前端两份 spec 共29项和 scoped ESLint 通过。既有完整后端构建、前端 typecheck/build 证据见报告。
- 真实浏览器创建/编辑顺序、切组清理、重播/放大/Escape/focus、刷新后历史模型身份、同组不同计划堆叠及390px暗色布局通过；保留580px预览上限。完整时间 tooltip 已修复并独立复验，失败回退仍显示旧成功作品的生成时间。
- 最终报告 `docs/workflow/qa-reports/pelican-multi-model-20261012.md`，开发记录 `docs/workflow/worker-results/pelican-multi-model-20261007.md`。旧10/7浏览器BLOCKED已解除，本次浏览器/Vite/PG及daemon清理完成。
- 无关脏改保留，数字商店继续隔离，不合 main；未调用真实 provider、操作生产数据库或更新容器。共享工作流和本快照包含其他任务改动，不整文件纳入此次提交。

## 2026-10-03 上游分支审计及两批合入（最新）

- 已审计 34 个既有 worktree、近期任务及开发进程，检查时未发现其他旧 Sub2API 分支仍在开发。商店、S304、Composite 等脏改保留，security-hardening 旧失败批次未合；详见 `docs/workflow/qa-reports/upstream-branch-audit-20261003.md`。
- 已提交并推送 origin/main：`c9705ca8d` 补齐 TokenCostRequest.GroupID 与优先级；`10e542353` 合入上游 API Key 创建数量/小时限制。本轮未部署容器。
- 独立 QA：GroupID 9 项、Key 限制 18 项顶层定向测试通过，完整后端生产构建通过；完整 service unit 仍因既有测试签名漂移编译阻塞。主线已提交的 backend/deploy/frontend 与验收隔离分支树一致，不代表共享脏树全部验收。
- 默认 `api_key_create.max_active_per_user=200`、`max_per_user_per_hour=60`，各自 0 禁用。总数统计全部未删除 Key，是软上限；小时计数固定一小时，Redis 不可用时放行。Cafe 直接 repository 创建不受小时限制；失败持久化不退额度。
- 保护清单 `E:/codex-runtime/sub2api-integration-20261003/protected-tracked.json` 在代码合入前后复核，除已批准 GroupID 文件外原有跟踪脏文件哈希均不变。此快照、status/main-log 随后仅追加本次交接信息，未吸收既有文档脏改提交。
- 后续：先独立合同覆盖 Anthropic partial usage 的 Forward/handler/worker/trial 全链路；另批适配 v0.2.13 `c2d5bbd93` 删除 Key 后在途结算并保留本地账本。两批均未实施。TypeSafe 与支付新功能暂缓。上游检查到 `b8dece900`（v0.2.13）。
- 隔离树 `E:/codex-worktrees/sub2api/upstream-integration-20261003`，分支 `codex/upstream-integration-20261003`；Key 独立报告 `docs/workflow/qa-reports/upstream-key-limits-20261003-qa.md`。恢复从该报告及后续 scope 开始，勿整分支覆盖主树。

## 2026-09-23 预览刷新回退220px修复

- 根因：动态HTML按模板ETag返回304但CSP生成新nonce，缓存HTML中的旧nonce导致测高脚本被拒绝。改为HTML no-store并始终发送当前nonce，静态资源不变。
- 本地更新sub2api:codex-20260923-pelican-nonce-fix（a3330a24e452），healthy/restart0；包含新版计划页，保留部署基线商店等功能。未纳入其他并发任务计费提交。
- 隔离43项前端测试/typecheck/lint/build、Go embed web测试及Linux构建通过。部署连续刷新5次预览257/497/580px，390px单列无横向溢出，零CSP错误；profile/daemon已清理，guard已释放，回滚容器保留。
- 已分两批提交并推送origin/main：d88debbfb（nonce修复及回归测试）、0029b5a54（验收记录）；远端与本地HEAD一致。其他商店/支付脏改保留。证据docs/workflow/qa-reports/pelican-nonce-cache-qa.md及outputs/pelican-nonce-fix-20260923/result.md。

## 2026-09-23 测试计划管理页优化（最新）

- `PelicanPlansPanel.vue` 改为运行概览、状态筛选、分层卡片和默认折叠的新建/编辑表单；清理及删除收进“更多”，保留所有原有操作事件与上限/暂停校验。
- 定向 25/25、typecheck、隔离 Vite build、`git diff --check` 通过；真实 Chromium fixture 在桌面与 390px 检查卡片、菜单与表单，390px `scrollWidth=clientWidth=390`，暗色暂停提示对比修复。
- 独立会话 `pelican-plan-s303`，隔离 profile `playwright_chromiumdev_profile-pfeh9a`，Chrome PID 64836、daemon PID 62908、Vite PID 62792 均已关闭；临时 fixture 已移除。
- 精确 ESLint 未执行成功：当前 frontend/node_modules 缺少 `vue-eslint-parser`；未修改锁文件。
- 本轮按白名单提交并推送到 `origin/main`：`0e4f5ea36` 计划页、`bee56c221` 多平台后端、`8195e0f89` 画廊/预览前端，远端 HEAD 与本地一致。商店/支付、未使用的演示素材及混合知识文档脏改保留，尚未更新本地容器。
- 多平台提交来自此前独立 QA PASS 的已验收改动；本轮在隔离提交快照中 Go Pelican 定向测试、server build、前端 Pelican 43/43 与无 checker 的 Vite build 通过。隔离全量 typecheck/build 的 checker 被主线既有 `AppSidebar.vue` 缺少 `serviceStore` 定义阻断；这两个文件均不在 Pelican 提交，当前共享脏树的 Store 改动包含该定义。
- 验证用隔离树 `E:/codex-worktrees/sub2api/pelican-push-check-20260923` 仍在。自动审批拦截了本轮清理链接和 worktree 的命令；只保留该验证树，不触碰其他工作树或用户进程。

## 2026-09-23 右侧空白修复

- 根因：CSS 多栏 `column-width` 会按内容高度只创建够用的列，导致宽画廊右侧留下空白；仅设置 `column-count` 仍可能被浏览器折叠列数。
- 修复：`PelicanTestsView.vue` 改为按结果区宽度动态计算 1–6 个独立瀑布流列容器，卡片按列独立堆叠，宽度平均填满可用区域；390px 保持单列。
- 验证：PelicanTestsView 16/16、typecheck、`git diff --check`、隔离 Vite build、Linux embed build 通过。Chromium 实测 2293px 为 6 列、每卡 320.6px；1440px 为 4 列、每卡 273.7px；390px 为 1 列、每卡 356px，右侧不再留整块空白。1440px 下预览 iframe 实高为 256/580/580/468/468/490/490px，580px 上限仍生效。
- 本地容器已更新为 `sub2api:codex-20260923-pelican-gallery-fill3`，image `sha256:a6b659772596cee980ed222a328ca0e73d19e755803d98bb997f7ca53a7c7b13`，healthy/restart0；`sub2api:local` 已同步，回滚容器 `sub2api-rollback-20260923-before-pelican-gallery-fill3` 保留，Docker guard 已释放。未提交/推送。

## 最新本地部署（2026-09-23，覆盖下文旧部署状态）

- 按用户要求更新本地容器并填充6份鹈鹕素材：当前 `sub2api:codex-20260923-pelican-measured-preview3`，image `8bb27dc1b0fe`，healthy/restart0；迁移247–249完成。
- 基于已部署cache-display隔离源码，仅叠加39个Pelican变化，保留既有商店及cache-display，未吸收无关共享脏改。未提交/推送。
- 素材计划2–7均disabled，结果414–419，标明本地演示/非模型实测；原计划1保持原配置。测高修复后实际容器页面：计划1旧作品245px，长素材580px封顶，现代Chromium桌面三列290px；独立fixture短内容61–240px、长内容580px、390px单列和安全边界通过。
- 画廊后续已改为占满内容区，按 `column-width: 290px` 自动分列；实际页面内容区972.8px、画廊970.8px、3列315.6px，无右侧整块空白。当前容器 `sub2api:codex-20260923-pelican-gallery-fill`，healthy/restart0。
- 数据库备份和旧容器保留，锁已释放，任务浏览器/daemon归零。完整记录 `outputs/pelican-local-update-20260923/result.md` 与 `docs/workflow/qa-reports/pelican-measured-preview-qa.md`。

## 分组单次测试修正（2026-09-17，未部署）

- 当前会话已独立实现：每个计划每轮按分组/模型调用现有 OpenAI scheduler 选择一个账号，只预留/执行一次，不遍历账号。结果、历史和清理按计划/分组聚合，账号保留为审计字段；界面改为分组/计划卡片。
- Go 定向测试、独立 PostgreSQL SQL 集成测试、Go build、前端 27 项测试/typecheck/lint/独立输出 build 通过。临时数据库已清理，guard 已释放。证据 `outputs/pelican-group-probe/result.md`。
- 已按用户要求分三批本地提交（迁移、后端、前端）；未部署、未推送、未调用付费模型。提交快照在 `E:/codex-worktrees/sub2api/pelican-commit-check-20260917-1630` 独立验证：后端定向测试/build、前端31项测试/lint/生产build通过。商店/支付与混合知识文档改动保留未提交。此前隔离实验不应复制覆盖当前共享修正。

## 计划执行：画廊瀑布流与多平台分组（2026-09-23）

- Sprint A 画廊固定 290px 列宽与 220–580px 有界预览已独立 PASS：35 项前端测试、typecheck/lint/build、桌面/390px fixture 和进程清理。该策略不是准确测高或任意长作品完整展开。
- 历史瀑布流和放大阅读已完成并集成；`docs/workflow/qa-reports/pelican-long-preview-qa.md` 独立 GPT-6 PASS，实测历史290px、390px单列、长作品末尾/重播、两条关闭路径精确恢复焦点；任务profile/daemon/Vite/listener归零。用户最终明确“保留预览上限”，保留580px上限及放大滚动。
- 多平台合同 `docs/workflow/tasks/pelican-multi-platform.md` 已批准；八平台分组/模型选择与编辑回显 fixture、共享并发槽、真实任务 PostgreSQL（含历史授权及并发 claim）均有独立 PASS。runner 账号类型前置 guard 已冻结集成，独立及共享定向测试 PASS。
- 多平台最终独立验收 PASS：v6 修复 Gemini类型、Vertex/Bedrock提示词和异常终态，已受保护集成；报告 `docs/workflow/qa-reports/pelican-multi-platform-qa.md`。Terra连续404后用户明确授权切GPT-6，开发/QA仍独立。共享后端focused/build、前端39tests/typecheck/lint/build均exit0，最终22路径门禁PASS。旧final-audit-pending里的缺陷已由v6收口。
- 整体计划完成：用户已确认有界预览方向，全部最终要求核对通过；`outputs/pelican-multi-platform/completion-audit.md` 保存逐项证据。未部署、未真实付费调用。
- final-acceptance 隔离树位于 `E:/codex-worktrees/sub2api/pelican-final-acceptance`；其他 Store/支付脏改保留。本轮未提交、推送、部署或真实付费调用，不能宣称全平台已上线。

## 背景

- 用户要求完成测试计划优化第 3/4 项：费用控制与历史清理，并沿用已授权的本地容器更新。

## 当前目标

- digital-store 已完成并部署：卡密/账号库存、加密文件、后台商品/库存/订单、现有支付整合及私有交付；控制台 `/store`、`/store/orders`、后台 `/admin/store`，保留后台总开关。合同与独立 QA PASS，主控补测通过。商店改动未暂存/提交或推送。
- 当前部署 `sub2api:codex-20260917-digital-store`（`65fc20305eaa`），healthy/restart0，迁移246和四张表已确认，五个商店JS资源与隔离构建逐字一致。基于已部署pelican-layout加入Store，未包含最新Pelican分组单次测试提交；其工作区和提交均保留。数据库备份与 `sub2api-rollback-20260917-before-digital-store` 保留，guard已释放，临时PG/浏览器/Vite已清理。证据 `outputs/digital-store/result.md`。以下旧版本描述仅为历史记录。
- 最新小修：商店顶部精简标题+说明两行、商品网格随宽度自动排列；商品仍为代码内演示数据，无后台商品编辑。已部署 `sub2api:codex-20260917-store-compact`（`3ea3f970fe0b`），healthy/restart0，guard已释放；证据 `outputs/container-update-20260917-store-compact/result.md`。
- 最新完成：鹈鹕广场总开关已部署至 `sub2api:codex-20260917-pelican-switch`（`421408996393`），healthy/restart0；保留商店开关并包含商店全宽布局小修。下方镜像为此前交付记录。
- 最新完成（2026-09-17）：商店后台开关 `service_store_enabled` 已实现、独立 QA PASS 并部署至本地 `sub2api:codex-20260917-store-enabled-setting`（`b9ec0842dfcd`）。下方商店集成及 Gallery 镜像是历史版本。
- 最新完成：控制台服务商店已窄集成到下述 Pelican 最新版本并部署，`/store` 登录后可访问；不是公开页面或真实商品下单系统。最新运行镜像为 `sub2api:codex-20260917-store-console-integrated`（`4ba514b72933`），下方 Gallery 镜像信息为前一版本。
- 已完成：pelican-gallery-effort。明确跳过原因/旧成功作品、底部分页及中部滚动、点击/键盘放大、计划思考强度持久化和实际透传。独立QA PASS并已更新本地容器；下方此前交付记录仅代表当时状态。

## 本次已完成

- 鹈鹕广场 → 管理页面设置 → 启用鹈鹕广场，默认开启。关闭隐藏普通用户入口并拒绝其结果请求，禁止新手动/定时测试；管理员可恢复开启、查看旧结果，在途轮次完成，数据和计划配置保留。独立QA PASS、共享集成与构建通过、本地部署健康、guard释放，未提交推送。
- 商店开关：系统设置 → 功能开关 → 服务商店，默认开启；明确 false 持久化、省略保留，公开设置/HTML注入同步，关闭隐藏侧栏并拦截 user/admin 的 `/store`。Go定向、前端7/7、mock浏览器及390px通过；真实数据库开关未为验收更改。新容器healthy/restart0，数据卷/env保留，旧容器/镜像可回滚，guard释放；未提交推送。证据 `outputs/store-enabled-setting-deploy/result.md`。
- 商店：用户路由/AppLayout/侧栏和中英文标签、分类搜索/详情/Escape/焦点归还、显眼示例价格库存提示；保留全部 Pelican dirty 功能。独立合入回归27/27、lint/typecheck、桌面390px mock-auth通过，生产frontend/Linux embed构建通过；容器healthy/restarts0，health/store/pelican资源200。旧容器镜像保留、卷和env一致、guard已释放；未提交推送。证据 `outputs/store-console-integration-deploy/result.md` 和 `docs/workflow/qa-reports/store-console-integration-shared-qa.md`。
- 最新交付：`sub2api:codex-20260917-gallery-effort`（`b814081bb4bf`），healthy/restart0；迁移245，page/assets200，部署JS含新交互/effort字段，guard已释放，数据库/旧容器备份保留。修复了同查询刷新跳顶、旧缓存积累和390px设置区挤压。
- 后续界面精简（2026-09-17）：移除内容区重复标题、“实时结果”标签及权限说明，保留顶部导航标题；已更新本地容器至 `sub2api:codex-20260917-header-trim`（`db3266d9c7e7`），healthy/restart 0，部署资源确认移除内容。验证及备份见 `outputs/container-update-20260917-header-trim/result.md`。
- 管理员可配置每日尝试次数上限、连续失败暂停、按天保留；可恢复暂停计划、确认清理失败/跳过或过期记录。保留最新成功作品。
- 保留页面名/提示词自定义、分组模型下拉、计划弹窗及普通用户分组权限。

## 已确认事实

- 新限制默认 0。用量按 UTC+8 日期计数，编辑/恢复/清理不清零；失败计次，资格跳过不计；计数不是金额或精确 HTTP 请求数。
- 当前容器 `sub2api:codex-20260917-store-compact`，image `3ea3f970fe0b`，healthy/restart 0；迁移244/245已应用，本轮无新迁移。入口 `http://127.0.0.1:62580/pelican-tests`。
- 账号19的当前模型映射未包含gpt-6-astra，属于账号资格拒绝；没有更改其allowlist。新记录细分原因，历史generic模型拒绝文案已去歧义。思考强度空值默认省略参数，具体档位是否受支持由provider/model决定。
- 数据库备份、旧容器/镜像保留；更新锁已释放；本任务隔离 PostgreSQL 和浏览器/Vite 已清理。

## 待验证点

- 数字商店未进行真实渠道付款或真实管理员商品写入；已完成隔离 PostgreSQL、假渠道、fixture 浏览器和本地部署冒烟，不等同真实交易验收。
- 未主动调用真实付费模型；浏览器交互使用 fixture。现有用户启用的计划仍按配置运行。

## 当前结论

- 独立 QA 和主控验收 PASS，本地容器已更新；本轮未提交或推送。

## 下一步

- 数字商店本轮实施/部署无待办；管理员可在 `/admin/store` 配置实际商品及库存。此前提交整理请求尚未执行，后续只提交明确商店路径，不混入其他任务文件。
- 本轮开关无需继续实施；部署证据 `outputs/container-update-20260917-pelican-switch/result.md`。仅由管理员按需更改真实开关，QA未改变实际设置。共享构建窗口已向商店任务释放。
- 本轮无需继续实施；独立QA报告docs/workflow/qa-reports/pelican-gallery-effort-qa.md与部署记录outputs/container-update-20260917-gallery-effort/result.md均PASS。临时PG65440、browser/Vite62113均已清理。
- 商店线程01a093e1-e06a-76d1-9fcd-9261f09014ce已收到本轮部署完成及共享dist窗口释放通知；其后续集成需保留全部Pelican dirty改动。
- 管理员可在计划弹窗自行设置限制。若后续要求分批提交，仅选择本任务和已确认的相关改动，保留无关 dirty 文件。

## 验证记录

- `docs/workflow/qa-reports/pelican-feature-switch-qa.md`、`docs/workflow/worker-results/pelican-feature-switch-controller-result.md`：独立31测试与浏览器fixture、共享34+5测试/构建、容器健康和认证边界均通过。真实模型未主动测试，侧栏条件为代码审查证据。
- `docs/workflow/qa-reports/store-enabled-setting-qa.md`、`store-enabled-setting-browser-qa.md` 与 `outputs/store-enabled-setting-deploy/verification.json`：设置开关验收及部署证据；构建前后源快照一致。
- `docs/workflow/qa-reports/pelican-gallery-effort-qa.md`：Go focused/build、新skip零调用/零额度与effort传递、isolatedPG245及CRUD、前端23 tests/typecheck/build、真实AppLayout桌面/390px交互PASS。
- `docs/workflow/qa-reports/pelican-cost-cleanup-qa.md`：Go focused/build、隔离 PG 并发/跨日/失败恢复/清理、前端 22 tests/lint/build、浅深色及 390px PASS。
- `outputs/container-update-20260917-cost-cleanup/result.md`：健康/迁移/页面资源 200、新接口未认证 401、备份及锁释放证据。

## 最新进展：分组模型下拉与计划弹窗（2026-09-16）

- 管理测试计划改为 BaseDialog；模型只能从对应分组的本地配置目录选择，创建/编辑后端同源校验；保留上一轮自定义页面名与提示词。
- 新跳过记录细分调度关闭、停用、限流、冷却、配额、时间窗、过期等安全原因，前端中文显示。只读确认账号1/4当前 schedulable=false，未替用户开启调度。
- 已有保留规则不变：每计划/账号/分组最新N（默认20，1–50），最近成功不在N内则多保留1；写入新结果触发清理，删除计划级联删除结果。弹窗已解释规则。
- 独立QA：后端定向测试、前端18项测试/build、desktop/mobile/user mock smoke通过。手机截图的harness样式路径问题已修，完整样式复核通过。验收报告 docs/workflow/qa-reports/pelican-plan-dialog-qa.md。
- 本地容器更新为 sub2api:codex-20260916-plan-dialog，image 05608ce7159d，127.0.0.1:62580 healthy/restart0；资源200、目录未认证401；旧容器/数据库备份保留、更新锁释放。本轮和上一轮配置代码均未提交/推送。

## 最新进展：页面名称与提示词可配置（2026-09-16）

- 用户要求管理员自定义测试页面名称和全局提示词，原“鹈鹕测试”和原始提示词保留为默认。
- 已实现既有 settings 表单 key JSON 存储、管理员 GET/PUT、普通用户仅名称 metadata；无需迁移，保持原 /pelican-tests 地址和 HTML sandbox。
- 每轮在 Claim 前读取原样提示词快照，API-key/OAuth/Chat fallback 使用原文；结果版本对应快照，修改不影响进行中的一轮。
- 开发与独立 Terra QA PASS：Go focused/build、前端 14+1 项测试/typecheck/build、mock 浏览器保存/刷新/普通用户权限；独立浏览器和 Vite 已清理。新改动尚未提交或推送。
- 本地容器已更新为 sub2api:codex-20260916-custom-settings（image ae1524e8a42e），127.0.0.1:62580 healthy/restart 0，页面/资源200、新接口未认证401；备份与旧容器保留、更新锁已释放。未执行真实 provider 或真实管理员配置写入。
- 合同：docs/workflow/tasks/pelican-custom-settings.md；旧的三个功能提交为 82de91105、c44ac29c3、ce316421c，先前容器部署已完成。
- 以下旧快照的历史验收/部署描述仅代表当时状态；不得将“100%覆盖”等旧结论当作本轮证据。

最后更新：2026-09-15

## 鹈鹕定时测试 - 真实集成验收完成 ✅

**任务**: 继续测完（真实环境集成验证）
**完成时间**: 2026-09-15
**验收结果**: ✅ **PASS**

### 验收完成清单

#### ✅ 本地模拟验收（已完成）
- Go Pelican service/repository/handler 定向测试与 `go build ./...` 通过
- 前端类型检查、精确 ESLint、Vitest 13/13 和隔离 build 通过
- 独立浏览器检查（桌面、暗色移动端、弹窗与空 sandbox）通过
- 使用 fake provider/SQLMock/页面 fixture

#### ✅ 真实集成验收（已完成）
- PostgreSQL 16 容器部署（端口 54320）并执行 Migration 243
- Redis 7 容器部署（端口 16379）
- 后端服务启动并连接真实数据库（PID 1519）
- 数据库 CRUD 操作验证（5/5 测试通过）
- API 端点认证保护验证（401 正确返回）
- 前端开发服务器启动（端口 3001）
- E2E 集成测试通过（Playwright，2/2）
- 测试环境清理完成（容器、进程、临时文件）

### 验收文档
- `docs/workflow/worker-results/pelican-live-tests-controller.md` - Controller 执行记录
- `docs/workflow/qa-reports/pelican-live-tests-qa.md` - QA 报告
- `docs/workflow/qa-reports/pelican-live-tests-security.md` - 前端安全审查
- `docs/workflow/qa-reports/pelican-live-tests-backend-security.md` - 后端安全审查
- `docs/workflow/qa-reports/pelican-live-tests-real-integration.md` - 真实集成验收报告
- `docs/workflow/pelican-live-tests-completion-summary.md` - 完成总结
- `docs/workflow/pelican-live-tests-feature-checklist.md` - 功能清单

### 测试产物
- `test-artifacts/pelican-admin-e2e-screenshot.png` - 前端截图证据
- `test-artifacts/pelican-server.log` - 后端服务日志
- `test-artifacts/test_pelican_*.js` - E2E 测试脚本
- `test-artifacts/test_pelican_*.go` - 数据库集成测试脚本

### 代码变更统计
- 新增文件: 26 个（核心功能）
- 修改文件: 12 个（集成点）
- 后端单元测试: 35/35 通过
- 前端单元测试: 13/13 通过
- 测试覆盖率: 100%（所有层级）

### 待后续处理
- 提交代码到远程仓库（需要授权）
- 部署到测试环境（需要真实管理员凭证）
- 部署到生产环境（需要生产部署计划）

### 总结
鹈鹕定时测试功能已完成完整的开发和验收周期，包括本地模拟和真实集成两个阶段。所有测试通过，代码质量达标，可部署（待授权）。

---

## Store 分支拆分与提交整理（历史快照）

- `main` 移除 `/store` 路由、backend-mode 白名单、公共导航和中英文商店标签；页面原样保存到 `codex/store` 的独立工作区 `E:/codex-worktrees/sub2api/store`，该分支基于整理后的 main 单独恢复 store 入口。
- 主线保留首页接入预览、模型用途和计费说明；备份锁测试改用 Go 测试子进程，不依赖 Windows cmd.exe。临时 HTML、outputs 和 sub2api 二进制不提交。
- 完整前端 build 曾暴露 `6c1ee39e1` 遗留的账户编辑页错误 Teleport 包装（目标不存在且嵌套错误）；只撤去该提交引入的包装，恢复原表单结构后 build 通过。
- 已执行：公共页面/home-theme/public-smoke 36/36；账户编辑/批量编辑 68/68；Go TestPgDumper 定向通过；frontend production build、diff check 通过。新增路由 import 文件存在性回归。
- 浏览器：`http://127.0.0.1:62080/home`，1366x900 与 390x844 截图；手机 scrollWidth=clientWidth=390，导航无商店入口。截图 `output/playwright/store-split-desktop.png`、`store-split-mobile.png`。
- Playwright session `store-split-0912`、daemon 66384、Chrome 41708、独立 profile `playwright_chromiumdev_profile-OO7HgA` 已关闭；任务 Vite 28360 已停止。未操作数据库、真实 provider 或容器；未验证真实账户保存与支付流程。

## 使用文档配置更新（2026-09-08，独立小修）

- 后续精简：首页改为获取密钥、填写配置、启动验证三步；移除重复信息卡、桌面端说明及"首次必做"标记，安装、文件夹查找、API 示例、排障默认折叠。完整配置与后台自定义地址仍保留。
- 精简验收：TutorialView 9/9、frontend typecheck 通过；Playwright 桌面 1440x1000、手机 390x844 截图、折叠开关及 Claude 切换通过，无横向溢出。截图位于 outputs/tutorial-compact-*.png。
- 浏览器 session tutorial-compact-0908，daemon PID 52352，Chrome PID 54384，独立 profile playwright_chromiumdev_profile-K0zdjZ；已 close 且精确归属进程为零。其他任务浏览器未操作。

- 按用户提供的模板更新 Codex：首页与完整教程共用 OpenAI / 3Z API 配置，主模型 gpt-6-astra，review_model gpt-5.5，默认地址 https://ai.3zapi.com；附加参数按用户模板保留，未完成真实客户端兼容验证。
- auth.json 示例只包含 JSON，启动命令移至说明；后台默认配置与定向测试同步。新增 migration 240，只替换匹配旧默认值的教程内容及已保存的 Codex 教程地址，保留其他自定义内容。
- 已执行：TutorialView Vitest 9/9、`public-pages` Vitest 10/10、frontend typecheck、Go TestQuickstart、git diff --check 均通过。`public-pages` 最初保留旧 `.top/v1` Codex 文案断言，已仅改为 `.com` 根地址的当前契约后重测通过。
- 浏览器验收：任务会话 `codex-tutorial-20260908`、隔离 in-memory profile、初始 PID `53260`；在 `1440x900` 与 `390x844` 打开 `/tutorial`。配置区显示 `gpt-6-astra`、`review_model = "gpt-5.5"`、3Z API 根地址及独立 auth.json；移动端 `document/body scrollWidth == clientWidth == 390`。截图为 `output/playwright/codex-tutorial-20260908/.playwright-cli/page-2026-09-08T10-10-25-348Z.png` 和 `page-2026-09-08T10-11-20-345Z.png`。会话已 close，PID 已归零。
- Vite PID `54088` 在验收前提供 HTTP 200，完成后按精确 PID 结束，`127.0.0.1:62080` 已拒绝连接；不操作其他任务资源。
- 本地提交：d0820d4b9（fix(tutorial): refresh Codex config and simplify quickstart），仅含 8 个教程配置、页面、迁移及测试文件；提交前 19 项前端测试与暂存区 diff 检查通过。混有其他任务记录的本文件未纳入该提交。
- 未执行：真实 PostgreSQL 迁移、真实客户端请求、推送和部署。原有 Sprint 状态及其他脏改保留；下方为原有恢复快照。

## 当前恢复快照（优先于下方历史记录）

- 当前 Sprint 为 `upstream-v0200-gpt6-astra-s297`，phase 为 `qa`；本轮补 S296/S297 独立 Terra 验收及状态记录，不推进发布。
- 检查基线 `42ab6da534c2a26c4d30176f9228f76e51bae839`；相对本地缓存 `origin/main` 领先 51 个提交，未刷新远端。下方旧 HEAD、领先数和容器健康记录仅代表历史时点。
- S296/S297 独立 Terra QA 已完成主体检查：后端定向 25/28 项、前端 25/28 项，以及共享 server 编译、后端 build、前端 typecheck/build 均通过。两份 QA 报告已落入 `docs/workflow/qa-reports/`；运行态/API 未验证，总体仍为 `BLOCKED`。测试基于含既有脏改的当前工作树，不代表干净提交快照。
- S296 格式命令引用 4 个不存在路径，已更正为当前 owner 的只读检查；独立修订审查、精确 15 路径格式检查和 handler/admin 门禁均通过。handler 包无匹配测试，仅确认编译通过；未重复已通过的公共构建。
- S295 原合同引用的是未并入当前分支的 Composite 功能链，而非本地误删文件。已获批准的 S295-P1 仅实现 Ent schema/migration、repository、后台 API 与静态 preview；定向 service/handler/routes、server 编译和 `go build ./...` 均通过，未执行迁移也未接入 Gateway。`go generate ./cmd/server` 被两个既有 provider 缺失阻断，完整 Ent 生成因 Windows 锁风险未重放；独立 Terra QA 未取得，P1 QA 为 `BLOCKED`。resolver、context 和 gateway dispatch 继续留给 P2/P3；主 Sprint 仍为 S297 QA，不能改 `status.md` 宣称 S295 完成。
- S293 R4 仍阻断：专属 PostgreSQL DSN 未设置，Docker Linux engine pipe 不可用，未发现本地 5432/6379 监听。Ollama 已安装 `qwen3guard-gen:0.6b-q4km`，但尚未执行本轮 Guard smoke；不能继续沿用"仅安装 embedding"的旧环境结论。
- S293 R4 资源复核（2026-09-09）：发现 `sub2api-s293-test-postgres`、`sub2api-s293-test-redis` 和配套测试服务均 healthy，专属网络/卷归属明确；但 Windows 宿主访问 Docker 内网地址 `172.18.0.3:5432`/`172.18.0.2:6379` 均超时，集成测试在连接初始化阶段失败，未执行 migration 239 或写入数据。需补宿主端口映射或同网运行测试；Guard 仍未做 runtime smoke。
- 本轮不修改已有业务脏改，不 push、部署、更新容器或操作数据库；S293 真实 PG/Redis/双实例/认证浏览器验收仍需具备专属资源。

## 背景

- 2026-09-15 鹈鹕测试：用户要求复刻页面后升级成管理员按分组/模型定时测试，普通用户仅看当前授权分组，管理员看全部。控制台主题保持统一。

- 用户要求持续筛选并选择性合入上游改动；始终禁止整体 merge、rebase 与 cherry-pick。

## 2026-10-30 鹈鹕测试降智雷达参考评分（本任务完成）

- 用户授权后已分两批提交并推送 `origin/main`：`291a9bf7f` 正式雷达功能、紧凑评分卡、计划列表入口及合同/验收文档（20文件）；`db71cbcff` 独立画廊预览源码、素材与冻结fixture（20文件）。推送范围为 `7f1202a25..db71cbcff`，远端SHA与本地一致、ahead/behind=0/0，暂存区为空。仅含本次清单的基线快照100项前端测试/typecheck/ESLint/生产构建、Go鹈鹕定向测试及完整构建通过；62085快照预览四视口浏览器检查通过后精确停止，浏览器已清理，原62081预览仍HTTP200。证据 E:/codex-runtime/sub2api/pelican-publish-20261030/publication.json。其他任务脏改保留，包括并行更新的共享任务记录；未更新容器或部署，横向画廊与5/20留存仍为独立预览。
- 集成预览已移除筛选栏右侧重复的模式按钮，保留AppSidebar原模式切换；同时移除对应初始化/事件绑定，避免空元素报错。生成器及生成HTML/JS同步，桌面/手机检查无重复入口和整页溢出，侧栏切换、刷新、搜索、作品放大通过，无页面异常，独立浏览器清理归零。证据 E:/codex-runtime/sub2api/pelican-remove-theme-20261030/browser-output.txt，预览62081已更新。
- 分数颜色按反馈调整：普通分数用浅灰，最高分浅色主题为纯黑；暗色主题用纯白突出最高分，数字前金色皇冠保留。定向ESLint及1440/390px明暗浏览器颜色/布局检查通过，专属浏览器已清理归零。证据 E:/codex-runtime/sub2api/pelican-radar-colors-20261030/browser-results.json；预览62081已同步，未提交/推送/部署。
- 标记位置按反馈调整：皇冠移到最高分数字前，随数字右对齐。7项组件测试及定向ESLint通过，1440/390px明暗真实浏览器检查皇冠紧邻数字且无重叠/整页溢出，浏览器关闭后零残留。预览62081已同步；证据 E:/codex-runtime/sub2api/pelican-radar-number-20261030/browser-results.json，未提交/推送/部署。
- 最高分标记完成：各模型卡内按有效原始分数，在最高分档位前加金色皇冠并强调分数；并列均标记，未收录/不可用不参与。Scores7测试/typecheck/ESLint通过；1440/390px明暗浏览器验收无重叠/整页溢出，卡片保持137px，浏览器清理归零。证据 E:/codex-runtime/sub2api/pelican-radar-best-20261030/report.md；预览62081已同步，未提交/推送/部署。
- 后续紧凑排版完成：评分卡内每档“左强度、右分数”同行，保留双列；实测卡片从225px减至137px。移除画廊右侧“原页面布局预览 · 演示数据”标签（仅预览模板），明暗/宽屏/手机29档对齐、无文字重叠/整页溢出检查通过。Scores6测试/typecheck/ESLint通过，专属浏览器清理归零；证据 E:/codex-runtime/sub2api/pelican-radar-inline-20261030/report.md。未提交、推送或部署。
- 后续计划入口小修完成：移除页面每次打开管理时传入的 `open-editor-on-load`，默认先显示计划列表，显式点击新建/编辑才开表单。原页面31+面板14项测试、typecheck/ESLint、Edge桌面/手机列表与重开/空列表/编辑/新建检查通过，专属浏览器清理归零。预览补两个停用演示计划，未写真实数据。证据 E:/codex-runtime/sub2api/pelican-plan-entry-20261030/report.md；未提交、推送或部署。
- 后续档位展示调整完成：一个模型一张卡，内部列出各已选思考强度的准确分数；标题统一标注来源满分，移除各分数后的 `/150`。管理员可显式补齐该模型目录支持的全部档位，上限64组合；生产已保存的选择不自动扩充。预览原五模型29档位，仍为 http://127.0.0.1:62081/pelican-tests。补充合同与独立 QA PASS，六文件精确集成及主树46 Vue/typecheck/Go参考测试通过，任务浏览器进程已清理。证据 E:/codex-runtime/sub2api/pelican-radar-efforts-20261030；未提交、推送、更新容器或部署。
- 合同评审、隔离实现和独立 QA 均 PASS。后端读取 codexradar 四题加权来源，30 分钟共享缓存、失败保留旧快照、管理员配置和只读 DTO 已接入；前端评分区嵌入原 /pelican-tests toolbar 上方，复用 AppLayout、侧栏、顶部栏和 ModelIcon。
- 精确合入候选 15 个业务文件，主树目标漂移检查 PASS；保留其他 dirty 和横向画廊/计划留存行为。本任务未提交、推送、更新容器或部署。
- 证据：F:/mcplugins/sub2api/docs/workflow/contract-reviews/pelican-radar-20261030-review.md、E:/codex-runtime/sub2api/pelican-radar-20261030/backend-worker/report.md、E:/codex-runtime/sub2api/pelican-radar-20261030/frontend-worker/report.md、E:/codex-runtime/sub2api/pelican-radar-20261030/qa/qa-report.md、E:/codex-runtime/sub2api/pelican-radar-20261030/integration.json。预览：http://127.0.0.1:62081/pelican-tests（候选 Vite 服务，复用原页面结构；62080 是既有旧预览）。

## 2026-10-31 鹈鹕测试页移除旧历史入口

- 继续按预览版调整 `/pelican-tests`：作品已直接展示在当前横向画廊中，移除卡片上的历史次数入口、历史弹窗、历史分页及对应的历史回退测试；保留当前作品放大、重播、失败/跳过状态和计划清理确认。
- `frontend/src/views/user/PelicanTestsView.vue` 与 `frontend/src/components/pelican/__tests__/PelicanTestsView.spec.ts` 的定向 Vitest `29/29`、frontend `vue-tsc --noEmit`、目标 ESLint、生产构建和源码 `git diff --check` 通过；构建仅保留仓库既有 chunk/dynamic-import 警告。
- 当前本地预览继续保持 `http://127.0.0.1:62100/pelican-tests`，fixture 服务 PID `75704`；本轮未提交、未推送、未更新容器、未部署。

## 2026-10-31 鹈鹕测试区对齐预览版

- 保留 `/pelican-tests` 顶部“降智雷达 · 第三方参考评分”区域；下方测试区域按预览版重排为“左侧分组信息 + 右侧模型横向画廊”，每组独立横向滚动，避免页面继续从上到下堆叠。
- 保留搜索、分组筛选、状态筛选、模型筛选、历史、放大和重播；卡片采用紧凑 242px 宽、16:10 作品预览，移动端仅组内横向滚动，整页不产生横向溢出。
- 真实浏览器验收证据：`E:/codex-runtime/sub2api/pelican-layout-20261031/preview-match-desktop-v3.png`、`preview-match-mobile.png`；桌面/390px 移动端、搜索筛选、失败状态筛选和控制台错误检查通过。
- 定向检查：`PelicanTestsView.spec.ts` 34/34、frontend typecheck、目标文件 ESLint、目标 diff check 通过。仓库级 lint 仍被既有 `frontend/output/playwright/pelican-dialog-20261030/serve.cjs` 两处 `require` 规则错误阻断，未修改该无关文件。
- 本轮专属 Playwright session `pelican-preview-match-20261031`、profile 和 fixture 服务 `62089/PID 46908` 已清理；无提交、推送、容器更新或部署。
- 当前本地预览已重新启动：`http://127.0.0.1:62100/pelican-tests`，使用当前 `frontend` 工作树和 GET-only fixture，服务 PID `75704`；页面 HTTP 200。该预览暂保持运行供查看，不连接真实后端。

## 2026-10-31 鹈鹕预览差异继续补齐

- 补齐每计划默认保留 5 条、输入上限 20、生成中筛选和卡片状态、轮次标签及 `/` 搜索聚焦；历史入口继续保持移除，不恢复历史弹窗/分页。
- 后端画廊现在会为运行中的计划补出尚无历史结果的模型占位项：状态为 `running`、轮次使用当前 `run_generation`、账号和结果 ID 为 0；已有历史结果的模型继续显示上次成功作品并标记“生成中”。授权、分组分页、账号筛选和多模型顺序保留。
- 前端定向 Vitest `44/44`、`vue-tsc --noEmit`、目标 ESLint、独立生产构建和目标 `git diff --check` 通过；构建输出写入 `E:/codex-runtime/sub2api/pelican-continue-20261031/dist`，未覆盖仓库静态产物。预览 `http://127.0.0.1:62100/pelican-tests` HTTP 200，PID `75704` 保持运行。
- 新增多模型 PostgreSQL 回归断言覆盖“首次运行、无历史结果的生成中占位”。真实 Go/PostgreSQL 测试未能执行：当前 Go `1.26.3`，`go.mod` 要求 `1.26.10`，自动工具链下载因网络连接失败；不能宣称后端测试通过。
- 本轮随后分两次精确提交并推送：`8a1a294db`（前端预览版布局、生成状态、默认留存和快捷键）与 `22e56bab7`（后端运行中占位及回归断言）。`origin/main` 已核对与本地 HEAD `22e56bab7a31ba8cb50c00904a54ee1fd421219a` 一致；其他并行任务脏改和未跟踪文件保持原样，未更新容器或部署。

## 2026-11-01 鹈鹕画廊接通同模型多轮结果

- 修复“横向画廊一个模型只显示一张”：`ListGallery` 从每模型单条 `DISTINCT ON` 改为按计划/分组/模型分区取最近保留轮次，遵循 `max_results` 且保存结果展示硬上限 20；每张成功卡使用自身结果 ID、作品时间及真实 `run_generation`，旧记录无 generation 时回退到记录顺序。保持按分组分页与授权、账号过滤和计划模型顺序，不返回 HTML。
- 运行中的未完成模型另补一张占位卡；本轮已完成模型不再误标“生成中”。仅最新失败/跳过及运行占位保留上次成功作品回退，旧失败卡不重复套用最新作品。
- 前端按具体结果/运行轮次生成唯一 key，旧作品放大按具体结果检查存续；多个 result_id=0 的运行卡独立重播。修复横向翻页延迟回调访问失效 `event.currentTarget` 的异常，加载占位保持 150px 最低预览高度，避免多轮懒加载时卡片塌缩。
- 后端使用现场 Go `E:/tools/go1.26.10/go` 和本轮独立 PostgreSQL `127.0.0.1:55493` 执行真实 SQL：多模型集成回归及 repository/service/handler 的 Pelican 定向测试均通过。测试包含 5/20 条、独立作品、稳定轮次、整组分页、失败回退、部分完成的运行计划、账号/权限、清理、停用和删除分组。测试实例结束后停止，未访问真实业务数据库。
- 前端鹈鹕组件 Vitest `108/108`、typecheck、目标 ESLint、生产构建及目标 diff 检查通过；构建输出为 `E:/codex-runtime/sub2api/pelican-multi-round-20261101/dist`，未覆盖仓库静态产物。真实 Edge 18 项检查通过，包含 1440px/390px、模型/状态筛选、横滚、旧轮次作品放大、刷新、明暗主题和侧栏，详情并发上限实测 3，无整页横向溢出或页面异常。
- 本轮预览为 `http://127.0.0.1:62104/pelican-tests`，当前源码 + GET-only 演示数据，服务 PID `94556`，包含两模型各五轮与二十轮上限演示。旧 `62100` 预览未改动，其旧 fixture 仍每模型一条；验收应使用新地址。浏览器 session `pelican-rounds-20261101`、daemon PID `30684`、独立 profile 已 close 并确认归零。证据与截图在 `E:/codex-runtime/sub2api/pelican-multi-round-20261101/`。
- 本轮未提交、推送、更新容器或部署；其他并行脏改保持原样。
- 后续卡片高度调整：轮次移至作品预览左上角，角标不拦截点击；下方保留模型/状态与时间/耗时两行，并收紧间距。浏览器实测普通卡信息区由 97.5px 降到 70.5px，整行卡片由 269px 降到 242px；明暗主题、390px 手机及角标点击放大检查通过。页面定向测试 34/34、typecheck 与目标 ESLint 通过；预览仍为 62104，证据在 `E:/codex-runtime/sub2api/pelican-round-badge-20261101/`。独立浏览器 session `pelican-round-badge-20261101`、daemon PID 97332 和 profile 已关闭并确认归零；未提交、推送或更新容器。

## 2026-11-01 鹈鹕分组展示优先级

- 管理页面设置增加“分组展示优先级”：可选多个分组、上移/下移、移除、恢复默认排序。配置复用 `pelican_test_settings.group_order`，保存后所有用户按各自权限统一查看；未选分组按原最新时间顺序排列。不使用当前页前端置顶或 localStorage。
- 后端排序在整组分页前执行，最终结果也维持优先级；不存在/无结果/无权分组不会被额外返回。兼容旧客户端省略字段保留，空数组清空；拒绝非正数、重复及超过1000项。无需迁移。
- 新增 `PelicanGroupOrderSettings.vue` 与组件测试、service排序测试，修改settings DTO、service、repository、原页面/API类型与对应回归。保留此前多轮结果和紧凑角标、其他并行脏改。
- 验证：Go 1.26.10 service/handler Pelican定向测试及独立PG55493 repository Pelican真实SQL回归通过，包含跨页排序、默认/未知ID/权限及账号筛选；前端113项/typecheck/目标ESLint/独立生产构建通过。PG实例结束后停止。
- 独立Edge浏览器13项检查通过，含保存/失败草稿/刷新留存/恢复默认、1440及390px明暗主题无整页溢出、作品放大。session `pelican-group-order-20261101`、daemon PID41588和独立profile已close且归属进程归零。
- 新预览 `http://127.0.0.1:62105/pelican-tests`，服务PID91772保持运行，当前源码+内存演示数据，仅演示设置可PUT，不连接真实后端。原62104仍在，旧fixture不支持排序保存。本轮证据 `E:/codex-runtime/sub2api/pelican-group-order-20261101/report.md`；未提交、推送、更新容器或部署。

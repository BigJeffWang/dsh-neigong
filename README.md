<div align="center">

<img src="docs/assets/logo.svg" alt="内功台 DSH Neigong" width="64" height="64" />

# 内功台（DSH Neigong）

**企业私有化 AI 智能体系统——接得进所有传统系统，搭得出各部门新应用**

*单 Go 二进制内网私有部署：一边零改源码接入现有 ERP、费控、CRM、Gitea、NocoDB 等存量系统，让传统业务原地长出 AI 工作台；一边通过对话与行业严选包，几分钟上线核票、比价、审片、值班排障等岗位新应用。数据不出内网，密钥零落地，写库必确认，算力可控费。*

<p>
  <strong>简体中文</strong> ·
  <a href="README.en.md">English</a> ·
  <a href="https://vibeinging.github.io/dsh-neigong/">项目官网</a> ·
  <a href="https://vibeinging.github.io/dsh-neigong/enterprise/">企业定制</a> ·
  <a href="https://neigong.mediaprogram.cn">在线体验站</a> ·
  <a href="https://market.neigong.mediaprogram.cn">严选市场</a> ·
  <a href="https://github.com/vibeinging/dsh-neigong/releases/latest">桌面端下载 (Mac / Win)</a> ·
  <a href="#桌面客户端样板间员工打开就能用">样板间实景</a> ·
  <a href="#接入原理6-个老接口如何-3-分钟长出-ai-工作台">接入原理</a> ·
  <a href="#安全体系数据出不去流程管得住">安全体系</a> ·
  <a href="#在线体验与三分钟内网部署">三分钟部署</a> ·
  <a href="#微信交流与反馈联系">微信交流</a>
</p>

<p>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-DSH%20Neigong%20(Apache--2.0%2B)-10A37F?style=flat-square&labelColor=171A19" alt="License: DSH Neigong Open Source License (Apache-2.0 with Additional Conditions)" height="20" /></a>
  <a href="platform/README.md"><img src="https://img.shields.io/badge/Server-Go%201.27%20%2B%20PostgreSQL-2B302E?style=flat-square&labelColor=171A19" alt="Server: Go 1.27 + PostgreSQL" height="20" /></a>
  <a href="agent/README.zh.md"><img src="https://img.shields.io/badge/Client-Desktop%20%2F%20Web%20%2F%20CLI-2B302E?style=flat-square&labelColor=171A19" alt="Client: Desktop / Web / CLI" height="20" /></a>
  <a href="platform/deploy/README.md"><img src="https://img.shields.io/badge/Deploy-Single%20Binary%20%2F%20Air--Gapped-10A37F?style=flat-square&labelColor=171A19" alt="Deploy: Single Binary & Air-Gapped" height="20" /></a>
  <a href="https://neigong.mediaprogram.cn"><img src="https://img.shields.io/badge/Live%20Demo-NocoDB%20%2B%20Gitea%201.22-0EA5E9?style=flat-square&labelColor=171A19" alt="Live Demo: NocoDB + Gitea 1.22" height="20" /></a>
  <a href="https://market.neigong.mediaprogram.cn"><img src="https://img.shields.io/badge/Curated%20Market-42%20Plugins%20%C2%B7%20Read--Only%20%2Fnpm%2F-10A37F?style=flat-square&labelColor=171A19" alt="Curated Market: 42 Plugins · Read-Only /npm/" height="20" /></a>
</p>

<br />

<img src="docs/assets/hero-demo.gif" alt="内功台双端 3D 协同实景演示：管理后台 MCP 网关托管国密 SM3 签名、body_lock 与写前二次确认卡，员工端依次运行 ERP 采购比价、财务差旅报销与销售 CRM 续约 AI 工作台" width="100%" />

<sub><b>双端协同实景演示</b>：后层 <code>platform/</code> 控制平面与 MCP 网关托管凭据、国密 SM3 签名、<code>body_lock</code> 数据隔离与写前确认锁；前层 <code>agent/</code> 员工桌面实时工作台直读本机 Excel / PDF 发票 / 会议纪要，实时联动传统业务系统。</sub>

</div>

---

## 快速体验：三条路径直达

<table>
  <tr>
    <td width="33%" valign="top">
      <strong>👀 10 秒在线体验（免注册）</strong><br /><br />
      直接打开 <a href="https://neigong.mediaprogram.cn"><strong>线上体验站</strong></a> 与 <a href="https://market.neigong.mediaprogram.cn"><strong>严选市场</strong></a>：<br />
      · 一键免密进入完整企业管理后台与 <code>⌘J</code> AI 助手<br />
      · 零改源码直连真实 <strong>NocoDB 采购多维库</strong> 与 <strong>Gitea 1.22 代码库</strong><br />
      · 体验端已绑定官方严选市场，支持多源 npm 策略预览
    </td>
    <td width="33%" valign="top">
      <strong>💻 桌面端实景体验（6 大工作台）</strong><br /><br />
      1. <a href="#2-下载桌面客户端macos--windows">下载预置体验版客户端</a>（Mac / Win）<br />
      2. <a href="#微信交流与反馈联系">扫码添加微信</a>（备注 <code>内功台</code>）获取体验口令<br />
      3. <strong>输入口令自动开通独立账号</strong>，解锁 6 大实景工作台与写前人工确认
    </td>
    <td width="33%" valign="top">
      <strong>🚀 30 秒内网私有部署</strong><br /><br />
      一行命令拉起 Docker Compose 或运行单文件 Go 二进制，默认零遥测、零外呼：<br />
      · 支持「1 个系统自带读写源 + 多个外部只读源」<br />
      · 可选一键追加 <a href="https://market.neigong.mediaprogram.cn">内功台严选市场</a>，或纯离线使用<br />
      <a href="#1-启动服务端管理后台与-mcp-网关">查看 Docker / 二进制 / 纯离线部署命令 →</a>
    </td>
  </tr>
</table>

---

## 桌面客户端样板间：员工打开就能用

区别于单一的 AI 聊天框，内功台员工桌面端直接提供**可定制 Bento 首页工作台**、侧边栏独立 **「企业应用」3×2 样板间中心** 与 **对话 + 实时数据看板 + 写前人工确认** 三位一体的岗位微应用（以下均为 `1440×900` 真机实采截图）：

### 1. 首页工作台（实时 KPI · 6 大样板间矩阵 · 业务台账 · 费用预算）

<img src="docs/assets/showroom-workbench-home.png" alt="内功台桌面端首页工作台：4 列实时 KPI、6 大企业应用样板间矩阵与 NocoDB 6 列采购库存预警表" width="100%" />

<sub><b>首屏总览</b>：顶部 4 列无截断 KPI 跨系统实时取数；中部 <code>企业应用样板间</code> 两段式卡片清晰标注真实接入系统（<code>NocoDB</code> / <code>Gitea 1.22</code> / <code>跨 5 系统</code> / <code>实时原库</code>）；下方全宽业务表、双系列柱状图与 <code>¥已用 / ¥5.00</code> 实时预算进度条自动贴合 12 列网格。</sub>

### 2. 侧边栏独立「企业应用」陈列页（3×2 样板间矩阵 · 卡片内一键发起）

<img src="docs/assets/showroom-apps-hub.png" alt="侧边栏企业应用样板间陈列页：3x2 平衡矩阵、分类筛选、真实系统徽章与一键指令" width="100%" />

### 3. 岗位级应用内工作台（AI 对话 + 表内检索 + 行详情抽屉 + 写前确认）

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>NocoDB 采购风控与补货决策台</strong><br />
      <sub>顶部状态栏实时显示 <code>余额 ¥4.97</code>；表内实时筛选 + 行详情抽屉内置 <code>三家比价</code> / <code>起草补货请购</code>；附 <code>跟进备忘</code> 零 Token 个人隔离表。</sub><br /><br />
      <img src="docs/assets/showroom-nocodb-workbench.png" alt="NocoDB 采购风控与补货决策台：实时预算余额、表内筛选与行详情抽屉" width="100%" />
    </td>
    <td width="50%" valign="top">
      <strong>Gitea 1.22 研发值班与变更排障台</strong><br />
      <sub>零改 Gitea 源码，服务端加密托管 PAT；全宽展示待评审 PR 与故障单，联动 NocoDB 报价数据跨系统排障并自动勾选 P0 值班 SOP 清单。</sub><br /><br />
      <img src="docs/assets/showroom-gitea-workbench.png" alt="Gitea 1.22 研发值班与变更排障台：全宽 PR 与故障工单表、跨系统排障与值班交接" width="100%" />
    </td>
  </tr>
</table>

### 4. 原生对话融合「智能问数台」（独立 `NeiGong-Data` × 标准 MCP 协同）

独立部署的开源智能问数与文档知识库平台 **NeiGong-Data** 通过标准 **Streamable HTTP MCP** 登记为内功台企业连接，配合官方内置应用插件 **`@dsh-neigong/data-app`**，直接融入内功台原生聊天页——不另起割裂窗口，密钥零落地，在对话流内即时呈现交互图表、只读 SQL 核验与制度原件出处，右侧栏同步展开数据地图与制度速查：

<img src="docs/assets/neigong-data-chat-hybrid.png" alt="内功台原生对话融合智能问数台：对话流内直接输出交互式柱状图、明细表导出、SQL 核验与制度引用，右侧栏同步展示数据地图与已核验业务指标" width="100%" />

<sub><b>原生对话 + 交互图表 + 右侧数据地图</b>：底部原生输入框内置 <code>● 智能问数</code> 胶囊，回复流内直接切换柱状/折线/饼图与明细表并导出 CSV，右侧栏展示授权物理表与已核验业务指标，一键发到左侧对话继续追问。</sub>

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>只读 SQL 原地核验 × 制度三路 RRF 溯源</strong><br />
      <sub>回复内一键展开只读 SQL（支持原地改 SQL 重跑）与制度原文条款；右侧栏「制度速查」实时执行混合检索并展示相关度得分条。</sub><br /><br />
      <img src="docs/assets/neigong-data-sql-knowledge.png" alt="内功台智能问数台：只读 SQL 原地核验、制度原件条款展开与右侧栏制度混合检索" width="100%" />
    </td>
    <td width="50%" valign="top">
      <strong>月度趋势折线图 × 字段级语义与脱敏地图</strong><br />
      <sub>对话流内自动识别时间维度渲染平滑折线趋势图；右侧「数据地图」按表展开字段中文释义与脱敏护栏策略，支持一键预览前 20 行。</sub><br /><br />
      <img src="docs/assets/neigong-data-trend-atlas.png" alt="内功台智能问数台：月度营收趋势折线图与右侧栏销售订单明细表字段语义展示" width="100%" />
    </td>
  </tr>
</table>

**线上体验站内置 6 大可跑通真实样板间：**

| 样板间应用 | 接入系统 | 核心演示能力 |
| --- | --- | --- |
| **采购风控与补货决策台** | `NocoDB 实时库` + 内置隔离表 | 低于安全线预警、三家供应商比价与 `+5%` 溢价红标拦截、写前人工确认落库请购单、零 Token `跟进备忘` |
| **研发值班与变更排障台** | `Gitea 1.22` + `NocoDB` + 内置隔离表 | 跨系统联查 P0 线上缺陷与 PR Diff、4 步值班 SOP 自动勾选、AI 排障看板同步、写前确认建研发工单 |
| **经营风控与合规驾驶舱** | **跨 5 系统并发联查** | 一键并发拉取采购、研发、差旅、ITSM 与 CRM 实时风险，自动生成高管早会经营简报并写入右侧看板 |
| **出差报销助手** | `差旅财务` | 结合差旅制度核对酒店/高铁超标项、标记异常单据并一键起草合规报销单 |
| **IT 服务台** | `ITSM 工单` | 常见 VPN / 账号 / 网络故障自助分步排障，未解决时写前确认直建 IT 工单 |
| **客户拜访简报** | `企业 CRM` | 监控 60 天高危续约客户，拜访前一键聚合历史合同、风险点与沟通话术 |

<details>
<summary><strong>展开查看更多桌面端实机截图（体验码 + 微信领码页 · 工作台预算与图表下半区 · 财务报销 · CRM · 能力中心）</strong></summary>

<br />

**专属体验码 + 微信扫码加群领码页（同步展示侧边栏 `企业应用` 新入口）**

<img src="docs/assets/showroom-trial-login.png" alt="桌面端专属体验码与微信扫码加群领码页" width="100%" />

<br />

**首页工作台下半区：CRM 高危续约表、近 6 月差旅柱状图、实时费用预算（`¥0.03 / ¥5.00`）与快捷任务**

<img src="docs/assets/showroom-workbench-budget.png" alt="首页工作台下半区：CRM 续约表、差旅柱状图、实时费用预算与快捷任务" width="100%" />

<br />

**财务与差旅报销稽核工作台**

<img src="website/assets/agent-expense-workbench.png" alt="财务与差旅报销稽核工作台原始界面" width="100%" />

<br />

**销售 CRM 客户拜访与 60 天续约风控工作台**

<img src="website/assets/agent-crm-workbench.png" alt="销售 CRM 客户拜访与 60 天续约风控工作台原始界面" width="100%" />

<br />

**员工端「能力中心」：仅展示当前岗位获批的微应用、技能与插件**

<img src="website/assets/agent-capability-center.png" alt="员工端企业能力中心原始界面" width="100%" />

</details>

---

## 为什么选择内功台？

> **为什么叫「内功台」？**  
> 多加一个独立聊天框解决不了企业的真实问题。公司真正运转的底盘，藏在那些散落各处、改不动也扔不掉的边角系统里——老 ERP、旧费控、CRM、无文档老客户端、员工本机表格和割裂的 IM。叫「内功台」，是因为我们不做浮在表面的外壳，而是把这些存量系统接进同一套受控 AI 底座，把权限、密钥、数据与流程从底层真正打通（详见 [VISION.md](VISION.md)）。

| 维度 | 传统外包二开定制 | 纯云端聊天 / Workflow 平台 | **内功台（DSH Neigong）** |
| --- | --- | --- | --- |
| **存量系统改造** | 动源码重做中台与前端，¥38 万起、3–12 个月 | 仅能调简单 Webhook，复杂鉴权仍需自研 | **零改老系统源码**：导入 OpenAPI / 样例即转译为 MCP 工具，原生支持国密 SM3 / AK-SK 签名 |
| **数据与写库安全** | 每套系统单独补权限与审批链路 | 常见共用高权凭据，数据出内网、写库难控 | **数据不出内网 · 密钥 0 落地**：`body_lock` + `ee_jwt` 硬锁部门边界，**写操作默认挂起经真人确认才落库** |
| **端侧本机融合** | 需另行开发维护桌面客户端 | 纯浏览器沙箱，碰不到员工本机表格与合同 | **推理在端侧**：直读本机 Excel / PDF / 源码 / 纪要，与企业系统实时数据融合并驱动右侧业务看板 |
| **新场景上线效率** | 需求排期长、跨环境升级脆弱 | 单一对话框，员工仍需回老系统手工录单 | **创造模式（人人可召唤的 AI 开发团队）**：纯对话自动路由看屏勘测、连接装配与 `.ent-app.json` 微应用新建/升级（附右侧实时交付物画布），3 分钟审核热推全员桌面 |
| **行业装机与安检** | 无统一生态，内网运维成本高 | 社区野插件鱼龙混杂，供应链隐患难控 | **4 套行业装机包 + 42 个安检验真插件** + `neigong-market`（[在线严选市场](https://market.neigong.mediaprogram.cn)）**L1/L2/L3 分级、系统自带读写源 + 多外部只读源、`.tar` 纯离线摆渡与账号费用预算控制** |

---

## 行业场景演示：不同公司装成不同 AI 系统

同一套内功台底座像操作系统一样按需装配，直击各行业最头疼的 **5 分钟真实痛点**（可在[在线交互官网](https://vibeinging.github.io/dsh-neigong/)按公司类型点播高清视频）：

| 公司类型 | 核心痛点 | 真实场景演示（高清 MP4） |
| --- | --- | --- |
| **传统制造 / 商贸企业（5 集）** | 老费控 / ERP / CRM 改不动，填单、验重、比价全靠手工 | [▶ 员工报销](website/assets/videos/promo-expense.mp4) · [▶ 财务稽核](website/assets/videos/promo-finance.mp4) · [▶ 采购 ERP](website/assets/videos/promo-erp.mp4) · [▶ 销售 CRM](website/assets/videos/promo-crm.mp4) · [▶ 高铁飞书](website/assets/videos/promo-im.mp4) |
| **视频 / MCN 内容公司** | 热点赶出片只剩 5 分钟，怕侵权图与误点公开发布 | [▶ 黄金档抢发前 5 分钟（19 步制片 + 识图生图 + 发前确认）](website/assets/videos/promo-video-mcn.mp4) |
| **软件与研发团队** | 封版前 5 分钟急修 P0，代码禁出内网、防 AI 盲改 | [▶ 封版前 5 分钟急修 P0（私网代码 + 逐块 Diff 审查）](website/assets/videos/promo-software.mp4) |
| **政企 / 金融纯离线集团** | 物理断网 + 2008 老客户端无 API，脱敏填报零泄密 | [▶ 断网老客户端报送（纯离线 `.tar` 摆渡 + 脱敏协同）](website/assets/videos/promo-gov-offline.mp4) |

---

## 官方开源行业与专业应用生态（独立仓库 · 纯标准 MCP 原生融合）

围绕内功台「**独立后端服务 + 标准 MCP 驱动原生应用插件（零端侧密钥）**」架构，[`neigong-ai`](https://github.com/neigong-ai) 开源组织同步沉淀了可独立运行、亦可一键上架内功台的垂直行业与专业系统：

| 行业 / 专业领域 | 独立开源仓库（Apache-2.0） | 内功台原生应用插件 | 核心能力与安全边界 |
| --- | --- | --- | --- |
| **人力资源（HR）** | **[neigong-ai/neigong-hr](https://github.com/neigong-ai/neigong-hr)** | **[`@dsh-neigong/hr-app`](https://github.com/neigong-ai/neigong-hr/tree/main/neigong-app)**<br>（单插件双角色自适应） | 独立人事主库、4 专题多知识库（`全员可见` vs `仅 HR 内部可见`）、PII 脱敏、写前人工审批台与 **13 工具双通道 HR MCP**；全员自动呈现**新人入职通关清单 + 制度问答 + 在线办事**，HR 部门自动解锁**经营驾驶舱 + 脱敏花名册 + 审批台** |
| **数据与知识库（BI / RAG）** | **[neigong-ai/neigong-data](https://github.com/neigong-ai/neigong-data)** | **[`@dsh-neigong/data-app`](platform/extensions/official/data-app/README.md)**<br>（智能问数台） | MDL/Vanna 只读 NL2SQL、6 级字段脱敏、多格式文档解析（PDF/Office 视觉页图 + 表格保留 + RRF 三路混合检索）与标准 Streamable HTTP MCP 发布 |

### 人力资源行业方案实景：[`NeiGong-HR`](https://github.com/neigong-ai/neigong-hr) × 内功台 `@dsh-neigong/hr-app`

> 同一个原生插件按当前员工在内功台获批的 MCP 令牌自动分身：无需记住外部网址、无需重复登录，支持 `/hr` 斜杠命令与右侧栏「HR 服务台」无缝协同。

| 全员 / 新员工视角（7 个安全 MCP 工具 · 自动隔离 HR 内部库与花名册） | HR 部门专属视角（13 个 MCP 工具 · 自动解锁驾驶舱、花名册与审批台） |
| :---: | :---: |
| ![内功台 HR 服务台 - 新人与全员视角](docs/assets/solutions/neigong-hr-app-employee.png) | ![内功台 HR 服务台 - HR 专属视角](docs/assets/solutions/neigong-hr-app-admin.png) |

### 智能问数与知识库底座实景：[`NeiGong-Data`](https://github.com/neigong-ai/neigong-data)

![NeiGong-Data 智能混合问数与文档页码溯源](docs/assets/solutions/neigong-data-hybrid.png)

> 👉 快速接入指南：进入 **[neigong-ai/neigong-hr](https://github.com/neigong-ai/neigong-hr)** 或 **[neigong-ai/neigong-data](https://github.com/neigong-ai/neigong-data)** 查看 Docker 一键部署、MCP 工具矩阵与内功台插件打包上架教程。

---

## 接入原理：6 个老接口如何 3 分钟长出 AI 工作台？

以 **传统 ERP 库存采购模块（外包报价 ¥38 万 / 3 个月）** 为例，内功台无需改动老系统一行代码，3 步完成 AI 化升级：

1. **服务端协议转译（`platform/`）**：导入现成 5 读 1 写 OpenAPI / 样例 → 自动转译为标准 MCP 工具 → `replay` 一键回放验通。
2. **三道服务端安全阀（密钥 0 落地）**：**国密 SM3 / Token 加密托管** + **`body_lock` & `ee_jwt` 硬锁部门边界** + **写前人工确认锁**（只读直通，写接口挂起等待真人确认）。
3. **创造模式 AI 开发团队（新建与升级零前端代码）**：纯对话意图路由，自动调度看屏勘测、MCP 老系统接口、本机文件规则与 `/v1` 模型网关，新建或升级无凭据 `.ent-app.json` 微应用并在右侧实时画布预览（支持 Dry-run 预检与热推全员桌面）。

<details>
<summary><strong>展开查看 6 个传统 ERP 接口 → MCP 工具 → 桌面工作台映射明细</strong></summary>

<br />

| 传统 ERP 接口 | 转译后的 MCP 工具 | 映射生成的桌面工作台模块 | 安全边界 |
| --- | --- | --- | --- |
| `GET /erp/low-stock` | `mcp__ee__erp_low_stock` | **低于安全库存物料表**（行内一键触发比价请购） | 只读直通 · 0 密钥落地 |
| `GET /erp/po-in-transit` | `mcp__ee__erp_po_in_transit` | **顶部 KPI 看板**（在途采购单 / 月度采购额） | 只读直通 · `body_lock` 隔离 |
| `GET /erp/price-history` | `mcp__ee__erp_price_history` | **近 6 个月采购额趋势图与历史均价基线** | 只读直通 · 国密 SM3 服务端签名 |
| `GET /erp/suppliers` | `mcp__ee__erp_suppliers` | **三家供应商比价与 `+5%` 溢价红标拦截** | 只读直通 · 规则自动核验 |
| `GET /erp/pr-status` | `mcp__ee__erp_pr_status` | **待比价请购进度卡片**（实时同步待办计数） | 只读直通 · 按员工权限过滤 |
| `POST /erp/pr-draft` | `mcp__ee__erp_pr_draft` | **AI 起草请购单（唯一写接口）** | **写前人工确认锁 · 真人点确认才写回 ERP** |

</details>

```mermaid
flowchart LR
    subgraph Upstream["企业存量系统与外部生态"]
        ERP["传统系统接口<br/>ERP · 费控 · CRM · NocoDB · Gitea<br/>(REST / OpenAPI / MCP)"]
        LLM["大模型上游<br/>私有化部署 / 商业 API<br/>(OpenAI 兼容)"]
        MKT["neigong-market 严选市场 (可选只读源)<br/>42 精选插件 · 4 行业包 · /npm/<br/>一键对接私有部署 · 零外呼离线摆渡"]
        IDP["组织身份与国内 IM<br/>飞书 · 钉钉 · 企业微信（0 公网端口）<br/>LDAP · OIDC · SCIM 2.0"]
    end

    subgraph Server["内功台服务端 platform/（单 Go 二进制 + PostgreSQL）"]
        MCP["企业连接与 MCP 网关 /mcp<br/>SM3/SHA256 签名 · 命名凭据托管<br/>body_lock 锁权 · ee_jwt · 写前确认锁"]
        GW["统一模型网关 /v1<br/>多上游故障转移 · Token & 费用硬上限"]
        HUB["应用商城与多源 npm 私服<br/>系统自带读写源 + 多外部只读源<br/>.ent-app.json 预检 · L2/L3 扫描 · 审核队列"]
        AIA["AI 管理助手 ⌘J & 全链路审计<br/>对话运维 · 人工确认卡 · 只增不改日志<br/>多级部门 RBAC · 模拟任职预演"]
    end

    subgraph Client["员工端 AI 工作台 agent/（Desktop / Web / CLI）"]
        HOME["首页 Bento 工作台 & 企业应用样板间<br/>跨系统 KPI · 业务表 · 实时费用余额"]
        APP["岗位级 AI 微应用<br/>中：端侧对话与本机文件融合<br/>右：实时业务看板 · 行详情抽屉 · 写前确认"]
    end

    ERP --> MCP
    LLM --> GW
    MKT --> HUB
    IDP --> AIA

    MCP --> HOME
    MCP --> APP
    GW --> APP
    HUB --> HOME
    AIA -.->|"策略与审计"| MCP
    AIA -.->|"按岗下发"| HUB
```

---

## 安全体系：数据出不去，流程管得住

将企业最关注的**「机密外泄」**、**「越权查数」**与**「AI 幻觉误写库」**锁死在服务端架构底层：

| 防线维度 | 安全机制 | 架构级落地 |
| --- | --- | --- |
| **数据安全**<br>*(不出内网 · 密钥 0 落地)* | **1. 纯内网私有部署 / 支持物理断网** | 单 Go 二进制或 Docker 运行在自有机房，默认零遥测、零外连；发票、报价与源码绝不发公网 AI |
| | **2. 服务端密钥托管（国密 SM3）与出站防 SSRF** | ERP / NocoDB / Gitea 等 Token 与 AK/SK、SM3/SHA256 签名全锁服务端网关，内置 `netguard` 防护内网 SSRF，员工电脑零密钥落地 |
| | **3. 硬隔离权限边界（`body_lock` + `ee_jwt`）** | 转发前服务端强制注入员工与部门身份，AI 无法跨部门查数，也不能篡改申请人字段 |
| | **4. 零公网端口 IM 长连接** | 飞书长连接、钉钉 Stream、企业微信智能机器人全部内网主动外连 WebSocket，防火墙零入站口 |
| **流程与成本安全**<br>*(写前确认 · 算力可控)* | **5. 读写分离 + 写前人工二次确认** | 查数自动提效；提报销、起草请购、改代码、建工单等写操作默认挂起，真人点击确认卡才落库 |
| | **6. 多维功能开关、一级权限下放与上架预演** | 黑白名单管控 `creative.use` / `registry.publish`，支持一级下放给部门/项目负责人在客户端内免进重后台自助审批（调岗自动收权）；微应用上架走审核队列并支持「模拟目标任职」预演 |
| | **7. 插件供应链 L1/L2/L3 静态安检与多源隔离** | 严选 **42 个 SHA-256 锁定插件**（含服务端内嵌 L3 `@dsh-neigong/legacy-probe` 与 MIT 开源加固 `@dsh-neigong/remote-ssh`）；系统自带读写源与多外部只读源隔离，命中 403 吊销不穿透，支持 `.tar` 纯离线摆渡 |
| | **8. 只增不改审计 + Token/费用双限额** | 对话、MCP 调用、写确认 SHA-256 与热离职拦截全程不可篡改；支持账号级 Token 与人民币费用硬上限 |

<img src="docs/assets/stage-connections.png" alt="企业连接与 MCP 协议网关：OpenAPI / MCP 转译、国密 SM3 托管与 body_lock 锁权" width="100%" />

---

## 企业控制平面：上线后管得住

管理后台围绕 **组织与按岗分发**、**严选市场与供应链安检**、**连接 / 控费 / 全链路审计** 提供一体化治理面板（内置受控 `⌘J` AI 管理助手）：

- **多维功能权限与一级下放**：企业级黑白名单管控「创造模式」与「发布能力」，支持将指定部门或项目组的开通审批权**一级下放**给团队负责人在桌面客户端内直接管理（免登录重后台，负责人在组织架构内调岗或卸任时自动收权）；配合应用审核队列与「模拟目标任职」预演员工真实可见视图。
- **内网桌面端分发与 30 天版本看板**：管理员可通过 `./dsh-neigong agent push` 推送内网客户端更新（支持提醒/自动下载 + SHA-512 校验）并在管理后台查看 30 天活跃设备版本分布；自动识别同机接入的原版 `DSH` 客户端并隔离不误推。
- **内功台严选市场（[在线严选市场](https://market.neigong.mediaprogram.cn) · [`neigong-market/`](neigong-market/README.md)）**：针对社区公共目录 7,424+ 包鱼龙混杂的现状，严选 **42 个安检验真插件**（2 个 L3 官方内嵌包 `@dsh-neigong/legacy-probe` 与 MIT 开源加固的 `@dsh-neigong/remote-ssh`、7 个 `@deepseek-ai/*` 原厂包、33 个社区严选 L2 包）+ **4 套行业装机包 / 5 套微应用模板 / 6 套企业技能**。私有部署端内置 **1 个系统自带读写源**（托管内部发布，永不外泄）并支持配置**多个外部只读源**（如 `market.neigong.mediaprogram.cn/npm`、企业 Nexus、Artifactory、`npmmirror`），从严选市场点击「一键对接到私有部署」仅会追加为外部只读源，互不覆盖；也随时支持零外呼 `.tar` 离线摆渡。

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>应用商城治理、模拟任职与 <code>⌘J</code> AI 助手</strong><br /><br />
      <img src="docs/assets/stage-governance.png" alt="应用商城权限治理、模拟目标任职可见范围预演与 ⌘J AI 管理助手" width="100%" />
    </td>
    <td width="50%" valign="top">
      <strong>严选市场（42 精选插件 · 4 行业包 · 多源只读对接）</strong><br /><br />
      <img src="docs/assets/stage-dsh-market.png" alt="内功台严选市场：42 个精选安检插件、4 套行业装机包、多外部只读源对接与纯离线摆渡" width="100%" />
    </td>
  </tr>
</table>

<details>
<summary><strong>展开查看管理后台与端内治理 11 张高清实景（功能开关 · 一级下放 · 端内团队权限 · 应用商城 · 审核队列 · 严选安检 · Token 月报 · 审计日志 · 企业连接 · 多级部门 · 零公网 IM）</strong></summary>

<br />

| 模块 | 实景截图 |
| --- | --- |
| **可控功能开关与多维授权** | <img src="website/assets/console-feature-permissions.png" alt="管理后台可控功能开关与黑白名单多维授权" width="100%" /> |
| **一级权限下放管理** | <img src="website/assets/console-scoped-delegation.png" alt="管理后台一级权限下放与调岗自动收权" width="100%" /> |
| **桌面端内「团队权限管理」** | <img src="website/assets/agent-team-permissions.png" alt="桌面客户端内团队权限管理矩阵，免进重后台直接审批开通" width="100%" /> |
| **应用商城管理与模拟任职** | <img src="website/assets/console-apps-market.png" alt="管理后台应用商城管理与模拟目标任职预演" width="100%" /> |
| **部门应用审核队列** | <img src="website/assets/console-review.png" alt="管理后台部门应用审核队列与共享范围设置" width="100%" /> |
| **严选市场 L2/L3 安检** | <img src="website/assets/console-dsh-market-import.png" alt="管理后台内功台严选市场" width="100%" /> |
| **模型用量与月度报告** | <img src="website/assets/console-model-usage.png" alt="管理后台模型用量统计与月度报告" width="100%" /> |
| **只增不改操作与对话审计** | <img src="website/assets/console-audit-logs.png" alt="管理后台操作审计与 AI 对话审计日志" width="100%" /> |
| **企业连接与 MCP 网关** | <img src="website/assets/console-connections.png" alt="管理后台企业连接与 MCP 网关" width="100%" /> |
| **多级部门与主兼岗管理** | <img src="website/assets/console-departments.png" alt="管理后台多级部门架构与交接记录" width="100%" /> |
| **飞书 / 钉钉 / 企微长连接** | <img src="website/assets/console-im-channels.png" alt="管理后台零公网长连接 IM 机器人接入" width="100%" /> |

</details>

---

## 真实老系统兼容与高强度并发红队实测

除线上实时对接的 NocoDB 与 Gitea 1.22 外，我们针对**零修改官方开源老系统容器**与**高保真靶场**完成了两轮多角色并发红队压测，完整指标与复现脚本见 [**2026-12-03 实测与红队报告**](docs/reports/2026-12-03_real-scenario-stress-test.md)：

| 实测靶场 | 对接机制 | 关键量化结果 | 复现与组件 |
| --- | --- | --- | --- |
| **[Redmine 6](integrations/redmine/README.md)**（官方容器） | 0 行改源码；`ee_jwt` → `X-Redmine-Switch-User` + 个人 Key | 5 角色私有工单 IDOR **100% `403`**、离职 **`401`**、写确认按真实员工落库 | ✅ **12/12** · [`redmine-adapter`](platform/extensions/official/redmine-adapter) |
| **[Gitea 1.22](integrations/gitea/README.md)**（官方容器） | 0 行改源码；入向 OIDC + 出向 `ee_jwt` → `Sudo` / 个人 PAT | 私有仓严格隔离；`../../etc/passwd` 与 `%2e%2e%2f` 路径穿越在**弹确认卡前即刻拦截** | ✅ **10/10** · [`legacy-http-proxy`](platform/extensions/official/legacy-http-proxy) |
| **动态签名费控 ERP** | `HMAC-SHA256` / 国密 `SM3` + 双重 `body_lock` + SSE | 15 路并发篡改 **0 跨部门泄漏**；20 路并发写去重 = 1 卡、10 路重放严格 `1/10` 执行；500KB 报文 13ms 截断 | 声明式 OpenAPI + 写前确认网关 |
| **RS256 `ee_jwt` HR 系统** | 上游拉取 `/.well-known/jwks.json` 实时验签 | 12 路并发 **0 串号**；伪造 RSA / `alg:none` / HS256 混淆全 `401`；密钥热轮换零中断 | 内置 JWKS 签发与轮换 |
| **无文档老 OA 探针** | 只读抓包脱敏 + 双层逆向工具封禁 | **5.62MB / 2,000 条极端 HAR 81.65ms 全脱敏**；`realpathSync` 阻断软链逃逸 | ✅ **21/21** · [`@dsh-neigong/legacy-probe`](platform/extensions/official/legacy-probe) |
| **并发额度 / 热离职 / 私服红队** | 在途 Token 预占回滚 + 离职秒吊销 + 14 向量 Tarball 安检 | 30 路并发冲限额 **0 超额**；热离职 **2.6–4.6ms 全接口 `401`**；Tar-Slip / Gzip 炸弹 / 伪装密钥 **14/14 拦截** | [完整实测报告](docs/reports/2026-12-03_real-scenario-stress-test.md) |

<details>
<summary><strong>展开查看红队实测真机截图（多老系统统一接入 · 热离职与写确认审计 · 私服恶意包拦截 · 暗色 IM 分屏）</strong></summary>

<br />

<img src="docs/assets/qa-connections-real-systems.png" alt="管理后台多老系统真实接入与 ee_jwt JWKS 签名密钥管理" width="100%" />

<br />

<img src="docs/assets/qa-audit-unified-mcp.png" alt="管理后台统一审计日志：热离职秒拒归属、MCP 工具拒调与写前确认留痕" width="100%" />

<br />

<img src="docs/assets/qa-review-supply-chain.png" alt="管理后台应用审核队列：拦截含安装脚本与伪装密钥的供应链恶意包" width="100%" />

<br />

<img src="docs/assets/qa-im-dark-assistant.png" alt="管理后台暗色模式 IM 渠道页与展开 AI 助手侧栏分屏实测" width="100%" />

</details>

更多 5 种通用 Adapter 对接范式，见 [真实老系统兼容中心](integrations/README.md) 与 [官方扩展目录](platform/extensions/README.md)。

---

## 在线体验与三分钟内网部署

### 0. 先体验公开样板站（无需部署）

- **在线门户与管理后台**：访问 **[https://neigong.mediaprogram.cn](https://neigong.mediaprogram.cn)**，无需注册即可一键进入企业管理后台（含 `⌘J` 管理助手）、真实 **NocoDB 企业业务台**（`/demo-nocodb/`）与 **Gitea 1.22 研发代码库**（`/demo-gitea/xinghe-dev/erp-procurement-service`）。
- **完整桌面端 AI 实景体验**：下载下方 **「预置体验版」** 桌面客户端，扫码添加微信（备注 `内功台`）获取体验口令，输入后**自动为当前设备开通独立体验账号**，即刻体验 6 大真实工作台与写前人工确认全流程。

### 1. 启动服务端（管理后台与 MCP 网关）

默认不预设任何外部云端地址，遥测默认关闭，完整私有化可控。

**方式 A · Docker Compose 预构建镜像（推荐 · 30 秒启动，支持 `linux/amd64` & `linux/arm64`）**

```bash
curl -fsSL https://github.com/vibeinging/dsh-neigong/releases/latest/download/dsh-neigong-deploy-compose.tar.gz | tar xz
cd dsh-neigong-deploy && ./install.sh pg
```

启动后打开 `http://localhost:8080`，使用终端打印的 `admin` 随机密码登录即可配置私有模型、传统系统接口、行业装机包与组织架构。

**方式 B · 预编译单文件 Go 二进制（零运行时依赖 · 适配纯离线内网 / systemd）**

从 [GitHub Releases](https://github.com/vibeinging/dsh-neigong/releases/latest) 下载对应架构二进制（附 `SHA256SUMS.txt`）：

```bash
curl -fsSL https://github.com/vibeinging/dsh-neigong/releases/latest/download/dsh-neigong-linux-amd64.tar.gz | tar xz
export DSH_NEIGONG_DSN='postgres://dsh_ent:password@127.0.0.1:5432/dsh_ent?sslmode=disable'
export DSH_NEIGONG_SECRET_KEY="$(openssl rand -base64 32)"
./dsh-neigong
```

单文件内嵌 Web 管理台与企业连接插件。更多部署方式（外部 PG / systemd / 离线包）见 [platform/deploy/README.md](platform/deploy/README.md)。

### 2. 下载桌面客户端（macOS / Windows）

| 平台 | 架构 | ✨ 预置体验版（体验码直连 6 大样板间） | 🏢 纯净企业标准版（自部署专用） |
| --- | --- | --- | --- |
| **macOS** | Apple Silicon (M1–M4) | [DSH-Neigong-Demo-mac-arm64.dmg](https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-mac-arm64.dmg) | [DSH-Neigong-mac-arm64.dmg](https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-mac-arm64.dmg) |
| **macOS** | Intel (x86_64) | [DSH-Neigong-Demo-mac-x64.dmg](https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-mac-x64.dmg) | [DSH-Neigong-mac-x64.dmg](https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-mac-x64.dmg) |
| **Windows** | x64 安装程序 | [DSH-Neigong-Demo-win-x64-setup.exe](https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-win-x64-setup.exe) | [DSH-Neigong-win-x64-setup.exe](https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-win-x64-setup.exe) |

- **✨ 预置体验版**：已内置体验站地址 `https://neigong.mediaprogram.cn`，打开即见专属体验码输入框与加群领码二维码，验证后直达新版首页工作台与 6 大实景样板间；随时可退出并切换至企业自部署服务端。
- **🏢 纯净企业标准版**：零外部预设，首次启动由员工填写贵司内网地址或通过下方 `setup.sh` 接入。
- **🛡️ 与原版 DSH 同机零冲突并存**：`DSH-Neigong` 使用独立运行目录 `~/.dsh-neigong`（`DSH_NEIGONG_HOME`）、专属包名 `dsh-neigong` 与协议 `dsh-neigong://`，员工已装原版 `DeepSeek Harness`（`~/.dsh`）时双端互不干扰；管理员可通过 `./dsh-neigong agent push` 推送内网桌面端更新并在后台查看 30 天版本分布。

> **社区未公证构建首次打开提示**：macOS 若提示无法验证开发者，请右键应用选「打开」（或运行 `xattr -cr /Applications/DSH-Neigong.app`）；Windows 若遇 SmartScreen，点击「更多信息 → 仍要运行」。

### 3. 一条命令接入自部署内网服务端

```bash
curl -sSL http://<server>/setup.sh | sh
```

自动完成设备码绑定、模型网关、MCP 连接与私服插件索引配置，员工电脑**零密钥落地**。也可在桌面端登录页点击「修改企业服务器地址」或通过 `ENT_SERVER_URL=http://<server>` 指定，详见 [配置说明](agent/docs/open-source-configuration.zh.md)。

<details>
<summary><strong>从源码本地构建（服务端 &amp; 客户端）</strong></summary>

- **服务端**（Go 1.27 + Node 22 + corepack pnpm）：
  ```bash
  cd platform
  make build          # 构建前端 + 校验内嵌插件 + 单文件二进制 dist/dsh-neigong
  ```
- **客户端**（Node ≥ 24.9 + pnpm 11.x）：
  ```bash
  cd agent
  pnpm install
  pnpm run build      # 完整编译宿主、客户端、桌面包与 Web 资源
  ```
- 打包桌面端安装包时需显式设置更新源 `AGENT_DOWNLOAD_ORIGIN`，详见 [agent/README.zh.md](agent/README.zh.md)。

</details>

---

## 仓库结构与文档索引

| 目录 / 文档 | 定位 | 技术栈 / 说明 | 许可证 |
| --- | --- | --- | --- |
| **[结构化文档总目录（01–10）](docs/README.md)** | 全生态唯一事实源与编号文档导航 | 涵盖产品定位、控制平面、外部系统集成、插件与路线图 | — |
| **[外部系统统一入口集成范式](docs/05-外部系统统一入口集成范式.md)** | L1 / L2 / L3 外部系统接入内功台标准规范 | 无 Agent 老系统 / 自带模型垂直系统 / 外部 Agent 接入与 `ee_jwt` 保权 | — |
| [platform/](platform/README.md) | 企业级 AI 控制平面（单二进制 + 内嵌管理台） | Go 1.27、React 19、Tailwind 4、PostgreSQL | [DSH Neigong (Apache-2.0+)](platform/LICENSE) |
| [agent/](agent/README.zh.md) | 员工端桌面 / Web / CLI Agent（端侧推理执行） | TypeScript、Node ≥ 24.9、Electron、Python SDK | [MIT（上游）](agent/LICENSE) / [DSH Neigong](LICENSE) |
| [neigong-market/](neigong-market/README.md) | 内功台严选市场（42 严选插件 · 4 行业包 · [在线站点](https://market.neigong.mediaprogram.cn)） | 只读 `/npm/` 协议、Format-1 `index.json`、SHA-256 报告 | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [integrations/](integrations/README.md) | 真实老系统保权验证中心（Redmine 6 · Gitea 1.22） | Docker Compose + 一键端到端保权脚本（`verify.mjs`） | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [压测与红队实测报告](docs/reports/2026-12-03_real-scenario-stress-test.md) | 6 大真实老系统与并发红队实测全记录 | 动态签名、RS256 `ee_jwt`、30 路并发与 `legacy-probe` | — |
| [website/index.html](website/index.html) | 项目官网（3D 交互展台 + 8 集视频 · [在线访问](https://vibeinging.github.io/dsh-neigong/)） | 纯静态零外链 HTML/CSS/JS | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [deck/index.html](deck/index.html) | 产品汇报 Deck（13 页决策者视角 · 附 [PDF 版](deck/dsh-neigong-deck.pdf)） | 纯静态 HTML 幻灯片 | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [产品愿景](VISION.md) | 架构理念与演进方向 | 推理在端侧，治理在服务端 | — |
| [部署指南](platform/deploy/README.md) | Docker / systemd / 纯离线交付 | 单文件二进制与内网部署说明 | — |
| [权限与访问控制](platform/docs/access-control.md) | 企业 RBAC、组织任职与双轨审核 | 多级部门、项目组、可见性预演 | — |
| [跨系统身份枢纽与保权指南](platform/docs/identity-federation.md) | 多身份源、SCIM 2.0、外部映射与转岗收权 | Fail-Closed 映射、工具部门限定 | — |
| [微应用工作台规范](platform/docs/workbench-panels.md) | 老系统数据面板与 AI 协同设计 | KPI、表格筛选/抽屉、看板、内置表表单 | — |
| [插件与扩展协议](platform/docs/plugins.md) | 声明式/服务扩展、凭据托管与插件治理 | OpenAPI、OAuth、命名凭据、依赖检查 | — |
| [国内 IM 零公网接入](platform/docs/im-channels.md) | 飞书长连接 / 钉钉 Stream / 企业微信智能机器人 | 零公网 IP、员工自绑定与写确认卡 | — |
| [飞书与目录集成](platform/docs/feishu.md) | 飞书 SSO、通讯录同步与审批卡片 | 同步支持 LDAP / OIDC | — |

---

## 微信交流与反馈联系

如需获取桌面端体验口令，或沟通产品建议、Bug 反馈、私有化部署与企业 POC 定制交付，欢迎直接添加微信并备注 `内功台`（也可在 [GitHub Discussions](https://github.com/vibeinging/dsh-neigong/discussions) / [Issues](https://github.com/vibeinging/dsh-neigong/issues) 留言，或访问 [企业定制页](https://vibeinging.github.io/dsh-neigong/enterprise/)）：

<table>
  <tr>
    <td align="center" width="320">
      <img src="docs/assets/wechat-contact-qr.png" alt="作者微信二维码（体验口令、产品反馈与企业定制）" width="180" /><br />
      <b>添加微信（体验口令 · 反馈 · 商务与 POC）</b><br />
      <sub>备注 <code>内功台</code> 领取桌面端体验口令、反馈问题或对接企业私有化交付</sub>
    </td>
  </tr>
</table>

---

## 开源协议与致谢

- **隐私默认安全**：默认不连接外部云端或预设企业服务器，遥测与外部反馈默认关闭（仅在显式配置后启用）；安全漏洞上报与生产加固见 [SECURITY.md](SECURITY.md)，贡献规范见 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 本项目整体（含根目录、`platform/`、`neigong-market/`、`integrations/`、官方扩展及企业集成层）采用 [DSH Neigong Open Source License](LICENSE)（基于 Apache-2.0 附加商业限制条款）：**个人与企业内部自用完全免费**，且不传染企业自研扩展与微应用；未经书面商业授权，禁止对外提供商业多租户 / SaaS 代托管服务，以及去除/替换版权与「内功台 / DSH Neigong」品牌标识进行白标贴牌或换皮转售。
- 上游开源合规归属：`agent/` 上游基础代码保留 [MIT 许可证](agent/LICENSE) 与 [第三方声明](agent/THIRD_PARTY_NOTICES.md)；`platform/` 上游 `dsh-ee` 基础归属与修改说明保留于 [platform/NOTICE](platform/NOTICE)。
- 感谢 [DSH（DeepSeek Harness）](https://github.com/deepseek-ai/deepseek-harness) 提供客户端基础与插件生态，感谢 [dsh-ee](https://github.com/hikariming/dsh-ee) 提供企业服务端实现基础。各目录保留上游许可证、版权声明及第三方依赖说明。本项目独立维护，与上游作者无隶属或背书关系。

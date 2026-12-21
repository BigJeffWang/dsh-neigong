# 真实开源老系统兼容与保权验证中心（Verified Legacy Integrations）

本目录是内功台（DSH Neigong）的**实战案例与自动化保权验证层**，与 [`platform/extensions/official/`](../platform/extensions/official/) 中的可复用 **Adapter 范式层** 配套使用：

- **Adapter 层（技术基建，按对接范式沉淀）**：抽象出 `ee_jwt` 验签、`legacy-http-proxy` 透明代理、MCP 服务扩展、`user_secret`/`oauth` 按人凭据、端侧 Cookie 复用等可复用积木；
- **案例验证层（本目录，按真实开源系统交付）**：直接拉起**未经任何源码修改的官方开源系统容器**，用真实账号、真实组织架构、真实权限边界跑通端到端测试脚本（`verify.mjs`），用可复现的数据证明“对接得通、权限保得住、离职即失效”。

> 与内置「星河科技 Demo」的定位区分：内置 Demo 用于零依赖 3 分钟体验 UI 与工作台；本目录用于向架构师、CTO 与安全团队交付**真实生产级集成模板与保权证据**。

---

## 一、12 项老系统 AI 化保权验证基线

评估一个老系统是否“真接稳、真保权”，看这 12 项实测指标（覆盖身份对齐、数据隔离、写安全三个维度）：

| 维度 | 编号 | 验证项 | 为什么关键 |
|---|---|---|---|
| **身份对齐** | **01** | 异名显式映射对齐（`user_map`） | 解决“飞书/SSO 用户名 ≠ 老系统工号/账号” |
| | **02** | 唯一企业邮箱/工号自动对齐 | 降低批量接入时的映射表维护成本，多匹配直接拒权 |
| | **03** | 未映射幽灵账号 Fail-Closed | 内功台有账号但老系统无此人时，绝不降级成默认/共享账号 |
| | **04** | 老系统已锁定/离职账号零延迟拒权 | 即使内功台会话尚未过期，老系统侧一锁权立刻阻断 |
| **数据与角色保权** | **05** | 私有项目 / 部门 / 组织横向隔离 | 研发、财务、审计各看各的私有空间 |
| | **06** | 同项目行级私密数据隔离 | 同一协作项目下，同事之间互不可见各自私密单据 |
| | **07** | IDOR 直查编号越权拦截 | 大模型直接按 ID 猜编号查询越权资源时，源系统原生 403/404 拦下 |
| | **08** | 只读角色写越权拦截（双层交集） | 即使内功台放开写工具，老系统只读角色仍原生拒写 |
| **写安全与合规** | **09** | 服务端写前二次确认（防他人代批 / 防重放） | 拦截模型幻觉误操作，同意一次仅可执行一次 |
| | **10** | 写操作真实员工归属（非管理员代签） | 老系统留痕作者为操作员工本人，不破坏审批流与审计 |
| | **11** | 敏感字段 / 凭据脱敏与高危接口封禁 | 屏蔽如 Redmine `api_key` 返回、Gitea PAT 签发接口 |
| | **12** | 普通员工个人凭据自助闭环（`/credentials/:id`） | 支持零管理员密钥的 `user_secret` 模式，仅在服务端加密托管 |

---

## 二、真实开源老系统兼容矩阵

| 开源老系统 | 代表的企业存量系统 | 老系统源码改动 | 实测对齐与保权链路 | 可复用 Adapter | 一键验证结果 |
|---|---|---|---|---|---|
| **[Redmine 6](./redmine/README.md)** | 传统工单 / OA / 项目管理 | **0 行** | ① MCP 服务扩展（`ee_jwt` → 三级对齐 → `X-Redmine-Switch-User`）<br/>② 个人 API Key（`user_secret`）<br/>③ OpenAPI + `ee_jwt` 透明代理 | [`redmine-adapter`](../platform/extensions/official/redmine-adapter)<br/>[`legacy-http-proxy`](../platform/extensions/official/legacy-http-proxy) | ✅ **12/12 通过**<br/>（`node integrations/redmine/verify.mjs`） |
| **[Gitea 1.22](./gitea/README.md)** | 研发协作 / 代码与任务系统 | **0 行** | ① **入向**：Gitea 原生 OIDC IdP 登录配置验通<br/>② **出向**：OpenAPI + `ee_jwt` → `Sudo` 切人代理<br/>③ 个人 PAT（`user_secret`）直连 | [`legacy-http-proxy`](../platform/extensions/official/legacy-http-proxy)<br/>（`-lookup-mode=gitea`） | ✅ **10/10 通过**<br/>（`node integrations/gitea/verify.mjs`） |
| **RuoYi（若依）** *(规划中)* | 国内政企主流 Java / Spring Boot 自研系统 | ~80 行 Spring Filter | `ee_jwt` 验签还原 Spring Security `LoginUser`，无缝继承 5 级 `@DataScope` | [`ee-jwt-adapter`](../platform/extensions/official/ee-jwt-adapter) | ⏳ 待补充 |
| **[EspoCRM 9](./espocrm/README.md)** | 开源企业 CRM（客户 / 商机） | **0 行** | ① OpenAPI + `ee_jwt` → 动态注入员工 API User `X-Api-Key` 代理<br/>② 个人 `X-Api-Key`（`user_secret`）直连 | [`legacy-http-proxy`](../platform/extensions/official/legacy-http-proxy)<br/>（`-lookup-mode=espocrm`） | ✅ **12/12 通过**<br/>（`node integrations/espocrm/verify.mjs`） |

---

## 三、5 种通用 Adapter 对接范式速查

| 范式 | 适用老系统形态 | 核心机制 | 对应目录 |
|---|---|---|---|
| **范式 A：零代码直连 + 网关锁权** | 已有 REST/OpenAPI + 服务级 AK/SK | 国密 SM3 / HMAC-SHA256 签名模板 + `body_lock` | 平台内置（[`platform/server/internal/sign`](../platform/server/internal/sign) / [`platform/server/internal/api/upstream.go`](../platform/server/internal/api/upstream.go)） |
| **范式 B：通用透明鉴权代理** | 支持代理切换头（`X-Redmine-Switch-User`、`Sudo`、`X-Legacy-User`）的 REST 系统 | 验签 `ee_jwt` → 身份对齐与在职核验 → 洗头注入切换头 | [`official/legacy-http-proxy`](../platform/extensions/official/legacy-http-proxy) |
| **范式 C：老系统内嵌 `ee_jwt` Filter** | 自研 Go / Java / Python / Node 系统 | 约 100 行中间件验 JWKS，还原原生安全上下文或 PG RLS | [`official/ee-jwt-adapter`](../platform/extensions/official/ee-jwt-adapter) |
| **范式 D：MCP 服务扩展** | 需多步接口编排、语义转译或自定义 OAuth 钩子 | `sdk-go` 自动验签 `ee_jwt` + 托管共享/个人凭据 | [`official/redmine-adapter`](../platform/extensions/official/redmine-adapter) |
| **范式 E：端侧 Cookie 复用** | 完全无 API、仅在内网浏览器登录的古董 Web 系统 | 员工本机 `webSignIn` 登录一次保存 Cookie + `/api/local/confirm` | [`official/legacy-local`](../platform/extensions/official/legacy-local) |

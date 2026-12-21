# 内功台（DSH-NeiGong）文档总目录

本目录为 **`neigong-ai/dsh-neigong`** 及整个 **`neigong-ai`** 开源生态的统一文档导航，按标准编号组织产品定位、平台架构、安全保权、**外部系统统一入口集成范式**、插件开发、部署测试与历史归档，确保后续产品迭代与多 Agent 协作不丢上下文。

## 统一目录树

```text
DSH-NEIGONG/docs/
├── 01-项目概览与定位.md                # 企业唯一 AI 统一入口定位、设计哲学与边界
├── 02-整体架构与生态矩阵.md            # 控制平面 + 端侧推理 + 独立垂直生态（NeiGong-Data / NeiGong-HR）
├── 03-核心机制与安全保权               # → platform/docs/ (access-control / ee-jwt / identity-federation / design)
├── 04-客户端与工作台能力               # → platform/docs/ (agent-connect-product / workbench-panels / dsh-plugin-ui)
├── 05-外部系统统一入口集成范式.md       # ⭐ L1 无 Agent / L2 自带模型垂直系统 / L3 外部强 Agent 接入标准
├── 06-插件与扩展开发                   # → platform/docs/ (plugins / plugin-authors / extension-protocol / capability-hub)
├── 07-部署、分发与运维                 # → platform/docs/ (distribution / pg-migration / feishu / im-channels)
├── 08-测试、压测与真机验收             # → testing/agent-desktop-qa.md · integrations/README.md · reports/
├── 09-未来规划                         # → 02-整体架构与生态矩阵.md · GitHub Issues
└── 10-历史分析、调研与归档             # → analysis/ · plans/ · reports/ · research/
```

---

## 一级栏目索引

### 01 · 项目概览与定位
- [01-项目概览与定位.md](./01-项目概览与定位.md) — 「企业唯一 AI 统一入口」核心定位与产品边界
- [VISION.md](../VISION.md) — 内功台产品理念与数据主权原则

### 02 · 整体架构与生态矩阵
- [02-整体架构与生态矩阵.md](./02-整体架构与生态矩阵.md) — 服务端控制平面 + 端侧桌面 Agent + 独立行业开源矩阵（`NeiGong-HR` / `NeiGong-Data`）
- [platform/docs/design.md](../platform/docs/design.md) — 平台控制平面总体设计

### 03 · 安全、身份与保权体系
- [platform/docs/access-control.md](../platform/docs/access-control.md) — 企业角色权限、功能开关白名单与一级权限下放
- [platform/docs/ee-jwt.md](../platform/docs/ee-jwt.md) — 出向员工身份签名令牌（`ee_jwt` JWKS）协议规范
- [platform/docs/identity-federation.md](../platform/docs/identity-federation.md) — OIDC / LDAP / SCIM / 飞书组织身份联邦
- [platform/docs/named-shared-credentials.md](../platform/docs/named-shared-credentials.md) — 服务端托管共享凭据与个人凭据（`user_secret`）

### 04 · 桌面端与工作台能力
- [platform/docs/agent-connect-product.md](../platform/docs/agent-connect-product.md) — 员工桌面工作台产品规范
- [platform/docs/agent-connect-tech.md](../platform/docs/agent-connect-tech.md) — 客户端连接与运行时技术设计
- [platform/docs/workbench-panels.md](../platform/docs/workbench-panels.md) — 工作台面板与右侧栏规范
- [platform/docs/dsh-plugin-ui.md](../platform/docs/dsh-plugin-ui.md) — 原生插件 UI 槽位与亮/暗双主题规范

### 05 · 外部系统统一入口集成范式（重点）
- [05-外部系统统一入口集成范式.md](./05-外部系统统一入口集成范式.md) — **L1 / L2 / L3 外部系统接入内功台统一入口的完整方法论与落地标准**
- [integrations/README.md](../integrations/README.md) — 12 项真实老系统保权验证基线（Redmine / Gitea / Procurement）
- [NeiGong-HR 文档中心](https://github.com/neigong-ai/neigong-hr/tree/main/docs) — 人力资源垂直系统与 `@dsh-neigong/hr-app` 标杆实现
- [NeiGong-Data 文档中心](https://github.com/neigong-ai/neigong-data/tree/main/docs) — 通用问数与多格式知识库底座及 `@dsh-neigong/data-app`

### 06 · 插件与扩展生态
- [platform/docs/plugins.md](../platform/docs/plugins.md) · [plugin-authors.md](../platform/docs/plugin-authors.md) · [plugin-quality.md](../platform/docs/plugin-quality.md)
- [platform/docs/extension-protocol.md](../platform/docs/extension-protocol.md) · [capability-hub.md](../platform/docs/capability-hub.md)

### 07 · 部署、分发与 IM 渠道
- [platform/docs/distribution.md](../platform/docs/distribution.md) · [pg-migration.md](../platform/docs/pg-migration.md)
- [platform/docs/feishu.md](../platform/docs/feishu.md) · [im-channels.md](../platform/docs/im-channels.md)

### 08 · 测试、压测与真机验收
- [testing/agent-desktop-qa.md](./testing/agent-desktop-qa.md) — 桌面端自动化点击真机回归测试手册
- [reports/2026-12-03_real-scenario-stress-test.md](./reports/2026-12-03_real-scenario-stress-test.md) — 高并发红队安全压测报告

### 09 · 未来规划
- [02-整体架构与生态矩阵.md](./02-整体架构与生态矩阵.md) — 平台与垂直行业开源矩阵演进方向
- [GitHub Issues](https://github.com/neigong-ai/dsh-neigong/issues) · [GitHub Discussions](https://github.com/neigong-ai/dsh-neigong/discussions) — 需求讨论与问题反馈

### 10 · 历史分析、方案与调研归档
- `docs/analysis/` — 架构分析与主动式 AI 调研
- `docs/plans/` — 专项演示与交付方案
- `docs/reports/` — 阶段复盘与验收报告
- `docs/research/` — 竞品分析与行业调研

# EspoCRM 9 实战案例：0 行源码改造接入与 12 项保权实测

本目录演示内功台（DSH Neigong）在不修改 **EspoCRM 9** 一行源码的前提下，通过双模式接入并完整保留其原生的**团队隔离、同团队 `Own` 行级私密隔离、字段级 ACL 脱敏、只读角色拒写、真实创建人归属**与**离职停用实时生效**：

1. **OpenAPI + `ee_jwt` 透明代理（`legacy-http-proxy -lookup-mode=espocrm`）**：验签 `ee_jwt` → 三级 Fail-Closed 身份对齐并实时校验 `isActive && apiKey != ""` → 剥离客户端伪造头且**不向业务接口转发管理员凭据** → 动态注入员工本人 API User 的 `X-Api-Key`，并大小写不敏感封禁 `/api/v1/User`、`/api/v1/Role`、`/api/v1/Team`、`/api/v1/Admin`、`/api/v1/Settings`、`/api/v1/AuthToken` 等管理端点（放行 `/api/v1/App/user`）。
2. **个人 `X-Api-Key` 直连模式（`user_secret`）**：零管理员密钥托管，员工通过 `/credentials/:id` 自助保存本人 EspoCRM API Key，直接以个人权限调用 EspoCRM REST API。

> 配套可复用适配器：[`platform/extensions/official/legacy-http-proxy`](../../platform/extensions/official/legacy-http-proxy)

---

## 一、组织与权限隔离设计

| 内功台员工 | 邮箱 | EspoCRM API User | 团队与角色权限 | 预期能力边界 |
|---|---|---|---|---|
| `alice` | `alice@acme.local` | `crm_emp_001`（异名） | `team-east` · `Sales Own Role`（`read/edit: own`，隐藏 `sicCode`） | 仅见本人客户，无 `sicCode`，可建客户且 `createdById` 归属本人 |
| `bob` | `bob@acme.local` | `crm_emp_002`（邮箱对齐） | `team-west` · `Sales Team Manager Role`（`read/edit: team`，可见 `sicCode`） | 仅见 `team-west` 客户 |
| `carol` | `carol@acme.local` | `crm_mgr_003`（异名） | `team-east` · `Sales Team Manager Role`（`read/edit: team`，可见 `sicCode`） | 见 `team-east` 全部客户（含 Alice），可读 `sicCode` |
| `dave` | `dave@acme.local` | `crm_auditor_004` | `team-east` · `CRM Auditor Role`（`read: all`，`create/edit/delete: no`，隐藏 `sicCode`） | 只读查看客户但无 `sicCode`；尝试创建客户被原生 403 拒绝 |
| `eve` | `eve@acme.local` | `crm_resigned_005` | `team-east` · **`isActive=false`** | 停用账号，代理层直接返回 HTTP 403 |
| `frank` | *(无)* | 不存在 | 未映射幽灵账号 | Fail-Closed 返回 HTTP 403 |

---

## 二、一键复现验证

```bash
# 1. 拉起官方未改动的 EspoCRM 9 + MariaDB 11 容器
docker compose -f integrations/espocrm/docker-compose.yml up -d --wait

# 2. 运行全自动 12 项端到端验证（自动灌数 + 独立 dsh-neigong + 代理 + 清理临时库）
# Windows/Linux 如无本机 psql，脚本自动回退 docker exec <PG_CONTAINER> psql
node integrations/espocrm/verify.mjs

# 3. 清理 EspoCRM 容器
docker compose -f integrations/espocrm/docker-compose.yml down -v
```

常用环境变量：`ESPOCRM_PORT`（默认 `13002`）、`DSH_PORT`（默认 `28082`）、`PROXY_PORT`（默认 `29105`）、`PG_ADMIN_DSN` / `DSH_NEIGONG_TEST_DSN`、`PG_CONTAINER`（默认 `dsh-neigong-dev-pg`）、`DSH_BIN`。

---

## 三、12 项实测结果清单

| 编号 | 验证项 | 结论 |
|---|---|---|
| **E01** | 异名显式映射对齐（`alice` → `crm_emp_001`） | ✅ 通过 |
| **E02** | 企业邮箱唯一自动对齐（`bob` → `bob@acme.local` → `crm_emp_002`） | ✅ 通过 |
| **E03** | 未映射幽灵账号 Fail-Closed 403（`frank`） | ✅ 通过 |
| **E04** | 离职停用（`eve`）与运行时动态禁用（`bob`）实时 403 生效 | ✅ 通过 |
| **E05** | 跨团队横向隔离（`carol` 仅见 `team-east`，`bob` 仅见 `team-west`） | ✅ 通过 |
| **E06** | 同团队 `Own` 行级私密隔离（`alice` 仅见 `East-Alice-VIP`） | ✅ 通过 |
| **E07** | IDOR 按记录 ID 直查越权拦截（原生 HTTP 403） | ✅ 通过 |
| **E08** | 只读角色写越权拦截（双层交集，`dave` 批准写确认后仍被原生 403 拒写） | ✅ 通过 |
| **E09** | 服务端写前二次确认（`bob` 代批 404，`alice` 批准执行一次，重放再次拦截） | ✅ 通过 |
| **E10** | 写操作真实员工归属（`createdById === crm_emp_001.id`，非 `admin`） | ✅ 通过 |
| **E11** | 字段级脱敏（`carol` 可读 `sicCode`，`alice`/`dave` 被剥离）与高危端点封禁（`/User` / `/Role` / `/Settings` 403） | ✅ 通过 |
| **E12** | 普通员工个人 `X-Api-Key` 直连模式（`user_secret` + `/credentials/:id`，零管理员密钥） | ✅ 通过 |

---

## 四、真实联调踩坑记录（EspoCRM 9）

1. **无原生切人头（Impersonation）与 API User 认证模式**：EspoCRM REST API 不支持 `Sudo` 类请求头，必须为员工创建 `type = api` 且 `authMethod = ApiKey`（非 `Hmac`，后者需签名计算，仅注入 `X-Api-Key` 会返回 401）的 API User；代理在业务请求阶段不会转发管理员 `Authorization` 头。按邮箱自动对齐时，代理会自动仅筛选 `type = api` 账号，避免与员工同邮箱的网页登录账号（`type = regular`）冲突。
2. **敏感实体路径段大小写不敏感封禁**：EspoCRM 实体接口采用大驼峰（如 `/api/v1/User`、`/api/v1/ApiUser`、`/api/v1/Role`），代理按规范化路径段做**大小写不敏感封禁**（如 `/api/v1/user/`、`/api/v1/apiuser/`、`/api/v1/role/`，既拦截 `/api/v1/User` 与 `/api/v1/User/{id}`，又不误伤 `/api/v1/App/user` 或同前缀自定义实体如 `/api/v1/TeamTarget`）。
3. **字段级 ACL 写静默丢弃与读剥离**：当角色把 `Account.sicCode` 设为 `read: "no", edit: "no"` 时，`GET` 响应会直接省略该键，而 `POST` 携带该字段时不会报错、会被服务端静默丢弃。
4. **`Own`/`Team` 角色经 API 建单需显式归属**：经 API 创建客户/商机时建议显式传 `assignedUserId` 与 `teamsIds`（或在 EspoCRM Formula 中自动补齐），避免创建出无团队归属的孤儿记录。

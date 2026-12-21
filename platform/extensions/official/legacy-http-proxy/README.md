# 通用老系统 OpenAPI 透明鉴权代理（legacy-http-proxy）

纯 Go 标准库实现的零侵入透明代理适配器：让任意支持用户切换/代理头的老 REST 系统（Redmine 的 `X-Redmine-Switch-User`、Gitea/GitLab 的 `Sudo`、内部网关的 `X-Legacy-User` 等），无需修改老系统源码、也无需手写 MCP 工具，直接通过内功台「**OpenAPI 连接 + `ee_jwt`**」安全接入并完整保持老系统权限。

## 核心安全保证

1. **严格验签 `ee_jwt`**：通过内功台 `/.well-known/jwks.json` 校验 RS256 签名、`exp`/`nbf`、`iss`、`aud`。
2. **拦截系统令牌**：`sys=true` 不能穿透到任何业务数据接口（仅开放 `/healthz` 和可选 `/openapi.json`）。
3. **Fail-Closed 身份对齐**：支持显式异名映射表（`-user-map`）、Redmine 唯一邮箱反查与实时在职核验（`-lookup-mode=redmine`）、Gitea 唯一邮箱反查与 `active && !prohibit_login` 核验（`-lookup-mode=gitea`）、以及 EspoCRM 精确查询与 `type=api && isActive && apiKey != ""` 核验（`-lookup-mode=espocrm`，动态注入员工 API User 的 `X-Api-Key` 且不向业务接口转发管理员凭据）；未映射、多匹配或已停用账号一律返回 `403`。
4. **防请求头走私与敏感端点封禁**：转发前彻底剥离客户端的 `Authorization`、`X-Redmine-Switch-User`、`Sudo`、`X-Api-Key`、`Espo-Authorization`、`X-Hmac-Authorization` 等头，再写入经过代理验签与对齐后的真实请求头；自动封禁 `/my/account`（Redmine）、`/api/v1/admin/` / `/api/v1/users/` / `/api/v1/user/applications/oauth2`（Gitea）以及大小写不敏感路径段 `/api/v1/User` / `/api/v1/ApiUser` / `/api/v1/PortalUser` / `/api/v1/Role` / `/api/v1/Team` / `/api/v1/Admin` / `/api/v1/Settings` / `/api/v1/AuthToken` 等（EspoCRM）高危端点。

## 示例 1：代理 Redmine 供内功台 OpenAPI 连接调用

```bash
LEGACY_UPSTREAM_AUTH_VALUE=<REDMINE_ADMIN_KEY> go run . \
  -addr=127.0.0.1:9103 \
  -upstream=http://127.0.0.1:13000 \
  -issuer=http://127.0.0.1:8080 \
  -audience=redmine-openapi \
  -upstream-auth-header=X-Redmine-API-Key \
  -impersonate-header=X-Redmine-Switch-User \
  -lookup-mode=redmine \
  -user-map='{"alice":"legacy_emp_001","carol":"legacy_mgr_003"}'
```

## 示例 2：代理 Gitea 供内功台 OpenAPI 连接调用（`Sudo` 切人）

```bash
LEGACY_UPSTREAM_AUTH_VALUE="token <GITEA_ADMIN_PAT>" go run . \
  -addr=127.0.0.1:9104 \
  -upstream=http://127.0.0.1:13001 \
  -issuer=http://127.0.0.1:8080 \
  -audience=gitea-openapi \
  -upstream-auth-header=Authorization \
  -impersonate-header=Sudo \
  -lookup-mode=gitea \
  -user-map='{"alice":"git_emp_001","carol":"git_mgr_003"}'
```

## 示例 3：代理 EspoCRM 9 供内功台 OpenAPI 连接调用（动态注入员工 API User `X-Api-Key`）

```bash
LEGACY_UPSTREAM_AUTH_VALUE="Basic <BASE64_ADMIN_USER_PASS>" go run . \
  -addr=127.0.0.1:9105 \
  -upstream=http://127.0.0.1:13002 \
  -issuer=http://127.0.0.1:8080 \
  -audience=espocrm-openapi \
  -upstream-auth-header=Authorization \
  -lookup-mode=espocrm \
  -user-map='{"alice":"crm_emp_001","carol":"crm_mgr_003"}'
```

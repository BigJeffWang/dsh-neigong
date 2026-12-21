# Security Policy

## Reporting a Vulnerability

如果你在 **内功台（DSH Neigong）** 中发现了安全漏洞，**请勿在公开 Issue 中披露细节**。

请通过以下方式私下上报：
- 在 GitHub 仓库的 **Security → Advisories → Report a vulnerability** 页面提交私密安全报告（`https://github.com/neigong-ai/dsh-neigong/security/advisories/new`）。

报告时建议包含：
1. 影响组件（`platform/` 或 `agent/`）与版本号/提交哈希
2. 复现步骤或最小 PoC
3. 影响评估与修复建议（如有）

## Deployment Security Checklist

在企业环境部署时，请务必核对以下安全基线：

1. **保护主密钥**：`DSH_NEIGONG_SECRET_KEY` 用于加密存储上游模型密钥和企业连接凭据，必须使用 32 字节高熵随机值（如 `openssl rand -base64 32`），并与数据库一并做好离线备份，切勿提交到版本库。
2. **启用 HTTPS 与安全 Cookie**：服务端默认仅监听 HTTP，生产环境应部署在反向代理或负载均衡后终止 TLS，同时设置 `DSH_NEIGONG_PUBLIC_URL=https://...` 和 `DSH_NEIGONG_COOKIE_SECURE=true`。
3. **修改初始管理员密码**：首次启动后立即修改 `DSH_NEIGONG_BOOTSTRAP_ADMIN_PASSWORD` 对应的管理员密码，或接入企业 LDAP / OIDC / 飞书身份源。
4. **端侧执行风险提示**：员工端 Agent 具备执行命令、访问本机文件与调用工具的能力，请结合审批机制与最小权限原则使用，详见 [agent/SAFETY.zh.md](agent/SAFETY.zh.md)。

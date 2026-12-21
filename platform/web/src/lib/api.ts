/** 与 server/ 对接的接口层。类型与 server/internal/store 的 JSON 字段一一对应。 */
import i18n from "../i18n";
import type { AgentClient, AgentFleetResponse, AgentPushMode, AgentRelease, Plugin, PluginKind, PluginStatus, Settings } from "./types";

export interface RoleRef {
  id: number;
  code: string;
  name: string;
  is_super: boolean;
}

export interface User {
  id: number;
  username: string;
  display_name: string;
  department: string;
  roles: RoleRef[] | null;
  disabled: boolean;
  created_at: string;
  /** 用户级月度额度：null = 不限额，0 = 未分配，>0 = 每月 token 上限。 */
  monthly_token_limit: number | null;
  /** 用户级月度费用上限（单位：分，CNY）：null = 不限费用，0 = 禁止消费，>0 = 每月费用上限（分）。 */
  monthly_cost_limit_fen: number | null;
  allowed_models: string[] | null;
  quota_expires_at: string | null;
  /** 本月（UTC）已用 token 与估算费用（分），管理端列表查询时填充。 */
  month_tokens: number;
  month_cost_fen?: number;
  /** local：本地密码 / ldap：由企业目录认证，资料在每次登录时同步。 */
  auth_source: "local" | "ldap" | "oidc";
  account_type: "human" | "bot";
  owner_id: number | null;
  email: string;
  external_dn?: string;
  last_login_at: string | null;
}

/** 当前登录用户：带有效权限。前端据此决定显示什么，后端每个接口仍会自行校验。 */
export interface DemoSystem {
  name: string;
  tag?: string;
  url: string;
  desc?: string;
}

/** 公开演示站的账号与重置周期；正常部署为 null。 */
export interface DemoSite {
  username: string;
  password: string;
  reset?: string;
  /** 下次重置的时间点（RFC 3339）；服务端没配重置间隔时没有 */
  next_reset?: string;
  /** 登录页的场景卡片：以哪位示例员工的身份、打开哪个应用、问什么 */
  personas?: DemoPersona[];
  /** 有介绍视频的语言（zh / en），首页播放 /demo/intro/<语言> */
  videos?: string[];
  /** 已对接的真实老系统公网预览入口 */
  systems?: DemoSystem[];
  /** 桌面端体验口令/体验码准入模式 */
  trial_code_required?: boolean;
  trial_budget_yuan?: number;
  group_passcode_enabled?: boolean;
  feishu_qr_url?: string;
  wechat_qr_url?: string;
  wechat_tip?: string;
}

export interface DemoPersona {
  username: string;
  display_name: string;
  department: string;
  title: string;
  app: string;
  app_title: string;
  try: string;
}

/** 邀请码（管理端）。明文 code 只在创建响应里出现一次。 */
export interface Invite {
  id: number;
  note: string;
  max_uses: number;
  used_count: number;
  expires_at: string | null;
  preset_department: string;
  preset_department_id?: number | null;
  preset_role_ids: number[] | null;
  created_by: number;
  created_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
}

export interface Me extends User {
  can_review_department_apps?: boolean;
  is_super: boolean;
  permissions: string[];
  /** 从 Agent 终端直接打开的网页会话：只带员工权限，「我的令牌」和管理功能要输入密码登录 */
  limited?: boolean;
  /** 账号本身有管理权限，输入密码登录后可用 */
  reauth?: boolean;
  /** 普通员工短期浏览器授权会话：仅限 /device 与 /confirm/:id，不可访问管理后台 */
  auth_only?: boolean;
}

export interface Role {
  id: number;
  code: string;
  name: string;
  description: string;
  is_super: boolean;
  builtin: boolean;
  permissions: string[];
  user_count: number;
}

export interface Permission {
  code: string;
  name: string;
  group: string;
  description: string;
  kind?: "" | "admin" | "feature";
  builtin: boolean;
}

export type MenuKind = "group" | "page" | "link";

/** 菜单即页面配置：前端只认 page_key 对应的组件，其余都可在线修改。 */
export interface Menu {
  id: number;
  parent_id: number | null;
  kind: MenuKind;
  title: string;
  path: string;
  page_key: string;
  icon: string;
  permission: string;
  sort: number;
  visible: boolean;
}

export type MenuInput = Omit<Menu, "id">;

/** 员工自己的额度视图，所有 key 共享。 */
export interface MyQuota {
  monthly_token_limit: number | null;
  month_tokens: number;
  monthly_cost_limit_fen?: number | null;
  month_cost_fen?: number;
  allowed_models: string[] | null;
  expires_at: string | null;
  active_keys: number;
  max_keys: number;
}

export interface Provider {
  id: number;
  name: string;
  vendor: string;
  base_url: string;
  api_key_hint: string;
  /** 同一对外模型挂在多个上游时，数字小的先用。 */
  priority: number;
  /** 这个上游上启用中的对外模型名。 */
  models: string[];
  enabled: boolean;
  last_check_at: string | null;
  last_check_ok: boolean | null;
  last_check_msg: string;
  created_at: string;
  updated_at: string;
}

/** 对外模型：员工调用时写 name，转发给上游时换成 upstream_model。 */
export interface ModelCapabilities {
  input_modalities: ("text" | "image")[];
  reasoning?: false | Record<string, string | null>;
  context_window?: number;
  max_output_tokens?: number;
}

export interface Model {
  id: number;
  provider_id: number;
  provider_name: string;
  name: string;
  upstream_model: string;
  display_name: string;
  enabled: boolean;
  capabilities: ModelCapabilities;
  input_price_fen_per_m?: number;
  output_price_fen_per_m?: number;
}

export interface GetStarted {
  code: string;
  expires_at: string;
  /** 贴进 Agent 终端的第一段话：装插件、引导登录。 */
  prompt: string;
  /** 登录（与管理模式）之后接着说的话。 */
  next_prompt: string;
  tarball_url: string;
  package: string;
  version: string;
}

export interface GetStartedStatus {
  stage: "waiting" | "pending" | "approved" | "connected" | "denied";
  expires_at: string;
  user_code?: string;
  client_name?: string;
  client_os?: string;
  client_ip?: string;
  token_id?: number;
  admin_live?: boolean;
}

export interface CheckResult {
  ok: boolean;
  status: number;
  latency_ms: number;
  message: string;
  /** 上游 /models 返回的模型 id。 */
  models: string[];
}

export interface ApiKey {
  id: number;
  user_id: number;
  username: string;
  name: string;
  prefix: string;
  monthly_token_limit: number | null;
  allowed_models: string[] | null;
  expires_at: string | null;
  revoked_at: string | null;
  last_used_at: string | null;
  created_by: number;
  created_at: string;
  month_tokens: number;
}

// ---- npm 源与能力 ----

/** 自动检查的一项：key 与 params 交给 i18n 渲染（registry.scan.*）。 */
export interface ScanItem {
  key: string;
  level: "pass" | "warn" | "fail";
  params?: Record<string, string | number>;
}

/** 发布前预检的结果（POST /api/me/packages/check），不落库。 */
export interface PackageCheck {
  name: string;
  version: string;
  title?: string;
  description?: string;
  author?: string;
  is_plugin: boolean;
  is_official_dsh?: boolean;
  external?: boolean;
  can_submit: boolean;
  will_publish: boolean;
  requires_review: boolean;
  missing_deps?: string[];
  scan: ScanItem[];
  conflicts: { key: string; params?: Record<string, string | number> }[];
}

/** 能力列表里的一项（server/internal/api/catalog.go 的 catalogItem）。 */
export interface CatalogPlugin {
  name: string;
  title: string;
  description: string;
  author: string;
  icon: string;
  homepage: string;
  repository: string;
  category: string;
  kind: string;
  featured: boolean;
  is_plugin: boolean;
  origin: "internal" | "upstream";
  stars: number | null;
  score: number | null;
  version: string;
  published_at: string | null;
  installs: number;
  dep_count: number | null;
  size: number;
  closure_size: number | null;
  offline_ready: boolean | null;
  has_install_script: boolean;
  status: PluginStatus;
  pending: number;
  owner: string;
  owner_name: string;
  department: string;
  updated_at: string;
}

export interface PackageVersion {
  name: string;
  version: string;
  integrity: string;
  shasum: string;
  size: number;
  is_plugin: boolean;
  has_install_script: boolean;
  status: PluginStatus;
  scan: ScanItem[] | null;
  publisher_id: number | null;
  publisher?: string;
  review_note: string;
  reviewed_by: number | null;
  reviewer?: string;
  reviewed_at: string | null;
  deprecated: string | null;
  created_at: string;
  published_at: string | null;
  sign_key_id?: string;
}

export interface PackageSigning {
  keys: { key_id: string; public_key: string; created_at: string; state: "active" | "retired" }[];
  unsigned: number;
  error?: string;
}

export interface PackageDetail extends CatalogPlugin {
  versions: PackageVersion[];
  dist_tags: Record<string, string>;
  scan: ScanItem[] | null;
  readme: string;
  engines: Record<string, string> | null;
  peer_dependencies: Record<string, string> | null;
  dependencies: Record<string, string> | null;
  deprecated: string | null;
}

export interface ReviewItem extends PackageVersion {
  package: CatalogPlugin;
  publisher: string;
  publisher_name: string;
  department: string;
  previous: string;
  engines: Record<string, string> | null;
  dependencies: Record<string, string> | null;
  peer_dependencies: Record<string, string> | null;
  scripts: Record<string, string> | null;
}

export type ReviewAction = "approve" | "reject" | "unpublish" | "restore";

export interface MyPackage extends CatalogPlugin {
  versions: PackageVersion[];
}

export interface NpmToken {
  id: number;
  user_id: number;
  username: string;
  name: string;
  prefix: string;
  access: "read" | "publish";
  last_used_at: string | null;
  created_at: string;
}

export interface RegistryUpstreamTarget {
  id: string;
  name: string;
  url: string;
  kind: "npm" | "neigong-market" | string;
  scopes?: string[];
  default?: boolean;
}

export interface RegistryCheckResult {
  id: string;
  name: string;
  url: string;
  kind: string;
  scopes?: string[];
  default?: boolean;
  ok: boolean;
  latency_ms: number;
  status?: number;
  message?: string;
}

export interface RegistryOverview {
  stats: {
    hosted_packages: number;
    upstream_packages: number;
    upstream_plugins: number;
    versions: number;
    pending: number;
    storage_bytes: number;
    downloads_30d: number;
  };
  scopes: string[];
  builtin_source?: {
    mode: "read-write";
    url: string;
    scopes: string[];
  };
  upstream: string;
  upstreams?: RegistryUpstreamTarget[];
  proxying: boolean;
  registry_url: string;
  index_url: string;
}

export interface SyncJob {
  id: number;
  kind: "preload" | "request" | "update" | "import";
  status: "running" | "succeeded" | "partial" | "failed" | "interrupted";
  total: number;
  done: number;
  failed: number;
  bytes: number;
  log: string;
  created_at: string;
  finished_at: string | null;
}

export interface FeedSourceMeta {
  id: string;
  label: string;
  url: string;
}

export interface LocalizedText {
  zh: string;
  en: string;
}

export interface MarketIndustry {
  id: string;
  label: LocalizedText;
  tagline: LocalizedText;
}

export interface MarketPack {
  id: string;
  industry: string;
  title: LocalizedText;
  summary: LocalizedText;
  tier?: string;
  plugins: string[];
  templates?: string[];
  skills?: string[];
  locked?: boolean;
}

export type MarketBindingMode = "unbound" | "official" | "custom";

export interface MarketBindingView {
  mode: MarketBindingMode;
  url: string;
  effective_url: string;
  default_official_url: string;
  token_set: boolean;
  token_prefix?: string;
  auto_check_revocations: boolean;
  report_installs: boolean;
  env_override?: string;
}

export interface MarketBindingTestResult {
  ok: boolean;
  mode?: string;
  target?: string;
  latency_ms?: number;
  message?: string;
  error?: string;
  manifest?: {
    service?: string;
    version?: string;
    name?: LocalizedText;
    counts?: Record<string, number>;
    binding?: {
      bound?: boolean;
      orgName?: string;
      tier?: string;
    };
  };
}

export interface MarketTemplateItem {
  slug: string;
  title: LocalizedText;
  description: LocalizedText;
  rationale: LocalizedText;
  author: string;
  industries: string[];
  trust: string;
  tier: string;
  offlineReady: boolean;
  featured: boolean;
  score: number;
  version: string;
  sha256: string;
  locked: boolean;
  downloadUrl: string;
}

export interface MarketSkillItem {
  slug: string;
  title: LocalizedText;
  description: LocalizedText;
  rationale: LocalizedText;
  author: string;
  industries: string[];
  trust: string;
  tier: string;
  offlineReady: boolean;
  featured: boolean;
  score: number;
  version: string;
  sha256: string;
  locked: boolean;
  downloadUrl: string;
}

export interface MarketRevocation {
  id: number;
  kind: string;
  slug: string;
  versionRange: string;
  severity: string;
  reason: string;
  createdAt: string;
}

export interface MarketAffectedPkg {
  slug: string;
  severity: string;
  reason: string;
  version_range: string;
  local_origin: string;
}

export interface MarketCatalogResponse {
  binding: MarketBindingView;
  bound: boolean;
  source_url: string;
  remote_error?: string;
  manifest?: MarketBindingTestResult["manifest"];
  industries: MarketIndustry[];
  packs: MarketPack[];
  plugins: FeedPlugin[];
  templates: MarketTemplateItem[];
  skills: MarketSkillItem[];
  revocations: MarketRevocation[];
  affected_installed?: MarketAffectedPkg[];
}

export interface FeedPlugin {
  name: string;
  official?: boolean;
  title?: string;
  description?: string;
  author?: string;
  icon?: string;
  homepage?: string;
  repository?: string;
  category?: string;
  featured?: boolean;
  stars?: number;
  score?: number;
  version?: string;
  published_at?: number;
  source_type?: string;
  feed_source?: string;
  industries?: string[];
  trust?: string;
  curated_offline?: boolean;
  rationale?: LocalizedText;
  audit_sha256?: string;
  local_version: string;
  local_status: PluginStatus | "";
  upstream_latest?: string;
  newer?: boolean;
  dep_count: number | null;
  closure_size: number | null;
  offline_ready: boolean | null;
}

// ---- 统计与审计 ----

export interface DailyStat {
  date: string;
  installs: number;
  install_users: number;
  downloads: number;
  calls: number;
  call_errors: number;
  call_users: number;
  tokens: number;
}

export interface Stats {
  from: string;
  daily: DailyStat[];
  totals: { installs: number; downloads: number; calls: number; call_errors: number; tokens: number; reasoning_tokens: number; cached_tokens: number; users: number; active_users: number };
  top_plugins: { name: string; title: string; origin: "hosted" | "upstream"; installs: number; users: number }[];
  top_models: { model: string; calls: number; users: number; tokens: number; call_errors: number }[];
  departments: { department_id: number; department: string; users: number; active_users: number; installs: number; calls: number; tokens: number; call_errors: number }[];
  platforms: { os: string; arch: string; users: number; installs: number }[];
  storage: { origin: "hosted" | "upstream"; versions: number; bytes: number }[];
  token_stats?: { id: number; name: string; username: string; account_type: "human" | "bot"; tokens: number }[];
}

export type TokenScope = "models" | "registry:read" | "registry:publish" | "hub" | "connections" | "agent" | "admin" | "config";
export type TokenSource = "manual" | "device" | "issued" | "client" | "legacy";

/** 能力范围在文案里的键名。 */
export type TokenScopeKey = "models" | "registry_read" | "registry_publish" | "hub" | "connections" | "agent" | "admin" | "config";

/** 能力范围的文案键。i18next 把键名里的冒号当成命名空间分隔符，registry:read 直接拿去查只会显示出「read」。 */
export const tokenScopeKey = ((scope: TokenScope) => scope.replace(":", "_")) as (scope: TokenScope) => TokenScopeKey;

export interface TokenView {
  id: string;
  kind: "access" | "npm" | "key";
  user_id?: number;
  username?: string;
  department?: string;
  account_type?: "human" | "bot";
  name: string;
  prefix: string;
  source: TokenSource;
  scopes: TokenScope[];
  client_name: string;
  client_os: string;
  /** 签发给哪类客户端：dsh 是 Agent 终端的接入应用。旧版令牌没有这一项。 */
  client_kind?: "dsh" | "third_party";
  /** 会自动续期的令牌最晚续到什么时候；为空表示这枚令牌不会自动续期。 */
  refresh_expires_at?: string | null;
  monthly_token_limit: number | null;
  month_used: number;
  allowed_models: string[];
  expires_at: string | null;
  last_used_at: string | null;
  last_ip: string;
  revoked_at: string | null;
  created_at: string;
  /** 管理模式的到期时间；没开启或已到期时为空。 */
  admin_until?: string | null;
}

export interface TokenInput {
  name: string;
  scopes: TokenScope[];
  monthly_token_limit?: number | null;
  allowed_models?: string[];
  expires_in_days?: number;
  user_id?: number;
  /** 只有管理员下发时可以指定为 dsh（Agent 终端）。 */
  client_kind?: "dsh" | "third_party";
}

/** 令牌现在还能不能用。会自动续期的令牌看它最晚续到什么时候，访问令牌本身过期不算失效。 */
export function tokenAlive(token: Pick<TokenView, "revoked_at" | "expires_at" | "refresh_expires_at">) {
  if (token.revoked_at) return false;
  const until = token.refresh_expires_at ?? token.expires_at;
  return !until || new Date(until) > new Date();
}

/** API 客户端：企业系统、CI 用凭据换短期令牌，以归属账号的身份调用。 */
export interface ApiClientView {
  id: string;
  client_id: string;
  name: string;
  owner_user_id: number;
  username: string;
  department: string;
  account_type: "human" | "bot";
  scopes: TokenScope[];
  monthly_token_limit: number | null;
  month_used: number;
  allowed_models: string[];
  disabled: boolean;
  last_used_at: string | null;
  last_ip: string;
  created_at: string;
}

export interface ApiClientInput {
  name: string;
  owner_user_id: number;
  scopes: TokenScope[];
  monthly_token_limit?: number | null;
  allowed_models?: string[];
}

export interface DeviceInfo {
  status: "pending" | "approved" | "denied";
  connection_link?: string;
  user_code: string;
  client_name: string;
  client_os: string;
  client_version: string;
  client_ip: string;
  scopes: TokenScope[];
  expires_at: string;
  replace_existing: boolean;
}

export interface DeviceCodeResponse {
  device_code: string;
  user_code: string;
  verification_uri: string;
  verification_uri_complete: string;
  interval: number;
  expires_in: number;
}

export interface MyOverview {
  installed: { name: string; version: string; installed_at: string; title: string; latest: string; has_update: boolean }[];
  updates: number;
  picks: { name: string; users: number; title: string; description: string; kind: string; category: string; origin: "internal" | "upstream" }[];
  /** department：同部门同事在用；company：部门里没有可推荐的，按全公司算。 */
  picks_scope: "department" | "company";
  contributions: { name: string; title: string; version: string; status: PluginStatus; pending: number; users: number }[];
  /** 装过我分享的任一能力的同事人数。 */
  reach: number;
}

export interface AuditLog {
  id: number;
  actor_id: number | null;
  actor_name: string;
  action: string;
  target: string;
  detail: Record<string, unknown> | null;
  ip: string;
  via: "web" | "token" | "agent" | "system";
  token_id: number | null;
  client: string;
  created_at: string;
  actor_display_name: string;
  actor_department: string;
}

export interface AuditQuery {
  before?: number;
  limit?: number;
  action?: string;
  q?: string;
  since?: string;
  until?: string;
  via?: string;
}

// ---- LDAP ----

export interface LdapConfig {
  orgSync?: boolean;
  orgMembershipAttr?: string;
  enabled: boolean;
  url: string;
  startTls: boolean;
  insecureSkipVerify: boolean;
  caCert: string;
  bindDn: string;
  baseDn: string;
  userFilter: string;
  usernameAttr: string;
  displayNameAttr: string;
  departmentAttr: string;
  emailAttr: string;
  groupMode: "memberOf" | "search" | "none";
  groupBaseDn: string;
  groupFilter: string;
  groupNameAttr: string;
  roleMappings: { group: string; roleId: number }[];
  autoCreate: boolean;
  syncDisable: boolean;
  timeoutSeconds: number;
}

export interface LdapSyncResult {
  at: string;
  ok: boolean;
  error?: string;
  checked: number;
  updated: number;
  disabled: string[];
  missing: string[];
}

export interface LdapView extends LdapConfig {
  bindPasswordSet: boolean;
  lastSync: LdapSyncResult | null;
}

/** 提交时 bindPassword 不传表示沿用已存的，传空串表示清除。 */
export type LdapInput = LdapConfig & { bindPassword?: string };

export interface OidcConfig {
  enabled: boolean;
  preset: "keycloak" | "authing" | "azure" | "custom" | "feishu";
  name: string;
  issuer: string;
  clientId: string;
  scopes: string;
  usernameClaim: string;
  nameClaim: string;
  emailClaim: string;
  departmentClaim: string;
  groupsClaim: string;
  roleMappings: { group: string; roleId: number }[];
  autoCreate: boolean;
  feishuApiBase?: string;
  feishuSync?: boolean;
  feishuSyncDisable?: boolean;
  feishuNotify?: boolean;
  feishuNotifyActions?: boolean;
  /** 飞书 Verification Token：只写，不回显；不传沿用已存的，传空串清除 */
  feishuVerificationToken?: string;
  feishuVerificationTokenSet?: boolean;
  /** 飞书 Encrypt Key：只写，不回显；不传沿用已存的，传空串清除 */
  feishuEncryptKey?: string;
  feishuEncryptKeySet?: boolean;
}

export interface OidcView extends OidcConfig {
  clientSecretSet: boolean;
  redirectUri: string;
}

export type OidcInput = OidcConfig & { clientSecret?: string };

export interface FeishuSyncResult {
  at: string;
  ok: boolean;
  error?: string;
  remote: number;
  created: number;
  reconciled: number;
  disabled: string[];
  conflicts: string[];
  skipped: string[];
  /** 目录里没看到、但飞书没有明确说离职或冻结的账号：没有禁用 */
  kept?: string[];
}

export interface OidcTestResult {
  ok: boolean;
  error?: string;
  provider?: { issuer: string; authorization_endpoint: string; token_endpoint: string; jwks_uri: string; userinfo_endpoint: string };
  redirectUri?: string;
}

export interface ReportUsage {
  id: number;
  kind: string;
  slug: string;
  title: string;
  department: string;
  runs: number;
  users: number;
}

export interface MonthlyReport {
  month: string;
  org_name: string;
  report: {
    users: number;
    active_users: number;
    app_runs: number;
    app_users: number;
    skill_runs: number;
    tool_calls: number;
    tool_errors: number;
    model_calls: number;
    tokens: number;
    reasoning_tokens: number;
    cached_tokens: number;
    apps: ReportUsage[];
    capabilities: ReportUsage[];
    departments: { department: string; users: number; active_users: number; app_runs: number; tokens: number }[];
    days: { date: string; active_users: number; app_runs: number }[];
  };
  previous: { users: number; active_users: number; app_runs: number; tool_calls: number; tokens: number };
  params: ReportParams;
  estimate: { app_hours: number; tool_hours: number; hours: number; cost: number };
  satisfaction: number | null;
  generated_at: string;
}

export interface ReportParams {
  minutesPerAppRun: number;
  minutesPerToolCall: number;
  hourlyCost: number;
}

export interface LdapTestResult {
  ok: boolean;
  steps: { step: "connect" | "search" | "verify"; ok: boolean; error?: string }[];
  entry: { dn: string; username: string; display_name: string; department: string; email: string; groups: string[]; disabled: boolean } | null;
  roles: RoleRef[];
  username: string;
  /** local：与已有本地账号重名，不能用目录登录；invalid：用户名不符合规则。 */
  conflict: "" | "local" | "invalid";
}

// ---- 能力中心 ----

export type AssetKind = "skill" | "prompt" | "app" | "connection";
export type Delivery = "auto" | "optional";

export interface DepartmentRule {
  project_id?: number;
  department_id: number;
  include_descendants: boolean;
  role_ids: number[];
  permissions: string[];
}

export interface Scope {
  department_rules?: DepartmentRule[];
  all: boolean;
  departments: string[];
  roles: number[];
  users: number[];
}

/** 资产版本的内容，按 kind 取用其中的字段（与 server/internal/api/hub.go 的 assetSpec 对应）。 */
// 微应用在 Agent 终端右侧栏里的业务工作台，结构见 docs/workbench-panels.md；服务端负责完整校验
export interface WorkbenchAction {
  label: string;
  prompt?: string;
  /** 表单提交到应用自带的表：直接插入一行，不经过 AI */
  table?: string;
  /** 行按钮：直接改这一行的字段 */
  set?: Record<string, unknown>;
  /** 行按钮：删除这一行 */
  delete?: boolean;
  confirm?: string;
  tone?: string;
}

export interface WorkbenchWidget {
  type: "metric" | "table" | "chart" | "checklist" | "form" | "actions" | "markdown" | "heading" | "board";
  title?: string;
  width?: "full" | "wide" | "half" | "third" | "quarter";
  home?: boolean;
  text?: string;
  /** 写 table 是应用自带的表，和 connection / tool 二选一 */
  source?: { connection?: string; tool?: string; table?: string; args?: Record<string, unknown> };
  field?: string;
  format?: string;
  delta_field?: string;
  rows?: string;
  columns?: { field: string; title: string; format?: string }[];
  row_actions?: WorkbenchAction[];
  detail?: { field: string; title: string; format?: string }[];
  chart?: "line" | "bar" | "pie";
  x?: string;
  y?: { field: string; title: string; format?: string }[];
  items?: { id: string; text: string }[];
  item_field?: string;
  id_field?: string;
  empty?: { text: string; action?: WorkbenchAction };
  fields?: { name: string; label: string; kind: string; required?: boolean; options?: string[] }[];
  submit?: WorkbenchAction;
  actions?: WorkbenchAction[];
}

export interface WorkbenchPane {
  id: string;
  type: "panel" | "web";
  title: string;
  url?: string;
  widgets?: WorkbenchWidget[];
}

export interface AppWorkbench {
  panes: WorkbenchPane[];
}

/** 应用自带的数据表（M13）。own：各自填写；shared：共同维护；author：作者发布。 */
export interface AppTable {
  name: string;
  title: string;
  visibility?: "own" | "shared" | "author";
  fields: AppField[];
}

export interface AppField {
  name: string;
  title: string;
  kind: "text" | "number" | "money" | "date" | "select" | "bool" | "user";
  options?: string[];
  required?: boolean;
  hidden?: boolean;
}

/** GET /api/apps/{slug}/data 里的一张表。rows 只有作者和管理员能看到。 */
export interface AppTableInfo extends AppTable {
  can_insert: boolean;
  rows?: number;
}

/** 网页版应用（M14）：GET /api/me/apps/{slug}/web。 */
export interface WebApp {
  slug: string;
  asset_id: number;
  title: string;
  description: string;
  icon?: string;
  starters: string[];
  highlights?: string[] | null;
  workbench?: AppWorkbench | null;
  tables: boolean;
  web: boolean;
  admin: boolean;
}

/** 表里的一行：字段值加上系统字段。 */
export type AppRow = Record<string, unknown> & { id: number; owner: string; mine: boolean; created_at: string; updated_at: string };

export interface AssetSpec {
  title: string;
  description: string;
  when_to_use?: string;
  body?: string;
  model_invocable?: boolean;
  entry_kind?: "expert";
  meeting_sources?: string[];
  document_sources?: string[];
  persona?: string;
  starters?: string[];
  icon?: string;
  launch?: "new" | "resume" | "dedicated";
  workbench?: AppWorkbench;
  /** 微应用：自带的数据表 */
  tables?: AppTable[];
  /** 微应用：开放网页版（/a/<标识>） */
  web?: boolean;
  /** 微应用：「它能帮你做什么」的要点，最多 3 条 */
  highlights?: string[];
  /** 微应用：样板，出现在「造 → 从样板复制」里（管理员设）。 */
  template?: boolean;
  skills?: string[];
  connections?: string[];
  plugins?: string[];
  type?: "mcp" | "openapi" | "sql" | "desktop";
  url?: string;
  auth?: { type: "none" | "bearer" | "header" | "signature"; header?: string; shared_name?: string; sign?: { sign_header?: string; signature: string; digest?: string; headers?: Record<string, string> } };
  sql?: {
    dialect?: "postgres" | "mysql";
    schema?: string;
    allowed_tables?: string[];
    max_rows?: number;
    row_scope_column?: string;
    row_scope_var?: string;
  };
  inject?: { body_lock?: unknown; query_lock?: unknown };
  /** 连接：员工身份，和共享凭据并存 */
  user_auth?: UserAuth;
  /** 连接：平台级外部账号映射与 Fail-Closed 身份门禁 */
  identity_map?: IdentityMap;
  openapi?: string;
  instructions?: string;
  timeout_seconds?: number;
  /** 连接：从声明式扩展装进来的 */
  extension?: ConnExtension;
}

export interface HubAsset {
  owner_department_id?: number;
  id: number;
  kind: AssetKind;
  slug: string;
  title: string;
  description: string;
  category: string;
  owner_id: number | null;
  scope: Scope;
  delivery: Delivery;
  status: "active" | "unpublished";
  secret_hint?: string;
  created_at: string;
  updated_at: string;
  live_version: number;
  pending: number;
  spec: AssetSpec;
  owner: string;
  owner_name: string;
  department: string;
  available: boolean;
  enabled: boolean;
  subscribed: boolean;
  uses: number;
  users: number;
  tools: number;
  tools_total: number;
  permission_level?: "l3_user_identity" | "l2_gateway_lock" | "l1_shared_readonly" | "l0_shared_write_risk";
  can_manage: boolean;
  /** 归属：user=个人（owner_id 是创建人）| dept=部门（owner_dept 是部门名）。 */
  owner_kind: "user" | "dept";
  owner_dept: string;
  /** 维护人（能改内容、发版本的人；创建时默认只有创建人）。 */
  maintainers: number[];
  maintainer_names: string[];
  /** 我是不是维护人（或管理员）——决定能不能改归属、管维护人。 */
  can_maintain: boolean;
  /** 申请扩大到的范围，审核通过前不生效。 */
  pending_scope: Scope | null;
  scope_requested_at: string | null;
  /** 上一次范围申请被驳回的原因。 */
  scope_note: string;
}

export interface AssetVersion {
  asset_id: number;
  version: number;
  spec: AssetSpec;
  status: PluginStatus | "draft";
  review_note: string;
  created_by: number | null;
  reviewed_by: number | null;
  reviewed_at: string | null;
  created_at: string;
  publisher: string;
  reviewer: string;
}

export interface ConnectionTool {
  asset_id: number;
  name: string;
  description: string;
  input_schema: unknown;
  read_only: boolean;
  enabled: boolean;
  roles: number[] | null;
  department_ids?: number[] | null;
  updated_at: string;
}

export interface ConnectionCall {
  tool: string;
  username: string;
  ok: boolean;
  error: string;
  latency_ms: number;
  /** 这次调用带的员工身份：没有（只有共享凭据）/ ee_jwt / user_secret / impersonate */
  auth_mode?: "ee_jwt" | "user_secret" | "oauth" | "impersonate";
  /** 扩展装的连接：扩展的版本和清单摘要（作者/名字@版本#摘要前 12 位） */
  extension?: string;
  /** 这次用的是哪一份命名共享凭据；没有就是原连接默认的那一份 */
  shared_name?: string;
  created_at: string;
}

export interface MyConnectionItem {
  id: number;
  slug: string;
  title: string;
  description: string;
  enabled: boolean;
  tools: string[];
  tools_total: number;
  credential?: MyCredential | null;
  state: string;
}

/** 连接来自声明式扩展：清单和接口文档一起定版，不能在连接页面上单独改。 */
export interface ConnExtension {
  id: string;
  version: string;
  digest: string;
  manifest: string;
  kind?: string;
  service_url?: string;
  /** 管理员统一设置的参数值（fill: admin） */
  admin?: Record<string, unknown>;
}

export interface ExtDiagnostic {
  code: string;
  severity: "error" | "warning" | "info";
  where: string;
  message: string;
  fix?: string;
}

export interface ExtToolInfo {
  name: string;
  readOnly: boolean;
  method?: string;
  path?: string;
  listed: boolean;
  fixed?: { name: string; fill: "app" | "admin"; label?: string; default?: unknown }[];
  keep?: string[];
}

export interface ExtAdminParam {
  key: string;
  label: string;
  type?: string;
  enum?: unknown[];
  default?: unknown;
  tools: string[];
}

/** 安装前给管理员看的计划：检查结果、要设置的参数、新装还是升级、升级时变了什么。 */
export interface ExtPlan {
  check: {
    ok: boolean;
    identity?: string;
    kind?: string;
    digest?: string;
    servers?: string[];
    credential?: { mode: "shared" | "user_secret" | "ee_jwt" | "oauth"; header?: string; audience?: string; claims?: string[]; sharedHeader?: string };
    tools?: ExtToolInfo[];
    errors: number;
    warnings: number;
    results: ExtDiagnostic[];
  };
  name: string;
  description?: string;
  admin_params: ExtAdminParam[];
  slug: string;
  existing?: { id: number; slug: string; title: string; version: string; url?: string };
  changes: string[];
  sensitive: string[];
  admin?: Record<string, unknown>;
  /** declarative / service（docs/plugins.md §4） */
  kind?: "declarative" | "service";
  service_url?: string;
  /** 服务扩展：管理员要填的配置（清单 config） */
  config?: ExtConfigField[];
  /** 升级时原来填的配置；secret 类型不回显 */
  config_values?: Record<string, unknown>;
  capabilities?: string[];
  permissions?: Record<string, unknown>;
  /** 会交给扩展的凭据（§7.4），给管理员看 */
  handover?: string[];
  /** oauth 模式要管理员填 OAuth 客户端 */
  oauth_client?: boolean;
  oauth_client_id?: string;
  /** 扩展带进来的字段（access-control.md §6.0） */
  fields?: { object: string; key: string; label: unknown; type: string; options?: string[]; access?: boolean }[];
}

export type ExtText = string | { zh?: string; en?: string };

export interface ExtConfigField {
  key: string;
  type: "text" | "secret" | "url" | "select" | "boolean" | "app";
  label: ExtText;
  help?: ExtText;
  required?: boolean;
  default?: unknown;
  /** 选项数组，或 "dynamic"（扩展的 options 接口给） */
  options?: (string | { value: string; label?: ExtText })[] | "dynamic";
}

/** 上传的扩展：zip 包（base64），或几个文件（相对路径 → 文本），或服务扩展的地址。 */
export type ExtPackage = { zip: string } | { files: Record<string, string> } | { service_url: string };

export interface ExtInstallReq {
  slug?: string;
  url?: string;
  auth?: { type: "none" | "bearer" | "header"; header?: string };
  secret?: string;
  admin?: Record<string, unknown>;
  confirm?: boolean;
  /** 服务扩展：清单 config 的值；secret 留空表示沿用原来的 */
  config?: Record<string, unknown>;
  oauth_client_id?: string;
  oauth_client_secret?: string;
}

/** 连接上的员工身份设置：ee_jwt 由 dsh-neigong 每次现签，user_secret 由员工自己填。 */
export interface UserAuth {
  mode: "ee_jwt" | "user_secret" | "oauth";
  header?: string;
  audience?: string;
  claims?: string[];
  field_keys?: string[];
  hint?: string;
}

export interface IdentityMap {
  mode?: "none" | "explicit" | "user_field" | "email" | "username";
  field_key?: string;
  require_mapped?: boolean;
  impersonate_header?: string;
}

export interface ConnectionIdentity {
  asset_id: number;
  user_id: number;
  username?: string;
  display_name?: string;
  department?: string;
  external_user_id: string;
  external_username?: string;
  external_dept_id?: string;
  source: string;
  updated_at: string;
}

export interface UserIdentityBinding {
  id: number;
  user_id: number;
  provider: string;
  issuer: string;
  external_id: string;
  username?: string;
  email?: string;
  updated_at: string;
}

export interface TransferLeftoverFeature {
  grant_id: number;
  feature: string;
  feature_name?: string;
  reason?: string;
  created_at: string;
}

export interface TransferLeftovers {
  assets: { asset_id: number; kind: string; slug: string; title: string; owner_department_id?: number; owner_department_name?: string; reason: string }[];
  credentials: { asset_id: number; slug: string; title: string; hint?: string; reason: string }[];
  identities: { asset_id: number; slug: string; title: string; external_user_id: string; reason: string }[];
  features?: TransferLeftoverFeature[];
}

export interface FeaturePolicy {
  feature: string;
  name: string;
  group: string;
  description: string;
  default_mode: "whitelist" | "all_except";
  delegatable: boolean;
  updated_by?: number;
  updated_at?: string;
}

export interface FeatureGrant {
  id: number;
  feature: string;
  target_type: "global_role" | "department" | "project" | "user";
  target_id: number;
  target_name?: string;
  effect: "allow" | "deny";
  include_descendants: boolean;
  scoped_role_id?: number | null;
  scoped_role_name?: string;
  bound_scope_type?: "" | "department" | "project";
  bound_scope_id?: number;
  bound_scope_name?: string;
  starts_at?: string | null;
  expires_at?: string | null;
  reason?: string;
  granted_by?: number;
  granted_by_name?: string;
  created_at: string;
}

export interface ScopedAdminGrant {
  id: number;
  user_id: number;
  username?: string;
  display_name?: string;
  scope_type: "department" | "project";
  scope_id: number;
  scope_name?: string;
  include_descendants: boolean;
  delegated_features: string[];
  can_approve_requests: boolean;
  starts_at?: string | null;
  expires_at?: string | null;
  reason?: string;
  granted_by?: number;
  granted_by_name?: string;
  created_at: string;
}

export interface FeatureRequestItem {
  id: number;
  user_id: number;
  username?: string;
  display_name?: string;
  feature: string;
  scope_type?: string;
  scope_id?: number;
  scope_name?: string;
  reason: string;
  requested_days: number;
  status: "pending" | "approved" | "rejected" | "cancelled";
  reviewed_by?: number;
  reviewer_name?: string;
  reviewed_at?: string;
  review_note?: string;
  grant_id?: number;
  created_at: string;
}

/** 员工在一个连接上看到的自己的凭据状态。 */
export interface MyCredential {
  /** oauth：filled 表示已经授权过 */
  mode: "ee_jwt" | "user_secret" | "oauth";
  hint?: string;
  filled: boolean;
  tail?: string;
  updated_at?: string;
}

export interface CredentialHolder {
  user_id: number;
  username: string;
  display_name: string;
  department: string;
  updated_at: string;
}

export interface EeJwtInfo {
  issuer: string;
  jwks_url: string;
  lifetime_seconds: number;
  claims: string[];
  rotate_delay_seconds: number;
  keys: { kid: string; created_at: string; active_at: string; state: "active" | "pending" | "retired" }[];
}

/** 应用依赖的一项与当前员工的状态（M7）。 */
export interface AppDep {
  kind: "skill" | "connection" | "plugin";
  slug: string;
  title: string;
  id?: number;
  status: "ok" | "off" | "missing" | "partial" | "gone";
  tools?: number;
  tools_total?: number;
  request?: AccessRequest;
}

/** 一条权限申请：连接或技能。 */
export interface AccessRequest {
  id: number;
  kind: "connection" | "skill" | "app";
  user_id: number;
  username: string;
  user_name: string;
  department: string;
  asset_id: number;
  slug: string;
  title: string;
  app_id: number;
  app_slug: string;
  app_title: string;
  reason: string;
  status: "pending" | "approved" | "rejected";
  note: string;
  handled_at: string | null;
  created_at: string;
}

export interface AccessTarget {
  kind: AccessRequest["kind"];
  slug: string;
  title: string;
  description: string;
  allowed: boolean;
  id?: number;
  request?: AccessRequest;
  app?: { slug: string; title: string };
}

/** 用到某项原料的应用（M5）。 */
export interface UsedByApp {
  id: number;
  slug: string;
  title: string;
  icon?: string;
}

/** 导入应用文件的报告：每项依赖是新建、沿用还是缺少。 */
export interface ImportReport {
  asset: { id: number; slug: string; owner_department_id?: number };
  version?: number;
  mode?: "create" | "upgrade";
  status?: string;
  report: { kind: string; slug: string; title?: string; result: "created" | "reused" | "missing" | "skipped"; note?: string }[];
  removed_widgets: number;
}

/** 导入应用文件前的预检结果（POST /api/hub/import/check），不落库。 */
export interface AppImportCheck {
  app: {
    slug: string;
    title: string;
    description?: string;
    icon?: string;
    launch?: string;
    has_web: boolean;
    has_workbench: boolean;
    table_count: number;
    plugins?: string[];
  };
  existing_app?: {
    id: number;
    slug: string;
    title: string;
    live_version: number;
    pending: number;
    owner_department_id: number;
    owner_dept: string;
    can_upgrade: boolean;
  };
  suggested_slug: string;
  report: { kind: string; slug: string; title?: string; result: "created" | "reused" | "missing" | "skipped"; note?: string }[];
  will_remove_widgets: number;
  can_upgrade: boolean;
  can_admin_assign_any: boolean;
  spec_error?: string;
}

export interface AssetDetail {
  asset: HubAsset;
  deps?: AppDep[];
  used_by?: UsedByApp[];
  versions?: AssetVersion[];
  tools?: ConnectionTool[];
  calls?: ConnectionCall[];
  server_name?: string;
  my_credential?: MyCredential;
  feedback?: { up: number; down: number; up_30d: number };
  questions?: { id: number; signal: string; question: string; count: number; last_at: string }[];
}

export interface PluginPolicy {
  name: string;
  scope: Scope;
  delivery: Delivery;
}

export interface AssetReviewItem {
  asset: HubAsset;
  version: number;
  spec: AssetSpec;
  previous: AssetSpec | null;
  previous_version: number;
  publisher: string;
  publisher_name: string;
  department: string;
  created_at: string;
}

export interface ScopeReviewItem {
  asset: HubAsset;
  spec: AssetSpec;
  scope: Scope;
  requested: Scope;
  publisher: string;
  publisher_name: string;
  department: string;
  created_at: string | null;
}

export interface AssetCreate {
  owner_department_id?: number;
  kind: AssetKind;
  slug: string;
  category?: string;
  spec: AssetSpec;
  scope?: Scope;
  delivery?: Delivery;
  secret?: string;
}

export interface ConnTestResult {
  ok: boolean;
  error?: string;
  tools?: ConnectionTool[];
  instructions?: string;
  base_url?: string;
  latency_ms?: number;
}

export interface ConnectInfo {
  package: string;
  version: string;
  ready: boolean;
  enabled: boolean;
  token_env: string;
  profile: string;
  server_name: string;
  tarball_url?: string;
  error?: string;
}

export interface ConnectState {
  package: string;
  version: string;
  hash: string;
  base_url: string;
  published_at: string;
  error?: string;
}

export interface SetupStep {
  id: string;
  title: string;
  done: boolean;
  optional?: boolean;
  detail?: string;
  how?: string;
}

/** 示例内容里的一项：created 这次新建 / exists 已经有了 / missing 还没有 / failed 没建成。 */
export interface DemoItem {
  kind: "connection" | "skill" | "prompt" | "app" | "user";
  slug: string;
  title: string;
  result: "created" | "exists" | "missing" | "failed";
  error?: string;
}

export interface DemoGuideStep {
  username: string;
  display_name: string;
  department: string;
  title: string;
  app: string;
  app_title: string;
  try: string;
}

export interface DemoStatus {
  items: DemoItem[];
  imported: boolean;
  /** 还有没有可清除的示例数据 */
  present: boolean;
  guide: DemoGuideStep[];
}

export interface DemoImport {
  items: DemoItem[];
  accounts: { username: string; display_name: string; department: string; title: string; password?: string }[];
  usage_rows: number;
  guide: DemoGuideStep[];
}

export interface SetupStatus {
  steps: SetupStep[];
  required_done: boolean;
  next: string;
  install_command?: string;
  onboarding?: string;
}

export interface ImportResult {
  packages: number;
  added: number;
  existing: number;
  pending: number;
  skipped: string[];
}

const kinds: PluginKind[] = ["skill", "connector", "plugin"];

/** 接口里的能力 → 页面组件用的 Plugin。 */
export function toPlugin(c: CatalogPlugin): Plugin {
  const t = c.published_at ?? c.updated_at;
  return {
    name: c.name,
    title: c.title || c.name,
    description: c.description,
    author: c.origin === "internal" ? c.owner_name || c.owner || c.author : c.author,
    icon: c.icon || null,
    homepage: c.homepage || null,
    repository: c.repository || null,
    category: c.category,
    kind: kinds.includes(c.kind as PluginKind) ? (c.kind as PluginKind) : undefined,
    featured: c.featured,
    stars: c.stars ?? 0,
    score: c.score,
    version: c.version,
    publishedAt: t ? Math.floor(new Date(t).getTime() / 1000) : 0,
    origin: c.origin,
    installs: c.installs,
    depCount: c.dep_count ?? 0,
    sizeKb: Math.round((c.closure_size ?? c.size) / 1024),
    offlineReady: c.offline_ready ?? !c.has_install_script,
    hasInstallScript: c.has_install_script,
    status: c.status,
    department: c.department || undefined,
    owner: c.owner || undefined,
    pending: c.pending,
  };
}

const encName = (name: string) => encodeURIComponent(name);

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

/** 会话失效（401）时通知 AuthProvider 回到登录页。 */
let onUnauthorized: (() => void) | null = null;
export function setUnauthorizedHandler(fn: (() => void) | null) {
  onUnauthorized = fn;
}

/** 当前会话已被降权或不再具备后台访问资格（403）时通知 AuthProvider 清理并退出。 */
let onConsoleForbidden: ((message: string) => void) | null = null;
export function setConsoleForbiddenHandler(fn: ((message: string) => void) | null) {
  onConsoleForbidden = fn;
}

export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  opts: { silent401?: boolean; silent403?: boolean; raw?: { body: Blob | ArrayBuffer | FormData; type?: string } } = {},
): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      credentials: "same-origin",
      headers: opts.raw ? (opts.raw.type ? { "Content-Type": opts.raw.type } : undefined) : body === undefined ? undefined : { "Content-Type": "application/json" },
      body: opts.raw ? opts.raw.body : body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, i18n.t("api.unreachable"));
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    // 代理到不了后端时 Vite 返回的是纯文本
  }
  if (!res.ok) {
    if (res.status === 401 && !opts.silent401) onUnauthorized?.();
    const msg =
      (data as { error?: string } | null)?.error ??
      (res.status >= 500 ? i18n.t("api.serverError") : i18n.t("api.requestFailed", { status: res.status }));
    if (res.status === 403 && !opts.silent403 && (msg.includes("管理后台仅限管理员") || path === "/api/me/menus")) {
      onConsoleForbidden?.(msg);
    }
    throw new ApiError(res.status, msg);
  }
  return data as T;
}

export interface NamedSharedCredential {
  asset_id: number;
  name: string;
  secret_hint: string;
  created_at?: string;
  updated_at?: string;
}
export interface SharedCredentialsResp {
  default_name: string;
  legacy_hint: string;
  credentials: NamedSharedCredential[];
  count: number;
}

export const api = {
  /** 演示站：一键以示例员工的身份登录 */
  demoLogin: (username: string) => request<Me>("POST", "/api/auth/demo-login", { username }),
  login: (username: string, password: string) =>
    request<Me>("POST", "/api/admin/login", { username, password }, { silent401: true, silent403: true }),
  /** 员工浏览器个人授权登录（用于 /device 与 /confirm/:id）：管理员给完整会话，普通员工给短期受限会话 */
  authorizeLogin: (username: string, password: string) =>
    request<Me>("POST", "/api/auth/authorize-login", { username, password }, { silent401: true, silent403: true }),
  logout: () => request<void>("POST", "/api/auth/logout"),
  me: () => request<Me>("GET", "/api/auth/me", undefined, { silent401: true, silent403: true }),
  myMenus: () => request<{ menus: Menu[] }>("GET", "/api/me/menus").then((r) => r.menus),
  changePassword: (old_password: string, new_password: string) =>
    request<void>("POST", "/api/auth/password", { old_password, new_password }),
  createDeviceCode: (input: { client_name: string; client_os: string; client_version: string }) =>
    request<DeviceCodeResponse>("POST", "/api/device/code", input),
  pollDeviceToken: (device_code: string) => request<{ access_token: string; scopes: string[]; user: { username: string; department: string }; expires_at: string }>("POST", "/api/device/token", { device_code }),
  deviceInfo: (code: string) => request<DeviceInfo>("GET", `/api/device/${encodeURIComponent(code)}`),
  approveDevice: (code: string, approve: boolean) => request<{ status: string; connection_link?: string }>("POST", `/api/device/${encodeURIComponent(code)}`, { approve }),

  myKeys: () => request<{ keys: ApiKey[]; quota: MyQuota }>("GET", "/api/me/keys"),
  createMyKey: (k: { name: string; expires_at?: string }) =>
    request<{ key: string; api_key: ApiKey }>("POST", "/api/me/keys", k),
  revokeMyKey: (id: number) => request<void>("DELETE", `/api/me/keys/${id}`),
  myTokens: () => request<{ tokens: TokenView[] }>("GET", "/api/me/tokens").then((r) => r.tokens),
  createMyToken: (input: TokenInput) => request<{ token: string; info: TokenView }>("POST", "/api/me/tokens", input),
  revokeMyToken: (id: string) => request<void>("DELETE", `/api/me/tokens/${id}`),
  elevateToken: (id: string, password: string, hours: 1 | 8) => request<{ admin_until: string }>("POST", `/api/me/tokens/${id}/elevate`, { password, hours }),
  endElevation: (id: string) => request<void>("DELETE", `/api/me/tokens/${id}/elevate`),

  users: () => request<{ users: User[] }>("GET", "/api/admin/users").then((r) => r.users),
  /** role_ids 不传时给默认的「员工」角色；auth_source 为 ldap 时不设密码。 */
  createUser: (u: {
    username: string;
    password?: string;
    display_name: string;
    department: string;
    department_id?: number;
    role_ids?: number[];
    auth_source?: "local" | "ldap" | "oidc";
    account_type?: "human" | "bot";
    owner_id?: number;
  }) => request<User | { user: User; change_request: { id: number } }>("POST", "/api/admin/users", u),
  updateUser: (id: number, patch: Partial<{ display_name: string; department: string; disabled: boolean; password: string; unbind_identity: boolean }>) =>
    request<User>("PATCH", `/api/admin/users/${id}`, patch),
  setUserRoles: (id: number, role_ids: number[]) =>
    request<{ roles: RoleRef[] } | { change_request: { id: number } }>("PUT", `/api/admin/users/${id}/roles`, { role_ids }),

  /** 邀请码：明文只在 createInvite 的响应里出现一次 */
  invites: () => request<{ invites: Invite[] }>("GET", "/api/admin/invites").then((r) => r.invites),
  createInvite: (input: { note?: string; max_uses?: number; expires_hours?: number; preset_department_id?: number; preset_role_ids?: number[] }) =>
    request<{ code: string; invite: Invite }>("POST", "/api/admin/invites", input),
  revokeInvite: (id: number) => request<{ ok: boolean }>("DELETE", `/api/admin/invites/${id}`),

  permissions: () => request<{ permissions: Permission[] }>("GET", "/api/admin/permissions").then((r) => r.permissions),
  createPermission: (p: { code: string; name: string; group: string; description: string }) =>
    request<Permission>("POST", "/api/admin/permissions", p),
  deletePermission: (code: string) => request<void>("DELETE", `/api/admin/permissions/${encodeURIComponent(code)}`),
  roles: () => request<{ roles: Role[] }>("GET", "/api/admin/roles").then((r) => r.roles),
  createRole: (r: { code: string; name: string; description: string; permissions: string[] }) =>
    request<Role>("POST", "/api/admin/roles", r),
  updateRole: (id: number, patch: Partial<{ name: string; description: string; permissions: string[] }>) =>
    request<Role>("PATCH", `/api/admin/roles/${id}`, patch),
  deleteRole: (id: number) => request<void>("DELETE", `/api/admin/roles/${id}`),

  menus: () => request<{ menus: Menu[] }>("GET", "/api/admin/menus").then((r) => r.menus),
  createMenu: (m: MenuInput) => request<Menu>("POST", "/api/admin/menus", m),
  updateMenu: (id: number, m: MenuInput) => request<Menu>("PATCH", `/api/admin/menus/${id}`, m),
  deleteMenu: (id: number) => request<void>("DELETE", `/api/admin/menus/${id}`),
  reorderMenus: (items: { id: number; parent_id: number | null; sort: number }[]) =>
    request<void>("PUT", "/api/admin/menus/order", { items }),
  resetMenus: () => request<{ menus: Menu[] }>("POST", "/api/admin/menus/reset").then((r) => r.menus),
  /** 整份替换额度：显式 null 表示不限额 / 全部模型 / 永不过期。 */
  updateUserQuota: (
    id: number,
    patch: {
      monthly_token_limit?: number | null;
      monthly_cost_limit_fen?: number | null;
      allowed_models?: string[] | null;
      quota_expires_at?: string | null;
    },
  ) => request<User>("PATCH", `/api/admin/users/${id}/quota`, patch),

  providers: () => request<{ providers: Provider[] }>("GET", "/api/admin/providers").then((r) => r.providers),
  createProvider: (p: { name: string; vendor: string; base_url: string; api_key: string; priority: number; models?: string[] }) =>
    request<Provider>("POST", "/api/admin/providers", p),
  updateProvider: (
    id: number,
    patch: Partial<{ vendor: string; base_url: string; api_key: string; priority: number; enabled: boolean }>,
  ) => request<Provider>("PATCH", `/api/admin/providers/${id}`, patch),
  deleteProvider: (id: number) => request<void>("DELETE", `/api/admin/providers/${id}`),
  checkProvider: (id: number) => request<CheckResult>("POST", `/api/admin/providers/${id}/check`),

  models: () => request<{ models: Model[] }>("GET", "/api/admin/models").then((r) => r.models),
  createModels: (provider_id: number, items: { upstream_model: string; name?: string; display_name?: string }[]) =>
    request<{ created: Model[]; skipped: string[] }>("POST", "/api/admin/models", { provider_id, items }),
  updateModel: (
    id: number,
    patch: Partial<{
      name: string;
      upstream_model: string;
      display_name: string;
      enabled: boolean;
      capabilities: ModelCapabilities;
      input_price_fen_per_m: number;
      output_price_fen_per_m: number;
    }>,
  ) => request<Model>("PATCH", `/api/admin/models/${id}`, patch),
  deleteModel: (id: number) => request<void>("DELETE", `/api/admin/models/${id}`),

  keys: () => request<{ keys: ApiKey[] }>("GET", "/api/admin/keys").then((r) => r.keys),
  issueKey: (k: { user_id: number; name: string; expires_at?: string }) =>
    request<{ key: string; api_key: ApiKey }>("POST", "/api/admin/keys", k),
  revokeKey: (id: number) => request<void>("DELETE", `/api/admin/keys/${id}`),
  adminTokens: (query = "") => request<{ tokens: TokenView[] }>(`GET`, `/api/admin/tokens${query}`).then((r) => r.tokens),
  issueToken: (input: TokenInput) => request<{ token: string; info: TokenView }>("POST", "/api/admin/tokens", input),
  adminClients: () => request<{ clients: ApiClientView[] }>("GET", "/api/admin/clients").then((r) => r.clients),
  createClient: (input: ApiClientInput) => request<{ client_id: string; client_secret: string; info: ApiClientView }>("POST", "/api/admin/clients", input),
  revokeClient: (id: string) => request<void>("DELETE", `/api/admin/clients/${id}`),
  rotateClientSecret: (id: string) => request<{ client_id: string; client_secret: string }>("POST", `/api/admin/clients/${id}/rotate`),
  revokeTokens: (input: { ids?: string[]; user_id?: number; client_name?: string; department?: string }) =>
    request<{ revoked: number }>("POST", "/api/admin/tokens/revoke", input),

  authMethods: () => request<{ ldap: boolean; oidc: { name: string } | null; demo: DemoSite | null }>("GET", "/api/auth/methods", undefined, { silent401: true }),
  oidc: () => request<OidcView>("GET", "/api/admin/auth/oidc"),
  saveOidc: (c: OidcInput) => request<OidcView>("PUT", "/api/admin/auth/oidc", c),
  testOidc: (c: OidcInput) => request<OidcTestResult>("POST", "/api/admin/auth/oidc/test", c),
  feishuSyncStatus: () => request<{ last: FeishuSyncResult | null }>("GET", "/api/admin/auth/feishu/sync"),
  syncFeishu: () => request<FeishuSyncResult>("POST", "/api/admin/auth/feishu/sync"),
  feishuWorkspaceURL: (next: string) => request<{ url: string; next: string }>("GET", `/api/admin/auth/feishu/workspace-url?next=${encodeURIComponent(next)}`),
  monthlyReport: (month: string) =>
    request<MonthlyReport>("GET", `/api/admin/report/monthly?month=${encodeURIComponent(month)}&tz=${-new Date().getTimezoneOffset()}`),
  saveReportParams: (p: ReportParams) => request<ReportParams>("PUT", "/api/admin/report/params", p),
  ldap: () => request<LdapView>("GET", "/api/admin/auth/ldap"),
  saveLdap: (c: LdapInput) => request<LdapView>("PUT", "/api/admin/auth/ldap", c),
  testLdap: (c: LdapInput & { testUsername?: string; testPassword?: string }) =>
    request<LdapTestResult>("POST", "/api/admin/auth/ldap/test", c),
  syncLdap: () => request<LdapSyncResult>("POST", "/api/admin/auth/ldap/sync"),

  /** tz 为本地时区相对 UTC 的分钟数（东八区 480），按本地日期分天。 */
  stats: (days: number, groupBy?: "token") => request<Stats>("GET", `/api/admin/stats?days=${days}&tz=${-new Date().getTimezoneOffset()}${groupBy ? `&group_by=${groupBy}` : ""}`),
  adminOnboarding: () => request<OnboardingStatus>("GET", "/api/admin/onboarding"),
  myOverview: () => request<MyOverview>("GET", "/api/me/overview"),
  audit: (q: AuditQuery = {}) => {
    const params = new URLSearchParams();
    for (const [k, v] of Object.entries(q)) if (v !== undefined && v !== "") params.set(k, String(v));
    return request<{ logs: AuditLog[] }>("GET", `/api/admin/audit?${params}`).then((r) => r.logs);
  },

  hub: () => request<{ assets: HubAsset[]; plugin_policies: Record<string, PluginPolicy> }>("GET", "/api/hub"),
  hubAsset: (id: number) => request<AssetDetail>("GET", `/api/hub/${id}`),
  appTables: (slug: string) => request<{ tables: AppTableInfo[]; admin: boolean; row_limit: number }>("GET", `/api/apps/${encodeURIComponent(slug)}/data`),
  appRows: (slug: string, table: string, params: { q?: string; limit?: number; offset?: number } = {}) => {
    const q = new URLSearchParams();
    if (params.q) q.set("q", params.q);
    if (params.limit) q.set("limit", String(params.limit));
    if (params.offset) q.set("offset", String(params.offset));
    return request<{ total: number; items: AppRow[] }>("GET", `/api/apps/${encodeURIComponent(slug)}/data/${encodeURIComponent(table)}?${q}`);
  },
  appInsertRow: (slug: string, table: string, row: Record<string, unknown>) =>
    request<{ items: AppRow[] }>("POST", `/api/apps/${encodeURIComponent(slug)}/data/${encodeURIComponent(table)}`, { row }),
  appUpdateRow: (slug: string, table: string, id: number, row: Record<string, unknown>) =>
    request<{ item: AppRow }>("PATCH", `/api/apps/${encodeURIComponent(slug)}/data/${encodeURIComponent(table)}/${id}`, { row }),
  appDeleteRow: (slug: string, table: string, id: number) =>
    request<void>("DELETE", `/api/apps/${encodeURIComponent(slug)}/data/${encodeURIComponent(table)}/${id}`),
  webApp: (slug: string) => request<WebApp>("GET", `/api/me/apps/${encodeURIComponent(slug)}/web`),
  webAppSource: (slug: string, pane: string, widget: number) =>
    request<{ value?: unknown; forbidden?: boolean; error?: string }>("POST", `/api/me/apps/${encodeURIComponent(slug)}/source`, { pane, widget }),
  appExportUrl: (slug: string, table: string) => `/api/apps/${encodeURIComponent(slug)}/data/${encodeURIComponent(table)}/export`,
  createAsset: (a: AssetCreate) =>
    request<{ asset: HubAsset; status: AssetVersion["status"]; tools?: number; sync_error?: string }>("POST", "/api/hub", a),
  newAssetVersion: (id: number, spec: AssetSpec, secret?: string) =>
    request<{ version: number; status: AssetVersion["status"]; tools?: number; sync_error?: string }>("POST", `/api/hub/${id}/versions`, {
      spec,
      ...(secret !== undefined ? { secret } : {}),
    }),
  patchAsset: (id: number, p: Partial<{ category: string; scope: Scope; delivery: Delivery; status: "active" | "unpublished"; note: string }>) =>
    request<HubAsset>("PATCH", `/api/hub/${id}`, p),
  updateOwnership: (id: number, o: { owner_kind: "user" | "dept"; owner_dept?: string; maintainers?: number[] }) =>
    request<HubAsset>("PUT", `/api/hub/${id}/ownership`, o),
  deleteAsset: (id: number) => request<void>("DELETE", `/api/hub/${id}`),
  workbenchPreview: (app: string, source: unknown) =>
    request<{ value?: unknown; forbidden?: boolean; error?: string; note?: string }>("POST", "/api/me/workbench-preview", { app, source }),
  appDraft: (from: "connection", slug: string) =>
    request<{ slug: string; spec: AssetSpec; notes: string[] }>("POST", "/api/me/app-drafts", { from, slug }),
  appFileUrl: (id: number, docs: boolean) => `/api/hub/${id}/export${docs ? "?docs=1" : ""}`,
  checkImportApp: (file: unknown, slug?: string, owner_department_id?: number) =>
    request<AppImportCheck>("POST", "/api/hub/import/check", { file, slug, owner_department_id }),
  importApp: (
    file: unknown,
    slug?: string,
    owner_department_id?: number,
    opts?: { mode?: "create" | "upgrade"; submit?: boolean },
  ) =>
    request<ImportReport>("POST", "/api/hub/import", {
      file,
      slug,
      owner_department_id,
      ...(opts?.mode ? { mode: opts.mode } : {}),
      ...(opts?.submit ? { submit: true } : {}),
    }),
  accessTarget: (kind: string, slug: string, app?: string) =>
    request<AccessTarget>("GET", `/api/me/access-target?${new URLSearchParams({ kind, slug, ...(app ? { app } : {}) })}`),
  myAccessRequests: () => request<{ mine: AccessRequest[]; to_review: AccessRequest[] }>("GET", "/api/me/access-requests"),
  requestAccess: (r: { kind: string; slug: string; app?: string; reason?: string }) =>
    request<{ id: number; status: string; already_pending: boolean; title: string }>("POST", "/api/me/access-requests", r),
  resolveAccess: (id: number, decision: "approve" | "reject", note = "") =>
    request<{ status: string }>("POST", `/api/me/access-requests/${id}`, { decision, note }),
  subscribe: (id: number) => request<void>("POST", `/api/hub/${id}/subscription`),
  unsubscribe: (id: number) => request<void>("DELETE", `/api/hub/${id}/subscription`),
  hubReviewQueue: () => request<{ items: AssetReviewItem[] }>("GET", "/api/admin/hub/review").then((r) => r.items),
  hubReview: () => request<{ items: AssetReviewItem[]; scopes: ScopeReviewItem[] }>("GET", "/api/admin/hub/review"),
  reviewScope: (r: { asset_id: number; action: "approve" | "reject"; note?: string }) => request<void>("POST", "/api/admin/hub/scope-review", { note: "", ...r }),
  reviewAsset: (r: { asset_id: number; version: number; action: "approve" | "reject"; note?: string }) =>
    request<void>("POST", "/api/admin/hub/review", { note: "", ...r }),
  setPluginPolicy: (name: string, p: { scope: Scope; delivery: Delivery }) =>
    request<PluginPolicy>("PUT", `/api/admin/plugin-policies/${encName(name)}`, p),
  sharedCredentials: (id: number) => request<SharedCredentialsResp>("GET", `/api/admin/connections/${id}/shared-credentials`),
  saveSharedCredential: (id: number, name: string, secret: string) =>
    request<NamedSharedCredential>("PUT", `/api/admin/connections/${id}/shared-credentials/${encodeURIComponent(name)}`, { secret }),
  deleteSharedCredential: (id: number, name: string) => request<void>("DELETE", `/api/admin/connections/${id}/shared-credentials/${encodeURIComponent(name)}`),
  testConnection: (spec: AssetSpec, secret?: string, id?: number, slug?: string) =>
    request<ConnTestResult>("POST", "/api/admin/connections/test", { spec, ...(secret !== undefined ? { secret } : {}), ...(id ? { id } : {}), ...(slug ? { slug } : {}) }),
  checkExtension: (pkg: ExtPackage) => request<ExtPlan>("POST", "/api/admin/extensions/check", pkg),
  installExtension: (pkg: ExtPackage, r: ExtInstallReq) =>
    request<{ asset: { id: number; slug: string }; identity: string; tools?: number; sync_error?: string; upgraded_from?: string }>("POST", "/api/admin/extensions/install", { ...pkg, ...r }),
  syncConnection: (id: number) => request<{ ok: boolean; tools?: number; error?: string }>("POST", `/api/admin/connections/${id}/sync`),
  setConnectionTool: (id: number, name: string, p: { enabled: boolean; roles: number[]; department_ids?: number[] }) =>
    request<void>("PATCH", `/api/admin/connections/${id}/tools/${encodeURIComponent(name)}`, p),
  myConnections: () => request<{ connections: MyConnectionItem[] }>("GET", "/api/me/connections").then((r) => r.connections),
  setMyCredential: (id: number, secret: string) => request<void>("PUT", `/api/me/connections/${id}/credential`, { secret }),
  deleteMyCredential: (id: number) => request<void>("DELETE", `/api/me/connections/${id}/credential`),
  connCredentials: (id: number) => request<{ holders: CredentialHolder[] }>("GET", `/api/admin/connections/${id}/credentials`).then((r) => r.holders),
  revokeConnCredential: (id: number, userId: number) => request<void>("DELETE", `/api/admin/connections/${id}/credentials/${userId}`),
  connIdentities: (id: number) => request<{ items: ConnectionIdentity[] }>("GET", `/api/admin/connections/${id}/identities`).then((r) => r.items),
  putConnIdentity: (id: number, userId: number, p: { external_user_id: string; external_username?: string; external_dept_id?: string }) =>
    request<{ ok: boolean }>("PUT", `/api/admin/connections/${id}/identities/${userId}`, p),
  bulkConnIdentities: (id: number, p: { csv?: string; items?: { username?: string; email?: string; external_user_id: string; external_username?: string; external_dept_id?: string }[] }) =>
    request<{ upserted: number; errors?: string[] }>("POST", `/api/admin/connections/${id}/identities/bulk`, p),
  deleteConnIdentity: (id: number, userId: number) => request<void>("DELETE", `/api/admin/connections/${id}/identities/${userId}`),
  userIdentities: (userId: number) => request<{ identities: UserIdentityBinding[] }>("GET", `/api/admin/users/${userId}/identities`).then((r) => r.identities),
  addUserIdentity: (userId: number, p: { provider: string; issuer?: string; external_id: string; username?: string; email?: string }) =>
    request<UserIdentityBinding>("POST", `/api/admin/users/${userId}/identities`, p),
  deleteUserIdentity: (userId: number, identId: number) => request<void>("DELETE", `/api/admin/users/${userId}/identities/${identId}`),
  userTransferAudit: (userId: number) => request<TransferLeftovers>("GET", `/api/admin/users/${userId}/transfer-audit`),
  userTransferCleanup: (userId: number, p: { all?: boolean; asset_ids?: number[]; credential_asset_ids?: number[]; identity_asset_ids?: number[]; feature_grant_ids?: number[] }) =>
    request<{ revoked_assets: number; revoked_credentials: number; revoked_identities: number; revoked_features?: number; remaining: TransferLeftovers }>("POST", `/api/admin/users/${userId}/transfer-cleanup`, p),
  featurePolicies: () => request<{ policies: FeaturePolicy[] }>("GET", "/api/admin/features").then((r) => r.policies),
  updateFeaturePolicy: (feature: string, body: { default_mode: "whitelist" | "all_except"; description?: string }) =>
    request<FeaturePolicy>("PUT", `/api/admin/features/${encodeURIComponent(feature)}/policy`, body),
  featureGrants: (params?: { feature?: string; target_type?: string; target_id?: number }) => {
    const qs = new URLSearchParams();
    if (params?.feature) qs.set("feature", params.feature);
    if (params?.target_type) qs.set("target_type", params.target_type);
    if (params?.target_id) qs.set("target_id", String(params.target_id));
    const q = qs.toString();
    return request<{ grants: FeatureGrant[] }>("GET", `/api/admin/features/grants${q ? "?" + q : ""}`).then((r) => r.grants);
  },
  createFeatureGrant: (body: {
    feature: string;
    target_type: "global_role" | "department" | "project" | "user";
    target_id: number;
    effect: "allow" | "deny";
    include_descendants?: boolean;
    scoped_role_id?: number | null;
    bound_scope_type?: "" | "department" | "project";
    bound_scope_id?: number;
    expires_at?: string | null;
    reason?: string;
  }) => request<FeatureGrant>("POST", "/api/admin/features/grants", body),
  revokeFeatureGrant: (id: number) => request<void>("DELETE", `/api/admin/features/grants/${id}`),
  scopedAdmins: (userId?: number) =>
    request<{ scoped_admins: ScopedAdminGrant[] }>("GET", `/api/admin/scoped-admins${userId ? `?user_id=${userId}` : ""}`).then((r) => r.scoped_admins),
  createScopedAdmin: (body: {
    user_id: number;
    scope_type: "department" | "project";
    scope_id: number;
    include_descendants?: boolean;
    delegated_features: string[];
    can_approve_requests?: boolean;
    expires_at?: string | null;
    reason?: string;
  }) => request<ScopedAdminGrant>("POST", "/api/admin/scoped-admins", body),
  revokeScopedAdmin: (id: number) => request<void>("DELETE", `/api/admin/scoped-admins/${id}`),
  adminFeatureRequests: (status?: string) =>
    request<{ requests: FeatureRequestItem[] }>("GET", `/api/admin/feature-requests${status ? `?status=${encodeURIComponent(status)}` : ""}`).then((r) => r.requests),
  decideFeatureRequest: (
    id: number,
    body: { action: "approve" | "reject"; note?: string; days?: number; bound_scope_type?: string; bound_scope_id?: number; include_descendants?: boolean },
  ) => request<FeatureRequestItem>("POST", `/api/admin/feature-requests/${id}`, body),
  eeJwtInfo: () => request<EeJwtInfo>("GET", "/api/admin/ee-jwt"),
  rotateEeJwt: () => request<EeJwtInfo>("POST", "/api/admin/ee-jwt/rotate"),
  connectInfo: () => request<ConnectInfo>("GET", "/api/connect"),
  adminConnect: () => request<{ state: ConnectState; package?: string; stale?: boolean; patch?: string }>("GET", "/api/admin/connect"),
  publishConnect: (force = false) => request<ConnectState>("POST", "/api/admin/connect/publish", { force }),
  setupStatus: () => request<SetupStatus>("GET", "/api/admin/setup-status"),
  demoStatus: () => request<DemoStatus>("GET", "/api/admin/demo"),
  importDemo: () => request<DemoImport>("POST", "/api/admin/demo"),
  clearDemo: () => request<{ assets: number; users: number }>("DELETE", "/api/admin/demo"),
  welcome: () => request<{ show: boolean; dismissed: boolean; connected: boolean }>("GET", "/api/me/welcome"),
  putWelcome: (dismissed: boolean) => request<{ dismissed: boolean }>("PUT", "/api/me/welcome", { dismissed }),
  getStarted: (admin: boolean) => request<GetStarted>("POST", "/api/me/get-started", { admin }),
  getStartedStatus: (code: string) => request<GetStartedStatus>("GET", `/api/me/get-started/${encodeURIComponent(code)}`),
  entReleases: () => request<{ enabled: boolean; push_mode?: AgentPushMode; push_note?: string; releases: AgentRelease[] }>("GET", "/api/agent/releases"),
  adminAgentReleases: () => request<{ releases: AgentRelease[]; upstream_feed?: boolean }>("GET", "/api/admin/agent-releases").then((r) => r.releases),
  adminAgentReleasesMeta: () => request<{ releases: AgentRelease[]; upstream_feed?: boolean }>("GET", "/api/admin/agent-releases"),
  checkAgentReleases: () => request<{ ok: boolean }>("POST", "/api/admin/agent-releases/check"),
  mirrorAgentRelease: (id: number) => request<{ ok: boolean }>("POST", `/api/admin/agent-releases/${id}/mirror`),
  recommendAgentRelease: (id: number) => request<{ ok: boolean }>("POST", `/api/admin/agent-releases/${id}/recommend`),
  deleteAgentRelease: (id: number) => request<void>("DELETE", `/api/admin/agent-releases/${id}`),
  updateAgentReleasePush: (pushMode: AgentPushMode, pushNote: string) =>
    request<{ ok: boolean; push_mode: AgentPushMode; push_note: string }>("PUT", "/api/admin/agent-releases/push", {
      push_mode: pushMode,
      push_note: pushNote,
    }),
  adminAgentReleaseClients: () => request<AgentFleetResponse>("GET", "/api/admin/agent-releases/clients"),
  agentClients: () => request<{ clients: AgentClient[] }>("GET", "/api/me/agent-clients").then((r) => r.clients),
  uploadBrandLogo: (file: File) => {
    const form = new FormData();
    form.append("file", file);
    return request<{ logo_rev: string }>("PUT", "/api/admin/brand/logo", undefined, { raw: { body: form } });
  },

  /** 系统设置：未登录时返回 401（静默），调用方保留默认值。 */
  settings: () => request<Settings>("GET", "/api/settings", undefined, { silent401: true }),
  setDefaultModel: (model: string) => request<{ model: string }>("PUT", "/api/admin/models/default", { model }),
  saveSettings: (s: Partial<Settings>) => request<Settings>("PUT", "/api/admin/settings", s),

  catalog: () => request<{ plugins: CatalogPlugin[] }>("GET", "/api/catalog").then((r) => r.plugins),
  catalogDetail: (name: string) => request<PackageDetail>("GET", `/api/catalog/${encName(name)}`),
  myPackages: () => request<{ packages: MyPackage[] }>("GET", "/api/me/packages").then((r) => r.packages),
  /** 发布前预检：请求体就是 npm pack 生成的 .tgz，只检查不发布。 */
  checkPackage: (file: Blob, opts?: { allowExternal?: boolean; publish?: boolean }) => {
    const sp = new URLSearchParams();
    if (opts?.allowExternal) sp.set("allow_external", "1");
    if (opts?.publish) sp.set("publish", "1");
    const qs = sp.toString();
    return request<PackageCheck>("POST", `/api/me/packages/check${qs ? `?${qs}` : ""}`, undefined, {
      raw: { body: file, type: "application/octet-stream" },
    });
  },
  /** 网页发布 / 管理员导入：请求体就是 npm pack 生成的 .tgz。 */
  uploadPackage: (file: Blob, tag?: string, opts?: { allowExternal?: boolean; publish?: boolean }) => {
    const sp = new URLSearchParams();
    if (tag) sp.set("tag", tag);
    if (opts?.allowExternal) sp.set("allow_external", "1");
    if (opts?.publish) sp.set("publish", "1");
    const qs = sp.toString();
    return request<{ name: string; version: string; status: PluginStatus; created: boolean }>(
      "POST",
      `/api/me/packages${qs ? `?${qs}` : ""}`,
      undefined,
      { raw: { body: file, type: "application/octet-stream" } },
    );
  },
  requestImport: (r: { name: string; version?: string; reason: string }) => request<SyncJob>("POST", "/api/me/import-requests", r),

  myNpmTokens: () => request<{ tokens: NpmToken[] }>("GET", "/api/me/npm-tokens").then((r) => r.tokens),
  createNpmToken: (t: { name: string; access: "read" | "publish" }) =>
    request<{ token: string; info: NpmToken }>("POST", "/api/me/npm-tokens", t),
  revokeMyNpmToken: (id: number) => request<void>("DELETE", `/api/me/npm-tokens/${id}`),
  allNpmTokens: () => request<{ tokens: NpmToken[] }>("GET", "/api/admin/npm-tokens").then((r) => r.tokens),
  revokeNpmToken: (id: number) => request<void>("DELETE", `/api/admin/npm-tokens/${id}`),

  adminPackages: () => request<{ plugins: CatalogPlugin[] }>("GET", "/api/admin/packages").then((r) => r.plugins),
  adminPackage: (name: string) => request<PackageDetail>("GET", `/api/admin/packages/${encName(name)}`),
  patchPackage: (name: string, p: Partial<{ title: string; description: string; category: string; kind: string; icon: string; featured: boolean }>) =>
    request<PackageDetail>("PATCH", `/api/admin/packages/${encName(name)}`, p),
  reviewQueue: () => request<{ items: ReviewItem[] }>("GET", "/api/admin/review").then((r) => r.items),
  review: (r: { name: string; version?: string; action: ReviewAction; note?: string }) =>
    request<{ changed: number }>("POST", "/api/admin/review", { version: "", note: "", ...r }),
  tarballUrl: (name: string, version: string) => `/api/admin/tarball?name=${encName(name)}&version=${encodeURIComponent(version)}`,

  registryOverview: () => request<RegistryOverview>("GET", "/api/admin/registry"),
  packageSigning: () => request<PackageSigning>("GET", "/api/admin/signing"),
  rotatePackageSigning: () => request<PackageSigning>("POST", "/api/admin/signing/rotate"),
  resignPackages: () => request<PackageSigning>("POST", "/api/admin/signing/resign"),
  revokePackageSigning: (id: string) => request<PackageSigning>("DELETE", `/api/admin/signing/keys/${encodeURIComponent(id)}`),
  checkRegistry: () =>
    request<{ ok: boolean; latency_ms?: number; status?: number; message?: string; upstream?: string; results?: RegistryCheckResult[] }>("POST", "/api/admin/registry/check"),

  upstreamFeed: (refresh = false, opts?: { source?: string; indexUrl?: string }) => {
    const sp = new URLSearchParams();
    if (refresh) sp.set("refresh", "1");
    if (opts?.source) sp.set("source", opts.source);
    if (opts?.indexUrl) sp.set("index_url", opts.indexUrl);
    const qs = sp.toString();
    return request<{
      source?: string;
      source_url?: string;
      sources?: FeedSourceMeta[];
      official?: FeedPlugin[];
      industries?: MarketIndustry[];
      packs?: MarketPack[];
      plugins: FeedPlugin[];
      binding_mode?: MarketBindingMode;
      revocation_warnings?: MarketAffectedPkg[];
      fetched_at?: string;
      error?: string;
      disabled?: boolean;
    }>("GET", `/api/admin/upstream/feed${qs ? `?${qs}` : ""}`);
  },
  marketBinding: () => request<MarketBindingView>("GET", "/api/admin/market-binding"),
  updateMarketBinding: (body: {
    mode: MarketBindingMode;
    url?: string;
    token?: string;
    clear_token?: boolean;
    auto_check_revocations?: boolean;
    report_installs?: boolean;
  }) => request<MarketBindingView>("PUT", "/api/admin/market-binding", body),
  testMarketBinding: (body?: {
    mode?: MarketBindingMode;
    url?: string;
    token?: string;
    use_saved_token?: boolean;
  }) => request<MarketBindingTestResult>("POST", "/api/admin/market-binding/test", body ?? {}),
  marketBindingCatalog: (refresh = false) =>
    request<MarketCatalogResponse>("GET", `/api/admin/market-binding/catalog${refresh ? "?refresh=1" : ""}`),
  importMarketTemplate: (body: {
    slug: string;
    owner_department_id: number;
    target_slug?: string;
    mode?: "create" | "upgrade";
    submit?: boolean;
  }) => request<ImportReport>("POST", "/api/admin/market-binding/import-template", body),
  importMarketSkill: (body: { slug: string; target_slug?: string; owner_department_id?: number }) =>
    request<{ status: "created" | "existing"; asset: { id: number; slug: string; title: string } }>(
      "POST",
      "/api/admin/market-binding/import-skill",
      body,
    ),
  syncUpstream: (
    names: string[],
    publish: boolean,
    version?: string,
    opts?: { source?: string; indexUrl?: string; curatedPins?: Record<string, { version: string; sha256: string }> },
  ) =>
    request<SyncJob>("POST", "/api/admin/upstream/sync", {
      names,
      publish,
      version,
      ...(opts?.source ? { source: opts.source } : {}),
      ...(opts?.indexUrl ? { index_url: opts.indexUrl } : {}),
      ...(opts?.curatedPins ? { curated_pins: opts.curatedPins } : {}),
    }),
  jobs: () => request<{ jobs: SyncJob[] }>("GET", "/api/admin/upstream/jobs").then((r) => r.jobs),
  job: (id: number) => request<SyncJob>("GET", `/api/admin/upstream/jobs/${id}`),
  checkUpdates: () => request<{ job: SyncJob | null }>("POST", "/api/admin/upstream/check-updates").then((r) => r.job),
  exportUrl: (since?: string) => `/api/admin/upstream/export${since ? `?since=${encodeURIComponent(since)}` : ""}`,
  importBundle: (file: Blob) =>
    request<{ result?: ImportResult; error?: string; job: SyncJob }>("POST", "/api/admin/upstream/import", undefined, {
      raw: { body: file, type: "application/x-tar" },
    }),

  // 国内主流 IM 渠道（飞书 / 钉钉 / 企业微信）与员工自绑定
  imChannels: () => request<IMChannelList>("GET", "/api/admin/im/channels"),
  createIMChannel: (body: IMChannelPayload) => request<IMChannel>("POST", "/api/admin/im/channels", body),
  updateIMChannel: (id: number, body: IMChannelPayload) => request<IMChannel>("PATCH", `/api/admin/im/channels/${id}`, body),
  deleteIMChannel: (id: number) => request<{ ok: boolean }>("DELETE", `/api/admin/im/channels/${id}`),
  testIMChannel: (id: number, target_id?: string) =>
    request<IMTestResult>("POST", `/api/admin/im/channels/${id}/test`, target_id ? { target_id } : {}),
  reconnectIMChannel: (id: number) => request<IMChannel>("POST", `/api/admin/im/channels/${id}/reconnect`, {}),
  imBindings: (platform?: string) =>
    request<{ items: IMUserBinding[] }>("GET", `/api/admin/im/bindings${platform ? `?platform=${encodeURIComponent(platform)}` : ""}`).then((r) => r.items),
  createIMBinding: (body: { platform: IMPlatform; external_user_id: string; external_name?: string; user_id: number }) =>
    request<IMUserBinding>("POST", "/api/admin/im/bindings", body),
  deleteIMBinding: (id: number) => request<{ ok: boolean }>("DELETE", `/api/admin/im/bindings/${id}`),
  imBindInfo: (code: string) => request<IMBindCodeInfo>("GET", `/api/me/im/bind/${encodeURIComponent(code)}`),
  confirmIMBind: (code: string) => request<{ ok: boolean; binding: IMUserBinding }>("POST", `/api/me/im/bind/${encodeURIComponent(code)}`, {}),
};

export type IMPlatform = "feishu" | "dingtalk" | "wecom";

export interface IMChannelConfig {
  api_base?: string;
  ws_url?: string;
  default_app_slug?: string;
  default_model?: string;
  allow_group?: boolean;
  group_readonly_only?: boolean;
  allow_self_bind?: boolean;
  stream_reply?: boolean;
}

export interface IMChannel {
  id: number;
  platform: IMPlatform;
  name: string;
  enabled: boolean;
  mode: "longconn" | "webhook";
  primary_id: string;
  robot_code?: string;
  secret_set: boolean;
  secret_hint?: string;
  config: IMChannelConfig;
  status: "connected" | "connecting" | "disconnected" | "error" | "standby";
  last_connected_at?: string | null;
  last_error?: string;
  created_at: string;
  updated_at: string;
}

export interface IMChannelList {
  items: IMChannel[];
  apps: { value: string; label: string }[];
  models: { value: string; label: string }[];
}

export interface IMChannelPayload {
  platform?: IMPlatform;
  name: string;
  enabled: boolean;
  mode?: "longconn" | "webhook";
  app_id?: string;
  app_secret?: string;
  client_id?: string;
  client_secret?: string;
  robot_code?: string;
  bot_id?: string;
  secret?: string;
  config: IMChannelConfig;
}

export interface IMTestResult {
  ok: boolean;
  detail?: string;
  error?: string;
  sent_msg?: boolean;
}

export interface IMUserBinding {
  id: number;
  platform: IMPlatform;
  channel_id?: number | null;
  external_user_id: string;
  external_name: string;
  user_id: number;
  username?: string;
  display_name?: string;
  department?: string;
  source: "auto" | "bind_code" | "admin";
  created_at: string;
  updated_at: string;
}

export interface OnboardingStep {
  key: string;
  done: boolean;
  detail: string;
  target_page: string;
  assistant_prompt: string;
}

export interface OnboardingStatus {
  completed: number;
  total: number;
  percent: number;
  steps: OnboardingStep[];
}

export interface IMBindCodeInfo {
  platform: IMPlatform;
  platform_label: string;
  channel_name: string;
  external_user_id: string;
  external_name: string;
  expires_at: string;
  expired: boolean;
  used: boolean;
  account: {
    username: string;
    display_name: string;
    department: string;
  };
}

export function formatBytes(n: number) {
  if (n >= 1 << 30) return `${(n / (1 << 30)).toFixed(1)} GB`;
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n >= 1024) return `${Math.round(n / 1024)} KB`;
  return `${n} B`;
}

export function keyState(k: ApiKey): "active" | "revoked" | "expired" {
  if (k.revoked_at) return "revoked";
  if (k.expires_at && new Date(k.expires_at) <= new Date()) return "expired";
  return "active";
}

export function formatTokens(n: number) {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(n % 1_000_000 === 0 ? 0 : 1)}M`;
  if (n >= 10_000) return `${(n / 1000).toFixed(0)}K`;
  return n.toLocaleString();
}

export function formatTime(iso: string | null) {
  if (!iso) return "—";
  const d = new Date(iso);
  const pad = (x: number) => String(x).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vibeinging/dsh-neigong/platform/server/internal/rbac"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/registry"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/sqlconn"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/store"
)

// 能力中心：技能、提示词、微应用与企业连接（应用仍走 npm 源，见 catalog.go；这里只管它们的可用范围与下发方式）。

// slug 也是 Agent 终端里的技能名（/名字），规则与上游 skill 名一致：kebab-case。
var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

const maxSlug = 48

// assetSpec 是各类资产版本的内容，按 kind 取用其中的字段。
type assetSpec struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	// 技能：什么时候该用（给模型的路由提示）
	WhenToUse string `json:"when_to_use,omitempty"`
	// 技能、提示词：Markdown 正文
	Body string `json:"body,omitempty"`
	// 技能：是否允许模型自己加载（否则只能用 /名字 调用）
	ModelInvocable *bool `json:"model_invocable,omitempty"`

	// 微应用：人设与工作方式、示例问题、依赖的能力
	EntryKind       string   `json:"entry_kind,omitempty"`
	Persona         string   `json:"persona,omitempty"`
	Starters        []string `json:"starters,omitempty"`
	Skills          []string `json:"skills,omitempty"`
	Connections     []string `json:"connections,omitempty"`
	MeetingSources  []string `json:"meeting_sources,omitempty"`
	DocumentSources []string `json:"document_sources,omitempty"`
	Plugins         []string `json:"plugins,omitempty"`
	// 微应用：在 Agent 终端里显示的图标（一个 emoji，留空用名字首字）
	Icon string `json:"icon,omitempty"`
	// 微应用：点开时怎么开始 —— "new"（每次新会话，默认）或 "resume"（回到上次的会话）
	Launch string `json:"launch,omitempty"`
	// 微应用：Agent 终端右侧栏里的业务工作台（可选）
	Workbench *appWorkbench `json:"workbench,omitempty"`
	// 微应用：样板，出现在「造 → 从样板复制」里（只有管理员能设）
	Template bool `json:"template,omitempty"`
	// 微应用：自带的数据表（app_data.go）
	Tables []appTable `json:"tables,omitempty"`
	// 微应用：网页版，能用的人可以在 /a/<标识> 打开工作台（app_web.go）
	Web bool `json:"web,omitempty"`
	// 微应用：「它能帮你做什么」的要点，最多 3 条
	Highlights []string `json:"highlights,omitempty"`

	// 连接：mcp（上游 MCP 服务地址）、openapi（接口根地址 + 文档）或 sql（受控只读 SQL）
	Type         string    `json:"type,omitempty"`
	URL          string    `json:"url,omitempty"`
	Auth         *connAuth `json:"auth,omitempty"`
	OpenAPI      string    `json:"openapi,omitempty"`
	SQL          *connSQL  `json:"sql,omitempty"`
	Instructions string    `json:"instructions,omitempty"`
	TimeoutSec   int       `json:"timeout_seconds,omitempty"`
	// 连接：员工身份（ee_jwt / user_secret），和上面的共享凭据并存；见 user_identity.go
	UserAuth *connUserAuth `json:"user_auth,omitempty"`
	// 连接：从声明式扩展装进来的（extensions.go）。清单和接口文档一起定版，不能单独改
	Extension *connExtension `json:"extension,omitempty"`
	// 连接：请求注入（锁定段），见 connInject
	Inject *connInject `json:"inject,omitempty"`
	// 连接：平台级外部账号映射与 Fail-Closed 身份门禁，见 connIdentityMap
	IdentityMap *connIdentityMap `json:"identity_map,omitempty"`
}

// connIdentityMap 配置连接级别的员工外部账号映射策略与 Fail-Closed 门禁。
type connIdentityMap struct {
	// none(默认) | explicit(仅查平台映射表) | user_field(员工扩展字段) | email | username
	Mode string `json:"mode,omitempty"`
	// mode=user_field 时指定用户扩展字段的键（如 employee_no）
	FieldKey string `json:"field_key,omitempty"`
	// 强制要求员工必须存在非空外部账号映射，否则网关直接拦截（Fail-Closed）
	RequireMapped bool `json:"require_mapped,omitempty"`
	// 可选：直连老系统代理切人头（如 X-Redmine-Switch-User / Sudo / X-Legacy-User），
	// 配置后网关强制洗去原始同名头并注入已校验的外部账号 ID（自动开启 Fail-Closed）。
	ImpersonateHeader string `json:"impersonate_header,omitempty"`
}

// connAuth 是连接上游的认证方式；凭据本身单独加密存放，不在版本内容里。
type connAuth struct {
	// none / bearer（Authorization: Bearer <凭据>）/ header（自定义请求头）/ signature（AK/SK 动态签名）
	Type   string `json:"type"`
	Header string `json:"header,omitempty"`
	// 命名共享凭据；空继承 assets.secret_enc（旧行为），有值只认选中的那一份，找不到不回退
	SharedName string `json:"shared_name,omitempty"`
	// signature 模式：签名串/请求头模板（密钥仍走上面的凭据链）。见 internal/sign。
	Sign *connSign `json:"sign,omitempty"`
}

// connSign 是 AK/SK 签名的模板配置。记号语法见 internal/sign：method/path/body/secret/
// nonce32/ts_ms/session/user.*，函数 {{sm3hex(body)}} 等三种摘要 × 两种实参，支持 [:N] 截断。
type connSign struct {
	// 签名结果放哪个请求头；空默认 x-auth-code
	SignHeader string `json:"sign_header,omitempty"`
	// 签名串模板；渲染后再按 digest 做一次摘要得到最终头值
	Signature string `json:"signature"`
	// 对渲染结果再做哪种摘要：none（默认，模板直出）/ sm3 / sha256 / hmac-sm3 / hmac-sha256
	Digest string `json:"digest,omitempty"`
	// 其余请求头模板（x-app-id、x-uid、x-timestamp、x-nonce、x-session-id 在这里声明）。
	// 渲染按头名排序，签名串可以引用排在前面的头。
	Headers map[string]string `json:"headers,omitempty"`
}

// connInject 是请求注入：body_lock 的值按当前员工展开后深合并进请求体，
// 锁定路径覆盖模型参数——权限声明（如问数上游的 auth.orgScope）只能由平台身份生成。
// 对 OpenAPI 连接，若未显式设置 query_lock，body_lock 中与接口 query 参数同名的顶层标量字段也会同步锁定；
// 如需仅锁查询参数或仅锁请求体，可显式配置 query_lock（例如 {} 表示不锁 query）。
type connInject struct {
	BodyLock  json.RawMessage `json:"body_lock,omitempty"`
	QueryLock json.RawMessage `json:"query_lock,omitempty"`
}

// connSQL 是受控只读 SQL 连接（PostgreSQL / MySQL）的配置；数据库 DSN 凭据通过 secret 加密存储。
type connSQL struct {
	Dialect        string   `json:"dialect,omitempty"`
	Schema         string   `json:"schema,omitempty"`
	AllowedTables  []string `json:"allowed_tables,omitempty"`
	MaxRows        int      `json:"max_rows,omitempty"`
	RowScopeColumn string   `json:"row_scope_column,omitempty"`
	RowScopeVar    string   `json:"row_scope_var,omitempty"`
	RowScopeTables []string `json:"row_scope_tables,omitempty"`
}

func limitRunes(s string, n int) bool { return len([]rune(s)) <= n }

var documentConnectorRegistry = map[string]bool{
	"feishu-docs":  true,
	"tencent-docs": true,
}

func documentConnector(slug string) bool {
	return documentConnectorRegistry[slug]
}

const dedicatedLaunch = "dedicated"

// Old published versions and exported app files used entry_kind to request a pinned session.
func (sp *assetSpec) normalizeLaunch() {
	if sp.EntryKind == "expert" {
		sp.Launch = dedicatedLaunch
		sp.EntryKind = ""
	}
}

// validateSpec 检查并规范化版本内容，返回给提交人看的错误。
func validateSpec(kind string, sp *assetSpec) string {
	sp.Title = strings.TrimSpace(sp.Title)
	sp.Description = strings.TrimSpace(sp.Description)
	if sp.EntryKind != "" && (kind != store.KindApp || sp.EntryKind != "expert") {
		return "入口类型不合法"
	}
	sp.normalizeLaunch()
	seenSources := map[string]bool{}
	for _, source := range sp.MeetingSources {
		if kind != store.KindApp || sp.Launch != dedicatedLaunch || (source != "feishu" && source != "tencent") || seenSources[source] {
			return "请为专属会话选择有效的个人会议来源，每个平台只选一次"
		}
		seenSources[source] = true
	}
	seenDocs := map[string]bool{}
	for _, source := range sp.DocumentSources {
		if kind != store.KindApp || !documentConnector(source) || seenDocs[source] {
			return "请选择有效的个人文档来源，每个平台只选一次"
		}
		seenDocs[source] = true
	}
	if sp.Title == "" || !limitRunes(sp.Title, 64) {
		return "标题必填，最多 64 个字符"
	}
	if !limitRunes(sp.Description, 1000) {
		return "说明最多 1000 个字符"
	}
	switch kind {
	case store.KindSkill, store.KindPrompt:
		sp.Body = strings.TrimSpace(sp.Body)
		if sp.Body == "" {
			return "正文不能为空"
		}
		if len(sp.Body) > 64<<10 {
			return "正文不能超过 64 KB"
		}
		if sp.Description == "" {
			return "说明必填：Agent 终端靠它判断什么时候用这项能力"
		}
		if !limitRunes(sp.WhenToUse, 500) {
			return "适用场景最多 500 个字符"
		}
		if kind == store.KindPrompt {
			sp.ModelInvocable, sp.WhenToUse = nil, ""
		}
		sp.Persona, sp.Starters, sp.Skills, sp.Connections, sp.Plugins = "", nil, nil, nil, nil
		sp.Icon, sp.Launch, sp.Workbench, sp.Template, sp.Tables, sp.Web, sp.Highlights = "", "", nil, false, nil, false, nil
		sp.Type, sp.URL, sp.Auth, sp.UserAuth, sp.OpenAPI, sp.Instructions, sp.Extension = "", "", nil, nil, "", "", nil
	case store.KindApp:
		sp.Persona = strings.TrimSpace(sp.Persona)
		if sp.Persona == "" {
			return "人设与工作方式不能为空"
		}
		if len(sp.Persona) > 32<<10 {
			return "人设与工作方式不能超过 32 KB"
		}
		if sp.Description == "" {
			return "说明必填"
		}
		sp.Icon = strings.TrimSpace(sp.Icon)
		if !limitRunes(sp.Icon, 8) {
			return "图标最多 8 个字符"
		}
		sp.Launch = strings.TrimSpace(sp.Launch)
		if sp.Launch != "" && sp.Launch != "new" && sp.Launch != "resume" && sp.Launch != dedicatedLaunch {
			return "打开方式只能是 new / resume / dedicated"
		}
		clean := func(xs []string, max int, valid func(string) bool, what string) ([]string, string) {
			out := []string{}
			for _, x := range xs {
				x = strings.TrimSpace(x)
				if x == "" || slices.Contains(out, x) {
					continue
				}
				if !valid(x) {
					return nil, what + " " + x + " 格式不对"
				}
				out = append(out, x)
			}
			if len(out) > max {
				return nil, what + "最多 " + strconv.Itoa(max) + " 个"
			}
			return out, ""
		}
		var msg string
		if sp.Starters, msg = clean(sp.Starters, 6, func(s string) bool { return limitRunes(s, 200) }, "示例问题"); msg != "" {
			return msg
		}
		if sp.Highlights, msg = clean(sp.Highlights, 3, func(s string) bool { return limitRunes(s, 60) }, "要点"); msg != "" {
			return msg
		}
		if len(sp.Highlights) == 0 {
			sp.Highlights = nil
		}
		if sp.Skills, msg = clean(sp.Skills, 20, slugRe.MatchString, "技能"); msg != "" {
			return msg
		}
		if sp.Connections, msg = clean(sp.Connections, 20, slugRe.MatchString, "连接"); msg != "" {
			return msg
		}
		if sp.Plugins, msg = clean(sp.Plugins, 20, registry.ValidName, "应用"); msg != "" {
			return msg
		}
		if msg := validateTables(sp.Tables); msg != "" {
			return "数据表" + msg
		}
		if sp.Workbench != nil {
			if msg := validateWorkbench(sp.Workbench, sp.Connections, sp.Tables); msg != "" {
				return msg
			}
			if msg := checkHomeWidgets(sp.Workbench); msg != "" {
				return msg
			}
		}
		if sp.Web && !webEnabled(sp) {
			return "开放网页版需要工作台里至少有一个业务面板（panel）"
		}
		sp.Body, sp.WhenToUse, sp.ModelInvocable = "", "", nil
		sp.Type, sp.URL, sp.Auth, sp.UserAuth, sp.OpenAPI, sp.Instructions, sp.Extension = "", "", nil, nil, "", "", nil
	case store.KindConnection:
		if sp.Type == "desktop" {
			if sp.URL != "" || sp.UserAuth != nil || sp.Auth != nil || sp.Extension != nil || sp.Inject != nil || sp.OpenAPI != "" {
				return "桌面文档连接器在员工电脑上授权，无需填写服务地址或凭据"
			}
			*sp = assetSpec{Title: sp.Title, Description: sp.Description, Type: "desktop"}
			return ""
		}
		if sp.Type == "sql" {
			if msg := validateSQLSpec(sp); msg != "" {
				return msg
			}
			if !limitRunes(sp.Instructions, 2000) {
				return "使用说明最多 2000 个字符"
			}
			if sp.TimeoutSec < 0 || sp.TimeoutSec > 120 {
				return "超时应在 1–120 秒之间"
			}
			sp.URL, sp.OpenAPI, sp.Auth, sp.UserAuth, sp.Extension, sp.Inject, sp.IdentityMap = "", "", nil, nil, nil, nil, nil
			sp.Body, sp.WhenToUse, sp.ModelInvocable = "", "", nil
			sp.Persona, sp.Starters, sp.Skills, sp.Connections, sp.Plugins = "", nil, nil, nil, nil
			sp.Icon, sp.Launch, sp.Workbench, sp.Template = "", "", nil, false
			return ""
		}
		if sp.Type != "mcp" && sp.Type != "openapi" {
			return "连接类型只能是 mcp、openapi 或 sql"
		}
		sp.SQL = nil
		sp.URL = strings.TrimSpace(sp.URL)
		if sp.Type == "openapi" && sp.URL == "" && strings.TrimSpace(sp.OpenAPI) != "" {
			// 没填根地址时用文档里 servers 的第一项，在导入时补上
		} else if u, err := url.Parse(sp.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return "地址必须是 http(s):// 开头的完整地址，且不能带账号密码、查询参数或片段"
		}
		if sp.Auth == nil {
			sp.Auth = &connAuth{Type: "none"}
		}
		switch sp.Auth.Type {
		case "none", "bearer":
			sp.Auth.Header = ""
		case "header":
			sp.Auth.Header = strings.TrimSpace(sp.Auth.Header)
			if !headerNameRe.MatchString(sp.Auth.Header) {
				return "自定义请求头的名字不对，例如 X-API-Key"
			}
		case "signature":
			sp.Auth.Header = ""
			if msg := validateSign(sp.Auth.Sign); msg != "" {
				return msg
			}
		default:
			return "认证方式只能是 none / bearer / header / signature"
		}
		if sp.Inject != nil {
			if msg := validateInject(sp.Inject); msg != "" {
				return msg
			}
		}
		sp.Auth.SharedName = strings.TrimSpace(sp.Auth.SharedName)
		if sp.Auth.Type == "none" {
			sp.Auth.SharedName = ""
		} else if sp.Auth.SharedName != "" && !sharedCredentialNameRe.MatchString(sp.Auth.SharedName) {
			return "命名共享凭据的名字只能包含字母、数字、下划线和中划线，最长 40 个字符"
		}
		if msg := validateUserAuth(sp); msg != "" {
			return msg
		}
		if msg := validateIdentityMap(sp); msg != "" {
			return msg
		}
		if sp.Type == "openapi" && strings.TrimSpace(sp.OpenAPI) == "" {
			return "OpenAPI 连接需要接口文档（JSON 或 YAML）"
		}
		if sp.Type == "mcp" {
			sp.OpenAPI = ""
		}
		if len(sp.OpenAPI) > 4<<20 {
			return "接口文档不能超过 4 MB"
		}
		if !limitRunes(sp.Instructions, 2000) {
			return "使用说明最多 2000 个字符"
		}
		if sp.TimeoutSec < 0 || sp.TimeoutSec > 120 {
			return "超时应在 1–120 秒之间"
		}
		if msg := validateExtension(sp); msg != "" {
			return msg
		}
		sp.Body, sp.WhenToUse, sp.ModelInvocable = "", "", nil
		sp.Persona, sp.Starters, sp.Skills, sp.Connections, sp.Plugins = "", nil, nil, nil, nil
		sp.Icon, sp.Launch, sp.Workbench, sp.Template = "", "", nil, false
	default:
		return "未知的能力类型"
	}
	return ""
}

var headerNameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
var sharedCredentialNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`)

var hubKinds = []string{store.KindSkill, store.KindPrompt, store.KindApp, store.KindConnection}

// ---- 当前用户与权限 ----

type viewer struct {
	user   *store.User
	access *rbac.Access
	// 这次请求能用 Agent（令牌带 agent 范围、总开关开着）；只有 Agent 终端目录与 MCP 用到
	agent bool
	// 账号本身有管理权限；令牌此刻开着管理模式
	canAdmin, adminLive bool
	// 账号本身的权限（令牌范围收窄之前）；只用来决定下发哪些系统技能
	account *rbac.Access
	// 这次请求用的令牌签发给哪类客户端（store.ClientKind*）；网页会话没有
	clientKind string
}

// accountHas：账号本身有没有这个权限点（不看令牌范围）。没有记录时退回到这次请求的权限。
func (v viewer) accountHas(code string) bool {
	if v.account != nil {
		return v.account.Has(code)
	}
	return v.access != nil && v.access.Has(code)
}

func viewerOf(r *http.Request) viewer { return viewer{user: currentUser(r), access: currentAccess(r)} }

func (v viewer) inScope(sc store.Scope) bool {
	return sc.AllowsAccess(v.user.ID, v.user.Department, v.access)
}

// manages 判断能否管理这一类资产：连接看「管理企业连接」，其余看「管理能力与审核」。
func (v viewer) manages(kind string) bool {
	if kind == store.KindConnection {
		return v.access.Has(rbac.ConnectionsManage)
	}
	return v.access.Has(rbac.PluginsManage)
}

// maintains 判断这个人能不能改这份资产：个人资产的 owner 本人（owner_kind='user'，含存量空值，
// 归属还是创建人）或在维护人列表里。不含 admin —— 管理权限由各调用点的 manages() 单独叠加。
// owns→maintains（2026-11 资产归属改造）：原「owner_id == 我」的全局所有权判断扩展为维护人语义。
func (v viewer) maintains(a *store.Asset) bool {
	if a.OwnerDepartmentID > 0 {
		if v.access == nil {
			return false
		}
		for _, assignment := range v.access.Appointments {
			if assignment.DepartmentID == a.OwnerDepartmentID {
				return assignment.CanReview || slices.Contains(a.Maintainers, v.user.ID)
			}
		}
		return false
	}
	return (a.OwnerKind != "dept" && a.OwnerID != nil && *a.OwnerID == v.user.ID) ||
		slices.Contains(a.Maintainers, v.user.ID)
}

func (v viewer) mayEdit(a *store.Asset) bool {
	return v.maintains(a) || (a.OwnerDepartmentID == 0 && v.manages(a.Kind))
}

// available 是员工能看到并启用的资产：已上架、没下架、在可用范围内。
func available(v viewer, a *store.Asset) bool {
	return a.Status == store.AssetActive && a.LiveVersion > 0 && v.inScope(a.Scope)
}

// ---- 变化通知：Agent 终端的 MCP 长连接与技能目录轮询据此刷新 ----

type hubSub struct {
	ch     chan struct{}
	userID int64 // 0 表示未绑定特定用户或全员监听
}

type hubBroker struct {
	mu   sync.Mutex
	subs map[*hubSub]struct{}
	rev  int64
}

func (b *hubBroker) subscribe() (chan struct{}, func()) {
	return b.subscribeUser(0)
}

func (b *hubBroker) subscribeUser(userID int64) (chan struct{}, func()) {
	sub := &hubSub{ch: make(chan struct{}, 1), userID: userID}
	b.mu.Lock()
	if b.subs == nil {
		b.subs = map[*hubSub]struct{}{}
	}
	b.subs[sub] = struct{}{}
	b.mu.Unlock()
	return sub.ch, func() {
		b.mu.Lock()
		delete(b.subs, sub)
		b.mu.Unlock()
	}
}

// notify 告诉所有在线的 Agent 终端：能力目录可能变了。
func (b *hubBroker) notify() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rev++
	for sub := range b.subs {
		select {
		case sub.ch <- struct{}{}:
		default:
		}
	}
}

// notifyUsers 仅向受权限/目录变更影响的特定用户推送刷新信号。
func (b *hubBroker) notifyUsers(userIDs ...int64) {
	if len(userIDs) == 0 {
		return
	}
	set := make(map[int64]bool, len(userIDs))
	for _, id := range userIDs {
		if id > 0 {
			set[id] = true
		}
	}
	if len(set) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rev++
	for sub := range b.subs {
		if sub.userID == 0 || set[sub.userID] {
			select {
			case sub.ch <- struct{}{}:
			default:
			}
		}
	}
}

// ---- 列表与详情 ----

type hubItem struct {
	*store.Asset
	// 线上版本的内容（列表里不含正文）；还没上架时是最新提交的版本
	Spec       *assetSpec `json:"spec"`
	Owner      string     `json:"owner"`
	OwnerName  string     `json:"owner_name"`
	Department string     `json:"department"`
	// 在我的可用范围内且已上架
	Available bool `json:"available"`
	// 在我的 Agent 终端里生效（自动生效，或我启用了）
	Enabled    bool `json:"enabled"`
	Subscribed bool `json:"subscribed"`
	// 近 14 天的使用次数与人数
	Uses  int `json:"uses"`
	Users int `json:"users"`
	// 连接：我能用的工具数 / 全部工具数
	Tools      int `json:"tools"`
	ToolsTotal int `json:"tools_total"`
	// 连接保权等级：l3_user_identity / l2_gateway_lock / l1_shared_readonly / l0_shared_write_risk
	PermissionLevel string `json:"permission_level,omitempty"`
	// 我能管理（编辑、审核、改范围）
	CanManage bool `json:"can_manage"`
	// 归属与维护人（owner_kind / owner_dept / maintainers 在内嵌的 Asset 上，已随 JSON 输出）：
	// 维护人的用户名，按 maintainers 顺序，给前端显示「维护：张三、李四」
	MaintainerNames []string `json:"maintainer_names"`
	// 我能改这份资产（维护人或管理员）：给前端显示编辑/发版本按钮
	CanMaintain bool `json:"can_maintain"`
}

func parseSpec(raw json.RawMessage) *assetSpec {
	var sp assetSpec
	_ = json.Unmarshal(raw, &sp)
	sp.normalizeLaunch()
	return &sp
}

// maintainerNames 把维护人 id 列表换成显示名（没有显示名退回登录名；找不到的跳过）。
func maintainerNames(users userIndex, ids []int64) []string {
	out := []string{}
	for _, id := range ids {
		if u := users[id]; u != nil {
			out = append(out, displayOf(u))
		}
	}
	return out
}

// toolAllowed 判断用户能否用连接里的这个工具。
// 同时支持：工具级部门限定（含子部门）+ 角色限定（匹配全局角色、对应部门任职角色与项目组角色）。
func toolAllowed(v viewer, t *store.ConnectionTool) bool {
	if !t.Enabled {
		return false
	}
	if v.access == nil {
		return false
	}
	if v.access.Super {
		return true
	}
	var matchedAppointments []rbac.Appointment
	if len(t.DepartmentIDs) > 0 {
		for _, ap := range v.access.Appointments {
			if slices.Contains(t.DepartmentIDs, ap.DepartmentID) || slices.ContainsFunc(ap.AncestorIDs, func(anc int64) bool { return slices.Contains(t.DepartmentIDs, anc) }) {
				matchedAppointments = append(matchedAppointments, ap)
			}
		}
		if len(matchedAppointments) == 0 {
			return false
		}
	} else {
		matchedAppointments = v.access.Appointments
	}
	if len(t.Roles) == 0 {
		return true
	}
	for _, r := range v.access.RoleIDs {
		if slices.Contains(t.Roles, r) {
			return true
		}
	}
	for _, ap := range matchedAppointments {
		for _, r := range ap.RoleIDs {
			if slices.Contains(t.Roles, r) {
				return true
			}
		}
	}
	if len(t.DepartmentIDs) == 0 {
		for _, pm := range v.access.Projects {
			for _, r := range pm.RoleIDs {
				if slices.Contains(t.Roles, r) {
					return true
				}
			}
		}
	}
	return false
}

func validateSQLSpec(sp *assetSpec) string {
	if sp.SQL == nil {
		sp.SQL = &connSQL{}
	}
	d, err := sqlconn.NormalizeDialect(sp.SQL.Dialect)
	if err != nil {
		return "当前受控只读 SQL 仅支持 postgres 或 mysql"
	}
	sp.SQL.Dialect = d
	sp.SQL.Schema = strings.TrimSpace(sp.SQL.Schema)
	if sp.SQL.Dialect == sqlconn.DialectPostgres && sp.SQL.Schema == "" {
		sp.SQL.Schema = "public"
	}
	if sp.SQL.Schema != "" && !sqlconn.ValidateSchemaIdentifier(sp.SQL.Dialect, sp.SQL.Schema) {
		return "Schema / 数据库名不合法"
	}
	if len(sp.SQL.AllowedTables) > 100 {
		return "允许查询的表名最多 100 个"
	}
	cleaned := make([]string, 0, len(sp.SQL.AllowedTables))
	seen := make(map[string]bool, len(sp.SQL.AllowedTables))
	for _, raw := range sp.SQL.AllowedTables {
		tbl := strings.TrimSpace(raw)
		if tbl == "" {
			continue
		}
		if !sqlconn.ValidateIdentifier(tbl) {
			return fmt.Sprintf("表名 %q 不合法，只能包含字母、数字和下划线", tbl)
		}
		if !seen[tbl] {
			seen[tbl] = true
			cleaned = append(cleaned, tbl)
		}
	}
	sp.SQL.AllowedTables = cleaned
	if sp.SQL.MaxRows < 0 || sp.SQL.MaxRows > 500 {
		return "最大返回行数应在 1–500 之间"
	}
	sp.SQL.RowScopeColumn = strings.TrimSpace(sp.SQL.RowScopeColumn)
	sp.SQL.RowScopeVar = strings.TrimSpace(sp.SQL.RowScopeVar)
	if sp.SQL.RowScopeColumn != "" {
		if !sqlconn.ValidateIdentifier(sp.SQL.RowScopeColumn) {
			return "行级权限过滤列名不合法，只能包含字母、数字和下划线"
		}
		if sp.SQL.RowScopeVar == "" {
			sp.SQL.RowScopeVar = "{{user.department}}"
		}
		if len(sp.SQL.RowScopeVar) > 120 {
			return "行级权限变量模板过长"
		}
		if len(sp.SQL.RowScopeTables) > 100 {
			return "行级隔离表名最多 100 个"
		}
		cleanedScopeTables := make([]string, 0, len(sp.SQL.RowScopeTables))
		scopeSeen := make(map[string]bool, len(sp.SQL.RowScopeTables))
		for _, raw := range sp.SQL.RowScopeTables {
			tbl := strings.TrimSpace(raw)
			if tbl == "" {
				continue
			}
			if !sqlconn.ValidateIdentifier(tbl) {
				return fmt.Sprintf("行级隔离表名 %q 不合法，只能包含字母、数字和下划线", tbl)
			}
			if len(sp.SQL.AllowedTables) > 0 && !seen[tbl] {
				return fmt.Sprintf("行级隔离表 %q 必须在允许查询的白名单中", tbl)
			}
			if !scopeSeen[tbl] {
				scopeSeen[tbl] = true
				cleanedScopeTables = append(cleanedScopeTables, tbl)
			}
		}
		sp.SQL.RowScopeTables = cleanedScopeTables
	} else {
		sp.SQL.RowScopeVar = ""
		sp.SQL.RowScopeTables = nil
	}
	return ""
}

// connectionPermissionLevel 评估一个连接的保权等级，用于在管理台与审计视图中显式标识共享账号风险。
func connectionPermissionLevel(sp *assetSpec, tools []*store.ConnectionTool) string {
	if sp == nil {
		return ""
	}
	if sp.Type == "sql" {
		if sp.SQL != nil && strings.TrimSpace(sp.SQL.RowScopeColumn) != "" {
			return "l2_gateway_lock"
		}
		return "l1_shared_readonly"
	}
	if sp.Type == "desktop" || sp.UserAuth != nil || (sp.IdentityMap != nil && strings.TrimSpace(sp.IdentityMap.ImpersonateHeader) != "") {
		return "l3_user_identity"
	}
	if sp.Inject != nil && (len(sp.Inject.BodyLock) > 0 || len(sp.Inject.QueryLock) > 0) {
		return "l2_gateway_lock"
	}
	for _, t := range tools {
		if t.Enabled && !t.ReadOnly {
			return "l0_shared_write_risk"
		}
	}
	return "l1_shared_readonly"
}

// hubItems 列出当前用户能看到的资产：可用的、自己的、以及有管理权限的那几类的全部。
func (s *Server) hubItems(r *http.Request, withBody bool) ([]*hubItem, error) {
	ctx := r.Context()
	v := viewerOf(r)
	assets, err := s.store.ListAssets(ctx)
	if err != nil {
		return nil, err
	}
	var visible []*store.Asset
	var ids []int64
	for _, a := range assets {
		if available(v, a) || v.mayEdit(a) {
			visible = append(visible, a)
			ids = append(ids, a.ID)
		}
	}
	live, err := s.store.LiveAssetVersions(ctx, ids)
	if err != nil {
		return nil, err
	}
	subs, err := s.store.Subscriptions(ctx, v.user.ID)
	if err != nil {
		return nil, err
	}
	usage, err := s.store.AssetUsage(ctx, time.Now().AddDate(0, 0, -14))
	if err != nil {
		return nil, err
	}
	users, err := s.userIndex(r)
	if err != nil {
		return nil, err
	}
	var connIDs []int64
	for _, a := range visible {
		if a.Kind == store.KindConnection {
			connIDs = append(connIDs, a.ID)
		}
	}
	tools := map[int64][]*store.ConnectionTool{}
	if len(connIDs) > 0 {
		all, err := s.store.ConnectionTools(ctx, connIDs...)
		if err != nil {
			return nil, err
		}
		for _, t := range all {
			tools[t.AssetID] = append(tools[t.AssetID], t)
		}
	}
	out := make([]*hubItem, 0, len(visible))
	for _, a := range visible {
		it := &hubItem{Asset: a, Subscribed: subs[a.ID], CanManage: a.OwnerDepartmentID == 0 && v.manages(a.Kind)}
		if lv := live[a.ID]; lv != nil {
			it.Spec = parseSpec(lv.Spec)
		} else if vs, err := s.store.ListAssetVersions(ctx, a.ID); err == nil && len(vs) > 0 {
			it.Spec = parseSpec(vs[0].Spec)
		} else {
			it.Spec = &assetSpec{Title: a.Title, Description: a.Description}
		}
		if !withBody {
			it.Spec.Body, it.Spec.Persona, it.Spec.OpenAPI = "", "", ""
		}
		if e := it.Spec.Extension; e != nil && !v.manages(a.Kind) {
			// 扩展的配置、回调地址、OAuth 客户端只给管连接的人看；别人只需要知道是哪个扩展、哪个版本
			it.Spec.Extension = &connExtension{ID: e.ID, Version: e.Version, Digest: e.Digest, Kind: e.Kind}
		}
		if u := users[derefID(a.OwnerID)]; u != nil {
			it.Owner, it.OwnerName, it.Department = u.Username, u.DisplayName, u.Department
		}
		it.MaintainerNames = maintainerNames(users, a.Maintainers)
		it.CanMaintain = v.mayEdit(a)
		it.Available = available(v, a)
		it.Enabled = it.Available && (a.Delivery == store.DeliveryAuto || it.Subscribed)
		it.Uses, it.Users = usage[a.ID].Uses, usage[a.ID].Users
		for _, t := range tools[a.ID] {
			it.ToolsTotal++
			if toolAllowed(v, t) {
				it.Tools++
			}
		}
		if a.Kind == store.KindConnection {
			it.PermissionLevel = connectionPermissionLevel(it.Spec, tools[a.ID])
		}
		out = append(out, it)
	}
	return out, nil
}

// GET /api/hub：能力中心里的技能、提示词、微应用与连接，以及应用的可用范围与下发方式。
func (s *Server) handleHub(w http.ResponseWriter, r *http.Request) {
	items, err := s.hubItems(r, false)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	policies, err := s.store.PluginPolicies(r.Context())
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": items, "plugin_policies": policies})
}

func (s *Server) loadAsset(w http.ResponseWriter, r *http.Request) (*store.Asset, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return nil, false
	}
	a, err := s.store.GetAsset(r.Context(), id)
	if notFound(err) {
		writeErr(w, http.StatusNotFound, "能力不存在")
		return nil, false
	}
	if err != nil {
		s.internalErr(w, r, err)
		return nil, false
	}
	return a, true
}

type assetVersionItem struct {
	*store.AssetVersion
	Spec      *assetSpec `json:"spec"`
	Publisher string     `json:"publisher"`
	Reviewer  string     `json:"reviewer"`
}

// GET /api/hub/{id}
func (s *Server) handleHubDetail(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	v := viewerOf(r)
	if !available(v, a) && !v.mayEdit(a) {
		writeErr(w, http.StatusNotFound, "能力不存在")
		return
	}
	items, err := s.hubItems(r, true)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	var item *hubItem
	for _, it := range items {
		if it.ID == a.ID {
			item = it
		}
	}
	if item == nil {
		writeErr(w, http.StatusNotFound, "能力不存在")
		return
	}
	resp := map[string]any{"asset": item}
	if v.mayEdit(a) {
		vs, err := s.store.ListAssetVersions(r.Context(), a.ID)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		users, err := s.userIndex(r)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		out := make([]assetVersionItem, len(vs))
		for i, x := range vs {
			out[i] = assetVersionItem{AssetVersion: x, Spec: parseSpec(x.Spec), Publisher: users.name(x.CreatedBy), Reviewer: users.name(x.ReviewedBy)}
			out[i].AssetVersion.Spec = nil
		}
		resp["versions"] = out
	}
	if a.Kind == store.KindConnection {
		tools, err := s.store.ConnectionTools(r.Context(), a.ID)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		if !v.manages(a.Kind) {
			mine := []*store.ConnectionTool{}
			for _, t := range tools {
				if toolAllowed(v, t) {
					t.Operation, t.Roles = nil, nil
					mine = append(mine, t)
				}
			}
			tools = mine
		}
		resp["tools"] = tools
		resp["server_name"] = s.mcpServerName(r)
		if item.Spec != nil && item.Spec.UserAuth != nil {
			creds, err := s.store.UserCredentialInfos(r.Context(), v.user.ID)
			if err != nil {
				s.internalErr(w, r, err)
				return
			}
			credential, err := s.currentCredential(r.Context(), v.user.ID, a.ID, item.Spec.UserAuth, creds)
			if err != nil {
				s.internalErr(w, r, err)
				return
			}
			resp["my_credential"] = credential
		}
		if v.manages(a.Kind) {
			calls, err := s.store.RecentConnectionCalls(r.Context(), a.ID, 50)
			if err != nil {
				s.internalErr(w, r, err)
				return
			}
			resp["calls"] = calls
		}
	}
	if a.Kind == store.KindSkill || a.Kind == store.KindConnection {
		used, err := s.appsUsing(r.Context(), v, a.Kind, a.Slug)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		resp["used_by"] = used
	}
	if a.Kind == store.KindApp {
		deps, err := s.appDeps(r.Context(), v, item.Spec)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		resp["deps"] = deps
	}
	s.feedbackExtras(r, resp, a)
	writeJSON(w, http.StatusOK, resp)
}

// ---- 新建与提交新版本 ----

type hubCreateReq struct {
	OwnerDepartmentID int64           `json:"owner_department_id"`
	Kind              string          `json:"kind"`
	Slug              string          `json:"slug"`
	Category          string          `json:"category"`
	Spec              json.RawMessage `json:"spec"`
	Scope             *store.Scope    `json:"scope"`
	Delivery          string          `json:"delivery"`
	// 连接的上游凭据（只写，不回显）
	Secret *string `json:"secret"`
}

// initialStatus 决定新版本的状态：连接由管理员维护，直接生效；可用范围只有提交人自己的
// （「自己用」）不用审核；其余在白名单模式下要审核，有审核权限的人提交的直接上架。
//
// 「自己用」免审核是安全的：应用本身不带权限，运行时以员工本人的身份调用工具，
// 能选的连接也只是他本来就能用的那些。
func (s *Server) initialStatus(r *http.Request, kind string, sc store.Scope) (string, error) {
	if kind == store.KindConnection || currentAccess(r).Has(rbac.PluginsManage) || sc.OnlyUser(currentUser(r).ID) {
		return store.StatusPublished, nil
	}
	set, err := s.appSettings(r.Context())
	if err != nil {
		return "", err
	}
	if set.AdmissionMode == "open" {
		return store.StatusPublished, nil
	}
	return store.StatusPending, nil
}

func formatSpecDecodeErr(raw json.RawMessage, err error) string {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "spec 格式不对：内容不能为空"
	}
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		field := te.Field
		if field == "" {
			field = "根节点"
		}
		return fmt.Sprintf("spec 格式不对：字段 %s 期望类型 %s（实际收到 %s）", field, te.Type.String(), te.Value)
	}
	msg := err.Error()
	const unknownPrefix = `json: unknown field "`
	if idx := strings.Index(msg, unknownPrefix); idx >= 0 {
		rest := msg[idx+len(unknownPrefix):]
		if end := strings.IndexByte(rest, '"'); end >= 0 {
			field := rest[:end]
			switch field {
			case "title":
				return `spec 格式不对：未知字段 "title"（提示：form.fields 的显示名字段是 "label" 而非 "title"；仅 table.columns 与 tables[].fields 使用 "title"）`
			case "type":
				return `spec 格式不对：未知字段 "type"（提示：tables[].fields 与 form.fields 的字段类型是 "kind"，如 "text"/"number"/"select"）`
			case "label":
				return `spec 格式不对：未知字段 "label"（提示：table.columns 与 tables[].fields 的标题字段是 "title" 而非 "label"）`
			default:
				return fmt.Sprintf("spec 格式不对：未知字段 %q（请对照技能 ent-app-design 的允许字段）", field)
			}
		}
	}
	return "spec 格式不对：" + msg
}

func (s *Server) parseAndValidateSpec(r *http.Request, kind string, raw json.RawMessage) (*assetSpec, json.RawMessage, string, error) {
	var sp assetSpec
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil, "spec 格式不对：内容不能为空", nil
	}
	if err := dec.Decode(&sp); err != nil {
		return nil, nil, formatSpecDecodeErr(raw, err), nil
	}
	if msg := validateSpec(kind, &sp); msg != "" {
		return nil, nil, msg, nil
	}
	if !currentAccess(r).Has(rbac.PluginsManage) {
		sp.Template = false
	}
	if msg, err := s.checkWorkbenchSources(r.Context(), sp.Workbench); err != nil {
		return nil, nil, "", err
	} else if msg != "" {
		return nil, nil, msg, nil
	}
	b, _ := json.Marshal(sp)
	return &sp, b, "", nil
}

func (s *Server) decodeSpec(w http.ResponseWriter, r *http.Request, kind string, raw json.RawMessage) (*assetSpec, json.RawMessage, bool) {
	sp, b, msg, err := s.parseAndValidateSpec(r, kind, raw)
	if err != nil {
		s.internalErr(w, r, err)
		return nil, nil, false
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return nil, nil, false
	}
	return sp, b, true
}

type hubValidateReq struct {
	Kind         string          `json:"kind"`
	Spec         json.RawMessage `json:"spec"`
	AssetID      int64           `json:"asset_id"`
	ProbeSources *bool           `json:"probe_sources"`
}

type hubValidateProbe struct {
	Pane       string   `json:"pane"`
	Widget     int      `json:"widget"`
	Title      string   `json:"title"`
	Connection string   `json:"connection"`
	Tool       string   `json:"tool"`
	OK         bool     `json:"ok"`
	RowCount   *int     `json:"row_count,omitempty"`
	SampleKeys []string `json:"sample_keys,omitempty"`
	Error      string   `json:"error,omitempty"`
}

func lookupJSONPath(v any, dotPath string) (any, bool) {
	p := strings.TrimSpace(dotPath)
	if p == "" {
		return v, true
	}
	cur := v
	for _, seg := range strings.Split(p, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		nxt, exists := m[seg]
		if !exists {
			return nil, false
		}
		cur = nxt
	}
	return cur, true
}

func collectObjectKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func findArrayPaths(v any, prefix string, depth int) []string {
	if depth > 3 {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	keys := collectObjectKeys(m)
	var out []string
	for _, k := range keys {
		p := k
		if prefix != "" {
			p = prefix + "." + k
		}
		switch sub := m[k].(type) {
		case []any:
			out = append(out, p)
		case map[string]any:
			out = append(out, findArrayPaths(sub, p, depth+1)...)
		}
		if len(out) >= 6 {
			break
		}
	}
	return out
}

// POST /api/hub/validate：提交前校验 spec 结构并在可安全取样时核对只读数据源字段。
func (s *Server) handleHubValidate(w http.ResponseWriter, r *http.Request) {
	var req hubValidateReq
	if !readJSONLimit(w, r, &req, 6<<20) {
		return
	}
	if !slices.Contains([]string{store.KindSkill, store.KindPrompt, store.KindApp}, req.Kind) {
		writeErr(w, http.StatusBadRequest, "kind 只能是 skill / prompt / app")
		return
	}
	v := viewerOf(r)
	if !v.access.Has(rbac.RegistryPublish) && !v.access.Has(rbac.ConnectionsManage, rbac.CreativeUse) {
		writeErr(w, http.StatusForbidden, "你的账号没有校验或发布能力的权限")
		return
	}
	sp, _, msg, err := s.parseAndValidateSpec(r, req.Kind, req.Spec)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": msg, "warnings": []string{}, "probes": []hubValidateProbe{}})
		return
	}
	if req.AssetID > 0 && req.Kind == store.KindApp {
		a, err := s.store.GetAsset(r.Context(), req.AssetID)
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "能力不存在")
			return
		}
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		if !v.mayEdit(a) {
			writeErr(w, http.StatusForbidden, "只有负责人或管理员能校验该应用的升级")
			return
		}
		if a.LiveVersion > 0 {
			if tmsg, err := s.checkAppTablesChange(r.Context(), a, sp); err != nil {
				s.internalErr(w, r, err)
				return
			} else if tmsg != "" {
				writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": tmsg, "warnings": []string{}, "probes": []hubValidateProbe{}})
				return
			}
		}
	}

	warnings := []string{}
	probes := []hubValidateProbe{}
	doProbe := req.ProbeSources == nil || *req.ProbeSources
	if req.Kind == store.KindApp && sp.Workbench != nil && doProbe {
		type cachedProbe struct {
			out map[string]any
			err error
		}
		cache := map[string]cachedProbe{}
		base := s.callerBase(r)
		for _, pane := range sp.Workbench.Panes {
			if pane.Type != "panel" {
				continue
			}
			for wi, widget := range pane.Widgets {
				if widget.Source == nil || widget.Source.Table != "" {
					continue
				}
				srcKey := widget.Source.Connection + "\x00" + widget.Source.Tool + "\x00" + string(widget.Source.Args)
				res, seen := cache[srcKey]
				if !seen {
					if len(cache) >= 6 {
						continue
					}
					pctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
					out, perr := s.runSource(pctx, v, base, "", widget.Source)
					cancel()
					res = cachedProbe{out: out, err: perr}
					cache[srcKey] = res
				}
				probe := hubValidateProbe{
					Pane:       pane.ID,
					Widget:     wi,
					Title:      widget.Title,
					Connection: widget.Source.Connection,
					Tool:       widget.Source.Tool,
				}
				if res.err != nil {
					probe.Error = res.err.Error()
					warnings = append(warnings, fmt.Sprintf("组件「%s」取样失败：%s", widget.Title, probe.Error))
					probes = append(probes, probe)
					continue
				}
				if forb, _ := res.out["forbidden"].(bool); forb {
					probe.Error = "当前账号无权调用或找不到该只读工具"
					warnings = append(warnings, fmt.Sprintf("组件「%s」无法取样：%s", widget.Title, probe.Error))
					probes = append(probes, probe)
					continue
				}
				if errStr, _ := res.out["error"].(string); errStr != "" {
					probe.Error = errStr
					warnings = append(warnings, fmt.Sprintf("组件「%s」取样返回错误：%s", widget.Title, errStr))
					probes = append(probes, probe)
					continue
				}
				probe.OK = true
				val := res.out["value"]
				if topMap, ok := val.(map[string]any); ok {
					probe.SampleKeys = collectObjectKeys(topMap)
				}
				switch widget.Type {
				case "metric":
					if _, ok := lookupJSONPath(val, widget.Field); !ok {
						warnings = append(warnings, fmt.Sprintf("指标「%s」字段 %q 在工具返回中不存在（可用字段：%v）", widget.Title, widget.Field, probe.SampleKeys))
					}
				case "table", "chart", "checklist":
					rowsVal, ok := lookupJSONPath(val, widget.Rows)
					arr, isArr := rowsVal.([]any)
					if !ok || !isArr {
						candidates := findArrayPaths(val, "", 0)
						warnings = append(warnings, fmt.Sprintf("组件「%s」的 rows=%q 未指向数组（候选数组路径：%v，顶层键：%v）", widget.Title, widget.Rows, candidates, probe.SampleKeys))
						probes = append(probes, probe)
						continue
					}
					cnt := len(arr)
					probe.RowCount = &cnt
					if cnt == 0 {
						probes = append(probes, probe)
						continue
					}
					firstRow, ok := arr[0].(map[string]any)
					if !ok {
						probes = append(probes, probe)
						continue
					}
					probe.SampleKeys = collectObjectKeys(firstRow)
					switch widget.Type {
					case "table":
						for _, col := range widget.Columns {
							if _, found := lookupJSONPath(firstRow, col.Field); !found {
								warnings = append(warnings, fmt.Sprintf("表格「%s」列字段 %q 在返回行中不存在（实际字段：%v）", widget.Title, col.Field, probe.SampleKeys))
							}
						}
					case "chart":
						if _, found := lookupJSONPath(firstRow, widget.X); !found {
							warnings = append(warnings, fmt.Sprintf("图表「%s」横轴字段 %q 在返回行中不存在（实际字段：%v）", widget.Title, widget.X, probe.SampleKeys))
						}
						for _, y := range widget.Y {
							if _, found := lookupJSONPath(firstRow, y.Field); !found {
								warnings = append(warnings, fmt.Sprintf("图表「%s」数值字段 %q 在返回行中不存在（实际字段：%v）", widget.Title, y.Field, probe.SampleKeys))
							}
						}
					case "checklist":
						if _, found := lookupJSONPath(firstRow, widget.ItemField); !found {
							warnings = append(warnings, fmt.Sprintf("清单「%s」条文字段 %q 在返回行中不存在（实际字段：%v）", widget.Title, widget.ItemField, probe.SampleKeys))
						}
						if widget.IDField != "" {
							if _, found := lookupJSONPath(firstRow, widget.IDField); !found {
								warnings = append(warnings, fmt.Sprintf("清单「%s」编号字段 %q 在返回行中不存在（实际字段：%v）", widget.Title, widget.IDField, probe.SampleKeys))
							}
						}
					}
				}
				probes = append(probes, probe)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":    true,
		"warnings": warnings,
		"probes":   probes,
	})
}

// POST /api/hub
func (s *Server) handleHubCreate(w http.ResponseWriter, r *http.Request) {
	var req hubCreateReq
	if !readJSONLimit(w, r, &req, 6<<20) {
		return
	}
	v := viewerOf(r)
	if !slices.Contains(hubKinds, req.Kind) {
		writeErr(w, http.StatusBadRequest, "kind 只能是 skill / prompt / app / connection")
		return
	}
	if req.Kind == store.KindConnection && !v.access.Has(rbac.ConnectionsManage, rbac.CreativeUse) {
		writeErr(w, http.StatusForbidden, "接入企业连接需要「管理企业连接」或「使用创造模式」权限")
		return
	}
	if req.Kind != store.KindConnection && !v.access.Has(rbac.RegistryPublish, rbac.CreativeUse) {
		writeErr(w, http.StatusForbidden, "你的账号没有发布能力的权限")
		return
	}
	req.Slug = strings.TrimSpace(req.Slug)
	if prefix := reservedSystemSkillPrefix(req.Slug); prefix != "" {
		writeErr(w, http.StatusBadRequest, "标识不能以 "+prefix+" 开头，这是系统技能的前缀")
		return
	}
	if !slugRe.MatchString(req.Slug) || len(req.Slug) > maxSlug {
		writeErr(w, http.StatusBadRequest, "标识只能用小写字母、数字和连字符，例如 expense-policy，最多 48 个字符")
		return
	}
	if reservedConnSlug(req.Slug) {
		writeErr(w, http.StatusBadRequest, "标识 "+req.Slug+" 留给系统连接或内置工具，请换一个")
		return
	}
	sp, raw, ok := s.decodeSpec(w, r, req.Kind, req.Spec)
	if !ok {
		return
	}
	if req.Kind == store.KindConnection {
		if sp.Type == "desktop" && (!documentConnector(req.Slug) || req.Secret != nil) {
			writeErr(w, http.StatusBadRequest, "桌面文档连接器请选择飞书文档或腾讯文档，凭据由员工在电脑上授权")
			return
		}
		if msg, _ := s.checkSharedName(r.Context(), 0, sp); msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
	}
	scope := store.Scope{All: true}
	if req.Scope != nil {
		scope = req.Scope.Normalize()
	}
	if req.Kind == store.KindConnection && !v.access.Has(rbac.ConnectionsManage) {
		scope = store.Scope{Users: []int64{v.user.ID}}
	}
	// 仅有创造模式但无发布能力时，技能/提示词仅保存为个人自用（微应用本身处于 draft 草稿态，提审上架需 registry.publish）
	if req.Kind != store.KindConnection && req.Kind != store.KindApp && !v.access.Has(rbac.RegistryPublish) {
		scope = store.Scope{Users: []int64{v.user.ID}}
	}
	delivery := store.DeliveryOptional
	if req.Delivery != "" {
		delivery = req.Delivery
	}
	if msg := s.checkDelivery(v, req.Kind, delivery); msg != "" {
		writeErr(w, http.StatusForbidden, msg)
		return
	}
	// 「自己用」的下发方式固定为「自选」：只有自己，自动生效没有意义
	if req.Kind != store.KindConnection && scope.OnlyUser(v.user.ID) {
		delivery = store.DeliveryOptional
	}
	owner := v.user.ID
	a := &store.Asset{
		Kind: req.Kind, Slug: req.Slug, Title: sp.Title, Description: sp.Description,
		Category: truncateStr(strings.TrimSpace(req.Category), 32), OwnerID: &owner, Scope: scope, Delivery: delivery,
	}
	status := store.StatusDraft
	if a.Kind == store.KindApp {
		if !setDepartmentOwner(w, v, a, req.OwnerDepartmentID) {
			return
		}
	} else {
		if len(scope.DepartmentRules) > 0 {
			writeErr(w, http.StatusBadRequest, "部门共享规则由应用上架审核人设置")
			return
		}
		var err error
		status, err = s.initialStatus(r, req.Kind, scope)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
	}
	if err := s.store.CreateAsset(r.Context(), a, raw, status, v.user.ID); err != nil {
		if writeDepartmentAppError(w, err) {
			return
		}
		if errors.Is(err, store.ErrDuplicate) {
			writeErr(w, http.StatusConflict, "标识 "+req.Slug+" 已被占用")
			return
		}
		s.internalErr(w, r, err)
		return
	}
	// 自己做的能力默认在自己的 Agent 终端里启用，方便试用
	_ = s.store.Subscribe(r.Context(), v.user.ID, a.ID)
	resp := map[string]any{"asset": a, "status": status}
	if req.Kind == store.KindConnection {
		if req.Secret != nil {
			if err := s.saveConnSecret(r, a.ID, *req.Secret); err != nil {
				s.internalErr(w, r, err)
				return
			}
		}
		if n, err := s.syncConnectionTools(r.Context(), a.ID, viewerOf(r), s.callerBase(r)); err != nil {
			resp["sync_error"] = err.Error()
		} else {
			resp["tools"] = n
		}
	}
	if status == store.StatusPending {
		s.feishuReviewAsset(a, 1)
	}
	s.audit(r, auditAssetCreate, req.Kind+":"+req.Slug, map[string]any{"id": a.ID, "status": status, "delivery": delivery})
	s.hub.notify()
	writeJSON(w, http.StatusCreated, resp)
}

// checkDelivery：「自动生效」等于把能力推到一批人的 Agent 终端里，要有管理权限。
func (s *Server) checkDelivery(v viewer, kind, delivery string) string {
	if delivery != store.DeliveryAuto && delivery != store.DeliveryOptional {
		return "下发方式只能是 auto 或 optional"
	}
	if delivery == store.DeliveryAuto && !v.manages(kind) {
		return "设为「自动生效」需要管理权限"
	}
	return ""
}

func truncateStr(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// readJSONLimit 同 readJSON，但允许更大的请求体（技能正文、OpenAPI 文档）。
func readJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(dst); err != nil {
			writeErr(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
			return false
		}
		return true
	}
	writeErr(w, http.StatusUnsupportedMediaType, "请求体必须是 application/json")
	return false
}

type hubVersionReq struct {
	Spec       json.RawMessage `json:"spec"`
	Secret     *string         `json:"secret"`
	ReuseDraft bool            `json:"reuse_draft,omitempty"`
}

// POST /api/hub/{id}/versions：提交新版本（负责人或管理员）。
func (s *Server) handleHubNewVersion(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	v := viewerOf(r)
	if !v.mayEdit(a) {
		writeErr(w, http.StatusForbidden, "只有负责人或管理员能提交新版本")
		return
	}
	if a.Kind == store.KindConnection && !v.manages(a.Kind) {
		writeErr(w, http.StatusForbidden, "修改企业连接需要「管理企业连接」权限")
		return
	}
	if !v.manages(a.Kind) && !v.access.Has(rbac.RegistryPublish) && a.OwnerDepartmentID == 0 && !a.Scope.OnlyUser(v.user.ID) {
		writeErr(w, http.StatusForbidden, "你的账号没有发布能力的权限")
		return
	}
	var req hubVersionReq
	if !readJSONLimit(w, r, &req, 6<<20) {
		return
	}
	sp, raw, ok := s.decodeSpec(w, r, a.Kind, req.Spec)
	if !ok {
		return
	}
	if a.Kind == store.KindConnection {
		if sp.Type == "desktop" && (!documentConnector(a.Slug) || req.Secret != nil) {
			writeErr(w, http.StatusBadRequest, "桌面文档连接器的标识或凭据配置无效")
			return
		}
		if msg, err := s.checkSharedName(r.Context(), a.ID, sp); err != nil {
			s.internalErr(w, r, err)
			return
		} else if msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
	}
	if a.Kind == store.KindConnection && a.LiveVersion > 0 {
		if msg, err := s.checkExtensionChange(r.Context(), a, sp); err != nil {
			s.internalErr(w, r, err)
			return
		} else if msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
	}
	if a.Kind == store.KindApp && a.LiveVersion > 0 {
		if msg, err := s.checkAppTablesChange(r.Context(), a, sp); err != nil {
			s.internalErr(w, r, err)
			return
		} else if msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
	}
	var (
		ver    int
		status string
		reused bool
		err    error
	)
	if a.OwnerDepartmentID > 0 {
		status = store.StatusDraft
		if req.ReuseDraft {
			ver, reused, err = s.store.UpsertDraftAssetVersion(r.Context(), a.ID, raw, v.user.ID)
		} else {
			ver, err = s.store.AddAssetVersion(r.Context(), a.ID, raw, status, v.user.ID)
		}
	} else {
		// 在资产行锁（FOR UPDATE）内读取最新 scope / pending_scope 判定是否需审核，防止与并发范围申请竞态绕过审核
		ver, status, err = s.store.AddAssetVersionWith(r.Context(), a.ID, raw, v.user.ID, func(scope store.Scope, pending *store.Scope) (string, error) {
			if pending != nil {
				scope = *pending
			}
			return s.initialStatus(r, a.Kind, scope)
		})
	}
	if err != nil {
		if writeDepartmentAppError(w, err) {
			return
		}
		s.internalErr(w, r, err)
		return
	}
	// 线上展示信息跟着线上版本走：直接生效的版本、或还没有上过架的资产才更新
	if a.OwnerDepartmentID == 0 && (status == store.StatusPublished || a.LiveVersion == 0) {
		if err := s.store.UpdateAsset(r.Context(), a.ID, store.AssetPatch{Title: &sp.Title, Description: &sp.Description}); err != nil {
			s.internalErr(w, r, err)
			return
		}
	}
	resp := map[string]any{"version": ver, "status": status}
	if reused {
		resp["reused_draft"] = true
	}
	if a.Kind == store.KindConnection {
		if req.Secret != nil {
			if err := s.saveConnSecret(r, a.ID, *req.Secret); err != nil {
				s.internalErr(w, r, err)
				return
			}
		}
		s.dropConnClient(a.ID)
		if n, err := s.syncConnectionTools(r.Context(), a.ID, viewerOf(r), s.callerBase(r)); err != nil {
			resp["sync_error"] = err.Error()
		} else {
			resp["tools"] = n
		}
	}
	if status == store.StatusPending {
		s.feishuReviewAsset(a, ver)
	}
	s.audit(r, auditAssetVersion, a.Kind+":"+a.Slug, map[string]any{"id": a.ID, "version": ver, "status": status})
	s.hub.notify()
	writeJSON(w, http.StatusCreated, resp)
}

// DELETE /api/hub/{id}/versions/{version}：删除尚未提审的非唯一草稿版本。
func (s *Server) handleHubDiscardDraft(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	v := viewerOf(r)
	if !v.mayEdit(a) {
		writeErr(w, http.StatusForbidden, "只有负责人或管理员能删除草稿版本")
		return
	}
	if a.Kind == store.KindConnection && !v.manages(a.Kind) {
		writeErr(w, http.StatusForbidden, "修改企业连接需要「管理企业连接」权限")
		return
	}
	if !v.manages(a.Kind) && !v.access.Has(rbac.RegistryPublish) && a.OwnerDepartmentID == 0 && !a.Scope.OnlyUser(v.user.ID) {
		writeErr(w, http.StatusForbidden, "你的账号没有发布能力的权限")
		return
	}
	ver, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || ver <= 0 {
		writeErr(w, http.StatusBadRequest, "版本号不对")
		return
	}
	if err := s.store.DeleteDraftAssetVersion(r.Context(), a.ID, ver, v.user.ID); err != nil {
		if errors.Is(err, store.ErrDepartmentState) {
			writeErr(w, http.StatusConflict, "只能删除未提交审核的非唯一草稿版本")
			return
		}
		if writeDepartmentAppError(w, err) {
			return
		}
		s.internalErr(w, r, err)
		return
	}
	s.audit(r, "asset.draft_discard", a.Kind+":"+a.Slug, map[string]any{"id": a.ID, "version": ver})
	s.hub.notify()
	w.WriteHeader(http.StatusNoContent)
}

type hubPatchReq struct {
	Category *string      `json:"category"`
	Scope    *store.Scope `json:"scope"`
	Delivery *string      `json:"delivery"`
	// active / unpublished
	Status *string `json:"status"`
	Note   string  `json:"note"`
}

// PATCH /api/hub/{id}：可用范围与分类（负责人或管理员）、下发方式与上下架（管理员）。
func (s *Server) handleHubPatch(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	var req hubPatchReq
	if !readJSON(w, r, &req) {
		return
	}
	v := viewerOf(r)
	manage := v.manages(a.Kind)
	if a.OwnerDepartmentID > 0 && (req.Scope != nil || req.Status != nil || req.Delivery != nil) {
		writeErr(w, http.StatusForbidden, "部门应用的上架和共享范围由归属部门审核")
		return
	}
	if req.Scope != nil && len(req.Scope.DepartmentRules) > 0 && !(a.OwnerDepartmentID == 0 && (manage || (v.maintains(a) && v.access.Has(rbac.PluginsManage)))) {
		writeErr(w, http.StatusBadRequest, "部门共享规则由应用上架审核人设置")
		return
	}
	if !manage && !v.maintains(a) {
		writeErr(w, http.StatusForbidden, "只有负责人或管理员能修改")
		return
	}
	if (req.Delivery != nil || req.Status != nil) && !manage {
		writeErr(w, http.StatusForbidden, "修改下发方式与上下架需要管理权限")
		return
	}
	p := store.AssetPatch{Category: req.Category, Delivery: req.Delivery, Status: req.Status}
	if req.Category != nil {
		c := truncateStr(strings.TrimSpace(*req.Category), 32)
		p.Category = &c
	}
	// 负责人（没有管理权限）把范围改大：新范围进入审核，通过前照旧
	var requested *store.Scope
	if req.Scope != nil {
		sc := req.Scope.Normalize()
		if !manage && !sc.OnlyUser(v.user.ID) && !v.access.Has(rbac.RegistryPublish) {
			writeErr(w, http.StatusForbidden, "你的账号没有发布能力的权限，无法扩大共享范围")
			return
		}
		needReview, err := s.scopeNeedsReview(r, a, sc)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		if needReview {
			requested = &sc
		} else {
			p.Scope = &sc
		}
	}
	if req.Delivery != nil {
		if msg := s.checkDelivery(v, a.Kind, *req.Delivery); msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
	}
	if req.Status != nil {
		if *req.Status != store.AssetActive && *req.Status != store.AssetUnpublished {
			writeErr(w, http.StatusBadRequest, "status 只能是 active 或 unpublished")
			return
		}
		if *req.Status == store.AssetUnpublished && strings.TrimSpace(req.Note) == "" {
			writeErr(w, http.StatusBadRequest, "下架需要填写原因")
			return
		}
	}
	if err := s.store.UpdateAsset(r.Context(), a.ID, p); err != nil {
		s.internalErr(w, r, err)
		return
	}
	if requested != nil {
		if err := s.store.RequestAssetScope(r.Context(), a.ID, *requested); err != nil {
			s.internalErr(w, r, err)
			return
		}
		a.PendingScope = requested
		s.feishuReviewScope(a)
		s.audit(r, auditScopeRequest, a.Kind+":"+a.Slug, map[string]any{"id": a.ID, "scope": requested})
	} else if p.Scope != nil && a.PendingScope != nil {
		// 改成了不用审核的范围，原来的申请作废
		if err := s.store.ClearAssetScopeRequest(r.Context(), a.ID); err != nil {
			s.internalErr(w, r, err)
			return
		}
	}
	detail := map[string]any{"id": a.ID}
	if p.Scope != nil {
		detail["scope"] = p.Scope
	}
	if p.Delivery != nil {
		detail["delivery"] = *p.Delivery
	}
	if p.Status != nil {
		detail["status"] = *p.Status
		detail["note"] = truncate(req.Note, 500)
	}
	s.audit(r, auditAssetEdit, a.Kind+":"+a.Slug, detail)
	s.hub.notify()
	updated, err := s.store.GetAsset(r.Context(), a.ID)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type hubOwnershipReq struct {
	// user（个人）| dept（部门）
	OwnerKind string `json:"owner_kind"`
	// owner_kind='dept' 时的归属部门（必填、非空）
	OwnerDept string `json:"owner_dept"`
	// 维护人；不传表示不动
	Maintainers []int64 `json:"maintainers"`
}

// PUT /api/hub/{id}/ownership：归属与维护人（docs/design/2026-11-16-asset-ownership.md）。
//
// 规则（已拍板：归属=个人+部门，个人资产 owner 可自愿移交，部门资产移交仅管理员）：
//   - 只改维护人：当前维护人（含个人资产的 owner 本人）或管理员
//   - 移交为 dept：个人资产允许 owner 本人或管理员；部门资产的移交（无论改成什么）仅管理员
//   - 移交为 user（部门→个人）：仅管理员
//   - dept 必须带非空 owner_dept；维护人列表不得为空（防自锁）
func (s *Server) handleHubOwnership(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	if a.OwnerDepartmentID > 0 {
		writeErr(w, http.StatusForbidden, "部门应用保留所属部门，部门审核人可以维护应用")
		return
	}
	var req hubOwnershipReq
	if !readJSON(w, r, &req) {
		return
	}
	v := viewerOf(r)
	manage := v.manages(a.Kind)

	// 未带 owner_kind 表示不改归属：类型与部门都沿用现状（只改维护人时不用重填部门）
	kind := req.OwnerKind
	if kind == "" {
		kind = a.OwnerKind
		if kind == "" {
			kind = "user" // 存量资产
		}
	}
	if kind != "user" && kind != "dept" {
		writeErr(w, http.StatusBadRequest, "owner_kind 只能是 user 或 dept")
		return
	}
	var dept string
	if req.OwnerKind == "" {
		dept = a.OwnerDept
	} else {
		dept = truncateStr(strings.TrimSpace(req.OwnerDept), 64)
		if kind == "dept" && dept == "" {
			writeErr(w, http.StatusBadRequest, "归属为部门时必须填 owner_dept")
			return
		}
		if kind == "user" {
			dept = ""
		}
	}

	// 维护人：不传不动；传了必须非空（防自锁），且都得是存在的启用账号
	maintainers := a.Maintainers
	if req.Maintainers != nil {
		if len(req.Maintainers) == 0 {
			writeErr(w, http.StatusBadRequest, "维护人列表不能为空")
			return
		}
		if len(req.Maintainers) > 50 {
			writeErr(w, http.StatusBadRequest, "维护人最多 50 个")
			return
		}
		for _, id := range req.Maintainers {
			u, err := s.store.GetUser(r.Context(), id)
			if notFound(err) {
				writeErr(w, http.StatusBadRequest, "维护人里有不存在的用户")
				return
			}
			if err != nil {
				s.internalErr(w, r, err)
				return
			}
			if u.Disabled {
				writeErr(w, http.StatusBadRequest, "用户 "+u.Username+" 已被禁用，不能作为维护人")
				return
			}
		}
		maintainers = req.Maintainers
	}

	// 移交判断：归属类型或部门变了就是移交，不是单纯改维护人
	curKind := a.OwnerKind
	if curKind == "" {
		curKind = "user" // 存量资产
	}
	transfer := kind != curKind || (kind == "dept" && dept != a.OwnerDept)
	if transfer && !manage {
		// 个人资产 owner 本人可自愿移交（含改成部门）；部门资产的移交只有管理员
		if curKind != "user" || kind != "dept" || a.OwnerID == nil || *a.OwnerID != v.user.ID {
			writeErr(w, http.StatusForbidden, "移交归属需要管理员；个人资产的 owner 本人可以自愿移交")
			return
		}
	}
	if !transfer && !manage && !v.maintains(a) {
		writeErr(w, http.StatusForbidden, "只有当前维护人或管理员能改维护人")
		return
	}

	if err := s.store.UpdateOwnership(r.Context(), a.ID, kind, dept, maintainers); err != nil {
		if notFound(err) {
			writeErr(w, http.StatusNotFound, "能力不存在")
			return
		}
		s.internalErr(w, r, err)
		return
	}
	// 审计只记变化，不记敏感内容
	detail := map[string]any{"id": a.ID, "owner_kind": kind}
	if transfer {
		detail["owner_dept"] = dept
		detail["from"] = map[string]any{"owner_kind": curKind, "owner_dept": a.OwnerDept}
	}
	if req.Maintainers != nil {
		detail["maintainers"] = maintainers
	}
	s.audit(r, auditAssetOwnership, a.Kind+":"+a.Slug, detail)
	s.hub.notify()
	updated, err := s.store.GetAsset(r.Context(), a.ID)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// scopeNeedsReview：管理员、连接、自由收录模式，以及收窄范围都直接生效；
// 负责人把范围改大（超出现在的范围）要审核。
func (s *Server) scopeNeedsReview(r *http.Request, a *store.Asset, sc store.Scope) (bool, error) {
	v := viewerOf(r)
	if a.Kind == store.KindConnection || v.manages(a.Kind) {
		return false, nil
	}
	userIn := func(id int64) bool {
		u, err := s.store.GetUser(r.Context(), id)
		if err != nil {
			return false
		}
		acc, err := s.store.UserAccess(r.Context(), id)
		if err != nil {
			return false
		}
		return a.Scope.AllowsAccess(u.ID, u.Department, acc)
	}
	if sc.Within(a.Scope, userIn) {
		return false, nil
	}
	set, err := s.appSettings(r.Context())
	if err != nil {
		return false, err
	}
	return set.AdmissionMode != "open", nil
}

// DELETE /api/hub/{id}：彻底删除（管理员）。
func (s *Server) handleHubDelete(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	if !viewerOf(r).manages(a.Kind) {
		writeErr(w, http.StatusForbidden, "删除需要管理权限")
		return
	}
	if err := s.store.DeleteAsset(r.Context(), a.ID); err != nil {
		s.internalErr(w, r, err)
		return
	}
	if a.Kind == store.KindApp {
		// 应用自带的数据保留 30 天再清掉
		if err := s.store.DeleteAssetAppRows(r.Context(), a.ID); err != nil {
			s.log.Warn("标记删除应用数据失败", "err", err)
		}
	}
	s.dropConnClient(a.ID)
	s.audit(r, auditAssetDelete, a.Kind+":"+a.Slug, map[string]any{"id": a.ID})
	s.hub.notify()
	w.WriteHeader(http.StatusNoContent)
}

// POST / DELETE /api/hub/{id}/subscription：在自己的 Agent 终端里启用 / 停用一项「自己启用」的能力。
func (s *Server) handleHubSubscribe(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	v := viewerOf(r)
	if r.Method == http.MethodPost {
		if !available(v, a) {
			writeErr(w, http.StatusForbidden, "这项能力不在你的可用范围内")
			return
		}
		if err := s.store.Subscribe(r.Context(), v.user.ID, a.ID); err != nil {
			s.internalErr(w, r, err)
			return
		}
	} else if err := s.store.Unsubscribe(r.Context(), v.user.ID, a.ID); err != nil {
		s.internalErr(w, r, err)
		return
	}
	s.hub.notify()
	w.WriteHeader(http.StatusNoContent)
}

// ---- 审核 ----

type assetReviewItem struct {
	Asset    *store.Asset `json:"asset"`
	Version  int          `json:"version"`
	Spec     *assetSpec   `json:"spec"`
	Previous *assetSpec   `json:"previous"`
	// 上一个线上版本号，0 表示首次提交
	PreviousVersion int       `json:"previous_version"`
	Publisher       string    `json:"publisher"`
	PublisherName   string    `json:"publisher_name"`
	Department      string    `json:"department"`
	CreatedAt       time.Time `json:"created_at"`
}

// GET /api/admin/hub/review：待审核的技能、提示词与微应用版本。
func (s *Server) handleHubReviewQueue(w http.ResponseWriter, r *http.Request) {
	pending, err := s.store.PendingAssetVersions(r.Context())
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	users, err := s.userIndex(r)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	out := []assetReviewItem{}
	for _, pv := range pending {
		a, err := s.store.GetAsset(r.Context(), pv.AssetID)
		if err != nil {
			continue
		}
		it := assetReviewItem{Asset: a, Version: pv.Version, Spec: parseSpec(pv.Spec), CreatedAt: pv.CreatedAt}
		if lv, err := s.store.LiveAssetVersion(r.Context(), a.ID); err == nil {
			it.Previous, it.PreviousVersion = parseSpec(lv.Spec), lv.Version
		}
		if u := users[derefID(pv.CreatedBy)]; u != nil {
			it.Publisher, it.PublisherName, it.Department = u.Username, u.DisplayName, u.Department
		}
		out = append(out, it)
	}
	scopes, err := s.scopeRequests(r, users)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "scopes": scopes})
}

// scopeReviewItem 是一条「扩大可用范围」的申请。
type scopeReviewItem struct {
	Asset         *store.Asset `json:"asset"`
	Spec          *assetSpec   `json:"spec"`
	Scope         store.Scope  `json:"scope"`
	Requested     store.Scope  `json:"requested"`
	Publisher     string       `json:"publisher"`
	PublisherName string       `json:"publisher_name"`
	Department    string       `json:"department"`
	CreatedAt     *time.Time   `json:"created_at"`
}

func (s *Server) scopeRequests(r *http.Request, users userIndex) ([]scopeReviewItem, error) {
	assets, err := s.store.ListAssets(r.Context())
	if err != nil {
		return nil, err
	}
	out := []scopeReviewItem{}
	for _, a := range assets {
		if a.OwnerDepartmentID > 0 || a.PendingScope == nil {
			continue
		}
		it := scopeReviewItem{Asset: a, Scope: a.Scope, Requested: *a.PendingScope, CreatedAt: a.ScopeRequestedAt}
		if lv, err := s.store.LiveAssetVersion(r.Context(), a.ID); err == nil {
			it.Spec = parseSpec(lv.Spec)
		} else {
			it.Spec = &assetSpec{Title: a.Title, Description: a.Description}
		}
		if u := users[derefID(a.OwnerID)]; u != nil {
			it.Publisher, it.PublisherName, it.Department = u.Username, u.DisplayName, u.Department
		}
		out = append(out, it)
	}
	return out, nil
}

type scopeReviewReq struct {
	AssetID int64  `json:"asset_id"`
	Action  string `json:"action"`
	Note    string `json:"note"`
}

// POST /api/admin/hub/scope-review：通过或驳回扩大范围的申请。
func (s *Server) handleHubScopeReview(w http.ResponseWriter, r *http.Request) {
	var req scopeReviewReq
	if !readJSON(w, r, &req) {
		return
	}
	a, err := s.store.GetAsset(r.Context(), req.AssetID)
	if notFound(err) {
		writeErr(w, http.StatusNotFound, "能力不存在")
		return
	}
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if a.OwnerDepartmentID > 0 {
		writeErr(w, http.StatusForbidden, "请在归属部门审核时设置共享范围")
		return
	}
	if req.Action != "approve" && req.Action != "reject" {
		writeErr(w, http.StatusBadRequest, "action 只能是 approve 或 reject")
		return
	}
	if req.Action == "reject" && strings.TrimSpace(req.Note) == "" {
		writeErr(w, http.StatusBadRequest, "驳回需要填写原因")
		return
	}
	ok, err := s.store.ResolveAssetScope(r.Context(), a.ID, req.Action == "approve", truncate(req.Note, 1000))
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "这项能力没有待审核的范围申请")
		return
	}
	action := auditReviewApprove
	if req.Action == "reject" {
		action = auditReviewReject
	}
	s.notifyFeishuResult(a.OwnerID, a.Title, req.Action)
	s.audit(r, action, a.Kind+":"+a.Slug+"#scope", map[string]any{"requested": a.PendingScope, "note": truncate(req.Note, 500)})
	s.hub.notify()
	w.WriteHeader(http.StatusNoContent)
}

type assetReviewReq struct {
	AssetID int64  `json:"asset_id"`
	Version int    `json:"version"`
	Action  string `json:"action"`
	Note    string `json:"note"`
}

// POST /api/admin/hub/review：通过或驳回一个版本。
func (s *Server) handleHubReview(w http.ResponseWriter, r *http.Request) {
	var req assetReviewReq
	if !readJSON(w, r, &req) {
		return
	}
	a, err := s.store.GetAsset(r.Context(), req.AssetID)
	if notFound(err) {
		writeErr(w, http.StatusNotFound, "能力不存在")
		return
	}
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if a.OwnerDepartmentID > 0 {
		writeErr(w, http.StatusForbidden, "请从归属部门的审核队列处理此应用")
		return
	}
	var to string
	switch req.Action {
	case "approve":
		to = store.StatusPublished
	case "reject":
		to = store.StatusRejected
		if strings.TrimSpace(req.Note) == "" {
			writeErr(w, http.StatusBadRequest, "驳回需要填写原因")
			return
		}
	default:
		writeErr(w, http.StatusBadRequest, "action 只能是 approve 或 reject")
		return
	}
	ok, err := s.store.SetAssetVersionStatus(r.Context(), a.ID, req.Version, []string{store.StatusPending}, to, currentUser(r).ID, truncate(req.Note, 1000))
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "这个版本不是待审核状态")
		return
	}
	if to == store.StatusPublished && req.Version > a.LiveVersion {
		if pv, err := s.store.GetAssetVersion(r.Context(), a.ID, req.Version); err == nil {
			sp := parseSpec(pv.Spec)
			_ = s.store.UpdateAsset(r.Context(), a.ID, store.AssetPatch{Title: &sp.Title, Description: &sp.Description})
		}
	}
	action := auditReviewApprove
	if to == store.StatusRejected {
		action = auditReviewReject
	}
	s.notifyFeishuResult(a.OwnerID, a.Title, req.Action)
	s.audit(r, action, a.Kind+":"+a.Slug+"#"+strconv.Itoa(req.Version), map[string]any{"note": truncate(req.Note, 500)})
	s.hub.notify()
	w.WriteHeader(http.StatusNoContent)
}

// ---- 应用的可用范围与下发方式 ----

type pluginPolicyReq struct {
	Scope    store.Scope `json:"scope"`
	Delivery string      `json:"delivery"`
}

// PUT /api/admin/plugin-policies/{name...}
func (s *Server) handlePutPluginPolicy(w http.ResponseWriter, r *http.Request) {
	name, ok := packageName(w, r)
	if !ok {
		return
	}
	var req pluginPolicyReq
	if !readJSON(w, r, &req) {
		return
	}
	if req.Delivery != store.DeliveryAuto && req.Delivery != store.DeliveryOptional {
		writeErr(w, http.StatusBadRequest, "下发方式只能是 auto 或 optional")
		return
	}
	if _, err := s.store.GetPackage(r.Context(), name); notFound(err) {
		writeErr(w, http.StatusNotFound, "包不存在")
		return
	} else if err != nil {
		s.internalErr(w, r, err)
		return
	}
	p := store.PluginPolicy{Name: name, Scope: req.Scope.Normalize(), Delivery: req.Delivery}
	if err := s.store.SetPluginPolicy(r.Context(), p, currentUser(r).ID); err != nil {
		s.internalErr(w, r, err)
		return
	}
	s.audit(r, auditPackageEdit, name, map[string]any{"scope": p.Scope, "delivery": p.Delivery})
	s.hub.notify()
	writeJSON(w, http.StatusOK, p)
}

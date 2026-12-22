package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/vibeinging/dsh-neigong/platform/server/internal/extension"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/mcp"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/netguard"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/openapi"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/secret"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/sign"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/sqlconn"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/store"
)

// 企业连接：上游是 MCP 服务或 OpenAPI 描述的接口。凭据只存在 dsh-neigong（主密钥加密），
// 员工的 Agent 通过 dsh-neigong 的 /mcp 调用，dsh-neigong 按人校验后带上凭据转发。

const (
	connResultLimit    = 64 << 10
	defaultConnTimeout = 30 * time.Second
)

// connKey 区分上游 MCP 客户端：只有共享凭据的连接所有人共用一个（user 为 0）；
// 带员工身份的连接每人一个，各自的会话，免得上游把一个人的会话认成另一个人。
type connKey struct {
	asset, user int64
}

type connClients struct {
	mu sync.Mutex
	m  map[connKey]*cachedConn
}

type cachedConn struct {
	key    string
	client *mcp.Client
}

// dropConnClient 丢掉一个连接的全部上游客户端（配置、共享凭据变了，或上游出错要重连）。
func (s *Server) dropConnClient(id int64) {
	s.conns.mu.Lock()
	for k := range s.conns.m {
		if k.asset == id {
			delete(s.conns.m, k)
		}
	}
	s.conns.mu.Unlock()
}

// dropUserConnClient 丢掉一位员工在一个连接上的上游客户端（他的凭据变了）。
func (s *Server) dropUserConnClient(id, userID int64) {
	s.conns.mu.Lock()
	delete(s.conns.m, connKey{id, userID})
	s.conns.mu.Unlock()
}

func (s *Server) saveConnSecret(r *http.Request, id int64, plain string) error {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return s.store.SetAssetSecret(r.Context(), id, nil, "")
	}
	sealed, err := s.box.Seal([]byte(plain))
	if err != nil {
		return err
	}
	s.dropConnClient(id)
	return s.store.SetAssetSecret(r.Context(), id, sealed, secret.Hint(plain))
}

// connHeader 按认证方式拼出访问上游要带的共享凭据请求头。
func (s *Server) connHeader(ctx context.Context, assetID int64, sp *assetSpec, override *string) (http.Header, error) {
	h := http.Header{}
	// signature 模式不占静态头：密钥在调用时进签名回调（upstream.go openapiSigner）
	if sp.Auth == nil || sp.Auth.Type == "none" || sp.Auth.Type == "signature" {
		return h, nil
	}
	plain, err := s.connSecret(ctx, assetID, sp, override)
	if err != nil {
		return nil, err
	}
	if plain == "" {
		return nil, errors.New("这个连接需要凭据，但还没有填写")
	}
	switch sp.Auth.Type {
	case "bearer":
		h.Set("Authorization", "Bearer "+plain)
	case "header":
		h.Set(sp.Auth.Header, plain)
	}
	return h, nil
}

func (s *Server) connHTTP(sp *assetSpec) *http.Client {
	t := defaultConnTimeout
	if sp != nil && sp.TimeoutSec > 0 {
		t = time.Duration(sp.TimeoutSec) * time.Second
	}
	base := s.upstream
	return &http.Client{Transport: base.Transport, Timeout: t, CheckRedirect: redirectPolicy(sp)}
}

// sameHostRedirect 不跟随跳到别的主机或从 HTTPS 降级到 HTTP 的重定向。Go 只会在跨域时去掉 Authorization，
// 自定义请求头（X-API-Key、放员工身份的头）会原样带过去；上游一个重定向就能把凭据送到别处。
func sameHostRedirect(req *http.Request, via []*http.Request) error {
	return netguard.SameOriginRedirect(req, via)
}

func redirectPolicy(sp *assetSpec) func(*http.Request, []*http.Request) error {
	if sp == nil || sp.Extension == nil {
		return sameHostRedirect
	}
	return func(req *http.Request, via []*http.Request) error {
		if err := sameHostRedirect(req, via); err != nil {
			return err
		}
		target := (&url.URL{Scheme: req.URL.Scheme, Host: req.URL.Host, Path: req.URL.Path}).String()
		var allowed []string
		if sp.URL != "" {
			allowed = append(allowed, sp.URL)
		}
		if m, err := sp.Extension.manifest(); err == nil {
			allowed = append(allowed, m.Servers...)
		}
		if len(allowed) > 0 && !slices.ContainsFunc(allowed, func(s string) bool { return extension.UnderServer(target, s) }) {
			return fmt.Errorf("上游把请求重定向到了允许路径范围之外的地址（%s），已停止", req.URL.Path)
		}
		return nil
	}
}

// connCaller 是这一次调用的发起人。放在 context 里交给上游客户端：带员工身份的连接每人缓存一个客户端，
// 但员工的部门、角色会变，所以请求头每次按当前的身份现取，不用建客户端时的那一份。
type connCaller struct {
	v    viewer
	base string
}

type connCallerKey struct{}

func withCaller(ctx context.Context, v viewer, base string) context.Context {
	return context.WithValue(ctx, connCallerKey{}, connCaller{v, base})
}

// connClient 取一个连接的上游 MCP 客户端；配置或凭据变了就新建。
// 连接带员工身份时，v 是发起调用的员工、base 是他访问 dsh-neigong 的地址；员工身份的请求头每次请求现取
// （ee_jwt 只有几分钟有效）。
func (s *Server) connClient(ctx context.Context, a *store.Asset, version int, sp *assetSpec, v viewer, base string) (*mcp.Client, error) {
	key := fmt.Sprintf("%d|%s|%s|%s", version, a.SecretHint, sp.URL, sharedNameOf(sp))
	ck := connKey{asset: a.ID}
	perUser := sp.needsPerUserConn()
	if perUser {
		if v.user == nil {
			return nil, errors.New("这个连接按员工本人的身份调用，需要知道是谁在调")
		}
		ck.user = v.user.ID
	}
	s.conns.mu.Lock()
	if s.conns.m == nil {
		s.conns.m = map[connKey]*cachedConn{}
	}
	if c := s.conns.m[ck]; c != nil && c.key == key {
		s.conns.mu.Unlock()
		return c.client, nil
	}
	s.conns.mu.Unlock()
	h, err := s.connHeader(ctx, a.ID, sp, nil)
	if err != nil {
		return nil, err
	}
	c := &mcp.Client{URL: sp.URL, Header: h, HC: s.connHTTP(sp)}
	if perUser {
		// 先取一次：没填凭据、没映射外部账号、签不了令牌这类问题在这里即刻拦截，不留下建不起会话的客户端
		if _, _, err := s.connUserHeaders(ctx, a, sp, v, base); err != nil {
			return nil, err
		}
		uid := v.user.ID
		c.Dynamic = func(ctx context.Context) (http.Header, error) {
			who, ok := ctx.Value(connCallerKey{}).(connCaller)
			if !ok || who.v.user == nil || who.v.user.ID != uid {
				return nil, errors.New("这个连接按员工本人的身份调用，调用时没有带上是谁")
			}
			uh, _, err := s.connUserHeaders(ctx, a, sp, who.v, who.base)
			return uh, err
		}
	}
	s.conns.mu.Lock()
	s.conns.m[ck] = &cachedConn{key: key, client: c}
	s.conns.mu.Unlock()
	return c, nil
}

// discoverTools 向上游取工具清单（MCP）或解析接口文档（OpenAPI）。
func (s *Server) discoverTools(ctx context.Context, sp *assetSpec, client *mcp.Client) ([]*store.ConnectionTool, string, error) {
	var out []*store.ConnectionTool
	switch sp.Type {
	case "sql":
		schemaDesc := "查询已授权只读数据库中的表和视图字段结构"
		if sp.SQL != nil && len(sp.SQL.AllowedTables) > 0 {
			schemaDesc += "（白名单表：" + strings.Join(sp.SQL.AllowedTables, ", ") + "）"
		}
		queryDesc := "执行只读 SELECT / WITH 查询语句（系统自动加只读事务、超时保护与行数上限"
		if sp.SQL != nil && len(sp.SQL.AllowedTables) > 0 {
			queryDesc += "；强制校验表名白名单"
		}
		if sp.SQL != nil && sp.SQL.RowScopeColumn != "" {
			queryDesc += fmt.Sprintf("；强制按 %s 自动行级隔离", sp.SQL.RowScopeColumn)
		}
		queryDesc += "）"
		out = []*store.ConnectionTool{
			{
				Name:        "sql_schema",
				Description: schemaDesc,
				InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
				ReadOnly:    true,
				Enabled:     true,
			},
			{
				Name:        "sql_query",
				Description: queryDesc,
				InputSchema: json.RawMessage(`{"type":"object","required":["query"],"properties":{"query":{"type":"string","description":"只读 SELECT 或 WITH 查询 SQL，例如 SELECT id, title FROM orders"}}}`),
				ReadOnly:    true,
				Enabled:     true,
			},
		}
		return out, "", nil
	case "desktop":
		// The document reader runs on the employee device; do not register a server tool.
		return nil, "", nil
	case "mcp":
		tools, err := client.ListTools(ctx)
		if err != nil {
			return nil, "", err
		}
		usedNames := map[string]bool{}
		for _, t := range tools {
			name := openapi.UniqueToolName(openapi.ToolName(t.Name), usedNames)
			schema := t.InputSchema
			if len(schema) == 0 {
				schema = json.RawMessage(`{"type":"object"}`)
			}
			desc := t.Description
			if desc == "" {
				desc = t.Title
			}
			// MCP 工具默认启用；管理员可以逐个关掉或限定角色
			out = append(out, &store.ConnectionTool{Name: name, Description: desc, InputSchema: schema, ReadOnly: t.ReadOnly(), Enabled: true})
		}
		if sp.Extension.service() {
			m, err := sp.Extension.manifest()
			if err != nil {
				return nil, "", err
			}
			out, _ = applyServiceExtension(m, out)
		}
		return out, client.Instructions, nil
	case "openapi":
		spec, err := openapi.Parse([]byte(sp.OpenAPI))
		if err != nil {
			return nil, "", fmt.Errorf("解析接口文档：%w", err)
		}
		for _, t := range spec.Tools {
			op, _ := json.Marshal(t.Op)
			// 只有只读（GET）的接口默认启用，写操作要管理员确认后打开
			out = append(out, &store.ConnectionTool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema, Operation: op, ReadOnly: t.ReadOnly, Enabled: t.ReadOnly})
		}
		if sp.Extension != nil {
			if err := applyExtension(sp, out); err != nil {
				return nil, "", err
			}
		}
		return out, "", nil
	}
	return nil, "", errors.New("未知的连接类型")
}

// openAPIBase 是 OpenAPI 连接的请求根地址：填了就用填的，否则用文档里 servers 的第一项。
func openAPIBase(sp *assetSpec) (string, error) {
	if sp.URL != "" {
		return sp.URL, nil
	}
	spec, err := openapi.Parse([]byte(sp.OpenAPI))
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(spec.BaseURL, "http://") && !strings.HasPrefix(spec.BaseURL, "https://") {
		return "", errors.New("接口文档里没有完整的 servers 地址，请在连接里填写接口根地址")
	}
	return spec.BaseURL, nil
}

// systemDiscoveryClient 为开启了 ee_jwt 的直连 MCP 构造系统发现客户端（sub="system", sys=true），
// 仅用于同步工具目录与试连（initialize + tools/list），绝不用于 tools/call。
// 当管理员本人未入驻上游业务系统（例如 IT 管理员不在 HR 花名册中）被上游 Fail-Closed 拒签时，
// 回退使用该系统令牌完成工具目录同步。
func (s *Server) systemDiscoveryClient(ctx context.Context, a *store.Asset, sp *assetSpec, base string, secretOverride *string) (*mcp.Client, error) {
	if sp == nil || sp.Type != "mcp" || sp.UserAuth == nil || sp.UserAuth.Mode != userAuthEEJWT {
		return nil, errors.New("连接未启用 ee_jwt")
	}
	h, err := s.connHeader(ctx, a.ID, sp, secretOverride)
	if err != nil {
		return nil, err
	}
	aud := sp.UserAuth.Audience
	if aud == "" {
		aud = a.Slug
	}
	signHeader := func(ctx context.Context) (http.Header, error) {
		tok, err := s.signSystemJWT(ctx, aud, base)
		if err != nil {
			return nil, err
		}
		uh := http.Header{}
		if sp.UserAuth.Header == "" {
			uh.Set("Authorization", "Bearer "+tok)
		} else {
			uh.Set(sp.UserAuth.Header, tok)
		}
		return uh, nil
	}
	if _, err := signHeader(ctx); err != nil {
		return nil, err
	}
	return &mcp.Client{URL: sp.URL, Header: h, HC: s.connHTTP(sp), Dynamic: signHeader}, nil
}

// syncConnectionTools 重新发现工具并替换清单，返回工具数。
// 连接带员工身份时，先用 v（点同步的管理员）自己的身份去取工具清单；
// 若开启了 ee_jwt 且管理员本人不在上游业务系统花名册中被拒签，自动回退为系统发现令牌（sub="system"）同步完整目录。
func (s *Server) syncConnectionTools(ctx context.Context, id int64, v viewer, base string) (int, error) {
	a, err := s.store.GetAsset(ctx, id)
	if err != nil {
		return 0, err
	}
	lv, err := s.store.LiveAssetVersion(ctx, id)
	if err != nil {
		return 0, err
	}
	sp := parseSpec(lv.Spec)
	var client *mcp.Client
	if sp.Extension.service() {
		// 服务扩展的工具清单用系统身份取：不该要求点同步的管理员先有自己的凭据
		if client, err = s.serviceClient(ctx, a, sp, base); err != nil {
			return 0, err
		}
	} else if sp.Type == "mcp" {
		if client, err = s.connClient(ctx, a, lv.Version, sp, v, base); err != nil {
			if errors.Is(err, errNeedCredential) {
				return 0, errors.New("这个连接按员工本人的凭据调用：请先在连接页面填上你自己的凭据，再同步工具")
			}
			if errors.Is(err, errNeedIdentityMapping) {
				return 0, errors.New("这个连接已开启外部账号强映射：请先在连接详情页的「外部账号映射表」中为自己配置映射，再同步工具")
			}
			return 0, err
		}
	}
	ctx, cancel := context.WithTimeout(withCaller(ctx, v, base), 60*time.Second)
	defer cancel()
	tools, _, err := s.discoverTools(ctx, sp, client)
	if err != nil {
		s.dropConnClient(id)
		if !sp.Extension.service() && sp.Type == "mcp" && sp.UserAuth != nil && sp.UserAuth.Mode == userAuthEEJWT {
			if sysClient, serr := s.systemDiscoveryClient(ctx, a, sp, base, nil); serr == nil {
				if sysTools, _, derr := s.discoverTools(ctx, sp, sysClient); derr == nil {
					tools = sysTools
					err = nil
				}
			}
		}
	}
	if err != nil {
		return 0, err
	}
	if err := s.store.ReplaceConnectionTools(ctx, id, tools); err != nil {
		return 0, err
	}
	s.hub.notify()
	return len(tools), nil
}

// callConnectionTool 以员工身份调用连接里的一个工具，返回 MCP 工具结果。
// v 是发起调用的员工，base 是他访问 dsh-neigong 的地址（签 ee_jwt、给授权链接时用）。
func (s *Server) callConnectionTool(ctx context.Context, a *store.Asset, t *store.ConnectionTool, v viewer, base string, args json.RawMessage) json.RawMessage {
	start := time.Now()
	result, mode, ext, err := s.doConnectionCall(ctx, a, t, v, base, args)
	var uid int64
	if v.user != nil {
		uid = v.user.ID
	}
	call := store.ConnectionCall{AssetID: a.ID, Tool: t.Name, UserID: uid, OK: err == nil, LatencyMS: int(time.Since(start).Milliseconds()), AuthMode: mode, Extension: ext}
	// 记下这次用的是哪一份命名共享凭据（空是原连接默认的那一份）
	if lv, metaErr := s.store.LiveAssetVersion(ctx, a.ID); metaErr == nil {
		call.SharedName = sharedNameOf(parseSpec(lv.Spec))
	}
	if err != nil {
		safeErr := scrubInternalURLs(err.Error())
		call.Error = safeErr
		result = mcp.TextResult("调用 "+a.Title+" 失败："+safeErr, true)
		if errors.Is(err, errNeedIdentityMapping) || errors.Is(err, sign.ErrEmptyUserVar) {
			call.Error = "员工缺少必填身份映射或隔离属性（Fail-Closed 阻断）：" + safeErr
			result = mcp.TextResult("调用 "+a.Title+" 被安全拦截（Fail-Closed）："+safeErr+"。网关已拒绝发送空值或降级为共享账号，请联系管理员在「企业连接 → 外部账号映射」或员工资料中补全后再重试。", true)
			if v.user != nil {
				uid := v.user.ID
				_ = s.store.InsertAudit(context.WithoutCancel(ctx), &store.AuditLog{
					ActorID:   &uid,
					ActorName: v.user.Username,
					Action:    "mcp.identity_unmapped",
					Target:    a.Slug + "__" + t.Name,
					Detail:    map[string]any{"connection": a.Slug, "tool": t.Name, "reason": safeErr},
					Via:       "token",
				})
			}
		} else if errors.Is(err, errNeedAuthorize) {
			call.Error = "员工还没授权"
			result = mcp.TextResult(extErrorText(a, base, "authorize", ""), true)
		} else if errors.Is(err, errNeedCredential) {
			// 还没发请求：告诉模型该让员工去哪里填，别当成对方系统的故障去重试
			call.Error = "员工还没填自己的凭据"
			result = mcp.TextResult("调用 "+a.Title+" 需要你本人的凭据，你还没有填。请先打开 "+base+"/credentials/"+strconv.FormatInt(a.ID, 10)+
				" ，在「我的凭据」里填好，再重试。不要用别人的凭据，也不要改用其他工具绕过。", true)
		} else if !t.ReadOnly && outcomeUnknown(err) {
			// 请求已经发出去了，只是没等到回复：对方可能已经执行。
			// 若照常说"失败"，模型会很自然地重试，写操作就可能做两遍（重复建单、重复发消息）。
			call.Error = "结果不确定：" + safeErr
			result = mcp.TextResult("调用 "+a.Title+" 的结果不确定：请求已经发出，但没有等到回复（"+safeErr+"）。"+
				"对方系统可能已经执行了这次操作。请先用查询类工具确认是否已经生效，不要直接重试；确认不了就把情况告诉用户。", true)
		}
	} else if isErrorResult(result) {
		call.OK = false
		call.Error = errorResultSummary(result)
	}
	if rerr := s.store.RecordConnectionCall(context.WithoutCancel(ctx), call); rerr != nil {
		s.log.Warn("记录连接调用失败", "err", rerr)
	}
	return result
}

// outcomeUnknown 判断错误是否发生在请求发出之后、拿到回复之前（超时、连接被断开、上游崩溃返回 EOF）。
// 连不上（拨号失败）说明请求根本没发出去，不算。
func outcomeUnknown(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func isErrorResult(raw json.RawMessage) bool {
	var r struct {
		IsError bool `json:"isError"`
	}
	return json.Unmarshal(raw, &r) == nil && r.IsError
}

var loopbackURLRe = regexp.MustCompile(`https?://(?:127\.0\.0\.1|localhost|\[::1\])(?::\d+)?(?:/[^\s"'<>]*)?`)

func scrubInternalURLs(s string) string {
	return loopbackURLRe.ReplaceAllString(s, "<internal-url>")
}

// errorResultSummary 从 MCP 错误结果中提取简洁摘要写入 connection_calls.error 与审计日志，
// 保留 HTTP 状态码与上游报错原因，同时抹掉内部回环地址（如 http://127.0.0.1:13001/api/swagger）。
func errorResultSummary(raw json.RawMessage) string {
	var r struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return "上游返回错误"
	}
	var parts []string
	for _, c := range r.Content {
		if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
			parts = append(parts, strings.TrimSpace(c.Text))
		}
	}
	if len(parts) == 0 {
		return "上游返回错误"
	}
	s := strings.Join(parts, " ")
	s = loopbackURLRe.ReplaceAllString(s, "<internal-url>")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "上游返回错误"
	}
	return truncateStr(s, 240)
}

// validateToolArgs 在触发写操作网页确认前校验工具参数（必填参数、路径防穿越、body 必填字段），
// 避免明显非法的调用先弹出确认卡浪费员工确认。会模拟应用扩展默认值与 body_lock，避免误拦由服务端注入的字段。
func (s *Server) validateToolArgs(ctx context.Context, a *store.Asset, t *store.ConnectionTool, v viewer, args json.RawMessage) error {
	lv, err := s.store.LiveAssetVersion(ctx, a.ID)
	if err != nil {
		return nil
	}
	sp := parseSpec(lv.Spec)
	var m map[string]any
	if len(bytes.TrimSpace(args)) > 0 {
		dec := json.NewDecoder(strings.NewReader(string(args)))
		dec.UseNumber()
		if err := dec.Decode(&m); err != nil {
			return errors.New("参数不是 JSON 对象")
		}
	}
	if m == nil {
		m = map[string]any{}
	}
	switch sp.Type {
	case "openapi":
		var op openapi.Operation
		if err := json.Unmarshal(t.Operation, &op); err != nil {
			return errors.New("工具缺少接口信息，请重新同步")
		}
		if sp.Extension != nil {
			if root, rerr := openAPIBase(sp); rerr == nil {
				if _, err := sp.Extension.prepare(root, t.Name, m); err != nil {
					return err
				}
			}
		}
		uv, _, err := s.resolveUserVars(ctx, a, sp, v)
		if err != nil {
			return err
		}
		if err := applyBodyLockWithUser(sp, v, uv, m, op); err != nil {
			return err
		}
		return openapi.ValidateArgs(op, t.InputSchema, m)
	case "mcp":
		if _, err := s.resolveConnIdentity(ctx, a, sp, v); err != nil {
			return err
		}
		return openapi.ValidateSchemaRequired(t.InputSchema, m)
	case "sql":
		if _, err := s.resolveConnIdentity(ctx, a, sp, v); err != nil {
			return err
		}
		if t.Name == "sql_query" {
			q, _ := m["query"].(string)
			cfg := s.sqlConfigFromSpec(sp, "")
			if cfg.Dialect == sqlconn.DialectMySQL && cfg.Schema == "" {
				if dsn, derr := s.connSecret(ctx, a.ID, sp, nil); derr == nil && dsn != "" {
					cfg.Schema = sqlconn.ExtractMySQLDBName(dsn)
				}
			}
			if cfg.Dialect == sqlconn.DialectMySQL && cfg.Schema == "" {
				if _, err := sqlconn.ValidateReadOnlySQLForDialect(q, cfg.Dialect); err != nil {
					return err
				}
			} else if _, err := sqlconn.ValidateQuery(q, cfg); err != nil {
				return err
			}
		}
		return nil
	}
	return nil
}

// doConnectionCall 发出一次调用。另外返回这次带的员工身份（空 / ee_jwt / user_secret / impersonate）和
// 扩展的版本（`作者/名字@版本#摘要前 12 位`，不是扩展装的就是空），都记进调用记录。
func (s *Server) doConnectionCall(ctx context.Context, a *store.Asset, t *store.ConnectionTool, v viewer, base string, args json.RawMessage) (json.RawMessage, string, string, error) {
	lv, err := s.store.LiveAssetVersion(ctx, a.ID)
	if err != nil {
		return nil, "", "", err
	}
	sp := parseSpec(lv.Spec)
	mode := ""
	if sp.UserAuth != nil {
		mode = sp.UserAuth.Mode
	} else if sp.IdentityMap != nil && sp.IdentityMap.ImpersonateHeader != "" {
		mode = "impersonate"
	}
	ext := sp.Extension.label()
	switch sp.Type {
	case "mcp":
		if _, err := s.resolveConnIdentity(ctx, a, sp, v); err != nil {
			return nil, mode, ext, err
		}
		service := sp.Extension.service()
		if service {
			if p := sp.UserAuth.personal(); p != "" {
				mode = p
			}
			if !s.extBreak.allow(a.ID) {
				return nil, mode, ext, errExtBroken
			}
			if args, err = sp.Extension.prepareService(t.Name, args); err != nil {
				return nil, mode, ext, err
			}
		}
		client, err := s.connClient(ctx, a, lv.Version, sp, v, base)
		if err != nil {
			return nil, mode, ext, err
		}
		res, err := client.CallTool(withCaller(ctx, v, base), t.Name, args)
		if service {
			// 凭据没填、还没授权、未映射外部账号这类问题不是扩展的故障，不计入熔断
			s.extBreak.report(a.ID, err != nil && !errors.Is(err, errNeedCredential) && !errors.Is(err, errNeedAuthorize) && !errors.Is(err, errNeedIdentityMapping))
		}
		if err != nil {
			if sp.needsPerUserConn() {
				s.dropUserConnClient(a.ID, v.user.ID)
			} else {
				s.dropConnClient(a.ID)
			}
			return nil, mode, ext, err
		}
		if service {
			if mapped, code := extToolResult(a, base, res); code != "" {
				return mapped, mode, ext, nil
			}
		}
		if sp.Extension != nil {
			if m, err := sp.Extension.manifest(); err == nil {
				if mt := m.Tool(t.Name); mt != nil && len(mt.Keep) > 0 {
					if filtered, ferr := filterMCPResult(res, mt.Keep); ferr != nil {
						return nil, mode, ext, ferr
					} else {
						res = filtered
					}
				}
			}
		}
		return limitMCPResult(res, connResultLimit), mode, ext, nil
	case "openapi":
		var op openapi.Operation
		if err := json.Unmarshal(t.Operation, &op); err != nil {
			return nil, mode, ext, errors.New("工具缺少接口信息，请重新同步")
		}
		root, err := openAPIBase(sp)
		if err != nil {
			return nil, mode, ext, err
		}
		var m map[string]any
		dec := json.NewDecoder(strings.NewReader(string(args)))
		dec.UseNumber()
		if len(args) > 0 {
			if err := dec.Decode(&m); err != nil {
				return nil, mode, ext, errors.New("参数不是 JSON 对象")
			}
		}
		if m == nil {
			m = map[string]any{}
		}
		// 扩展装的连接：只往清单列出的地址发，补上不由模型填的参数；返回只留清单要的字段
		var keep []string
		if sp.Extension != nil {
			if keep, err = sp.Extension.prepare(root, t.Name, m); err != nil {
				return nil, mode, ext, err
			}
		}
		// 解析平台级外部账号映射、主兼岗与扩展字段（配置了 Fail-Closed 或切人头时未映射直接阻断）
		uv, _, err := s.resolveUserVars(ctx, a, sp, v)
		if err != nil {
			return nil, mode, ext, err
		}
		// 锁定段：权限声明之类的字段按当前员工生成，模型参数改不动（承接层注入轴，同步覆盖 OpenAPI 同名 query 参数）
		if err := applyBodyLockWithUser(sp, v, uv, m, op); err != nil {
			return nil, mode, ext, err
		}
		if sp.Inject != nil && len(sp.Inject.QueryLock) > 0 {
			appendLockedQueryParams(&op, m, sp.Inject.QueryLock)
		}
		h, err := s.connHeader(ctx, a.ID, sp, nil)
		if err != nil {
			return nil, mode, ext, err
		}
		uh, _, err := s.connUserHeaders(ctx, a, sp, v, base)
		if err != nil {
			return nil, mode, ext, err
		}
		for k, vs := range uh {
			h[k] = vs
		}
		// 有 keep 时先多读一些，否则 >64KiB 的合法 JSON 会绕过字段筛选，
		// 把清单要求隐藏的字段原样带回模型。读到的内容仍受 4MiB 上限约束。
		readLimit := int64(connResultLimit + 1)
		if len(keep) > 0 {
			readLimit = 4<<20 + 1
		}
		status, body, err := openapi.Call(ctx, s.connHTTP(sp), root, op, m, h, readLimit, s.openapiSigner(ctx, a, sp, v, uv))
		if err != nil {
			return nil, mode, ext, err
		}
		if status < 400 && len(keep) > 0 {
			if len(body) > 4<<20 {
				return nil, mode, ext, errors.New("响应超过 4 MiB 上限，为防止绕过 keep 字段过滤已拒绝返回")
			}
			body = extension.Keep(body, keep)
		}
		text := string(body)
		if len(body) > connResultLimit {
			text = strings.ToValidUTF8(string(body[:connResultLimit]), "") + "\n…（结果过长，已截断）"
		}
		if status >= 400 {
			return mcp.TextResult(fmt.Sprintf("HTTP %d\n%s", status, scrubInternalURLs(text)), true), mode, ext, nil
		}
		return mcp.TextResult(text, false), mode, ext, nil
	case "sql":
		uv, _, err := s.resolveUserVars(ctx, a, sp, v)
		if err != nil {
			return nil, mode, ext, err
		}
		dsn, err := s.connSecret(ctx, a.ID, sp, nil)
		if err != nil || strings.TrimSpace(dsn) == "" {
			if err != nil {
				return nil, mode, ext, err
			}
			return nil, mode, ext, errors.New("受控只读 SQL 连接未配置数据库 DSN 凭据")
		}
		var scopeVal string
		if sp.SQL != nil && sp.SQL.RowScopeColumn != "" {
			scopeVal, err = renderSQLRowScopeFromVars(sp, v, uv)
			if err != nil {
				return nil, mode, ext, err
			}
			mode = "sql_row_scope"
		}
		cfg := s.sqlConfigFromSpec(sp, scopeVal)
		switch t.Name {
		case "sql_schema":
			info, err := sqlconn.IntrospectSchema(ctx, dsn, cfg)
			if err != nil {
				return nil, mode, ext, err
			}
			raw, _ := json.Marshal(info)
			return limitMCPResult(mcp.TextResult(string(raw), false), connResultLimit), mode, ext, nil
		case "sql_query":
			var m map[string]any
			if len(args) > 0 {
				if err := json.Unmarshal(args, &m); err != nil {
					return nil, mode, ext, errors.New("参数不是 JSON 对象")
				}
			}
			q, _ := m["query"].(string)
			res, err := sqlconn.ExecuteReadOnlyQuery(ctx, dsn, cfg, q)
			if err != nil {
				return mcp.TextResult(err.Error(), true), mode, ext, nil
			}
			raw, _ := json.Marshal(res)
			return limitMCPResult(mcp.TextResult(string(raw), false), connResultLimit), mode, ext, nil
		default:
			return nil, mode, ext, fmt.Errorf("未知 SQL 工具 %q", t.Name)
		}
	}
	return nil, mode, ext, errors.New("未知的连接类型")
}

// filterMCPResult 在工具声明了 keep 时对 MCP 文本返回块应用字段裁剪，并剥离 structuredContent 防止旁路泄露。
func filterMCPResult(raw json.RawMessage, keep []string) (json.RawMessage, error) {
	if len(keep) == 0 {
		return raw, nil
	}
	var r struct {
		Content []map[string]any `json:"content"`
		IsError bool             `json:"isError,omitempty"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || r.IsError || len(r.Content) == 0 {
		return raw, nil
	}
	if len(raw) > 4<<20 {
		return nil, errors.New("响应超过 4 MiB 上限，为防止绕过 keep 字段过滤已拒绝返回")
	}
	for i, c := range r.Content {
		if text, ok := c["text"].(string); ok && c["type"] == "text" {
			if len(text) > 4<<20 {
				return nil, errors.New("响应超过 4 MiB 上限，为防止绕过 keep 字段过滤已拒绝返回")
			}
			r.Content[i]["text"] = string(extension.Keep([]byte(text), keep))
		}
	}
	out, err := json.Marshal(r)
	if err != nil {
		return raw, nil
	}
	return out, nil
}

// limitMCPResult 让 MCP 连接的结果与 OpenAPI 连接一样受 connResultLimit 约束。
// 上游一次返回几 MB（整张表、整份日志）会直接撑爆模型上下文或白烧 token，
// 所以超长时文字块按剩余额度截断，非文字块（如 base64 图片）和 structuredContent 丢弃，
// 末尾提示模型缩小查询范围；isError 原样保留。
func limitMCPResult(raw json.RawMessage, limit int) json.RawMessage {
	if len(raw) <= limit {
		return raw
	}
	var r struct {
		Content []map[string]any `json:"content"`
		IsError bool             `json:"isError"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return mcp.TextResult("结果过长且无法解析，已丢弃；请缩小查询范围后重试", true)
	}
	var b strings.Builder
	left := limit
	dropped := 0
	for _, c := range r.Content {
		text, ok := c["text"].(string)
		if c["type"] != "text" || !ok {
			dropped++
			continue
		}
		if left <= 0 {
			break
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		if len(text) > left {
			text = cutUTF8(text, left)
		}
		b.WriteString(text)
		left -= len(text)
	}
	note := fmt.Sprintf("\n…（结果过长，只保留前 %d KB", limit>>10)
	if dropped > 0 {
		note += fmt.Sprintf("，另有 %d 个非文字内容未返回", dropped)
	}
	note += "；请缩小查询范围或分页后再查）"
	return mcp.TextResult(b.String()+note, r.IsError)
}

// cutUTF8 截到不超过 n 字节，且不切断多字节字符。
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// ---- 管理接口 ----

func (s *Server) loadConnection(w http.ResponseWriter, r *http.Request) (*store.Asset, bool) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return nil, false
	}
	if a.Kind != store.KindConnection {
		writeErr(w, http.StatusNotFound, "连接不存在")
		return nil, false
	}
	return a, true
}

// POST /api/admin/connections/{id}/sync：重新发现工具。
func (s *Server) handleConnSync(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadConnection(w, r)
	if !ok {
		return
	}
	s.dropConnClient(a.ID)
	n, err := s.syncConnectionTools(r.Context(), a.ID, viewerOf(r), s.callerBase(r))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tools": n})
}

type connToolReq struct {
	Enabled       bool     `json:"enabled"`
	Roles         []int64  `json:"roles"`
	DepartmentIDs *[]int64 `json:"department_ids,omitempty"`
}

// PATCH /api/admin/connections/{id}/tools/{name}：启用 / 停用工具，限定角色与可选部门。
func (s *Server) handleConnTool(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadConnection(w, r)
	if !ok {
		return
	}
	var req connToolReq
	if !readJSON(w, r, &req) {
		return
	}
	name := r.PathValue("name")
	var err error
	if req.DepartmentIDs != nil {
		err = s.store.SetConnectionToolPolicy(r.Context(), a.ID, name, req.Enabled, dedupe(req.Roles), dedupe(*req.DepartmentIDs))
	} else {
		err = s.store.SetConnectionTool(r.Context(), a.ID, name, req.Enabled, dedupe(req.Roles))
	}
	if err != nil {
		if notFound(err) {
			writeErr(w, http.StatusNotFound, "工具不存在")
			return
		}
		s.internalErr(w, r, err)
		return
	}
	detail := map[string]any{"enabled": req.Enabled, "roles": req.Roles}
	if req.DepartmentIDs != nil {
		detail["department_ids"] = dedupe(*req.DepartmentIDs)
	}
	s.audit(r, auditConnTool, a.Slug+"__"+name, detail)
	s.hub.notify()
	w.WriteHeader(http.StatusNoContent)
}

type connTestReq struct {
	Spec   json.RawMessage `json:"spec"`
	Secret *string         `json:"secret"`
	// 编辑已有连接时传 id：没填凭据就用已存的
	ID int64 `json:"id"`
	// 新建连接保存前试连时传页面上的 slug：ee_jwt 默认 aud 用它，不能拿占位 "test" 去签
	Slug string `json:"slug"`
}

// POST /api/admin/connections/test：用还没保存的配置试连，返回能发现的工具。
func (s *Server) handleConnTest(w http.ResponseWriter, r *http.Request) {
	var req connTestReq
	if !readJSONLimit(w, r, &req, 6<<20) {
		return
	}
	sp, _, ok := s.decodeSpec(w, r, store.KindConnection, req.Spec)
	if !ok {
		return
	}
	if req.Slug != "" && (!slugRe.MatchString(req.Slug) || len(req.Slug) > maxSlug) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "连接的标识不合法，应是小写字母、数字和连字符"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	h, err := s.connHeader(ctx, req.ID, sp, req.Secret)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var client *mcp.Client
	var probe *store.Asset
	if sp.Type == "mcp" {
		client = &mcp.Client{URL: sp.URL, Header: h, HC: s.connHTTP(sp)}
		if sp.UserAuth != nil {
			// 试连时用点「测试」的管理员自己的身份；user_secret 的连接还没保存时没法填凭据，只带共享凭据去试
			if req.ID > 0 {
				probe, _ = s.store.GetAsset(ctx, req.ID)
			}
			if probe == nil {
				slug := req.Slug
				if slug == "" {
					slug = "test"
				}
				probe = &store.Asset{Slug: slug}
			}
			v, base := viewerOf(r), s.callerBase(r)
			if _, err := s.userAuthHeader(ctx, probe, sp, v, base); err == nil {
				client.Dynamic = func(ctx context.Context) (http.Header, error) { return s.userAuthHeader(ctx, probe, sp, v, base) }
			} else if !errors.Is(err, errNeedCredential) {
				writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
	}
	start := time.Now()
	if sp.Type == "sql" {
		dsn, derr := s.connSecret(ctx, req.ID, sp, req.Secret)
		if derr != nil || strings.TrimSpace(dsn) == "" {
			msg := "请输入只读数据库连接 DSN（postgres://... 或 mysql://...）"
			if derr != nil {
				msg = derr.Error()
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg, "latency_ms": time.Since(start).Milliseconds()})
			return
		}
		info, serr := sqlconn.IntrospectSchema(ctx, dsn, s.sqlConfigFromSpec(sp, ""))
		if serr != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": serr.Error(), "latency_ms": time.Since(start).Milliseconds()})
			return
		}
		tools, _, _ := s.discoverTools(ctx, sp, nil)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"tools":        tools,
			"schema":       info,
			"instructions": fmt.Sprintf("已连接 %s（%s），发现 %d 张只读表/视图。", sqlDialectLabel(info.Dialect), info.Schema, len(info.Tables)),
			"latency_ms":   time.Since(start).Milliseconds(),
		})
		return
	}
	tools, instructions, err := s.discoverTools(ctx, sp, client)
	if err != nil && !sp.Extension.service() && sp.Type == "mcp" && sp.UserAuth != nil && sp.UserAuth.Mode == userAuthEEJWT && probe != nil {
		if sysClient, serr := s.systemDiscoveryClient(ctx, probe, sp, s.callerBase(r), req.Secret); serr == nil {
			if sysTools, sysInst, derr := s.discoverTools(ctx, sp, sysClient); derr == nil {
				tools, instructions, err = sysTools, sysInst, nil
			}
		}
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error(), "latency_ms": time.Since(start).Milliseconds()})
		return
	}
	resp := map[string]any{"ok": true, "tools": tools, "instructions": instructions, "latency_ms": time.Since(start).Milliseconds()}
	if sp.Type == "openapi" {
		if base, err := openAPIBase(sp); err == nil {
			resp["base_url"] = base
		} else {
			resp["ok"], resp["error"] = false, err.Error()
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// callerBase 是这次请求的人访问 dsh-neigong 用的地址：系统设置里填了「访问地址」就用它，否则按请求推断。
// 签 ee_jwt 时作签发方，所以要稳定：生产环境应当在系统设置里填好。
func (s *Server) callerBase(r *http.Request) string {
	base, err := s.connectBase(r.Context(), r)
	if err != nil {
		return ""
	}
	return base
}

func sqlDialectLabel(dialect string) string {
	if strings.EqualFold(strings.TrimSpace(dialect), sqlconn.DialectMySQL) {
		return "MySQL"
	}
	return "PostgreSQL"
}

func renderSQLRowScopeFromVars(sp *assetSpec, v viewer, uv map[string]string) (string, error) {
	if sp == nil || sp.SQL == nil || sp.SQL.RowScopeColumn == "" {
		return "", nil
	}
	tpl := sp.SQL.RowScopeVar
	if tpl == "" {
		tpl = "{{user.department}}"
	}
	return sign.Render(tpl, sign.Vars{User: uv, Session: sessionOf(v), StrictUserVars: v.user != nil})
}

func (s *Server) renderSQLRowScopeValue(ctx context.Context, a *store.Asset, sp *assetSpec, v viewer) (string, error) {
	if sp == nil || sp.SQL == nil || sp.SQL.RowScopeColumn == "" {
		return "", nil
	}
	uv, _, err := s.resolveUserVars(ctx, a, sp, v)
	if err != nil {
		return "", err
	}
	return renderSQLRowScopeFromVars(sp, v, uv)
}

func (s *Server) sqlDialFunc() func(ctx context.Context, network, addr string) (net.Conn, error) {
	if s.opts.DemoSite != nil {
		return s.opts.DemoSite.sqlDialContext()
	}
	if s.upstream != nil {
		if tr, ok := s.upstream.Transport.(*http.Transport); ok && tr != nil && tr.DialContext != nil {
			return tr.DialContext
		}
	}
	return nil
}

func (s *Server) sqlConfigFromSpec(sp *assetSpec, rowScopeVal string) sqlconn.Config {
	cfg := sqlconn.Config{
		Dialect:       sqlconn.DialectPostgres,
		RowScopeValue: rowScopeVal,
		DialFunc:      s.sqlDialFunc(),
	}
	if sp != nil {
		cfg.TimeoutSec = sp.TimeoutSec
		if sp.SQL != nil {
			if sp.SQL.Dialect != "" {
				cfg.Dialect = sp.SQL.Dialect
			}
			cfg.Schema = strings.TrimSpace(sp.SQL.Schema)
			cfg.AllowedTables = sp.SQL.AllowedTables
			cfg.MaxRows = sp.SQL.MaxRows
			cfg.RowScopeColumn = sp.SQL.RowScopeColumn
			cfg.RowScopeTables = sp.SQL.RowScopeTables
		}
	}
	if cfg.Dialect != sqlconn.DialectMySQL && cfg.Schema == "" {
		cfg.Schema = "public"
	}
	return cfg
}

// ent_connect：开发者经 Agent 对接外部系统的工具（角色权限，不需要管理模式）。
// 工作流：开发人员自己先跑通一次 → 把成功的样例交给 Agent → Agent 组装配置 →
// replay 验证（平台重放开发人员的成功请求）→ create → sync → 发布走审核。
// 设计：样例是真相，文档只是参考（文档说 A 实测是 B 的，按 B 配并报差异）。
package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/vibeinging/dsh-neigong/platform/server/internal/mcp"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/openapi"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/rbac"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/sqlconn"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/store"
)

// ---- 路由处理器 ----

// handleConnectReplay 用草稿配置重放开发人员的成功样例。权限由路由中间件管（ConnectionsManage）。
func (s *Server) handleConnectReplay(w http.ResponseWriter, r *http.Request) {
	v := viewerOf(r)
	var req struct {
		Spec   json.RawMessage `json:"spec"`
		Secret string          `json:"secret"`
		Sample struct {
			Method string `json:"method"`
			Path   string `json:"path"`
			Query  string `json:"query"`
			Body   string `json:"body"`
		} `json:"sample"`
		ExpectStatus int `json:"expect_status"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var sp assetSpec
	if err := json.Unmarshal(req.Spec, &sp); err != nil {
		writeErr(w, http.StatusBadRequest, "spec 格式不对："+err.Error())
		return
	}
	if msg := validateSpec(store.KindConnection, &sp); msg != "" {
		writeErr(w, http.StatusBadRequest, "连接配置有误："+msg)
		return
	}
	if sp.Type == "desktop" {
		writeErr(w, http.StatusBadRequest, "桌面文档连接器请在 PC 上授权并测试")
		return
	}
	if sp.Type == "sql" {
		dsn := strings.TrimSpace(req.Secret)
		if dsn == "" {
			writeErr(w, http.StatusBadRequest, "受控只读 SQL 连接需要在 secret 中传入只读数据库 DSN（postgres://... 或 mysql://...）")
			return
		}
		cfg := s.sqlConfigFromSpec(&sp, "")
		info, err := sqlconn.IntrospectSchema(r.Context(), dsn, cfg)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":    false,
				"error": err.Error(),
				"hint":  "检查只读数据库 DSN、网络连通性、Schema 与白名单表名是否正确。",
			})
			return
		}
		resp := map[string]any{
			"ok":          true,
			"schema":      info,
			"tools_found": []string{"sql_schema", "sql_query"},
			"hint":        fmt.Sprintf("受控只读 %s（%s）试连成功，发现 %d 张可读表/视图；只读事务与 SQL 护栏已就绪，可以 create 了。", sqlDialectLabel(info.Dialect), info.Schema, len(info.Tables)),
		}
		sampleQuery := strings.TrimSpace(req.Sample.Body)
		if sampleQuery == "" {
			sampleQuery = strings.TrimSpace(req.Sample.Query)
		}
		if sampleQuery != "" {
			if sp.SQL != nil && sp.SQL.RowScopeColumn != "" {
				scopeVal, serr := s.renderSQLRowScopeValue(r.Context(), &store.Asset{Kind: store.KindConnection}, &sp, v)
				if serr != nil {
					resp["ok"] = false
					resp["error"] = serr.Error()
					resp["hint"] = "连接通了，但无法解析当前用户的行级隔离归属值：" + serr.Error()
					writeJSON(w, http.StatusOK, resp)
					return
				}
				cfg.RowScopeValue = scopeVal
			}
			res, qerr := sqlconn.ExecuteReadOnlyQuery(r.Context(), dsn, cfg, sampleQuery)
			if qerr != nil {
				resp["ok"] = false
				resp["error"] = qerr.Error()
				resp["hint"] = "连接通了，但样例只读查询未通过受控护栏校验：" + qerr.Error()
			} else {
				resp["sample_result"] = res
			}
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if sp.Type == "mcp" {
		secret := strings.TrimSpace(req.Secret)
		var override *string
		if secret != "" {
			override = &secret
		}
		h, herr := s.connHeader(r.Context(), 0, &sp, override)
		if herr != nil {
			writeErr(w, http.StatusBadRequest, herr.Error())
			return
		}
		client := &mcp.Client{URL: sp.URL, Header: h, HC: s.connHTTP(&sp)}
		tools, instructions, derr := s.discoverTools(r.Context(), &sp, client)
		if derr != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":    false,
				"error": derr.Error(),
				"hint":  "检查 MCP 服务地址（Streamable HTTP）与认证凭据是否正确。",
			})
			return
		}
		names := make([]string, 0, len(tools))
		for _, t := range tools {
			names = append(names, t.Name)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"tools_found":  names,
			"instructions": instructions,
			"hint":         fmt.Sprintf("MCP 连接成功，发现 %d 个工具。可以 create 了。", len(names)),
		})
		return
	}
	if req.Sample.Method == "" || req.Sample.Path == "" {
		writeErr(w, http.StatusBadRequest, "sample 需要开发人员跑通时的 method 和 path")
		return
	}

	root, err := openAPIBase(&sp)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u := strings.TrimRight(root, "/") + req.Sample.Path
	if req.Sample.Query != "" {
		u += "?" + req.Sample.Query
	}
	var body io.Reader
	if req.Sample.Body != "" {
		body = strings.NewReader(req.Sample.Body)
	}
	preq, err := http.NewRequestWithContext(r.Context(), strings.ToUpper(req.Sample.Method), u, body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "构造请求失败："+err.Error())
		return
	}
	if body != nil {
		preq.Header.Set("Content-Type", "application/json")
	}

	// 挂连接的认证：静态头或签名
	secret := req.Secret
	a := &store.Asset{Kind: store.KindConnection}
	if sp.Auth != nil && sp.Auth.Type != "none" {
		if sp.Auth.Type == "signature" {
			uv, _, _ := s.resolveUserVars(r.Context(), a, &sp, v)
			var override *string
			if secret != "" {
				override = &secret
			}
			signer := s.openapiSigner(r.Context(), a, &sp, v, uv, override)
			if signer != nil {
				var rawBody []byte
				if req.Sample.Body != "" {
					rawBody = []byte(req.Sample.Body)
				}
				if err := signer(preq, rawBody); err != nil {
					writeErr(w, http.StatusBadRequest, "签名失败："+err.Error())
					return
				}
			}
		} else {
			override := secret
			h, err := s.connHeader(r.Context(), 0, &sp, &override)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			for k, vs := range h {
				for _, val := range vs {
					preq.Header.Add(k, val)
				}
			}
		}
	}

	hc := s.connHTTP(&sp)
	resp, err := hc.Do(preq)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": err.Error(),
			"hint": "检查根地址是否可达、认证配置是否正确。",
		})
		return
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))

	expect := req.ExpectStatus
	if expect == 0 {
		expect = 200
	}
	okMatch := resp.StatusCode == expect

	var tools []string
	if strings.TrimSpace(sp.OpenAPI) != "" {
		if spec, err := openapi.Parse([]byte(sp.OpenAPI)); err == nil {
			for _, t := range spec.Tools {
				tools = append(tools, t.Name)
			}
		}
	}

	headersSent := map[string]string{}
	for k := range preq.Header {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "authorization") || strings.HasPrefix(lk, "x-") {
			preview := preq.Header.Get(k)
			if len(preview) > 12 {
				preview = preview[:6] + "…" + preview[len(preview)-4:]
			}
			headersSent[k] = preview
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               okMatch,
		"status":           resp.StatusCode,
		"expect_status":    expect,
		"url":              u,
		"method":           preq.Method,
		"headers_sent":     headersSent,
		"response_excerpt": string(out),
		"tools_found":      tools,
		"hint":             replayHint(okMatch, resp.StatusCode, expect),
	})
}

func replayHint(ok bool, got, expect int) string {
	if ok {
		return "回放成功：平台按这份配置发出的请求，与开发人员手工跑的结果一致。可以 create 了。"
	}
	if got == 401 || got == 403 {
		return "回放被拒（认证/权限不对）。对照开发人员的成功样例检查：认证头名、签名模板、密钥。"
	}
	if got >= 500 {
		return "上游返回错误。检查根地址与路径是否正确。"
	}
	return fmt.Sprintf("状态码 %d（期望 %d）。检查路径、方法与请求体。", got, expect)
}

// handleConnectCreate 创建连接，默认范围=仅自己。
func (s *Server) handleConnectCreate(w http.ResponseWriter, r *http.Request) {
	v := viewerOf(r)
	var req struct {
		Slug   string          `json:"slug"`
		Spec   json.RawMessage `json:"spec"`
		Secret string          `json:"secret"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var sp assetSpec
	if err := json.Unmarshal(req.Spec, &sp); err != nil {
		writeErr(w, http.StatusBadRequest, "spec 格式不对："+err.Error())
		return
	}
	if msg := validateSpec(store.KindConnection, &sp); msg != "" {
		writeErr(w, http.StatusBadRequest, "连接配置有误："+msg)
		return
	}
	if sp.Type == "desktop" && (!documentConnector(req.Slug) || req.Secret != "") {
		writeErr(w, http.StatusBadRequest, "文档连接器请选择已支持的平台，凭据由员工在电脑上授权")
		return
	}
	if !slugRe.MatchString(req.Slug) || len(req.Slug) > maxSlug {
		writeErr(w, http.StatusBadRequest, "标识只能用小写字母、数字和连字符，最多 48 个字符")
		return
	}
	if _, err := s.store.GetAssetBySlug(r.Context(), req.Slug); err == nil {
		writeErr(w, http.StatusConflict, "标识已被使用")
		return
	}
	raw, _ := json.Marshal(sp)
	a := &store.Asset{
		Kind:        store.KindConnection,
		Slug:        req.Slug,
		Title:       sp.Title,
		Description: sp.Description,
		OwnerID:     &v.user.ID,
		Scope:       store.Scope{Users: []int64{v.user.ID}},
		// 连接默认自动生效（范围内的人直接可用），与网页建连接的默认行为一致
		Delivery: store.DeliveryAuto,
	}
	if err := s.store.CreateAsset(r.Context(), a, raw, store.StatusPublished, v.user.ID); err != nil {
		s.internalErr(w, r, err)
		return
	}
	// 凭据：加密后写入
	if req.Secret != "" {
		sealed, err := s.box.Seal([]byte(req.Secret))
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		if err := s.store.SetAssetSecret(r.Context(), a.ID, sealed, secretHintOf(req.Secret)); err != nil {
			s.internalErr(w, r, err)
			return
		}
	}
	// 自动同步工具（兼容 OpenAPI / MCP / 受控只读 SQL）
	toolsSynced := 0
	if n, err := s.syncConnectionTools(r.Context(), a.ID, v, s.callerBase(r)); err == nil {
		toolsSynced = n
	} else if sp.Type == "openapi" && strings.TrimSpace(sp.OpenAPI) != "" {
		if spec, perr := openapi.Parse([]byte(sp.OpenAPI)); perr == nil {
			tools := []*store.ConnectionTool{}
			for _, t := range spec.Tools {
				op, _ := json.Marshal(t.Op)
				tools = append(tools, &store.ConnectionTool{
					Name: t.Name, Description: t.Description, InputSchema: t.InputSchema,
					Operation: op, ReadOnly: t.ReadOnly, Enabled: t.ReadOnly,
				})
			}
			if rerr := s.store.ReplaceConnectionTools(r.Context(), a.ID, tools); rerr == nil {
				toolsSynced = len(tools)
			}
		}
	}
	s.audit(r, auditAssetCreate, "connection:"+req.Slug, map[string]any{"via": "agent"})
	s.hub.notify()
	writeJSON(w, http.StatusCreated, map[string]any{
		"asset":        a,
		"tools_synced": toolsSynced,
		"hint":         "连接已创建（范围=仅自己）。要给同事用，在网页上改可用范围并提交审核。",
	})
}

// handleConnectSync 开发者侧的工具同步（复用管理端的逻辑，路由挂在 /api/me/ 下让 agent 工具可达）。
// 仅凭 creative.use（使用创造模式）权限时只允许同步自己名下/维护的连接，防止越权操作企业托管连接。
func (s *Server) handleConnectSync(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadConnection(w, r)
	if !ok {
		return
	}
	v := viewerOf(r)
	if !v.access.Has(rbac.ConnectionsManage) && !v.maintains(a) {
		writeErr(w, http.StatusForbidden, "仅「管理企业连接」管理员或连接维护人可同步工具")
		return
	}
	s.handleConnSync(w, r)
}

// secretHintOf 给凭据生成一个不泄露的提示。
func secretHintOf(secret string) string {
	if len(secret) <= 4 {
		return "已设"
	}
	return secret[:2] + "…" + secret[len(secret)-2:]
}

// ---- agentSpecs ----

func init() {
	for k, v := range map[string]*agentSpec{
		"POST /api/me/connections/replay": {
			Tool: "ent_connect", Action: "replay",
			Summary: "用草稿配置验证连通性与真实输出：支持 OpenAPI 样例重放、MCP 工具发现、以及受控只读 SQL（PostgreSQL / MySQL Schema 探测 + 只读样例查询）",
			En:      "Replay a working sample or test SQL/MCP connection", Effect: effRead,
			Params: []agentParam{
				{Name: "spec", Type: "object", Required: true, In: "body", Desc: "连接配置（{type: 'openapi'|'mcp'|'sql', ...}）"},
				{Name: "secret", Type: "string", In: "body", Desc: "凭据/签名密钥/只读数据库 DSN（只写不读）"},
				{Name: "sample", Type: "object", Required: false, In: "body", Desc: "OpenAPI 必填：{method, path, query, body}；SQL 可选（body 填只读 SELECT 验证行隔离或字段）；MCP 可省略"},
				{Name: "expect_status", Type: "integer", In: "body", Desc: "OpenAPI 期望的状态码（默认 200）"},
			},
		},
		"POST /api/me/connections": {
			Tool: "ent_connect", Action: "create",
			Summary: "创建连接（默认范围=仅自己）。create 之前必须先用 replay 验证通过",
			En:      "Create a connection", Effect: effWrite,
			Params: []agentParam{
				{Name: "slug", Type: "string", Required: true, In: "body", Desc: "连接标识（小写字母、数字、连字符）"},
				{Name: "spec", Type: "object", Required: true, In: "body", Desc: "连接配置：{type: 'openapi'|'mcp'|'sql', title, url, openapi, sql, auth, inject, user_auth}"},
				{Name: "secret", Type: "string", In: "body", Desc: "凭据/签名密钥/只读数据库 DSN（写入后不可读回）"},
			},
			Shape: func(_ *Principal, _ map[string]any, body []byte) any {
				m := dec(body)
				return pick(m, "asset", "tools_synced", "hint")
			},
		},
		"POST /api/me/connections/{id}/sync": {
			Tool: "ent_connect", Action: "sync",
			Summary: "重新从上游同步连接的工具清单",
			En:      "Resync tools", Effect: effWrite,
			Params: []agentParam{
				{Name: "id", Type: "integer", Required: true, In: "path", Desc: "连接的能力 id"},
			},
		},
	} {
		agentSpecs[k] = v
	}
}

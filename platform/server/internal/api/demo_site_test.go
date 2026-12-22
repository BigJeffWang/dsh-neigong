package api_test

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vibeinging/dsh-neigong/platform/server/internal/api"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/secret"
)

// 演示站：登录页给出账号；会把别人锁在外面的操作被拒；对外请求只能连自己；一键导入示例照常可用。
func TestDemoSite(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	if _, err := api.Bootstrap(ctx, st, "admin", "admin-password-123"); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	box, _ := secret.NewBox(key)
	videoDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(videoDir, "intro-zh.mp4"), []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	statsFile := filepath.Join(t.TempDir(), "stats.jsonl")
	ts := httptest.NewUnstartedServer(nil)
	srv := api.New(st, box, api.Options{
		DataDir:  t.TempDir(),
		Addr:     ts.Listener.Addr().String(),
		DemoSite: &api.DemoSite{Username: "admin", Password: "admin-password-123", Reset: "每 6 小时", ResetEvery: 6 * time.Hour, VideoDir: videoDir, StatsFile: statsFile},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts.Config.Handler = srv.Handler()
	ts.Start()
	defer ts.Close()

	anon := newClient(t, ts.URL)
	code, body := anon.do("GET", "/api/auth/methods", nil, nil)
	expect(t, "登录方式", code, 200, body)
	demo := decodeAs[struct {
		Demo *struct {
			Username, Password, Reset string
			NextReset                 time.Time `json:"next_reset"`
		}
	}](t, body).Demo
	if demo == nil || demo.Username != "admin" || demo.Password != "admin-password-123" || demo.Reset != "每 6 小时" {
		t.Fatalf("登录页应给出演示账号：%s", body)
	}
	if left := time.Until(demo.NextReset); left <= 0 || left > 6*time.Hour {
		t.Fatalf("应给出 6 小时内的下次重置时间：%s", body)
	}

	admin := newClient(t, ts.URL)
	code, body = admin.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin-password-123"}, nil)
	expect(t, "管理员登录", code, 200, body)

	code, body = admin.do("POST", "/api/auth/password", map[string]string{"old_password": "admin-password-123", "new_password": "something-else-456"}, nil)
	expect(t, "演示站改密码", code, 403, body)
	if !strings.Contains(string(body), "演示站") {
		t.Fatalf("应说明是演示站的限制：%s", body)
	}
	code, body = admin.do("POST", "/api/admin/providers", map[string]any{"name": "x", "base_url": "https://api.example.com/v1", "api_key": "sk-x"}, nil)
	expect(t, "演示站加模型接入", code, 403, body)
	code, body = anon.do("PUT", "/npm/some-pkg", map[string]any{}, nil)
	expect(t, "演示站 npm 发布", code, 403, body)

	// 示例连接从服务端访问自己，演示站里也要能建成
	code, body = admin.do("POST", "/api/admin/demo", nil, nil)
	expect(t, "导入示例", code, 200, body)
	accounts := decodeAs[struct {
		Accounts []struct{ Username, Password string }
	}](t, body).Accounts
	for _, it := range decodeAs[struct {
		Items []struct{ Kind, Slug, Result, Error string }
	}](t, body).Items {
		if it.Result != "created" {
			t.Fatalf("%s %s 没建成：%s %s", it.Kind, it.Slug, it.Result, it.Error)
		}
	}

	// 首页介绍视频：只给目录里有的语言；支持 Range；别的文件名一律 404
	_, body = anon.do("GET", "/api/auth/methods", nil, nil)
	if v := decodeAs[struct{ Demo struct{ Videos []string } }](t, body).Demo.Videos; len(v) != 1 || v[0] != "zh" {
		t.Fatalf("应只给出有文件的视频语言：%s", body)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/demo/intro/zh", nil)
	req.Header.Set("Range", "bytes=2-4")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(part) != "234" || resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("视频应支持 Range：%d %q %s", resp.StatusCode, part, resp.Header.Get("Content-Type"))
	}
	for _, path := range []string{"/demo/intro/en", "/demo/intro/..%2fintro-zh.mp4", "/demo/intro/zh.mp4"} {
		if code, _ := anon.do("GET", path, nil, nil); code != 404 {
			t.Fatalf("%s 应为 404，实际 %d", path, code)
		}
	}

	// 场景卡片展示示例账号，员工使用密码授权设备。
	code, body = anon.do("GET", "/api/auth/methods", nil, nil)
	personas := decodeAs[struct {
		Demo struct {
			Personas []struct{ Username, App, Try string }
		}
	}](t, body).Demo.Personas
	if len(personas) == 0 || personas[0].App == "" || personas[0].Try == "" {
		t.Fatalf("登录页应给出场景卡片：%s", body)
	}
	visitor := newClient(t, ts.URL)
	code, body = visitor.do("POST", "/api/auth/demo-login", map[string]string{"username": "admin"}, nil)
	expect(t, "示例入口拒绝管理员", code, 403, body)
	code, body = visitor.do("POST", "/api/auth/demo-login", map[string]string{"username": personas[0].Username}, nil)
	expect(t, "示例入口拒绝免密员工登录", code, 403, body)
	code, body = visitor.do("GET", "/api/auth/me", nil, nil)
	expect(t, "拒绝后没有会话", code, 401, body)
	for _, account := range accounts {
		if account.Username == personas[0].Username {
			code, body = visitor.do("POST", "/api/auth/authorize-login", map[string]string{"username": account.Username, "password": account.Password}, nil)
			expect(t, "用示例员工密码授权设备", code, 200, body)
		}
	}
	code, body = admin.do("GET", "/api/me/apps/"+personas[0].App+"/web", nil, nil)
	expect(t, "打开示例应用", code, 200, body)
	// 用自己的 Agent 终端接上来：设备码登录走完算一次接入
	code, body = anon.do("POST", "/api/device/code", map[string]any{"client_name": "MacBook"}, nil)
	expect(t, "申请设备码", code, 200, body)
	device := decodeAs[struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
	}](t, body)
	code, body = visitor.do("POST", "/api/device/"+device.UserCode, map[string]any{"approve": true}, nil)
	expect(t, "确认设备登录", code, 200, body)
	code, body = anon.do("POST", "/api/device/token", map[string]string{"device_code": device.DeviceCode}, nil)
	expect(t, "换设备令牌", code, 200, body)
	// 成功打开应用和接入终端各记一次，只保存动作、对象和时间。
	raw, _ := os.ReadFile(statsFile)
	var events []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		events = append(events, decodeAs[map[string]string](t, []byte(line)))
	}
	if len(events) != 2 || events[0]["event"] != "app_open" || events[0]["what"] != personas[0].App || events[1]["event"] != "ent_connect" || events[1]["what"] != personas[0].Username || len(events[0]) != 3 || len(events[1]) != 3 {
		t.Fatalf("演示使用统计：%s", raw)
	}

	// 试连别的地址：哪怕同在本机、只是端口不同，也被拦在拨号这一步
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("演示站不应访问到外部地址")
	}))
	defer other.Close()
	spec := map[string]any{"title": "X", "description": "x", "type": "mcp", "url": other.URL, "auth": map[string]any{"type": "bearer"}}
	code, body = admin.do("POST", "/api/admin/connections/test", map[string]any{"spec": spec, "secret": "s"}, nil)
	expect(t, "试连外部地址", code, 200, body)
	if !strings.Contains(string(body), "演示站不允许访问外部地址") {
		t.Fatalf("应说明演示站不许访问外部地址：%s", body)
	}
}

// 演示站增强：显式白名单伴随容器可拨号、非白名单仍拦、防访客打架的破坏性接口一律 403、systems 元数据透传登录页。
func TestDemoSiteAllowedHostsAndAntiClash(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	if _, err := api.Bootstrap(ctx, st, "admin", "admin-password-123"); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	box, _ := secret.NewBox(key)

	allowedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer allowedSrv.Close()
	allowedHost := strings.TrimPrefix(allowedSrv.URL, "http://")

	blockedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("非白名单伴随端口不应被拨通")
	}))
	defer blockedSrv.Close()

	ts := httptest.NewUnstartedServer(nil)
	srv := api.New(st, box, api.Options{
		DataDir: t.TempDir(),
		Addr:    ts.Listener.Addr().String(),
		DemoSite: &api.DemoSite{
			Username:     "admin",
			Password:     "admin-password-123",
			Reset:        "每 2 小时",
			ResetEvery:   2 * time.Hour,
			AllowedHosts: []string{allowedHost},
			SystemsJSON:  `[{"name":"星河 ERP V4.2","tag":"SM3 签名","url":"/legacy-erp/","desc":"6 个真实采购库存接口"}]`,
		},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts.Config.Handler = srv.Handler()
	ts.Start()
	defer ts.Close()

	anon := newClient(t, ts.URL)
	code, body := anon.do("GET", "/api/auth/methods", nil, nil)
	expect(t, "登录方式含老系统入口", code, 200, body)
	if !strings.Contains(string(body), "星河 ERP V4.2") || !strings.Contains(string(body), "/legacy-erp/") {
		t.Fatalf("应返回预置老系统入口：%s", body)
	}

	admin := newClient(t, ts.URL)
	code, body = admin.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin-password-123"}, nil)
	expect(t, "管理员登录", code, 200, body)

	// 防打架与只读保护：清空示例、改全局设置、删改资产、创建 API Key/令牌、改额度、改角色/部门/访问规则、覆写连接密钥一律 403
	for _, tc := range []struct {
		method, path string
	}{
		{"DELETE", "/api/admin/demo"},
		{"POST", "/api/hub"},
		{"DELETE", "/api/hub/1"},
		{"PATCH", "/api/hub/1"},
		{"PUT", "/api/admin/settings"},
		{"PUT", "/api/admin/write-confirm"},
		{"POST", "/api/me/keys"},
		{"POST", "/api/me/tokens"},
		{"POST", "/api/admin/keys"},
		{"POST", "/api/admin/tokens"},
		{"POST", "/api/admin/tokens/revoke"},
		{"POST", "/api/admin/clients"},
		{"POST", "/api/admin/users"},
		{"PATCH", "/api/admin/users/1/quota"},
		{"POST", "/api/admin/models"},
		{"POST", "/api/admin/roles"},
		{"POST", "/api/admin/org/departments"},
		{"POST", "/api/admin/access-rules"},
		{"PUT", "/api/admin/connections/1/shared-credentials/default"},
		{"POST", "/api/admin/signing/rotate"},
		{"POST", "/scim/v2/Users"},
	} {
		code, body = admin.do(tc.method, tc.path, map[string]any{}, nil)
		expect(t, "只读保护拦截 "+tc.method+" "+tc.path, code, 403, body)
	}

	// 只读管理页面接口照常开放
	for _, path := range []string{"/api/admin/users", "/api/admin/providers", "/api/hub", "/api/admin/audit"} {
		code, body = admin.do("GET", path, nil, nil)
		expect(t, "只读查询开放 GET "+path, code, 200, body)
	}

	// 白名单内的本地伴随服务可正常测试连通；非白名单仍拦截
	okSpec := map[string]any{"title": "ERP", "description": "erp", "type": "openapi", "url": allowedSrv.URL, "openapi": "openapi: 3.0.3\ninfo:\n  title: ERP\n  version: '1'\npaths:\n  /ping:\n    get:\n      operationId: ping\n      responses:\n        '200':\n          description: ok\n", "auth": map[string]any{"type": "none"}}
	code, body = admin.do("POST", "/api/admin/connections/test", map[string]any{"spec": okSpec}, nil)
	expect(t, "白名单测试连接", code, 200, body)
	if strings.Contains(string(body), "演示站不允许访问外部地址") {
		t.Fatalf("白名单内的老系统不应被拦：%s", body)
	}

	badSpec := map[string]any{"title": "X", "description": "x", "type": "mcp", "url": blockedSrv.URL, "auth": map[string]any{"type": "bearer"}}
	code, body = admin.do("POST", "/api/admin/connections/test", map[string]any{"spec": badSpec, "secret": "s"}, nil)
	expect(t, "非白名单拦截", code, 200, body)
	if !strings.Contains(string(body), "演示站不允许访问外部地址") {
		t.Fatalf("非白名单应被拦截：%s", body)
	}

	// DemoSite SQL 连接测试与 replay 同样受受控拨号器与仅 TCP 护栏拦截，不得探测宿主机端口或本地 Unix Socket
	pgSQLSpec := map[string]any{
		"title": "SQL 探测 PG",
		"type":  "sql",
		"sql":   map[string]any{"dialect": "postgres", "schema": "public"},
	}
	code, body = admin.do("POST", "/api/admin/connections/test", map[string]any{
		"spec":   pgSQLSpec,
		"secret": "postgres://ro:pass@127.0.0.1:5432/postgres?sslmode=disable",
	}, nil)
	expect(t, "演示站拦截 SQL PG test", code, 200, body)
	if !strings.Contains(string(body), `"ok":false`) || !strings.Contains(string(body), "演示站不允许访问外部地址") {
		t.Fatalf("演示站应拦截 SQL PG test：%s", body)
	}

	code, body = admin.do("POST", "/api/me/connections/replay", map[string]any{
		"spec":   pgSQLSpec,
		"secret": "postgres://ro:pass@127.0.0.1:5432/postgres?sslmode=disable",
	}, nil)
	expect(t, "演示站拦截 SQL PG replay", code, 200, body)
	if !strings.Contains(string(body), `"ok":false`) || !strings.Contains(string(body), "演示站不允许访问外部地址") {
		t.Fatalf("演示站应拦截 SQL PG replay：%s", body)
	}

	mysqlSQLSpec := map[string]any{
		"title": "SQL 探测 MySQL",
		"type":  "sql",
		"sql":   map[string]any{"dialect": "mysql"},
	}
	code, body = admin.do("POST", "/api/admin/connections/test", map[string]any{
		"spec":   mysqlSQLSpec,
		"secret": "ro:pass@tcp(127.0.0.1:3306)/mysql",
	}, nil)
	expect(t, "演示站拦截 SQL MySQL TCP test", code, 200, body)
	if !strings.Contains(string(body), `"ok":false`) || !strings.Contains(string(body), "演示站不允许访问外部地址") {
		t.Fatalf("演示站应拦截 SQL MySQL TCP test：%s", body)
	}

	code, body = admin.do("POST", "/api/me/connections/replay", map[string]any{
		"spec":   mysqlSQLSpec,
		"secret": "root@unix(/var/run/mysqld/mysqld.sock)/mysql",
	}, nil)
	expect(t, "拦截 SQL MySQL unix socket replay", code, 200, body)
	if !strings.Contains(string(body), `"ok":false`) || !strings.Contains(string(body), "仅支持 TCP") {
		t.Fatalf("应拒绝 MySQL unix socket：%s", body)
	}
}

package api_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/rbac"
	"github.com/vibeinging/dsh-neigong/platform/server/internal/sqlconn"
)

func TestSQLConnectionEndToEndAndRowIsolation(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DSH_NEIGONG_TEST_DSN"))
	if dsn == "" {
		t.Skip("DSH_NEIGONG_TEST_DSN not set")
	}

	c, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pgx connect: %v", err)
	}
	_, err = c.Exec(context.Background(), `
		DROP TABLE IF EXISTS legacy_po_view;
		DROP TABLE IF EXISTS legacy_secret_payroll;
		CREATE TABLE legacy_po_view (
			id SERIAL PRIMARY KEY,
			po_no TEXT NOT NULL,
			department TEXT NOT NULL,
			amount_yuan INT NOT NULL
		);
		CREATE TABLE legacy_secret_payroll (
			id SERIAL PRIMARY KEY,
			employee TEXT NOT NULL,
			salary INT NOT NULL
		);
		INSERT INTO legacy_po_view (po_no, department, amount_yuan) VALUES
			('PO-101', '采购部', 5600),
			('PO-102', '研发部', 99000);
		INSERT INTO legacy_secret_payroll (employee, salary) VALUES ('ceo', 999999);
	`)
	_ = c.Close(context.Background())
	if err != nil {
		t.Fatalf("seed legacy_po_view: %v", err)
	}
	t.Cleanup(func() {
		if cc, err := pgx.Connect(context.Background(), dsn); err == nil {
			_, _ = cc.Exec(context.Background(), `DROP TABLE IF EXISTS legacy_po_view; DROP TABLE IF EXISTS legacy_secret_payroll`)
			_ = cc.Close(context.Background())
		}
	})

	f := newPrincipalFixture(t)
	emp := f.user(t, "buyer-sql", nil)
	_, err = f.st.DB().ExecContext(context.Background(), `UPDATE users SET department = '采购部' WHERE id = $1`, emp.ID)
	if err != nil {
		t.Fatalf("set user department: %v", err)
	}
	f.token(t, emp.ID, "ent_at_sql_emp", []string{rbac.ScopeAgent, rbac.ScopeConnections, rbac.ScopeHub}, nil, nil)

	admin := newClient(t, f.ts.URL)
	code, body := admin.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin-password-123"}, nil)
	expect(t, "管理员登录", code, 200, body)

	sqlSpec := map[string]any{
		"title": "老 ERP 只读库",
		"type":  "sql",
		"sql": map[string]any{
			"dialect":          "postgres",
			"schema":           "public",
			"allowed_tables":   []string{"legacy_po_view"},
			"max_rows":         50,
			"row_scope_column": "department",
			"row_scope_var":    "{{user.department}}",
		},
	}

	code, body = admin.do("POST", "/api/admin/connections/test", map[string]any{
		"spec":   sqlSpec,
		"secret": dsn,
	}, nil)
	expect(t, "试连受控只读 SQL", code, 200, body)
	testRes := decode[struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Tools []struct {
			Name     string `json:"name"`
			ReadOnly bool   `json:"read_only"`
		} `json:"tools"`
	}](t, body)
	if !testRes.OK || len(testRes.Tools) != 2 || !testRes.Tools[0].ReadOnly || !testRes.Tools[1].ReadOnly {
		t.Fatalf("unexpected SQL test connection result: %+v", testRes)
	}

	code, body = admin.do("POST", "/api/hub", map[string]any{
		"kind": "connection", "slug": "legacy-sql", "scope": map[string]any{"all": true}, "delivery": "auto",
		"spec": sqlSpec, "secret": dsn,
	}, nil)
	expect(t, "创建 SQL 连接", code, 201, body)
	if strings.Contains(string(body), "postgres://") {
		t.Fatalf("DSN leaked in API response: %s", body)
	}
	connID := decode[struct {
		Asset struct {
			ID int64 `json:"id"`
		} `json:"asset"`
	}](t, body).Asset.ID
	code, body = admin.do("POST", fmt.Sprintf("/api/admin/connections/%d/sync", connID), map[string]any{}, nil)
	expect(t, "同步 SQL 工具", code, 200, body)

	empCli := newClient(t, f.ts.URL)
	callMCP := func(toolName string, args map[string]any) (int, []byte) {
		return empCli.do("POST", "/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "legacy-sql__" + toolName, "arguments": args},
		}, bearer("ent_at_sql_emp"))
	}

	code, body = callMCP("sql_query", map[string]any{"query": "SELECT id, po_no, department, amount_yuan FROM legacy_po_view"})
	expect(t, "采购员执行只读查询", code, 200, body)
	rawStr := string(body)
	if !strings.Contains(rawStr, "PO-101") || strings.Contains(rawStr, "PO-102") || strings.Contains(rawStr, "研发部") {
		t.Fatalf("expected row-level isolation for 采购部 only, got: %s", rawStr)
	}

	// Constant-column alias must not bypass row-level isolation.
	code, body = callMCP("sql_query", map[string]any{"query": "SELECT '采购部' AS department, po_no, amount_yuan FROM legacy_po_view"})
	expect(t, "常量列不得绕过行级隔离", code, 200, body)
	if strings.Contains(string(body), "PO-102") || strings.Contains(string(body), "99000") {
		t.Fatalf("constant column bypassed row isolation: %s", body)
	}

	code, body = callMCP("sql_query", map[string]any{"query": "SELECT * FROM legacy_po_view; DROP TABLE legacy_po_view"})
	expect(t, "拦截危险 SQL", code, 200, body)
	var rpc struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	_ = json.Unmarshal(body, &rpc)
	if !rpc.Result.IsError {
		t.Fatalf("expected stacked SQL injection to fail, got: %s", body)
	}

	code, body = callMCP("sql_query", map[string]any{"query": "SELECT employee, salary FROM legacy_secret_payroll"})
	expect(t, "拦截非白名单表查询", code, 200, body)
	rpc.Result.IsError = false
	_ = json.Unmarshal(body, &rpc)
	if !rpc.Result.IsError || strings.Contains(string(body), "999999") {
		t.Fatalf("expected disallowed table query to fail, got: %s", body)
	}

	// ent_connect replay with row_scope_column + sample query must render caller's row_scope_var and isolate rows.
	_, err = f.st.DB().ExecContext(context.Background(), `UPDATE users SET department = '采购部' WHERE username = 'admin'`)
	if err != nil {
		t.Fatalf("set admin department: %v", err)
	}
	code, body = admin.do("POST", "/api/me/connections/replay", map[string]any{
		"spec":   sqlSpec,
		"secret": dsn,
		"sample": map[string]any{
			"body": "SELECT po_no, department, amount_yuan FROM legacy_po_view ORDER BY id",
		},
	}, nil)
	expect(t, "replay 带行级隔离的 SQL 样例查询", code, 200, body)
	replayStr := string(body)
	if !strings.Contains(replayStr, `"ok":true`) || !strings.Contains(replayStr, "PO-101") || strings.Contains(replayStr, "PO-102") {
		t.Fatalf("expected scoped SQL replay to succeed with 采购部 row only, got: %s", replayStr)
	}
}

func TestSQLConnectionMySQLSpecValidation(t *testing.T) {
	f := newPrincipalFixture(t)
	admin := newClient(t, f.ts.URL)
	code, body := admin.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin-password-123"}, nil)
	expect(t, "管理员登录", code, 200, body)

	code, body = admin.do("POST", "/api/hub", map[string]any{
		"kind": "connection", "slug": "bad-dialect-sql", "scope": map[string]any{"all": true}, "delivery": "auto",
		"spec": map[string]any{
			"title": "非法方言库",
			"type":  "sql",
			"sql":   map[string]any{"dialect": "oracle"},
		},
	}, nil)
	expect(t, "拒绝未知 SQL 方言", code, 400, body)

	code, body = admin.do("POST", "/api/hub", map[string]any{
		"kind": "connection", "slug": "mysql-spec-only", "scope": map[string]any{"all": true}, "delivery": "auto",
		"spec": map[string]any{
			"title": "MySQL 只读库配置校验",
			"type":  "sql",
			"sql":   map[string]any{"dialect": "mysql", "schema": "erp-prod", "allowed_tables": []string{"orders"}},
		},
		"secret": "mysql://readonly:pass@127.0.0.1:3306/erp-prod",
	}, nil)
	expect(t, "接受 MySQL 方言及含连字符库名配置", code, 201, body)
}

func TestSQLConnectionMySQLLiveE2E(t *testing.T) {
	mysqlDSN := strings.TrimSpace(os.Getenv("DSH_NEIGONG_TEST_MYSQL_DSN"))
	if mysqlDSN == "" {
		t.Skip("DSH_NEIGONG_TEST_MYSQL_DSN not set")
	}

	mc, err := sqlconn.ParseMySQLDSN(mysqlDSN, 10)
	if err != nil {
		t.Fatalf("parse DSH_NEIGONG_TEST_MYSQL_DSN: %v", err)
	}
	connector, err := mysql.NewConnector(mc)
	if err != nil {
		t.Fatalf("mysql connector: %v", err)
	}
	seedDB := sql.OpenDB(connector)
	defer seedDB.Close()

	for _, stmt := range []string{
		`DROP TABLE IF EXISTS legacy_mysql_po`,
		`DROP TABLE IF EXISTS legacy_mysql_secret`,
		`CREATE TABLE legacy_mysql_po (id INT AUTO_INCREMENT PRIMARY KEY, po_no VARCHAR(32) NOT NULL, department VARCHAR(64) NOT NULL, amount_yuan INT NOT NULL)`,
		`CREATE TABLE legacy_mysql_secret (id INT AUTO_INCREMENT PRIMARY KEY, secret VARCHAR(64) NOT NULL)`,
		`INSERT INTO legacy_mysql_po (po_no, department, amount_yuan) VALUES ('MPO-101', '采购部', 5600), ('MPO-102', '研发部', 99000)`,
		`INSERT INTO legacy_mysql_secret (secret) VALUES ('mysql-secret-val')`,
	} {
		if _, err := seedDB.Exec(stmt); err != nil {
			t.Fatalf("seed mysql (%s): %v", stmt, err)
		}
	}
	t.Cleanup(func() {
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS legacy_mysql_po`)
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS legacy_mysql_secret`)
	})

	f := newPrincipalFixture(t)
	admin := newClient(t, f.ts.URL)
	code, body := admin.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin-password-123"}, nil)
	expect(t, "管理员登录", code, 200, body)

	emp := f.user(t, "buyer-mysql", nil)
	_, err = f.st.DB().ExecContext(context.Background(), `UPDATE users SET department = '采购部' WHERE id = $1`, emp.ID)
	if err != nil {
		t.Fatalf("set user department: %v", err)
	}
	f.token(t, emp.ID, "ent_at_mysql_emp", []string{rbac.ScopeAgent, rbac.ScopeConnections, rbac.ScopeHub}, nil, nil)

	sqlSpec := map[string]any{
		"title": "老 ERP MySQL 只读库",
		"type":  "sql",
		"sql": map[string]any{
			"dialect":          "mysql",
			"allowed_tables":   []string{"legacy_mysql_po"},
			"max_rows":         50,
			"row_scope_column": "department",
			"row_scope_var":    "{{user.department}}",
		},
	}

	code, body = admin.do("POST", "/api/admin/connections/test", map[string]any{
		"spec":   sqlSpec,
		"secret": mysqlDSN,
	}, nil)
	expect(t, "试连 MySQL 只读 SQL", code, 200, body)
	if !strings.Contains(string(body), `"ok":true`) || !strings.Contains(string(body), "MySQL") {
		t.Fatalf("unexpected MySQL test response: %s", body)
	}

	code, body = admin.do("POST", "/api/hub", map[string]any{
		"kind": "connection", "slug": "legacy-mysql", "scope": map[string]any{"all": true}, "delivery": "auto",
		"spec": sqlSpec, "secret": mysqlDSN,
	}, nil)
	expect(t, "创建 MySQL 连接", code, 201, body)
	if strings.Contains(string(body), "mysql://") {
		t.Fatalf("MySQL DSN leaked in response: %s", body)
	}
	connID := decode[struct {
		Asset struct {
			ID int64 `json:"id"`
		} `json:"asset"`
	}](t, body).Asset.ID
	code, body = admin.do("POST", fmt.Sprintf("/api/admin/connections/%d/sync", connID), map[string]any{}, nil)
	expect(t, "同步 MySQL SQL 工具", code, 200, body)

	empCli := newClient(t, f.ts.URL)
	callMCP := func(toolName string, args map[string]any) (int, []byte) {
		return empCli.do("POST", "/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "legacy-mysql__" + toolName, "arguments": args},
		}, bearer("ent_at_mysql_emp"))
	}

	code, body = callMCP("sql_query", map[string]any{"query": "SELECT id, po_no, department, amount_yuan FROM legacy_mysql_po"})
	expect(t, "采购员执行 MySQL 只读查询", code, 200, body)
	rawStr := string(body)
	if !strings.Contains(rawStr, "MPO-101") || strings.Contains(rawStr, "MPO-102") || strings.Contains(rawStr, "研发部") {
		t.Fatalf("expected MySQL row-level isolation for 采购部 only, got: %s", rawStr)
	}

	code, body = callMCP("sql_query", map[string]any{"query": "SELECT '采购部' AS department, po_no, amount_yuan FROM legacy_mysql_po"})
	expect(t, "MySQL 常量列不得绕过行级隔离", code, 200, body)
	if strings.Contains(string(body), "MPO-102") || strings.Contains(string(body), "99000") {
		t.Fatalf("MySQL constant column bypassed row isolation: %s", body)
	}

	code, body = callMCP("sql_query", map[string]any{"query": "SELECT secret FROM legacy_mysql_secret"})
	expect(t, "拦截 MySQL 非白名单表", code, 200, body)
	var rpc struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	_ = json.Unmarshal(body, &rpc)
	if !rpc.Result.IsError || strings.Contains(string(body), "mysql-secret-val") {
		t.Fatalf("expected MySQL disallowed table to fail, got: %s", body)
	}
}

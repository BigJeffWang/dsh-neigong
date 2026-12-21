package sqlconn

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestValidateReadOnlySQL(t *testing.T) {
	valid := []string{
		"SELECT id, title FROM orders WHERE status = 'DELETE'",
		"WITH recent AS (SELECT id, dept FROM claims) SELECT * FROM recent;",
		"  -- leading comment\nSELECT count(*) AS cnt FROM items /* ok */ ",
		"SELECT REPLACE(phone, '-', '') FROM orders",
		"SELECT SUBSTRING(name FROM 1 FOR 3) FROM orders",
		"SELECT * FROM orders WHERE status IS DISTINCT FROM 'closed'",
		"SELECT * FROM orders WHERE status IS NOT DISTINCT FROM 'open'",
		"SELECT * FROM ONLY orders",
		"SELECT * FROM orders TABLESAMPLE BERNOULLI(10)",
		`SELECT u & "mask" FROM orders`,
	}
	for _, q := range valid {
		cleaned, err := ValidateReadOnlySQL(q)
		if err != nil {
			t.Fatalf("expected valid SQL %q, got err=%v", q, err)
		}
		if strings.HasSuffix(cleaned, ";") {
			t.Fatalf("expected trailing semicolon stripped, got %q", cleaned)
		}
	}

	invalid := []string{
		"",
		"   ",
		"DELETE FROM users",
		"UPDATE orders SET total = 0",
		"INSERT INTO logs VALUES (1)",
		"REPLACE INTO orders VALUES (1)",
		"SELECT * FROM users; DROP TABLE users",
		"SELECT * FROM users; SELECT 1",
		"WITH d AS (DELETE FROM orders RETURNING *) SELECT * FROM d",
		"SELECT pg_sleep(10)",
		`SELECT "pg_sleep"(10)`,
		"SELECT pg_sleep_for('10 seconds')",
		"SELECT pg_sleep_until(now())",
		"SELECT pg_read_file('/etc/passwd')",
		"SELECT query_to_xml('SELECT * FROM secret_users', true, true, '')",
		"SELECT table_to_xml('secret_users', true, true, '')",
		"SELECT set_config('statement_timeout', '0', true)",
		"SELECT * INTO temp_tbl FROM users",
		"SELECT * FROM users FOR UPDATE",
		"SELECT * FROM users FOR SHARE",
		"DO $$ BEGIN PERFORM 1; END $$",
		"/* unclosed comment SELECT 1",
		"SELECT 'unclosed string",
		"SELECT /*!50000 SLEEP(5) */ 1",
		"SELECT /*M!50000 SLEEP(5) */ 1",
		"SELECT SLEEP(5)",
		"SELECT BENCHMARK(1000000, SHA1('x'))",
		"SELECT LOAD_FILE('/etc/passwd')",
		"SELECT * FROM orders INTO OUTFILE '/tmp/x'",
		"SELECT * FROM orders INTO DUMPFILE '/tmp/x'",
		`SELECT E'\' ' || (SELECT secret FROM secret_users LIMIT 1) /* ' */ FROM orders`,
		`SELECT e'\' ' FROM orders`,
		`SELECT U&"pg_\0073leep"(5)`,
		`SELECT U&'abc' FROM orders`,
		"WITH x AS (TABLE secret_users) SELECT * FROM x",
		"SELECT * FROM orders UNION ALL TABLE secret_users",
		"SELECT * FROM (TABLE secret_users) t",
	}
	for _, q := range invalid {
		if _, err := ValidateReadOnlySQL(q); err == nil {
			t.Fatalf("expected invalid SQL %q to be rejected", q)
		}
	}
}

func TestValidateReadOnlySQLMySQL(t *testing.T) {
	valid := []string{
		"# leading mysql comment\nSELECT `id`, `name` FROM `orders` WHERE `note` = 'it''s ok'",
		"SELECT `o`.`id` FROM `erp`.`orders` `o` WHERE `o`.`status` = 'open';",
		"SELECT REPLACE(phone, '-', '') FROM `orders`",
		"SELECT 5--3",
		"SELECT o.id FROM `orders` o USE INDEX FOR JOIN (idx_a)",
		"SELECT o.id FROM `orders` o USE INDEX FOR ORDER BY (idx_a)",
	}
	for _, q := range valid {
		cleaned, err := ValidateReadOnlySQLForDialect(q, DialectMySQL)
		if err != nil {
			t.Fatalf("expected valid MySQL SQL %q, got err=%v", q, err)
		}
		if q == "SELECT 5--3" && !strings.Contains(cleaned, "5--3") {
			t.Fatalf("MySQL -- without whitespace must not be stripped as comment, got %q", cleaned)
		}
	}

	invalid := []string{
		"SELECT @@datadir",
		"SELECT @a := 1",
		"SELECT * FROM orders WHERE id = ?",
		"SELECT `sleep`(5)",
		`SELECT "\" " , (SELECT secret FROM secret_users LIMIT 1), SLEEP(5), @@version /* " */ FROM orders`,
		`SELECT 'a\' ; DROP TABLE orders -- '`,
		`SELECT 'a\\' ; DROP TABLE orders -- '`,
		"SELECT 'a\\\x00'",
		"SELECT /*!50000 1 */ FROM orders",
		"SELECT /*M!50000 1 */ FROM orders",
		"REPLACE INTO orders VALUES (1)",
		"HANDLER orders OPEN",
	}
	for _, q := range invalid {
		if _, err := ValidateReadOnlySQLForDialect(q, DialectMySQL); err == nil {
			t.Fatalf("expected invalid MySQL SQL %q to be rejected", q)
		}
	}
}

func TestValidateAllowedTables(t *testing.T) {
	pgCfg := Config{
		Dialect:       DialectPostgres,
		Schema:        "public",
		AllowedTables: []string{"orders", "items"},
	}
	mysqlCfg := Config{
		Dialect:       DialectMySQL,
		Schema:        "erp-prod",
		AllowedTables: []string{"orders", "items", "porders"},
	}

	validPG := []string{
		"SELECT id FROM orders",
		"SELECT id FROM ORDERS",
		"SELECT id FROM public.orders",
		"SELECT id FROM PUBLIC.ORDERS",
		`SELECT id FROM "orders"`,
		`SELECT id FROM "public"."orders"`,
		"SELECT * FROM ONLY orders",
		"SELECT * FROM ONLY (orders) t",
		"SELECT * FROM orders TABLESAMPLE BERNOULLI(10)",
		"SELECT o.id FROM orders o TABLESAMPLE BERNOULLI(10)",
		"SELECT o.id, i.sku FROM orders o JOIN items i ON o.id = i.order_id",
		"SELECT o.id, i.sku FROM orders o JOIN items i ON LEFT(o.code, 4) = RIGHT(i.sku, 4)",
		"SELECT o.id FROM orders o JOIN items i ON o.left = i.right AND o.order = i.order AND o.group = i.group",
		"SELECT o.id, i.sku FROM orders AS o LEFT OUTER JOIN items AS i ON o.id = i.order_id",
		"SELECT * FROM (VALUES (1), (2)) v(x)",
		"SELECT * FROM ((SELECT id FROM orders) UNION ALL (SELECT id FROM items)) t",
		"WITH recent AS (SELECT id, created_at FROM orders) SELECT EXTRACT(YEAR FROM created_at), TRIM(BOTH ' ' FROM id::text) FROM recent",
		"WITH RECURSIVE cnt(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM cnt WHERE n < 5) SELECT * FROM cnt",
		"SELECT SUBSTRING(name FROM 1 FOR 3) FROM orders",
		"SELECT * FROM orders WHERE status IS DISTINCT FROM 'closed'",
		"SELECT * FROM (SELECT id FROM orders) a (x), items",
		"WITH a AS (SELECT id FROM orders), b AS (SELECT id FROM a JOIN items ON a.id = items.order_id) SELECT * FROM b",
	}
	for _, q := range validPG {
		if _, err := ValidateQuery(q, pgCfg); err != nil {
			t.Fatalf("expected allowed PG query %q, got err=%v", q, err)
		}
	}

	validMySQL := []string{
		"SELECT `id` FROM `orders`",
		"SELECT `id` FROM `erp-prod`.`orders`",
		"SELECT o.id FROM `orders` o USE INDEX (idx_dept) JOIN `items` i ON o.id = i.order_id",
		"SELECT o.id FROM `porders` PARTITION (p0) o",
		"SELECT o.id FROM `porders` PARTITION (p0) AS o USE INDEX FOR JOIN (idx_dept)",
		"WITH x AS (SELECT id FROM orders) SELECT * FROM x",
		"WITH X AS (SELECT id FROM orders) SELECT * FROM X",
		"SELECT o.id FROM orders o JOIN items i ON SUBSTR(o.name FROM 1) = i.name",
		"SELECT * FROM (VALUES ROW(1), ROW(2)) v(x)",
		"SELECT * FROM ((SELECT id FROM orders) UNION (SELECT id FROM items)) u",
	}
	for _, q := range validMySQL {
		if _, err := ValidateQuery(q, mysqlCfg); err != nil {
			t.Fatalf("expected allowed MySQL query %q, got err=%v", q, err)
		}
	}

	invalidPG := []string{
		"SELECT * FROM secret_users",
		`SELECT * FROM "Orders"`,
		`SELECT * FROM "Public"."orders"`,
		"SELECT * FROM orders, secret_users",
		"SELECT * FROM orders o, secret_users s",
		"SELECT * FROM orders 订单, secret_users",
		"SELECT * FROM (SELECT id FROM orders) a, secret_users b",
		"SELECT * FROM (secret_users JOIN orders ON 1=1)",
		"SELECT * FROM ONLY (secret_users) t",
		"SELECT * FROM ONLY (public.secret_users) t",
		"SELECT * FROM orders JOIN items ON orders.id = items.order_id, secret_users",
		"SELECT * FROM orders CROSS JOIN items, secret_users",
		"SELECT o.id, s.secret FROM orders o TABLESAMPLE BERNOULLI(100), secret_users s",
		"SELECT * FROM orders TABLESAMPLE BERNOULLI((SELECT count(*) FROM secret_users))",
		"SELECT * FROM orders JOIN secret_users ON orders.id = secret_users.id",
		"SELECT * FROM orders LEFT OUTER JOIN secret_users ON 1=1",
		"SELECT * FROM orders WHERE id IN (SELECT id FROM secret_users)",
		"SELECT (SELECT count(*) FROM secret_users) FROM orders",
		"SELECT (WITH secret_users AS (SELECT 1) SELECT 1), * FROM secret_users",
		"SELECT EXTRACT(YEAR FROM (SELECT ts FROM secret_users)) FROM orders",
		"SELECT * FROM orders WHERE a IS DISTINCT FROM (SELECT b FROM secret_users)",
		"SELECT * FROM orders UNION ALL SELECT * FROM secret_users",
		"SELECT * FROM other_schema.orders",
		"SELECT * FROM pg_catalog.pg_shadow",
		"SELECT * FROM information_schema.tables",
		"SELECT * FROM cat.public.orders",
		"WITH c AS (SELECT * FROM secret_users) SELECT * FROM c",
		"WITH secret_users AS (SELECT * FROM secret_users) SELECT * FROM secret_users",
		"WITH RECURSIVE r AS (SELECT * FROM secret_users UNION ALL SELECT * FROM r) SELECT * FROM r",
		"SELECT * FROM generate_series(1, 10)",
		"WITH recent AS (SELECT id FROM orders) SELECT * FROM public.recent",
		"SELECT * FROM orders, LATERAL (SELECT * FROM secret_users) s",
		"SELECT * FROM orders\u00a0x",
		"SELECT * FROM orders\u3000y",
		"SELECT * FROM (VALUES ((SELECT secret FROM secret_users))) v(x)",
		"SELECT * FROM ((secret_users JOIN orders ON 1=1))",
	}
	for _, q := range invalidPG {
		if _, err := ValidateQuery(q, pgCfg); err == nil {
			t.Fatalf("expected disallowed PG query %q to be rejected", q)
		}
	}

	// Cross-schema references must be rejected even when AllowedTables is empty.
	if _, err := ValidateQuery("SELECT * FROM pg_catalog.pg_shadow", Config{Dialect: DialectPostgres, Schema: "public"}); err == nil {
		t.Fatalf("expected cross-schema reference to be rejected even with empty AllowedTables")
	}

	invalidMySQL := []string{
		"SELECT * FROM `secret_users`",
		"SELECT * FROM `Orders`",
		"SELECT * FROM Orders",
		"SELECT * FROM (secret_users, orders)",
		"SELECT o.id, s.secret FROM porders PARTITION (p0) o, secret_users s",
		"SELECT o.id, s.secret FROM porders PARTITION (p0) AS o USE INDEX (idx), secret_users s",
		"SELECT * FROM `other_db`.`orders`",
		"SELECT * FROM `orders` STRAIGHT_JOIN `secret_users` ON 1=1",
		"SELECT * FROM `information_schema`.`tables`",
		"WITH SECRET_USERS AS (SELECT 1 AS a) SELECT * FROM secret_users",
		"WITH Secret_Users AS (SELECT 1 AS a) SELECT * FROM `secret_users`",
		"SELECT * FROM orders\u00a0x",
	}
	for _, q := range invalidMySQL {
		if _, err := ValidateQuery(q, mysqlCfg); err == nil {
			t.Fatalf("expected disallowed MySQL query %q to be rejected", q)
		}
	}
}

func TestRewriteQueryWithRowScope(t *testing.T) {
	pgCfg := Config{
		Dialect:        DialectPostgres,
		Schema:         "public",
		AllowedTables:  []string{"orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}
	cleaned, spans, err := validateAndExtractTables("SELECT '采购部' AS department, (SELECT count(*) FROM orders WHERE department='财务部') AS n FROM orders LIMIT 1", pgCfg)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	rewritten, n := rewriteQueryWithRowScope(cleaned, spans, DialectPostgres, "department")
	if n != 2 || strings.Count(rewritten, `WHERE "department"::text = $1`) != 2 {
		t.Fatalf("expected 2 rewritten base-table scopes, got n=%d sql=%s", n, rewritten)
	}
}

func TestNormalizeMySQLDSN(t *testing.T) {
	injected := "mysql://ro:p%40ss@127.0.0.1:3306/erp?a%3D1%26multiStatements%3Dtrue%26allowAllFiles%3Dtrue%26b=1&timeout=100h&readTimeout=100h&writeTimeout=100h&interpolateParams=true&rejectReadOnly=true&sslmode=disable&sql_mode=NO_BACKSLASH_ESCAPES"
	cfg, err := normalizeMySQLDSN(injected, 12)
	if err != nil {
		t.Fatalf("normalize URI DSN: %v", err)
	}
	if cfg.User != "ro" || cfg.Passwd != "p@ss" || cfg.Addr != "127.0.0.1:3306" || cfg.DBName != "erp" {
		t.Fatalf("unexpected parsed URI config: %+v", cfg)
	}
	if cfg.Params != nil || cfg.MultiStatements || cfg.AllowAllFiles || cfg.InterpolateParams || cfg.RejectReadOnly || !cfg.ParseTime || cfg.TLSConfig != "false" {
		t.Fatalf("unsafe flags not hardened: %+v", cfg)
	}
	if cfg.Timeout != 12*time.Second || cfg.ReadTimeout != 12*time.Second || cfg.WriteTimeout != 12*time.Second {
		t.Fatalf("timeouts overridden: %v %v %v", cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout)
	}

	roundtrip, err := mysql.ParseDSN(cfg.FormatDSN())
	if err != nil {
		t.Fatalf("roundtrip ParseDSN: %v", err)
	}
	if roundtrip.MultiStatements || roundtrip.AllowAllFiles || roundtrip.InterpolateParams || roundtrip.Timeout != 12*time.Second {
		t.Fatalf("FormatDSN roundtrip leaked unsafe params: %+v", roundtrip)
	}

	ipv6, err := normalizeMySQLDSN("mysql://ro:pass@[::1]/erp-prod/", 10)
	if err != nil {
		t.Fatalf("normalize IPv6 URI: %v", err)
	}
	if ipv6.Addr != "[::1]:3306" || ipv6.DBName != "erp-prod" {
		t.Fatalf("unexpected IPv6/path parse: addr=%q db=%q", ipv6.Addr, ipv6.DBName)
	}

	if _, err := normalizeMySQLDSN("mysql://ro:pass@127.0.0.1:3306/erp?sslmode=strict", 10); err == nil {
		t.Fatalf("expected unknown sslmode to be rejected")
	}

	native, err := normalizeMySQLDSN("ro:secret@tcp(127.0.0.1:3306)/erp?multiStatements=true&allowAllFiles=true&interpolateParams=true&sql_mode=NO_BACKSLASH_ESCAPES", 10)
	if err != nil {
		t.Fatalf("normalize native DSN: %v", err)
	}
	if native.Params != nil || native.MultiStatements || native.AllowAllFiles || native.InterpolateParams || !native.ParseTime {
		t.Fatalf("native DSN flags not hardened: %+v", native)
	}
}

func TestLivePostgresIntrospectAndRowScope(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DSH_NEIGONG_TEST_DSN"))
	if dsn == "" {
		t.Skip("DSH_NEIGONG_TEST_DSN not set")
	}
	ctx := context.Background()

	conn, err := openReadOnlyConn(ctx, dsn, 10)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	_, err = conn.Exec(ctx, `
		CREATE TEMP TABLE _tmp_check_skip (id int);
		DROP TABLE IF EXISTS sqlconn_e2e_orders;
		DROP TABLE IF EXISTS sqlconn_e2e_secrets;
		DROP TABLE IF EXISTS "Sqlconn_e2e_orders";
		CREATE TABLE sqlconn_e2e_orders (id SERIAL PRIMARY KEY, department TEXT NOT NULL, amount INT NOT NULL);
		CREATE TABLE sqlconn_e2e_secrets (id SERIAL PRIMARY KEY, secret TEXT NOT NULL);
		CREATE TABLE "Sqlconn_e2e_orders" (id SERIAL PRIMARY KEY, secret TEXT NOT NULL);
		INSERT INTO sqlconn_e2e_orders (department, amount) VALUES ('采购部', 1200), ('采购部', 3400), ('财务部', 9900), ('IT', 7), ('it', 8);
		INSERT INTO sqlconn_e2e_secrets (secret) VALUES ('top-secret');
		INSERT INTO "Sqlconn_e2e_orders" (secret) VALUES ('CASE-SECRET');
	`)
	_ = conn.Close(ctx)
	if err != nil {
		t.Fatalf("seed tables: %v", err)
	}
	t.Cleanup(func() {
		if c, err := openReadOnlyConn(context.Background(), dsn, 10); err == nil {
			_, _ = c.Exec(context.Background(), `DROP TABLE IF EXISTS sqlconn_e2e_orders; DROP TABLE IF EXISTS sqlconn_e2e_secrets; DROP TABLE IF EXISTS "Sqlconn_e2e_orders"`)
			_ = c.Close(context.Background())
		}
	})

	schema, err := IntrospectSchema(ctx, dsn, Config{
		Dialect:       DialectPostgres,
		Schema:        "public",
		AllowedTables: []string{"sqlconn_e2e_orders"},
	})
	if err != nil {
		t.Fatalf("IntrospectSchema: %v", err)
	}
	if len(schema.Tables) != 1 || schema.Tables[0].Name != "sqlconn_e2e_orders" || len(schema.Tables[0].Columns) != 3 {
		t.Fatalf("unexpected schema: %+v", schema)
	}

	res, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectPostgres,
		AllowedTables:  []string{"sqlconn_e2e_orders"},
		MaxRows:        1,
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT id, department, amount FROM sqlconn_e2e_orders ORDER BY id")
	if err != nil {
		t.Fatalf("ExecuteReadOnlyQuery: %v", err)
	}
	if !res.Truncated || res.RowCount != 1 || res.Rows[0]["department"] != "采购部" {
		t.Fatalf("unexpected scoped/truncated query result: %+v", res)
	}

	// Constant-column alias and scalar aggregate bypasses must never leak 财务部 (9900).
	constRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectPostgres,
		AllowedTables:  []string{"sqlconn_e2e_orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT '采购部' AS department, id, amount FROM sqlconn_e2e_orders ORDER BY id")
	if err != nil {
		t.Fatalf("constant column scoped query failed: %v", err)
	}
	if constRes.RowCount != 2 {
		t.Fatalf("expected only 2 采购部 rows, got %d: %+v", constRes.RowCount, constRes.Rows)
	}
	aggRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectPostgres,
		AllowedTables:  []string{"sqlconn_e2e_orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT '采购部' AS department, (SELECT count(*) FROM sqlconn_e2e_orders WHERE department = '财务部') AS n FROM sqlconn_e2e_orders LIMIT 1")
	if err != nil {
		t.Fatalf("aggregate scoped query failed: %v", err)
	}
	if aggRes.RowCount != 1 || aggRes.Rows[0]["n"] != int64(0) {
		t.Fatalf("expected scalar subquery count=0 for 财务部, got %+v", aggRes.Rows)
	}

	for _, bad := range []string{
		"SELECT * FROM sqlconn_e2e_secrets",
		`SELECT * FROM "Sqlconn_e2e_orders"`,
		"SELECT * FROM (TABLE sqlconn_e2e_secrets) t",
		"SELECT * FROM ONLY (sqlconn_e2e_secrets) t",
		"SELECT o.id, s.secret FROM sqlconn_e2e_orders o TABLESAMPLE BERNOULLI(100), sqlconn_e2e_secrets s",
		`SELECT E'\' ' || (SELECT secret FROM sqlconn_e2e_secrets LIMIT 1) /* ' */ FROM sqlconn_e2e_orders`,
	} {
		if _, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
			Dialect:       DialectPostgres,
			AllowedTables: []string{"sqlconn_e2e_orders"},
		}, bad); err == nil {
			t.Fatalf("expected PG query %q to be blocked", bad)
		}
	}
}

func TestLiveMySQLIntrospectAndRowScope(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DSH_NEIGONG_TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("DSH_NEIGONG_TEST_MYSQL_DSN not set")
	}
	ctx := context.Background()

	mcfg, err := normalizeMySQLDSN(dsn, 10)
	if err != nil {
		t.Fatalf("parse mysql test dsn: %v", err)
	}
	connector, err := mysql.NewConnector(mcfg)
	if err != nil {
		t.Fatalf("mysql connector: %v", err)
	}
	seedDB := sql.OpenDB(connector)
	defer seedDB.Close()

	stmts := []string{
		`DROP TABLE IF EXISTS sqlconn_mysql_orders`,
		`DROP TABLE IF EXISTS sqlconn_mysql_secrets`,
		`DROP TABLE IF EXISTS sqlconn_mysql_porders`,
		`CREATE TABLE sqlconn_mysql_orders (id INT AUTO_INCREMENT PRIMARY KEY, department VARCHAR(64) NOT NULL, amount INT NOT NULL, price DECIMAL(10,2) NOT NULL, created_dt DATETIME NOT NULL, raw_bin VARBINARY(16) NOT NULL)`,
		`CREATE TABLE sqlconn_mysql_secrets (id INT AUTO_INCREMENT PRIMARY KEY, secret VARCHAR(64) NOT NULL)`,
		`CREATE TABLE sqlconn_mysql_porders (id INT NOT NULL PRIMARY KEY, department VARCHAR(64) NOT NULL) PARTITION BY RANGE (id) (PARTITION p0 VALUES LESS THAN (100))`,
		`INSERT INTO sqlconn_mysql_orders (department, amount, price, created_dt, raw_bin) VALUES ('采购部', 1200, 12.34, '2024-01-02 08:30:00', X'DEADBEEF00FF'), ('采购部', 3400, 56.78, '2024-01-03 09:00:00', X'0102'), ('财务部', 9900, 99.99, '2024-01-04 10:00:00', X'0304'), ('IT', 7, 1.00, '2024-01-05 11:00:00', X'0506'), ('it', 8, 2.00, '2024-01-06 12:00:00', X'0708')`,
		`INSERT INTO sqlconn_mysql_secrets (secret) VALUES ('top-secret')`,
		`INSERT INTO sqlconn_mysql_porders (id, department) VALUES (1, '采购部'), (2, '财务部')`,
	}
	for _, s := range stmts {
		if _, err := seedDB.ExecContext(ctx, s); err != nil {
			t.Fatalf("seed mysql (%s): %v", s, err)
		}
	}
	t.Cleanup(func() {
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS sqlconn_mysql_orders`)
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS sqlconn_mysql_secrets`)
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS sqlconn_mysql_porders`)
	})

	schema, err := IntrospectSchema(ctx, dsn, Config{
		Dialect:       DialectMySQL,
		AllowedTables: []string{"sqlconn_mysql_orders"},
	})
	if err != nil {
		t.Fatalf("IntrospectSchema(mysql): %v", err)
	}
	if schema.Dialect != DialectMySQL || schema.Schema == "" || len(schema.Tables) != 1 || schema.Tables[0].Name != "sqlconn_mysql_orders" || len(schema.Tables[0].Columns) != 6 {
		t.Fatalf("unexpected mysql schema: %+v", schema)
	}

	// Text protocol (no RowScopeColumn) vs Binary protocol (with RowScopeColumn) must yield consistent types.
	unscoped, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:       DialectMySQL,
		AllowedTables: []string{"sqlconn_mysql_orders"},
	}, "SELECT id, amount, price, created_dt, raw_bin FROM sqlconn_mysql_orders WHERE department = '采购部' ORDER BY id LIMIT 1")
	if err != nil {
		t.Fatalf("unscoped mysql query: %v", err)
	}
	if _, ok := unscoped.Rows[0]["amount"].(int64); !ok {
		t.Fatalf("expected int64 for INT under text protocol, got %T (%v)", unscoped.Rows[0]["amount"], unscoped.Rows[0]["amount"])
	}
	if unscoped.Rows[0]["raw_bin"] != "0xdeadbeef00ff" {
		t.Fatalf("expected hex encoding for VARBINARY, got %v", unscoped.Rows[0]["raw_bin"])
	}
	if unscoped.Rows[0]["created_dt"] != "2024-01-02 08:30:00" {
		t.Fatalf("expected timezone-free DATETIME string, got %v", unscoped.Rows[0]["created_dt"])
	}

	res, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		AllowedTables:  []string{"sqlconn_mysql_orders"},
		MaxRows:        1,
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT `id`, `department`, `amount` FROM `sqlconn_mysql_orders` ORDER BY `id`")
	if err != nil {
		t.Fatalf("ExecuteReadOnlyQuery(mysql): %v", err)
	}
	if !res.Truncated || res.RowCount != 1 || res.Rows[0]["department"] != "采购部" {
		t.Fatalf("unexpected mysql scoped/truncated result: %+v", res)
	}
	if _, ok := res.Rows[0]["amount"].(int64); !ok {
		t.Fatalf("expected int64 for INT under binary protocol, got %T (%v)", res.Rows[0]["amount"], res.Rows[0]["amount"])
	}

	// Case-sensitive row scope: 'it' must NOT match 'IT'.
	caseRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		AllowedTables:  []string{"sqlconn_mysql_orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "it",
	}, "SELECT department, amount FROM sqlconn_mysql_orders ORDER BY id")
	if err != nil {
		t.Fatalf("mysql case-sensitive row scope failed: %v", err)
	}
	if caseRes.RowCount != 1 || caseRes.Rows[0]["department"] != "it" {
		t.Fatalf("expected only exact 'it' row (not 'IT'), got %+v", caseRes.Rows)
	}

	// Constant-column alias and scalar aggregate bypasses must never leak 财务部.
	constRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		AllowedTables:  []string{"sqlconn_mysql_orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT '采购部' AS department, id, amount FROM sqlconn_mysql_orders ORDER BY id")
	if err != nil {
		t.Fatalf("mysql constant-column query failed: %v", err)
	}
	if constRes.RowCount != 2 {
		t.Fatalf("expected only 2 采购部 rows, got %d: %+v", constRes.RowCount, constRes.Rows)
	}
	aggRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		AllowedTables:  []string{"sqlconn_mysql_orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT '采购部' AS department, (SELECT count(*) FROM sqlconn_mysql_orders WHERE department = '财务部') AS n FROM sqlconn_mysql_orders LIMIT 1")
	if err != nil {
		t.Fatalf("mysql aggregate query failed: %v", err)
	}
	if aggRes.RowCount != 1 || aggRes.Rows[0]["n"] != int64(0) {
		t.Fatalf("expected scalar subquery count=0 for 财务部, got %+v", aggRes.Rows)
	}

	// Valid MySQL 5--3, REPLACE(), and PARTITION (p0) must succeed.
	arithRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:       DialectMySQL,
		AllowedTables: []string{"sqlconn_mysql_orders"},
	}, "SELECT 5--3 AS v, REPLACE(department, '采购', '采') AS d FROM sqlconn_mysql_orders WHERE department = '采购部' LIMIT 1")
	if err != nil {
		t.Fatalf("mysql arithmetic/REPLACE query failed: %v", err)
	}
	if arithRes.Rows[0]["v"] != int64(8) || arithRes.Rows[0]["d"] != "采部" {
		t.Fatalf("unexpected 5--3 or REPLACE result: %+v", arithRes.Rows)
	}

	partRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		AllowedTables:  []string{"sqlconn_mysql_porders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT o.id FROM sqlconn_mysql_porders PARTITION (p0) o")
	if err != nil || partRes.RowCount != 1 {
		t.Fatalf("expected partitioned table scoped query to return 1 row, got err=%v res=%+v", err, partRes)
	}

	cteRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		AllowedTables:  []string{"sqlconn_mysql_orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "WITH X AS (SELECT id, department FROM sqlconn_mysql_orders) SELECT * FROM X ORDER BY id")
	if err != nil || cteRes.RowCount != 2 {
		t.Fatalf("expected exact-case CTE scoped query to return 2 采购部 rows, got err=%v res=%+v", err, cteRes)
	}

	unionRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:       DialectMySQL,
		AllowedTables: []string{"sqlconn_mysql_orders"},
	}, "SELECT * FROM ((SELECT id FROM sqlconn_mysql_orders WHERE department = '采购部') UNION ALL (SELECT id FROM sqlconn_mysql_orders WHERE department = '财务部')) u")
	if err != nil || unionRes.RowCount != 3 {
		t.Fatalf("expected double-paren UNION derived query to return 3 rows, got err=%v res=%+v", err, unionRes)
	}

	for _, bad := range []string{
		"SELECT * FROM sqlconn_mysql_secrets",
		"WITH SQLCONN_MYSQL_SECRETS AS (SELECT 1 AS a) SELECT * FROM sqlconn_mysql_secrets",
		"SELECT * FROM sqlconn_mysql_orders STRAIGHT_JOIN sqlconn_mysql_secrets ON 1=1",
		"SELECT o.id, s.secret FROM sqlconn_mysql_porders PARTITION (p0) o, sqlconn_mysql_secrets s",
		`SELECT "\" " , (SELECT secret FROM sqlconn_mysql_secrets LIMIT 1) /* " */ FROM sqlconn_mysql_orders`,
		"SELECT SLEEP(2)",
	} {
		if _, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
			Dialect:       DialectMySQL,
			AllowedTables: []string{"sqlconn_mysql_orders", "sqlconn_mysql_porders"},
		}, bad); err == nil {
			t.Fatalf("expected mysql query %q to be blocked", bad)
		}
		if _, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
			Dialect:        DialectMySQL,
			AllowedTables:  []string{"sqlconn_mysql_orders", "sqlconn_mysql_porders"},
			RowScopeColumn: "department",
			RowScopeValue:  "采购部",
		}, bad); err == nil {
			t.Fatalf("expected scoped mysql query %q to be blocked", bad)
		}
	}
}

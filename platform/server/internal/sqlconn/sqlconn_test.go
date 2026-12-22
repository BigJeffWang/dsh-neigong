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
		"SELECT id, status, comment, check, set, reset, load, lock, do FROM approval_logs",
		"SELECT t.comment, t.from, t.for, t.table, t.replace, t.update FROM approval_logs t",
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
		"SELECT pg_catalog.pg_sleep(5)",
		`SELECT pg_catalog."pg_sleep"(5)`,
		"SELECT * FROM orders LOCK IN SHARE MODE",
		"SELECT * FROM orders LOAD DATA INFILE '/tmp/x'",
		"SELECT pg_ls_waldir()",
		"SELECT pg_show_all_settings()",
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
		"SELECT id, status, comment FROM approval_logs",
		"SELECT t.from, t.comment FROM approval_logs t",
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
		"SELECT * FROM orders LOCK IN SHARE MODE",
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

	// Cross-schema, system-catalog, and table-function references must be rejected even when AllowedTables is empty.
	for _, badNoAllow := range []string{
		"SELECT * FROM pg_catalog.pg_shadow",
		"SELECT * FROM pg_stat_activity",
		"SELECT * FROM pg_views",
		"SELECT * FROM pg_proc",
		"SELECT * FROM pg_roles",
		"SELECT * FROM PG_ROLES",
		"SELECT * FROM other_schema.secret_fn()",
		"SELECT * FROM pg_catalog.pg_show_all_settings()",
		"SELECT * FROM pg_ls_waldir()",
	} {
		if _, err := ValidateQuery(badNoAllow, Config{Dialect: DialectPostgres, Schema: "public"}); err == nil {
			t.Fatalf("expected %q to be rejected even with empty AllowedTables", badNoAllow)
		}
	}
	if _, err := ValidateQuery("SELECT t.from, t.comment FROM orders t", mysqlCfg); err != nil {
		t.Fatalf("expected MySQL t.from / t.comment query to pass, got err=%v", err)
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
		AllowedTables:  []string{"orders", "items"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}
	cleaned, tokens, spans, err := validateAndExtractTables("SELECT '采购部' AS department, (SELECT count(*) FROM orders WHERE department='财务部') AS n FROM orders LIMIT 1", pgCfg)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	rewritten, n := rewriteQuery(cleaned, tokens, spans, pgCfg)
	if n != 2 || strings.Count(rewritten, `WHERE "department"::text = $1`) != 2 || strings.Count(rewritten, `"public".orders`) != 2 {
		t.Fatalf("expected 2 schema-qualified rewritten base-table scopes, got n=%d sql=%s", n, rewritten)
	}

	// Unscoped PG query must qualify unqualified base tables with target schema to prevent pg_catalog fallback.
	unscopedPG := Config{Dialect: DialectPostgres, Schema: "public"}
	c2, t2, s2, err := validateAndExtractTables("SELECT orders.id FROM orders JOIN ONLY (items) i ON orders.id = i.order_id", unscopedPG)
	if err != nil {
		t.Fatalf("validate unscoped pg: %v", err)
	}
	r2, n2 := rewriteQuery(c2, t2, s2, unscopedPG)
	if n2 != 0 || !strings.Contains(r2, `FROM "public".orders`) || !strings.Contains(r2, `ONLY ("public".items) i`) {
		t.Fatalf("expected unqualified PG tables to be schema-qualified, got n=%d sql=%s", n2, r2)
	}

	// 3-part schema.table.col references must be rewritten when row_scope wraps unaliased base tables.
	c3, t3, s3, err := validateAndExtractTables("SELECT public.orders.id, public.orders.* FROM public.orders WHERE public.orders.amount > 10", pgCfg)
	if err != nil {
		t.Fatalf("validate 3-part pg: %v", err)
	}
	r3, _ := rewriteQuery(c3, t3, s3, pgCfg)
	if strings.Contains(r3, "public.orders.id") || !strings.Contains(r3, "SELECT orders.id, orders.*") || !strings.Contains(r3, "WHERE orders.amount > 10") {
		t.Fatalf("expected 3-part PG column refs rewritten to alias, got: %s", r3)
	}

	mysqlCfg := Config{
		Dialect:        DialectMySQL,
		Schema:         "erp",
		AllowedTables:  []string{"orders", "dict_status"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
		RowScopeTables: []string{"orders"},
	}
	c4, t4, s4, err := validateAndExtractTables("SELECT `erp`.`orders`.`id`, d.label FROM `erp`.`orders` JOIN `erp`.`dict_status` d ON `erp`.`orders`.`status` = d.code", mysqlCfg)
	if err != nil {
		t.Fatalf("validate mysql 3-part + row_scope_tables: %v", err)
	}
	r4, n4 := rewriteQuery(c4, t4, s4, mysqlCfg)
	if n4 != 2 || strings.Contains(r4, "`erp`.`orders`.`id`") || !strings.Contains(r4, "`orders`.`id`") || !strings.Contains(r4, "WHERE `department` = ? AND CAST(`department`") {
		t.Fatalf("unexpected MySQL 3-part / sargable rewrite: n=%d sql=%s", n4, r4)
	}
	if strings.Count(r4, "WHERE `department` = ?") != 1 {
		t.Fatalf("expected RowScopeTables to scope only orders (not dict_status), got: %s", r4)
	}

	// applyMaxRowsLimit must avoid _ng_sub wrapper for normal SELECT/JOIN and cap oversized LIMIT.
	if got := applyMaxRowsLimit("SELECT * FROM a JOIN b ON a.id = b.id", DialectMySQL, 201); got != "SELECT * FROM a JOIN b ON a.id = b.id LIMIT 201" {
		t.Fatalf("unexpected limit append: %s", got)
	}
	if got := applyMaxRowsLimit("SELECT * FROM a LIMIT 5000", DialectMySQL, 201); got != "SELECT * FROM a LIMIT 201" {
		t.Fatalf("unexpected limit cap: %s", got)
	}
	if got := applyMaxRowsLimit("SELECT * FROM a LIMIT 10, 5000", DialectMySQL, 201); got != "SELECT * FROM a LIMIT 10, 201" {
		t.Fatalf("unexpected mysql offset,count limit cap: %s", got)
	}
	if got := applyMaxRowsLimit("SELECT * FROM a LIMIT 5", DialectMySQL, 201); got != "SELECT * FROM a LIMIT 5" {
		t.Fatalf("expected small limit untouched, got: %s", got)
	}

	// dedupeColumnNames disambiguates duplicate names cleanly.
	deduped := dedupeColumnNames([]string{"id", "department", "id", "department", "id_2"})
	if strings.Join(deduped, ",") != "id,department,id_3,department_2,id_2" {
		t.Fatalf("unexpected dedupeColumnNames result: %v", deduped)
	}
}

func TestParsePostgresConfig(t *testing.T) {
	validDSNs := []string{
		"postgres://ro:secret@127.0.0.1:5432/erp?sslmode=disable",
		"postgresql://ro:secret@[::1]:5432/erp?sslmode=require&connect_timeout=5",
		"host=127.0.0.1 port=5432 user=ro password=secret dbname=erp sslmode=disable",
	}
	for _, dsn := range validDSNs {
		if _, err := parsePostgresConfig(dsn, 10, nil); err != nil {
			t.Fatalf("expected valid PG DSN %q, got err=%v", dsn, err)
		}
	}

	invalidDSNs := []string{
		"",
		"postgres:///erp",
		"postgres://ro:topsecret123@/erp?host=/var/run/postgresql",
		"postgres://ro:topsecret123@127.0.0.1:5432/erp?passfile=/etc/passwd",
		"postgres://ro:topsecret123@127.0.0.1:5432/erp?sslkey=/etc/passwd",
		"postgres://ro:topsecret123@127.0.0.1:5432/erp?servicefile=/etc/passwd",
		"dbname=erp user=ro password=topsecret123",
		"host=/var/run/postgresql dbname=erp user=ro password=topsecret123",
		"host=@abstract dbname=erp user=ro password=topsecret123",
	}
	for _, dsn := range invalidDSNs {
		_, err := parsePostgresConfig(dsn, 10, nil)
		if err == nil {
			t.Fatalf("expected invalid PG DSN %q to be rejected", dsn)
		}
		if strings.Contains(err.Error(), "topsecret123") {
			t.Fatalf("PG DSN parse error leaked password: %v", err)
		}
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
	if native.Params != nil || native.MultiStatements || native.AllowAllFiles || native.InterpolateParams || !native.ParseTime || native.ServerPubKey != "" {
		t.Fatalf("native DSN flags not hardened: %+v", native)
	}

	uriPubKey, err := normalizeMySQLDSN("mysql://ro:secret@127.0.0.1:3306/erp?serverPubKey=evil", 10)
	if err != nil {
		t.Fatalf("normalize URI with ignored serverPubKey: %v", err)
	}
	if uriPubKey.ServerPubKey != "" {
		t.Fatalf("expected URI serverPubKey to be ignored, got %q", uriPubKey.ServerPubKey)
	}

	for _, badDSN := range []string{
		"root@unix(/var/run/mysqld/mysqld.sock)/mysql",
		"ro:secret@pipe(\\\\.\\pipe\\MySQL)/erp",
		"ro:secret@sqlconn_dial(127.0.0.1:3306)/erp",
		"ro:secret@tcp(127.0.0.1:3306)/erp?tls=custom",
		"ro:secret@tcp(127.0.0.1:3306)/erp?serverPubKey=evil",
		"mysql://ro:secret@127.0.0.1:3306/erp?tls=custom",
	} {
		if _, err := normalizeMySQLDSN(badDSN, 10); err == nil {
			t.Fatalf("expected unsafe MySQL DSN %q to be rejected", badDSN)
		}
	}
}

func TestLivePostgresIntrospectAndRowScope(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DSH_NEIGONG_TEST_DSN"))
	if dsn == "" {
		t.Skip("DSH_NEIGONG_TEST_DSN not set")
	}
	ctx := context.Background()

	conn, err := openReadOnlyConn(ctx, dsn, Config{TimeoutSec: 10})
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	_, err = conn.Exec(ctx, `
		CREATE TEMP TABLE _tmp_check_skip (id int);
		DROP TABLE IF EXISTS sqlconn_e2e_orders;
		DROP TABLE IF EXISTS sqlconn_e2e_dict;
		DROP TABLE IF EXISTS sqlconn_e2e_secrets;
		DROP TABLE IF EXISTS "Sqlconn_e2e_orders";
		CREATE TABLE sqlconn_e2e_orders (id SERIAL PRIMARY KEY, department TEXT NOT NULL, amount INT NOT NULL, comment TEXT NOT NULL DEFAULT '');
		CREATE TABLE sqlconn_e2e_dict (code TEXT PRIMARY KEY, label TEXT NOT NULL);
		CREATE TABLE sqlconn_e2e_secrets (id SERIAL PRIMARY KEY, secret TEXT NOT NULL);
		CREATE TABLE "Sqlconn_e2e_orders" (id SERIAL PRIMARY KEY, secret TEXT NOT NULL);
		INSERT INTO sqlconn_e2e_orders (department, amount, comment) VALUES ('采购部', 1200, 'ok'), ('采购部', 3400, 'urgent'), ('财务部', 9900, 'secret'), ('IT', 7, 'u'), ('it', 8, 'l');
		INSERT INTO sqlconn_e2e_dict (code, label) VALUES ('ok', '正常'), ('urgent', '加急');
		INSERT INTO sqlconn_e2e_secrets (secret) VALUES ('top-secret');
		INSERT INTO "Sqlconn_e2e_orders" (secret) VALUES ('CASE-SECRET');
	`)
	_ = conn.Close(ctx)
	if err != nil {
		t.Fatalf("seed tables: %v", err)
	}
	t.Cleanup(func() {
		if c, err := openReadOnlyConn(context.Background(), dsn, Config{TimeoutSec: 10}); err == nil {
			_, _ = c.Exec(context.Background(), `DROP TABLE IF EXISTS sqlconn_e2e_orders; DROP TABLE IF EXISTS sqlconn_e2e_dict; DROP TABLE IF EXISTS sqlconn_e2e_secrets; DROP TABLE IF EXISTS "Sqlconn_e2e_orders"`)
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
	if len(schema.Tables) != 1 || schema.Tables[0].Name != "sqlconn_e2e_orders" || len(schema.Tables[0].Columns) != 4 {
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

	// 3-part schema-qualified columns + common business column "comment" + RowScopeTables JOIN dict table.
	threePartRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectPostgres,
		Schema:         "public",
		AllowedTables:  []string{"sqlconn_e2e_orders", "sqlconn_e2e_dict"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
		RowScopeTables: []string{"sqlconn_e2e_orders"},
	}, "SELECT public.sqlconn_e2e_orders.id, public.sqlconn_e2e_orders.comment, d.label FROM public.sqlconn_e2e_orders JOIN sqlconn_e2e_dict d ON public.sqlconn_e2e_orders.comment = d.code ORDER BY public.sqlconn_e2e_orders.id")
	if err != nil {
		t.Fatalf("PG 3-part + comment + RowScopeTables query failed: %v", err)
	}
	if threePartRes.RowCount != 2 || threePartRes.Rows[0]["label"] != "正常" {
		t.Fatalf("unexpected PG 3-part + dict join result: %+v", threePartRes)
	}

	// Unqualified pg_catalog views must be blocked even when AllowedTables is empty.
	for _, catQ := range []string{"SELECT * FROM pg_views", "SELECT * FROM pg_roles", "SELECT * FROM pg_ls_waldir()"} {
		if _, err := ExecuteReadOnlyQuery(ctx, dsn, Config{Dialect: DialectPostgres, Schema: "public"}, catQ); err == nil {
			t.Fatalf("expected PG catalog query %q to be blocked with empty AllowedTables", catQ)
		}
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
		`DROP TABLE IF EXISTS sqlconn_mysql_items`,
		`DROP TABLE IF EXISTS sqlconn_mysql_dict`,
		`DROP TABLE IF EXISTS sqlconn_mysql_secrets`,
		`DROP TABLE IF EXISTS sqlconn_mysql_porders`,
		`CREATE TABLE sqlconn_mysql_orders (id INT AUTO_INCREMENT PRIMARY KEY, department VARCHAR(64) NOT NULL, amount INT NOT NULL, price DECIMAL(10,2) NOT NULL, created_dt DATETIME NOT NULL, raw_bin VARBINARY(16) NOT NULL, comment VARCHAR(64) NOT NULL DEFAULT '', INDEX idx_dept (department))`,
		`CREATE TABLE sqlconn_mysql_items (id INT AUTO_INCREMENT PRIMARY KEY, order_id INT NOT NULL, department VARCHAR(64) NOT NULL, sku VARCHAR(32) NOT NULL)`,
		`CREATE TABLE sqlconn_mysql_dict (code VARCHAR(32) PRIMARY KEY, label VARCHAR(32) NOT NULL)`,
		`CREATE TABLE sqlconn_mysql_secrets (id INT AUTO_INCREMENT PRIMARY KEY, secret VARCHAR(64) NOT NULL)`,
		`CREATE TABLE sqlconn_mysql_porders (id INT NOT NULL PRIMARY KEY, department VARCHAR(64) NOT NULL) PARTITION BY RANGE (id) (PARTITION p0 VALUES LESS THAN (100))`,
		`INSERT INTO sqlconn_mysql_orders (department, amount, price, created_dt, raw_bin, comment) VALUES ('采购部', 1200, 12.34, '2024-01-02 08:30:00', X'DEADBEEF00FF', 'ok'), ('采购部', 3400, 56.78, '2024-01-03 09:00:00', X'0102', 'urgent'), ('财务部', 9900, 99.99, '2024-01-04 10:00:00', X'0304', 'secret'), ('IT', 7, 1.00, '2024-01-05 11:00:00', X'0506', 'u'), ('it', 8, 2.00, '2024-01-06 12:00:00', X'0708', 'l')`,
		`INSERT INTO sqlconn_mysql_items (order_id, department, sku) VALUES (1, '采购部', 'SKU-A'), (3, '财务部', 'SKU-B')`,
		`INSERT INTO sqlconn_mysql_dict (code, label) VALUES ('ok', '正常'), ('urgent', '加急')`,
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
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS sqlconn_mysql_items`)
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS sqlconn_mysql_dict`)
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
	if schema.Dialect != DialectMySQL || schema.Schema == "" || len(schema.Tables) != 1 || schema.Tables[0].Name != "sqlconn_mysql_orders" || len(schema.Tables[0].Columns) != 7 {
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

	// Multi-table SELECT * JOIN under RowScopeColumn must not fail with Error 1060 and must disambiguate duplicate columns.
	joinRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		AllowedTables:  []string{"sqlconn_mysql_orders", "sqlconn_mysql_items"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}, "SELECT * FROM sqlconn_mysql_orders o JOIN sqlconn_mysql_items i ON o.id = i.order_id")
	if err != nil {
		t.Fatalf("mysql SELECT * JOIN under row_scope failed: %v", err)
	}
	if joinRes.RowCount != 1 || joinRes.Rows[0]["sku"] != "SKU-A" || joinRes.Rows[0]["department_2"] != "采购部" {
		t.Fatalf("unexpected mysql SELECT * JOIN result: %+v", joinRes)
	}

	// 3-part schema-qualified columns + comment column + RowScopeTables JOIN dict table.
	threePartQ := "SELECT `" + schema.Schema + "`.`sqlconn_mysql_orders`.`id`, `" + schema.Schema + "`.`sqlconn_mysql_orders`.`comment`, d.label FROM `" + schema.Schema + "`.`sqlconn_mysql_orders` JOIN sqlconn_mysql_dict d ON `" + schema.Schema + "`.`sqlconn_mysql_orders`.`comment` = d.code ORDER BY `" + schema.Schema + "`.`sqlconn_mysql_orders`.`id`"
	threePartRes, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:        DialectMySQL,
		Schema:         schema.Schema,
		AllowedTables:  []string{"sqlconn_mysql_orders", "sqlconn_mysql_dict"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
		RowScopeTables: []string{"sqlconn_mysql_orders"},
	}, threePartQ)
	if err != nil {
		t.Fatalf("mysql 3-part + RowScopeTables query failed: %v", err)
	}
	if threePartRes.RowCount != 2 || threePartRes.Rows[0]["label"] != "正常" {
		t.Fatalf("unexpected mysql 3-part result: %+v", threePartRes)
	}

	// Sargable row-scope predicate must make idx_dept eligible in EXPLAIN.
	explainCfg := Config{
		Dialect:        DialectMySQL,
		Schema:         schema.Schema,
		AllowedTables:  []string{"sqlconn_mysql_orders"},
		RowScopeColumn: "department",
		RowScopeValue:  "采购部",
	}
	ec, et, es, err := validateAndExtractTables("SELECT id, amount FROM sqlconn_mysql_orders", explainCfg)
	if err != nil {
		t.Fatalf("validate explain query: %v", err)
	}
	er, _ := rewriteQuery(ec, et, es, explainCfg)
	explainRows, err := seedDB.QueryContext(ctx, "EXPLAIN "+er, "采购部", "采购部")
	if err != nil {
		t.Fatalf("EXPLAIN sargable row-scope query: %v", err)
	}
	defer explainRows.Close()
	expCols, _ := explainRows.Columns()
	possibleIdx := -1
	keyIdx := -1
	for i, c := range expCols {
		switch strings.ToLower(c) {
		case "possible_keys":
			possibleIdx = i
		case "key":
			keyIdx = i
		}
	}
	sawIndex := false
	for explainRows.Next() {
		vals := make([]sql.NullString, len(expCols))
		ptrs := make([]any, len(expCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := explainRows.Scan(ptrs...); err == nil {
			if (possibleIdx >= 0 && strings.Contains(vals[possibleIdx].String, "idx_dept")) ||
				(keyIdx >= 0 && strings.Contains(vals[keyIdx].String, "idx_dept")) {
				sawIndex = true
			}
		}
	}
	if !sawIndex {
		t.Fatalf("expected idx_dept to be eligible in EXPLAIN for sargable row-scope SQL: %s", er)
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

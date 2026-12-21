package sqlconn

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
)

func TestValidateReadOnlySQL(t *testing.T) {
	valid := []string{
		"SELECT id, title FROM orders WHERE status = 'DELETE'",
		"WITH recent AS (SELECT id, dept FROM claims) SELECT * FROM recent;",
		"  -- leading comment\nSELECT count(*) AS cnt FROM items /* ok */ ",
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
		"SELECT * FROM users; DROP TABLE users",
		"SELECT * FROM users; SELECT 1",
		"WITH d AS (DELETE FROM orders RETURNING *) SELECT * FROM d",
		"SELECT pg_sleep(10)",
		`SELECT "pg_sleep"(10)`,
		"SELECT pg_read_file('/etc/passwd')",
		"SELECT * INTO temp_tbl FROM users",
		"SELECT * FROM users FOR UPDATE",
		"DO $$ BEGIN PERFORM 1; END $$",
		"/* unclosed comment SELECT 1",
		"SELECT 'unclosed string",
		"SELECT /*!50000 SLEEP(5) */ 1",
		"SELECT SLEEP(5)",
		"SELECT BENCHMARK(1000000, SHA1('x'))",
		"SELECT LOAD_FILE('/etc/passwd')",
		"SELECT * FROM orders INTO OUTFILE '/tmp/x'",
		"SELECT * FROM orders INTO DUMPFILE '/tmp/x'",
		"SELECT `sleep`(5)",
	}
	for _, q := range invalid {
		if _, err := ValidateReadOnlySQL(q); err == nil {
			t.Fatalf("expected invalid SQL %q to be rejected", q)
		}
	}
}

func TestValidateReadOnlySQLMySQL(t *testing.T) {
	valid := []string{
		"# leading mysql comment\nSELECT `id`, `name` FROM `orders` WHERE `note` = 'it\\'s ok'",
		"SELECT `o`.`id` FROM `erp`.`orders` `o` WHERE `o`.`status` = 'open';",
		`SELECT 'a\' ; DROP TABLE orders -- '`,
	}
	for _, q := range valid {
		if _, err := ValidateReadOnlySQLForDialect(q, DialectMySQL); err != nil {
			t.Fatalf("expected valid MySQL SQL %q, got err=%v", q, err)
		}
	}

	invalid := []string{
		"SELECT @@datadir",
		"SELECT @a := 1",
		`SELECT 'a\\' ; DROP TABLE orders -- '`,
		"SELECT /*!50000 1 */ FROM orders",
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
		Schema:        "erp",
		AllowedTables: []string{"orders", "items"},
	}

	validPG := []string{
		"SELECT id FROM orders",
		"SELECT id FROM ORDERS",
		"SELECT id FROM public.orders",
		`SELECT id FROM "orders"`,
		`SELECT id FROM "public"."orders"`,
		"SELECT o.id, i.sku FROM orders o JOIN items i ON o.id = i.order_id",
		"SELECT o.id, i.sku FROM orders AS o LEFT OUTER JOIN items AS i ON o.id = i.order_id",
		"WITH recent AS (SELECT id, created_at FROM orders) SELECT EXTRACT(YEAR FROM created_at), TRIM(BOTH ' ' FROM id::text) FROM recent",
		"WITH RECURSIVE cnt(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM cnt WHERE n < 5) SELECT * FROM cnt",
		"SELECT SUBSTRING(name FROM 1) FROM orders",
		"SELECT * FROM (SELECT id FROM orders) sub",
		"WITH a AS (SELECT id FROM orders), b AS (SELECT id FROM a JOIN items ON a.id = items.order_id) SELECT * FROM b",
	}
	for _, q := range validPG {
		if _, err := ValidateQuery(q, pgCfg); err != nil {
			t.Fatalf("expected allowed PG query %q, got err=%v", q, err)
		}
	}

	validMySQL := []string{
		"SELECT `id` FROM `orders`",
		"SELECT `id` FROM `erp`.`orders`",
		"SELECT o.id FROM `orders` o USE INDEX (idx_dept) JOIN `items` i ON o.id = i.order_id",
	}
	for _, q := range validMySQL {
		if _, err := ValidateQuery(q, mysqlCfg); err != nil {
			t.Fatalf("expected allowed MySQL query %q, got err=%v", q, err)
		}
	}

	invalidPG := []string{
		"SELECT * FROM secret_users",
		"SELECT * FROM orders, secret_users",
		"SELECT * FROM orders o, secret_users s",
		"SELECT * FROM (SELECT id FROM orders) a, secret_users b",
		"SELECT * FROM orders JOIN secret_users ON orders.id = secret_users.id",
		"SELECT * FROM orders LEFT OUTER JOIN secret_users ON 1=1",
		"SELECT * FROM orders WHERE id IN (SELECT id FROM secret_users)",
		"SELECT (SELECT count(*) FROM secret_users) FROM orders",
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
	}
	for _, q := range invalidPG {
		if _, err := ValidateQuery(q, pgCfg); err == nil {
			t.Fatalf("expected disallowed PG query %q to be rejected", q)
		}
	}

	invalidMySQL := []string{
		"SELECT * FROM `secret_users`",
		"SELECT * FROM `other_db`.`orders`",
		"SELECT * FROM `orders` STRAIGHT_JOIN `secret_users` ON 1=1",
		"SELECT * FROM `information_schema`.`tables`",
	}
	for _, q := range invalidMySQL {
		if _, err := ValidateQuery(q, mysqlCfg); err == nil {
			t.Fatalf("expected disallowed MySQL query %q to be rejected", q)
		}
	}
}

func TestNormalizeMySQLDSN(t *testing.T) {
	cfg, err := normalizeMySQLDSN("mysql://ro:p%40ss@127.0.0.1:3306/erp?multiStatements=true&allowAllFiles=true&sslmode=disable", 12)
	if err != nil {
		t.Fatalf("normalize URI DSN: %v", err)
	}
	if cfg.User != "ro" || cfg.Passwd != "p@ss" || cfg.Addr != "127.0.0.1:3306" || cfg.DBName != "erp" {
		t.Fatalf("unexpected parsed URI config: %+v", cfg)
	}
	if cfg.MultiStatements || cfg.AllowAllFiles || !cfg.ParseTime || cfg.TLSConfig != "false" {
		t.Fatalf("unsafe flags not hardened: multi=%v files=%v parseTime=%v tls=%q", cfg.MultiStatements, cfg.AllowAllFiles, cfg.ParseTime, cfg.TLSConfig)
	}

	native, err := normalizeMySQLDSN("ro:secret@tcp(127.0.0.1:3306)/erp?multiStatements=true&allowAllFiles=true", 10)
	if err != nil {
		t.Fatalf("normalize native DSN: %v", err)
	}
	if native.MultiStatements || native.AllowAllFiles || !native.ParseTime {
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
		CREATE TABLE sqlconn_e2e_orders (id SERIAL PRIMARY KEY, department TEXT NOT NULL, amount INT NOT NULL);
		CREATE TABLE sqlconn_e2e_secrets (id SERIAL PRIMARY KEY, secret TEXT NOT NULL);
		INSERT INTO sqlconn_e2e_orders (department, amount) VALUES ('采购部', 1200), ('采购部', 3400), ('财务部', 9900);
		INSERT INTO sqlconn_e2e_secrets (secret) VALUES ('top-secret');
	`)
	_ = conn.Close(ctx)
	if err != nil {
		t.Fatalf("seed tables: %v", err)
	}
	t.Cleanup(func() {
		if c, err := openReadOnlyConn(context.Background(), dsn, 10); err == nil {
			_, _ = c.Exec(context.Background(), `DROP TABLE IF EXISTS sqlconn_e2e_orders; DROP TABLE IF EXISTS sqlconn_e2e_secrets`)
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

	if _, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
		Dialect:       DialectPostgres,
		AllowedTables: []string{"sqlconn_e2e_orders"},
	}, "SELECT * FROM sqlconn_e2e_secrets"); err == nil {
		t.Fatalf("expected disallowed table sqlconn_e2e_secrets to be blocked")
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
	seedDB, err := sql.Open("mysql", mcfg.FormatDSN())
	if err != nil {
		t.Fatalf("open mysql seed db: %v", err)
	}
	defer seedDB.Close()

	stmts := []string{
		`DROP TABLE IF EXISTS sqlconn_mysql_orders`,
		`DROP TABLE IF EXISTS sqlconn_mysql_secrets`,
		`CREATE TABLE sqlconn_mysql_orders (id INT AUTO_INCREMENT PRIMARY KEY, department VARCHAR(64) NOT NULL, amount INT NOT NULL)`,
		`CREATE TABLE sqlconn_mysql_secrets (id INT AUTO_INCREMENT PRIMARY KEY, secret VARCHAR(64) NOT NULL)`,
		`INSERT INTO sqlconn_mysql_orders (department, amount) VALUES ('采购部', 1200), ('采购部', 3400), ('财务部', 9900)`,
		`INSERT INTO sqlconn_mysql_secrets (secret) VALUES ('top-secret')`,
	}
	for _, s := range stmts {
		if _, err := seedDB.ExecContext(ctx, s); err != nil {
			t.Fatalf("seed mysql (%s): %v", s, err)
		}
	}
	t.Cleanup(func() {
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS sqlconn_mysql_orders`)
		_, _ = seedDB.Exec(`DROP TABLE IF EXISTS sqlconn_mysql_secrets`)
	})

	schema, err := IntrospectSchema(ctx, dsn, Config{
		Dialect:       DialectMySQL,
		AllowedTables: []string{"sqlconn_mysql_orders"},
	})
	if err != nil {
		t.Fatalf("IntrospectSchema(mysql): %v", err)
	}
	if schema.Dialect != DialectMySQL || schema.Schema == "" || len(schema.Tables) != 1 || schema.Tables[0].Name != "sqlconn_mysql_orders" || len(schema.Tables[0].Columns) != 3 {
		t.Fatalf("unexpected mysql schema: %+v", schema)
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

	for _, bad := range []string{
		"SELECT * FROM sqlconn_mysql_secrets",
		"SELECT * FROM sqlconn_mysql_orders STRAIGHT_JOIN sqlconn_mysql_secrets ON 1=1",
		"SELECT SLEEP(2)",
	} {
		if _, err := ExecuteReadOnlyQuery(ctx, dsn, Config{
			Dialect:       DialectMySQL,
			AllowedTables: []string{"sqlconn_mysql_orders"},
		}, bad); err == nil {
			t.Fatalf("expected mysql query %q to be blocked", bad)
		}
	}
}

package sqlconn

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

func normalizeMySQLDSN(raw string, timeoutSec int) (*mysql.Config, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("未配置数据库连接 DSN")
	}

	var cfg *mysql.Config
	if strings.HasPrefix(strings.ToLower(trimmed), "mysql://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return nil, errors.New("MySQL DSN 格式不合法")
		}
		host := u.Host
		if host == "" {
			return nil, errors.New("MySQL DSN 缺少主机地址")
		}
		if !strings.Contains(host, ":") {
			host += ":3306"
		}
		cfg = mysql.NewConfig()
		cfg.Net = "tcp"
		cfg.Addr = host
		if u.User != nil {
			cfg.User = u.User.Username()
			cfg.Passwd, _ = u.User.Password()
		}
		cfg.DBName = strings.TrimPrefix(u.Path, "/")
		q := u.Query()
		if tlsVal := strings.TrimSpace(q.Get("tls")); tlsVal != "" {
			cfg.TLSConfig = tlsVal
		} else if sslMode := strings.ToLower(strings.TrimSpace(q.Get("sslmode"))); sslMode != "" {
			switch sslMode {
			case "disable":
				cfg.TLSConfig = "false"
			case "require":
				cfg.TLSConfig = "skip-verify"
			case "verify-full", "verify-ca":
				cfg.TLSConfig = "true"
			case "prefer", "preferred":
				cfg.TLSConfig = "preferred"
			}
		}
		params := map[string]string{}
		for k, vals := range q {
			lk := strings.ToLower(k)
			if lk == "tls" || lk == "sslmode" || lk == "multistatements" || lk == "allowallfiles" || lk == "parsetime" {
				continue
			}
			if len(vals) > 0 && vals[0] != "" {
				params[k] = vals[0]
			}
		}
		if len(params) > 0 {
			cfg.Params = params
		}
	} else {
		var err error
		cfg, err = mysql.ParseDSN(trimmed)
		if err != nil {
			return nil, errors.New("MySQL DSN 格式不合法")
		}
	}

	timeout := time.Duration(timeoutSec) * time.Second
	cfg.MultiStatements = false
	cfg.AllowAllFiles = false
	cfg.ParseTime = true
	cfg.Timeout = timeout
	cfg.ReadTimeout = timeout
	cfg.WriteTimeout = timeout
	return cfg, nil
}

func openMySQLConn(ctx context.Context, dsn string, schema string, timeoutSec int) (*sql.DB, *sql.Conn, *mysql.Config, error) {
	mcfg, err := normalizeMySQLDSN(dsn, timeoutSec)
	if err != nil {
		return nil, nil, nil, err
	}
	if s := strings.TrimSpace(schema); s != "" {
		mcfg.DBName = s
	}
	db, err := sql.Open("mysql", mcfg.FormatDSN())
	if err != nil {
		return nil, nil, nil, fmt.Errorf("打开 MySQL 只读连接失败：%w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)

	cCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()
	conn, err := db.Conn(cCtx)
	if err != nil {
		_ = db.Close()
		return nil, nil, nil, fmt.Errorf("连接 MySQL 只读数据库失败：%w", err)
	}
	return db, conn, mcfg, nil
}

func applyMySQLSessionTimeout(ctx context.Context, conn *sql.Conn, timeoutSec int) {
	var ver string
	if err := conn.QueryRowContext(ctx, "SELECT VERSION()").Scan(&ver); err == nil && strings.Contains(strings.ToLower(ver), "mariadb") {
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("SET SESSION max_statement_time = %d", timeoutSec))
		return
	}
	_, _ = conn.ExecContext(ctx, fmt.Sprintf("SET SESSION max_execution_time = %d", timeoutSec*1000))
}

func resolveMySQLSchema(ctx context.Context, conn *sql.Conn, cfgSchema string, dsnDB string) (string, error) {
	schema := strings.TrimSpace(cfgSchema)
	if schema == "" {
		schema = strings.TrimSpace(dsnDB)
	}
	if schema == "" {
		var cur sql.NullString
		if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&cur); err == nil && cur.Valid {
			schema = strings.TrimSpace(cur.String)
		}
	}
	if schema == "" {
		return "", errors.New("MySQL 连接未指定数据库（请在 DSN 或 Schema 中填写库名）")
	}
	if !ValidateIdentifier(schema) {
		return "", fmt.Errorf("非法的 schema 名称：%q", schema)
	}
	return schema, nil
}

func introspectMySQLSchema(ctx context.Context, dsn string, cfg Config) (*SchemaInfo, error) {
	db, conn, mcfg, err := openMySQLConn(ctx, dsn, cfg.Schema, cfg.TimeoutSec)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = conn.Close()
		_ = db.Close()
	}()

	qCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()

	schema, err := resolveMySQLSchema(qCtx, conn, cfg.Schema, mcfg.DBName)
	if err != nil {
		return nil, err
	}
	applyMySQLSessionTimeout(qCtx, conn, cfg.TimeoutSec)

	tx, err := conn.BeginTx(qCtx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	query := `
		SELECT c.TABLE_NAME, c.COLUMN_NAME, c.DATA_TYPE, (c.IS_NULLABLE = 'YES') AS nullable
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.TABLE_SCHEMA = c.TABLE_SCHEMA AND t.TABLE_NAME = c.TABLE_NAME
		WHERE c.TABLE_SCHEMA = ?
		  AND t.TABLE_TYPE IN ('BASE TABLE', 'VIEW')
	`
	args := []any{schema}
	if len(cfg.AllowedTables) > 0 {
		placeholders := make([]string, len(cfg.AllowedTables))
		for i, t := range cfg.AllowedTables {
			placeholders[i] = "?"
			args = append(args, t)
		}
		query += ` AND c.TABLE_NAME IN (` + strings.Join(placeholders, ",") + `)`
	}
	query += ` ORDER BY c.TABLE_NAME ASC, c.ORDINAL_POSITION ASC LIMIT 1000`

	rows, err := tx.QueryContext(qCtx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("读取数据库表结构失败：%w", err)
	}
	defer rows.Close()

	byName := map[string]*TableSchema{}
	var order []string
	for rows.Next() {
		var tName, cName, dType string
		var nullable bool
		if err := rows.Scan(&tName, &cName, &dType, &nullable); err != nil {
			return nil, err
		}
		tb := byName[tName]
		if tb == nil {
			tb = &TableSchema{Schema: schema, Name: tName}
			byName[tName] = tb
			order = append(order, tName)
		}
		tb.Columns = append(tb.Columns, ColumnSchema{Name: cName, DataType: dType, Nullable: nullable})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(order)
	tables := make([]TableSchema, 0, len(order))
	for _, name := range order {
		tables = append(tables, *byName[name])
	}
	return &SchemaInfo{
		Dialect: cfg.Dialect,
		Schema:  schema,
		Tables:  tables,
	}, nil
}

func executeMySQLReadOnlyQuery(ctx context.Context, dsn string, cfg Config, rawQuery string) (*QueryResult, error) {
	mcfg, err := normalizeMySQLDSN(dsn, cfg.TimeoutSec)
	if err != nil {
		return nil, err
	}
	validateCfg := cfg
	if validateCfg.Schema == "" && mcfg.DBName != "" {
		validateCfg.Schema = mcfg.DBName
	}
	cleanQuery, err := ValidateQuery(rawQuery, validateCfg)
	if err != nil {
		return nil, err
	}

	db, conn, _, err := openMySQLConn(ctx, dsn, cfg.Schema, cfg.TimeoutSec)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = conn.Close()
		_ = db.Close()
	}()

	qCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()

	if cfg.Schema == "" && mcfg.DBName == "" && len(cfg.AllowedTables) > 0 {
		schema, serr := resolveMySQLSchema(qCtx, conn, cfg.Schema, mcfg.DBName)
		if serr != nil {
			return nil, serr
		}
		validateCfg.Schema = schema
		if cleanQuery, err = ValidateQuery(rawQuery, validateCfg); err != nil {
			return nil, err
		}
	}

	applyMySQLSessionTimeout(qCtx, conn, cfg.TimeoutSec)

	tx, err := conn.BeginTx(qCtx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	wrapped := fmt.Sprintf("SELECT * FROM (%s) AS _ng_sub LIMIT %d", cleanQuery, cfg.MaxRows+1)
	var args []any
	if cfg.RowScopeColumn != "" {
		wrapped = fmt.Sprintf("SELECT * FROM (%s) AS _ng_sub WHERE CAST(_ng_sub.`%s` AS CHAR) = ? LIMIT %d", cleanQuery, cfg.RowScopeColumn, cfg.MaxRows+1)
		args = []any{cfg.RowScopeValue}
	}

	start := time.Now()
	rows, err := tx.QueryContext(qCtx, wrapped, args...)
	if err != nil {
		return nil, fmt.Errorf("只读 SQL 执行失败：%w", err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	outRows := make([]map[string]any, 0)
	truncated := false
	for rows.Next() {
		if len(outRows) >= cfg.MaxRows {
			truncated = true
			break
		}
		rawVals := make([]any, len(cols))
		scanDest := make([]any, len(cols))
		for i := range rawVals {
			scanDest[i] = &rawVals[i]
		}
		if err := rows.Scan(scanDest...); err != nil {
			return nil, err
		}
		rec := make(map[string]any, len(cols))
		for i, col := range cols {
			rec[col] = normalizeSQLValue(rawVals[i])
		}
		outRows = append(outRows, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &QueryResult{
		Columns:    cols,
		Rows:       outRows,
		RowCount:   len(outRows),
		Truncated:  truncated,
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

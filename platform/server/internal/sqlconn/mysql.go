package sqlconn

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
)

const mysqlCtxDialNet = "sqlconn_dial"

type mysqlDialFuncKey struct{}

var (
	mysqlFlavorMu    sync.RWMutex
	mysqlFlavorCache = map[string]bool{}
)

func init() {
	mysql.RegisterDialContext(mysqlCtxDialNet, func(ctx context.Context, addr string) (net.Conn, error) {
		fn, ok := ctx.Value(mysqlDialFuncKey{}).(func(context.Context, string, string) (net.Conn, error))
		if !ok || fn == nil {
			return nil, errors.New("MySQL 受控拨号器缺少上下文")
		}
		return fn(ctx, "tcp", addr)
	})
}

func ParseMySQLDSN(raw string, timeoutSec int) (*mysql.Config, error) {
	return normalizeMySQLDSN(raw, timeoutSec)
}

func ExtractMySQLDBName(raw string) string {
	cfg, err := normalizeMySQLDSN(raw, DefaultTimeoutSec)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.DBName)
}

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
		host := u.Hostname()
		if host == "" {
			return nil, errors.New("MySQL DSN 缺少主机地址")
		}
		port := u.Port()
		if port == "" {
			port = "3306"
		}
		cfg = mysql.NewConfig()
		cfg.Net = "tcp"
		cfg.Addr = net.JoinHostPort(host, port)
		if u.User != nil {
			cfg.User = u.User.Username()
			cfg.Passwd, _ = u.User.Password()
		}
		cfg.DBName = strings.Trim(u.Path, "/")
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
			default:
				return nil, fmt.Errorf("不支持的 MySQL sslmode 值：%q", sslMode)
			}
		}
		if collation := strings.TrimSpace(q.Get("collation")); collation != "" {
			cfg.Collation = collation
		}
		if locVal := strings.TrimSpace(q.Get("loc")); locVal != "" {
			loc, lerr := time.LoadLocation(locVal)
			if lerr != nil {
				return nil, fmt.Errorf("不支持的 MySQL loc 时区：%q", locVal)
			}
			cfg.Loc = loc
		}
	} else {
		var err error
		cfg, err = mysql.ParseDSN(trimmed)
		if err != nil {
			return nil, errors.New("MySQL DSN 格式不合法")
		}
	}

	if cfg.Net == "" {
		cfg.Net = "tcp"
	}
	switch strings.ToLower(cfg.Net) {
	case "tcp", "tcp4", "tcp6":
		cfg.Net = "tcp"
	default:
		return nil, fmt.Errorf("MySQL 只读连接仅支持 TCP 网络（不允许 %q）", cfg.Net)
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return nil, errors.New("MySQL DSN 缺少有效的主机与端口地址")
	}
	cfg.ServerPubKey = ""
	switch cfg.TLSConfig {
	case "", "false", "true", "skip-verify", "preferred":
	default:
		return nil, fmt.Errorf("不支持的 MySQL tls 配置值：%q", cfg.TLSConfig)
	}

	timeout := time.Duration(timeoutSec) * time.Second
	cfg.Params = nil
	cfg.MultiStatements = false
	cfg.AllowAllFiles = false
	cfg.InterpolateParams = false
	cfg.RejectReadOnly = false
	cfg.AllowCleartextPasswords = false
	cfg.AllowOldPasswords = false
	cfg.ParseTime = true
	cfg.Timeout = timeout
	cfg.ReadTimeout = timeout
	cfg.WriteTimeout = timeout
	return cfg, nil
}

func openMySQLConn(ctx context.Context, mcfg *mysql.Config, schema string, timeoutSec int, dialFunc func(context.Context, string, string) (net.Conn, error)) (*sql.DB, *sql.Conn, error) {
	connCfg := mcfg.Clone()
	if s := strings.TrimSpace(schema); s != "" {
		connCfg.DBName = s
	}
	if dialFunc != nil {
		connCfg.Net = mysqlCtxDialNet
	}
	connector, err := mysql.NewConnector(connCfg)
	if err != nil {
		return nil, nil, fmt.Errorf("初始化 MySQL 只读连接失败：%w", err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)

	cCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()
	if dialFunc != nil {
		cCtx = context.WithValue(cCtx, mysqlDialFuncKey{}, dialFunc)
	}
	conn, err := db.Conn(cCtx)
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("连接 MySQL 只读数据库失败：%w", err)
	}
	return db, conn, nil
}

func cachedMySQLFlavor(addr string) (isMaria bool, ok bool) {
	mysqlFlavorMu.RLock()
	isMaria, ok = mysqlFlavorCache[addr]
	mysqlFlavorMu.RUnlock()
	return isMaria, ok
}

func setMySQLFlavorCache(addr string, isMaria bool) {
	mysqlFlavorMu.Lock()
	if len(mysqlFlavorCache) >= 256 {
		clear(mysqlFlavorCache)
	}
	mysqlFlavorCache[addr] = isMaria
	mysqlFlavorMu.Unlock()
}

func deleteMySQLFlavorCache(addr string) {
	mysqlFlavorMu.Lock()
	delete(mysqlFlavorCache, addr)
	mysqlFlavorMu.Unlock()
}

func execMySQLTimeoutStmt(ctx context.Context, conn *sql.Conn, isMaria bool, timeoutSec int) error {
	if isMaria {
		_, err := conn.ExecContext(ctx, fmt.Sprintf("SET SESSION max_statement_time = %d", timeoutSec))
		return err
	}
	_, err := conn.ExecContext(ctx, fmt.Sprintf("SET SESSION max_execution_time = %d", timeoutSec*1000))
	return err
}

func applyMySQLSessionTimeout(ctx context.Context, conn *sql.Conn, addr string, timeoutSec int) {
	if isMaria, ok := cachedMySQLFlavor(addr); ok {
		if err := execMySQLTimeoutStmt(ctx, conn, isMaria, timeoutSec); err == nil {
			return
		}
		deleteMySQLFlavorCache(addr)
	}
	var ver string
	isMaria := false
	if err := conn.QueryRowContext(ctx, "SELECT VERSION()").Scan(&ver); err == nil {
		isMaria = strings.Contains(strings.ToLower(ver), "mariadb")
		setMySQLFlavorCache(addr, isMaria)
	}
	_ = execMySQLTimeoutStmt(ctx, conn, isMaria, timeoutSec)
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
	if !ValidateSchemaIdentifier(DialectMySQL, schema) {
		return "", fmt.Errorf("非法的 schema 名称：%q", schema)
	}
	return schema, nil
}

func introspectMySQLSchema(ctx context.Context, dsn string, cfg Config) (*SchemaInfo, error) {
	mcfg, err := normalizeMySQLDSN(dsn, cfg.TimeoutSec)
	if err != nil {
		return nil, err
	}
	db, conn, err := openMySQLConn(ctx, mcfg, cfg.Schema, cfg.TimeoutSec, cfg.DialFunc)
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
	applyMySQLSessionTimeout(qCtx, conn, mcfg.Addr, cfg.TimeoutSec)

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

func normalizeMySQLValue(v any, ct *sql.ColumnType) any {
	dbType := ""
	if ct != nil {
		dbType = strings.ToUpper(ct.DatabaseTypeName())
	}
	switch x := v.(type) {
	case nil:
		return nil
	case time.Time:
		switch dbType {
		case "DATE":
			return x.Format("2006-01-02")
		case "DATETIME":
			return x.Format("2006-01-02 15:04:05.999999")
		default:
			return x.UTC().Format(time.RFC3339)
		}
	case []byte:
		switch dbType {
		case "BINARY", "VARBINARY", "BLOB", "TINYBLOB", "MEDIUMBLOB", "LONGBLOB", "BIT", "GEOMETRY":
			return "0x" + hex.EncodeToString(x)
		case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "INTEGER", "BIGINT", "YEAR":
			if n, err := strconv.ParseInt(string(x), 10, 64); err == nil {
				return n
			}
			return string(x)
		case "UNSIGNED TINYINT", "UNSIGNED SMALLINT", "UNSIGNED MEDIUMINT", "UNSIGNED INT", "UNSIGNED BIGINT":
			if u, err := strconv.ParseUint(string(x), 10, 64); err == nil {
				return u
			}
			return string(x)
		case "FLOAT", "DOUBLE":
			if f, err := strconv.ParseFloat(string(x), 64); err == nil {
				return f
			}
			return string(x)
		default:
			return string(x)
		}
	default:
		return x
	}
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

	var (
		cleanQuery string
		tokens     []sqlToken
		spans      []baseTableSpan
	)
	if validateCfg.Schema != "" {
		cleanQuery, tokens, spans, err = validateAndExtractTables(rawQuery, validateCfg)
		if err != nil {
			return nil, err
		}
	} else {
		if _, err := ValidateReadOnlySQLForDialect(rawQuery, DialectMySQL); err != nil {
			return nil, err
		}
	}

	db, conn, err := openMySQLConn(ctx, mcfg, validateCfg.Schema, cfg.TimeoutSec, cfg.DialFunc)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = conn.Close()
		_ = db.Close()
	}()

	qCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()

	if validateCfg.Schema == "" {
		schema, serr := resolveMySQLSchema(qCtx, conn, cfg.Schema, mcfg.DBName)
		if serr != nil {
			return nil, serr
		}
		validateCfg.Schema = schema
		cleanQuery, tokens, spans, err = validateAndExtractTables(rawQuery, validateCfg)
		if err != nil {
			return nil, err
		}
	}

	applyMySQLSessionTimeout(qCtx, conn, mcfg.Addr, cfg.TimeoutSec)

	tx, err := conn.BeginTx(qCtx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	rewritten, scopeCount := rewriteQuery(cleanQuery, tokens, spans, validateCfg)
	wrapped := applyMaxRowsLimit(rewritten, DialectMySQL, cfg.MaxRows+1)
	var args []any
	if scopeCount > 0 {
		args = make([]any, scopeCount)
		for i := range args {
			args[i] = cfg.RowScopeValue
		}
	}

	start := time.Now()
	rows, err := tx.QueryContext(qCtx, wrapped, args...)
	if err != nil {
		return nil, fmt.Errorf("只读 SQL 执行失败：%w", err)
	}
	defer rows.Close()

	rawCols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	cols := dedupeColumnNames(rawCols)
	colTypes, _ := rows.ColumnTypes()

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
			var ct *sql.ColumnType
			if i < len(colTypes) {
				ct = colTypes[i]
			}
			rec[col] = normalizeMySQLValue(rawVals[i], ct)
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

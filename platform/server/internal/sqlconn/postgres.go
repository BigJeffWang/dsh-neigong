package sqlconn

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	pgOIDBytea     = 17
	pgOIDDate      = 1082
	pgOIDTimestamp = 1114
)

var allowedPGConnKeys = []string{
	"host",
	"port",
	"user",
	"password",
	"dbname",
	"database",
	"sslmode",
	"ssl",
	"connect_timeout",
	"application_name",
	"timezone",
	"TimeZone",
	"client_encoding",
	"target_session_attrs",
	"channel_binding",
}

func isInvalidPGHost(h string) bool {
	h = strings.TrimSpace(h)
	if h == "" {
		return true
	}
	if strings.HasPrefix(h, "/") || strings.HasPrefix(h, "@") || strings.HasPrefix(h, `\`) || filepath.IsAbs(h) {
		return true
	}
	if len(h) >= 2 && ((h[0] >= 'a' && h[0] <= 'z') || (h[0] >= 'A' && h[0] <= 'Z')) && h[1] == ':' {
		return true
	}
	return false
}

func hasExplicitKVHost(dsn string) bool {
	i := 0
	n := len(dsn)
	for i < n {
		for i < n && (dsn[i] == ' ' || dsn[i] == '\t' || dsn[i] == '\r' || dsn[i] == '\n') {
			i++
		}
		if i >= n {
			break
		}
		kStart := i
		for i < n && dsn[i] != '=' && dsn[i] != ' ' && dsn[i] != '\t' && dsn[i] != '\r' && dsn[i] != '\n' {
			i++
		}
		key := strings.ToLower(dsn[kStart:i])
		for i < n && (dsn[i] == ' ' || dsn[i] == '\t') {
			i++
		}
		if i >= n || dsn[i] != '=' {
			return false
		}
		i++
		for i < n && (dsn[i] == ' ' || dsn[i] == '\t') {
			i++
		}
		var val string
		if i < n && dsn[i] == '\'' {
			i++
			var sb strings.Builder
			for i < n {
				if dsn[i] == '\\' && i+1 < n {
					i++
					sb.WriteByte(dsn[i])
					i++
					continue
				}
				if dsn[i] == '\'' {
					i++
					break
				}
				sb.WriteByte(dsn[i])
				i++
			}
			val = sb.String()
		} else {
			vStart := i
			for i < n && dsn[i] != ' ' && dsn[i] != '\t' && dsn[i] != '\r' && dsn[i] != '\n' {
				i++
			}
			val = dsn[vStart:i]
		}
		if key == "host" && strings.TrimSpace(val) != "" {
			return true
		}
	}
	return false
}

func parsePostgresConfig(dsn string, timeoutSec int, dialFunc func(context.Context, string, string) (net.Conn, error)) (*pgx.ConnConfig, error) {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return nil, errors.New("未配置数据库连接 DSN")
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return nil, errors.New("PostgreSQL DSN 格式不合法")
		}
		if strings.TrimSpace(u.Hostname()) == "" {
			return nil, errors.New("PostgreSQL 只读连接必须指定 TCP 主机地址")
		}
	} else if !hasExplicitKVHost(trimmed) {
		return nil, errors.New("PostgreSQL 只读连接必须显式指定 host 地址")
	}

	pgCfg, err := pgx.ParseConfigWithOptions(trimmed, pgx.ParseConfigOptions{
		ParseConfigOptions: pgconn.ParseConfigOptions{
			ConnStringAllowedKeys: allowedPGConnKeys,
		},
	})
	if err != nil {
		return nil, errors.New("PostgreSQL DSN 格式不合法或包含不支持的连接参数")
	}
	if isInvalidPGHost(pgCfg.Host) {
		return nil, errors.New("PostgreSQL 只读连接仅支持 TCP 主机地址，不支持 Unix 套接字或空主机")
	}
	for _, fb := range pgCfg.Fallbacks {
		if fb == nil || isInvalidPGHost(fb.Host) {
			return nil, errors.New("PostgreSQL 只读连接仅支持 TCP 主机地址，不支持 Unix 套接字或空主机")
		}
	}
	pgCfg.ConnectTimeout = time.Duration(timeoutSec) * time.Second
	baseDialer := &net.Dialer{Timeout: time.Duration(timeoutSec) * time.Second}
	pgCfg.DialFunc = func(dCtx context.Context, network, addr string) (net.Conn, error) {
		if network != "tcp" && network != "tcp4" && network != "tcp6" {
			return nil, fmt.Errorf("PostgreSQL 只读连接仅支持 TCP 网络（不允许 %q）", network)
		}
		if dialFunc != nil {
			return dialFunc(dCtx, network, addr)
		}
		return baseDialer.DialContext(dCtx, network, addr)
	}
	return pgCfg, nil
}

func openReadOnlyConn(ctx context.Context, dsn string, cfg Config) (*pgx.Conn, error) {
	pgCfg, err := parsePostgresConfig(dsn, cfg.TimeoutSec, cfg.DialFunc)
	if err != nil {
		return nil, err
	}
	cCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(cCtx, pgCfg)
	if err != nil {
		return nil, fmt.Errorf("连接只读数据库失败：%w", err)
	}
	return conn, nil
}

func introspectPostgresSchema(ctx context.Context, dsn string, cfg Config) (*SchemaInfo, error) {
	conn, err := openReadOnlyConn(ctx, dsn, cfg)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()

	qCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()
	tx, err := conn.BeginTx(qCtx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(qCtx, fmt.Sprintf("SET LOCAL statement_timeout = '%dms'", cfg.TimeoutSec*1000)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(qCtx, "SET LOCAL standard_conforming_strings = on"); err != nil {
		return nil, err
	}

	query := `
		SELECT c.table_name, c.column_name, c.data_type, (c.is_nullable = 'YES') AS nullable
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = $1
		  AND t.table_type IN ('BASE TABLE', 'VIEW')
	`
	args := []any{cfg.Schema}
	if len(cfg.AllowedTables) > 0 {
		query += ` AND c.table_name = ANY($2)`
		args = append(args, cfg.AllowedTables)
	}
	query += ` ORDER BY c.table_name ASC, c.ordinal_position ASC LIMIT 1000`

	rows, err := tx.Query(qCtx, query, args...)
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
			tb = &TableSchema{Schema: cfg.Schema, Name: tName}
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
		Schema:  cfg.Schema,
		Tables:  tables,
	}, nil
}

func normalizePostgresValue(v any, oid uint32) any {
	switch x := v.(type) {
	case nil:
		return nil
	case time.Time:
		switch oid {
		case pgOIDDate:
			return x.Format("2006-01-02")
		case pgOIDTimestamp:
			return x.Format("2006-01-02 15:04:05.999999")
		default:
			return x.UTC().Format(time.RFC3339)
		}
	case []byte:
		if oid == pgOIDBytea {
			return "0x" + hex.EncodeToString(x)
		}
		return string(x)
	default:
		return x
	}
}

func executePostgresReadOnlyQuery(ctx context.Context, dsn string, cfg Config, rawQuery string) (*QueryResult, error) {
	cleanQuery, tokens, spans, err := validateAndExtractTables(rawQuery, cfg)
	if err != nil {
		return nil, err
	}
	rewritten, scopeCount := rewriteQuery(cleanQuery, tokens, spans, cfg)

	conn, err := openReadOnlyConn(ctx, dsn, cfg)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()

	qCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()
	tx, err := conn.BeginTx(qCtx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(qCtx, fmt.Sprintf("SET LOCAL statement_timeout = '%dms'", cfg.TimeoutSec*1000)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(qCtx, "SET LOCAL standard_conforming_strings = on"); err != nil {
		return nil, err
	}
	if cfg.Schema != "" {
		if _, err := tx.Exec(qCtx, fmt.Sprintf(`SET LOCAL search_path = "%s"`, cfg.Schema)); err != nil {
			return nil, err
		}
	}

	wrapped := applyMaxRowsLimit(rewritten, DialectPostgres, cfg.MaxRows+1)
	var args []any
	if scopeCount > 0 {
		args = []any{cfg.RowScopeValue}
	}

	start := time.Now()
	rows, err := tx.Query(qCtx, wrapped, args...)
	if err != nil {
		return nil, fmt.Errorf("只读 SQL 执行失败：%w", err)
	}
	defer rows.Close()

	fds := rows.FieldDescriptions()
	rawCols := make([]string, len(fds))
	for i, fd := range fds {
		rawCols[i] = string(fd.Name)
	}
	cols := dedupeColumnNames(rawCols)

	outRows := make([]map[string]any, 0)
	truncated := false
	for rows.Next() {
		if len(outRows) >= cfg.MaxRows {
			truncated = true
			break
		}
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		rec := make(map[string]any, len(cols))
		for i, col := range cols {
			if i < len(vals) {
				rec[col] = normalizePostgresValue(vals[i], fds[i].DataTypeOID)
			}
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

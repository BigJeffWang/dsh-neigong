package sqlconn

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	pgOIDBytea     = 17
	pgOIDDate      = 1082
	pgOIDTimestamp = 1114
)

func openReadOnlyConn(ctx context.Context, dsn string, timeoutSec int) (*pgx.Conn, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("未配置数据库连接 DSN")
	}
	cCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()
	conn, err := pgx.Connect(cCtx, dsn)
	if err != nil {
		return nil, fmt.Errorf("连接只读数据库失败：%w", err)
	}
	return conn, nil
}

func introspectPostgresSchema(ctx context.Context, dsn string, cfg Config) (*SchemaInfo, error) {
	conn, err := openReadOnlyConn(ctx, dsn, cfg.TimeoutSec)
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
	cleanQuery, spans, err := validateAndExtractTables(rawQuery, cfg)
	if err != nil {
		return nil, err
	}
	rewritten, scopeCount := rewriteQueryWithRowScope(cleanQuery, spans, DialectPostgres, cfg.RowScopeColumn)

	conn, err := openReadOnlyConn(ctx, dsn, cfg.TimeoutSec)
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

	wrapped := fmt.Sprintf("SELECT * FROM (%s) AS _ng_sub LIMIT %d", rewritten, cfg.MaxRows+1)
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
	cols := make([]string, len(fds))
	for i, fd := range fds {
		cols[i] = string(fd.Name)
	}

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

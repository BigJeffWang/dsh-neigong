package sqlconn

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

const (
	DefaultMaxRows    = 200
	HardMaxRows       = 1000
	DefaultTimeoutSec = 15
	HardMaxTimeoutSec = 60

	DialectPostgres = "postgres"
	DialectMySQL    = "mysql"
)

var identRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

var forbiddenSQLKeywords = map[string]bool{
	"INSERT":              true,
	"UPDATE":              true,
	"DELETE":              true,
	"MERGE":               true,
	"REPLACE":             true,
	"DROP":                true,
	"ALTER":               true,
	"TRUNCATE":            true,
	"CREATE":              true,
	"RENAME":              true,
	"GRANT":               true,
	"REVOKE":              true,
	"COPY":                true,
	"LOAD":                true,
	"OUTFILE":             true,
	"DUMPFILE":            true,
	"HANDLER":             true,
	"EXECUTE":             true,
	"EXEC":                true,
	"PREPARE":             true,
	"DEALLOCATE":          true,
	"CALL":                true,
	"DO":                  true,
	"SET":                 true,
	"RESET":               true,
	"LOCK":                true,
	"UNLOCK":              true,
	"VACUUM":              true,
	"ANALYZE":             true,
	"OPTIMIZE":            true,
	"REPAIR":              true,
	"CHECK":               true,
	"CHECKSUM":            true,
	"CLUSTER":             true,
	"REINDEX":             true,
	"FLUSH":               true,
	"PURGE":               true,
	"KILL":                true,
	"SHUTDOWN":            true,
	"INSTALL":             true,
	"UNINSTALL":           true,
	"COMMENT":             true,
	"INTO":                true,
	"FOR":                 true,
	"PG_SLEEP":            true,
	"PG_READ_FILE":        true,
	"PG_READ_BINARY_FILE": true,
	"PG_LS_DIR":           true,
	"PG_STAT_FILE":        true,
	"LO_IMPORT":           true,
	"LO_EXPORT":           true,
	"DBLINK":              true,
	"DBLINK_EXEC":         true,
	"SLEEP":               true,
	"BENCHMARK":           true,
	"LOAD_FILE":           true,
	"GET_LOCK":            true,
	"RELEASE_LOCK":        true,
	"RELEASE_ALL_LOCKS":   true,
	"IS_FREE_LOCK":        true,
	"IS_USED_LOCK":        true,
	"SYS_EXEC":            true,
	"SYS_EVAL":            true,
}

var fromClauseFuncNames = map[string]bool{
	"EXTRACT":   true,
	"TRIM":      true,
	"SUBSTRING": true,
	"OVERLAY":   true,
}

var sqlClauseStopWords = map[string]bool{
	"WHERE":     true,
	"JOIN":      true,
	"INNER":     true,
	"LEFT":      true,
	"RIGHT":     true,
	"FULL":      true,
	"CROSS":     true,
	"NATURAL":   true,
	"OUTER":         true,
	"STRAIGHT_JOIN": true,
	"ON":            true,
	"USING":     true,
	"GROUP":     true,
	"HAVING":    true,
	"ORDER":     true,
	"LIMIT":     true,
	"OFFSET":    true,
	"UNION":     true,
	"INTERSECT": true,
	"EXCEPT":    true,
	"WINDOW":    true,
	"FETCH":     true,
	"INTO":      true,
	"VALUES":    true,
	"FOR":       true,
	"AS":        true,
	"FROM":      true,
	"SELECT":    true,
	"WITH":      true,
	"USE":       true,
	"FORCE":     true,
	"IGNORE":    true,
}

type Config struct {
	Dialect        string
	Schema         string
	AllowedTables  []string
	MaxRows        int
	TimeoutSec     int
	RowScopeColumn string
	RowScopeValue  string
}

type ColumnSchema struct {
	Name     string `json:"name"`
	DataType string `json:"data_type"`
	Nullable bool   `json:"nullable"`
}

type TableSchema struct {
	Schema  string         `json:"schema"`
	Name    string         `json:"name"`
	Columns []ColumnSchema `json:"columns"`
}

type SchemaInfo struct {
	Dialect string        `json:"dialect"`
	Schema  string        `json:"schema"`
	Tables  []TableSchema `json:"tables"`
}

type QueryResult struct {
	Columns    []string         `json:"columns"`
	Rows       []map[string]any `json:"rows"`
	RowCount   int              `json:"row_count"`
	Truncated  bool             `json:"truncated"`
	DurationMs int64            `json:"duration_ms"`
}

type tokenKind int

const (
	tokWord tokenKind = iota
	tokQuotedIdent
	tokString
	tokNumber
	tokLParen
	tokRParen
	tokComma
	tokDot
	tokOther
)

type sqlToken struct {
	kind  tokenKind
	raw   string
	upper string
}

func ValidateIdentifier(s string) bool {
	return identRe.MatchString(s)
}

func NormalizeDialect(dialect string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(dialect))
	if d == "" || d == DialectPostgres {
		return DialectPostgres, nil
	}
	if d == DialectMySQL {
		return DialectMySQL, nil
	}
	return "", fmt.Errorf("当前仅支持 postgres 或 mysql 只读连接（收到 %q）", dialect)
}

func normalizeConfig(cfg Config) (Config, error) {
	d, err := NormalizeDialect(cfg.Dialect)
	if err != nil {
		return cfg, err
	}
	cfg.Dialect = d
	cfg.Schema = strings.TrimSpace(cfg.Schema)
	if cfg.Dialect == DialectPostgres && cfg.Schema == "" {
		cfg.Schema = "public"
	}
	if cfg.Schema != "" && !ValidateIdentifier(cfg.Schema) {
		return cfg, fmt.Errorf("非法的 schema 名称：%q", cfg.Schema)
	}
	cleanedTables := make([]string, 0, len(cfg.AllowedTables))
	for _, tbl := range cfg.AllowedTables {
		t := strings.TrimSpace(tbl)
		if t == "" {
			continue
		}
		if !ValidateIdentifier(t) {
			return cfg, fmt.Errorf("非法的表名白名单项：%q", tbl)
		}
		cleanedTables = append(cleanedTables, t)
	}
	cfg.AllowedTables = cleanedTables
	if cfg.RowScopeColumn != "" && !ValidateIdentifier(cfg.RowScopeColumn) {
		return cfg, fmt.Errorf("非法的行级隔离列名：%q", cfg.RowScopeColumn)
	}
	if cfg.MaxRows <= 0 {
		cfg.MaxRows = DefaultMaxRows
	}
	if cfg.MaxRows > HardMaxRows {
		cfg.MaxRows = HardMaxRows
	}
	if cfg.TimeoutSec <= 0 {
		cfg.TimeoutSec = DefaultTimeoutSec
	}
	if cfg.TimeoutSec > HardMaxTimeoutSec {
		cfg.TimeoutSec = HardMaxTimeoutSec
	}
	return cfg, nil
}

func ValidateReadOnlySQL(query string) (string, error) {
	cleaned, _, err := scanReadOnlySQL(query, DialectPostgres)
	return cleaned, err
}

func ValidateReadOnlySQLForDialect(query string, dialect string) (string, error) {
	d, err := NormalizeDialect(dialect)
	if err != nil {
		return "", err
	}
	cleaned, _, err := scanReadOnlySQL(query, d)
	return cleaned, err
}

func ValidateQuery(query string, rawCfg Config) (string, error) {
	cfg, err := normalizeConfig(rawCfg)
	if err != nil {
		return "", err
	}
	cleaned, tokens, err := scanReadOnlySQL(query, cfg.Dialect)
	if err != nil {
		return "", err
	}
	if len(cfg.AllowedTables) > 0 {
		if err := validateAllowedTables(tokens, cfg.Schema, cfg.AllowedTables); err != nil {
			return "", err
		}
	}
	return cleaned, nil
}

func scanReadOnlySQL(query string, dialect string) (string, []sqlToken, error) {
	if strings.TrimSpace(query) == "" {
		return "", nil, errors.New("SQL 查询语句不能为空")
	}
	if len(query) > 32<<10 {
		return "", nil, errors.New("SQL 查询语句过长（上限 32 KB）")
	}

	var (
		cleaned       strings.Builder
		tokens        []sqlToken
		semicolonSeen bool
		nonSpaceAfter bool
	)

	n := len(query)
	for i := 0; i < n; i++ {
		ch := query[i]
		if ch == '\x00' {
			return "", nil, errors.New("SQL 包含非法空字节")
		}

		if ch == '-' && i+1 < n && query[i+1] == '-' {
			for i < n && query[i] != '\n' {
				i++
			}
			cleaned.WriteByte(' ')
			continue
		}

		if dialect == DialectMySQL && ch == '#' {
			for i < n && query[i] != '\n' {
				i++
			}
			cleaned.WriteByte(' ')
			continue
		}

		if ch == '/' && i+1 < n && query[i+1] == '*' {
			if i+2 < n && query[i+2] == '!' {
				return "", nil, errors.New("出于安全隔离策略，只读 SQL 不允许使用可执行条件注释 /*!")
			}
			closed := false
			for i += 2; i+1 < n; i++ {
				if query[i] == '*' && query[i+1] == '/' {
					i++
					closed = true
					break
				}
			}
			if !closed {
				return "", nil, errors.New("SQL 块注释未闭合")
			}
			cleaned.WriteByte(' ')
			continue
		}

		if unicode.IsSpace(rune(ch)) {
			cleaned.WriteByte(ch)
			continue
		}

		if semicolonSeen {
			nonSpaceAfter = true
		}

		if ch == '$' {
			return "", nil, errors.New("出于安全隔离策略，只读 SQL 不允许使用 $ 符号/美元符块")
		}
		if dialect == DialectMySQL && ch == '@' {
			return "", nil, errors.New("出于安全隔离策略，MySQL 只读 SQL 不允许使用 @ 变量")
		}

		if ch == '\'' {
			cleaned.WriteByte(ch)
			closed := false
			for i++; i < n; i++ {
				c := query[i]
				if c == '\x00' {
					return "", nil, errors.New("SQL 包含非法空字节")
				}
				cleaned.WriteByte(c)
				if dialect == DialectMySQL && c == '\\' {
					if i+1 < n {
						i++
						cleaned.WriteByte(query[i])
					}
					continue
				}
				if c == '\'' {
					if i+1 < n && query[i+1] == '\'' {
						i++
						cleaned.WriteByte(query[i])
						continue
					}
					closed = true
					break
				}
			}
			if !closed {
				return "", nil, errors.New("SQL 引号未闭合")
			}
			tokens = append(tokens, sqlToken{kind: tokString})
			continue
		}

		if ch == '"' || ch == '`' {
			quote := ch
			cleaned.WriteByte(ch)
			var buf strings.Builder
			closed := false
			for i++; i < n; i++ {
				c := query[i]
				if c == '\x00' {
					return "", nil, errors.New("SQL 包含非法空字节")
				}
				cleaned.WriteByte(c)
				if c == quote {
					if i+1 < n && query[i+1] == quote {
						i++
						cleaned.WriteByte(query[i])
						buf.WriteByte(quote)
						continue
					}
					closed = true
					break
				}
				buf.WriteByte(c)
			}
			if !closed {
				return "", nil, errors.New("SQL 引号未闭合")
			}
			raw := buf.String()
			tokens = append(tokens, sqlToken{kind: tokQuotedIdent, raw: raw, upper: strings.ToUpper(raw)})
			continue
		}

		if ch == ';' {
			if semicolonSeen {
				return "", nil, errors.New("只读 SQL 禁止多语句堆叠（分号分隔）")
			}
			semicolonSeen = true
			continue
		}

		cleaned.WriteByte(ch)
		switch ch {
		case '(':
			tokens = append(tokens, sqlToken{kind: tokLParen, raw: "("})
		case ')':
			tokens = append(tokens, sqlToken{kind: tokRParen, raw: ")"})
		case ',':
			tokens = append(tokens, sqlToken{kind: tokComma, raw: ","})
		case '.':
			tokens = append(tokens, sqlToken{kind: tokDot, raw: "."})
		default:
			if isIdentStart(ch) {
				start := i
				for i+1 < n && isIdentPart(query[i+1]) {
					i++
					cleaned.WriteByte(query[i])
				}
				raw := query[start : i+1]
				tokens = append(tokens, sqlToken{kind: tokWord, raw: raw, upper: strings.ToUpper(raw)})
			} else if ch >= '0' && ch <= '9' {
				start := i
				for i+1 < n && query[i+1] >= '0' && query[i+1] <= '9' {
					i++
					cleaned.WriteByte(query[i])
				}
				tokens = append(tokens, sqlToken{kind: tokNumber, raw: query[start : i+1]})
			} else {
				tokens = append(tokens, sqlToken{kind: tokOther, raw: string(ch)})
			}
		}
	}

	if nonSpaceAfter {
		return "", nil, errors.New("只读 SQL 禁止分号后拼接多条语句")
	}
	if len(tokens) == 0 {
		return "", nil, errors.New("SQL 查询语句为空")
	}
	if tokens[0].kind != tokWord || (tokens[0].upper != "SELECT" && tokens[0].upper != "WITH") {
		return "", nil, fmt.Errorf("只读 SQL 仅允许 SELECT / WITH 查询（不允许 %s）", tokens[0].raw)
	}
	for i, tok := range tokens {
		if tok.kind == tokWord && forbiddenSQLKeywords[tok.upper] {
			return "", nil, fmt.Errorf("只读 SQL 禁止使用关键字：%s", tok.upper)
		}
		if tok.kind == tokQuotedIdent && forbiddenSQLKeywords[tok.upper] && i+1 < len(tokens) && tokens[i+1].kind == tokLParen {
			return "", nil, fmt.Errorf("只读 SQL 禁止调用函数：%s", tok.upper)
		}
	}
	return strings.TrimSpace(cleaned.String()), tokens, nil
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func validateAllowedTables(tokens []sqlToken, targetSchema string, allowedTables []string) error {
	allowedSet := make(map[string]bool, len(allowedTables))
	for _, t := range allowedTables {
		allowedSet[strings.ToLower(strings.TrimSpace(t))] = true
	}
	return validateTokenSliceTables(tokens, strings.ToLower(strings.TrimSpace(targetSchema)), allowedSet, map[string]bool{})
}

func findMatchingParen(tokens []sqlToken, openIdx int) (int, error) {
	depth := 0
	for i := openIdx; i < len(tokens); i++ {
		if tokens[i].kind == tokLParen {
			depth++
		} else if tokens[i].kind == tokRParen {
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return -1, errors.New("SQL 括号未闭合")
}

func cloneStringSet(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func isTableIdentToken(tok sqlToken) bool {
	return tok.kind == tokWord || tok.kind == tokQuotedIdent
}

func validateTokenSliceTables(tokens []sqlToken, targetSchema string, allowedSet map[string]bool, inheritedCTEs map[string]bool) error {
	cteNames := cloneStringSet(inheritedCTEs)
	parenStack := make([]bool, 0, 8) // true when inside EXTRACT/TRIM/SUBSTRING/OVERLAY parens

	parseTableRef := func(start int) (int, error) {
		i := start
		for i < len(tokens) && tokens[i].kind == tokWord && (tokens[i].upper == "ONLY" || tokens[i].upper == "LATERAL") {
			i++
		}
		if i >= len(tokens) {
			return i, errors.New("FROM/JOIN 缺少表名")
		}
		if tokens[i].kind == tokLParen {
			closeIdx, err := findMatchingParen(tokens, i)
			if err != nil {
				return i, err
			}
			if err := validateTokenSliceTables(tokens[i+1:closeIdx], targetSchema, allowedSet, cteNames); err != nil {
				return i, err
			}
			i = closeIdx + 1
		} else {
			if !isTableIdentToken(tokens[i]) {
				return i, fmt.Errorf("无法解析表名：%q", tokens[i].raw)
			}
			p1 := tokens[i].raw
			i++
			var schemaPart, tablePart string
			if i < len(tokens) && tokens[i].kind == tokDot {
				i++
				if i >= len(tokens) || !isTableIdentToken(tokens[i]) {
					return i, fmt.Errorf("无法解析限定表名：%q", p1)
				}
				p2 := tokens[i].raw
				i++
				if i < len(tokens) && tokens[i].kind == tokDot {
					return i, fmt.Errorf("白名单模式下禁止跨目录三段表名引用：%s.%s", p1, p2)
				}
				schemaPart = strings.ToLower(p1)
				tablePart = strings.ToLower(p2)
			} else {
				tablePart = strings.ToLower(p1)
			}
			if i < len(tokens) && tokens[i].kind == tokLParen {
				ref := tablePart
				if schemaPart != "" {
					ref = schemaPart + "." + tablePart
				}
				return i, fmt.Errorf("白名单模式下禁止调用表函数：%s", ref)
			}
			if schemaPart != "" {
				if targetSchema == "" || schemaPart != targetSchema {
					return i, fmt.Errorf("禁止访问未授权 Schema %q 中的表 %q", schemaPart, tablePart)
				}
				if !allowedSet[tablePart] {
					return i, fmt.Errorf("表 %q 不在允许查询的白名单中", tablePart)
				}
			} else if !cteNames[tablePart] && !allowedSet[tablePart] {
				return i, fmt.Errorf("表 %q 不在允许查询的白名单中", tablePart)
			}
		}

		// Skip optional alias: [AS] alias [(col1, col2)]
		if i < len(tokens) && tokens[i].kind == tokWord && tokens[i].upper == "AS" {
			i++
			if i < len(tokens) && isTableIdentToken(tokens[i]) {
				i++
			}
		} else if i < len(tokens) && isTableIdentToken(tokens[i]) {
			if tokens[i].kind == tokQuotedIdent || !sqlClauseStopWords[tokens[i].upper] {
				i++
			}
		}
		if i < len(tokens) && tokens[i].kind == tokLParen {
			if closeIdx, err := findMatchingParen(tokens, i); err == nil {
				i = closeIdx + 1
			}
		}
		// Skip optional MySQL index hints: USE/FORCE/IGNORE INDEX|KEY (...)
		for i+2 < len(tokens) && tokens[i].kind == tokWord &&
			(tokens[i].upper == "USE" || tokens[i].upper == "FORCE" || tokens[i].upper == "IGNORE") &&
			tokens[i+1].kind == tokWord && (tokens[i+1].upper == "INDEX" || tokens[i+1].upper == "KEY") {
			i += 2
			if i < len(tokens) && tokens[i].kind == tokWord && (tokens[i].upper == "FOR") {
				i++
				if i < len(tokens) && tokens[i].kind == tokWord {
					i++
				}
			}
			if i < len(tokens) && tokens[i].kind == tokLParen {
				if closeIdx, err := findMatchingParen(tokens, i); err == nil {
					i = closeIdx + 1
				}
			}
		}
		return i, nil
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]

		if tok.kind == tokLParen {
			isFromFunc := i > 0 && tokens[i-1].kind == tokWord && fromClauseFuncNames[tokens[i-1].upper]
			parenStack = append(parenStack, isFromFunc)
			continue
		}
		if tok.kind == tokRParen {
			if len(parenStack) > 0 {
				parenStack = parenStack[:len(parenStack)-1]
			}
			continue
		}

		if tok.kind == tokWord && tok.upper == "WITH" && (i == 0 || tokens[i-1].kind == tokLParen) {
			j := i + 1
			recursive := false
			if j < len(tokens) && tokens[j].kind == tokWord && tokens[j].upper == "RECURSIVE" {
				recursive = true
				j++
			}
			for j < len(tokens) {
				if !isTableIdentToken(tokens[j]) {
					return fmt.Errorf("无法解析 CTE 名称：%q", tokens[j].raw)
				}
				cteName := strings.ToLower(tokens[j].raw)
				j++
				if j < len(tokens) && tokens[j].kind == tokLParen {
					closeCols, err := findMatchingParen(tokens, j)
					if err != nil {
						return err
					}
					j = closeCols + 1
				}
				if j >= len(tokens) || tokens[j].kind != tokWord || tokens[j].upper != "AS" {
					return fmt.Errorf("CTE %q 缺少 AS 子句", cteName)
				}
				j++
				if j < len(tokens) && tokens[j].kind == tokWord && tokens[j].upper == "NOT" {
					j++
				}
				if j < len(tokens) && tokens[j].kind == tokWord && tokens[j].upper == "MATERIALIZED" {
					j++
				}
				if j >= len(tokens) || tokens[j].kind != tokLParen {
					return fmt.Errorf("CTE %q 缺少括号定义体", cteName)
				}
				bodyClose, err := findMatchingParen(tokens, j)
				if err != nil {
					return err
				}
				bodyTokens := tokens[j+1 : bodyClose]
				if recursive {
					unionIdx := findTopLevelUnion(bodyTokens)
					if unionIdx >= 0 {
						if err := validateTokenSliceTables(bodyTokens[:unionIdx], targetSchema, allowedSet, cteNames); err != nil {
							return err
						}
						recCTEs := cloneStringSet(cteNames)
						recCTEs[cteName] = true
						if err := validateTokenSliceTables(bodyTokens[unionIdx+1:], targetSchema, allowedSet, recCTEs); err != nil {
							return err
						}
					} else if err := validateTokenSliceTables(bodyTokens, targetSchema, allowedSet, cteNames); err != nil {
						return err
					}
				} else {
					if err := validateTokenSliceTables(bodyTokens, targetSchema, allowedSet, cteNames); err != nil {
						return err
					}
				}
				cteNames[cteName] = true
				j = bodyClose + 1
				if j < len(tokens) && tokens[j].kind == tokComma {
					j++
					continue
				}
				break
			}
			i = j - 1
			continue
		}

		if tok.kind == tokWord && tok.upper == "FROM" {
			if len(parenStack) > 0 && parenStack[len(parenStack)-1] {
				continue
			}
			nextIdx, err := parseTableRef(i + 1)
			if err != nil {
				return err
			}
			for nextIdx < len(tokens) && tokens[nextIdx].kind == tokComma {
				nextIdx, err = parseTableRef(nextIdx + 1)
				if err != nil {
					return err
				}
			}
			i = nextIdx - 1
			continue
		}

		if tok.kind == tokWord && (tok.upper == "JOIN" || tok.upper == "STRAIGHT_JOIN") {
			nextIdx, err := parseTableRef(i + 1)
			if err != nil {
				return err
			}
			i = nextIdx - 1
			continue
		}
	}
	return nil
}

func findTopLevelUnion(tokens []sqlToken) int {
	depth := 0
	for i, tok := range tokens {
		if tok.kind == tokLParen {
			depth++
		} else if tok.kind == tokRParen {
			if depth > 0 {
				depth--
			}
		} else if depth == 0 && tok.kind == tokWord && tok.upper == "UNION" {
			return i
		}
	}
	return -1
}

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

func IntrospectSchema(ctx context.Context, dsn string, rawCfg Config) (*SchemaInfo, error) {
	cfg, err := normalizeConfig(rawCfg)
	if err != nil {
		return nil, err
	}
	if cfg.Dialect == DialectMySQL {
		return introspectMySQLSchema(ctx, dsn, cfg)
	}
	return introspectPostgresSchema(ctx, dsn, cfg)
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

func normalizeSQLValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case time.Time:
		return x.UTC().Format(time.RFC3339)
	case []byte:
		return string(x)
	default:
		return x
	}
}

func ExecuteReadOnlyQuery(ctx context.Context, dsn string, rawCfg Config, rawQuery string) (*QueryResult, error) {
	cfg, err := normalizeConfig(rawCfg)
	if err != nil {
		return nil, err
	}
	if cfg.RowScopeColumn != "" && strings.TrimSpace(cfg.RowScopeValue) == "" {
		return nil, fmt.Errorf("已配置行级隔离字段 %q，但当前员工缺少对应归属值，已拒绝查询", cfg.RowScopeColumn)
	}
	if cfg.Dialect == DialectMySQL {
		return executeMySQLReadOnlyQuery(ctx, dsn, cfg, rawQuery)
	}
	return executePostgresReadOnlyQuery(ctx, dsn, cfg, rawQuery)
}

func executePostgresReadOnlyQuery(ctx context.Context, dsn string, cfg Config, rawQuery string) (*QueryResult, error) {
	cleanQuery, err := ValidateQuery(rawQuery, cfg)
	if err != nil {
		return nil, err
	}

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
	if cfg.Schema != "" {
		if _, err := tx.Exec(qCtx, fmt.Sprintf(`SET LOCAL search_path = "%s"`, cfg.Schema)); err != nil {
			return nil, err
		}
	}

	wrapped := fmt.Sprintf("SELECT * FROM (%s) AS _ng_sub LIMIT %d", cleanQuery, cfg.MaxRows+1)
	var args []any
	if cfg.RowScopeColumn != "" {
		wrapped = fmt.Sprintf(`SELECT * FROM (%s) AS _ng_sub WHERE _ng_sub."%s"::text = $1 LIMIT %d`, cleanQuery, cfg.RowScopeColumn, cfg.MaxRows+1)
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
				rec[col] = normalizeSQLValue(vals[i])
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

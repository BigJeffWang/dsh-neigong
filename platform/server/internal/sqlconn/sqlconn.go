package sqlconn

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultMaxRows    = 200
	HardMaxRows       = 1000
	DefaultTimeoutSec = 15
	HardMaxTimeoutSec = 60

	DialectPostgres = "postgres"
	DialectMySQL    = "mysql"
)

var (
	identRe       = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,63}$`)
	mysqlSchemaRe = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,63}$`)
)

var forbiddenSQLKeywords = map[string]bool{
	"INSERT":                     true,
	"UPDATE":                     true,
	"DELETE":                     true,
	"MERGE":                      true,
	"DROP":                       true,
	"ALTER":                      true,
	"TRUNCATE":                   true,
	"CREATE":                     true,
	"GRANT":                      true,
	"REVOKE":                     true,
	"COPY":                       true,
	"OUTFILE":                    true,
	"DUMPFILE":                   true,
	"HANDLER":                    true,
	"TABLE":                      true,
	"EXECUTE":                    true,
	"EXEC":                       true,
	"PREPARE":                    true,
	"DEALLOCATE":                 true,
	"CALL":                       true,
	"INTO":                       true,
	"PG_SLEEP":                   true,
	"PG_SLEEP_FOR":               true,
	"PG_SLEEP_UNTIL":             true,
	"PG_READ_FILE":               true,
	"PG_READ_BINARY_FILE":        true,
	"PG_LS_DIR":                  true,
	"PG_LS_WALDIR":               true,
	"PG_LS_LOGDIR":               true,
	"PG_LS_TMPDIR":               true,
	"PG_LS_ARCHIVE_STATUSDIR":    true,
	"PG_STAT_FILE":               true,
	"PG_SHOW_ALL_SETTINGS":       true,
	"LO_IMPORT":                  true,
	"LO_EXPORT":                  true,
	"LO_GET":                     true,
	"LO_FROM_BYTEA":              true,
	"LO_PUT":                     true,
	"DBLINK":                     true,
	"DBLINK_EXEC":                true,
	"QUERY_TO_XML":               true,
	"TABLE_TO_XML":               true,
	"QUERY_TO_XML_AND_XMLSCHEMA": true,
	"TABLE_TO_XML_AND_XMLSCHEMA": true,
	"DATABASE_TO_XML":            true,
	"SCHEMA_TO_XML":              true,
	"CURSOR_TO_XML":              true,
	"SET_CONFIG":                 true,
	"PG_TERMINATE_BACKEND":       true,
	"PG_CANCEL_BACKEND":          true,
	"PG_RELOAD_CONF":             true,
	"PG_ROTATE_LOGFILE":          true,
	"SLEEP":                      true,
	"BENCHMARK":                  true,
	"LOAD_FILE":                  true,
	"GET_LOCK":                   true,
	"RELEASE_LOCK":               true,
	"RELEASE_ALL_LOCKS":          true,
	"IS_FREE_LOCK":               true,
	"IS_USED_LOCK":               true,
	"SYS_EXEC":                   true,
	"SYS_EVAL":                   true,
}

var fromClauseFuncNames = map[string]bool{
	"EXTRACT":   true,
	"TRIM":      true,
	"SUBSTRING": true,
	"SUBSTR":    true,
	"OVERLAY":   true,
}

var forClauseFuncNames = map[string]bool{
	"SUBSTRING": true,
	"SUBSTR":    true,
	"OVERLAY":   true,
}

var joinModifierWords = map[string]bool{
	"INNER":   true,
	"LEFT":    true,
	"RIGHT":   true,
	"FULL":    true,
	"CROSS":   true,
	"NATURAL": true,
	"OUTER":   true,
}

var outerClauseStopWords = map[string]bool{
	"WHERE":     true,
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
	"FOR":       true,
}

var aliasStopWords = map[string]bool{
	"WHERE":         true,
	"JOIN":          true,
	"INNER":         true,
	"LEFT":          true,
	"RIGHT":         true,
	"FULL":          true,
	"CROSS":         true,
	"NATURAL":       true,
	"OUTER":         true,
	"STRAIGHT_JOIN": true,
	"ON":            true,
	"USING":         true,
	"GROUP":         true,
	"HAVING":        true,
	"ORDER":         true,
	"LIMIT":         true,
	"OFFSET":        true,
	"UNION":         true,
	"INTERSECT":     true,
	"EXCEPT":        true,
	"WINDOW":        true,
	"FETCH":         true,
	"INTO":          true,
	"VALUES":        true,
	"FOR":           true,
	"AS":            true,
	"FROM":          true,
	"SELECT":        true,
	"WITH":          true,
	"USE":           true,
	"FORCE":         true,
	"IGNORE":        true,
	"PARTITION":     true,
	"TABLESAMPLE":   true,
}

type Config struct {
	Dialect        string
	Schema         string
	AllowedTables  []string
	MaxRows        int
	TimeoutSec     int
	RowScopeColumn string
	RowScopeValue  string
	RowScopeTables []string
	DialFunc       func(ctx context.Context, network, addr string) (net.Conn, error)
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
	start int
	end   int
}

type baseTableSpan struct {
	start            int
	end              int
	tableExpr        string
	aliasSQL         string
	colListSQL       string
	schemaTok        *sqlToken
	tableTok         sqlToken
	hadExplicitAlias bool
}

type tableValidator struct {
	cleaned       string
	dialect       string
	targetSchema  string
	allowedExact  map[string]bool
	hasAllowList  bool
	enforceTables bool
	spans         []baseTableSpan
}

func ValidateIdentifier(s string) bool {
	return identRe.MatchString(s)
}

func ValidateSchemaIdentifier(dialect string, s string) bool {
	d, err := NormalizeDialect(dialect)
	if err != nil {
		return false
	}
	if d == DialectMySQL {
		return mysqlSchemaRe.MatchString(s)
	}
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
	if cfg.Schema != "" && !ValidateSchemaIdentifier(cfg.Dialect, cfg.Schema) {
		return cfg, fmt.Errorf("非法的 schema 名称：%q", cfg.Schema)
	}
	cleanedTables := make([]string, 0, len(cfg.AllowedTables))
	allowedSet := make(map[string]bool, len(cfg.AllowedTables))
	for _, tbl := range cfg.AllowedTables {
		t := strings.TrimSpace(tbl)
		if t == "" {
			continue
		}
		if !ValidateIdentifier(t) {
			return cfg, fmt.Errorf("非法的表名白名单项：%q", tbl)
		}
		if !allowedSet[t] {
			allowedSet[t] = true
			cleanedTables = append(cleanedTables, t)
		}
	}
	cfg.AllowedTables = cleanedTables
	if cfg.RowScopeColumn != "" && !ValidateIdentifier(cfg.RowScopeColumn) {
		return cfg, fmt.Errorf("非法的行级隔离列名：%q", cfg.RowScopeColumn)
	}
	if len(cfg.RowScopeTables) > 0 {
		cleanedScopeTables := make([]string, 0, len(cfg.RowScopeTables))
		scopeSeen := make(map[string]bool, len(cfg.RowScopeTables))
		for _, tbl := range cfg.RowScopeTables {
			t := strings.TrimSpace(tbl)
			if t == "" {
				continue
			}
			if !ValidateIdentifier(t) {
				return cfg, fmt.Errorf("非法的行级隔离表名：%q", tbl)
			}
			if len(cfg.AllowedTables) > 0 && !allowedSet[t] {
				return cfg, fmt.Errorf("行级隔离表 %q 不在允许查询的白名单中", t)
			}
			if !scopeSeen[t] {
				scopeSeen[t] = true
				cleanedScopeTables = append(cleanedScopeTables, t)
			}
		}
		cfg.RowScopeTables = cleanedScopeTables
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
	cleaned, _, _, err := validateAndExtractTables(query, cfg)
	return cleaned, err
}

func validateAndExtractTables(query string, cfg Config) (string, []sqlToken, []baseTableSpan, error) {
	cleaned, tokens, err := scanReadOnlySQL(query, cfg.Dialect)
	if err != nil {
		return "", nil, nil, err
	}
	if len(cfg.AllowedTables) == 0 && cfg.Schema == "" && cfg.RowScopeColumn == "" {
		return cleaned, tokens, nil, nil
	}
	allowedExact := make(map[string]bool, len(cfg.AllowedTables))
	for _, t := range cfg.AllowedTables {
		allowedExact[t] = true
	}
	v := &tableValidator{
		cleaned:       cleaned,
		dialect:       cfg.Dialect,
		targetSchema:  cfg.Schema,
		allowedExact:  allowedExact,
		hasAllowList:  len(cfg.AllowedTables) > 0,
		enforceTables: len(cfg.AllowedTables) > 0 || cfg.RowScopeColumn != "",
	}
	if err := v.validateSlice(tokens, map[string]bool{}, false); err != nil {
		return "", nil, nil, err
	}
	return cleaned, tokens, v.spans, nil
}

func scanReadOnlySQL(query string, dialect string) (string, []sqlToken, error) {
	if strings.TrimSpace(query) == "" {
		return "", nil, errors.New("SQL 查询语句不能为空")
	}
	if len(query) > 32<<10 {
		return "", nil, errors.New("SQL 查询语句过长（上限 32 KB）")
	}
	if strings.IndexByte(query, 0) >= 0 {
		return "", nil, errors.New("SQL 包含非法空字节")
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

		if ch == '-' && i+1 < n && query[i+1] == '-' {
			isLineComment := dialect != DialectMySQL || i+2 == n || query[i+2] <= ' '
			if isLineComment {
				for i < n && query[i] != '\n' {
					i++
				}
				cleaned.WriteByte(' ')
				continue
			}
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
			if i+3 < n && (query[i+2] == 'M' || query[i+2] == 'm') && query[i+3] == '!' {
				return "", nil, errors.New("出于安全隔离策略，只读 SQL 不允许使用可执行条件注释 /*M!")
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

		if ch < utf8.RuneSelf && unicode.IsSpace(rune(ch)) {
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
		if dialect == DialectMySQL && ch == '?' {
			return "", nil, errors.New("出于安全隔离策略，MySQL 只读 SQL 不允许使用 ? 参数占位符")
		}

		if ch == '\'' {
			if dialect == DialectPostgres && hasEscapedStringPrefix(tokens, cleaned.Len()) {
				return "", nil, errors.New("出于安全隔离策略，PostgreSQL 只读 SQL 不允许使用 E'...' 或 U&'...' 转义字符串")
			}
			start := cleaned.Len()
			cleaned.WriteByte(ch)
			closed := false
			for i++; i < n; i++ {
				c := query[i]
				if dialect == DialectMySQL && c == '\\' {
					return "", nil, errors.New("出于安全隔离策略，MySQL 只读 SQL 字符串不允许使用反斜杠转义")
				}
				cleaned.WriteByte(c)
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
			tokens = append(tokens, sqlToken{kind: tokString, start: start, end: cleaned.Len()})
			continue
		}

		if ch == '"' || (dialect == DialectMySQL && ch == '`') {
			if ch == '"' && dialect == DialectPostgres && hasUnicodePrefix(tokens, cleaned.Len()) {
				return "", nil, errors.New("出于安全隔离策略，PostgreSQL 只读 SQL 不允许使用 U& Unicode 转义标识符")
			}
			quote := ch
			start := cleaned.Len()
			cleaned.WriteByte(ch)
			var buf strings.Builder
			closed := false
			for i++; i < n; i++ {
				c := query[i]
				if quote == '"' && dialect == DialectMySQL && c == '\\' {
					return "", nil, errors.New("出于安全隔离策略，MySQL 只读 SQL 双引号内不允许使用反斜杠转义")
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
			tokens = append(tokens, sqlToken{kind: tokQuotedIdent, raw: raw, upper: strings.ToUpper(raw), start: start, end: cleaned.Len()})
			continue
		}

		if ch == ';' {
			if semicolonSeen {
				return "", nil, errors.New("只读 SQL 禁止多语句堆叠（分号分隔）")
			}
			semicolonSeen = true
			continue
		}

		start := cleaned.Len()
		switch ch {
		case '(':
			cleaned.WriteByte(ch)
			tokens = append(tokens, sqlToken{kind: tokLParen, raw: "(", start: start, end: cleaned.Len()})
		case ')':
			cleaned.WriteByte(ch)
			tokens = append(tokens, sqlToken{kind: tokRParen, raw: ")", start: start, end: cleaned.Len()})
		case ',':
			cleaned.WriteByte(ch)
			tokens = append(tokens, sqlToken{kind: tokComma, raw: ",", start: start, end: cleaned.Len()})
		case '.':
			cleaned.WriteByte(ch)
			tokens = append(tokens, sqlToken{kind: tokDot, raw: ".", start: start, end: cleaned.Len()})
		default:
			r, size := utf8.DecodeRuneInString(query[i:])
			if isIdentRuneStart(r) {
				wordStart := i
				cleaned.WriteString(query[i : i+size])
				i += size
				for i < n {
					nr, ns := utf8.DecodeRuneInString(query[i:])
					if !isIdentRunePart(nr) {
						break
					}
					cleaned.WriteString(query[i : i+ns])
					i += ns
				}
				raw := query[wordStart:i]
				i--
				tokens = append(tokens, sqlToken{kind: tokWord, raw: raw, upper: strings.ToUpper(raw), start: start, end: cleaned.Len()})
			} else if ch >= '0' && ch <= '9' {
				numStart := i
				cleaned.WriteByte(ch)
				for i+1 < n && query[i+1] >= '0' && query[i+1] <= '9' {
					i++
					cleaned.WriteByte(query[i])
				}
				tokens = append(tokens, sqlToken{kind: tokNumber, raw: query[numStart : i+1], start: start, end: cleaned.Len()})
			} else {
				cleaned.WriteString(query[i : i+size])
				tokens = append(tokens, sqlToken{kind: tokOther, raw: query[i : i+size], start: start, end: cleaned.Len()})
				i += size - 1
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
	if err := checkForbiddenTokens(tokens); err != nil {
		return "", nil, err
	}

	rawCleaned := cleaned.String()
	trimmed := strings.TrimSpace(rawCleaned)
	leadTrim := len(rawCleaned) - len(strings.TrimLeftFunc(rawCleaned, unicode.IsSpace))
	if leadTrim > 0 {
		for i := range tokens {
			tokens[i].start -= leadTrim
			tokens[i].end -= leadTrim
		}
	}
	return trimmed, tokens, nil
}

func hasEscapedStringPrefix(tokens []sqlToken, curCleanedPos int) bool {
	if len(tokens) > 0 {
		last := tokens[len(tokens)-1]
		if last.kind == tokWord && last.upper == "E" && last.end == curCleanedPos {
			return true
		}
	}
	return hasUnicodePrefix(tokens, curCleanedPos)
}

func hasUnicodePrefix(tokens []sqlToken, curCleanedPos int) bool {
	if len(tokens) >= 2 {
		t1, t2 := tokens[len(tokens)-2], tokens[len(tokens)-1]
		if t1.kind == tokWord && t1.upper == "U" && t2.kind == tokOther && t2.raw == "&" && t1.end == t2.start && t2.end == curCleanedPos {
			return true
		}
	}
	return false
}

func checkForbiddenTokens(tokens []sqlToken) error {
	forParenStack := make([]bool, 0, 8)
	for i, tok := range tokens {
		if tok.kind == tokLParen {
			inForFunc := i > 0 && tokens[i-1].kind == tokWord && forClauseFuncNames[tokens[i-1].upper]
			forParenStack = append(forParenStack, inForFunc)
			continue
		}
		if tok.kind == tokRParen {
			if len(forParenStack) > 0 {
				forParenStack = forParenStack[:len(forParenStack)-1]
			}
			continue
		}
		if tok.kind == tokWord {
			isDotCol := i > 0 && tokens[i-1].kind == tokDot && (i+1 >= len(tokens) || tokens[i+1].kind != tokLParen)
			if isDotCol {
				continue
			}
			if forbiddenSQLKeywords[tok.upper] {
				return fmt.Errorf("只读 SQL 禁止使用关键字：%s", tok.upper)
			}
			if tok.upper == "LOCK" && i+1 < len(tokens) && tokens[i+1].kind == tokWord &&
				(tokens[i+1].upper == "IN" || tokens[i+1].upper == "TABLES") {
				return errors.New("只读 SQL 禁止使用关键字：LOCK")
			}
			if tok.upper == "LOAD" && i+1 < len(tokens) && tokens[i+1].kind == tokWord &&
				(tokens[i+1].upper == "DATA" || tokens[i+1].upper == "XML") {
				return errors.New("只读 SQL 禁止使用关键字：LOAD")
			}
			if tok.upper == "REPLACE" {
				if i+1 >= len(tokens) || tokens[i+1].kind != tokLParen {
					return errors.New("只读 SQL 禁止使用关键字：REPLACE")
				}
			}
			if tok.upper == "FOR" {
				allowedFor := false
				if len(forParenStack) > 0 && forParenStack[len(forParenStack)-1] {
					allowedFor = true
				} else if i >= 2 && tokens[i-1].kind == tokWord && (tokens[i-1].upper == "INDEX" || tokens[i-1].upper == "KEY") &&
					tokens[i-2].kind == tokWord && (tokens[i-2].upper == "USE" || tokens[i-2].upper == "FORCE" || tokens[i-2].upper == "IGNORE") {
					allowedFor = true
				}
				if !allowedFor {
					return errors.New("只读 SQL 禁止使用关键字：FOR")
				}
			}
		}
		if tok.kind == tokQuotedIdent && forbiddenSQLKeywords[tok.upper] && i+1 < len(tokens) && tokens[i+1].kind == tokLParen {
			return fmt.Errorf("只读 SQL 禁止调用函数：%s", tok.upper)
		}
	}
	return nil
}

func isIdentRuneStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func isIdentRunePart(r rune) bool {
	return isIdentRuneStart(r) || (r >= '0' && r <= '9')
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

func isDistinctFrom(tokens []sqlToken, fromIdx int) bool {
	if fromIdx < 2 || tokens[fromIdx-1].kind != tokWord || tokens[fromIdx-1].upper != "DISTINCT" {
		return false
	}
	if tokens[fromIdx-2].kind == tokWord && tokens[fromIdx-2].upper == "IS" {
		return true
	}
	if fromIdx >= 3 && tokens[fromIdx-2].kind == tokWord && tokens[fromIdx-2].upper == "NOT" &&
		tokens[fromIdx-3].kind == tokWord && tokens[fromIdx-3].upper == "IS" {
		return true
	}
	return false
}

func (v *tableValidator) checkSchemaAndTable(schemaTok *sqlToken, tableTok sqlToken, cteNames map[string]bool) (isCTE bool, err error) {
	if schemaTok != nil {
		if v.targetSchema == "" {
			return false, fmt.Errorf("禁止访问未授权 Schema %q 中的表 %q", schemaTok.raw, tableTok.raw)
		}
		if !v.matchSchema(*schemaTok) {
			return false, fmt.Errorf("禁止访问未授权 Schema %q 中的表 %q", schemaTok.raw, tableTok.raw)
		}
		if v.hasAllowList && !v.matchAllowedTable(tableTok) {
			return false, fmt.Errorf("表 %q 不在允许查询的白名单中", tableTok.raw)
		}
		return false, nil
	}

	cteKey := v.cteLookupKey(tableTok)
	if cteNames[cteKey] {
		return true, nil
	}
	if v.hasAllowList {
		if !v.matchAllowedTable(tableTok) {
			return false, fmt.Errorf("表 %q 不在允许查询的白名单中", tableTok.raw)
		}
		return false, nil
	}
	if v.dialect == DialectPostgres && strings.HasPrefix(strings.ToLower(tableTok.raw), "pg_") {
		return false, fmt.Errorf("禁止访问 PostgreSQL 系统目录表 %q", tableTok.raw)
	}
	return false, nil
}

func (v *tableValidator) matchSchema(tok sqlToken) bool {
	if v.dialect == DialectPostgres && tok.kind == tokWord {
		return strings.ToLower(tok.raw) == v.targetSchema
	}
	return tok.raw == v.targetSchema
}

func (v *tableValidator) matchAllowedTable(tok sqlToken) bool {
	if v.dialect == DialectPostgres && tok.kind == tokWord {
		return v.allowedExact[strings.ToLower(tok.raw)]
	}
	return v.allowedExact[tok.raw]
}

func (v *tableValidator) cteLookupKey(tok sqlToken) string {
	if v.dialect == DialectPostgres && tok.kind == tokWord {
		return strings.ToLower(tok.raw)
	}
	return tok.raw
}

func (v *tableValidator) defaultAliasSQL(tableTok sqlToken) string {
	if tableTok.kind == tokQuotedIdent {
		return v.cleaned[tableTok.start:tableTok.end]
	}
	if v.dialect == DialectMySQL {
		return "`" + tableTok.raw + "`"
	}
	return tableTok.raw
}

func checkNoQueryTokens(tokens []sqlToken, ctxName string) error {
	for i, tok := range tokens {
		if i > 0 && tokens[i-1].kind == tokDot {
			continue
		}
		if tok.kind == tokWord && (tok.upper == "SELECT" || tok.upper == "WITH" || tok.upper == "FROM" || tok.upper == "JOIN" || tok.upper == "STRAIGHT_JOIN") {
			return fmt.Errorf("%s 子句中不允许嵌套查询", ctxName)
		}
	}
	return nil
}

func (v *tableValidator) parseFromList(tokens []sqlToken, startIdx int, cteNames map[string]bool) (int, error) {
	i, err := v.parseTableItem(tokens, startIdx, cteNames)
	if err != nil {
		return i, err
	}
	for i < len(tokens) {
		tok := tokens[i]
		if tok.kind == tokWord && outerClauseStopWords[tok.upper] {
			return i, nil
		}
		if tok.kind == tokComma {
			i, err = v.parseTableItem(tokens, i+1, cteNames)
			if err != nil {
				return i, err
			}
			continue
		}
		if tok.kind == tokWord && (joinModifierWords[tok.upper] || tok.upper == "JOIN" || tok.upper == "STRAIGHT_JOIN") {
			j := i
			for j < len(tokens) && tokens[j].kind == tokWord && joinModifierWords[tokens[j].upper] {
				j++
			}
			if j >= len(tokens) || tokens[j].kind != tokWord || (tokens[j].upper != "JOIN" && tokens[j].upper != "STRAIGHT_JOIN") {
				return j, errors.New("JOIN 语法不完整")
			}
			i, err = v.parseTableItem(tokens, j+1, cteNames)
			if err != nil {
				return i, err
			}
			if i < len(tokens) && tokens[i].kind == tokWord && tokens[i].upper == "ON" {
				i, err = v.consumeJoinOnExpr(tokens, i+1, cteNames)
				if err != nil {
					return i, err
				}
			} else if i < len(tokens) && tokens[i].kind == tokWord && tokens[i].upper == "USING" {
				if i+1 >= len(tokens) || tokens[i+1].kind != tokLParen {
					return i, errors.New("USING 缺少括号")
				}
				closeIdx, perr := findMatchingParen(tokens, i+1)
				if perr != nil {
					return i, perr
				}
				if err := checkNoQueryTokens(tokens[i+2:closeIdx], "USING"); err != nil {
					return i, err
				}
				i = closeIdx + 1
			}
			continue
		}
		return i, fmt.Errorf("FROM 子句存在未识别语法：%q", tok.raw)
	}
	return i, nil
}

func (v *tableValidator) consumeJoinOnExpr(tokens []sqlToken, startIdx int, cteNames map[string]bool) (int, error) {
	i := startIdx
	for i < len(tokens) {
		tok := tokens[i]
		if tok.kind == tokComma {
			return i, nil
		}
		if i > startIdx && tokens[i-1].kind == tokDot {
			i++
			continue
		}
		if tok.kind == tokWord {
			if outerClauseStopWords[tok.upper] || tok.upper == "JOIN" || tok.upper == "STRAIGHT_JOIN" {
				return i, nil
			}
			if joinModifierWords[tok.upper] {
				j := i
				for j < len(tokens) && tokens[j].kind == tokWord && joinModifierWords[tokens[j].upper] {
					j++
				}
				if j < len(tokens) && tokens[j].kind == tokWord && (tokens[j].upper == "JOIN" || tokens[j].upper == "STRAIGHT_JOIN") {
					return i, nil
				}
			}
		}
		if tok.kind == tokLParen {
			closeIdx, err := findMatchingParen(tokens, i)
			if err != nil {
				return i, err
			}
			ignoreFrom := i > startIdx && tokens[i-1].kind == tokWord && fromClauseFuncNames[tokens[i-1].upper]
			if err := v.validateSlice(tokens[i+1:closeIdx], cloneStringSet(cteNames), ignoreFrom); err != nil {
				return i, err
			}
			i = closeIdx + 1
			continue
		}
		i++
	}
	return i, nil
}

func isDerivedQueryTokens(inner []sqlToken) bool {
	i := 0
	for i < len(inner) && inner[i].kind == tokLParen {
		i++
	}
	if i < len(inner) && inner[i].kind == tokWord && (inner[i].upper == "SELECT" || inner[i].upper == "WITH" || inner[i].upper == "VALUES") {
		return true
	}
	depth := 0
	for idx, tok := range inner {
		if tok.kind == tokLParen {
			depth++
		} else if tok.kind == tokRParen {
			if depth > 0 {
				depth--
			}
		} else if depth == 0 && tok.kind == tokWord && (idx == 0 || inner[idx-1].kind != tokDot) &&
			(tok.upper == "UNION" || tok.upper == "INTERSECT" || tok.upper == "EXCEPT") {
			return true
		}
	}
	return false
}

func (v *tableValidator) parseTableItem(tokens []sqlToken, startIdx int, cteNames map[string]bool) (int, error) {
	i := startIdx
	hasOnly := false
	for i < len(tokens) && tokens[i].kind == tokWord && (tokens[i].upper == "LATERAL" || tokens[i].upper == "ONLY") {
		if tokens[i].upper == "ONLY" {
			hasOnly = true
		}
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
		inner := tokens[i+1 : closeIdx]
		if len(inner) == 0 {
			return i, errors.New("FROM/JOIN 括号为空")
		}
		if !hasOnly && isDerivedQueryTokens(inner) {
			if err := v.validateSlice(inner, cloneStringSet(cteNames), false); err != nil {
				return i, err
			}
			i = closeIdx + 1
			i, _, _, err = v.consumeAliasAndCols(tokens, i)
			return i, err
		}
		if hasOnly {
			if len(inner) == 1 || (len(inner) == 3 && inner[1].kind == tokDot) {
				var schemaTok *sqlToken
				tableTok := inner[0]
				if len(inner) == 3 {
					s := inner[0]
					schemaTok = &s
					tableTok = inner[2]
				}
				if !isTableIdentToken(tableTok) || (schemaTok != nil && !isTableIdentToken(*schemaTok)) {
					return i, errors.New("ONLY 括号内表名不合法")
				}
				isCTE, err := v.checkSchemaAndTable(schemaTok, tableTok, cteNames)
				if err != nil {
					return i, err
				}
				tableExprEnd := tokens[closeIdx].end
				nextIdx, aliasSQL, colListSQL, err := v.consumeAliasAndCols(tokens, closeIdx+1)
				if err != nil {
					return nextIdx, err
				}
				if !isCTE {
					hadExplicitAlias := aliasSQL != ""
					if aliasSQL == "" {
						aliasSQL = v.defaultAliasSQL(tableTok)
					}
					tableExpr := v.cleaned[tokens[startIdx].start:tableExprEnd]
					if v.dialect == DialectPostgres && v.targetSchema != "" && schemaTok == nil {
						relStart := tableTok.start - tokens[startIdx].start
						relEnd := tableTok.end - tokens[startIdx].start
						tableExpr = tableExpr[:relStart] + fmt.Sprintf(`"%s".%s`, v.targetSchema, tableExpr[relStart:relEnd]) + tableExpr[relEnd:]
					}
					v.spans = append(v.spans, baseTableSpan{
						start:            tokens[startIdx].start,
						end:              tokens[nextIdx-1].end,
						tableExpr:        tableExpr,
						aliasSQL:         aliasSQL,
						colListSQL:       colListSQL,
						schemaTok:        schemaTok,
						tableTok:         tableTok,
						hadExplicitAlias: hadExplicitAlias,
					})
				}
				return nextIdx, nil
			}
			return i, errors.New("ONLY 括号内仅允许单个表名")
		}
		endInner, err := v.parseFromList(inner, 0, cteNames)
		if err != nil {
			return i, err
		}
		if endInner != len(inner) {
			return i, fmt.Errorf("括号表表达式存在未识别语法：%q", inner[endInner].raw)
		}
		i = closeIdx + 1
		i, _, _, err = v.consumeAliasAndCols(tokens, i)
		return i, err
	}

	if !isTableIdentToken(tokens[i]) {
		return i, fmt.Errorf("无法解析表名：%q", tokens[i].raw)
	}
	tableStartIdx := startIdx
	firstTok := tokens[i]
	i++
	var schemaTok *sqlToken
	tableTok := firstTok
	if i < len(tokens) && tokens[i].kind == tokDot {
		i++
		if i >= len(tokens) || !isTableIdentToken(tokens[i]) {
			return i, fmt.Errorf("无法解析限定表名：%q", firstTok.raw)
		}
		s := firstTok
		schemaTok = &s
		tableTok = tokens[i]
		i++
		if i < len(tokens) && tokens[i].kind == tokDot {
			return i, fmt.Errorf("白名单模式下禁止跨目录三段表名引用：%s.%s", firstTok.raw, tableTok.raw)
		}
	}
	if i < len(tokens) && tokens[i].kind == tokLParen {
		ref := tableTok.raw
		if schemaTok != nil {
			ref = schemaTok.raw + "." + tableTok.raw
		}
		return i, fmt.Errorf("只读 SQL 连接禁止调用表函数：%s", ref)
	}

	isCTE, err := v.checkSchemaAndTable(schemaTok, tableTok, cteNames)
	if err != nil {
		return i, err
	}

	var exprParts []string
	basePart := v.cleaned[tokens[tableStartIdx].start:tokens[i-1].end]
	if v.dialect == DialectPostgres && v.targetSchema != "" && schemaTok == nil {
		relStart := tableTok.start - tokens[tableStartIdx].start
		relEnd := tableTok.end - tokens[tableStartIdx].start
		basePart = basePart[:relStart] + fmt.Sprintf(`"%s".%s`, v.targetSchema, basePart[relStart:relEnd]) + basePart[relEnd:]
	}
	exprParts = append(exprParts, basePart)
	var aliasSQL, colListSQL string

	for i < len(tokens) {
		tok := tokens[i]
		if tok.kind == tokWord && tok.upper == "PARTITION" {
			if i+1 >= len(tokens) || tokens[i+1].kind != tokLParen {
				return i, errors.New("PARTITION 缺少括号")
			}
			closeIdx, perr := findMatchingParen(tokens, i+1)
			if perr != nil {
				return i, perr
			}
			if err := checkNoQueryTokens(tokens[i+2:closeIdx], "PARTITION"); err != nil {
				return i, err
			}
			exprParts = append(exprParts, v.cleaned[tok.start:tokens[closeIdx].end])
			i = closeIdx + 1
			continue
		}
		if tok.kind == tokWord && tok.upper == "TABLESAMPLE" {
			tsStart := tok.start
			if i+2 >= len(tokens) || tokens[i+1].kind != tokWord || tokens[i+2].kind != tokLParen {
				return i, errors.New("TABLESAMPLE 语法不完整")
			}
			closeIdx, perr := findMatchingParen(tokens, i+2)
			if perr != nil {
				return i, perr
			}
			if err := checkNoQueryTokens(tokens[i+3:closeIdx], "TABLESAMPLE"); err != nil {
				return i, err
			}
			i = closeIdx + 1
			if i+1 < len(tokens) && tokens[i].kind == tokWord && tokens[i].upper == "REPEATABLE" && tokens[i+1].kind == tokLParen {
				repClose, rerr := findMatchingParen(tokens, i+1)
				if rerr != nil {
					return i, rerr
				}
				if err := checkNoQueryTokens(tokens[i+2:repClose], "REPEATABLE"); err != nil {
					return i, err
				}
				i = repClose + 1
			}
			exprParts = append(exprParts, v.cleaned[tsStart:tokens[i-1].end])
			continue
		}
		if i+2 < len(tokens) && tok.kind == tokWord &&
			(tok.upper == "USE" || tok.upper == "FORCE" || tok.upper == "IGNORE") &&
			tokens[i+1].kind == tokWord && (tokens[i+1].upper == "INDEX" || tokens[i+1].upper == "KEY") {
			hintStart := tok.start
			j := i + 2
			if j < len(tokens) && tokens[j].kind == tokWord && tokens[j].upper == "FOR" {
				j++
				if j >= len(tokens) || tokens[j].kind != tokWord {
					return j, errors.New("INDEX HINT FOR 语法不完整")
				}
				if tokens[j].upper == "JOIN" {
					j++
				} else if (tokens[j].upper == "ORDER" || tokens[j].upper == "GROUP") && j+1 < len(tokens) && tokens[j+1].kind == tokWord && tokens[j+1].upper == "BY" {
					j += 2
				} else {
					return j, fmt.Errorf("不支持的 INDEX HINT FOR 目标：%q", tokens[j].raw)
				}
			}
			if j >= len(tokens) || tokens[j].kind != tokLParen {
				return j, errors.New("INDEX HINT 缺少括号")
			}
			closeIdx, herr := findMatchingParen(tokens, j)
			if herr != nil {
				return j, herr
			}
			if err := checkNoQueryTokens(tokens[j+1:closeIdx], "INDEX HINT"); err != nil {
				return j, err
			}
			exprParts = append(exprParts, v.cleaned[hintStart:tokens[closeIdx].end])
			i = closeIdx + 1
			continue
		}
		if aliasSQL == "" {
			nextIdx, aSQL, cSQL, aerr := v.consumeAliasAndCols(tokens, i)
			if aerr != nil {
				return nextIdx, aerr
			}
			if nextIdx > i {
				aliasSQL = aSQL
				colListSQL = cSQL
				i = nextIdx
				continue
			}
		}
		break
	}

	if !isCTE {
		hadExplicitAlias := aliasSQL != ""
		if aliasSQL == "" {
			aliasSQL = v.defaultAliasSQL(tableTok)
		}
		v.spans = append(v.spans, baseTableSpan{
			start:            tokens[tableStartIdx].start,
			end:              tokens[i-1].end,
			tableExpr:        strings.Join(exprParts, " "),
			aliasSQL:         aliasSQL,
			colListSQL:       colListSQL,
			schemaTok:        schemaTok,
			tableTok:         tableTok,
			hadExplicitAlias: hadExplicitAlias,
		})
	}
	return i, nil
}

func (v *tableValidator) consumeAliasAndCols(tokens []sqlToken, idx int) (int, string, string, error) {
	i := idx
	var aliasSQL, colListSQL string
	if i < len(tokens) && tokens[i].kind == tokWord && tokens[i].upper == "AS" {
		if i+1 >= len(tokens) || !isTableIdentToken(tokens[i+1]) {
			return i, "", "", errors.New("AS 后缺少别名")
		}
		aliasSQL = v.cleaned[tokens[i+1].start:tokens[i+1].end]
		i += 2
	} else if i < len(tokens) && isTableIdentToken(tokens[i]) {
		if tokens[i].kind == tokQuotedIdent || !aliasStopWords[tokens[i].upper] {
			aliasSQL = v.cleaned[tokens[i].start:tokens[i].end]
			i++
		}
	}
	if aliasSQL != "" && i < len(tokens) && tokens[i].kind == tokLParen {
		closeIdx, err := findMatchingParen(tokens, i)
		if err != nil {
			return i, "", "", err
		}
		if err := checkNoQueryTokens(tokens[i+1:closeIdx], "列别名"); err != nil {
			return i, "", "", err
		}
		colListSQL = v.cleaned[tokens[i].start:tokens[closeIdx].end]
		i = closeIdx + 1
	}
	return i, aliasSQL, colListSQL, nil
}

func (v *tableValidator) validateSlice(tokens []sqlToken, inheritedCTEs map[string]bool, ignoreTopLevelFrom bool) error {
	cteNames := cloneStringSet(inheritedCTEs)

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]

		if tok.kind == tokLParen {
			closeIdx, err := findMatchingParen(tokens, i)
			if err != nil {
				return err
			}
			isFromFunc := i > 0 && tokens[i-1].kind == tokWord && fromClauseFuncNames[tokens[i-1].upper]
			if err := v.validateSlice(tokens[i+1:closeIdx], cloneStringSet(cteNames), isFromFunc); err != nil {
				return err
			}
			i = closeIdx
			continue
		}

		if tok.kind == tokWord && tok.upper == "WITH" && i == 0 {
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
				cteKey := v.cteLookupKey(tokens[j])
				j++
				if j < len(tokens) && tokens[j].kind == tokLParen {
					closeCols, err := findMatchingParen(tokens, j)
					if err != nil {
						return err
					}
					j = closeCols + 1
				}
				if j >= len(tokens) || tokens[j].kind != tokWord || tokens[j].upper != "AS" {
					return fmt.Errorf("CTE %q 缺少 AS 子句", cteKey)
				}
				j++
				if j < len(tokens) && tokens[j].kind == tokWord && tokens[j].upper == "NOT" {
					j++
				}
				if j < len(tokens) && tokens[j].kind == tokWord && tokens[j].upper == "MATERIALIZED" {
					j++
				}
				if j >= len(tokens) || tokens[j].kind != tokLParen {
					return fmt.Errorf("CTE %q 缺少括号定义体", cteKey)
				}
				bodyClose, err := findMatchingParen(tokens, j)
				if err != nil {
					return err
				}
				bodyTokens := tokens[j+1 : bodyClose]
				if recursive {
					unionIdx := findTopLevelUnion(bodyTokens)
					if unionIdx >= 0 {
						if err := v.validateSlice(bodyTokens[:unionIdx], cloneStringSet(cteNames), false); err != nil {
							return err
						}
						recCTEs := cloneStringSet(cteNames)
						recCTEs[cteKey] = true
						if err := v.validateSlice(bodyTokens[unionIdx+1:], recCTEs, false); err != nil {
							return err
						}
					} else if err := v.validateSlice(bodyTokens, cloneStringSet(cteNames), false); err != nil {
						return err
					}
				} else {
					if err := v.validateSlice(bodyTokens, cloneStringSet(cteNames), false); err != nil {
						return err
					}
				}
				cteNames[cteKey] = true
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
			if (i > 0 && tokens[i-1].kind == tokDot) || ignoreTopLevelFrom || isDistinctFrom(tokens, i) {
				continue
			}
			nextIdx, err := v.parseFromList(tokens, i+1, cteNames)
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
		} else if depth == 0 && tok.kind == tokWord && (i == 0 || tokens[i-1].kind != tokDot) && tok.upper == "UNION" {
			return i
		}
	}
	return -1
}

type sqlEdit struct {
	start int
	end   int
	repl  string
}

func matchSchemaIdent(tok sqlToken, dialect string, targetSchema string) bool {
	if dialect == DialectPostgres && tok.kind == tokWord {
		return strings.ToLower(tok.raw) == targetSchema
	}
	return tok.raw == targetSchema
}

func matchIdentTokens(a, b sqlToken, dialect string) bool {
	if dialect == DialectPostgres {
		av := a.raw
		if a.kind == tokWord {
			av = strings.ToLower(av)
		}
		bv := b.raw
		if b.kind == tokWord {
			bv = strings.ToLower(bv)
		}
		return av == bv
	}
	return a.raw == b.raw
}

func rewriteQuery(cleaned string, tokens []sqlToken, spans []baseTableSpan, cfg Config) (string, int) {
	if len(spans) == 0 {
		return cleaned, 0
	}
	var scopeTableSet map[string]bool
	if len(cfg.RowScopeTables) > 0 {
		scopeTableSet = make(map[string]bool, len(cfg.RowScopeTables))
		for _, t := range cfg.RowScopeTables {
			scopeTableSet[t] = true
		}
	}
	shouldScope := func(tok sqlToken) bool {
		if cfg.RowScopeColumn == "" {
			return false
		}
		if len(scopeTableSet) == 0 {
			return true
		}
		if cfg.Dialect == DialectPostgres && tok.kind == tokWord {
			return scopeTableSet[strings.ToLower(tok.raw)]
		}
		return scopeTableSet[tok.raw]
	}

	edits := make([]sqlEdit, 0, len(spans))
	var unaliasedScoped []baseTableSpan
	paramCount := 0
	for _, sp := range spans {
		if shouldScope(sp.tableTok) {
			var sub string
			if cfg.Dialect == DialectMySQL {
				sub = fmt.Sprintf(
					"(SELECT * FROM %s WHERE `%s` = ? AND CAST(`%s` AS CHAR CHARACTER SET utf8mb4) COLLATE utf8mb4_bin = CAST(? AS CHAR CHARACTER SET utf8mb4) COLLATE utf8mb4_bin) AS %s",
					sp.tableExpr, cfg.RowScopeColumn, cfg.RowScopeColumn, sp.aliasSQL,
				)
				paramCount += 2
			} else {
				sub = fmt.Sprintf(`(SELECT * FROM %s WHERE "%s"::text = $1) AS %s`, sp.tableExpr, cfg.RowScopeColumn, sp.aliasSQL)
				paramCount++
			}
			if sp.colListSQL != "" {
				sub += " " + sp.colListSQL
			}
			edits = append(edits, sqlEdit{start: sp.start, end: sp.end, repl: sub})
			if !sp.hadExplicitAlias {
				unaliasedScoped = append(unaliasedScoped, sp)
			}
			continue
		}
		if cfg.Dialect == DialectPostgres && cfg.Schema != "" && sp.schemaTok == nil {
			edits = append(edits, sqlEdit{
				start: sp.tableTok.start,
				end:   sp.tableTok.end,
				repl:  fmt.Sprintf(`"%s".%s`, cfg.Schema, cleaned[sp.tableTok.start:sp.tableTok.end]),
			})
		}
	}

	if len(unaliasedScoped) > 0 && cfg.Schema != "" {
		overlapsSpan := func(start, end int) bool {
			for _, sp := range spans {
				if end > sp.start && start < sp.end {
					return true
				}
			}
			return false
		}
		for i := 0; i+4 < len(tokens); i++ {
			if i > 0 && tokens[i-1].kind == tokDot {
				continue
			}
			if !isTableIdentToken(tokens[i]) || tokens[i+1].kind != tokDot || !isTableIdentToken(tokens[i+2]) || tokens[i+3].kind != tokDot {
				continue
			}
			if !isTableIdentToken(tokens[i+4]) && !(tokens[i+4].kind == tokOther && tokens[i+4].raw == "*") {
				continue
			}
			if overlapsSpan(tokens[i].start, tokens[i+2].end) {
				continue
			}
			if !matchSchemaIdent(tokens[i], cfg.Dialect, cfg.Schema) {
				continue
			}
			for _, sp := range unaliasedScoped {
				if matchIdentTokens(tokens[i+2], sp.tableTok, cfg.Dialect) {
					edits = append(edits, sqlEdit{
						start: tokens[i].start,
						end:   tokens[i+2].end,
						repl:  sp.aliasSQL,
					})
					i += 4
					break
				}
			}
		}
	}

	if len(edits) == 0 {
		return cleaned, 0
	}
	sort.Slice(edits, func(i, j int) bool {
		return edits[i].start > edits[j].start
	})
	out := cleaned
	for _, e := range edits {
		out = out[:e.start] + e.repl + out[e.end:]
	}
	return out, paramCount
}

func tokenizeForLimit(query string, dialect string) []sqlToken {
	var tokens []sqlToken
	n := len(query)
	for i := 0; i < n; i++ {
		ch := query[i]
		if ch < utf8.RuneSelf && unicode.IsSpace(rune(ch)) {
			continue
		}
		if ch == '\'' {
			start := i
			for i++; i < n; i++ {
				if query[i] == '\'' {
					if i+1 < n && query[i+1] == '\'' {
						i++
						continue
					}
					break
				}
			}
			tokens = append(tokens, sqlToken{kind: tokString, start: start, end: min(i+1, n)})
			continue
		}
		if ch == '"' || (dialect == DialectMySQL && ch == '`') {
			quote := ch
			start := i
			for i++; i < n; i++ {
				if query[i] == quote {
					if i+1 < n && query[i+1] == quote {
						i++
						continue
					}
					break
				}
			}
			tokens = append(tokens, sqlToken{kind: tokQuotedIdent, start: start, end: min(i+1, n)})
			continue
		}
		start := i
		switch ch {
		case '(':
			tokens = append(tokens, sqlToken{kind: tokLParen, raw: "(", start: start, end: i + 1})
		case ')':
			tokens = append(tokens, sqlToken{kind: tokRParen, raw: ")", start: start, end: i + 1})
		case ',':
			tokens = append(tokens, sqlToken{kind: tokComma, raw: ",", start: start, end: i + 1})
		case '.':
			tokens = append(tokens, sqlToken{kind: tokDot, raw: ".", start: start, end: i + 1})
		default:
			r, size := utf8.DecodeRuneInString(query[i:])
			if isIdentRuneStart(r) {
				wordStart := i
				i += size
				for i < n {
					nr, ns := utf8.DecodeRuneInString(query[i:])
					if !isIdentRunePart(nr) {
						break
					}
					i += ns
				}
				raw := query[wordStart:i]
				i--
				tokens = append(tokens, sqlToken{kind: tokWord, raw: raw, upper: strings.ToUpper(raw), start: start, end: i + 1})
			} else if ch >= '0' && ch <= '9' {
				numStart := i
				for i+1 < n && query[i+1] >= '0' && query[i+1] <= '9' {
					i++
				}
				tokens = append(tokens, sqlToken{kind: tokNumber, raw: query[numStart : i+1], start: start, end: i + 1})
			} else {
				tokens = append(tokens, sqlToken{kind: tokOther, raw: query[i : i+size], start: start, end: i + size})
				i += size - 1
			}
		}
	}
	return tokens
}

func applyMaxRowsLimit(rewritten string, dialect string, maxRowsPlusOne int) string {
	tokens := tokenizeForLimit(rewritten, dialect)
	depth := 0
	hasFetch := false
	lastLimitIdx := -1
	lastOffsetIdx := -1
	lastSetOpIdx := -1

	for i, tok := range tokens {
		if tok.kind == tokLParen {
			depth++
			continue
		}
		if tok.kind == tokRParen {
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 || tok.kind != tokWord || (i > 0 && tokens[i-1].kind == tokDot) {
			continue
		}
		switch tok.upper {
		case "FETCH":
			hasFetch = true
		case "UNION", "INTERSECT", "EXCEPT":
			lastSetOpIdx = i
		case "LIMIT":
			lastLimitIdx = i
		case "OFFSET":
			lastOffsetIdx = i
		}
	}

	fallback := func() string {
		return fmt.Sprintf("SELECT * FROM (%s) AS _ng_sub LIMIT %d", rewritten, maxRowsPlusOne)
	}
	if hasFetch {
		return fallback()
	}
	if lastLimitIdx < 0 || lastLimitIdx < lastSetOpIdx {
		if lastOffsetIdx > lastSetOpIdx {
			return fallback()
		}
		return fmt.Sprintf("%s LIMIT %d", rewritten, maxRowsPlusOne)
	}

	capNumberTok := func(tok sqlToken) (string, bool) {
		val, err := strconv.ParseInt(tok.raw, 10, 64)
		if err != nil {
			if errors.Is(err, strconv.ErrRange) {
				return rewritten[:tok.start] + strconv.Itoa(maxRowsPlusOne) + rewritten[tok.end:], true
			}
			return "", false
		}
		if val > int64(maxRowsPlusOne) {
			return rewritten[:tok.start] + strconv.Itoa(maxRowsPlusOne) + rewritten[tok.end:], true
		}
		return rewritten, true
	}

	if lastLimitIdx+1 < len(tokens) && tokens[lastLimitIdx+1].kind == tokNumber {
		if dialect == DialectMySQL && lastLimitIdx+4 == len(tokens) &&
			tokens[lastLimitIdx+2].kind == tokComma && tokens[lastLimitIdx+3].kind == tokNumber {
			if capped, ok := capNumberTok(tokens[lastLimitIdx+3]); ok {
				return capped
			}
		}
		if lastLimitIdx+2 == len(tokens) ||
			(tokens[lastLimitIdx+2].kind == tokWord && tokens[lastLimitIdx+2].upper == "OFFSET") {
			if capped, ok := capNumberTok(tokens[lastLimitIdx+1]); ok {
				return capped
			}
		}
	}
	if dialect == DialectPostgres && lastLimitIdx+1 < len(tokens) &&
		tokens[lastLimitIdx+1].kind == tokWord && tokens[lastLimitIdx+1].upper == "ALL" {
		if lastLimitIdx+2 == len(tokens) ||
			(tokens[lastLimitIdx+2].kind == tokWord && tokens[lastLimitIdx+2].upper == "OFFSET") {
			tok := tokens[lastLimitIdx+1]
			return rewritten[:tok.start] + strconv.Itoa(maxRowsPlusOne) + rewritten[tok.end:]
		}
	}
	return fallback()
}

func dedupeColumnNames(cols []string) []string {
	seen := make(map[string]bool, len(cols))
	hasDup := false
	for _, c := range cols {
		if seen[c] {
			hasDup = true
			break
		}
		seen[c] = true
	}
	if !hasDup {
		return cols
	}
	reserved := make(map[string]bool, len(cols)*2)
	for _, c := range cols {
		reserved[c] = true
	}
	used := make(map[string]bool, len(cols))
	out := make([]string, len(cols))
	for i, c := range cols {
		if !used[c] {
			used[c] = true
			out[i] = c
			continue
		}
		for n := 2; ; n++ {
			cand := fmt.Sprintf("%s_%d", c, n)
			if !reserved[cand] && !used[cand] {
				reserved[cand] = true
				used[cand] = true
				out[i] = cand
				break
			}
		}
	}
	return out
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

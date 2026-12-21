// legacy-http-proxy 是通用的老系统 OpenAPI 透明鉴权代理适配器（只用 Go 标准库）。
//
// 适用场景：老系统已有 REST 接口（Redmine、Gitea、GitLab、Jira 或自研 ERP/OA），希望直接以
// 内功台的「OpenAPI 连接 + ee_jwt」接入，而不必为每个接口手写 MCP 工具，同时保持老系统原有用户权限。
//
// 工作链路：
//  1. 验签内功台签发的短期 ee_jwt（RS256 + JWKS + exp/nbf + iss + aud）；
//  2. 拦截系统令牌（sys=true），禁止其访问业务数据接口；
//  3. 执行 Fail-Closed 身份对齐（显式映射表 -> 可选上游唯一邮箱反查 + 实时在职核验）；
//  4. 剥离客户端原始鉴权头与伪造切人头，注入老系统服务凭据头 + 已验证的真实切人头（如 X-Redmine-Switch-User / Sudo / X-Legacy-User）；
//  5. 透明反向代理到老系统，老系统原生的项目/部门/行级/列级/角色权限与 403/404 语义完整保留。
package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

// ---- RS256 JWKS 验签 ----

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwksCache struct {
	url     string
	hc      *http.Client
	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
}

func (c *jwksCache) get(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pub := c.keys[kid]; pub != nil {
		return pub, nil
	}
	if !c.fetched.IsZero() && time.Since(c.fetched) < 10*time.Second {
		return nil, fmt.Errorf("JWKS 中找不到 kid=%q", kid)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("拉取 JWKS 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("拉取 JWKS 返回 HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("解析 JWKS 失败：%w", err)
	}
	next := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 == nil && err2 == nil && len(n) > 0 && len(e) > 0 && len(e) <= 4 {
			next[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		}
	}
	c.keys, c.fetched = next, time.Now()
	if pub := next[kid]; pub != nil {
		return pub, nil
	}
	return nil, fmt.Errorf("JWKS 中找不到 kid=%q", kid)
}

type jwtClaims struct {
	Sub      string
	Username string
	Name     string
	Email    string
	Dept     string
	IDPSub   string
	System   bool
}

func verifyEEJWT(ctx context.Context, ks *jwksCache, token, issuer, audience string, now time.Time) (*jwtClaims, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, errors.New("令牌格式不对")
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	rawHead, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(rawHead, &head) != nil || head.Alg != "RS256" {
		return nil, errors.New("只接受 RS256 签名的 ee_jwt")
	}
	pub, err := ks.get(ctx, head.Kid)
	if err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("签名解码失败")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig) != nil {
		return nil, errors.New("签名校验失败")
	}
	rawBody, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("payload 解码失败")
	}
	m := map[string]any{}
	if err := json.Unmarshal(rawBody, &m); err != nil {
		return nil, errors.New("payload 解析失败")
	}
	exp, ok := m["exp"].(float64)
	if !ok || !now.Before(time.Unix(int64(exp), 0)) {
		return nil, errors.New("ee_jwt 已过期")
	}
	if nbf, ok := m["nbf"].(float64); ok && now.Before(time.Unix(int64(nbf), 0).Add(-time.Minute)) {
		return nil, errors.New("ee_jwt 尚未生效")
	}
	if issuer != "" && m["iss"] != issuer {
		return nil, fmt.Errorf("签发方不匹配：%v", m["iss"])
	}
	if m["aud"] != audience {
		return nil, fmt.Errorf("受众 aud 不匹配：%v", m["aud"])
	}
	str := func(k string) string { s, _ := m[k].(string); return s }
	sys, _ := m["sys"].(bool)
	return &jwtClaims{
		Sub:      str("sub"),
		Username: str("preferred_username"),
		Name:     str("name"),
		Email:    str("email"),
		Dept:     str("dept"),
		IDPSub:   str("idp_sub"),
		System:   sys,
	}, nil
}

// ---- 身份对齐器 ----

type proxyConfig struct {
	Upstream           *url.URL
	Issuer             string
	Audience           string
	JWKSURL            string
	JWTHeader          string // 空表示 Authorization: Bearer
	UpstreamAuthHeader string // 如 X-Redmine-API-Key 或 Authorization
	UpstreamAuthValue  string
	ImpersonateHeader  string // 如 X-Redmine-Switch-User / Sudo / X-Legacy-User
	UserMap            map[string]string
	LookupMode         string // none | redmine
	AllowUsernameMatch bool
	BlockedPaths       []string
	OpenAPIBytes       []byte
	CacheTTL           time.Duration
}

type redmineUserEntry struct {
	ID     int    `json:"id"`
	Login  string `json:"login"`
	Mail   string `json:"mail"`
	Status int    `json:"status"`
}

type giteaUserEntry struct {
	ID            int    `json:"id"`
	Login         string `json:"login"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	Active        bool   `json:"active"`
	ProhibitLogin bool   `json:"prohibit_login"`
}

type espocrmUserEntry struct {
	ID           string `json:"id"`
	UserName     string `json:"userName"`
	EmailAddress string `json:"emailAddress"`
	IsActive     bool   `json:"isActive"`
	Type         string `json:"type"`
	APIKey       string `json:"apiKey"`
}

type legacyProxy struct {
	cfg   proxyConfig
	ks    *jwksCache
	hc    *http.Client
	rev   *httputil.ReverseProxy
	mu    sync.Mutex
	cache map[string]cachedEntry
}

type cachedEntry struct {
	login    string
	secret   string
	active   bool
	notFound bool
	expires  time.Time
}

func (p *legacyProxy) cacheSet(key string, entry cachedEntry) {
	if p.cfg.CacheTTL <= 0 {
		return
	}
	entry.expires = time.Now().Add(p.cfg.CacheTTL)
	p.mu.Lock()
	p.cache[key] = entry
	p.mu.Unlock()
}

func isEspoCRMAPIUser(userType string) bool {
	return strings.EqualFold(strings.TrimSpace(userType), "api")
}

func newLegacyProxy(cfg proxyConfig) *legacyProxy {
	hc := &http.Client{Timeout: 15 * time.Second}
	if cfg.JWKSURL == "" {
		cfg.JWKSURL = strings.TrimRight(cfg.Issuer, "/") + "/.well-known/jwks.json"
	}
	if cfg.LookupMode == "espocrm" && cfg.ImpersonateHeader == "" {
		cfg.ImpersonateHeader = "X-Api-Key"
	}
	if len(cfg.BlockedPaths) == 0 {
		switch cfg.LookupMode {
		case "redmine":
			// 阻止通过代理访问会返回个人 api_key 的敏感接口
			cfg.BlockedPaths = []string{"/my/account"}
		case "gitea":
			// 阻止通过代理签发个人 PAT、管理 OAuth2 应用或调用管理员接口
			cfg.BlockedPaths = []string{
				"/api/v1/user/applications/oauth2",
				"/api/v1/admin/",
				"/api/v1/users/",
			}
		case "espocrm":
			cfg.BlockedPaths = []string{
				"/api/v1/user/",
				"/api/v1/apiuser/",
				"/api/v1/portaluser/",
				"/api/v1/role/",
				"/api/v1/team/",
				"/api/v1/admin/",
				"/api/v1/settings/",
				"/api/v1/authtoken/",
				"/api/v1/authlogrecord/",
				"/api/v1/actionhistoryrecord/",
			}
		}
	}
	p := &legacyProxy{
		cfg:   cfg,
		ks:    &jwksCache{url: cfg.JWKSURL, hc: hc},
		hc:    hc,
		cache: map[string]cachedEntry{},
	}
	rev := httputil.NewSingleHostReverseProxy(cfg.Upstream)
	origDirector := rev.Director
	rev.Director = func(req *http.Request) {
		origDirector(req)
		req.Host = cfg.Upstream.Host
	}
	p.rev = rev
	return p
}

func (p *legacyProxy) resolveLegacyUser(ctx context.Context, c *jwtClaims) (string, string, error) {
	if c.System {
		return "", "", errors.New("系统令牌不允许访问业务数据接口")
	}

	// Tier 1：显式映射表（idp_sub > sub > preferred_username > email）
	var mapped string
	for _, k := range []string{c.IDPSub, c.Sub, c.Username, c.Email} {
		nk := strings.ToLower(strings.TrimSpace(k))
		if nk == "" {
			continue
		}
		if v, ok := p.cfg.UserMap[nk]; ok {
			mapped = v
			break
		}
	}

	switch p.cfg.LookupMode {
	case "redmine":
		if mapped != "" {
			if err := p.verifyRedmineActive(ctx, mapped); err != nil {
				return "", "", err
			}
			return mapped, "", nil
		}
		if email := strings.ToLower(strings.TrimSpace(c.Email)); email != "" {
			login, err := p.lookupRedmineByEmail(ctx, email)
			if err != nil {
				return "", "", err
			}
			if login != "" {
				return login, "", nil
			}
		}
		if p.cfg.AllowUsernameMatch && strings.TrimSpace(c.Username) != "" {
			u := strings.TrimSpace(c.Username)
			if err := p.verifyRedmineActive(ctx, u); err != nil {
				return "", "", err
			}
			return u, "", nil
		}
		return "", "", fmt.Errorf("账号 %q 未在 Redmine 中找到匹配用户", c.Username)
	case "gitea":
		if mapped != "" {
			if err := p.verifyGiteaActive(ctx, mapped); err != nil {
				return "", "", err
			}
			return mapped, "", nil
		}
		if email := strings.ToLower(strings.TrimSpace(c.Email)); email != "" {
			login, err := p.lookupGiteaByEmail(ctx, email)
			if err != nil {
				return "", "", err
			}
			if login != "" {
				return login, "", nil
			}
		}
		if p.cfg.AllowUsernameMatch && strings.TrimSpace(c.Username) != "" {
			u := strings.TrimSpace(c.Username)
			if err := p.verifyGiteaActive(ctx, u); err != nil {
				return "", "", err
			}
			return u, "", nil
		}
		return "", "", fmt.Errorf("账号 %q 未在 Gitea 中找到匹配用户", c.Username)
	case "espocrm":
		if mapped != "" {
			login, apiKey, err := p.verifyEspoCRMActive(ctx, mapped)
			if err != nil {
				return "", "", err
			}
			return login, apiKey, nil
		}
		if email := strings.ToLower(strings.TrimSpace(c.Email)); email != "" {
			login, apiKey, err := p.lookupEspoCRMByEmail(ctx, email)
			if err != nil {
				return "", "", err
			}
			if login != "" {
				return login, apiKey, nil
			}
		}
		if p.cfg.AllowUsernameMatch && strings.TrimSpace(c.Username) != "" {
			login, apiKey, err := p.verifyEspoCRMActive(ctx, strings.TrimSpace(c.Username))
			if err != nil {
				return "", "", err
			}
			return login, apiKey, nil
		}
		return "", "", fmt.Errorf("账号 %q 未在 EspoCRM 中找到匹配用户", c.Username)
	default:
		// 通用静态映射模式（不依赖特定上游用户查询 API）
		if mapped != "" {
			return mapped, "", nil
		}
		if p.cfg.AllowUsernameMatch && strings.TrimSpace(c.Username) != "" {
			return strings.TrimSpace(c.Username), "", nil
		}
		return "", "", fmt.Errorf("账号 %q 未配置老系统身份映射", c.Username)
	}
}

func (p *legacyProxy) redmineSearch(ctx context.Context, query string) ([]redmineUserEntry, error) {
	u := strings.TrimRight(p.cfg.Upstream.String(), "/") + "/users.json?name=" + url.QueryEscape(query) + "&status=*&limit=50"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if p.cfg.UpstreamAuthHeader != "" && p.cfg.UpstreamAuthValue != "" {
		req.Header.Set(p.cfg.UpstreamAuthHeader, p.cfg.UpstreamAuthValue)
	}
	resp, err := p.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("查询 Redmine 用户失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("查询 Redmine 用户返回 HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Users []redmineUserEntry `json:"users"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&doc); err != nil {
		return nil, err
	}
	return doc.Users, nil
}

func (p *legacyProxy) verifyRedmineActive(ctx context.Context, login string) error {
	key := "login:" + strings.ToLower(login)
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		if ce, ok := p.cache[key]; ok && time.Now().Before(ce.expires) {
			p.mu.Unlock()
			if !ce.active {
				return fmt.Errorf("老系统账号 %q 已停用或不存在", login)
			}
			return nil
		}
		p.mu.Unlock()
	}
	users, err := p.redmineSearch(ctx, login)
	if err != nil {
		return err
	}
	var found *redmineUserEntry
	for i := range users {
		if strings.EqualFold(strings.TrimSpace(users[i].Login), login) {
			found = &users[i]
			break
		}
	}
	active := found != nil && found.Status == 1
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		p.cache[key] = cachedEntry{login: login, active: active, expires: time.Now().Add(p.cfg.CacheTTL)}
		p.mu.Unlock()
	}
	if found == nil {
		return fmt.Errorf("映射的 Redmine 账号 %q 不存在", login)
	}
	if found.Status != 1 {
		return fmt.Errorf("Redmine 账号 %q 已被锁定或未激活（status=%d）", login, found.Status)
	}
	return nil
}

func (p *legacyProxy) lookupRedmineByEmail(ctx context.Context, email string) (string, error) {
	key := "email:" + email
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		if ce, ok := p.cache[key]; ok && time.Now().Before(ce.expires) {
			p.mu.Unlock()
			if !ce.active {
				return "", fmt.Errorf("邮箱 %q 对应的老系统账号已停用", email)
			}
			return ce.login, nil
		}
		p.mu.Unlock()
	}
	users, err := p.redmineSearch(ctx, email)
	if err != nil {
		return "", err
	}
	var matched []redmineUserEntry
	for _, u := range users {
		if strings.EqualFold(strings.TrimSpace(u.Mail), email) {
			matched = append(matched, u)
		}
	}
	if len(matched) == 0 {
		return "", nil
	}
	if len(matched) > 1 {
		return "", fmt.Errorf("邮箱 %q 在 Redmine 中匹配到多个账号，已拒绝访问", email)
	}
	u := matched[0]
	active := u.Status == 1
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		p.cache[key] = cachedEntry{login: u.Login, active: active, expires: time.Now().Add(p.cfg.CacheTTL)}
		p.mu.Unlock()
	}
	if !active {
		return "", fmt.Errorf("Redmine 账号 %q 已被锁定或未激活（status=%d）", u.Login, u.Status)
	}
	return u.Login, nil
}

func (p *legacyProxy) giteaAdminUsers(ctx context.Context) ([]giteaUserEntry, error) {
	base := strings.TrimRight(p.cfg.Upstream.String(), "/")
	var all []giteaUserEntry
	for page := 1; page <= 20; page++ {
		u := fmt.Sprintf("%s/api/v1/admin/users?page=%d&limit=50", base, page)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		if p.cfg.UpstreamAuthHeader != "" && p.cfg.UpstreamAuthValue != "" {
			req.Header.Set(p.cfg.UpstreamAuthHeader, p.cfg.UpstreamAuthValue)
		}
		resp, err := p.hc.Do(req)
		if err != nil {
			return nil, fmt.Errorf("查询 Gitea 用户失败：%w", err)
		}
		var batch []giteaUserEntry
		decErr := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&batch)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("查询 Gitea 用户返回 HTTP %d", resp.StatusCode)
		}
		if decErr != nil {
			return nil, decErr
		}
		all = append(all, batch...)
		if len(batch) < 50 {
			break
		}
	}
	return all, nil
}

func (g giteaUserEntry) name() string {
	if strings.TrimSpace(g.Login) != "" {
		return strings.TrimSpace(g.Login)
	}
	return strings.TrimSpace(g.Username)
}

func (p *legacyProxy) verifyGiteaActive(ctx context.Context, login string) error {
	key := "gitea:login:" + strings.ToLower(login)
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		if ce, ok := p.cache[key]; ok && time.Now().Before(ce.expires) {
			p.mu.Unlock()
			if !ce.active {
				return fmt.Errorf("Gitea 账号 %q 已停用或禁止登录", login)
			}
			return nil
		}
		p.mu.Unlock()
	}
	users, err := p.giteaAdminUsers(ctx)
	if err != nil {
		return err
	}
	var found *giteaUserEntry
	for i := range users {
		if strings.EqualFold(users[i].name(), login) {
			found = &users[i]
			break
		}
	}
	active := found != nil && found.Active && !found.ProhibitLogin
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		p.cache[key] = cachedEntry{login: login, active: active, expires: time.Now().Add(p.cfg.CacheTTL)}
		p.mu.Unlock()
	}
	if found == nil {
		return fmt.Errorf("映射的 Gitea 账号 %q 不存在", login)
	}
	if !found.Active || found.ProhibitLogin {
		return fmt.Errorf("Gitea 账号 %q 已被禁用或禁止登录（active=%v, prohibit_login=%v）", found.name(), found.Active, found.ProhibitLogin)
	}
	return nil
}

func (p *legacyProxy) lookupGiteaByEmail(ctx context.Context, email string) (string, error) {
	key := "gitea:email:" + email
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		if ce, ok := p.cache[key]; ok && time.Now().Before(ce.expires) {
			p.mu.Unlock()
			if !ce.active {
				return "", fmt.Errorf("邮箱 %q 对应的 Gitea 账号已禁用", email)
			}
			return ce.login, nil
		}
		p.mu.Unlock()
	}
	users, err := p.giteaAdminUsers(ctx)
	if err != nil {
		return "", err
	}
	var matched []giteaUserEntry
	for _, u := range users {
		if strings.EqualFold(strings.TrimSpace(u.Email), email) {
			matched = append(matched, u)
		}
	}
	if len(matched) == 0 {
		return "", nil
	}
	if len(matched) > 1 {
		return "", fmt.Errorf("邮箱 %q 在 Gitea 中匹配到多个账号，已拒绝访问", email)
	}
	u := matched[0]
	active := u.Active && !u.ProhibitLogin
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		p.cache[key] = cachedEntry{login: u.name(), active: active, expires: time.Now().Add(p.cfg.CacheTTL)}
		p.mu.Unlock()
	}
	if !active {
		return "", fmt.Errorf("Gitea 账号 %q 已被禁用或禁止登录（active=%v, prohibit_login=%v）", u.name(), u.Active, u.ProhibitLogin)
	}
	return u.name(), nil
}

func (p *legacyProxy) espocrmUsersWhere(ctx context.Context, attr, value string) ([]espocrmUserEntry, error) {
	base := strings.TrimRight(p.cfg.Upstream.String(), "/")
	var all []espocrmUserEntry
	for offset := 0; ; offset += 200 {
		q := url.Values{}
		q.Set("maxSize", "200")
		q.Set("offset", fmt.Sprintf("%d", offset))
		if attr != "" {
			q.Set("where[0][type]", "equals")
			q.Set("where[0][attribute]", attr)
			q.Set("where[0][value]", value)
		}
		u := base + "/api/v1/User?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		if p.cfg.UpstreamAuthHeader != "" && p.cfg.UpstreamAuthValue != "" {
			req.Header.Set(p.cfg.UpstreamAuthHeader, p.cfg.UpstreamAuthValue)
		}
		resp, err := p.hc.Do(req)
		if err != nil {
			return nil, fmt.Errorf("查询 EspoCRM 用户失败：%w", err)
		}
		var doc struct {
			List []espocrmUserEntry `json:"list"`
		}
		decErr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&doc)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("查询 EspoCRM 用户返回 HTTP %d", resp.StatusCode)
		}
		if decErr != nil {
			return nil, decErr
		}
		all = append(all, doc.List...)
		if len(doc.List) < 200 || offset >= 10000 {
			break
		}
	}
	return all, nil
}

func (p *legacyProxy) espocrmUserByID(ctx context.Context, id string) (*espocrmUserEntry, error) {
	base := strings.TrimRight(p.cfg.Upstream.String(), "/")
	u := base + "/api/v1/User/" + url.PathEscape(id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if p.cfg.UpstreamAuthHeader != "" && p.cfg.UpstreamAuthValue != "" {
		req.Header.Set(p.cfg.UpstreamAuthHeader, p.cfg.UpstreamAuthValue)
	}
	resp, err := p.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("查询 EspoCRM 用户详情失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("查询 EspoCRM 用户详情返回 HTTP %d", resp.StatusCode)
	}
	var entry espocrmUserEntry
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&entry); err != nil {
		return nil, err
	}
	return &entry, nil
}

func (p *legacyProxy) espocrmDetail(ctx context.Context, found *espocrmUserEntry, cacheKey string) (string, string, error) {
	detail, err := p.espocrmUserByID(ctx, found.ID)
	if err != nil {
		return "", "", err
	}
	apiKey := strings.TrimSpace(detail.APIKey)
	isAPI := strings.TrimSpace(detail.Type) == "" || isEspoCRMAPIUser(detail.Type)
	active := detail.IsActive && isAPI && apiKey != ""
	p.cacheSet(cacheKey, cachedEntry{login: detail.UserName, secret: apiKey, active: active})
	if !detail.IsActive {
		return "", "", fmt.Errorf("EspoCRM 账号 %q 已停用", detail.UserName)
	}
	if !isAPI {
		return "", "", fmt.Errorf("EspoCRM 账号 %q 不是 API User（type=%s）", detail.UserName, detail.Type)
	}
	if apiKey == "" {
		return "", "", fmt.Errorf("EspoCRM 账号 %q 未配置 apiKey", detail.UserName)
	}
	return detail.UserName, apiKey, nil
}

func (p *legacyProxy) verifyEspoCRMActive(ctx context.Context, username string) (string, string, error) {
	key := "espocrm:user:" + strings.ToLower(username)
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		if ce, ok := p.cache[key]; ok && time.Now().Before(ce.expires) {
			p.mu.Unlock()
			if !ce.active || ce.secret == "" {
				return "", "", fmt.Errorf("EspoCRM 账号 %q 已停用、非 API User 或未配置 apiKey", username)
			}
			return ce.login, ce.secret, nil
		}
		p.mu.Unlock()
	}
	users, err := p.espocrmUsersWhere(ctx, "userName", username)
	if err != nil {
		return "", "", err
	}
	var found *espocrmUserEntry
	for i := range users {
		if strings.EqualFold(strings.TrimSpace(users[i].UserName), username) {
			found = &users[i]
			break
		}
	}
	if found == nil {
		p.cacheSet(key, cachedEntry{active: false})
		return "", "", fmt.Errorf("映射的 EspoCRM 账号 %q 不存在", username)
	}
	return p.espocrmDetail(ctx, found, key)
}

func (p *legacyProxy) lookupEspoCRMByEmail(ctx context.Context, email string) (string, string, error) {
	key := "espocrm:email:" + email
	if p.cfg.CacheTTL > 0 {
		p.mu.Lock()
		if ce, ok := p.cache[key]; ok && time.Now().Before(ce.expires) {
			p.mu.Unlock()
			if ce.notFound {
				return "", "", nil
			}
			if !ce.active || ce.secret == "" {
				return "", "", fmt.Errorf("邮箱 %q 对应的 EspoCRM API 账号不可用或存在多个匹配", email)
			}
			return ce.login, ce.secret, nil
		}
		p.mu.Unlock()
	}
	users, err := p.espocrmUsersWhere(ctx, "emailAddress", email)
	if err != nil {
		return "", "", err
	}
	var matched []espocrmUserEntry
	for _, u := range users {
		if !strings.EqualFold(strings.TrimSpace(u.EmailAddress), email) {
			continue
		}
		if strings.TrimSpace(u.Type) != "" && !isEspoCRMAPIUser(u.Type) {
			continue
		}
		matched = append(matched, u)
	}
	if len(matched) == 0 {
		p.cacheSet(key, cachedEntry{notFound: true})
		return "", "", nil
	}
	if len(matched) > 1 {
		p.cacheSet(key, cachedEntry{active: false})
		return "", "", fmt.Errorf("邮箱 %q 在 EspoCRM 中匹配到多个 API 账号，已拒绝访问", email)
	}
	return p.espocrmDetail(ctx, &matched[0], key)
}

func (p *legacyProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
		return
	}
	if r.URL.Path == "/openapi.json" && len(p.cfg.OpenAPIBytes) > 0 {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(p.cfg.OpenAPIBytes)
		return
	}
	cleanPath := strings.ToLower(path.Clean("/" + r.URL.Path))
	if strings.HasSuffix(r.URL.Path, "/") && !strings.HasSuffix(cleanPath, "/") {
		cleanPath += "/"
	}
	for _, prefix := range p.cfg.BlockedPaths {
		lowPrefix := strings.ToLower(prefix)
		if strings.HasPrefix(cleanPath, lowPrefix) || (strings.HasSuffix(lowPrefix, "/") && cleanPath == strings.TrimSuffix(lowPrefix, "/")) {
			writeProxyErr(w, http.StatusForbidden, "出于安全策略，代理禁止访问敏感凭据端点："+prefix)
			return
		}
	}

	var token string
	if p.cfg.JWTHeader == "" {
		var ok bool
		token, ok = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			token = ""
		}
	} else {
		token = r.Header.Get(p.cfg.JWTHeader)
	}
	if strings.TrimSpace(token) == "" {
		writeProxyErr(w, http.StatusUnauthorized, "缺少内功台 ee_jwt 身份令牌")
		return
	}
	claims, err := verifyEEJWT(r.Context(), p.ks, token, p.cfg.Issuer, p.cfg.Audience, time.Now())
	if err != nil {
		writeProxyErr(w, http.StatusUnauthorized, "ee_jwt 验签失败："+err.Error())
		return
	}
	legacyUser, legacySecret, err := p.resolveLegacyUser(r.Context(), claims)
	if err != nil {
		writeProxyErr(w, http.StatusForbidden, "老系统身份对齐失败："+err.Error())
		return
	}

	// 严格清洗客户端原始头，防止请求头走私或冒充他人
	r2 := r.Clone(r.Context())
	r2.Header.Del("Authorization")
	if p.cfg.JWTHeader != "" {
		r2.Header.Del(p.cfg.JWTHeader)
	}
	r2.Header.Del("X-Redmine-API-Key")
	r2.Header.Del("X-Redmine-Switch-User")
	r2.Header.Del("Sudo")
	r2.Header.Del("X-Api-Key")
	r2.Header.Del("Espo-Authorization")
	r2.Header.Del("X-Hmac-Authorization")
	if p.cfg.UpstreamAuthHeader != "" {
		r2.Header.Del(p.cfg.UpstreamAuthHeader)
	}
	r2.Header.Del(p.cfg.ImpersonateHeader)

	if p.cfg.LookupMode == "espocrm" {
		r2.Header.Set(p.cfg.ImpersonateHeader, legacySecret)
	} else {
		if p.cfg.UpstreamAuthHeader != "" && p.cfg.UpstreamAuthValue != "" {
			r2.Header.Set(p.cfg.UpstreamAuthHeader, p.cfg.UpstreamAuthValue)
		}
		r2.Header.Set(p.cfg.ImpersonateHeader, legacyUser)
	}

	p.rev.ServeHTTP(w, r2)
}

func writeProxyErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func loadUserMap(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}, nil
	}
	if strings.HasPrefix(raw, "@") {
		b, err := os.ReadFile(strings.TrimPrefix(raw, "@"))
		if err != nil {
			return nil, err
		}
		raw = string(b)
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		nk, nv := strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if nk != "" && nv != "" {
			out[nk] = nv
		}
	}
	return out, nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:9103", "代理监听地址")
	upstream := flag.String("upstream", "", "老系统上游地址，如 http://127.0.0.1:13000")
	issuer := flag.String("issuer", "", "内功台 dsh-neigong 访问地址（iss）")
	audience := flag.String("audience", "", "连接配置的 audience（aud）")
	jwksURL := flag.String("jwks-url", "", "可选 JWKS 地址，默认 <issuer>/.well-known/jwks.json")
	jwtHeader := flag.String("jwt-header", "", "ee_jwt 所在请求头，空表示 Authorization: Bearer")
	authHeader := flag.String("upstream-auth-header", "X-Redmine-API-Key", "发往老系统的服务凭据请求头")
	authValue := flag.String("upstream-auth-value", os.Getenv("LEGACY_UPSTREAM_AUTH_VALUE"), "发往老系统的服务凭据值（建议走环境变量 LEGACY_UPSTREAM_AUTH_VALUE）")
	impHeader := flag.String("impersonate-header", "X-Redmine-Switch-User", "老系统用户切换请求头（如 X-Redmine-Switch-User / Sudo / X-Legacy-User）")
	userMapRaw := flag.String("user-map", "", "JSON 映射表或 @文件路径")
	lookupMode := flag.String("lookup-mode", "redmine", "上游查询模式：redmine | gitea | espocrm | none")
	allowName := flag.Bool("allow-username-match", false, "是否允许同名兜底（默认关闭）")
	openapiFile := flag.String("openapi-file", "", "可选 OpenAPI JSON 文件路径，挂载在 /openapi.json")
	cacheSec := flag.Int("cache-seconds", 15, "身份状态缓存秒数（0 表示不缓存）")
	flag.Parse()

	impSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "impersonate-header" {
			impSet = true
		}
	})
	if *lookupMode == "espocrm" && !impSet {
		*impHeader = "X-Api-Key"
	}

	if *upstream == "" || *issuer == "" || *audience == "" || *impHeader == "" {
		log.Fatal("必填参数：-upstream, -issuer, -audience, -impersonate-header")
	}
	u, err := url.Parse(*upstream)
	if err != nil || u.Scheme == "" || u.Host == "" {
		log.Fatalf("非法 upstream：%s", *upstream)
	}
	umap, err := loadUserMap(*userMapRaw)
	if err != nil {
		log.Fatalf("解析 -user-map 失败：%v", err)
	}
	var spec []byte
	if *openapiFile != "" {
		spec, err = os.ReadFile(*openapiFile)
		if err != nil {
			log.Fatalf("读取 -openapi-file 失败：%v", err)
		}
	}

	p := newLegacyProxy(proxyConfig{
		Upstream:           u,
		Issuer:             strings.TrimRight(*issuer, "/"),
		Audience:           *audience,
		JWKSURL:            *jwksURL,
		JWTHeader:          *jwtHeader,
		UpstreamAuthHeader: *authHeader,
		UpstreamAuthValue:  *authValue,
		ImpersonateHeader:  *impHeader,
		UserMap:            umap,
		LookupMode:         *lookupMode,
		AllowUsernameMatch: *allowName,
		OpenAPIBytes:       spec,
		CacheTTL:           time.Duration(*cacheSec) * time.Second,
	})
	log.Printf("legacy-http-proxy listening on %s -> %s (aud=%s, impersonate=%s, lookup=%s)", *addr, u.String(), *audience, *impHeader, *lookupMode)
	srv := &http.Server{Addr: *addr, Handler: p, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

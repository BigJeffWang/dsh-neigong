package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testSign(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	b, _ := json.Marshal(claims)
	signed := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestLegacyProxyStripsSpoofedHeadersAndAlignsUser(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer jwks.Close()

	var seenAuth, seenSwitch, seenAuthz string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("X-Redmine-API-Key")
		seenSwitch = r.Header.Get("X-Redmine-Switch-User")
		seenAuthz = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	p := newLegacyProxy(proxyConfig{
		Upstream:           u,
		Issuer:             jwks.URL,
		Audience:           "legacy-crm",
		JWKSURL:            jwks.URL,
		UpstreamAuthHeader: "X-Redmine-API-Key",
		UpstreamAuthValue:  "svc-secret",
		ImpersonateHeader:  "X-Redmine-Switch-User",
		UserMap:            map[string]string{"alice": "legacy_emp_001"},
		LookupMode:         "none",
	})
	proxyTS := httptest.NewServer(p)
	defer proxyTS.Close()

	// 1. 合法员工令牌，即使客户端尝试伪造 X-Redmine-Switch-User: admin，也会被清洗并覆写为 legacy_emp_001
	tok := testSign(t, key, map[string]any{
		"iss": jwks.URL, "aud": "legacy-crm", "sub": "10", "preferred_username": "alice",
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	req, _ := http.NewRequest(http.MethodGet, proxyTS.URL+"/issues.json", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-Redmine-Switch-User", "admin")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || seenAuth != "svc-secret" || seenSwitch != "legacy_emp_001" || seenAuthz != "" {
		t.Fatalf("unexpected proxy result: code=%d auth=%q switch=%q authz=%q", resp.StatusCode, seenAuth, seenSwitch, seenAuthz)
	}

	// 2. 未映射用户 -> 403 拒绝
	tokUnmapped := testSign(t, key, map[string]any{
		"iss": jwks.URL, "aud": "legacy-crm", "sub": "99", "preferred_username": "frank",
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	req2, _ := http.NewRequest(http.MethodGet, proxyTS.URL+"/issues.json", nil)
	req2.Header.Set("Authorization", "Bearer "+tokUnmapped)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("unmapped user expected 403, got %d", resp2.StatusCode)
	}

	// 3. 系统令牌（sys=true）-> 403 拒绝访问数据接口
	tokSys := testSign(t, key, map[string]any{
		"iss": jwks.URL, "aud": "legacy-crm", "sub": "system", "sys": true,
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	req3, _ := http.NewRequest(http.MethodGet, proxyTS.URL+"/issues.json", nil)
	req3.Header.Set("Authorization", "Bearer "+tokSys)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusForbidden {
		t.Fatalf("system token expected 403, got %d", resp3.StatusCode)
	}
}

func TestLegacyProxyGiteaLookupAndRevocation(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer jwks.Close()

	var lastSudo, lastAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/admin/users" {
			_ = json.NewEncoder(w).Encode([]giteaUserEntry{
				{ID: 1, Login: "git_emp_001", Email: "alice@acme.local", Active: true, ProhibitLogin: false},
				{ID: 2, Login: "git_emp_002", Email: "bob@acme.local", Active: true, ProhibitLogin: false},
				{ID: 3, Login: "git_resigned_005", Email: "eve@acme.local", Active: true, ProhibitLogin: true},
				{ID: 4, Login: "git_inactive", Email: "inactive@acme.local", Active: false, ProhibitLogin: false},
			})
			return
		}
		lastSudo = r.Header.Get("Sudo")
		lastAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	p := newLegacyProxy(proxyConfig{
		Upstream:           u,
		Issuer:             jwks.URL,
		Audience:           "gitea-api",
		JWKSURL:            jwks.URL,
		UpstreamAuthHeader: "Authorization",
		UpstreamAuthValue:  "token gitea-admin-pat",
		ImpersonateHeader:  "Sudo",
		UserMap:            map[string]string{"alice": "git_emp_001", "eve": "git_resigned_005"},
		LookupMode:         "gitea",
	})
	proxyTS := httptest.NewServer(p)
	defer proxyTS.Close()

	doCall := func(username, email, path string) int {
		tok := testSign(t, key, map[string]any{
			"iss": jwks.URL, "aud": "gitea-api", "sub": "1",
			"preferred_username": username, "email": email,
			"exp": time.Now().Add(time.Minute).Unix(),
		})
		req, _ := http.NewRequest(http.MethodGet, proxyTS.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	if code := doCall("alice", "alice@acme.local", "/api/v1/user/repos"); code != 200 || lastSudo != "git_emp_001" || lastAuth != "token gitea-admin-pat" {
		t.Fatalf("alice expected 200 sudo=git_emp_001, got code=%d sudo=%q auth=%q", code, lastSudo, lastAuth)
	}
	if code := doCall("bob", "bob@acme.local", "/api/v1/user/repos"); code != 200 || lastSudo != "git_emp_002" {
		t.Fatalf("bob email lookup expected 200 sudo=git_emp_002, got code=%d sudo=%q", code, lastSudo)
	}
	if code := doCall("eve", "eve@acme.local", "/api/v1/user/repos"); code != http.StatusForbidden {
		t.Fatalf("prohibit_login eve expected 403, got %d", code)
	}
	if code := doCall("inactive", "inactive@acme.local", "/api/v1/user/repos"); code != http.StatusForbidden {
		t.Fatalf("inactive user expected 403, got %d", code)
	}
	// Blocked sensitive endpoints
	for _, blocked := range []string{"/api/v1/user/applications/oauth2", "/api/v1/admin/users", "/api/v1/users/git_emp_001/tokens"} {
		if code := doCall("alice", "alice@acme.local", blocked); code != http.StatusForbidden {
			t.Fatalf("sensitive path %s expected 403, got %d", blocked, code)
		}
	}
}

func TestLegacyProxyEspoCRMLookupAndRevocation(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer jwks.Close()

	users := []espocrmUserEntry{
		{ID: "u1", UserName: "crm_emp_001", EmailAddress: "alice@acme.local", IsActive: true, Type: "api", APIKey: "key-alice"},
		{ID: "u2-web", UserName: "bob", EmailAddress: "bob@acme.local", IsActive: true, Type: "regular", APIKey: ""},
		{ID: "u2", UserName: "crm_emp_002", EmailAddress: "bob@acme.local", IsActive: true, Type: "api", APIKey: "key-bob"},
		{ID: "u3", UserName: "crm_dup_a", EmailAddress: "dup@acme.local", IsActive: true, Type: "api", APIKey: "key-dup-a"},
		{ID: "u4", UserName: "crm_dup_b", EmailAddress: "dup@acme.local", IsActive: true, Type: "api", APIKey: "key-dup-b"},
		{ID: "u5", UserName: "crm_resigned_005", EmailAddress: "eve@acme.local", IsActive: false, Type: "api", APIKey: "key-eve"},
		{ID: "u6", UserName: "crm_nokey_006", EmailAddress: "nokey@acme.local", IsActive: true, Type: "api", APIKey: ""},
	}
	var lastAPIKey, lastAuth, lastEspoAuth, lastHmac string
	var userListCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/User" {
			userListCalls.Add(1)
			q := r.URL.Query()
			if q.Get("where[0][type]") != "equals" {
				t.Errorf("expected where[0][type]=equals, got %q", q.Get("where[0][type]"))
			}
			attr := q.Get("where[0][attribute]")
			val := q.Get("where[0][value]")
			list := make([]espocrmUserEntry, 0, len(users))
			for _, u := range users {
				switch attr {
				case "userName":
					if !strings.EqualFold(u.UserName, val) {
						continue
					}
				case "emailAddress":
					if !strings.EqualFold(u.EmailAddress, val) {
						continue
					}
				}
				list = append(list, espocrmUserEntry{ID: u.ID, UserName: u.UserName, EmailAddress: u.EmailAddress, IsActive: u.IsActive, Type: u.Type})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"list": list})
			return
		}
		for _, u := range users {
			if r.URL.Path == "/api/v1/User/"+u.ID {
				_ = json.NewEncoder(w).Encode(u)
				return
			}
		}
		lastAPIKey = r.Header.Get("X-Api-Key")
		lastAuth = r.Header.Get("Authorization")
		lastEspoAuth = r.Header.Get("Espo-Authorization")
		lastHmac = r.Header.Get("X-Hmac-Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	p := newLegacyProxy(proxyConfig{
		Upstream:           u,
		Issuer:             jwks.URL,
		Audience:           "espocrm-api",
		JWKSURL:            jwks.URL,
		UpstreamAuthHeader: "Authorization",
		UpstreamAuthValue:  "Basic YWRtaW46c2VjcmV0",
		UserMap:            map[string]string{"alice": "crm_emp_001", "eve": "crm_resigned_005", "nokey": "crm_nokey_006", "webonly": "bob"},
		LookupMode:         "espocrm",
		CacheTTL:           time.Minute,
	})
	proxyTS := httptest.NewServer(p)
	defer proxyTS.Close()

	doCall := func(username, email, reqPath string) int {
		lastAPIKey, lastAuth, lastEspoAuth, lastHmac = "", "", "", ""
		tok := testSign(t, key, map[string]any{
			"iss": jwks.URL, "aud": "espocrm-api", "sub": "1",
			"preferred_username": username, "email": email,
			"exp": time.Now().Add(time.Minute).Unix(),
		})
		req, _ := http.NewRequest(http.MethodGet, proxyTS.URL+reqPath, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Api-Key", "spoofed-key")
		req.Header.Set("Espo-Authorization", "spoofed-espo")
		req.Header.Set("X-Hmac-Authorization", "spoofed-hmac")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	if code := doCall("alice", "alice@acme.local", "/api/v1/App/user"); code != 200 || lastAPIKey != "key-alice" || lastAuth != "" || lastEspoAuth != "" || lastHmac != "" {
		t.Fatalf("alice expected 200 key-alice with stripped auth headers, got code=%d key=%q auth=%q espo=%q hmac=%q", code, lastAPIKey, lastAuth, lastEspoAuth, lastHmac)
	}
	if code := doCall("bob", "bob@acme.local", "/api/v1/Account"); code != 200 || lastAPIKey != "key-bob" {
		t.Fatalf("bob email lookup (ignoring regular user) expected 200 key-bob, got code=%d key=%q", code, lastAPIKey)
	}
	for _, tc := range []struct {
		user, email string
	}{
		{"dup", "dup@acme.local"},
		{"eve", "eve@acme.local"},
		{"nokey", "nokey@acme.local"},
		{"webonly", "webonly@acme.local"},
		{"frank", "frank@acme.local"},
	} {
		if code := doCall(tc.user, tc.email, "/api/v1/Account"); code != http.StatusForbidden {
			t.Fatalf("%s expected 403, got %d", tc.user, code)
		}
	}

	// Verify positive and negative lookups are cached and do not trigger extra /api/v1/User queries.
	callsBefore := userListCalls.Load()
	if code := doCall("alice", "alice@acme.local", "/api/v1/Account"); code != 200 || lastAPIKey != "key-alice" {
		t.Fatalf("cached alice expected 200 key-alice, got code=%d key=%q", code, lastAPIKey)
	}
	for _, tc := range []struct {
		user, email string
	}{
		{"frank", "frank@acme.local"},
		{"dup", "dup@acme.local"},
		{"eve", "eve@acme.local"},
	} {
		if code := doCall(tc.user, tc.email, "/api/v1/Account"); code != http.StatusForbidden {
			t.Fatalf("cached %s expected 403, got %d", tc.user, code)
		}
	}
	if got := userListCalls.Load(); got != callsBefore {
		t.Fatalf("expected cached lookups to avoid /api/v1/User queries, calls went from %d to %d", callsBefore, got)
	}

	for _, blocked := range []string{
		"/api/v1/User",
		"/api/v1/user",
		"/api/v1/User/u1",
		"/api/v1/ApiUser",
		"/api/v1/PortalUser",
		"/api/v1/Role",
		"/api/v1/Team",
		"/api/v1/Settings",
		"/api/v1/Admin/rebuild",
		"/api/v1/AuthToken",
		"/api/v1/Account/../User",
	} {
		if code := doCall("alice", "alice@acme.local", blocked); code != http.StatusForbidden {
			t.Fatalf("sensitive path %s expected 403, got %d", blocked, code)
		}
	}
	for _, allowed := range []string{"/api/v1/App/user", "/api/v1/UserData", "/api/v1/TeamTarget"} {
		if code := doCall("alice", "alice@acme.local", allowed); code != http.StatusOK {
			t.Fatalf("non-sensitive prefix-sharing path %s expected 200, got %d", allowed, code)
		}
	}
}

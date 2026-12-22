package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// 公开演示站（DSH_NEIGONG_DEMO_MODE）：所有访客共用初始管理员账号，数据由 deploy/demo 的脚本定期清空重来。
// 这里只防两类事：一是有人把别人锁在外面（改密码、停用账号、改角色、接企业目录），
// 二是有人把演示站当跳板或网盘（对外请求、上传 npm 包、同步上游）。其余随便改，重置后就回来了。

// DemoSite 是演示站的配置；Server 的 opts.DemoSite 为 nil 表示正常部署。
type DemoSite struct {
	// 登录页上显示的演示账号
	Username string
	Password string
	// 给访客看的重置周期说明，如「每 6 小时」；空则不显示
	Reset string
	// 实际的重置间隔，和 crontab 一致（如 6h 对应 0 */6 * * *）；用来给访客算下次重置时间。0 表示不算
	ResetEvery time.Duration
	// 介绍视频所在目录（intro-zh.mp4、intro-en.mp4），首页播放；空则不显示
	VideoDir string
	// 访问统计追加到这个文件，每行一个 JSON；空则不记。放在数据目录和日志轮换之外，重置不清它
	StatsFile string
	// 允许演示站额外拨号的伴随容器白名单（host:port，如 neigong-demo-erp:9001）；仍强制解析到私有/回环 IP（拒绝公网与 169.254.0.0/16 云元数据）
	AllowedHosts []string
	// 演示站登录页展示的已对接真实老系统入口列表（JSON 数组）
	SystemsJSON string
	// 开启体验码准入模式：桌面端需凭专属体验码登录（一码一号，每人 ¥5 预算硬停）；Web 管理后台仍开放 admin 只读参观（无付费模型预算）。
	TrialCodeRequired bool
	// 体验码签发/扩容/吊销的私密运维令牌（仅保存在服务端 demo.env，绝不暴露给公开只读 admin 会话）
	TrialAdminToken string
	// 微信二维码图片路径（通过 GET /demo/wechat-qr.png 提供，用于反馈与商务联系）
	WechatQRPath string
	// 飞书开源交流群二维码图片路径（通过 GET /demo/feishu-qr.png 提供，用于扫码入群取体验口令）
	FeishuQRPath string
	// 社群公告体验口令列表：支持用户输入固定群口令，由服务端按设备自动签发独立 ¥5 账号
	GroupPasscodes []string
	// 群口令 24 小时内全站最多自动签发的新账号数（<=0 默认 50）
	GroupDailyCap int
	// 群口令 24 小时内单 IP 最多自动签发的新账号数（<=0 默认 3）
	GroupIPDailyCap int
	// dsh-neigong 自己监听的端口：对外请求只许连本机的这个端口（示例连接就是连自己）
	selfPort string
}

type demoExternalSystem struct {
	Name string `json:"name"`
	Tag  string `json:"tag,omitempty"`
	URL  string `json:"url"`
	Desc string `json:"desc,omitempty"`
}

// demoSiteBlocked 是演示站里硬锁死的接口（按路由表里的 pattern）。
// 原则：管理后台所有配置、账号、额度、密钥、权限、模型、连接与系统参数的写操作一律只读保护，
// 防止多人共用演示站时把系统玩坏或签发外部 API Key 盗刷模型；
// 同时完整开放：全站只读浏览、桌面/网页应用工作台交互、MCP 工具调用、写前人工确认、应用自带业务数据表、⌘J 只读问询与权限仿真。
var demoSiteBlocked = map[string]bool{
	// 1. 账号、密码、注册、额度与 SCIM（防锁死他人、防调高费用/Token 额度、防删改员工）
	"POST /api/auth/password":                           true,
	"POST /api/auth/register":                           true,
	"POST /api/admin/users":                             true,
	"PATCH /api/admin/users/{id}":                       true,
	"PUT /api/admin/users/{id}/roles":                   true,
	"PATCH /api/admin/users/{id}/quota":                 true,
	"POST /api/admin/users/{id}/identities":             true,
	"DELETE /api/admin/users/{id}/identities/{identId}": true,
	"POST /api/admin/users/{id}/transfer-cleanup":       true,
	"POST /scim/v2/Users":                               true,
	"PUT /scim/v2/Users/{id}":                           true,
	"PATCH /scim/v2/Users/{id}":                         true,
	"DELETE /scim/v2/Users/{id}":                        true,

	// 2. 密钥、令牌、API 客户端与邀请码（彻底堵死自助创建外部 API Key 白嫖模型，也防踢掉所有在线体验者）
	"POST /api/me/keys":                   true,
	"DELETE /api/me/keys/{id}":            true,
	"POST /api/me/tokens":                 true,
	"DELETE /api/me/tokens/{id}":          true,
	"POST /api/me/npm-tokens":             true,
	"DELETE /api/me/npm-tokens/{id}":      true,
	"POST /api/admin/keys":                true,
	"DELETE /api/admin/keys/{id}":         true,
	"POST /api/admin/tokens":              true,
	"POST /api/admin/tokens/revoke":       true,
	"POST /api/admin/clients":             true,
	"DELETE /api/admin/clients/{id}":      true,
	"POST /api/admin/clients/{id}/rotate": true,
	"POST /api/admin/invites":             true,
	"DELETE /api/admin/invites/{id}":      true,
	"DELETE /api/admin/npm-tokens/{id}":   true,

	// 3. 角色、权限点与组织架构（防破坏应用部门下发与 RBAC 权限树）
	"POST /api/admin/permissions":                   true,
	"DELETE /api/admin/permissions/{code}":          true,
	"POST /api/admin/roles":                         true,
	"PATCH /api/admin/roles/{id}":                   true,
	"DELETE /api/admin/roles/{id}":                  true,
	"POST /api/admin/org/departments":               true,
	"PATCH /api/admin/org/departments/{id}":         true,
	"POST /api/admin/org/departments/{id}/change":   true,
	"POST /api/admin/org/projects":                  true,
	"PUT /api/admin/org/projects/{id}":              true,
	"PUT /api/admin/org/users/{id}/appointments":    true,
	"PUT /api/admin/org/users/{id}/reporting":       true,
	"POST /api/admin/org/review-delegations":        true,
	"DELETE /api/admin/org/review-delegations/{id}": true,

	// 4. 模型供应商与模型管理（禁止新增/修改/删除体验站模型及单价）
	"POST /api/admin/providers":            true,
	"PATCH /api/admin/providers/{id}":      true,
	"DELETE /api/admin/providers/{id}":     true,
	"POST /api/admin/providers/{id}/check": true,
	"POST /api/admin/models":               true,
	"PATCH /api/admin/models/{id}":         true,
	"DELETE /api/admin/models/{id}":        true,
	"PUT /api/admin/models/default":        true,

	// 5. 能力中心、企业连接、共享凭据、访问规则与策略（防改坏 NocoDB/Gitea 密钥、防删应用、防加全员拒绝规则）
	"DELETE /api/admin/demo":                                       true,
	"POST /api/hub":                                                true,
	"PATCH /api/hub/{id}":                                          true,
	"PUT /api/hub/{id}/ownership":                                  true,
	"DELETE /api/hub/{id}":                                         true,
	"POST /api/hub/{id}/versions":                                  true,
	"POST /api/hub/import":                                         true,
	"POST /api/hub/{id}/submit":                                    true,
	"POST /api/org/app-reviews/{id}":                               true,
	"POST /api/org/app-reviews/{id}/availability":                  true,
	"POST /api/admin/hub/review":                                   true,
	"POST /api/admin/hub/scope-review":                             true,
	"PUT /api/admin/plugin-policies/{name...}":                     true,
	"PUT /api/admin/connections/{id}/shared-credentials/{name}":    true,
	"DELETE /api/admin/connections/{id}/shared-credentials/{name}": true,
	"PATCH /api/admin/connections/{id}/tools/{name}":               true,
	"POST /api/admin/connections/{id}/sync":                        true,
	"DELETE /api/admin/connections/{id}/credentials/{user}":        true,
	"PUT /api/admin/connections/{id}/identities/{user}":            true,
	"POST /api/admin/connections/{id}/identities/bulk":             true,
	"DELETE /api/admin/connections/{id}/identities/{user}":         true,
	"POST /api/me/connections":                                     true,
	"POST /api/me/connections/{id}/sync":                           true,
	"POST /api/admin/extensions/install":                           true,
	"POST /api/admin/fields":                                       true,
	"PATCH /api/admin/fields/{id}":                                 true,
	"DELETE /api/admin/fields/{id}":                                true,
	"POST /api/admin/access-rules":                                 true,
	"PUT /api/admin/access-rules/{id}":                             true,
	"DELETE /api/admin/access-rules/{id}":                          true,
	"PUT /api/admin/field-sync":                                    true,
	"PUT /api/fields/{object}/{oid}":                               true,
	"PUT /api/admin/policy":                                        true,
	"POST /api/admin/policy/preset":                                true,
	"POST /api/admin/config/changes":                               true,
	"POST /api/admin/config/changes/{id}":                          true,
	"POST /api/admin/config/changes/{id}/rollback":                 true,
	"POST /api/admin/connection-requests/{id}":                     true,
	"POST /api/me/access-requests/{id}":                            true,

	// 6. 系统全局设置、企业目录、IM 渠道、签名密钥与分发（防外连跳板与环境篡改）
	"PUT /api/admin/settings":                        true,
	"PUT /api/admin/write-confirm":                   true,
	"PUT /api/admin/brand/logo":                      true,
	"PUT /api/admin/report/params":                   true,
	"PUT /api/admin/assistant/config":                true,
	"POST /api/admin/connect/publish":                true,
	"POST /api/admin/ee-jwt/rotate":                  true,
	"PUT /api/admin/auth/ldap":                       true,
	"POST /api/admin/auth/ldap/test":                 true,
	"POST /api/admin/auth/ldap/sync":                 true,
	"POST /api/admin/auth/directory/matches":         true,
	"PUT /api/admin/auth/oidc":                       true,
	"POST /api/admin/auth/oidc/test":                 true,
	"POST /api/admin/auth/feishu/sync":               true,
	"POST /api/admin/im/channels":                    true,
	"PATCH /api/admin/im/channels/{id}":              true,
	"DELETE /api/admin/im/channels/{id}":             true,
	"POST /api/admin/im/channels/{id}/test":          true,
	"POST /api/admin/im/channels/{id}/reconnect":     true,
	"POST /api/admin/im/bindings":                    true,
	"DELETE /api/admin/im/bindings/{id}":             true,
	"POST /api/admin/signing/rotate":                 true,
	"POST /api/admin/signing/resign":                 true,
	"DELETE /api/admin/signing/keys/{kid}":           true,
	"PATCH /api/admin/packages/{name...}":            true,
	"POST /api/admin/review":                         true,
	"POST /api/me/packages":                          true,
	"POST /api/agent/packages":                       true,
	"POST /api/me/import-requests":                   true,
	"POST /api/admin/upstream/sync":                  true,
	"POST /api/admin/upstream/check-updates":         true,
	"POST /api/admin/upstream/import":                true,
	"PUT /api/admin/market-binding":                  true,
	"POST /api/admin/market-binding/test":            true,
	"POST /api/admin/market-binding/import-template": true,
	"POST /api/admin/market-binding/import-skill":    true,
	"POST /api/admin/agent-releases/check":           true,
	"POST /api/admin/agent-releases/import":          true,
	"PUT /api/admin/agent-releases/push":             true,
	"POST /api/admin/agent-releases/{id}/mirror":     true,
	"POST /api/admin/agent-releases/{id}/recommend":  true,
	"DELETE /api/admin/agent-releases/{id}":          true,
}

const demoSiteMsg = "当前为公开演示站，系统配置不可修改；3 分钟私有部署即可拥有完整管理权限。"

func demoSiteRefuse(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusForbidden, demoSiteMsg)
}

// demoSiteNpmWrite：npm 源在演示站只读（不许 npm publish / login）。
func (s *Server) demoSiteNpmWrite(w http.ResponseWriter, r *http.Request) bool {
	if s.opts.DemoSite == nil || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return false
	}
	demoSiteRefuse(w, r)
	return true
}

var errDemoSiteDial = errors.New("演示站不允许访问外部地址")

func (d *DemoSite) allowedHostsMap() map[string]bool {
	allowed := map[string]bool{}
	for _, h := range d.AllowedHosts {
		if k := strings.ToLower(strings.TrimSpace(h)); k != "" {
			allowed[k] = true
		}
	}
	return allowed
}

func demoSitePeerDialer() *net.Dialer {
	return &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return errDemoSiteDial
			}
			ip := net.ParseIP(host)
			if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || (!ip.IsLoopback() && !ip.IsPrivate()) {
				return fmt.Errorf("%w：%s", errDemoSiteDial, address)
			}
			return nil
		},
	}
}

func (d *DemoSite) sqlDialContext() func(ctx context.Context, network, addr string) (net.Conn, error) {
	if d == nil {
		return nil
	}
	allowed := d.allowedHostsMap()
	peerDialer := demoSitePeerDialer()
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if len(allowed) > 0 && allowed[strings.ToLower(addr)] {
			return peerDialer.DialContext(ctx, network, addr)
		}
		return nil, fmt.Errorf("%w：%s", errDemoSiteDial, addr)
	}
}

// guard 让对外请求只能连 dsh-neigong 自己或显式白名单里的同网段私有伴随容器：
// 按真正要连的 IP 判断（DNS 解析之后），代理也一样被拦，杜绝 SSRF 和云元数据探测。
// 正常部署（d 为 nil）原样返回。
func (d *DemoSite) guard(t *http.Transport) *http.Transport {
	if d == nil {
		return t
	}
	allowed := d.allowedHostsMap()
	selfDialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return errDemoSiteDial
			}
			ip := net.ParseIP(host)
			if ip == nil || !ip.IsLoopback() || (d.selfPort != "" && port != d.selfPort) {
				return fmt.Errorf("%w：%s", errDemoSiteDial, address)
			}
			return nil
		},
	}
	peerDialer := demoSitePeerDialer()
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if len(allowed) > 0 && allowed[strings.ToLower(addr)] {
			return peerDialer.DialContext(ctx, network, addr)
		}
		return selfDialer.DialContext(ctx, network, addr)
	}
	t.Proxy = nil
	return t
}

// demoNpmHosts 是演示站 npm 源可以回源的地址：只有内置的两个公共 registry（按主机名，不认访客改的自定义上游）。
// Agent 终端装接入应用时 pnpm 可能要经 npm 源下载自己的指定版本（@pnpm/exe），回源被拦就装不上。
// npm 发布在演示站本来就关掉了，这里放开的只是公共包的只读转发。
var demoNpmHosts = map[string]bool{
	"registry.npmjs.org":             true,
	"registry.npmmirror.com":         true,
	"cdn.npmmirror.com":              true,
	"market.neigong.mediaprogram.cn": true,
}

// guardNpm 和 guard 一样只许连自己，另外放行 demoNpmHosts 的 443 端口。正常部署（d 为 nil）原样返回。
func (d *DemoSite) guardNpm(t *http.Transport) *http.Transport {
	if d == nil {
		return t
	}
	t = d.guard(t)
	guarded := t.DialContext
	open := &net.Dialer{Timeout: 10 * time.Second}
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, port, err := net.SplitHostPort(addr); err == nil && port == "443" && demoNpmHosts[strings.ToLower(host)] {
			return open.DialContext(ctx, network, addr)
		}
		return guarded(ctx, network, addr)
	}
	return t
}

type demoSiteInfo struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Reset    string `json:"reset,omitempty"`
	// 下次重置的时间点；没配 ResetEvery 时不给
	NextReset *time.Time `json:"next_reset,omitempty"`
	// 登录页上的场景卡片：以哪位示例员工的身份、打开哪个应用、问什么
	Personas []demoGuideStep `json:"personas"`
	// 有介绍视频的语言（zh / en），首页按界面语言挑一个播放；没有就不给
	Videos []string `json:"videos,omitempty"`
	// 已对接的真实老系统公网预览入口（便于访客对照验真）
	Systems []demoExternalSystem `json:"systems,omitempty"`
	// 体验码与社群入群配置（支持飞书群口令自动签发独立设备账号 + 微信反馈入口）
	TrialCodeRequired    bool   `json:"trial_code_required,omitempty"`
	TrialBudgetYuan      int    `json:"trial_budget_yuan,omitempty"`
	GroupPasscodeEnabled bool   `json:"group_passcode_enabled,omitempty"`
	FeishuQRURL          string `json:"feishu_qr_url,omitempty"`
	WechatQRURL          string `json:"wechat_qr_url,omitempty"`
	WechatTip            string `json:"wechat_tip,omitempty"`
}

// nextDemoReset 按 cron「0 */N * * *」的规律算下次重置：从当地零点起每隔 every 一次，到第二天零点重新对齐。
// 用服务器本地时区，和 cron 一致。
func nextDemoReset(now time.Time, every time.Duration) time.Time {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrow := midnight.AddDate(0, 0, 1)
	next := midnight.Add((now.Sub(midnight)/every + 1) * every)
	if next.After(tomorrow) {
		next = tomorrow
	}
	return next
}

// demoSiteInfo 给登录页和页面顶部的提示条用；正常部署返回 nil。
func (s *Server) demoSiteInfo() *demoSiteInfo {
	d := s.opts.DemoSite
	if d == nil {
		return nil
	}
	info := &demoSiteInfo{Username: d.Username, Password: d.Password, Reset: d.Reset, Personas: demoGuide(), Videos: d.videos()}
	if d.SystemsJSON != "" {
		var sys []demoExternalSystem
		if err := json.Unmarshal([]byte(d.SystemsJSON), &sys); err == nil && len(sys) > 0 {
			info.Systems = sys
		}
	}
	if d.ResetEvery > 0 {
		next := nextDemoReset(time.Now(), d.ResetEvery)
		info.NextReset = &next
	}
	if d.TrialCodeRequired {
		info.TrialCodeRequired = true
		info.TrialBudgetYuan = 5
		info.GroupPasscodeEnabled = len(d.GroupPasscodes) > 0
		info.WechatTip = "飞书扫码加入开源交流群，查看群公告体验口令即可直接登录体验"
	}
	if d.FeishuQRPath != "" {
		if st, err := os.Stat(d.FeishuQRPath); err == nil && !st.IsDir() {
			info.FeishuQRURL = "/demo/feishu-qr.png"
		}
	}
	if d.WechatQRPath != "" {
		if st, err := os.Stat(d.WechatQRPath); err == nil && !st.IsDir() {
			info.WechatQRURL = "/demo/wechat-qr.png"
		}
	}
	return info
}

// 旧演示站的员工入口不能签发管理后台会话。
func (s *Server) handleDemoLogin(w http.ResponseWriter, r *http.Request) {
	if s.opts.DemoSite == nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeErr(w, http.StatusForbidden, consoleDenied)
}

// demoStat 记一次访客动作：点了场景卡片（persona）、打开了应用的网页版（app_open）、Agent 终端接入成功（ent_connect）。
// 只记时间、动作和对象（示例员工的用户名 / 应用名），不记 IP、浏览器或别的访客信息。
// 数据库每次重置都清空、日志只留最近一份，所以单独追加到一个文件里。正常部署不记。
func (s *Server) demoStat(event, what string) {
	d := s.opts.DemoSite
	if d == nil || d.StatsFile == "" {
		return
	}
	line, _ := json.Marshal(map[string]string{"t": time.Now().UTC().Format(time.RFC3339), "event": event, "what": what})
	// O_APPEND 下一次 Write 就是一整行，并发的请求不会写串
	f, err := os.OpenFile(d.StatsFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		s.log.Warn("写演示站统计失败", "err", err)
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}

// demoVideoLangs 是介绍视频的语言，文件名 intro-<语言>.mp4。
var demoVideoLangs = []string{"zh", "en"}

// videos 返回目录里实际有的介绍视频语言。
func (d *DemoSite) videos() []string {
	if d.VideoDir == "" {
		return nil
	}
	var out []string
	for _, l := range demoVideoLangs {
		if st, err := os.Stat(filepath.Join(d.VideoDir, "intro-"+l+".mp4")); err == nil && st.Mode().IsRegular() {
			out = append(out, l)
		}
	}
	return out
}

// handleDemoVideo 播放演示站首页的介绍视频。只认固定的文件名，不拼访客给的路径；
// http.ServeFile 支持 Range，拖进度条、手机播放都要用到。正常部署 404。
func (s *Server) handleDemoVideo(w http.ResponseWriter, r *http.Request) {
	d := s.opts.DemoSite
	lang := r.PathValue("lang")
	if d == nil || d.VideoDir == "" || !slices.Contains(demoVideoLangs, lang) {
		http.NotFound(w, r)
		return
	}
	file := filepath.Join(d.VideoDir, "intro-"+lang+".mp4")
	if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, file)
}

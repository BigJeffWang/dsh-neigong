import { useState, type FormEvent } from "react";
import { Navigate, useNavigate, useSearchParams } from "react-router";
import { ArrowRight, CircleAlert, Cpu, Download, ExternalLink, Info, KeyRound, Layers, Lock, ShieldCheck, Sparkles, Terminal } from "lucide-react";
import { EntMark } from "../components/ent-mark";
import { useAuth } from "../lib/auth";
import { isEmployeeAuthNext, safeAuthNext } from "../lib/auth-next";
import { api } from "../lib/api";
import { useApi } from "../lib/use-api";
import { Button, PasswordInput, Spinner } from "../components/ui";
import { LangSwitch } from "../components/lang-switch";
import { ThemeToggle } from "../components/theme-toggle";
import { DemoResetCountdown } from "../components/demo-reset";
import { useTranslation } from "react-i18next";
import "./login.css";

const field =
  "h-11 w-full rounded-xl border border-input bg-card px-3.5 text-sm text-foreground outline-none transition-[border-color,box-shadow,background-color] duration-150 focus:border-foreground/50 focus:ring-2 focus:ring-ring/40 dark:bg-[#2a2a2a]";
const label = "mb-2 block text-[13px] font-medium text-foreground";

export default function Login() {
  const { t, i18n } = useTranslation();
  const isZh = i18n.language.toLowerCase().startsWith("zh");
  const { user, loading, error: bootError, login, authorizeLogin } = useAuth();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const next = safeAuthNext(params.get("next"));
  const employeeAuth = isEmployeeAuthNext(next);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const methods = useApi(api.authMethods);
  const ldap = !!methods.data?.ldap;
  const sso = methods.data?.oidc ?? null;
  const demo = methods.data?.demo ?? null;
  const ssoError = params.get("oidc_error");
  const reauth = params.get("reauth") === "1";
  const manualLogin = params.get("manual") === "1";
  const hasExplicitNext = Boolean(params.get("next"));
  const demoSignedIn = Boolean(!loading && user && !reauth && demo && !employeeAuth);
  // 公开演示站根路径（无 ?next）始终展示体验门户（含微信领码二维码、三端下载与 NocoDB/Gitea 入口）；
  // 需等 authMethods 加载完毕再判定是否为演示站，避免已登录用户在首帧 methods.data 尚未返回时被提前跳回 /admin。
  if (!loading && !methods.loading && user && !reauth && (!user.auth_only || employeeAuth) && (!demo || employeeAuth || hasExplicitNext)) {
    return <Navigate to={next} replace />;
  }
  if (methods.loading && !methods.data && !employeeAuth) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-background">
        <Spinner size={20} className="text-neutral-400" />
      </main>
    );
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      if (employeeAuth) {
        await authorizeLogin(username.trim(), password);
      } else {
        await login(username.trim(), password);
      }
      navigate(next, { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const enterDemoAdmin = async () => {
    if (!demo || busy) return;
    if (demoSignedIn) {
      navigate(next, { replace: true });
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await login(demo.username, demo.password);
      navigate(next, { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  if (demo && !employeeAuth) {
    const systems = demo.systems && demo.systems.length > 0 ? demo.systems : [];
    const trialMode = !!demo.trial_code_required;
    const wechatQr = demo.wechat_qr_url;
    return (
      <main className="demo-portal">
        <div className="demo-portal-inner">
          <header className="demo-portal-header">
            <div className="flex items-center gap-2.5">
              <div className="flex h-7 w-7 items-center justify-center rounded-[7px] bg-[#111113] text-white">
                <EntMark size={16} className="text-white" />
              </div>
              <span className="text-[16px] font-semibold tracking-tight text-[#111113]">{t("common.productName")}</span>
              <span className="rounded-full border border-slate-900/10 bg-[#F5F5F7] px-2.5 py-0.5 text-[11px] font-medium text-[#52525B]">
                {isZh ? "在线实景体验站" : "Live Sandbox"}
              </span>
            </div>
            <div className="flex items-center gap-4 text-[13px] font-medium text-[#52525B]">
              <a
                href="https://vibeinging.github.io/dsh-neigong/"
                target="_blank"
                rel="noopener noreferrer"
                className="hidden transition hover:text-[#111113] sm:inline-flex sm:items-center sm:gap-1"
              >
                {isZh ? "项目官网" : "Website"} <ExternalLink size={12} />
              </a>
              <a
                href="https://market.neigong.mediaprogram.cn"
                target="_blank"
                rel="noopener noreferrer"
                className="hidden transition hover:text-[#111113] md:inline-flex md:items-center md:gap-1"
              >
                {isZh ? "严选市场" : "Market"} <ExternalLink size={12} />
              </a>
              <a
                href="https://vibeinging.github.io/dsh-neigong/enterprise/"
                target="_blank"
                rel="noopener noreferrer"
                className="hidden rounded-full border border-slate-900/14 bg-white px-3 py-1 text-xs font-medium text-[#111113] transition hover:bg-[#F5F5F7] md:inline-flex md:items-center md:gap-1"
              >
                {isZh ? "企业定制 ↗" : "Enterprise ↗"}
              </a>
              <a
                href="https://github.com/vibeinging/dsh-neigong"
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 transition hover:text-[#111113]"
              >
                GitHub <ExternalLink size={12} />
              </a>
              <LangSwitch />
            </div>
          </header>

          <div className="demo-portal-grid">
            <section className="space-y-6">
              <div className="demo-badge">
                <span className="demo-dot" aria-hidden />
                <span>
                  {demo.reset || demo.next_reset
                    ? isZh
                      ? `真实双老系统在线对接 · ${demo.reset || "定时"}自动重置`
                      : `Real Legacy Systems Connected · Resets ${demo.reset || "periodically"}`
                    : isZh
                      ? "双开源系统真实对接 · 在线实景体验"
                      : "Real Systems Connected · Live Sandbox"}
                </span>
                {demo.next_reset && (
                  <span className="text-[#71717A]">
                    · <DemoResetCountdown at={demo.next_reset} />
                  </span>
                )}
              </div>

              <div className="space-y-3">
                <h1 className="text-[clamp(1.9rem,3.2vw,2.85rem)] leading-[1.16] font-bold tracking-tight text-[#111113]">
                  {isZh ? (
                    <>
                      老系统不必重写，
                      <span className="block text-[#6E6E73]">亲手验证 AI 工作台在线运行。</span>
                    </>
                  ) : (
                    <>
                      Real systems,
                      <span className="block text-[#6E6E73]">governed live.</span>
                    </>
                  )}
                </h1>
                <p className="max-w-xl text-[15px] leading-relaxed text-[#52525B]">
                  {trialMode
                    ? isZh
                      ? "当前体验站已零改源码接入两套官方原版开源系统（NocoDB 企业业务台 + Gitea 1.22 研发库），密钥统一托管在服务端，写操作默认开启人工确认。点击右侧可直接进入管理后台，桌面客户端凭微信获取的体验口令自动开通独立账号。"
                      : "Two unmodified open-source systems (NocoDB + Gitea 1.22) are wired live with server-held tokens and write approvals. Open the Admin Console on the right, or scan WeChat for a desktop passcode."
                    : isZh
                      ? "当前体验站已零改源码接入两套官方原版开源系统（NocoDB 企业业务台 + Gitea 1.22 研发库），所有令牌锁在服务端、写前强制人工确认，内置零成本流式演示模型与只增不改审计日志。"
                      : "Two unmodified open-source systems (NocoDB + Gitea 1.22) are wired live into this sandbox with server-held tokens, write confirmation locks, append-only audit logs, and a zero-cost streaming demo assistant."}
                </p>
              </div>

              {systems.length > 0 && (
                <div className="space-y-2.5">
                  <div className="text-xs font-semibold tracking-wider text-[#71717A] uppercase">
                    {isZh ? "已真实对接的业务系统（点击新窗口打开对照）" : "Connected Live Systems (Open Side by Side)"}
                  </div>
                  <div className="grid gap-3 sm:grid-cols-2">
                    {systems.map((sys) => (
                      <a key={sys.url} href={sys.url} target="_blank" rel="noopener noreferrer" className="demo-sys-card">
                        <div className="min-w-0 space-y-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-semibold text-[#111113]">{sys.name}</span>
                            {sys.tag && (
                              <span className="rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                                {sys.tag}
                              </span>
                            )}
                          </div>
                          {sys.desc && <p className="text-xs leading-5 text-[#52525B]">{sys.desc}</p>}
                        </div>
                        <ExternalLink size={15} className="mt-0.5 shrink-0 text-[#71717A]" />
                      </a>
                    ))}
                  </div>
                </div>
              )}

              <div className="space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="text-xs font-semibold tracking-wider text-[#71717A] uppercase">
                    {trialMode
                      ? isZh
                        ? "下载 Demo 桌面端（微信口令自动开通 · 内置 6 大实景工作台）"
                        : "Download Demo Desktop App (WeChat Passcode Auto-Start · 6 Live Workbenches)"
                      : isZh
                        ? "下载开箱免登录 Demo 桌面端（自动登录 · 内置 6 大实景工作台与原库内嵌）"
                        : "Download Demo Desktop App (Auto Sign-In · 6 Live Workbenches Built In)"}
                  </div>
                  <a
                    href="https://github.com/vibeinging/dsh-neigong/releases/latest"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="text-[11.5px] font-medium text-[#111113] underline-offset-2 hover:underline"
                  >
                    {isZh ? "企业自部署标准版 ↗" : "Enterprise Standard Builds ↗"}
                  </a>
                </div>
                <div className="grid gap-2.5 sm:grid-cols-3">
                  <a
                    href="https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-mac-arm64.dmg"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="demo-sys-card !py-3 !px-3.5"
                  >
                    <div className="min-w-0">
                      <div className="text-xs font-semibold text-[#111113]">macOS Apple Silicon</div>
                      <div className="mt-0.5 text-[11px] text-[#71717A]">{trialMode ? "Demo 体验版 · M1–M4" : "Demo 免登版 · M1–M4"}</div>
                    </div>
                    <Download size={14} className="mt-0.5 shrink-0 text-[#111113]" />
                  </a>
                  <a
                    href="https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-mac-x64.dmg"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="demo-sys-card !py-3 !px-3.5"
                  >
                    <div className="min-w-0">
                      <div className="text-xs font-semibold text-[#111113]">macOS Intel</div>
                      <div className="mt-0.5 text-[11px] text-[#71717A]">{trialMode ? "Demo 体验版 · x86_64" : "Demo 免登版 · x86_64"}</div>
                    </div>
                    <Download size={14} className="mt-0.5 shrink-0 text-[#111113]" />
                  </a>
                  <a
                    href="https://github.com/vibeinging/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-win-x64-setup.exe"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="demo-sys-card !py-3 !px-3.5"
                  >
                    <div className="min-w-0">
                      <div className="text-xs font-semibold text-[#111113]">Windows x64</div>
                      <div className="mt-0.5 text-[11px] text-[#71717A]">{trialMode ? "Demo 体验版 · .exe" : "Demo 免登版 · .exe"}</div>
                    </div>
                    <Download size={14} className="mt-0.5 shrink-0 text-[#111113]" />
                  </a>
                </div>
                <p className="text-[11.5px] leading-relaxed text-[#71717A]">
                  {trialMode
                    ? isZh
                      ? "安装打开后输入微信获取的体验口令即可自动开通独立账号并进入「我的工作台」（采购风控 NocoDB、研发值班 Gitea 1.22、跨 5 系统高管驾驶舱、差旅/IT/CRM）。开源未公证构建：macOS 首次请右键选「打开」；Windows 选「更多信息 → 仍要运行」。"
                      : "Enter the trial passcode from WeChat to auto-provision your isolated workbench account across NocoDB, Gitea 1.22, Executive 5-System Cockpit, Expense, ITSM & CRM. Unsigned build: macOS right-click → Open; Windows More info → Run anyway."
                    : isZh
                      ? "打开即自动登录直达「我的工作台」，内含采购风控（NocoDB）、研发值班（Gitea 1.22）、高管驾驶舱（跨 5 系统）、差旅/IT/CRM 六大场景。开源未公证构建：macOS 首次请右键选「打开」；Windows 选「更多信息 → 仍要运行」。"
                      : "Launches straight into the live Employee Workbench with NocoDB Procurement, Gitea 1.22 R&D Ops, Executive 5-System Cockpit, Expense, ITSM & CRM. Unsigned build: macOS right-click → Open; Windows More info → Run anyway."}
                </p>
              </div>

              <div className="flex flex-wrap gap-5 pt-1 text-xs font-medium text-[#52525B]">
                <span className="inline-flex items-center gap-1.5">
                  <ShieldCheck size={14} className="text-emerald-600" />
                  {isZh ? "服务端集中托管密钥 · 全链路审计留痕" : "Server-held tokens · Full audit trail"}
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <Sparkles size={14} className="text-[#111113]" />
                  {isZh ? "进后台按 ⌘J 即可体验 AI 管理助手" : "Press ⌘J inside to try the AI admin assistant"}
                </span>
              </div>
            </section>

            <section className="demo-action-card space-y-5">
              <div>
                <h2 className="text-xl font-semibold tracking-tight text-[#111113]">
                  {isZh ? "体验管理后台" : "Explore Admin Console"}
                </h2>
                <p className="mt-1.5 text-sm leading-relaxed text-[#52525B]">
                  {isZh
                    ? "免填密码一键进入，查看企业连接、接口回放、微应用编排、组织权限与审计日志，并可按 ⌘J 试用管理助手。"
                    : "One-click access to live connections, API replay, micro-apps, RBAC, audit logs, and the ⌘J admin assistant."}
                </p>
              </div>

              {(error ?? bootError ?? ssoError) && (
                <div role="alert" className="flex items-start gap-2 rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-700">
                  <CircleAlert size={16} className="mt-0.5 shrink-0" aria-hidden />
                  <span>{error ?? bootError ?? t("ssoLogin.failed", { error: ssoError })}</span>
                </div>
              )}

              <button type="button" onClick={enterDemoAdmin} disabled={busy} className="demo-enter-btn">
                {busy ? <Spinner size={16} /> : null}
                <span>
                  {busy
                    ? isZh
                      ? "正在进入管理后台…"
                      : "Entering…"
                    : demoSignedIn
                      ? isZh
                        ? "继续体验管理后台"
                        : "Continue to Admin Console"
                      : isZh
                        ? "一键进入管理后台"
                        : "Enter Admin Console"}
                </span>
                {!busy && <ArrowRight size={17} aria-hidden />}
              </button>

              {wechatQr && (
                <div className="demo-qr-card">
                  <div className="demo-qr-frame">
                    <img
                      src={wechatQr}
                      alt={isZh ? "微信扫码获取体验口令与交流" : "Scan WeChat QR for trial passcode and feedback"}
                      className="size-[112px] rounded-md object-contain"
                    />
                    <div className="demo-qr-pop" aria-hidden="true">
                      <img src={wechatQr} alt="" />
                    </div>
                  </div>
                  <div className="min-w-0 flex-1 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-semibold text-[#111113]">
                        {isZh ? "微信扫码取体验口令" : "Scan WeChat for Passcode"}
                      </span>
                      <span className="rounded-full border border-slate-900/10 bg-white px-2 py-0.5 text-[11px] font-medium text-[#52525B]">
                        {isZh ? "备注「内功台」" : 'Note "Neigong"'}
                      </span>
                    </div>
                    <p className="text-xs leading-5 text-[#52525B]">
                      {isZh
                        ? "扫码添加微信获取桌面端体验口令，输入即可自动开通独立体验账号；也欢迎交流私有部署与企业定制（悬停二维码可放大）。"
                        : "Scan on WeChat to get your desktop trial passcode, share feedback, or discuss private deployment (hover QR to enlarge)."}
                    </p>
                  </div>
                </div>
              )}

              <div className="rounded-2xl border border-slate-900/[0.08] bg-[#F5F5F7] px-4 py-3.5 text-xs leading-6 text-[#52525B]">
                <div className="mb-1.5 flex items-center gap-1.5 font-semibold text-[#111113]">
                  <Terminal size={13} className="text-[#111113]" />
                  <span>{isZh ? "推荐 1 分钟体验路线" : "1-Minute Walkthrough"}</span>
                </div>
                <ol className="list-inside list-decimal space-y-1">
                  {trialMode ? (
                    <>
                      <li>{isZh ? "微信扫码备注「内功台」，领取桌面端体验口令" : 'Scan WeChat with note "Neigong" to get a desktop trial passcode'}</li>
                      <li>{isZh ? "下载左侧 macOS / Windows 客户端，输入口令自动开通独立账号并直达 6 大工作台" : "Download the macOS or Windows app and enter the passcode to auto-start all 6 workbenches"}</li>
                      <li>{isZh ? "点击上方按钮进入管理后台，查看 NocoDB / Gitea 连接配置与审计日志，并按 ⌘J 试用管理助手" : "Click above to open the Admin Console, inspect NocoDB / Gitea connections & audit logs, and try ⌘J"}</li>
                    </>
                  ) : (
                    <>
                      <li>{isZh ? "下载左侧 macOS / Windows 客户端，打开点击「一键进入在线体验工作台」直接用全部微应用" : "Download the macOS or Windows desktop app and click 1-Click Demo Sign-In to run all apps"}</li>
                      <li>{isZh ? "进管理后台打开「企业连接」查看 NocoDB 与 Gitea 1.22，点「回放」实时拉取业务数据与 PR" : "Open Connections in the console to replay live NocoDB & Gitea 1.22 API calls"}</li>
                      <li>{isZh ? "按 ⌘J 唤出 AI 管理助手，输入「查看当前企业连接与部门」体验流式调真实工具" : "Press ⌘J to ask the AI assistant to inspect live connections & departments"}</li>
                    </>
                  )}
                </ol>
              </div>

              {(!trialMode || manualLogin) && (
                <details className="group border-t border-slate-900/[0.08] pt-3 text-xs text-[#71717A]" open={manualLogin}>
                  <summary className="cursor-pointer select-none font-medium hover:text-[#111113]">
                    {trialMode
                      ? isZh
                        ? "使用其他账号登录"
                        : "Sign in with another account"
                      : isZh
                        ? `手动输入账号登录（默认体验账号：${demo.username} / ${demo.password}）`
                        : `Manual sign-in (${demo.username} / ${demo.password})`}
                  </summary>
                  <form onSubmit={submit} className="mt-4 space-y-3">
                    <div>
                      <label htmlFor="login-username" className="mb-1.5 block text-xs font-medium text-[#27272A]">{t("login.username")}</label>
                      <input id="login-username" className="h-10 w-full rounded-xl border border-slate-900/14 bg-[#F5F5F7] px-3 text-sm text-[#111113] outline-none focus:border-[#111113] focus:bg-white" autoComplete="username" required value={username} onChange={(e) => setUsername(e.target.value)} />
                    </div>
                    <div>
                      <label htmlFor="login-password" className="mb-1.5 block text-xs font-medium text-[#27272A]">{t("login.password")}</label>
                      <PasswordInput id="login-password" label={t("login.password")} className="h-10 w-full rounded-xl border border-slate-900/14 bg-[#F5F5F7] px-3 text-sm text-[#111113] outline-none focus:border-[#111113] focus:bg-white" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
                    </div>
                    <button type="submit" disabled={busy || !username || !password} className="h-10 w-full rounded-full border border-slate-900/14 bg-[#111113] text-sm font-semibold text-white hover:bg-[#27272A] disabled:opacity-40">
                      {t("login.submit")}
                    </button>
                  </form>
                </details>
              )}
            </section>
          </div>
        </div>
      </main>
    );
  }

  return (
    <main className="login-page">
      {/* 左侧品牌与架构展示面板（深色高对比旗舰视觉） */}
      <section className="login-art" aria-hidden="true">
        <div className="login-art-glow" />
        <div className="login-art-inner">
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2.5">
              <span className="login-brand-mark">
                <EntMark size={18} />
              </span>
              <span className="text-[16px] font-semibold tracking-tight text-white">{t("common.productName")}</span>
            </div>
            <span className="login-art-pill">
              <span className="login-art-dot" />
              {isZh ? "基于 DSH · 企业级控制平面" : "Powered by DSH · Enterprise Control Plane"}
            </span>
          </div>

          <div className="login-art-body">
            <div className="space-y-3">
              <div className="text-[11px] font-semibold tracking-[0.14em] text-emerald-400/90 uppercase">
                Enterprise AI Unified Entrypoint
              </div>
              <h2 className="text-[clamp(1.75rem,2.7vw,2.45rem)] leading-[1.18] font-semibold tracking-tight text-white">
                {isZh ? (
                  <>
                    企业唯一的
                    <span className="block text-white/60">AI 统一工作入口。</span>
                  </>
                ) : (
                  <>
                    One unified AI entrypoint
                    <span className="block text-white/60">for every enterprise system.</span>
                  </>
                )}
              </h2>
              <p className="max-w-md text-[13.5px] leading-relaxed text-white/65">
                {isZh
                  ? "推理与本地文件协作在员工本机执行；模型网关、外部业务连接、真实员工身份保权与写前治理统一由内功台托管。"
                  : "Reasoning and local file workflows run on employee machines, while model gateways, external connections, real-user identity, and write governance stay centralized."}
              </p>
            </div>

            {/* 核心控制平面拓扑卡 */}
            <div className="login-arch-panel">
              <div className="flex items-center justify-between gap-3 border-b border-white/10 pb-3.5">
                <div className="flex items-center gap-2.5">
                  <span className="flex size-8 items-center justify-center rounded-lg bg-white/10 text-emerald-400">
                    <ShieldCheck size={16} />
                  </span>
                  <div>
                    <div className="text-[13px] font-medium text-white">{isZh ? "端云协同安全网关" : "Local-first Governance Gateway"}</div>
                    <div className="text-[11.5px] text-white/50">{isZh ? "凭据锁在服务端 · 写前强制人工确认" : "Server-held secrets · Write-before-confirm"}</div>
                  </div>
                </div>
                <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-400/25 bg-emerald-400/10 px-2.5 py-0.5 text-[11px] font-medium text-emerald-300">
                  <span className="size-1.5 rounded-full bg-emerald-400" />
                  {isZh ? "L3 实名保权" : "L3 Identity"}
                </span>
              </div>

              <div className="mt-3.5 grid grid-cols-3 gap-2.5">
                <div className="login-arch-node">
                  <div className="flex items-center justify-between text-white/45">
                    <Cpu size={13} />
                    <span className="font-mono text-[10.5px]">/v1</span>
                  </div>
                  <div className="mt-2 text-[12.5px] font-medium text-white">{isZh ? "模型网关" : "Model Gateway"}</div>
                  <div className="mt-0.5 text-[11px] text-white/50">{isZh ? "配额与预算管控" : "Quotas & budgets"}</div>
                </div>
                <div className="login-arch-node">
                  <div className="flex items-center justify-between text-white/45">
                    <Layers size={13} />
                    <span className="font-mono text-[10.5px]">/mcp</span>
                  </div>
                  <div className="mt-2 text-[12.5px] font-medium text-white">{isZh ? "企业连接" : "MCP Gateway"}</div>
                  <div className="mt-0.5 text-[11px] text-white/50">{isZh ? "HR / 问数 / ERP" : "HR / Data / ERP"}</div>
                </div>
                <div className="login-arch-node">
                  <div className="flex items-center justify-between text-white/45">
                    <KeyRound size={13} />
                    <span className="font-mono text-[10.5px]">JWKS</span>
                  </div>
                  <div className="mt-2 text-[12.5px] font-medium text-white">{isZh ? "身份与审计" : "Identity & Audit"}</div>
                  <div className="mt-0.5 text-[11px] text-white/50">{isZh ? "ee_jwt 离职秒停" : "ee_jwt revocation"}</div>
                </div>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-4 border-t border-white/10 pt-5">
              <div>
                <div className="text-[13px] font-semibold text-white">{isZh ? "零改源码接入" : "Zero Code Change"}</div>
                <div className="mt-0.5 text-[11.5px] text-white/50">{isZh ? "MCP / OpenAPI / 只读 SQL" : "MCP / OpenAPI / SQL"}</div>
              </div>
              <div>
                <div className="text-[13px] font-semibold text-white">{isZh ? "按人实时判权" : "Per-User Auth"}</div>
                <div className="mt-0.5 text-[11.5px] text-white/50">{isZh ? "RS256 短期令牌验签" : "Short-lived RS256 JWT"}</div>
              </div>
              <div>
                <div className="text-[13px] font-semibold text-white">{isZh ? "完全私有离线" : "100% Self-Hosted"}</div>
                <div className="mt-0.5 text-[11.5px] text-white/50">{isZh ? "数据与密钥不出内网" : "Air-gapped intranet ready"}</div>
              </div>
            </div>
          </div>

          <div className="flex items-center justify-between text-[11.5px] text-white/40">
            <span className="font-mono">dsh-neigong</span>
            <span>{isZh ? "本地执行 · 企业托管 · 开源可控" : "Local execution · Enterprise governed · Open source"}</span>
          </div>
        </div>
      </section>

      {/* 右侧表单工作区 */}
      <section className="login-right">
        <header className="login-topbar">
          <div className="flex items-center gap-2 lg:hidden">
            <span className="flex size-7 items-center justify-center rounded-lg bg-foreground text-background">
              <EntMark size={15} />
            </span>
            <span className="text-[15px] font-semibold tracking-tight text-foreground">{t("common.productName")}</span>
          </div>
          <div className="ml-auto flex items-center gap-2">
            <LangSwitch />
            <ThemeToggle className="size-9" />
          </div>
        </header>

        <div className="login-content">
          <form onSubmit={submit} className="login-form-card" aria-labelledby="login-title">
            <div className="mb-4 inline-flex items-center gap-1.5 rounded-full border border-border bg-secondary/70 px-2.5 py-1 text-[11.5px] font-medium text-muted-foreground">
              <Lock size={12} className="text-brand-600 dark:text-brand-400" />
              {employeeAuth
                ? isZh
                  ? "员工身份安全授权"
                  : "Employee Authorization"
                : isZh
                  ? "企业管理控制平面"
                  : "Enterprise Admin Console"}
            </div>

            <h1 id="login-title" className="text-[26px] leading-tight font-semibold tracking-tight text-foreground">
              {employeeAuth ? t("login.authorizeTitle") : t("login.title")}
            </h1>
            <p className="mt-2 text-[13.5px] leading-relaxed text-muted-foreground">
              {employeeAuth ? (next.startsWith("/device") ? t("login.deviceSubtitle") : t("login.confirmSubtitle")) : t("login.subtitle")}
            </p>

            {reauth && (
              <div role="status" className="mt-4 flex items-start gap-2 rounded-xl border border-brand-500/25 bg-brand-50/70 px-3.5 py-2.5 text-xs leading-relaxed text-brand-800 dark:bg-brand-500/12 dark:text-brand-200">
                <Info size={15} className="mt-0.5 shrink-0" aria-hidden />
                <span>{t("login.reauth")}</span>
              </div>
            )}

            {demo && (
              <div className="mt-4 rounded-xl border border-border bg-secondary px-4 py-3 text-sm text-muted-foreground">
                <p className="font-medium text-foreground">{t("login.demo.title")}</p>
                <p className="mt-1 font-mono text-[12px] text-brand-700 dark:text-brand-300">{t("login.demo.account", { username: demo.username, password: demo.password })}</p>
                {demo.reset && <p className="mt-1 text-muted-foreground">{t("login.demo.reset", { reset: demo.reset })}</p>}
                {demo.next_reset && <p className="mt-1"><DemoResetCountdown at={demo.next_reset} /></p>}
                <Button type="button" size="sm" variant="secondary" className="mt-2" onClick={() => { setUsername(demo.username); setPassword(demo.password); }}>
                  {t("login.demo.fill")}
                </Button>
              </div>
            )}

            {sso && (
              <>
                <a href={`/api/auth/oidc/start?next=${encodeURIComponent(next)}`}
                   className="mt-6 flex h-11 w-full items-center justify-center rounded-xl border border-border bg-card text-sm font-medium text-foreground shadow-control transition-[background-color,border-color,transform] duration-150 hover:bg-neutral-100 active:scale-[0.985] dark:hover:bg-[#323232]">
                  {t("ssoLogin.button", { name: sso.name })}
                </a>
                <div className="mt-5 flex items-center gap-3 text-xs text-muted-foreground">
                  <span className="h-px flex-1 bg-border" />
                  {t("ssoLogin.or")}
                  <span className="h-px flex-1 bg-border" />
                </div>
              </>
            )}

            <div className={sso ? "mt-5 space-y-4" : "mt-7 space-y-4"}>
              <div>
                <label htmlFor="login-username" className={label}>{t("login.username")}</label>
                <input
                  id="login-username"
                  className={field}
                  autoComplete="username"
                  autoFocus
                  required
                  placeholder={isZh ? "请输入管理员账号，如 admin" : "Enter username, e.g. admin"}
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                />
              </div>
              <div>
                <label htmlFor="login-password" className={label}>{t("login.password")}</label>
                <PasswordInput
                  id="login-password"
                  label={t("login.password")}
                  className={field}
                  autoComplete="current-password"
                  required
                  placeholder={isZh ? "请输入登录密码" : "Enter password"}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </div>
            </div>

            {(error ?? bootError ?? ssoError) && (
              <div role="alert" className="mt-3.5 flex items-start gap-2 rounded-xl border border-red-500/20 bg-red-50 px-3.5 py-2.5 text-sm text-red-700 dark:bg-red-500/12 dark:text-red-300">
                <CircleAlert size={16} className="mt-0.5 shrink-0" aria-hidden />
                <span>{error ?? bootError ?? t("ssoLogin.failed", { error: ssoError })}</span>
              </div>
            )}

            <button type="submit" disabled={busy || !username || !password}
                    className="mt-6 flex min-h-11 w-full items-center justify-center gap-2 rounded-xl bg-primary px-4 text-sm font-semibold text-primary-foreground shadow-primary transition-[opacity,transform,background-color] duration-150 enabled:hover:opacity-90 enabled:active:scale-[0.985] disabled:cursor-not-allowed disabled:opacity-45">
              {busy && <Spinner />}
              {busy ? t("login.submitting") : t("login.submit")}
              {!busy && <ArrowRight size={16} aria-hidden />}
            </button>

            <p className="mt-4 text-center text-[12.5px] leading-relaxed text-muted-foreground">
              {ldap ? t("login.ldapForgot") : t("login.forgot")}
            </p>
          </form>
        </div>
      </section>
    </main>
  );
}

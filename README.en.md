<div align="center">

<img src="docs/assets/logo.svg" alt="DSH Neigong (内功台)" width="64" height="64" />

# DSH Neigong (内功台)

**Enterprise Private AI Agent System — Connect existing systems. Build any new AI app.**

*Self-hosted single Go binary for your intranet: wire existing ERP, Finance, CRM, Gitea & NocoDB into governed AI workbenches with zero legacy source-code edits, and assemble new role-tailored apps for invoice audit, quote comparison, video review & R&D troubleshooting in minutes—keeping data, secrets, write approvals, and AI spend strictly inside your intranet.*

<p>
  <a href="README.md">简体中文</a> ·
  <strong>English</strong> ·
  <a href="https://neigong-ai.github.io/dsh-neigong/">Live Website</a> ·
  <a href="https://neigong.mediaprogram.cn">Live Sandbox</a> ·
  <a href="https://market.neigong.mediaprogram.cn">Curated Market</a> ·
  <a href="https://github.com/neigong-ai/dsh-neigong/releases/latest">Desktop App (Mac / Win)</a> ·
  <a href="#desktop-client-showroom-ready-from-minute-one">Desktop Showroom</a> ·
  <a href="#how-it-works-6-legacy-apis-to-a-live-ai-workbench-in-3-minutes">How It Works</a> ·
  <a href="#enterprise-security-data-stays-in-workflows-stay-governed">Security</a> ·
  <a href="#try-live--self-host-in-3-minutes">Deploy in 3 Mins</a> ·
  <a href="#community--trial-codes">Community</a>
</p>

<p>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-DSH%20Neigong%20(Apache--2.0%2B)-10A37F?style=flat-square&labelColor=171A19" alt="License: DSH Neigong Open Source License (Apache-2.0 with Additional Conditions)" height="20" /></a>
  <a href="platform/README.md"><img src="https://img.shields.io/badge/Server-Go%201.27%20%2B%20PostgreSQL-2B302E?style=flat-square&labelColor=171A19" alt="Server: Go 1.27 + PostgreSQL" height="20" /></a>
  <a href="agent/README.md"><img src="https://img.shields.io/badge/Client-Desktop%20%2F%20Web%20%2F%20CLI-2B302E?style=flat-square&labelColor=171A19" alt="Client: Desktop / Web / CLI" height="20" /></a>
  <a href="platform/deploy/README.md"><img src="https://img.shields.io/badge/Deploy-Single%20Binary%20%2F%20Air--Gapped-10A37F?style=flat-square&labelColor=171A19" alt="Deploy: Single Binary & Air-Gapped" height="20" /></a>
  <a href="https://neigong.mediaprogram.cn"><img src="https://img.shields.io/badge/Live%20Demo-NocoDB%20%2B%20Gitea%201.22-0EA5E9?style=flat-square&labelColor=171A19" alt="Live Demo: NocoDB + Gitea 1.22" height="20" /></a>
  <a href="https://market.neigong.mediaprogram.cn"><img src="https://img.shields.io/badge/Curated%20Market-42%20Plugins%20%C2%B7%20Read--Only%20%2Fnpm%2F-10A37F?style=flat-square&labelColor=171A19" alt="Curated Market: 42 Plugins · Read-Only /npm/" height="20" /></a>
</p>

<br />

<img src="docs/assets/hero-demo.gif" alt="DSH Neigong dual-layer 3D showcase: Admin Console MCP gateway hosting SM3 signing, body_lock, and write confirmation alongside live ERP Procurement, Finance Expense Audit, and CRM Renewal employee workbenches" width="100%" />

<sub><b>Dual-Layer Live Product Demo</b>: The back layer (<code>platform/</code> Control Plane &amp; MCP Gateway) hosts encrypted credentials, SM3 signing, <code>body_lock</code> data scoping, and server-side write locks; the front layer (<code>agent/</code> Employee Desktop Workbench) reads local Excel sheets, PDF invoices, and notes alongside live legacy business systems.</sub>

</div>

---

## Quick Start: Three Ways In

<table>
  <tr>
    <td width="33%" valign="top">
      <strong>👀 10-Second Live Sandbox (No Sign-Up)</strong><br /><br />
      Open the <a href="https://neigong.mediaprogram.cn"><strong>Public Sandbox</strong></a> &amp; <a href="https://market.neigong.mediaprogram.cn"><strong>Curated Market</strong></a>:<br />
      · One-click access to the full Admin Console &amp; <code>⌘J</code> AI assistant<br />
      · Live unmodified <strong>NocoDB Procurement DB</strong> &amp; <strong>Gitea 1.22</strong> repositories<br />
      · Pre-bound to the official market with multi-source npm routing
    </td>
    <td width="33%" valign="top">
      <strong>💻 Full Desktop Showroom (6 Workbenches)</strong><br /><br />
      1. <a href="#2-download-desktop-app-macos--windows">Download the Demo Desktop App</a> (Mac / Win)<br />
      2. <a href="#community--feedback">Scan Feishu QR</a> to grab the pinned group passcode<br />
      3. <strong>Auto-provisions an isolated account per device</strong> across all 6 live workbenches
    </td>
    <td width="33%" valign="top">
      <strong>🚀 Self-Host in 30 Seconds</strong><br /><br />
      Launch via 1-line Docker Compose or single Go binary—zero telemetry &amp; zero outbound calls by default:<br />
      · Supports <strong>1 built-in read-write registry + N external read-only sources</strong><br />
      · Optionally connect <a href="https://market.neigong.mediaprogram.cn">neigong-market</a> in 1 click or stay air-gapped<br />
      <a href="#1-start-the-control-plane-admin-console--mcp-gateway">Jump to Docker / Binary / Air-Gap Commands →</a>
    </td>
  </tr>
</table>

---

## Desktop Client Showroom: Ready From Minute One

Rather than a bare chat window, the DSH Neigong Desktop Client ships a **customizable Bento Home Workbench**, a dedicated **Sidebar Enterprise Apps (`企业应用`) 3×2 Showroom**, and **Chat + Live Data Panels + Human Write Confirmation** micro-apps (captured live at `1440×900`):

### 1. Bento Home Workbench (Live KPIs · 6-App Showroom Launcher · Live Tables · Budget Gauge)

<img src="docs/assets/showroom-workbench-home.png" alt="DSH Neigong Desktop Home Workbench: 4-up live KPI strip, 6-app showroom launcher, and 6-column live NocoDB inventory alert table" width="100%" />

<sub><b>First-Fold Overview</b>: Symmetrical 4-up live KPI cards across systems, two-row app cards with real integration badges (<code>NocoDB</code> / <code>Gitea 1.22</code> / <code>5-System Hub</code> / <code>Live Web</code>), full-width live tables, bar charts with value labels, and real-time budget metering—aligned cleanly on a gap-free 12-column grid.</sub>

### 2. Dedicated Sidebar Enterprise Apps Page (3×2 Balanced Showroom Matrix)

<img src="docs/assets/showroom-apps-hub.png" alt="Sidebar Enterprise Apps Showroom page with 3x2 balanced matrix, category filters, live system badges, and 1-click starter prompts" width="100%" />

### 3. In-App Workbenches (AI Chat + Inline Table Search + Row Detail Drawer + Write Lock)

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>NocoDB Procurement Risk &amp; Sourcing Workbench</strong><br />
      <sub>Live header balance (<code>余额 ¥4.97</code>), inline table search, expandable row detail drawers with inline actions, plus a zero-token private follow-up notes tab.</sub><br /><br />
      <img src="docs/assets/showroom-nocodb-workbench.png" alt="NocoDB Procurement Risk Workbench with live budget header, inline table search, and expanded row detail drawer" width="100%" />
    </td>
    <td width="50%" valign="top">
      <strong>Gitea 1.22 R&amp;D On-Call &amp; Troubleshooting Workbench</strong><br />
      <sub>Zero edits to Gitea with server-encrypted PAT, full-width open PR &amp; issue tables, cross-system NocoDB correlation, auto-checked SOP checklist, and on-call handoff log.</sub><br /><br />
      <img src="docs/assets/showroom-gitea-workbench.png" alt="Gitea 1.22 R&D On-Call Workbench with full-width PR and issue tables, cross-system diagnostics, and handoff tab" width="100%" />
    </td>
  </tr>
</table>

**6 Live End-to-End Showroom Apps Built Into the Sandbox:**

| Showroom App | Connected Systems | Live Capabilities |
| --- | --- | --- |
| **Procurement Risk Workbench** | `NocoDB` + Private App Table | Safety-stock alerts, 3-vendor quote diff & `+5%` overprice flag, human-approved PR creation, zero-token follow-up memo table |
| **R&D On-Call & PR Ops** | `Gitea 1.22` + `NocoDB` + Private Table | Cross-system P0 incident & PR diff review, 4-step auto-checked SOP checklist, AI diagnostics board, write-gated issue filing |
| **Executive 5-System Cockpit** | **5 Enterprise Systems in Parallel** | Concurrent query across Procurement, R&D, Travel, ITSM & CRM to synthesize one-page executive morning briefs onto the AI board |
| **Travel Expense Assistant** | `Travel & Finance` | Policy-checked lodging/rail audit, anomaly flagging, and compliant expense drafting |
| **IT Service Desk** | `ITSM` | Step-by-step VPN/account/network triage with write-confirmed ticket creation |
| **Customer Visit Brief** | `Enterprise CRM` | 60-day at-risk renewal monitoring with instant pre-call contract & risk briefs |

<details>
<summary><strong>Expand more live desktop screenshots (Trial-Code Sign-In · Lower Bento Budget &amp; Chart · Finance · CRM · Capability Center)</strong></summary>

<br />

**Trial-Code + WeChat QR Sign-In Screen (showing the new Sidebar `企业应用` entry)**

<img src="docs/assets/showroom-trial-login.png" alt="Desktop Trial-Code and WeChat QR sign-in screen" width="100%" />

<br />

**Home Workbench Lower Fold: CRM Renewals, 6-Month Spend Bar Chart, Live Budget Metering (`¥0.03 / ¥5.00`) &amp; Quick Starters**

<img src="docs/assets/showroom-workbench-budget.png" alt="Home Workbench lower fold with CRM renewals, spend bar chart, live yuan budget metering, and quick starters" width="100%" />

<br />

**Finance &amp; Travel Expense Audit Workbench**

<img src="website/assets/agent-expense-workbench.png" alt="Finance and Travel Expense Audit Workbench" width="100%" />

<br />

**Sales CRM Visit &amp; 60-Day Renewal Risk Workbench**

<img src="website/assets/agent-crm-workbench.png" alt="Sales CRM Visit and 60-Day Renewal Risk Workbench" width="100%" />

<br />

**Employee Capability Center (shows only role-approved micro-apps, skills &amp; plugins)**

<img src="website/assets/agent-capability-center.png" alt="Employee Capability Center" width="100%" />

</details>

---

## Why DSH Neigong?

> **Why "Neigong" (内功)?**  
> Another standalone chat box won't fix how a company actually runs. Real operational leverage lives in the legacy corners nobody can rewrite or throw away—old ERPs, expense portals, CRMs, undocumented desktop tools, local spreadsheets, and siloed IM apps. *Neigong* means internal strength: wiring every corner of your existing stack into one governed AI foundation so permissions, secrets, data, and workflows truly connect from the inside out (see [VISION.md](VISION.md)).

| Dimension | Custom Enterprise Rewrite | Cloud Chatbot / Workflow Platforms | **DSH Neigong** |
| --- | --- | --- | --- |
| **Legacy Integration** | Heavy middleware & UI rewrite, 3–12 months | Basic webhooks; complex auth needs custom glue | **Zero legacy rewrite**: wrap OpenAPI / API samples into MCP tools with native SM3 / AK-SK signing |
| **Data & Write Safety** | Bespoke RBAC & approval plumbing per system | Shared workspace keys, data leaves intranet | **Intranet-only · Zero client secrets**: `body_lock` + `ee_jwt` enforce org scope; **writes pause for human sign-off** |
| **Local File Fusion** | Requires building & maintaining a desktop app | Browser-only; cannot read local sheets or PDFs | **Local-first execution**: reads local Excel / PDF / code / notes alongside live ERP / CRM panels |
| **Department Apps** | Slow backlog & fragile cross-env upgrades | Plain chat box; staff still re-type into old UIs | **Creative Mode (AI Dev Team for Everyone)**: pure-chat intent routing for UI scouting, connector wiring, and creating/upgrading `.ent-app.json` micro-apps with a live deliverable canvas—approved & pushed in 3 minutes |
| **Industry Governance** | No unified ecosystem; heavy intranet ops | Unvetted public plugin sprawl & security risks | **4 industry packs + 42 verified plugins** (`neigong-market` at [market.neigong.mediaprogram.cn](https://market.neigong.mediaprogram.cn)): **L1/L2/L3 tiers, 1 built-in RW + multi external RO registries, `.tar` offline ferry & spend caps** |

---

## Company Scenarios: One Foundation, Every Industry

One pluggable foundation adapts to each company's toughest **5-minute real-world pain point** (interactive video theater available on the [live website](https://neigong-ai.github.io/dsh-neigong/)):

| Company Type | Core Pain Point | Live Scenario Demos (HD MP4) |
| --- | --- | --- |
| **Manufacturing / Trading (5 Eps)** | Legacy Expense / ERP / CRM portals — manual forms, dedup & quote diff | [▶ Expense](website/assets/videos/promo-expense.mp4) · [▶ Finance Audit](website/assets/videos/promo-finance.mp4) · [▶ ERP Quotes](website/assets/videos/promo-erp.mp4) · [▶ CRM Renewal](website/assets/videos/promo-crm.mp4) · [▶ Mobile IM](website/assets/videos/promo-im.mp4) |
| **Video / MCN Studios** | 5 mins to prime-time drop — copyright traps & accidental public publish | [▶ Prime-Time Drop (19-Step Pipeline + Visual Check + Publish Gate)](website/assets/videos/promo-video-mcn.mp4) |
| **Software Engineering Teams** | 5 mins to release freeze — private code stays intranet, zero blind AI edits | [▶ Pre-Freeze P0 Fix (Intranet Code + Hunk Diff Review)](website/assets/videos/promo-software.mp4) |
| **Gov / Finance Air-Gapped** | Physical air-gap + 2008 Win32 client with no API, zero-leak filing | [▶ Air-Gapped Win32 Filing (Offline `.tar` Ferry + Redacted Fill)](website/assets/videos/promo-gov-offline.mp4) |

---

## Official Open-Source Industry & Domain Ecosystem (Standalone Repos · Pure MCP Native Apps)

Following our **"Standalone Governance Backend + Pure MCP Native Plugin (Zero Client Secrets)"** architecture, the [`neigong-ai`](https://github.com/neigong-ai) organization publishes production-ready vertical systems that run standalone or plug seamlessly into DSH Neigong:

| Domain | Standalone Repo (Apache-2.0) | Native NeiGong Plugin | Key Capabilities & Security Boundaries |
| --- | --- | --- | --- |
| **Human Resources (HR)** | **[neigong-ai/neigong-hr](https://github.com/neigong-ai/neigong-hr)** | **[`@dsh-neigong/hr-app`](https://github.com/neigong-ai/neigong-hr/tree/main/neigong-app)**<br>*(Single Adaptive Plugin)* | Standalone HR database, 4 topic KBs (`all_employees` vs `hr_only`), PII masking, Human-in-the-Loop approvals & **13-tool Dual-Scope HR MCP**. Automatically renders **New-Hire Onboarding Checklist + Policy Q&A + Self-Service** for employees, and unlocks **Cockpit + Masked Roster + Approval Desk** for HR teams |
| **Enterprise Data & RAG** | **[neigong-ai/neigong-data](https://github.com/neigong-ai/neigong-data)** | **[`@dsh-neigong/data-app`](https://github.com/neigong-ai/neigong-data/blob/main/docs/05-MCP%E4%B8%8E%E5%86%85%E5%8A%9F%E5%8F%B0%E9%9B%86%E6%88%90.md)**<br>*(Data & Policy Studio)* | Read-only MDL/Vanna NL2SQL, 6-rule column masking, multi-format document ingestion (PDF/Office visual pages + tables + 3-signal RRF retrieval) & Streamable HTTP MCP |

### HR Industry Showcase: [`NeiGong-HR`](https://github.com/neigong-ai/neigong-hr) × `@dsh-neigong/hr-app`

| Employee & New-Hire Adaptive View (7 Safe MCP Tools) | HR Admin Adaptive View (All 13 MCP Tools) |
| :---: | :---: |
| ![NeiGong HR App - Employee View](docs/assets/solutions/neigong-hr-app-employee.png) | ![NeiGong HR App - HR Admin View](docs/assets/solutions/neigong-hr-app-admin.png) |

### Data & Knowledge Foundation: [`NeiGong-Data`](https://github.com/neigong-ai/neigong-data)

![NeiGong-Data Hybrid Ask & Visual Page Citations](docs/assets/solutions/neigong-data-hybrid.png)

> 👉 See **[neigong-ai/neigong-hr](https://github.com/neigong-ai/neigong-hr)** and **[neigong-ai/neigong-data](https://github.com/neigong-ai/neigong-data)** for one-command Docker deployment, full MCP tool matrices, and NeiGong plugin packaging guides.

---

## How It Works: 6 Legacy APIs to a Live AI Workbench in 3 Minutes

Take a classic **Legacy ERP Inventory & Procurement module (custom dev quote ¥380k / 3 months)**. DSH Neigong upgrades it in place in 3 steps with zero legacy source edits:

1. **Server Protocol Wrap (`platform/`)**: Import 5 read + 1 write OpenAPI / API samples → auto-wrap into standard MCP tools → verify live via `replay`.
2. **3 Server Security Valves (0 Client Secrets)**: **Encrypted SM3 / Token Vault** + **`body_lock` & `ee_jwt` org-scope lock** + **Human Write Confirmation Lock** (reads flow automatically; writes pause until clicked).
3. **Creative Mode AI Dev Team (Build & Upgrade with Zero Frontend Code)**: Pure-chat intent routing orchestrates screen scouting, MCP legacy tools, local file rules & the `/v1` budget-capped gateway to create or upgrade credential-free `.ent-app.json` micro-apps with a live right-hand deliverable canvas and dry-run preflight.

<details>
<summary><strong>Expand mapping: 6 Legacy ERP APIs → MCP Tools → Live Desktop Widgets</strong></summary>

<br />

| Legacy ERP Endpoint | Wrapped MCP Tool | Generated Workbench Widget | Security Guard |
| --- | --- | --- | --- |
| `GET /erp/low-stock` | `mcp__ee__erp_low_stock` | **Low-Stock Alert Table** (inline AI quote comparison) | Read-Only · Zero Secrets |
| `GET /erp/po-in-transit` | `mcp__ee__erp_po_in_transit` | **Top Spend & PO KPIs** (active POs & spend) | Read-Only · `body_lock` Scoped |
| `GET /erp/price-history` | `mcp__ee__erp_price_history` | **6-Month Spend Trend & Avg Price Baseline** | Read-Only · SM3 Server Signed |
| `GET /erp/suppliers` | `mcp__ee__erp_suppliers` | **Vendor Comparison & `+5%` Overprice Flag** | Read-Only · Policy Auto-Check |
| `GET /erp/pr-status` | `mcp__ee__erp_pr_status` | **Pending Purchase Requests Counter** | Read-Only · User Scoped |
| `POST /erp/pr-draft` | `mcp__ee__erp_pr_draft` | **AI Draft Purchase Request (Sole Write API)** | **Write Gated · Held for Human Sign-Off** |

</details>

```mermaid
flowchart LR
    subgraph Upstream["Legacy Systems & External Ecosystem"]
        ERP["Traditional Business APIs<br/>ERP · Expense · CRM · NocoDB · Gitea<br/>(REST / OpenAPI / MCP)"]
        LLM["Model Providers<br/>Self-Hosted / Commercial<br/>(OpenAI-Compatible)"]
        MKT["neigong-market Curated Market (Optional RO)<br/>42 Verified Plugins · 4 Packs · /npm/<br/>1-Click Private Connect · Zero-Call-Home Ferry"]
        IDP["Identity & Outbound IM<br/>Feishu · DingTalk · WeCom (0 Public Ports)<br/>LDAP · OIDC · SCIM 2.0"]
    end

    subgraph Server["DSH Neigong Control Plane platform/ (Single Go Binary + PostgreSQL)"]
        MCP["Enterprise Connections & MCP Gateway /mcp<br/>SM3/SHA256 Signing · Named Credentials<br/>body_lock Scope · ee_jwt · Write Lock"]
        GW["Unified Model Gateway /v1<br/>Multi-Upstream Failover · Token & Spend Caps"]
        HUB["App Marketplace & Multi-Source npm Registry<br/>1 Built-In Read-Write + Multi External Read-Only<br/>.ent-app.json Preflight · L2/L3 Scan · Review Queue"]
        AIA["AI Admin Assistant ⌘J & Audit<br/>Chat Ops · Approval Cards · Append-Only Logs<br/>Multi-Tier Org RBAC · Role Preview"]
    end

    subgraph Client["Employee AI Workbench agent/ (Desktop / Web / CLI)"]
        HOME["Bento Home Workbench & Enterprise Apps<br/>Cross-System KPIs · Tables · Live Balance"]
        APP["Role-Tailored AI Micro-Apps<br/>Center: Local Agent + Desktop Files<br/>Right: Live Panels · Row Drawers · Write Lock"]
    end

    ERP --> MCP
    LLM --> GW
    MKT --> HUB
    IDP --> AIA

    MCP --> HOME
    MCP --> APP
    GW --> APP
    HUB --> HOME
    AIA -.->|"Policy & Audit"| MCP
    AIA -.->|"Role Rollout"| HUB
```

---

## Enterprise Security: Data Stays In, Workflows Stay Governed

| Layer | Security Control | Architectural Enforcement |
| --- | --- | --- |
| **Data Security**<br>*(Intranet-Only · 0 Client Keys)* | **1. Private Intranet & Physical Air-Gap** | Single Go binary or Docker on your own servers; telemetry off and zero outbound cloud calls by default |
| | **2. Server-Side Credential Vault (SM3) & Outbound SSRF Guard** | Legacy ERP / NocoDB / Gitea tokens, AK/SK & SM3/SHA256 signing stay in the gateway with built-in `netguard` SSRF protection—zero secrets on laptops |
| | **3. Hard Org Scope (`body_lock` + `ee_jwt`)** | Server injects verified user & department claims before forwarding; AI cannot query across departments |
| | **4. Zero-Inbound-Port IM Connectors** | Feishu WebSocket, DingTalk Stream & WeCom Bot dial outbound only—no public firewall holes required |
| **Workflow & Cost Control**<br>*(Write-Gated · Budgeted)* | **5. Read/Write Split + Human Write Lock** | Reads flow automatically; expenses, POs, code edits & tickets pause for explicit human approval |
| | **6. Scoped Feature Delegation, Review Queue & Role Preview** | Allow/deny policies for `creative.use` & `registry.publish` with 1-level delegation so team leads manage access right inside the desktop app (auto-revoked on transfer), plus mandatory app approval & simulated role preview |
| | **7. L1/L2/L3 Supply-Chain Scan & Multi-Source Isolation** | Curates **42 SHA-256-locked plugins** (including server-embedded L3 `@dsh-neigong/legacy-probe` & MIT-hardened `@dsh-neigong/remote-ssh`); built-in read-write scope isolation, fail-closed 403 revocations & `.tar` air-gapped ferries |
| | **8. Append-Only Audit + Token & Cost Caps** | Immutable logs for chats, MCP writes & revocations plus hard per-user token and yuan spend ceilings |

<img src="docs/assets/stage-connections.png" alt="Enterprise Connections & MCP Gateway: OpenAPI/MCP wrap, SM3 signing, and body_lock scope enforcement" width="100%" />

---

## Control Plane: Built to Stay Governed After Rollout

- **Scoped Feature Permissions & 1-Level Delegation**: Enterprise allow/deny controls for Creative Mode and Publishing, with **1-level delegation** letting department/project leads approve & toggle member access right inside the desktop client (no heavy admin console login; auto-revoked on org transfer), alongside the app review queue and one-click "preview as target role".
- **Intranet Desktop Rollout & 30-Day Fleet Dashboard**: Admins push internal desktop installers via `./dsh-neigong agent push` (notify or auto-download with SHA-512 verification) and monitor 30-day active version spread in the console; upstream `DSH` desktops are cleanly detected as read-only compatible and never overwritten.
- **Curated Enterprise Market ([Online Market](https://market.neigong.mediaprogram.cn) · [`neigong-market/`](neigong-market/README.md))**: Curates **42 verified plugins** (2 embedded L3 official packages `@dsh-neigong/legacy-probe` & MIT-hardened `@dsh-neigong/remote-ssh`, 7 official `@deepseek-ai/*` packages, and 33 audited L2 community plugins) + **4 industry packs / 5 app templates / 6 skills**. Each private deployment includes **1 built-in read-write registry** (internal scopes, never proxied out) plus **multiple configurable external read-only sources** (`market.neigong.mediaprogram.cn/npm`, Nexus, Artifactory, `npmmirror`)—one-click market binding appends without overwriting existing upstreams, and `.tar` offline ferry stays always available.

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>App Governance, Role Preview &amp; <code>⌘J</code> AI Assistant</strong><br /><br />
      <img src="docs/assets/stage-governance.png" alt="App marketplace governance, role preview, and AI Admin Assistant" width="100%" />
    </td>
    <td width="50%" valign="top">
      <strong>Curated Market (42 Verified Plugins · 4 Packs · Multi-Source)</strong><br /><br />
      <img src="docs/assets/stage-dsh-market.png" alt="Curated neigong-market: 42 verified plugins, 4 industry packs, multi external read-only sources and offline ferry" width="100%" />
    </td>
  </tr>
</table>

<details>
<summary><strong>Expand all 11 Admin Console &amp; In-App Governance views (Feature Switches · 1-Level Delegation · In-App Team Perms · Marketplace · Review Queue · Curated Scan · Token Report · Audit · Connections · Org Tree · IM Channels)</strong></summary>

<br />

| Module | Screenshot |
| --- | --- |
| **Feature Switches &amp; Allow/Deny Policy** | <img src="website/assets/console-feature-permissions.png" alt="Admin Console Feature Switches and Multi-Dimensional Allow/Deny Policy" width="100%" /> |
| **1-Level Scoped Delegation** | <img src="website/assets/console-scoped-delegation.png" alt="Admin Console 1-Level Scoped Delegation with Transfer Auto-Revoke" width="100%" /> |
| **In-App Team Permissions Matrix** | <img src="website/assets/agent-team-permissions.png" alt="Desktop In-App Team Permissions Matrix without heavy admin login" width="100%" /> |
| **App Marketplace &amp; Role Preview** | <img src="website/assets/console-apps-market.png" alt="Admin Console App Marketplace and Role Preview" width="100%" /> |
| **Department App Review Queue** | <img src="website/assets/console-review.png" alt="Admin Console Department App Review Queue" width="100%" /> |
| **Curated L2/L3 Security Scan** | <img src="website/assets/console-dsh-market-import.png" alt="Admin Console Curated Market L2/L3 Scan" width="100%" /> |
| **Model Spend & Monthly Report** | <img src="website/assets/console-model-usage.png" alt="Admin Console Model Usage and Monthly Report" width="100%" /> |
| **Append-Only Audit Logs** | <img src="website/assets/console-audit-logs.png" alt="Admin Console Append-Only Audit Logs" width="100%" /> |
| **Enterprise Connections & MCP** | <img src="website/assets/console-connections.png" alt="Admin Console Enterprise Connections and MCP Gateway" width="100%" /> |
| **Multi-Tier Org & Transfers** | <img src="website/assets/console-departments.png" alt="Admin Console Multi-Tier Departments and Transfers" width="100%" /> |
| **Zero-Port IM Channels** | <img src="website/assets/console-im-channels.png" alt="Admin Console Zero-Port IM Channels" width="100%" /> |

</details>

---

## Verified Legacy Integrations & Red-Team Stress Results

Beyond the live NocoDB and Gitea 1.22 sandbox, we ran two rounds of adversarial concurrency testing against **unmodified open-source legacy containers** and high-fidelity targets (full metrics & repro scripts in [**2026-12-03 Verification Report**](docs/reports/2026-12-03_real-scenario-stress-test.md)):

| Target System | Integration Mechanism | Measured Hard Results | Repro / Adapter |
| --- | --- | --- | --- |
| **[Redmine 6](integrations/redmine/README.md)** (official container) | 0 lines edited; `ee_jwt` → `X-Redmine-Switch-User` + personal Key | 5-role private ticket IDOR **100% `403`**, offboarded **`401`**, write-confirmed commits attributed to actual staff | ✅ **12/12** · [`redmine-adapter`](platform/extensions/official/redmine-adapter) |
| **[Gitea 1.22](integrations/gitea/README.md)** (official container) | 0 lines edited; inbound OIDC + outbound `ee_jwt` → `Sudo` / PAT | Strict repo isolation; `../../etc/passwd` & `%2e%2e%2f` traversal blocked **before any confirmation card spawns** | ✅ **10/10** · [`legacy-http-proxy`](platform/extensions/official/legacy-http-proxy) |
| **Dynamic-Signed ERP** | `HMAC-SHA256` / `SM3` + dual `body_lock` + SSE | 15-way tamper **0 cross-dept leaks**; 20-way write dedup = 1 card, 10-way replay strictly `1/10`; 500KB capped in 13ms | Declarative OpenAPI + Write Gate |
| **RS256 `ee_jwt` HR** | Live `/.well-known/jwks.json` verification | 12-way concurrency **0 identity mix-ups**; forged RSA / `alg:none` / HS256 all `401`; zero-downtime key rotation | Built-in JWKS Issuer & Rotation |
| **Undocumented OA Probe** | Read-only capture redaction + reverse-tool denylist | **5.62MB / 2,000-entry HAR redacted in 81.65ms**; `realpathSync` blocks symlink escape | ✅ **21/21** · [`@dsh-neigong/legacy-probe`](platform/extensions/official/legacy-probe) |
| **Quota / Offboarding / Supply Chain** | In-flight token reservation + hot revoke + 14-vector tarball scan | 30-way burst **0 overspend**; hot offboarding **2.6–4.6ms `401`**; Tar-Slip / Gzip bomb / fake keys **14/14 blocked** | [Full Stress Report](docs/reports/2026-12-03_real-scenario-stress-test.md) |

<details>
<summary><strong>Expand QA &amp; red-team verification screenshots (Legacy Connections · Unified Audit · Supply-Chain Blocks · Dark IM Split)</strong></summary>

<br />

<img src="docs/assets/qa-connections-real-systems.png" alt="Admin Console real legacy connections and ee_jwt JWKS key management" width="100%" />

<br />

<img src="docs/assets/qa-audit-unified-mcp.png" alt="Admin Console unified audit logs for offboarding, blocked writes, and confirmations" width="100%" />

<br />

<img src="docs/assets/qa-review-supply-chain.png" alt="Admin Console review queue blocking malicious supply-chain plugin packages" width="100%" />

<br />

<img src="docs/assets/qa-im-dark-assistant.png" alt="Admin Console dark-mode IM channels with AI Assistant split view" width="100%" />

</details>

See [Verified Legacy Integrations](integrations/README.md) and [Official Extension Adapters](platform/extensions/README.md) for all 5 reusable adapter patterns.

---

## Try Live & Self-Host in 3 Minutes

### 0. Try the Live Sandbox First (Zero Setup)

- **Web Portal & Admin Console**: Visit **[https://neigong.mediaprogram.cn](https://neigong.mediaprogram.cn)** for one-click access to the full Admin Console (with `⌘J` assistant), live unmodified **NocoDB** (`/demo-nocodb/`), and live **Gitea 1.22** (`/demo-gitea/xinghe-dev/erp-procurement-service`).
- **Full Desktop AI Showroom**: Download the **Demo Desktop Edition** below, scan the **Feishu Community Group** QR to grab the pinned passcode, and enter it to auto-provision an isolated account per device across all 6 live workbenches.

### 1. Start the Control Plane (Admin Console & MCP Gateway)

No preset remote servers and telemetry off by default—fully private from minute one.

**Option A · Prebuilt Docker Compose (Recommended · 30s start, `linux/amd64` + `linux/arm64`)**

```bash
curl -fsSL https://github.com/neigong-ai/dsh-neigong/releases/latest/download/dsh-neigong-deploy-compose.tar.gz | tar xz
cd dsh-neigong-deploy && ./install.sh pg
```

Open `http://localhost:8080` and sign in with the printed `admin` password to configure private models, legacy APIs, industry packs, and org structure.

**Option B · Prebuilt Single Go Binary (Zero Runtime Dependencies, Air-Gap Ready)**

Download directly from [GitHub Releases](https://github.com/neigong-ai/dsh-neigong/releases/latest) (with `SHA256SUMS.txt`):

```bash
curl -fsSL https://github.com/neigong-ai/dsh-neigong/releases/latest/download/dsh-neigong-linux-amd64.tar.gz | tar xz
export DSH_NEIGONG_DSN='postgres://dsh_ent:password@127.0.0.1:5432/dsh_ent?sslmode=disable'
export DSH_NEIGONG_SECRET_KEY="$(openssl rand -base64 32)"
./dsh-neigong
```

Embeds both the Admin Console and connect plugin with zero runtime deps. See [platform/deploy/README.md](platform/deploy/README.md) for external PostgreSQL, systemd, and offline bundles.

### 2. Download Desktop App (macOS / Windows)

| Platform | Architecture | ✨ Demo Edition (Trial-Code Ready) | 🏢 Standard Enterprise Edition (Self-Hosted) |
| --- | --- | --- | --- |
| **macOS** | Apple Silicon (M1–M4) | [DSH-Neigong-Demo-mac-arm64.dmg](https://github.com/neigong-ai/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-mac-arm64.dmg) | [DSH-Neigong-mac-arm64.dmg](https://github.com/neigong-ai/dsh-neigong/releases/latest/download/DSH-Neigong-mac-arm64.dmg) |
| **macOS** | Intel (x86_64) | [DSH-Neigong-Demo-mac-x64.dmg](https://github.com/neigong-ai/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-mac-x64.dmg) | [DSH-Neigong-mac-x64.dmg](https://github.com/neigong-ai/dsh-neigong/releases/latest/download/DSH-Neigong-mac-x64.dmg) |
| **Windows** | x64 Installer | [DSH-Neigong-Demo-win-x64-setup.exe](https://github.com/neigong-ai/dsh-neigong/releases/latest/download/DSH-Neigong-Demo-win-x64-setup.exe) | [DSH-Neigong-win-x64-setup.exe](https://github.com/neigong-ai/dsh-neigong/releases/latest/download/DSH-Neigong-win-x64-setup.exe) |

- **✨ Demo Edition**: Pre-pointed to `https://neigong.mediaprogram.cn` with built-in Trial-Code sign-in and QR prompt; enters the full Bento Workbench & 6 live showroom apps immediately after code verification, and can switch to any self-hosted server anytime.
- **🏢 Standard Enterprise Edition**: Zero preset URLs—connects cleanly to your own intranet control plane.
- **🛡️ Side-by-Side Coexistence with Original DSH**: `DSH-Neigong` runs in an isolated home (`~/.dsh-neigong` / `DSH_NEIGONG_HOME`), dedicated app package `dsh-neigong`, and `dsh-neigong://` URL scheme so staff running upstream `DeepSeek Harness` (`~/.dsh`) have zero conflict; admins can distribute internal desktop updates via `./dsh-neigong agent push` and track the 30-day fleet dashboard.

> **First-launch note (unsigned community builds)**: On macOS, right-click → **Open** (or run `xattr -cr /Applications/DSH-Neigong.app`); on Windows SmartScreen, click **More info → Run anyway**.

### 3. Onboard Staff to Your Self-Hosted Server in One Line

```bash
curl -sSL http://<server>/setup.sh | sh
```

Automatically configures device-code login, model gateway, MCP connections, and private plugin registry with **zero secrets on laptops**. Or set your server URL on the desktop login screen / via `ENT_SERVER_URL=http://<server>` (see [configuration guide](agent/docs/open-source-configuration.md)).

<details>
<summary><strong>Build from Source (Server &amp; Client)</strong></summary>

- **Server** (Go 1.27, Node 22, corepack pnpm):
  ```bash
  cd platform
  make build          # builds web UI + embedded plugin + single binary dist/dsh-neigong
  ```
- **Client** (Node ≥ 24.9, pnpm 11.x):
  ```bash
  cd agent
  pnpm install
  pnpm run build      # builds host, client, desktop bundles, and web frontend
  ```
- Packaging desktop installers requires setting `AGENT_DOWNLOAD_ORIGIN` explicitly; see [agent/README.md](agent/README.md).

</details>

---

## Repository Layout & Documentation

| Path / Doc | Purpose | Stack / Notes | License |
| --- | --- | --- | --- |
| [platform/](platform/README.md) | Enterprise AI control plane (single binary + embedded admin UI) | Go 1.27, React 19, Tailwind 4, PostgreSQL | [DSH Neigong (Apache-2.0+)](platform/LICENSE) |
| [agent/](agent/README.md) | Employee desktop / web / CLI agent (local reasoning & tools) | TypeScript, Node ≥ 24.9, Electron, Python SDK | [MIT (upstream)](agent/LICENSE) / [DSH Neigong](LICENSE) |
| [neigong-market/](neigong-market/README.md) | Curated enterprise market (42 verified plugins · 4 packs · [Live Site](https://market.neigong.mediaprogram.cn)) | Read-only `/npm/`, Format-1 `index.json`, SHA-256 report | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [integrations/](integrations/README.md) | Verified legacy system integrations (Redmine 6 · Gitea 1.22) | Docker Compose + reproducible E2E suites (`verify.mjs`) | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [Stress & Red-Team Report](docs/reports/2026-12-03_real-scenario-stress-test.md) | 6 real legacy scenarios & high-intensity red-team dossier | Dynamic signing, RS256 `ee_jwt`, 30-way quota & `legacy-probe` | — |
| [website/index.html](website/index.html) | Interactive 3D website + 8 videos (ZH/EN · [Live Site](https://neigong-ai.github.io/dsh-neigong/)) | Self-contained static HTML/CSS/JS | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [deck/index.html](deck/index.html) | Executive product deck (13 slides · [PDF](deck/dsh-neigong-deck.pdf)) | Self-contained static HTML slides | [DSH Neigong (Apache-2.0+)](LICENSE) |
| [VISION.md](VISION.md) | Product philosophy & architecture direction | Local execution, centralized governance | — |
| [Deployment Guide](platform/deploy/README.md) | Docker Compose, systemd & air-gapped deployment | Single-binary & intranet rollout | — |
| [Access Control](platform/docs/access-control.md) | Enterprise RBAC, appointments & dual review | Departments, projects & role preview | — |
| [Identity Federation & SCIM 2.0](platform/docs/identity-federation.md) | Multi-IdP, SCIM 2.0, external maps & transfer cleanup | Fail-Closed mapping, tool dept ACL | — |
| [Workbench Panels](platform/docs/workbench-panels.md) | Interactive visual panels for legacy system apps | KPIs, searchable tables/drawers, boards, app tables | — |
| [Plugins & Extensions](platform/docs/plugins.md) | Declarative/service extensions, credentials & governance | OpenAPI, OAuth, named secrets, deps | — |
| [IM Channels (Zero Public Ports)](platform/docs/im-channels.md) | Feishu WebSocket / DingTalk Stream / WeCom Bot | Outbound connections, staff binding & write cards | — |
| [Feishu & Directory](platform/docs/feishu.md) | Feishu SSO, org sync & approval cards | Plus LDAP & OIDC support | — |

---

## Community & Feedback

The desktop trial passcode is pinned in our **Feishu Community Group**—join directly to auto-provision an isolated trial account. For product feedback, bug reports, enterprise POCs, or commercial licensing, reach out on WeChat (or open a thread on [GitHub Discussions](https://github.com/neigong-ai/dsh-neigong/discussions) & [Issues](https://github.com/neigong-ai/dsh-neigong/issues)):

<table>
  <tr>
    <td align="center" width="320">
      <img src="docs/assets/feishu-group-qr.png" alt="DSH Neigong Feishu Open-Source Community QR" width="180" /><br />
      <b>Feishu Community Group (Permanent · Passcode)</b><br />
      <sub>Scan with Feishu to join directly and grab the pinned desktop passcode</sub>
    </td>
    <td align="center" width="320">
      <img src="docs/assets/wechat-contact-qr.png" alt="WeChat QR for product feedback and commercial inquiries" width="180" /><br />
      <b>WeChat (Feedback · Enterprise POC &amp; Licensing)</b><br />
      <sub>Note <code>Neigong</code> for product feedback, self-hosting help, or enterprise delivery</sub>
    </td>
  </tr>
</table>

---

## License & Acknowledgments

- **Privacy by default**: No preset external cloud or enterprise server URL, and telemetry/external feedback remain disabled unless explicitly configured; see [SECURITY.md](SECURITY.md) for vulnerability reporting and [CONTRIBUTING.md](CONTRIBUTING.md) for contribution guidelines.
- This project as a whole (root, `platform/`, `neigong-market/`, `integrations/`, official extensions, and enterprise integration layers) is licensed under the [DSH Neigong Open Source License](LICENSE) (Apache License 2.0 with Additional Conditions): **free for individual and internal enterprise use**, with no copyleft restriction on enterprise-built extensions or micro-apps; commercial multi-tenant/managed SaaS hosting and white-label/rebranded commercial resale require a separate Commercial License.
- Upstream compliance & attribution: upstream DSH code in `agent/` retains its [MIT License](agent/LICENSE) and [third-party notices](agent/THIRD_PARTY_NOTICES.md); upstream `dsh-ee` (Apache-2.0) attribution and modification disclosures are preserved in [platform/NOTICE](platform/NOTICE).
- Thank you to [DSH (DeepSeek Harness)](https://github.com/deepseek-ai/deepseek-harness) for the client foundation and plugin ecosystem, and to [dsh-ee](https://github.com/hikariming/dsh-ee) for the enterprise server foundation. Upstream licenses, copyright statements, and third-party notices are preserved in each directory. This project is independently maintained and has no affiliation with or endorsement from upstream authors.

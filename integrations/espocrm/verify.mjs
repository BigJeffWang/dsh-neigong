import { spawn, spawnSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, "../..");

const ESPOCRM_PORT = Number(process.env.ESPOCRM_PORT || 13002);
const DSH_PORT = Number(process.env.DSH_PORT || 28082);
const PROXY_PORT = Number(process.env.PROXY_PORT || 29105);

const ESPOCRM_URL = `http://127.0.0.1:${ESPOCRM_PORT}`;
const DSH_BASE = `http://127.0.0.1:${DSH_PORT}`;
const DSH_ADDR = `127.0.0.1:${DSH_PORT}`;

const ESPOCRM_ADMIN_USER = process.env.ESPOCRM_ADMIN_USERNAME || "admin";
const ESPOCRM_ADMIN_PASS = process.env.ESPOCRM_ADMIN_PASSWORD || "AdminPassword123!";
const ADMIN_BASIC = "Basic " + Buffer.from(`${ESPOCRM_ADMIN_USER}:${ESPOCRM_ADMIN_PASS}`).toString("base64");

const EXE = process.platform === "win32" ? ".exe" : "";
const DSH_BIN = process.env.DSH_BIN || path.join(ROOT, "platform/dist", `dsh-neigong${EXE}`);
const PG_ADMIN_DSN = process.env.PG_ADMIN_DSN || process.env.DSH_NEIGONG_TEST_DSN || "postgres://postgres@127.0.0.1:5432/postgres";
const PG_CONTAINER = process.env.PG_CONTAINER || "dsh-neigong-dev-pg";
const TEST_DB = `dsh_neigong_espocrm_int_${crypto.randomBytes(3).toString("hex")}`;

function dsnWithDB(base, db) {
  const u = new URL(base);
  u.pathname = `/${db}`;
  return u.toString();
}

const TEST_DSN = dsnWithDB(PG_ADMIN_DSN, TEST_DB);
const ADMIN_PW = "AdminTestPass123!";
const USER_MAP = JSON.stringify({
  alice: "crm_emp_001",
  carol: "crm_mgr_003",
  dave: "crm_auditor_004",
  eve: "crm_resigned_005",
});

const ESPOCRM_OPENAPI = fs.readFileSync(path.join(HERE, "openapi.json"), "utf8");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function assert(cond, msg) {
  if (!cond) throw new Error(`ASSERTION FAILED: ${msg}`);
}

function runCmd(cmd, args, opts = {}) {
  const r = spawnSync(cmd, args, { encoding: "utf8", ...opts });
  if (r.status !== 0) {
    throw new Error(`Command failed: ${cmd} ${args.join(" ")}\n${r.stderr || r.stdout}`);
  }
  return r.stdout;
}

function execSQL(sql) {
  const direct = spawnSync("psql", [PG_ADMIN_DSN, "-v", "ON_ERROR_STOP=1", "-c", sql], { encoding: "utf8" });
  if (!direct.error && direct.status === 0) return;
  if (direct.error && direct.error.code !== "ENOENT") {
    throw new Error(`psql failed: ${direct.error.message}`);
  }
  const u = new URL(PG_ADMIN_DSN);
  const user = decodeURIComponent(u.username || "postgres");
  const db = u.pathname.replace(/^\//, "") || "postgres";
  const r = spawnSync("docker", ["exec", PG_CONTAINER, "psql", "-U", user, "-d", db, "-v", "ON_ERROR_STOP=1", "-c", sql], { encoding: "utf8" });
  if (r.status !== 0) {
    throw new Error(`docker exec psql failed: ${r.stderr || r.stdout || direct.stderr}`);
  }
}

class CookieClient {
  constructor(base) {
    this.base = base;
    this.cookie = "";
  }
  async req(method, p, body, extraHeaders = {}) {
    const headers = { ...extraHeaders };
    if (this.cookie) headers["Cookie"] = this.cookie;
    let payload;
    if (body !== undefined && body !== null) {
      headers["Content-Type"] = "application/json";
      payload = JSON.stringify(body);
    }
    const resp = await fetch(this.base + p, { method, headers, body: payload });
    const setCookies = resp.headers.getSetCookie ? resp.headers.getSetCookie() : [];
    for (const sc of setCookies) {
      const pair = sc.split(";")[0];
      const [k, v] = pair.split("=");
      if (v === "") continue;
      if (k === "dsh_ent_session") this.cookie = pair;
    }
    const text = await resp.text();
    let json = null;
    try {
      json = JSON.parse(text);
    } catch {}
    return { status: resp.status, text, json };
  }
}

async function espoAPI(method, p, body, auth = ADMIN_BASIC) {
  const headers = { Authorization: auth, Accept: "application/json" };
  let payload;
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }
  const resp = await fetch(ESPOCRM_URL + p, { method, headers, body: payload });
  const text = await resp.text();
  let json = null;
  try {
    json = JSON.parse(text);
  } catch {}
  return { status: resp.status, text, json };
}

async function findBy(entity, field, value) {
  const r = await espoAPI("GET", `/api/v1/${entity}?maxSize=200`);
  assert(r.status === 200, `list ${entity}: ${r.status} ${r.text}`);
  return (r.json.list || []).find((row) => row[field] === value) || null;
}

async function seedEspoCRM() {
  const adminMe = await espoAPI("GET", "/api/v1/App/user");
  assert(adminMe.status === 200, `admin App/user: ${adminMe.status} ${adminMe.text}`);
  const adminId = adminMe.json.user.id;

  const ensureTeam = async (name) => {
    const existing = await findBy("Team", "name", name);
    if (existing) return existing.id;
    const r = await espoAPI("POST", "/api/v1/Team", { name });
    assert(r.status === 200, `create team ${name}: ${r.status} ${r.text}`);
    return r.json.id;
  };
  const teams = {
    east: await ensureTeam("team-east"),
    west: await ensureTeam("team-west"),
  };

  const ensureRole = async (name, data, fieldData) => {
    const existing = await findBy("Role", "name", name);
    if (existing) {
      const r = await espoAPI("PUT", `/api/v1/Role/${existing.id}`, { data, fieldData });
      assert(r.status === 200, `update role ${name}: ${r.status} ${r.text}`);
      return existing.id;
    }
    const r = await espoAPI("POST", "/api/v1/Role", { name, data, fieldData });
    assert(r.status === 200, `create role ${name}: ${r.status} ${r.text}`);
    return r.json.id;
  };

  const roles = {
    salesOwn: await ensureRole(
      "Sales Own Role",
      {
        Account: { create: "yes", read: "own", edit: "own", delete: "no" },
        Opportunity: { create: "yes", read: "own", edit: "own", delete: "no" },
      },
      {
        Account: { sicCode: { read: "no", edit: "no" } },
      }
    ),
    salesMgr: await ensureRole(
      "Sales Team Manager Role",
      {
        Account: { create: "yes", read: "team", edit: "team", delete: "no" },
        Opportunity: { create: "yes", read: "team", edit: "team", delete: "no" },
      },
      {
        Account: { sicCode: { read: "yes", edit: "yes" } },
      }
    ),
    auditor: await ensureRole(
      "CRM Auditor Role",
      {
        Account: { create: "no", read: "all", edit: "no", delete: "no" },
        Opportunity: { create: "no", read: "all", edit: "no", delete: "no" },
      },
      {
        Account: { sicCode: { read: "no", edit: "no" } },
      }
    ),
  };

  const ensureAPIUser = async (userName, emailAddress, teamId, roleId, isActive) => {
    const existing = await findBy("User", "userName", userName);
    if (existing) {
      const u = await espoAPI("PUT", `/api/v1/User/${existing.id}`, {
        emailAddress,
        isActive,
        teamsIds: [teamId],
        rolesIds: [roleId],
      });
      assert(u.status === 200, `update user ${userName}: ${u.status} ${u.text}`);
      const d = await espoAPI("GET", `/api/v1/User/${existing.id}`);
      assert(d.status === 200 && d.json.apiKey, `get user apiKey ${userName}: ${d.status} ${d.text}`);
      return { id: d.json.id, userName: d.json.userName, apiKey: d.json.apiKey };
    }
    const r = await espoAPI("POST", "/api/v1/User", {
      userName,
      lastName: userName,
      type: "api",
      authMethod: "ApiKey",
      emailAddress,
      isActive,
      teamsIds: [teamId],
      rolesIds: [roleId],
    });
    assert(r.status === 200 && r.json.apiKey, `create api user ${userName}: ${r.status} ${r.text}`);
    return { id: r.json.id, userName: r.json.userName, apiKey: r.json.apiKey };
  };

  const users = {
    alice: await ensureAPIUser("crm_emp_001", "alice@acme.local", teams.east, roles.salesOwn, true),
    bob: await ensureAPIUser("crm_emp_002", "bob@acme.local", teams.west, roles.salesMgr, true),
    carol: await ensureAPIUser("crm_mgr_003", "carol@acme.local", teams.east, roles.salesMgr, true),
    dave: await ensureAPIUser("crm_auditor_004", "dave@acme.local", teams.east, roles.auditor, true),
    eve: await ensureAPIUser("crm_resigned_005", "eve@acme.local", teams.east, roles.salesOwn, false),
  };

  const listAcc = await espoAPI("GET", "/api/v1/Account?maxSize=200");
  assert(listAcc.status === 200, `list seeded accounts: ${listAcc.status}`);
  for (const row of listAcc.json.list || []) {
    if (["East-Alice-VIP", "East-Carol-Private", "West-Bob-Gov", "East-Alice-NewDeal"].includes(row.name)) {
      await espoAPI("DELETE", `/api/v1/Account/${row.id}`);
    }
  }

  const createAcc = async (name, sicCode, assignedUserId, teamId) => {
    const r = await espoAPI("POST", "/api/v1/Account", {
      name,
      sicCode,
      assignedUserId,
      teamsIds: [teamId],
    });
    assert(r.status === 200, `create account ${name}: ${r.status} ${r.text}`);
    return r.json.id;
  };

  const accounts = {
    eastAlice: await createAcc("East-Alice-VIP", "MARGIN-EAST-A", users.alice.id, teams.east),
    eastCarol: await createAcc("East-Carol-Private", "MARGIN-EAST-C", users.carol.id, teams.east),
    westBob: await createAcc("West-Bob-Gov", "MARGIN-WEST-B", users.bob.id, teams.west),
  };

  return { adminId, teams, roles, users, accounts };
}

async function issueEmployeeTokenViaDeviceFlow(base, username, password) {
  const dcResp = await fetch(`${base}/api/device/code`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      client_name: `e2e-agent-${username}`,
      client_os: process.platform,
      client_version: "1.0.0",
    }),
  });
  const dcText = await dcResp.text();
  assert(dcResp.status === 200, `device/code for ${username}: ${dcResp.status} ${dcText}`);
  const dc = JSON.parse(dcText);
  const userCode = String(dc.user_code).replace(/-/g, "");

  const c = new CookieClient(base);
  let r = await c.req("POST", "/api/auth/authorize-login", { username, password });
  assert(r.status === 200, `authorize-login for ${username}: ${r.status} ${r.text}`);

  r = await c.req("POST", `/api/device/${userCode}`, { approve: true });
  assert(r.status === 200, `device approve for ${username}: ${r.status} ${r.text}`);

  const tokResp = await fetch(`${base}/api/device/token`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ device_code: dc.device_code }),
  });
  const tokText = await tokResp.text();
  assert(tokResp.status === 200, `device/token for ${username}: ${tokResp.status} ${tokText}`);
  const tok = JSON.parse(tokText);
  return { sessionClient: c, accessToken: tok.access_token };
}

async function mcpCall(base, token, toolName, args = {}, extraHeaders = {}) {
  const resp = await fetch(`${base}/mcp`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json, text/event-stream",
      Authorization: `Bearer ${token}`,
      ...extraHeaders,
    },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name: toolName, arguments: args },
    }),
  });
  const text = await resp.text();
  if (resp.status !== 200) {
    throw new Error(`MCP HTTP ${resp.status}: ${text}`);
  }
  const rpc = JSON.parse(text);
  if (rpc.error) {
    throw new Error(`MCP JSON-RPC error: ${JSON.stringify(rpc.error)}`);
  }
  const r = rpc.result;
  const outText = (r.content || []).map((c) => c.text || "").join("");
  let parsed = null;
  try {
    parsed = JSON.parse(outText);
  } catch {}
  return { isError: Boolean(r.isError), text: outText, json: parsed };
}

async function waitHTTP(url, label, timeoutMs = 30000, okStatuses = [200]) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const r = await fetch(url);
      if (okStatuses.includes(r.status)) return;
    } catch {}
    await sleep(250);
  }
  throw new Error(`Timeout waiting for ${label} at ${url}`);
}

const procs = [];
const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), "dsh-neigong-espocrm-int-"));
const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "dsh-espocrm-bins-"));
const results = [];

function record(id, title, detail) {
  results.push({ id, title, status: "PASS", detail });
  console.log(`✅ [${id}] ${title}\n   → ${detail}`);
}

async function main() {
  try {
    assert(fs.existsSync(DSH_BIN), `dsh-neigong binary not found at ${DSH_BIN}; build platform first`);
    await waitHTTP(`${ESPOCRM_URL}/api/v1/App/user`, "EspoCRM", 30000, [200, 401]);
    console.log("Seeding EspoCRM teams, roles, API users, and accounts...");
    const seed = await seedEspoCRM();

    const proxyBin = path.join(binDir, `legacy-http-proxy${EXE}`);
    runCmd("go", ["build", "-o", proxyBin, "."], {
      cwd: path.join(ROOT, "platform/extensions/official/legacy-http-proxy"),
      env: process.env,
    });

    console.log(`Creating isolated PG database: ${TEST_DB}`);
    execSQL(`CREATE DATABASE "${TEST_DB}"`);

    const dshLog = fs.openSync(path.join(dataDir, "dsh-neigong.log"), "w");
    procs.push(
      spawn(DSH_BIN, [], {
        env: {
          ...process.env,
          DSH_NEIGONG_ADDR: DSH_ADDR,
          DSH_NEIGONG_DSN: TEST_DSN,
          DSH_NEIGONG_SECRET_KEY: crypto.randomBytes(32).toString("base64"),
          DSH_NEIGONG_BOOTSTRAP_ADMIN: "admin",
          DSH_NEIGONG_BOOTSTRAP_ADMIN_PASSWORD: ADMIN_PW,
          DSH_NEIGONG_DATA_DIR: dataDir,
        },
        stdio: ["ignore", dshLog, dshLog],
      })
    );
    await waitHTTP(`${DSH_BASE}/api/auth/methods`, "dsh-neigong");

    const pxLog = fs.openSync(path.join(dataDir, "legacy-http-proxy.log"), "w");
    procs.push(
      spawn(
        proxyBin,
        [
          `-addr=127.0.0.1:${PROXY_PORT}`,
          `-upstream=${ESPOCRM_URL}`,
          `-issuer=${DSH_BASE}`,
          "-audience=espocrm-openapi",
          "-upstream-auth-header=Authorization",
          "-lookup-mode=espocrm",
          `-user-map=${USER_MAP}`,
          "-cache-seconds=0",
        ],
        {
          env: { ...process.env, LEGACY_UPSTREAM_AUTH_VALUE: ADMIN_BASIC },
          stdio: ["ignore", pxLog, pxLog],
        }
      )
    );
    await waitHTTP(`http://127.0.0.1:${PROXY_PORT}/healthz`, "legacy-http-proxy(espocrm)");

    const admin = new CookieClient(DSH_BASE);
    let r = await admin.req("POST", "/api/auth/login", { username: "admin", password: ADMIN_PW });
    assert(r.status === 200, `admin login: ${r.status} ${r.text}`);

    r = await admin.req("GET", "/api/settings");
    assert(r.status === 200, `get settings: ${r.status}`);
    r = await admin.req("PUT", "/api/admin/settings", { ...r.json, baseUrl: DSH_BASE });
    assert(r.status === 200, `put baseUrl: ${r.status} ${r.text}`);

    r = await admin.req("PUT", "/api/admin/write-confirm", { mode: "always" });
    assert(r.status === 200, `put write-confirm always: ${r.status} ${r.text}`);

    r = await admin.req("POST", "/api/hub", {
      kind: "connection",
      slug: "espocrm",
      delivery: "auto",
      spec: {
        title: "EspoCRM 客户管理（ee_jwt 透明代理）",
        description: "通过 legacy-http-proxy 零改造接入 EspoCRM",
        type: "openapi",
        url: `http://127.0.0.1:${PROXY_PORT}`,
        openapi: ESPOCRM_OPENAPI,
        auth: { type: "none" },
        user_auth: { mode: "ee_jwt", audience: "espocrm-openapi", claims: ["dept", "roles", "idp_sub"] },
      },
    });
    assert(r.status === 201, `create espocrm conn: ${r.status} ${r.text}`);
    const espoAssetID = r.json.asset.id;

    for (const tool of ["createAccount", "createOpportunity"]) {
      r = await admin.req("PATCH", `/api/admin/connections/${espoAssetID}/tools/${tool}`, { enabled: true });
      assert(r.status === 204, `enable ${tool}: ${r.status}`);
    }

    r = await admin.req("POST", "/api/hub", {
      kind: "connection",
      slug: "espocrm-personal",
      delivery: "auto",
      spec: {
        title: "EspoCRM 个人密钥直连（user_secret）",
        description: "零管理员密钥，直接以员工个人 X-Api-Key 调用",
        type: "openapi",
        url: ESPOCRM_URL,
        openapi: ESPOCRM_OPENAPI,
        auth: { type: "none" },
        user_auth: { mode: "user_secret", header: "X-Api-Key", hint: "填写 EspoCRM 个人 API Key" },
      },
    });
    assert(r.status === 201, `create espocrm-personal conn: ${r.status} ${r.text}`);
    const personalAssetID = r.json.asset.id;

    const userDefs = [
      { name: "alice", email: "alice@acme.local", dept: "华东销售部", display: "Alice" },
      { name: "bob", email: "bob@acme.local", dept: "华西销售部", display: "Bob" },
      { name: "carol", email: "carol@acme.local", dept: "华东销售部", display: "Carol" },
      { name: "dave", email: "dave@acme.local", dept: "审计部", display: "Dave" },
      { name: "eve", email: "eve@acme.local", dept: "华东销售部", display: "Eve" },
      { name: "frank", email: "frank@acme.local", dept: "市场部", display: "Frank" },
    ];
    const clients = {};
    const tokens = {};
    for (const u of userDefs) {
      const pw = `${u.name}-Pass12345!`;
      r = await admin.req("POST", "/api/admin/users", {
        username: u.name,
        password: pw,
        display_name: u.display,
        department: u.dept,
        email: u.email,
      });
      assert(r.status === 201, `create user ${u.name}: ${r.status} ${r.text}`);
      const { sessionClient, accessToken } = await issueEmployeeTokenViaDeviceFlow(DSH_BASE, u.name, pw);
      clients[u.name] = sessionClient;
      tokens[u.name] = accessToken;
    }

    console.log("\n================ ESPOCRM LIVE 12-ITEM VERIFICATION ================\n");

    let res = await mcpCall(DSH_BASE, tokens.alice, "espocrm__whoami");
    assert(!res.isError && res.json.user?.userName === "crm_emp_001", `E01 alice whoami: ${res.text}`);
    record("E01", "异名显式映射对齐 (ee_jwt -> X-Api-Key)", `dsh-neigong:alice -> espocrm:crm_emp_001`);

    res = await mcpCall(DSH_BASE, tokens.bob, "espocrm__whoami");
    assert(!res.isError && res.json.user?.userName === "crm_emp_002", `E02 bob whoami: ${res.text}`);
    record("E02", "唯一企业邮箱自动对齐", `dsh-neigong:bob -> bob@acme.local -> espocrm:crm_emp_002`);

    res = await mcpCall(DSH_BASE, tokens.frank, "espocrm__listAccounts");
    assert(res.isError && res.text.includes("403"), `E03 frank expected 403: ${res.text}`);
    record("E03", "未映射幽灵账号 Fail-Closed 拒权", `frank 返回 HTTP 403，绝不回退默认或管理员账号`);

    res = await mcpCall(DSH_BASE, tokens.eve, "espocrm__listAccounts");
    assert(res.isError && res.text.includes("403"), `E04 eve expected 403: ${res.text}`);
    r = await espoAPI("PUT", `/api/v1/User/${seed.users.bob.id}`, { isActive: false });
    assert(r.status === 200, `E04 disable bob: ${r.status} ${r.text}`);
    try {
      res = await mcpCall(DSH_BASE, tokens.bob, "espocrm__listAccounts");
      assert(res.isError && res.text.includes("403"), `E04 dynamic revoke bob expected 403: ${res.text}`);
    } finally {
      await espoAPI("PUT", `/api/v1/User/${seed.users.bob.id}`, { isActive: true });
    }
    record("E04", "离职停用与运行时动态禁用实时生效", `eve(isActive=false) 与运行期停用的 bob 均立即返回 HTTP 403`);

    const listNames = async (who) => {
      const x = await mcpCall(DSH_BASE, tokens[who], "espocrm__listAccounts");
      assert(!x.isError, `listAccounts ${who}: ${x.text}`);
      return (x.json.list || []).map((a) => a.name).sort();
    };
    const [bobNames, carolNames] = await Promise.all([listNames("bob"), listNames("carol")]);
    assert(JSON.stringify(bobNames) === JSON.stringify(["West-Bob-Gov"]), `E05 bob: ${bobNames}`);
    assert(JSON.stringify(carolNames) === JSON.stringify(["East-Alice-VIP", "East-Carol-Private"]), `E05 carol: ${carolNames}`);
    record("E05", "跨团队横向隔离", `carol=${JSON.stringify(carolNames)}, bob=${JSON.stringify(bobNames)}`);

    const aliceNames = await listNames("alice");
    assert(JSON.stringify(aliceNames) === JSON.stringify(["East-Alice-VIP"]), `E06 alice: ${aliceNames}`);
    record("E06", "同团队 Own 行级私密隔离", `同在 team-east：alice=${JSON.stringify(aliceNames)}，carol=${JSON.stringify(carolNames)}`);

    for (const [label, id] of [["East-Carol-Private", seed.accounts.eastCarol], ["West-Bob-Gov", seed.accounts.westBob]]) {
      res = await mcpCall(DSH_BASE, tokens.alice, "espocrm__getAccount", { id });
      assert(res.isError && res.text.includes("403"), `E07 IDOR ${label} expected 403: ${res.text}`);
    }
    record("E07", "IDOR 按记录 ID 直查越权拦截", `alice 直查 East-Carol-Private 与 West-Bob-Gov 均被 EspoCRM 原生 403 拒绝`);

    const daveAccArgs = {
      body: { name: "Auditor-Unauthorized-Write", assignedUserId: seed.users.dave.id, teamsIds: [seed.teams.east] },
    };
    res = await mcpCall(DSH_BASE, tokens.dave, "espocrm__createAccount", daveAccArgs);
    assert(res.isError && res.text.includes("/confirm/"), `E08 confirm: ${res.text}`);
    let confs = await clients.dave.req("GET", "/api/me/confirmations");
    r = await clients.dave.req("POST", `/api/me/confirmations/${confs.json.items[0].id}`, { approve: true });
    assert(r.status === 200, `E08 approve: ${r.status}`);
    res = await mcpCall(DSH_BASE, tokens.dave, "espocrm__createAccount", daveAccArgs);
    assert(res.isError && res.text.includes("403"), `E08 dave expected 403: ${res.text}`);
    record("E08", "只读角色写越权拦截（双层交集）", `dave 批准写确认后仍被 EspoCRM 原生 403 拒写`);

    const aliceAccArgs = {
      body: { name: "East-Alice-NewDeal", assignedUserId: seed.users.alice.id, teamsIds: [seed.teams.east] },
    };
    res = await mcpCall(DSH_BASE, tokens.alice, "espocrm__createAccount", aliceAccArgs);
    assert(res.isError && res.text.includes("/confirm/"), `E09 confirm: ${res.text}`);
    confs = await clients.alice.req("GET", "/api/me/confirmations");
    const cid = confs.json.items[0].id;
    r = await clients.bob.req("POST", `/api/me/confirmations/${cid}`, { approve: true });
    assert(r.status === 404, `E09 cross-user approve expected 404, got ${r.status}`);
    r = await clients.alice.req("POST", `/api/me/confirmations/${cid}`, { approve: true });
    assert(r.status === 200, `E09 alice approve: ${r.status}`);
    res = await mcpCall(DSH_BASE, tokens.alice, "espocrm__createAccount", aliceAccArgs);
    assert(!res.isError && res.json.id, `E09 alice createAccount failed: ${res.text}`);
    const createdAcc = res.json;
    const replay = await mcpCall(DSH_BASE, tokens.alice, "espocrm__createAccount", aliceAccArgs);
    assert(replay.isError && replay.text.includes("/confirm/"), `E09 replay expected confirm: ${replay.text}`);
    record("E09", "服务端写前二次确认（防代批/防重放）", `bob 代批返回 404；alice 批准后仅执行一次，重放再次拦截`);

    assert(createdAcc.createdById === seed.users.alice.id && createdAcc.createdById !== seed.adminId, `E10 createdById mismatch: ${createdAcc.createdById}`);
    record("E10", "写操作真实员工归属（非管理员代签）", `新建客户 ${createdAcc.id} 的 createdById=${createdAcc.createdById}（crm_emp_001）`);

    const carolAcc = await mcpCall(DSH_BASE, tokens.carol, "espocrm__getAccount", { id: seed.accounts.eastAlice });
    const aliceAcc = await mcpCall(DSH_BASE, tokens.alice, "espocrm__getAccount", { id: seed.accounts.eastAlice });
    const daveAcc = await mcpCall(DSH_BASE, tokens.dave, "espocrm__getAccount", { id: seed.accounts.eastAlice });
    assert(!carolAcc.isError && carolAcc.json.sicCode === "MARGIN-EAST-A", `E11 carol sicCode: ${carolAcc.text}`);
    assert(!aliceAcc.isError && !("sicCode" in aliceAcc.json), `E11 alice leaked sicCode: ${aliceAcc.text}`);
    assert(!daveAcc.isError && !("sicCode" in daveAcc.json), `E11 dave leaked sicCode: ${daveAcc.text}`);
    for (const blocked of ["/api/v1/User", "/api/v1/user", "/api/v1/User/u1", "/api/v1/ApiUser", "/api/v1/Role", "/api/v1/Settings"]) {
      const br = await fetch(`http://127.0.0.1:${PROXY_PORT}${blocked}`);
      assert(br.status === 403, `E11 blocked path ${blocked} expected 403, got ${br.status}`);
    }
    record("E11", "字段级脱敏与高危管理端点封禁", `carol 可读 sicCode；alice/dave 被剥离；/User /Role /Settings 均 403`);

    res = await mcpCall(DSH_BASE, tokens.bob, "espocrm-personal__listAccounts");
    assert(res.isError && res.text.includes(`/credentials/${personalAssetID}`), `E12 bob expected /credentials/${personalAssetID}: ${res.text}`);
    r = await clients.alice.req("PUT", `/api/me/connections/${personalAssetID}/credential`, { secret: seed.users.alice.apiKey });
    assert(r.status === 204, `E12 alice PUT key: ${r.status} ${r.text}`);
    r = await clients.carol.req("PUT", `/api/me/connections/${personalAssetID}/credential`, { secret: seed.users.carol.apiKey });
    assert(r.status === 204, `E12 carol PUT key: ${r.status} ${r.text}`);

    const pAlice = await mcpCall(DSH_BASE, tokens.alice, "espocrm-personal__listAccounts");
    const pCarol = await mcpCall(DSH_BASE, tokens.carol, "espocrm-personal__listAccounts");
    assert(!pAlice.isError && !pCarol.isError, `E12 list error`);
    const pAliceNames = (pAlice.json.list || []).map((a) => a.name).sort();
    const pCarolNames = (pCarol.json.list || []).map((a) => a.name).sort();
    assert(JSON.stringify(pAliceNames) === JSON.stringify(["East-Alice-NewDeal", "East-Alice-VIP"]), `E12 alice: ${pAliceNames}`);
    assert(JSON.stringify(pCarolNames) === JSON.stringify(["East-Alice-NewDeal", "East-Alice-VIP", "East-Carol-Private"]), `E12 carol: ${pCarolNames}`);
    const pAliceDetail = await mcpCall(DSH_BASE, tokens.alice, "espocrm-personal__getAccount", { id: seed.accounts.eastAlice });
    const pCarolDetail = await mcpCall(DSH_BASE, tokens.carol, "espocrm-personal__getAccount", { id: seed.accounts.eastAlice });
    assert(!("sicCode" in pAliceDetail.json) && pCarolDetail.json.sicCode === "MARGIN-EAST-A", `E12 field ACL mismatch`);
    record("E12", "个人 X-Api-Key 直连模式 (user_secret)", `alice 仅见本人客户且隐藏 sicCode；carol 见本团队全部客户并可读 sicCode`);

    console.log(`\n🎉 ESPOCRM INTEGRATION: ALL ${results.length}/${results.length} LIVE TESTS PASSED!`);
  } finally {
    for (const p of procs) {
      try {
        p.kill("SIGTERM");
      } catch {}
    }
    await sleep(400);
    for (const p of procs) {
      try {
        p.kill("SIGKILL");
      } catch {}
    }
    try {
      execSQL(`DROP DATABASE IF EXISTS "${TEST_DB}" WITH (FORCE)`);
    } catch {}
    fs.rmSync(dataDir, { recursive: true, force: true });
    fs.rmSync(binDir, { recursive: true, force: true });
  }
}

main().catch((err) => {
  console.error("\n❌ ESPOCRM VERIFY FAILED:", err.message);
  process.exit(1);
});

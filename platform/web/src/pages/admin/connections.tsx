import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { useTranslation } from "react-i18next";
import { Database, FileText, PackageOpen, Plus, Server, SlidersHorizontal, Sparkles } from "lucide-react";
import { api, type HubAsset } from "../../lib/api";
import { useApi } from "../../lib/use-api";
import { useAuth } from "../../lib/auth";
import { useStore } from "../../lib/store";
import { assetPath, scopeSummary } from "../../lib/hub";
import { LoadState } from "../../components/api-ui";
import { ScopeDialog, useScopeOptions } from "../../components/scope-dialog";
import { Badge, Button, Card, Notice, PageHeader, Empty, Toggle } from "../../components/ui";
import { EeJwtKeysCard, PermissionLevelBadge } from "../../components/connection-identity";
import { InstallExtensionButton } from "../../components/extension-install";
import { openAdminAssistant } from "../../components/admin-assistant";

const DEMO_CONN_READONLY_MSG = "当前为公开体验环境，暂不开放新增连接；3 分钟私有部署后即可接入任意企业内部系统。";

const DESKTOP_DOC_PROVIDERS = [
  { slug: "feishu-docs", titleKey: "editor.feishuDocs", descKey: "connections.docFeishuDesc" },
  { slug: "tencent-docs", titleKey: "editor.tencentDocs", descKey: "connections.docTencentDesc" },
] as const;

export default function AdminConnections() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { can } = useAuth();
  const { notify } = useStore();
  const hub = useApi(api.hub);
  const info = useApi(api.connectInfo);
  const authMethods = useApi(api.authMethods);
  const opts = useScopeOptions();
  const conns = (hub.data?.assets ?? []).filter((a) => a.kind === "connection");
  const bySlug = new Map(conns.map((c) => [c.slug, c]));
  const systemConns = conns.filter((c) => c.spec.type !== "desktop");
  const canManage = can("connections.manage");
  const isDemo = !!authMethods.data?.demo;
  const [demoTip, setDemoTip] = useState(false);
  const [busySlug, setBusySlug] = useState<string | null>(null);
  const [scopeTarget, setScopeTarget] = useState<HubAsset | null>(null);

  const showDemoReadOnly = () => {
    setDemoTip(true);
    notify(DEMO_CONN_READONLY_MSG);
  };

  const toggleDocProvider = async (
    slug: "feishu-docs" | "tencent-docs",
    title: string,
    description: string,
    next: boolean,
  ) => {
    if (isDemo) {
      showDemoReadOnly();
      return;
    }
    if (!canManage || busySlug) return;
    setBusySlug(slug);
    try {
      const existing = bySlug.get(slug);
      if (next) {
        if (!existing) {
          await api.createAsset({
            kind: "connection",
            slug,
            delivery: "auto",
            scope: { all: true, roles: [], users: [], departments: [] },
            spec: { type: "desktop", title, description },
          });
          notify(t("connections.docEnabledToast", { name: title }));
        } else {
          await api.patchAsset(existing.id, { status: "active" });
          notify(t("connections.docReenabledToast", { name: title }));
        }
      } else if (existing) {
        await api.patchAsset(existing.id, { status: "unpublished", note: t("connections.docDisableNote") });
        notify(t("connections.docDisabledToast", { name: title }));
      }
      await hub.reload();
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err));
    } finally {
      setBusySlug(null);
    }
  };

  return (
    <div>
      <PageHeader
        title={t("connections.title")}
        desc={t("connections.desc")}
        actions={
          <div className="flex flex-wrap gap-2">
            {isDemo ? (
              <Button variant="secondary" onClick={showDemoReadOnly}>
                <PackageOpen size={15} /> {t("extensions.install")}
              </Button>
            ) : (
              <InstallExtensionButton />
            )}
            <Button onClick={() => (isDemo ? showDemoReadOnly() : navigate("/assets/new?kind=connection"))}>
              <Plus size={15} /> {t("connections.add")}
            </Button>
          </div>
        }
      />
      {demoTip && (
        <Notice role="status" className="mb-4">
          {DEMO_CONN_READONLY_MSG}
        </Notice>
      )}
      {info.data && (
        <p className="mb-4 text-sm text-neutral-600">
          {t("asset.howConnection", { server: info.data.server_name, slug: "<…>" })}
        </p>
      )}
      <Card className="mb-6 p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-[15px] font-semibold text-neutral-900">{t("connections.adaptiveTitle")}</h2>
            <p className="mt-1 text-sm text-neutral-600">{t("connections.adaptiveDesc")}</p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" size="sm" onClick={() => (isDemo ? showDemoReadOnly() : navigate("/assets/new?kind=connection&preset=neigong-hr"))}>
              <Server size={14} /> 接入 NeiGong-HR
            </Button>
            <Button variant="secondary" size="sm" onClick={() => (isDemo ? showDemoReadOnly() : navigate("/assets/new?kind=connection&preset=neigong-data"))}>
              <Database size={14} /> 接入 NeiGong-Data
            </Button>
            <Button variant="secondary" size="sm" onClick={() => (isDemo ? showDemoReadOnly() : navigate("/assets/new?kind=connection&type=sql"))}>
              <Database size={14} /> {t("connections.adaptiveQuickSql")}
            </Button>
            <Button size="sm" onClick={() => openAdminAssistant(t("connections.adaptiveAskPrompt"))}>
              <Sparkles size={14} /> {t("connections.adaptiveAskBtn")}
            </Button>
          </div>
        </div>
        <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-4">
          {([
            ["connections.adaptiveP1Title", "connections.adaptiveP1Desc"],
            ["connections.adaptiveP2Title", "connections.adaptiveP2Desc"],
            ["connections.adaptiveP3Title", "connections.adaptiveP3Desc"],
            ["connections.adaptiveP4Title", "connections.adaptiveP4Desc"],
          ] as const).map(([titleKey, descKey]) => (
            <div key={titleKey} className="rounded-lg border border-neutral-100 bg-neutral-50/70 p-3">
              <div className="text-xs font-semibold text-neutral-900">{t(titleKey)}</div>
              <p className="mt-1 text-xs leading-relaxed text-neutral-600">{t(descKey)}</p>
            </div>
          ))}
        </div>
        <div className="mt-3 rounded-lg border border-brand-200/70 bg-brand-50/50 px-3.5 py-2.5 text-xs text-neutral-700">
          <span className="font-semibold text-brand-900">{t("connections.adaptiveTeamTitle")}：</span>
          <span>{t("connections.adaptiveTeamDesc")}</span>
        </div>
      </Card>
      <section className="mb-6">
        <div className="mb-3">
          <h2 className="text-[15px] font-semibold text-neutral-900">{t("connections.docSectionTitle")}</h2>
          <p className="mt-0.5 text-sm text-neutral-500">{t("connections.docSectionDesc")}</p>
        </div>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          {DESKTOP_DOC_PROVIDERS.map(({ slug, titleKey, descKey }) => {
            const title = t(titleKey);
            const description = t(descKey);
            const existing = bySlug.get(slug);
            const active = existing?.status === "active";
            return (
              <Card key={slug} className="flex flex-col justify-between p-5">
                <div>
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-brand-50 text-brand-700">
                        <FileText size={16} />
                      </span>
                      <div className="min-w-0">
                        <div className="truncate font-medium text-neutral-900">{title}</div>
                        <div className="font-mono text-xs text-neutral-500">{slug}</div>
                      </div>
                    </div>
                    <Toggle
                      checked={active}
                      disabled={!canManage || busySlug === slug}
                      aria-label={t("connections.docToggleAria", { name: title })}
                      onChange={(v) => void toggleDocProvider(slug, title, description, v)}
                    />
                  </div>
                  <p className="mt-3 text-sm leading-relaxed text-neutral-600">{description}</p>
                </div>
                <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-neutral-100 pt-3">
                  <div className="flex flex-wrap items-center gap-1.5 text-xs text-neutral-600">
                    {!existing ? (
                      <Badge tone="slate">{t("connections.docNotEnabled")}</Badge>
                    ) : existing.status === "unpublished" ? (
                      <Badge tone="red">{t("hub.unpublishedBadge")}</Badge>
                    ) : (
                      <Badge tone="green">{t("users.active")}</Badge>
                    )}
                    {existing && (
                      <>
                        <span>{scopeSummary(t, existing.scope, opts.roleName)}</span>
                        {existing.delivery === "auto" && <Badge tone="brand">{t("hub.autoBadge")}</Badge>}
                      </>
                    )}
                  </div>
                  {existing && (
                    <div className="flex items-center gap-1">
                      {canManage && !existing.owner_department_id && (
                        <Button variant="ghost" size="sm" onClick={() => setScopeTarget(existing)}>
                          <SlidersHorizontal size={13} /> {t("connections.docScopeBtn")}
                        </Button>
                      )}
                      <Link
                        to={assetPath(existing.id)}
                        className="rounded px-2 py-1 text-xs font-medium text-brand-700 hover:bg-brand-50"
                      >
                        {t("connections.docDetailBtn")}
                      </Link>
                    </div>
                  )}
                </div>
              </Card>
            );
          })}
          <Card className="flex flex-col justify-between border-dashed p-5">
            <div>
              <div className="flex items-start justify-between gap-3">
                <div className="flex min-w-0 items-center gap-2.5">
                  <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-neutral-100 text-neutral-700">
                    <Server size={16} />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate font-medium text-neutral-900">{t("connections.docCustomTitle")}</div>
                    <div className="text-xs text-neutral-500">{t("connections.docCustomBadge")}</div>
                  </div>
                </div>
              </div>
              <p className="mt-3 text-sm leading-relaxed text-neutral-600">{t("connections.docCustomDesc")}</p>
            </div>
            <div className="mt-4 flex items-center justify-end border-t border-neutral-100 pt-3">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => (isDemo ? showDemoReadOnly() : navigate("/assets/new?kind=connection"))}
              >
                <Plus size={14} /> {t("connections.docCustomAction")}
              </Button>
            </div>
          </Card>
        </div>
      </section>
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-[15px] font-semibold text-neutral-900">{t("connections.systemSectionTitle")}</h2>
      </div>
      <Card>
        <LoadState loading={hub.loading && !hub.data} error={hub.data ? null : hub.error} onRetry={hub.reload}>
          {systemConns.length === 0 ? (
            <Empty>{t("connections.empty")}</Empty>
          ) : (
            <div className="overflow-x-auto">
              <table className="tbl max-sm:min-w-[36rem]">
                <thead>
                  <tr>
                    <th className="px-5 py-2.5">{t("connections.colName")}</th>
                    <th className="px-5 py-2.5">{t("connections.colType")}</th>
                    <th className="px-5 py-2.5">{t("identity.permLevelTitle")}</th>
                    <th className="px-5 py-2.5 text-right">{t("connections.colTools")}</th>
                    <th className="px-5 py-2.5 text-right">{t("connections.colUses")}</th>
                    <th className="px-5 py-2.5">{t("connections.colScope")}</th>
                    <th className="px-5 py-2.5">{t("connections.colStatus")}</th>
                  </tr>
                </thead>
                <tbody>
                  {systemConns.map((c) => (
                    <tr
                      key={c.id}
                      className="cursor-pointer border-t border-neutral-100 hover:bg-neutral-50"
                      onClick={(e) => {
                        if ((e.target as HTMLElement).closest("a, button, input")) return;
                        navigate(assetPath(c.id));
                      }}
                    >
                      <td className="px-5 py-3">
                        <Link to={assetPath(c.id)} className="font-medium text-neutral-900 hover:underline">
                          {c.spec.title}
                        </Link>
                        <div className="font-mono text-xs text-neutral-500">
                          {c.slug}
                          {c.spec.extension && <span className="ml-2">{c.spec.extension.id}@{c.spec.extension.version}</span>}
                        </div>
                      </td>
                      <td className="px-5 py-3 text-neutral-700">{c.spec.type === "desktop" ? t("connections.typeDesktop") : c.spec.type === "sql" ? t("connections.typeSql") : c.spec.type === "openapi" ? t("connections.typeOpenapi") : t("connections.typeMcp")}</td>
                      <td className="px-5 py-3">
                        <PermissionLevelBadge level={c.permission_level} />
                      </td>
                      <td className="px-5 py-3 text-right tabular-nums">
                        {c.tools} / {c.tools_total}
                      </td>
                      <td className="px-5 py-3 text-right tabular-nums">{c.uses.toLocaleString()}</td>
                      <td className="px-5 py-3 text-neutral-700">
                        {scopeSummary(t, c.scope, opts.roleName)}
                        {c.delivery === "auto" && (
                          <span className="ml-2">
                            <Badge tone="brand">{t("hub.autoBadge")}</Badge>
                          </span>
                        )}
                      </td>
                      <td className="px-5 py-3">
                        {c.status === "unpublished" ? <Badge tone="red">{t("hub.unpublishedBadge")}</Badge> : <Badge tone="green">{t("users.active")}</Badge>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </LoadState>
      </Card>
      {conns.some((c) => c.spec.user_auth?.mode === "ee_jwt") && <EeJwtKeysCard />}
      {scopeTarget && (
        <ScopeDialog
          open={!!scopeTarget}
          onOpenChange={(v) => {
            if (!v) setScopeTarget(null);
          }}
          title={t("asset.editScope")}
          scope={scopeTarget.pending_scope ?? scopeTarget.scope}
          delivery={scopeTarget.delivery}
          canDelivery={canManage}
          labels={{
            auto: t("asset.deliveryAuto"),
            optional: t("asset.deliveryOptional"),
            autoHint: t("editor.deliveryAutoHint"),
            optionalHint: t("editor.deliveryOptionalHint"),
          }}
          onSave={async (scope, delivery) => {
            await api.patchAsset(scopeTarget.id, canManage ? { scope, delivery } : { scope });
            notify(t("asset.scopeSaved"));
            setScopeTarget(null);
            await hub.reload();
          }}
        />
      )}
    </div>
  );
}

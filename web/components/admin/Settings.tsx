"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getAdminSettings, putAdminSettings } from "@/lib/api/endpoints";
import type { AdminUpdateSettingsRequest } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Button } from "@/components/ui/Button";
import { Alert, ErrorState, SkeletonRows } from "@/components/ui/feedback";
import { Field, Input, SegmentedControl, Textarea } from "@/components/ui/form";
import { Card, errMsg } from "./shared";
import { AnnouncementIcon, announcementTone } from "@/components/shell/AnnouncementBanner";

type Mode = "open" | "restricted" | "closed";
type Level = "info" | "warning" | "danger";

const lines = (s: string) => s.split(/[\n,;]+/).map((x) => x.trim()).filter(Boolean);

interface Form {
  instanceName: string;
  signupMode: Mode;
  domains: string;
  emails: string;
  maxWorkspaces: string;
  announcement: string;
  level: Level;
}

export function AdminSettings() {
  const t = useT().instanceAdmin;
  const toast = useToast();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: qk.admin("settings"), queryFn: () => getAdminSettings() });
  const [f, setF] = useState<Form | null>(null);

  useEffect(() => {
    if (!q.data) return;
    const s = q.data;
    setF({
      instanceName: s.instanceName,
      signupMode: s.signupMode as Mode,
      domains: s.allowedDomains.join("\n"),
      emails: s.allowedEmails.join("\n"),
      maxWorkspaces: String(s.maxWorkspacesPerUser),
      announcement: s.announcement,
      level: (s.announcementLevel as Level) || "info",
    });
  }, [q.data]);

  const save = useMutation({
    mutationFn: (body: AdminUpdateSettingsRequest) => putAdminSettings(body),
    onSuccess: (data) => {
      qc.setQueryData(qk.admin("settings"), data);
      qc.invalidateQueries({ queryKey: qk.instance() });
      qc.invalidateQueries({ queryKey: qk.admin("audit") });
      toast.success(t.saved);
    },
    onError: (e) => toast.error(errMsg(e)),
  });

  if (q.error) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (!f || !q.data) return <SkeletonRows rows={8} />;

  const set = <K extends keyof Form>(k: K, v: Form[K]) => setF({ ...f, [k]: v });
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    save.mutate({
      instanceName: f.instanceName,
      signupMode: f.signupMode,
      allowedDomains: lines(f.domains),
      allowedEmails: lines(f.emails),
      maxWorkspacesPerUser: Math.max(0, parseInt(f.maxWorkspaces, 10) || 0),
      announcement: f.announcement,
      announcementLevel: f.level,
    });
  };
  const modeDesc = { open: t.signupOpenDesc, restricted: t.signupRestrictedDesc, closed: t.signupClosedDesc }[f.signupMode];

  return (
    <form onSubmit={submit} className="flex max-w-[720px] flex-col gap-4">
      <Card title={t.general}>
        <Field label={t.instanceName} hint={t.instanceNameHint} required>
          {(p) => <Input {...p} value={f.instanceName} maxLength={120} onChange={(e) => set("instanceName", e.target.value)} />}
        </Field>
      </Card>

      <Card title={t.signup}>
        <div className="flex flex-col gap-3">
          <SegmentedControl<Mode>
            label={t.signup}
            value={f.signupMode}
            onChange={(v) => set("signupMode", v)}
            options={[
              { value: "open", label: t.signupOpen },
              { value: "restricted", label: t.signupRestricted },
              { value: "closed", label: t.signupClosed },
            ]}
          />
          <p className="text-[13px] text-ink-muted">{modeDesc}</p>
          {f.signupMode === "restricted" && (
            <div className="grid gap-3 sm:grid-cols-2">
              <Field label={t.allowedDomains} hint={t.allowedDomainsHint}>
                {(p) => <Textarea {...p} rows={4} value={f.domains} onChange={(e) => set("domains", e.target.value)} className="tabular-nums" />}
              </Field>
              <Field label={t.allowedEmails} hint={t.allowedEmailsHint}>
                {(p) => <Textarea {...p} rows={4} value={f.emails} onChange={(e) => set("emails", e.target.value)} className="tabular-nums" />}
              </Field>
            </div>
          )}
          {q.data.adminEmailsFromEnv.length > 0 && <Alert>{t.envAdmins(q.data.adminEmailsFromEnv.join(", "))}</Alert>}
        </div>
      </Card>

      <Card title={t.limits}>
        <Field label={t.maxWorkspaces} hint={t.maxWorkspacesHint}>
          {(p) => (
            <Input {...p} type="number" min={0} max={10000} value={f.maxWorkspaces} onChange={(e) => set("maxWorkspaces", e.target.value)} className="w-[140px]" />
          )}
        </Field>
      </Card>

      <Card title={t.announcement}>
        <div className="flex flex-col gap-3">
          <Field label={t.announcement} hint={t.announcementHint}>
            {(p) => (
              <Textarea {...p} rows={2} maxLength={500} value={f.announcement} placeholder={t.announcementPlaceholder} onChange={(e) => set("announcement", e.target.value)} />
            )}
          </Field>
          <SegmentedControl<Level>
            size="sm"
            label={t.level}
            value={f.level}
            onChange={(v) => set("level", v)}
            options={[
              { value: "info", label: t.levelInfo },
              { value: "warning", label: t.levelWarning },
              { value: "danger", label: t.levelDanger },
            ]}
          />
          {f.announcement.trim() && (
            <div className="flex flex-col gap-1">
              <span className="text-[13px] font-medium text-ink-2">{t.preview}</span>
              <div className={`flex items-center gap-2 rounded-md border px-3 py-2 text-[13px] ${announcementTone(f.level)}`}>
                <AnnouncementIcon level={f.level} className="shrink-0" />
                <p className="min-w-0 flex-1">{f.announcement}</p>
              </div>
            </div>
          )}
        </div>
      </Card>

      <div>
        <Button type="submit" variant="primary" loading={save.isPending}>{t.save}</Button>
      </div>
    </form>
  );
}

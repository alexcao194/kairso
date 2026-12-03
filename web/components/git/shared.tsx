"use client";

import { useToast } from "@/lib/toast/ToastProvider";
import { useT } from "@/lib/i18n";
import { Badge } from "@/components/ui/feedback";
import { mrTone, pipelineTone } from "@/lib/domain/git";
import { IconGithub, IconGitlab } from "@/components/icons";

/** Copies text and toasts the result. */
export function useCopy() {
  const toast = useToast();
  const t = useT().git;
  return (text: string, done?: string) =>
    navigator.clipboard.writeText(text).then(
      () => toast.success(done ?? t.copied),
      () => toast.error(t.copyFailed),
    );
}

/** GitLab or GitHub mark. */
export function ProviderIcon({ provider, size = 15, className }: { provider?: string; size?: number; className?: string }) {
  return provider === "github" ? <IconGithub size={size} className={className} /> : <IconGitlab size={size} className={className} />;
}

export function PipelineBadge({ status, provider }: { status?: string; provider?: string }) {
  const t = useT().git;
  if (!status) return null;
  return (
    <Badge tone={pipelineTone(status)}>
      {t.p(provider).pipeline} · {t.pipelineStates[status] ?? status}
    </Badge>
  );
}

export function MrStateBadge({ state }: { state?: string }) {
  const t = useT().git;
  if (!state) return null;
  return <Badge tone={mrTone(state)}>{t.states[state] ?? state}</Badge>;
}

"use client";

import { useEffect, useState } from "react";
import { useInstance } from "@/lib/hooks/instance";
import { useT } from "@/lib/i18n";
import { IconButton } from "@/components/ui/Button";
import { IconAlert, IconClose } from "@/components/icons";

const DISMISS_KEY = "kairso-announcement-dismissed";

const toneClass = {
  info: "border-accent-border bg-accent-soft text-accent-ink",
  warning: "border-warning-border bg-warning-bg text-warning",
  danger: "border-danger-border bg-danger-bg text-danger",
} as const;

/** The instance admin's announcement. Dismissing hides this exact text until it changes. */
export function AnnouncementBanner() {
  const t = useT().instanceAdmin;
  const { data } = useInstance();
  const text = data?.announcement?.trim() ?? "";
  const [dismissed, setDismissed] = useState<string | null>(null);

  useEffect(() => {
    try {
      setDismissed(localStorage.getItem(DISMISS_KEY));
    } catch {
      /* ignore */
    }
  }, []);

  if (!text || dismissed === text) return null;
  const level = (data?.announcementLevel ?? "info") as keyof typeof toneClass;

  return (
    <div role={level === "danger" ? "alert" : "status"} className={`flex items-center gap-2 border-b px-4 py-1.5 text-[12.5px] ${toneClass[level] ?? toneClass.info}`}>
      <IconAlert size={14} className="shrink-0" />
      <p className="min-w-0 flex-1">{text}</p>
      {level !== "danger" && (
        <IconButton
          label={t.dismiss}
          size="sm"
          variant="ghost"
          onClick={() => {
            setDismissed(text);
            try {
              localStorage.setItem(DISMISS_KEY, text);
            } catch {
              /* ignore */
            }
          }}
        >
          <IconClose size={13} />
        </IconButton>
      )}
    </div>
  );
}

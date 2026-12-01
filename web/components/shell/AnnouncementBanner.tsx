"use client";

import { useEffect, useState } from "react";
import { useInstance } from "@/lib/hooks/instance";
import { useT } from "@/lib/i18n";
import { IconButton } from "@/components/ui/Button";
import { IconAlert, IconClose, IconInfo } from "@/components/icons";

const DISMISS_KEY = "kairso-announcement-dismissed";

// "info" is a fixed blue, not the workspace accent: with a red brand color it would read as an error.
const toneClass = {
  info: "border-[var(--blue-line)] bg-[var(--blue-soft)] text-[var(--blue)]",
  warning: "border-warning-border bg-warning-bg text-warning",
  danger: "border-danger-border bg-danger-bg text-danger",
} as const;

export type AnnouncementLevel = keyof typeof toneClass;

export const announcementTone = (level?: string) => toneClass[(level as AnnouncementLevel) in toneClass ? (level as AnnouncementLevel) : "info"];

/** The icon for a level: "i" for info, a warning sign otherwise. */
export function AnnouncementIcon({ level, className = "" }: { level?: string; className?: string }) {
  return level === "warning" || level === "danger" ? <IconAlert size={14} className={className} /> : <IconInfo size={14} className={className} />;
}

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
  const level = data?.announcementLevel ?? "info";

  return (
    <div role={level === "danger" ? "alert" : "status"} className={`flex items-center gap-2 border-b px-4 py-1.5 text-[12.5px] ${announcementTone(level)}`}>
      <AnnouncementIcon level={level} className="shrink-0" />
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

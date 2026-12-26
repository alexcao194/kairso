"use client";

import { useEffect, useState } from "react";
import { useAuthMethods } from "@/lib/auth/methods";
import { disablePush, enablePush, pushPermission } from "@/lib/firebase/messaging";
import { useLocale, useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Alert, Badge } from "@/components/ui/feedback";
import { Switch } from "@/components/ui/form";

const PUSH_TOKEN_KEY = "kairso-push-token";

function usePush() {
  const { lang } = useLocale();
  const t = useT().settings;
  const toast = useToast();
  const [on, setOn] = useState(false);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    try {
      setOn(!!localStorage.getItem(PUSH_TOKEN_KEY) && typeof Notification !== "undefined" && Notification.permission === "granted");
    } catch {
      /* storage blocked */
    }
  }, []);
  const set = async (next: boolean) => {
    setBusy(true);
    try {
      if (!next) {
        await disablePush();
        setOn(false);
        toast.info(t.pushDisabled);
        return;
      }
      const result = await enablePush(lang);
      if (result === "enabled") {
        setOn(true);
        toast.success(t.pushEnabled);
      } else {
        toast.error(result === "blocked" ? t.pushBlocked : result === "no-vapid" ? t.pushNoVapid : t.pushUnsupported);
      }
    } catch (e) {
      toast.error(e);
    } finally {
      setBusy(false);
    }
  };
  return { on, busy, set };
}

/** How this browser notifies the signed-in person. */
export function NotificationSettings() {
  const t = useT();
  const push = usePush();
  const canPush = !!useAuthMethods().data?.firebase;
  // Read after mount: the server cannot know it. Read again once a switch attempt ends.
  const [blocked, setBlocked] = useState(false);
  useEffect(() => setBlocked(pushPermission() === "denied"), [push.busy]);
  return (
    <div>
      <div className="flex items-center gap-4 border-t border-line-row py-3.5">
        <div className="min-w-0 flex-1">
          <p className="text-[14px] font-medium text-ink">{t.ops.inApp}</p>
          <p className="text-[13px] text-ink-muted">{t.ops.inAppHint}</p>
        </div>
        <Badge tone="success">{t.ops.active}</Badge>
      </div>
      {canPush && (
        <div className="flex items-center gap-4 border-t border-line-row py-3.5">
          <div className="min-w-0 flex-1">
            <p className="text-[14px] font-medium text-ink">{t.profilePage.push}</p>
            <p className="text-[13px] text-ink-muted">{t.ops.pushInfo}</p>
          </div>
          <Switch label={t.profilePage.push} checked={push.on} disabled={push.busy || blocked} onChange={push.set} />
        </div>
      )}
      {canPush && blocked && <Alert tone="warning">{t.ops.reenable}</Alert>}
    </div>
  );
}

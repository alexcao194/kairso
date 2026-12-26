"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getAuthAccount, postAuthPasswordChange } from "@/lib/api/endpoints";
import { setTokens } from "@/lib/auth/tokenManager";
import { useToast } from "@/lib/toast/ToastProvider";
import { useT } from "@/lib/i18n";
import { Button } from "@/components/ui/Button";
import { Field, Input } from "@/components/ui/form";

const MIN = 8;

/** Change the Kairso password, or add one to an account that signs in with Google or Apple. */
export function PasswordSection() {
  const t = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [again, setAgain] = useState("");
  const [touched, setTouched] = useState(false);
  const account = useQuery({ queryKey: ["me", "auth-account"], queryFn: () => getAuthAccount() });

  const save = useMutation({
    mutationFn: () => postAuthPasswordChange({ currentPassword: current || undefined, newPassword: next }),
    onSuccess: (res) => {
      if (res.accessToken) setTokens(res.accessToken, res.refreshToken);
      qc.invalidateQueries({ queryKey: ["me", "auth-account"] });
      toast.success(t.password.saved);
      setOpen(false);
      setTouched(false);
      setCurrent("");
      setNext("");
      setAgain("");
    },
    onError: (e) => toast.error(e),
  });

  if (!account.data) return null;
  const has = account.data.hasPassword;
  const short = next.length < MIN;
  const differs = next !== again;

  return (
    <section className="flex flex-col gap-3 rounded-xl border border-line bg-surface px-5 py-4 shadow-sm">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h2 className="text-[14px] font-semibold text-ink">{t.password.title}</h2>
          <p className="text-[12px] text-ink-muted">{has ? t.password.has : t.password.none}</p>
        </div>
        {!open && <Button size="sm" onClick={() => setOpen(true)}>{has ? t.password.change : t.password.add}</Button>}
      </div>
      {open && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setTouched(true);
            if (!short && !differs) save.mutate();
          }}
          className="flex flex-col gap-3"
        >
          {has && (
            <Field label={t.password.current} required>
              {(p) => <Input {...p} type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />}
            </Field>
          )}
          <Field label={t.setPassword.newPassword} required hint={t.setPassword.rule} error={touched && short ? t.login.pwTooShort : null}>
            {(p) => <Input {...p} type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />}
          </Field>
          <Field label={t.login.confirmPassword} required error={touched && !short && differs ? t.login.pwMismatch : null}>
            {(p) => <Input {...p} type="password" autoComplete="new-password" value={again} onChange={(e) => setAgain(e.target.value)} />}
          </Field>
          <p className="text-[12px] text-ink-muted">{t.password.note}</p>
          <div className="flex justify-end gap-2">
            <Button size="sm" onClick={() => setOpen(false)}>{t.common.cancel}</Button>
            <Button size="sm" type="submit" variant="primary" loading={save.isPending} disabled={!next || !again || (has && !current)}>{t.password.submit}</Button>
          </div>
        </form>
      )}
    </section>
  );
}

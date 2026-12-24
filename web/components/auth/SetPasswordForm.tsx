"use client";

import { useState } from "react";
import { useT } from "@/lib/i18n";
import { formatAuthError, useAuth } from "@/lib/auth/AuthContext";
import { Button } from "@/components/ui/Button";
import { Field, Input } from "@/components/ui/form";

const MIN = 8;

/** Chooses a new password with a one-time token, then signs in. */
export function SetPasswordForm({ token, oldPassword, onDone, onCancel }: { token: string; oldPassword?: string; onDone: () => void; onCancel?: () => void }) {
  const t = useT();
  const { setPassword } = useAuth();
  const [pw, setPw] = useState("");
  const [again, setAgain] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (pw.length < MIN) return setError(t.login.pwTooShort);
    if (pw === oldPassword) return setError(t.setPassword.same);
    if (pw !== again) return setError(t.login.pwMismatch);
    setError(null);
    setBusy(true);
    try {
      await setPassword(token, pw);
      onDone();
    } catch (err) {
      setError(formatAuthError(err));
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <Field label={t.setPassword.newPassword} hint={t.setPassword.rule} required>
        {(p) => <Input {...p} type="password" autoComplete="new-password" autoFocus value={pw} onChange={(e) => setPw(e.target.value)} />}
      </Field>
      <Field label={t.login.confirmPassword} required>
        {(p) => <Input {...p} type="password" autoComplete="new-password" value={again} onChange={(e) => setAgain(e.target.value)} />}
      </Field>
      {error && <p role="alert" className="text-[12.5px] font-medium text-danger">{error}</p>}
      <Button type="submit" variant="primary" loading={busy} disabled={!pw || !again}>{t.setPassword.submit}</Button>
      {onCancel && <Button variant="ghost" disabled={busy} onClick={onCancel}>{t.forgot.back}</Button>}
    </form>
  );
}

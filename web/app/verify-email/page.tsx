"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { postAuthEmailVerify } from "@/lib/api/endpoints";
import { formatAuthError } from "@/lib/auth/AuthContext";
import { useT } from "@/lib/i18n";
import { useHashToken } from "@/lib/hooks/hashToken";
import { AuthCard } from "@/components/auth/AuthCard";

export default function VerifyEmailPage() {
  const t = useT();
  const token = useHashToken();
  const sent = useRef(false);
  const [state, setState] = useState<{ ok?: boolean; error?: string }>({});

  useEffect(() => {
    if (!token || sent.current) return;
    sent.current = true;
    postAuthEmailVerify({ token }).then(
      () => setState({ ok: true }),
      (err) => setState({ error: formatAuthError(err) }),
    );
  }, [token]);

  if (token === undefined) return null;
  const desc = state.ok ? t.verifyEmail.done : state.error ?? (token ? t.verifyEmail.working : t.setPassword.badLink);
  return (
    <AuthCard title={t.verifyEmail.title} desc={desc}>
      <Link href="/" className="text-[12.5px] font-medium text-accent-ink hover:underline">{t.verifyEmail.open}</Link>
    </AuthCard>
  );
}

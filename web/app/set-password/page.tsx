"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useT } from "@/lib/i18n";
import { useHashToken } from "@/lib/hooks/hashToken";
import { AuthCard } from "@/components/auth/AuthCard";
import { SetPasswordForm } from "@/components/auth/SetPasswordForm";

export default function SetPasswordPage() {
  const t = useT();
  const router = useRouter();
  const token = useHashToken();

  if (token === undefined) return null;
  if (!token) {
    return (
      <AuthCard title={t.setPassword.title} desc={t.setPassword.badLink}>
        <Link href="/forgot-password" className="text-[12.5px] font-medium text-accent-ink hover:underline">{t.setPassword.askAgain}</Link>
      </AuthCard>
    );
  }
  return (
    <AuthCard title={t.setPassword.title} desc={t.setPassword.linkDesc}>
      <SetPasswordForm token={token} onDone={() => router.replace("/")} />
    </AuthCard>
  );
}

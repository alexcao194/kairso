import type { ReactNode } from "react";

/** The centred card of the small sign-in pages (set password, confirm email). */
export function AuthCard({ title, desc, children }: { title: string; desc?: string; children?: ReactNode }) {
  return (
    <main className="flex min-h-screen w-full items-center justify-center p-6">
      <div className="flex w-full max-w-[420px] flex-col gap-5 rounded-xl border border-line bg-surface p-8 shadow-xl">
        <div>
          <h1 className="text-xl font-bold text-ink">{title}</h1>
          {desc && <p className="mt-1 text-[12.5px] leading-relaxed text-ink-muted">{desc}</p>}
        </div>
        {children}
      </div>
    </main>
  );
}

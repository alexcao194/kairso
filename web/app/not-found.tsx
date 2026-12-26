"use client";

import Link from "next/link";
import { tr } from "@/lib/i18n";
import { IconHome } from "@/components/icons";

export default function NotFound() {
  return (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-4 bg-canvas px-6 text-center">
      <span className="tabular-nums text-[14px] font-semibold tracking-wide text-ink-faint">{tr().errors.code404}</span>
      <h1 className="text-[22px] font-semibold text-ink">{tr().errors.notFoundTitle}</h1>
      <p className="max-w-[380px] text-[15px] text-ink-muted">
        {tr().errors.notFoundDesc}
      </p>
      <Link
        href="/"
        className="mt-2 inline-flex h-ctl items-center gap-2 rounded-md bg-accent px-4 text-[14px] font-medium text-accent-on hover:bg-accent-hover"
      >
        <IconHome size={15} /> {tr().errors.goHome}
      </Link>
    </div>
  );
}

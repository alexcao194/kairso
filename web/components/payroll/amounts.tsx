"use client";

import { useState } from "react";
import { formatMoney } from "@/lib/domain/money";
import { IconEye, IconEyeOff } from "@/components/icons";
import { IconButton } from "@/components/ui/Button";
import { useT } from "@/lib/i18n";

export const vnd = (n: number) => formatMoney(n, "VND", 0);

/** Stands in for an amount; the real figure is not in the page while hidden. */
export const HIDDEN = "••••••";

/** Pay amounts start hidden every time a screen opens; the choice is deliberately not remembered. */
export function useAmounts() {
  const [shown, setShown] = useState(false);
  return { shown, toggle: () => setShown((s) => !s), money: (n: number) => (shown ? vnd(n) : HIDDEN) };
}

export function AmountsToggle({ shown, onToggle }: { shown: boolean; onToggle: () => void }) {
  const t = useT().payroll;
  return (
    <IconButton size="sm" label={shown ? t.hideAmounts : t.showAmounts} onClick={onToggle}>
      {shown ? <IconEyeOff size={16} /> : <IconEye size={16} />}
    </IconButton>
  );
}

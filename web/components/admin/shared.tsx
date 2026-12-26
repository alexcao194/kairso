"use client";

import { useEffect, useState, type ReactNode } from "react";

export const Card = ({ title, action, children, className = "" }: { title?: string; action?: ReactNode; children: ReactNode; className?: string }) => (
  <section className={`py-2 ${className}`}>
    {(title || action) && (
      <div className="mb-3 flex items-center gap-2">
        {title && <h2 className="text-[15px] font-semibold text-ink">{title}</h2>}
        <span className="flex-1" />
        {action}
      </div>
    )}
    {children}
  </section>
);

export function Stat({ label, value, sub, tone }: { label: string; value: ReactNode; sub?: string; tone?: "danger" }) {
  return (
    <div className="py-2">
      <p className="text-[13px] font-medium text-ink-muted">{label}</p>
      <p className="mt-1 tabular-nums text-[24px] font-semibold leading-tight text-ink">{value}</p>
      {sub && <p className={`mt-0.5 text-[13px] ${tone === "danger" ? "text-danger" : "text-ink-faint"}`}>{sub}</p>}
    </div>
  );
}

/** Table shell shared by the admin lists: header row in h-thead, rows in h-row. */
export function Table({ head, children }: { head: ReactNode[]; children: ReactNode }) {
  return (
    <div className="overflow-x-auto bleed border-t border-line">
      <table className="w-full min-w-[760px] border-collapse text-[14px]">
        <thead>
          <tr className="h-thead border-b border-line bg-canvas text-left text-[12.5px] font-medium text-ink-muted">
            {head.map((h, i) => (
              <th key={i} scope="col" className="px-3 font-medium">{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}

export const Row = ({ children, muted }: { children: ReactNode; muted?: boolean }) => (
  <tr className={`h-row border-b border-line last:border-0 hover:bg-hover ${muted ? "text-ink-muted" : ""}`}>{children}</tr>
);

export const Td = ({ children, className = "" }: { children?: ReactNode; className?: string }) => (
  <td className={`px-3 py-1.5 align-middle ${className}`}>{children}</td>
);

/** Debounces a search box so typing doesn't fire a request per keystroke. */
export function useDebounced<T>(value: T, ms = 300): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => setV(value), ms);
    return () => clearTimeout(id);
  }, [value, ms]);
  return v;
}

export const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));

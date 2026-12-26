import type { TaskStatus } from "@/lib/api/schema";
import { STATUS_META } from "@/lib/domain/task";

/** How far a task has come, as a filling circle. Decorative: always beside the status name. */
export function StatusGlyph({ status, size = 16 }: { status: TaskStatus; size?: number }) {
  const c = (STATUS_META[status] ?? STATUS_META.backlog).dot;
  const mark = { fill: "none", stroke: "var(--surface)", strokeWidth: 1.8, strokeLinecap: "round", strokeLinejoin: "round" } as const;
  return (
    <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" className="shrink-0">
      {status === "done" || status === "canceled" ? (
        <>
          <circle cx={8} cy={8} r={7} fill={c} />
          <path d={status === "done" ? "M5 8.3l2.1 2.1L11 6.3" : "M5.8 5.8l4.4 4.4M10.2 5.8l-4.4 4.4"} {...mark} />
        </>
      ) : (
        <>
          <circle cx={8} cy={8} r={6.1} fill="none" stroke={c} strokeWidth={1.8} strokeDasharray={status === "backlog" ? "2.4 2.4" : undefined} />
          {status === "in_progress" && <path d="M8 4.6a3.4 3.4 0 0 1 0 6.8z" fill={c} />}
          {status === "review" && <path d="M8 4.6a3.4 3.4 0 1 1-3.4 3.4H8z" fill={c} />}
        </>
      )}
    </svg>
  );
}

export function StatusChip({ status, size = "md" }: { status: TaskStatus; size?: "sm" | "md" }) {
  const m = STATUS_META[status] ?? STATUS_META.backlog;
  return (
    <span className={`inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap font-semibold ${size === "sm" ? "text-[13px]" : "text-[13.5px]"}`} style={{ color: m.fg }}>
      <StatusGlyph status={status} size={size === "sm" ? 14 : 16} />
      {m.label}
    </span>
  );
}

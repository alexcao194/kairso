import { PRIORITY_META, priorityLevel } from "@/lib/domain/task";

/** Priority as four bars and its name; coloured by urgency. */
export function PriorityTag({ priority, showLabel = true }: { priority: number | null | undefined; showLabel?: boolean }) {
  const level = priorityLevel(priority);
  if (level === null) return <span className="text-[13px] text-ink-disabled">—</span>;
  const m = PRIORITY_META[level];
  return (
    <span className={`inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap text-[13px] ${level === 0 ? "font-semibold" : "font-medium"}`} style={{ color: m.color }} title={showLabel ? undefined : m.label}>
      <svg width={15} height={14} viewBox="0 0 15 14" aria-hidden="true" className="shrink-0">
        {[0, 1, 2, 3].map((i) => <rect key={i} x={i * 4} y={10 - i * 3} width={2.6} height={4 + i * 3} rx={1} fill="currentColor" opacity={i <= 3 - level ? 1 : 0.22} />)}
      </svg>
      {showLabel ? m.label : <span className="sr-only">{m.label}</span>}
    </span>
  );
}

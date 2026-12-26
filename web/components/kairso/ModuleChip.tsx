export function ModuleChip({ name }: { name?: string }) {
  if (!name) return <span className="text-[13px] text-ink-disabled">—</span>;
  return (
    <span className="block max-w-[160px] truncate text-[13px] text-ink-2">
      {name}
    </span>
  );
}

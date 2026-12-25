/** Russian plural form for n: 1 задача, 2 задачи, 5 задач (fractions take the "few" form). */
export function pl(n: number, one: string, few: string, many: string): string {
  if (!Number.isInteger(n)) return few;
  const d = Math.abs(n) % 10;
  const h = Math.abs(n) % 100;
  if (d === 1 && h !== 11) return one;
  return d >= 2 && d <= 4 && (h < 12 || h > 14) ? few : many;
}

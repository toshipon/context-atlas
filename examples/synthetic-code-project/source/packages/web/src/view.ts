import type { Item } from './types.ts';

export function render(items: readonly Item[]): string {
  return items.map((item) => `${item.sku}: ${String(item.quantity)}`).join('\n');
}

import { validateSku } from '@inventory/shared';
import { render } from './view.ts';
import { readFile } from 'node:fs/promises';

export async function main(file: string): Promise<string> {
  const skus = (await readFile(file, 'utf8')).split('\n');
  return render(skus.filter(validateSku).map((sku) => ({ sku, quantity: 0 })));
}

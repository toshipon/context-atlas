const SKU = /^[A-Z]{3}-\d{4}$/;

/** A SKU is three capital letters, a hyphen and four digits. */
export function validateSku(sku: string): boolean {
  return SKU.test(sku);
}

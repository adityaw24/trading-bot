// Indonesian number/date formatting (1.234.567,89).

export function fmt(v: number | null | undefined, decimals = 0): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return '-';
  return v.toLocaleString('id-ID', { minimumFractionDigits: decimals, maximumFractionDigits: decimals });
}

/** "BTC/USDT" -> { base: "BTC", quote: "USDT" } */
export function splitSymbol(symbol?: string): { base: string; quote: string } {
  const [base = '', quote = ''] = (symbol ?? '').split(/[/:]/);
  return { base, quote };
}

/** Amount in the quote currency: "Rp 500.000" or "30,00 USDT". */
export function fmtMoney(v: number | null | undefined, quote: string, decimals?: number): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return '-';
  const d = decimals ?? (quote === 'IDR' ? 0 : 2);
  const n = fmt(Math.abs(v), d);
  const sign = v < 0 ? '-' : '';
  if (quote === 'IDR') return `${sign}Rp ${n}`;
  return `${sign}${n}${quote ? ` ${quote}` : ''}`;
}

export function fmtMoneySigned(v: number, quote: string): string {
  if (!Number.isFinite(v)) return '-';
  return `${v > 0 ? '+' : ''}${fmtMoney(v, quote)}`;
}

export function fmtQty(v: number): string {
  return Number.isFinite(v) ? v.toLocaleString('id-ID', { maximumFractionDigits: 8 }) : '-';
}

export function fmtPct(v: number): string {
  if (!Number.isFinite(v)) return '-';
  return `${v >= 0 ? '+' : ''}${v.toLocaleString('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}%`;
}

export function fmtSigned(v: number, decimals = 0): string {
  if (!Number.isFinite(v)) return '-';
  return `${v >= 0 ? '+' : ''}${fmt(v, decimals)}`;
}

export function fmtTime(iso: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' });
}

export function fmtClock(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleTimeString('id-ID', { hour12: false });
}

export function pnlClass(v: number): string {
  if (!Number.isFinite(v) || v === 0) return '';
  return v > 0 ? 'pos' : 'neg';
}

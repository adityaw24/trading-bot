// Client for the Go API (/api/*). Same-origin in both the web server and the Wails desktop app.

export type Snapshot = {
  strategy: string;
  mode: string;
  symbol: string;
  price: number;
  priceDecimals: number;
  inPosition: boolean;
  pendingExit: boolean;
  qty: number;
  entryPrice: number;
  stop: number;
  target: number;
  highest: number;
  cash: number;
  equity: number;
  invested: number;
  positionValue: number;
  unrealizedPnl: number;
  unrealizedPct: number;
  lastBar: string;
  lastDca: string;
  updatedAt: string;
};

export type BotInfo = {
  name: string;
  running: boolean;
  stopping: boolean;
  mode: string;
  startedAt: string;
  lastError: string;
  snapshot: Snapshot | null;
};

export type Info = {
  allowLive: boolean;
  strategies: string[];
  symbol?: string;
  exchange?: string;
  timeframe?: string;
  configError?: string;
  portfolioSymbols?: string[];
};

export type LogLine = { id: number; time: string; msg: string };

export type Trade = {
  time: string;
  side: string; // "buy" | "sell"
  symbol: string;
  qty: number;
  price: number;
  reason: string;
  pnl: number | null;
};

export type ChartCandle = { time: number; open: number; high: number; low: number; close: number; ema: number };

export type ChartData = {
  symbol: string;
  timeframe: string;
  timeframeMs: number;
  priceDecimals: number;
  trendLen: number;
  candles: ChartCandle[];
};

export type BacktestTrade = {
  entryTime: number; // unix ms
  exitTime: number; // unix ms, 0 for DCA buys
  entry: number;
  exit: number;
  qty: number;
  pnl: number;
  ret: number; // fraction
  reason: string;
  div: number;
};

export type BacktestDividend = { time: number; perShare: number; shares: number; amount: number };

export type EquityPoint = { time: number; value: number };

/** All ratios are fractions (0.05 = +5%). */
export type BacktestSummary = {
  years: number;
  initial: number;
  final: number;
  return: number;
  cagr: number;
  maxDrawdown: number;
  buyHoldReturn: number;
  buyHoldCagr: number;
  buyHoldMaxDrawdown: number;
  exposure: number;
  trades: number;
  winRate: number;
  avgTrade: number;
  bestTrade: number;
  worstTrade: number;
  buys: number;
  avgPrice: number;
  worstPoint: number;
  lumpSumFinal: number;
  lumpSumReturn: number;
  dcaAmount: number;
  dcaEveryDays: number;
  trailAtr: number;
  breakoutLen: number;
  fee: number;
  feeSell: number;
  lot: number;
  firstAvailable: number;
  dividendMode: Dividends;
  divTax: number;
  divEvents: number;
  divPerShare: number;
  divReceived: number;
  divReceivedCount: number;
};

export type Market = 'crypto' | 'idx';
export type Dividends = 'none' | 'cash' | 'reinvest';

export type BacktestResult = {
  strategy: 'trend' | 'dca';
  market: Market;
  symbol: string;
  timeframe: string;
  timeframeMs: number;
  priceDecimals: number;
  trendLen: number;
  start: number;
  end: number;
  candles: ChartCandle[];
  trades: BacktestTrade[];
  equity: EquityPoint[];
  benchmark: EquityPoint[];
  dividends: BacktestDividend[];
  summary: BacktestSummary;
};

export type BacktestParams = {
  strategy: 'trend' | 'dca';
  start: string; // YYYY-MM-DD
  end: string;
  cash?: number;
  dcaAmount?: number;
  dcaEvery?: number;
  market?: Market;
  symbol?: string;
  dividends?: Dividends;
  divTax?: number;
};

export type PortfolioStrategy = 'bh' | 'trend' | 'dca';

export type PortfolioStock = {
  symbol: string;
  return: number;
  buyHold: number;
  maxDrawdown: number;
  trades: number;
  exposure: number;
  dividends: number;
  divReceived: number;
  divEvents: number;
  invested: number;
  value: number;
  priceGain: number;
  shares: number;
  first: number;
  last: number;
};

export type PortfolioSummary = {
  years: number;
  initial: number;
  final: number;
  return: number;
  cagr: number;
  maxDrawdown: number;
  buyHoldFinal: number;
  buyHoldReturn: number;
  buyHoldCagr: number;
  buyHoldMaxDrawdown: number;
  ihsgReturn: number | null;
  beat: number;
  buys: number;
  dcaAmount: number;
  dcaEveryDays: number;
  worstPoint: number;
  lumpSumFinal: number;
  lumpSumReturn: number;
  divTotal: number;
  feeBuy: number;
  feeSell: number;
  lot: number;
};

export type PortfolioResult = {
  strategy: PortfolioStrategy;
  dividends: Dividends;
  divTax: number;
  trendLen: number;
  start: number;
  end: number;
  stocks: PortfolioStock[];
  skipped: string[];
  equity: EquityPoint[];
  benchmark: EquityPoint[];
  summary: PortfolioSummary;
};

export type PortfolioParams = {
  strategy: PortfolioStrategy;
  symbols: string[];
  start: string;
  end: string;
  cash?: number;
  dcaAmount?: number;
  dcaEvery?: number;
  dividends: Dividends;
  divTax: number;
};

export type ForecastBand = { time: number; p10: number; p25: number; p50: number; p75: number; p90: number };

export type ForecastHorizon = {
  days: number;
  p10: number;
  p25: number;
  p50: number;
  p75: number;
  p90: number;
  down10: number;
  down20: number;
  up10: number;
  up20: number;
};

export type ForecastResult = {
  market: Market;
  symbol: string;
  priceDecimals: number;
  trendLen: number;
  last: number;
  price: number;
  vol: number;
  volAvg: number;
  volPercentile: number;
  periodsPerYear: number;
  firstAvailable: number;
  samples: number;
  candles: ChartCandle[];
  volHistory: EquityPoint[];
  bands: ForecastBand[];
  horizons: ForecastHorizon[];
  coverageDays: number;
  coverageN: number;
  coverage80: number;
  coverage50: number;
};

export type ForecastParams = { market: Market; symbol?: string; horizons?: number[]; history?: number };

export type ManualTrade = {
  time: string;
  side: 'buy' | 'sell';
  qty: number;
  price: number;
  fee: number;
  total: number; // buy: spent incl. fee; sell: received after fee
  pnl: number | null;
};

/** Simulated manual account (virtual money, never sends real orders). Ratios are fractions. */
export type ManualSnapshot = {
  symbol: string;
  initial: number;
  cash: number;
  qty: number;
  avgCost: number;
  realized: number;
  trades: ManualTrade[];
  price: number;
  bid: number;
  ask: number;
  priceError?: string;
  value: number;
  equity: number;
  unrealized: number;
  unrealizedPct: number;
  return: number;
  fee: number;
  minOrderCost: number;
  priceDecimals: number;
  amountDecimals: number;
};

export type SettingField = {
  key: string;
  label: string;
  type: 'text' | 'number' | 'select' | 'secret';
  options?: string[];
  default: string;
  help?: string;
  unit?: string; // "quote" = amount in the pair's quote currency
  value: string;
  isSet: boolean;
};

export type SettingGroup = { name: string; fields: SettingField[] };

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

const TOKEN_KEY = 'tradingbot_token';

/** Reads `#token=...` from the URL (printed by the server), stores it, and removes it from the address bar. */
export function initToken(): void {
  if (typeof window === 'undefined') return;
  const m = window.location.hash.match(/token=([A-Za-z0-9]+)/);
  if (m) {
    localStorage.setItem(TOKEN_KEY, m[1]);
    history.replaceState(null, '', window.location.pathname + window.location.search);
  }
}

export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token.trim());
}

async function req<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  const token = typeof window !== 'undefined' ? localStorage.getItem(TOKEN_KEY) : null;
  if (token) headers['Authorization'] = `Bearer ${token}`;
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    cache: 'no-store',
  });
  const data = (await res.json().catch(() => ({}))) as { error?: string };
  if (!res.ok) throw new ApiError(res.status, data.error ?? `${res.status} ${res.statusText}`);
  return data as T;
}

export const api = {
  info: () => req<Info>('GET', '/api/info'),
  bots: () => req<{ bots: BotInfo[] }>('GET', '/api/bots'),
  start: (name: string, mode: 'paper' | 'live', confirm = '') =>
    req<{ ok: boolean }>('POST', `/api/bots/${name}/start`, { mode, confirm }),
  stop: (name: string) => req<{ ok: boolean }>('POST', `/api/bots/${name}/stop`, {}),
  logs: (name: string, after: number) => req<{ lines: LogLine[] }>('GET', `/api/bots/${name}/logs?after=${after}`),
  trades: (strategy: string, mode: string) =>
    req<{ trades: Trade[] }>('GET', `/api/trades?strategy=${strategy}&mode=${mode}`),
  chart: (limit = 365) => req<ChartData>('GET', `/api/chart?limit=${limit}`),
  backtest: (p: BacktestParams) => {
    const q = new URLSearchParams({ strategy: p.strategy, start: p.start, end: p.end });
    if (p.cash) q.set('cash', String(p.cash));
    if (p.dcaAmount) q.set('dcaAmount', String(p.dcaAmount));
    if (p.dcaEvery) q.set('dcaEvery', String(p.dcaEvery));
    if (p.market) q.set('market', p.market);
    if (p.symbol) q.set('symbol', p.symbol);
    if (p.dividends) q.set('dividends', p.dividends);
    if (p.divTax !== undefined) q.set('divTax', String(p.divTax));
    return req<BacktestResult>('GET', `/api/backtest?${q}`);
  },
  portfolio: (p: PortfolioParams) => {
    const q = new URLSearchParams({
      strategy: p.strategy,
      symbols: p.symbols.join(','),
      start: p.start,
      end: p.end,
      dividends: p.dividends,
      divTax: String(p.divTax),
    });
    if (p.cash) q.set('cash', String(p.cash));
    if (p.dcaAmount) q.set('dcaAmount', String(p.dcaAmount));
    if (p.dcaEvery) q.set('dcaEvery', String(p.dcaEvery));
    return req<PortfolioResult>('GET', `/api/portfolio?${q}`);
  },
  forecast: (p: ForecastParams) => {
    const q = new URLSearchParams({ market: p.market });
    if (p.symbol) q.set('symbol', p.symbol);
    if (p.horizons?.length) q.set('horizons', p.horizons.join(','));
    if (p.history) q.set('history', String(p.history));
    return req<ForecastResult>('GET', `/api/forecast?${q}`);
  },
  manual: () => req<ManualSnapshot>('GET', '/api/manual'),
  manualBuy: (amount: number) => req<ManualSnapshot>('POST', '/api/manual/buy', { amount }),
  manualSell: (qty: number) => req<ManualSnapshot>('POST', '/api/manual/sell', { qty }),
  manualReset: (cash: number) => req<ManualSnapshot>('POST', '/api/manual/reset', { cash }),
  settings: () => req<{ groups: SettingGroup[] }>('GET', '/api/settings'),
  saveSettings: (values: Record<string, string>) =>
    req<{ ok: boolean; restarted: string[] }>('PUT', '/api/settings', { values }),
};

export function errMsg(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

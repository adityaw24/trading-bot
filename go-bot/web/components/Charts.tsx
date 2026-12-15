'use client';

// Uses lightweight-charts (browser only). Import via next/dynamic with ssr: false.
import { useEffect, useRef, useState } from 'react';
import {
  ColorType,
  CrosshairMode,
  LineStyle,
  createChart,
  type DeepPartial,
  type ChartOptions,
  type IChartApi,
  type ISeriesApi,
  type SeriesMarker,
  type Time,
  type UTCTimestamp,
} from 'lightweight-charts';
import type { ChartCandle, ForecastBand } from '@/lib/api';
import { fmt } from '@/lib/format';

export type Marker = { time: number; side: 'buy' | 'sell'; text: string }; // time: unix seconds

const PRICE_HEIGHT = 460;
const PNL_HEIGHT = 220;
const VOL_HEIGHT = 200;

// Theme colours come from the CSS variables in globals.css, so charts follow dark/light mode.
function palette() {
  const css = getComputedStyle(document.documentElement);
  const v = (name: string, fallback: string) => css.getPropertyValue(name).trim() || fallback;
  return {
    text: v('--muted', '#8a96b3'),
    grid: v('--panel-2', '#1a2236'),
    border: v('--border', '#26304a'),
    pos: v('--pos', '#10b981'),
    neg: v('--neg', '#f43f5e'),
    warn: v('--warn', '#f59e0b'),
    accent: v('--accent', '#7c5cff'),
  };
}

function withAlpha(hex: string, alpha: string): string {
  return /^#[0-9a-f]{6}$/i.test(hex) ? `${hex}${alpha}` : hex;
}

// Bumps whenever <html data-theme> changes, so charts are rebuilt with the new colours.
function useThemeVersion(): number {
  const [version, setVersion] = useState(0);
  useEffect(() => {
    const mo = new MutationObserver(() => setVersion((n) => n + 1));
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => mo.disconnect();
  }, []);
  return version;
}

const baseOptions = (width: number, height: number, decimals: number): DeepPartial<ChartOptions> => {
  const p = palette();
  return {
    width,
    height,
    layout: {
      background: { type: ColorType.Solid, color: 'transparent' },
      textColor: p.text,
      fontFamily: '-apple-system, BlinkMacSystemFont, Segoe UI, Inter, Roboto, sans-serif',
    },
    grid: { vertLines: { color: p.grid }, horzLines: { color: p.grid } },
    crosshair: {
      mode: CrosshairMode.Normal,
      vertLine: { color: p.accent, labelBackgroundColor: p.accent },
      horzLine: { color: p.accent, labelBackgroundColor: p.accent },
    },
    rightPriceScale: { borderColor: p.border },
    timeScale: { borderColor: p.border },
    localization: { priceFormatter: (x: number) => fmt(x, decimals), locale: 'id-ID' },
  };
};

export function PriceChart({
  candles,
  markers,
  stop,
  decimals,
  emaLabel,
}: {
  candles: ChartCandle[];
  markers: Marker[];
  stop?: number;
  decimals: number;
  emaLabel: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const theme = useThemeVersion();

  useEffect(() => {
    const el = ref.current;
    if (!el || candles.length === 0) return;
    const p = palette();
    const chart = createChart(el, baseOptions(el.clientWidth, PRICE_HEIGHT, decimals));

    const price = chart.addCandlestickSeries({
      upColor: p.pos,
      downColor: p.neg,
      borderVisible: false,
      wickUpColor: p.pos,
      wickDownColor: p.neg,
    });
    price.setData(
      candles.map((c) => ({ time: (c.time / 1000) as UTCTimestamp, open: c.open, high: c.high, low: c.low, close: c.close })),
    );

    const ema = chart.addLineSeries({ color: p.warn, lineWidth: 2, priceLineVisible: false, lastValueVisible: false, title: emaLabel });
    ema.setData(candles.map((c) => ({ time: (c.time / 1000) as UTCTimestamp, value: c.ema })));

    price.setMarkers(
      [...markers]
        .sort((a, b) => a.time - b.time)
        .map(
          (m): SeriesMarker<Time> => ({
            time: m.time as UTCTimestamp,
            position: m.side === 'buy' ? 'belowBar' : 'aboveBar',
            color: m.side === 'buy' ? p.pos : p.neg,
            shape: m.side === 'buy' ? 'arrowUp' : 'arrowDown',
            text: m.text,
          }),
        ),
    );

    if (stop && stop > 0) {
      price.createPriceLine({
        price: stop,
        color: p.neg,
        lineWidth: 1,
        lineStyle: LineStyle.Dashed,
        axisLabelVisible: true,
        title: 'stop',
      });
    }

    chart.timeScale().fitContent();
    const ro = new ResizeObserver(() => chart.applyOptions({ width: el.clientWidth }));
    ro.observe(el);
    return () => {
      ro.disconnect();
      chart.remove();
    };
  }, [candles, markers, stop, decimals, emaLabel, theme]);

  return <div ref={ref} className="w-full" style={{ height: PRICE_HEIGHT }} />;
}

type ReplaySeries = {
  chart: IChartApi;
  price: ISeriesApi<'Candlestick'>;
  ema: ISeriesApi<'Line'>;
  eq: ISeriesApi<'Area'>;
  last: number;
};

export function ReplayChart({
  candles,
  markers,
  equity,
  index,
  decimals,
  emaLabel,
}: {
  candles: ChartCandle[];
  markers: Marker[];
  equity: { time: number; value: number }[];
  index: number;
  decimals: number;
  emaLabel: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const st = useRef<ReplaySeries | null>(null);
  const theme = useThemeVersion();
  const indexRef = useRef(index);
  indexRef.current = index;

  const toBar = (c: ChartCandle) => ({
    time: (c.time / 1000) as UTCTimestamp,
    open: c.open,
    high: c.high,
    low: c.low,
    close: c.close,
  });
  const eqByTime = new Map(equity.map((p) => [p.time, p.value]));

  const draw = (want: number) => {
    const s = st.current;
    if (!s || candles.length === 0) return;
    const i = Math.max(0, Math.min(want, candles.length - 1));
    if (s.last >= 0 && i > s.last && i - s.last <= 60) {
      for (let k = s.last + 1; k <= i; k++) {
        const c = candles[k];
        s.price.update(toBar(c));
        s.ema.update({ time: (c.time / 1000) as UTCTimestamp, value: c.ema });
        const v = eqByTime.get(c.time);
        if (v !== undefined) s.eq.update({ time: (c.time / 1000) as UTCTimestamp, value: v });
      }
    } else if (i !== s.last) {
      const shown = candles.slice(0, i + 1);
      s.price.setData(shown.map(toBar));
      s.ema.setData(shown.map((c) => ({ time: (c.time / 1000) as UTCTimestamp, value: c.ema })));
      s.eq.setData(
        equity
          .filter((p) => p.time <= candles[i].time)
          .map((p) => ({ time: (p.time / 1000) as UTCTimestamp, value: p.value })),
      );
      s.chart.timeScale().setVisibleLogicalRange({ from: Math.max(-5, i - 150), to: i + 8 });
    }
    s.last = i;

    const p = palette();
    const now = candles[i].time / 1000;
    s.price.setMarkers(
      markers
        .filter((m) => m.time <= now)
        .sort((a, b) => a.time - b.time)
        .map(
          (m): SeriesMarker<Time> => ({
            time: m.time as UTCTimestamp,
            position: m.side === 'buy' ? 'belowBar' : 'aboveBar',
            color: m.side === 'buy' ? p.pos : p.neg,
            shape: m.side === 'buy' ? 'arrowUp' : 'arrowDown',
            text: m.text,
          }),
        ),
    );
  };

  useEffect(() => {
    const el = ref.current;
    if (!el || candles.length === 0) return;
    const p = palette();
    const chart = createChart(el, {
      ...baseOptions(el.clientWidth, PRICE_HEIGHT, decimals),
      leftPriceScale: { visible: true, borderColor: p.border },
    });
    const eq = chart.addAreaSeries({
      priceScaleId: 'left',
      lineColor: p.accent,
      topColor: withAlpha(p.accent, '40'),
      bottomColor: withAlpha(p.accent, '00'),
      lineWidth: 2,
      priceLineVisible: false,
      title: 'nilai strategi',
    });
    const price = chart.addCandlestickSeries({
      upColor: p.pos,
      downColor: p.neg,
      borderVisible: false,
      wickUpColor: p.pos,
      wickDownColor: p.neg,
    });
    const ema = chart.addLineSeries({ color: p.warn, lineWidth: 2, priceLineVisible: false, lastValueVisible: false, title: emaLabel });
    st.current = { chart, price, ema, eq, last: -1 };
    draw(indexRef.current);

    const ro = new ResizeObserver(() => chart.applyOptions({ width: el.clientWidth }));
    ro.observe(el);
    return () => {
      ro.disconnect();
      st.current = null;
      chart.remove();
    };
  }, [candles, equity, decimals, emaLabel, theme]);

  useEffect(() => {
    draw(index);
  }, [index, markers]);

  return <div ref={ref} className="w-full" style={{ height: PRICE_HEIGHT }} />;
}

export function PnlChart({ points }: { points: { time: number; value: number }[] }) {
  const ref = useRef<HTMLDivElement>(null);
  const theme = useThemeVersion();

  useEffect(() => {
    const el = ref.current;
    if (!el || points.length === 0) return;
    const p = palette();
    const chart = createChart(el, baseOptions(el.clientWidth, PNL_HEIGHT, 0));
    const last = points[points.length - 1].value;
    const color = last >= 0 ? p.pos : p.neg;
    const series = chart.addAreaSeries({
      lineColor: color,
      topColor: withAlpha(color, '55'),
      bottomColor: withAlpha(color, '00'),
      lineWidth: 2,
    });
    series.setData(points.map((x) => ({ time: x.time as UTCTimestamp, value: x.value })));
    chart.timeScale().fitContent();
    const ro = new ResizeObserver(() => chart.applyOptions({ width: el.clientWidth }));
    ro.observe(el);
    return () => {
      ro.disconnect();
      chart.remove();
    };
  }, [points, theme]);

  return <div ref={ref} className="mt-4 w-full" style={{ height: PNL_HEIGHT }} />;
}

export function FanChart({
  candles,
  bands,
  decimals,
  emaLabel,
}: {
  candles: ChartCandle[];
  bands: ForecastBand[];
  decimals: number;
  emaLabel: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const theme = useThemeVersion();

  useEffect(() => {
    const el = ref.current;
    if (!el || candles.length === 0) return;
    const p = palette();
    const chart = createChart(el, baseOptions(el.clientWidth, PRICE_HEIGHT, decimals));
    const ts = (ms: number) => (ms / 1000) as UTCTimestamp;

    const price = chart.addCandlestickSeries({
      upColor: p.pos,
      downColor: p.neg,
      borderVisible: false,
      wickUpColor: p.pos,
      wickDownColor: p.neg,
    });
    price.setData(candles.map((c) => ({ time: ts(c.time), open: c.open, high: c.high, low: c.low, close: c.close })));

    const ema = chart.addLineSeries({ color: p.warn, lineWidth: 2, priceLineVisible: false, lastValueVisible: false, title: emaLabel });
    ema.setData(candles.map((c) => ({ time: ts(c.time), value: c.ema })));

    const line = (key: 'p10' | 'p25' | 'p50' | 'p75' | 'p90', color: string, style: LineStyle, width: 1 | 2, title: string) => {
      const s = chart.addLineSeries({
        color,
        lineWidth: width,
        lineStyle: style,
        priceLineVisible: false,
        lastValueVisible: true,
        crosshairMarkerVisible: false,
        title,
      });
      s.setData(bands.map((b) => ({ time: ts(b.time), value: b[key] })));
    };
    line('p90', withAlpha(p.accent, 'aa'), LineStyle.Dashed, 1, 'p90');
    line('p75', p.accent, LineStyle.Solid, 2, 'p75');
    line('p50', p.text, LineStyle.Dotted, 1, 'p50');
    line('p25', p.accent, LineStyle.Solid, 2, 'p25');
    line('p10', withAlpha(p.accent, 'aa'), LineStyle.Dashed, 1, 'p10');

    chart.timeScale().fitContent();
    const ro = new ResizeObserver(() => chart.applyOptions({ width: el.clientWidth }));
    ro.observe(el);
    return () => {
      ro.disconnect();
      chart.remove();
    };
  }, [candles, bands, decimals, emaLabel, theme]);

  return <div ref={ref} className="w-full" style={{ height: PRICE_HEIGHT }} />;
}

export function VolChart({ points, avg }: { points: { time: number; value: number }[]; avg: number }) {
  const ref = useRef<HTMLDivElement>(null);
  const theme = useThemeVersion();

  useEffect(() => {
    const el = ref.current;
    if (!el || points.length === 0) return;
    const p = palette();
    const chart = createChart(el, {
      ...baseOptions(el.clientWidth, VOL_HEIGHT, 0),
      localization: { priceFormatter: (x: number) => `${fmt(x * 100, 0)}%`, locale: 'id-ID' },
    });
    const series = chart.addAreaSeries({
      lineColor: p.accent,
      topColor: withAlpha(p.accent, '55'),
      bottomColor: withAlpha(p.accent, '00'),
      lineWidth: 2,
      priceLineVisible: false,
    });
    series.setData(points.map((x) => ({ time: (x.time / 1000) as UTCTimestamp, value: x.value })));
    series.createPriceLine({
      price: avg,
      color: p.warn,
      lineWidth: 1,
      lineStyle: LineStyle.Dashed,
      axisLabelVisible: true,
      title: 'rata-rata',
    });
    chart.timeScale().fitContent();
    const ro = new ResizeObserver(() => chart.applyOptions({ width: el.clientWidth }));
    ro.observe(el);
    return () => {
      ro.disconnect();
      chart.remove();
    };
  }, [points, avg, theme]);

  return <div ref={ref} className="mt-4 w-full" style={{ height: VOL_HEIGHT }} />;
}

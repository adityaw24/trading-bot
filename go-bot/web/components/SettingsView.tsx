'use client';

import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { api, errMsg, type SettingField, type SettingGroup } from '@/lib/api';
import { fmtMoney } from '@/lib/format';

const CARD = 'scroll-mt-24 rounded-2xl border border-line bg-panel/85 p-6 shadow-[var(--shadow)] backdrop-blur';
const INPUT =
  'w-full min-w-0 rounded-xl border border-line bg-panel-2 px-3 py-2.5 text-sm text-fg outline-none transition placeholder:text-muted/70 focus:border-accent focus:ring-2 focus:ring-accent/30';

// Icon (SVG path) and colour per settings group; unknown groups fall back to a gear.
const GROUP_STYLE: { match: string; path: string; grad: string; desc: string }[] = [
  {
    match: 'Pasar',
    path: 'M3 17l6-6 4 4 8-8M14 7h7v7',
    grad: 'from-accent to-[#ec4899]',
    desc: 'Exchange, koin, currency, dan timeframe candle.',
  },
  {
    match: 'Ukuran',
    path: 'M12 1v22M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6',
    grad: 'from-pos to-accent-2',
    desc: 'Nominal per trade, saldo paper, fee, dan pembulatan.',
  },
  {
    match: 'trend',
    path: 'M22 12h-4l-3 9L9 3l-3 9H2',
    grad: 'from-accent to-accent-2',
    desc: 'Parameter strategi trend. Jangan diubah tanpa backtest ulang.',
  },
  {
    match: 'DCA',
    path: 'M12 2 2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5',
    grad: 'from-accent-2 to-[#3b82f6]',
    desc: 'Beli rutin nominal tetap.',
  },
  {
    match: 'API',
    path: 'M21 2l-2 2m-7.6 7.6a5.5 5.5 0 1 1-7.8 7.8 5.5 5.5 0 0 1 7.8-7.8zm0 0L15.5 7.5m0 0 3 3L22 7l-3-3m-3.5 3.5L19 4',
    grad: 'from-warn to-[#f97316]',
    desc: 'Hanya dipakai mode live. Secret tidak pernah dikirim balik ke browser.',
  },
  {
    match: 'Telegram',
    path: 'M22 2 11 13M22 2l-7 20-4-9-9-4 20-7z',
    grad: 'from-[#3b82f6] to-accent-2',
    desc: 'Notifikasi beli, jual, dan error ke HP (opsional).',
  },
];
const FALLBACK = {
  path: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z',
  grad: 'from-accent to-accent-2',
  desc: '',
};
const styleFor = (name: string) => GROUP_STYLE.find((s) => name.includes(s.match)) ?? FALLBACK;
const slug = (name: string) => `set-${name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`;

export default function SettingsView() {
  const [groups, setGroups] = useState<SettingGroup[]>([]);
  const [values, setValues] = useState<Record<string, string>>({});
  const [initial, setInitial] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    try {
      const { groups } = await api.settings();
      const v: Record<string, string> = {};
      for (const g of groups) for (const f of g.fields) v[f.key] = f.type === 'secret' ? '' : f.value;
      setGroups(groups);
      setValues(v);
      setInitial(v);
    } catch (e) {
      setMsg({ ok: false, text: errMsg(e) });
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setMsg(null);
    try {
      const r = await api.saveSettings(values);
      setMsg({
        ok: true,
        text: r.restarted.length
          ? `Tersimpan dan diterapkan. Bot ${r.restarted.join(' & ')} di-restart dengan pengaturan baru.`
          : 'Tersimpan. Langsung dipakai saat bot di-start.',
      });
      await load();
    } catch (err) {
      setMsg({ ok: false, text: errMsg(err) });
    } finally {
      setSaving(false);
    }
  };

  const change = (key: string, v: string) =>
    setValues((prev) => {
      const next = { ...prev, [key]: v };
      // IDR prices have no decimals, USDT prices have 2.
      if (key === 'CURRENCY') next.PRICE_DECIMALS = v === 'IDR' ? '0' : '2';
      return next;
    });

  const currency = values.CURRENCY ?? '';
  const changed = Object.keys(values).filter((k) => values[k] !== (initial[k] ?? '')).length;

  return (
    <form onSubmit={save} className="flex flex-col gap-6">
      <div>
        <h1 className="m-0 text-2xl font-bold text-fg">Pengaturan</h1>
        <p className="m-0 mt-1 text-sm text-muted">
          Disimpan ke file <code className="rounded bg-panel-2 px-1.5 py-0.5 font-mono text-xs">.env</code>. Bot yang
          sedang jalan langsung di-restart dengan nilai baru.
        </p>
      </div>

      <div className="grid gap-6 lg:grid-cols-[220px_1fr]">
        <aside className="hidden lg:block">
          <nav className="sticky top-24 flex flex-col gap-1 rounded-2xl border border-line bg-panel/85 p-2 shadow-[var(--shadow)] backdrop-blur">
            {groups.map((g) => {
              const st = styleFor(g.name);
              return (
                <button
                  key={g.name}
                  type="button"
                  onClick={() => document.getElementById(slug(g.name))?.scrollIntoView({ behavior: 'smooth' })}
                  className="flex cursor-pointer items-center gap-2.5 rounded-xl px-3 py-2 text-left text-sm font-medium text-muted transition hover:bg-panel-2 hover:text-fg"
                >
                  <span className={`flex size-7 shrink-0 items-center justify-center rounded-lg bg-gradient-to-br text-white ${st.grad}`}>
                    <Icon path={st.path} className="size-3.5" />
                  </span>
                  {g.name}
                </button>
              );
            })}
          </nav>
        </aside>

        <div className="flex min-w-0 flex-col gap-6">
          {groups.length === 0 && !msg && (
            <div className="h-48 animate-pulse rounded-2xl border border-line bg-panel/60" />
          )}
          {groups.map((g) => {
            const st = styleFor(g.name);
            return (
              <section key={g.name} id={slug(g.name)} className={CARD}>
                <header className="mb-5 flex items-center gap-3">
                  <span
                    className={`flex size-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br text-white shadow-md ${st.grad}`}
                  >
                    <Icon path={st.path} className="size-5" />
                  </span>
                  <div>
                    <h2 className="m-0 text-lg font-semibold text-fg">{g.name}</h2>
                    {st.desc && <p className="m-0 text-xs text-muted">{st.desc}</p>}
                  </div>
                </header>

                {g.name.includes('API') && (
                  <div className="mb-5 flex gap-3 rounded-xl border border-warn/40 bg-warn/10 px-4 py-3 text-sm text-fg">
                    <Icon path="M12 9v4m0 4h.01M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" className="mt-0.5 size-5 shrink-0 text-warn" />
                    <span>
                      Buat API key dengan izin <b>trade saja</b>. <b>Jangan aktifkan withdraw</b>, dan isi IP whitelist
                      di exchange. Kalau key bocor, dana tidak bisa ditarik.
                    </span>
                  </div>
                )}

                <div className="grid gap-x-5 gap-y-5 sm:grid-cols-2 2xl:grid-cols-3">
                  {g.fields.map((f) => (
                    <Field
                      key={f.key}
                      f={f}
                      value={values[f.key] ?? ''}
                      dirty={(values[f.key] ?? '') !== (initial[f.key] ?? '')}
                      unit={f.unit === 'quote' ? currency : undefined}
                      onChange={(v) => change(f.key, v)}
                    />
                  ))}
                </div>
              </section>
            );
          })}
        </div>
      </div>

      <div className="sticky bottom-4 z-10 flex flex-wrap items-center justify-end gap-3 rounded-2xl border border-line bg-panel/90 px-5 py-3 shadow-[var(--shadow)] backdrop-blur-xl">
        {msg ? (
          <span
            className={`mr-auto rounded-lg px-3 py-1.5 text-sm ${msg.ok ? 'bg-pos/10 text-pos' : 'bg-neg/10 text-neg'}`}
          >
            {msg.text}
          </span>
        ) : (
          <span className="mr-auto text-sm text-muted">
            {changed > 0 ? (
              <span className="inline-flex items-center gap-2 text-warn">
                <span className="size-2 rounded-full bg-warn" />
                {changed} perubahan belum disimpan
              </span>
            ) : (
              'Tidak ada perubahan.'
            )}
          </span>
        )}
        {changed > 0 && (
          <button
            type="button"
            onClick={() => {
              setValues(initial);
              setMsg(null);
            }}
            className="cursor-pointer rounded-xl border border-line bg-panel-2 px-4 py-2.5 text-sm font-medium text-fg transition hover:border-accent hover:text-accent"
          >
            Batalkan
          </button>
        )}
        <button
          type="submit"
          disabled={saving || groups.length === 0}
          className="cursor-pointer rounded-xl bg-gradient-to-r from-accent to-accent-2 px-7 py-2.5 text-sm font-semibold text-white shadow-lg shadow-accent/30 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-50"
        >
          {saving ? 'Menyimpan…' : 'Simpan'}
        </button>
      </div>
    </form>
  );
}

function Icon({ path, className }: { path: string; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d={path} />
    </svg>
  );
}

function Field({
  f,
  value,
  dirty,
  unit,
  onChange,
}: {
  f: SettingField;
  value: string;
  dirty: boolean;
  unit?: string;
  onChange: (v: string) => void;
}) {
  const ring = dirty ? ' border-warn/60' : '';
  let input: ReactNode;
  if (f.type === 'select') {
    input = (
      <select value={value} onChange={(e) => onChange(e.target.value)} className={`${INPUT} cursor-pointer${ring}`}>
        {(f.options ?? []).map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
    );
  } else if (f.type === 'secret') {
    input = (
      <input
        type="password"
        autoComplete="off"
        value={value}
        placeholder={f.isSet ? '•••••••• tersimpan — isi hanya untuk mengganti' : 'Belum diisi'}
        onChange={(e) => onChange(e.target.value)}
        className={`${INPUT}${ring}`}
      />
    );
  } else {
    input = (
      <input
        type="text"
        inputMode={f.type === 'number' ? 'decimal' : undefined}
        value={value}
        placeholder={f.default}
        onChange={(e) => onChange(e.target.value)}
        className={`${INPUT}${unit ? ' rounded-r-none' : ''}${ring}`}
      />
    );
  }
  const n = Number(value);
  return (
    <label className="flex min-w-0 flex-col gap-1.5">
      <span className="flex flex-wrap items-center gap-2 text-sm font-medium text-fg">
        {f.label}
        <code className="rounded bg-panel-2 px-1.5 py-0.5 font-mono text-[10px] font-normal text-muted">{f.key}</code>
        {f.type === 'secret' && (
          <span
            className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
              f.isSet ? 'bg-pos/15 text-pos' : 'bg-panel-2 text-muted'
            }`}
          >
            {f.isSet ? 'tersimpan' : 'kosong'}
          </span>
        )}
      </span>
      {unit ? (
        <div className="flex">
          {input}
          <span className="flex min-w-16 items-center justify-center rounded-r-xl border border-l-0 border-line bg-accent/10 px-3 text-xs font-bold text-accent">
            {unit}
          </span>
        </div>
      ) : (
        input
      )}
      {unit && value !== '' && Number.isFinite(n) && (
        <small className="text-xs font-medium text-accent-2">= {fmtMoney(n, unit)}</small>
      )}
      {f.help && <small className="text-xs text-muted">{f.help}</small>}
    </label>
  );
}

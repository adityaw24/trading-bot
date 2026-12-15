'use client';

import { useEffect, useRef, useState } from 'react';
import { api, type LogLine } from '@/lib/api';
import { fmtClock } from '@/lib/format';

const MAX_LINES = 500;

export default function LogView({ name }: { name: string }) {
  const [lines, setLines] = useState<LogLine[]>([]);
  const lastId = useRef(0);
  const box = useRef<HTMLDivElement>(null);
  const stick = useRef(true); // auto-scroll only when already at the bottom

  useEffect(() => {
    setLines([]);
    lastId.current = 0;
    let alive = true;
    const poll = async () => {
      try {
        const { lines: fresh } = await api.logs(name, lastId.current);
        if (!alive || fresh.length === 0) return;
        lastId.current = fresh[fresh.length - 1].id;
        setLines((prev) => [...prev, ...fresh].slice(-MAX_LINES));
      } catch {
        /* connection errors are shown by the page */
      }
    };
    poll();
    const id = setInterval(poll, 2000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, [name]);

  useEffect(() => {
    const el = box.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [lines]);

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-panel/85 p-6 shadow-[var(--shadow)] backdrop-blur">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <div className="flex size-8 items-center justify-center rounded-lg bg-accent/15 text-accent">
            <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M4 17l6-6-6-6M12 19h8" />
            </svg>
          </div>
          <h3 className="m-0 text-base font-semibold text-fg">Log</h3>
          <span className="rounded-md bg-accent/15 px-2 py-0.5 text-xs font-semibold text-accent">{name}</span>
        </div>
        <span className="inline-flex items-center gap-1.5 text-xs text-muted">
          <span className="relative flex size-2">
            <span className="absolute inline-flex size-full animate-ping rounded-full bg-accent-2 opacity-60" />
            <span className="relative inline-flex size-2 rounded-full bg-accent-2" />
          </span>
          live · {lines.length} baris
        </span>
      </header>
      <div
        ref={box}
        onScroll={(e) => {
          const el = e.currentTarget;
          stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
        }}
        className="h-96 overflow-y-auto rounded-xl border border-line bg-[var(--log-bg)] p-4 font-mono text-xs leading-relaxed break-words whitespace-pre-wrap"
      >
        {lines.length === 0 && <div className="text-muted">Belum ada log.</div>}
        {lines.map((l) => {
          const isErr = l.msg.includes('Error') || l.msg.includes('Gagal');
          return (
            <div
              key={l.id}
              className={`-mx-2 rounded px-2 py-0.5 hover:bg-panel-2/60 ${isErr ? 'bg-neg/5 text-neg' : 'text-fg'}`}
            >
              <span className="mr-2 text-muted">{fmtClock(l.time)}</span>
              {l.msg}
            </div>
          );
        })}
      </div>
    </section>
  );
}

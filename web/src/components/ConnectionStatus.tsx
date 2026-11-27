import type { WSStatus } from '../hooks/useWebSocket';

export function ConnectionStatus({ status, error }: { status: WSStatus; error: string | null }) {
  const label =
    status === 'open'
      ? 'SIGNAL: STRONG'
      : status === 'connecting'
        ? 'SIGNAL: SYNCING…'
        : 'LOW SIGNAL';

  return (
    <div className="flex items-center gap-3 text-xs tracking-wider uppercase">
      <span className="inline-flex items-center gap-1.5 text-[var(--text-primary)]">
        <span
          className={`inline-block h-2 w-2 rounded-full ${
            status === 'open'
              ? 'bg-[var(--accent)]'
              : status === 'connecting'
                ? 'bg-[var(--accent)] animate-pulse'
                : 'bg-[var(--text-muted)]'
          }`}
        />
        {label}
      </span>
      {error && <span className="text-[var(--text-error)]">[{error}]</span>}
    </div>
  );
}

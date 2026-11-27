import { useRoomStore } from '../stores/roomStore';

interface Props {
  onSelectUser: (userId: string) => void;
}

export function OnlineUsers({ onSelectUser }: Props) {
  const onlineUsers = useRoomStore((s) => s.onlineUsers);

  return (
    <div className="flex flex-col">
      <div className="mb-2 border-b border-[var(--border-subtle)] pb-1 text-xs font-bold tracking-widest uppercase">
        ACTIVE OPERATORS ({onlineUsers.length})
      </div>
      <ul className="max-h-40 space-y-1 overflow-y-auto pr-1 text-xs tracking-wider uppercase">
        {onlineUsers.length === 0 && (
          <li className="text-[var(--text-muted)]">NO ACTIVE SIGNALS</li>
        )}
        {onlineUsers.map((u) => (
          <li key={u.user_id} className="flex items-center justify-between py-0.5 text-[var(--text-primary)]">
            <button
              type="button"
              onClick={() => onSelectUser(u.user_id)}
              className="flex min-w-0 items-center gap-2 truncate text-left hover:underline"
              title="Inspect operator dossier"
            >
              <span className="inline-block h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--accent)]" />
              <span className="truncate">@{u.username}</span>
            </button>
            <span className="ml-2 shrink-0 text-[10px] text-[var(--text-muted)]">ONLINE</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

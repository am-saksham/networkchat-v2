import { useState } from 'react';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  onJoinedLounge: () => void;
}

export function LoungesPanel({ onJoinedLounge }: Props) {
  const token = useAuthStore((s) => s.accessToken);
  const lounges = useRoomStore((s) => s.lounges);
  const activeRoomId = useRoomStore((s) => s.activeRoomId);
  const joinLounge = useRoomStore((s) => s.joinLounge);
  const [busySlug, setBusySlug] = useState<string | null>(null);

  const handleJoin = async (slug: string) => {
    if (!token) return;
    setBusySlug(slug);
    try {
      await joinLounge(token, slug);
      onJoinedLounge();
    } finally {
      setBusySlug(null);
    }
  };

  return (
    <div className="side-view">
      <h2>Vibe Lounges</h2>
      <p style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 16 }}>
        24h ephemeral public rooms (last 50 messages in Valkey, auto-sharded at 200 users).
      </p>

      <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
        {lounges.map((l) => {
          const isActive = activeRoomId === l.room_id || activeRoomId?.startsWith(`${l.room_id}:`);
          return (
            <button
              key={l.slug}
              type="button"
              disabled={busySlug === l.slug}
              onClick={() => void handleJoin(l.slug)}
              className="conv-item"
              style={{
                background: isActive ? 'var(--bg-active)' : 'var(--bg-input)',
                border: '1px solid var(--border-subtle)',
                padding: '12px 14px',
                alignItems: 'flex-start',
              }}
            >
              <div
                className="conv-avatar"
                style={{ width: 42, height: 42, fontSize: 15, borderRadius: '12px' }}
              >
                #
              </div>
              <div className="conv-info">
                <div className="conv-name-row">
                  <span className="conv-name">{l.name}</span>
                  <span className="conv-time" style={{ color: 'var(--accent)', fontWeight: 600 }}>
                    {l.online_count}/{l.capacity}
                  </span>
                </div>
                <div className="conv-preview" style={{ whiteSpace: 'normal' }}>
                  {l.description}
                </div>
                <div style={{ display: 'flex', gap: 6, marginTop: 6 }}>
                  <span style={{
                    fontSize: 10,
                    padding: '2px 7px',
                    borderRadius: 6,
                    background: 'var(--bg-badge)',
                    color: 'var(--accent)',
                    fontWeight: 600,
                  }}>
                    24h ephemeral
                  </span>
                  {l.slow_mode && (
                    <span style={{
                      fontSize: 10,
                      padding: '2px 7px',
                      borderRadius: 6,
                      background: 'var(--secondary)',
                      color: 'var(--secondary-fg)',
                      fontWeight: 600,
                    }}>
                      Slow mode 5s
                    </span>
                  )}
                </div>
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}

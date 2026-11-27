import { useState } from 'react';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  onJoinedTable: () => void;
}

const TABLE_TAGS = [
  { id: 'coding', label: 'Coding' },
  { id: 'movies', label: 'Movies' },
  { id: 'late-night', label: 'Late Night' },
  { id: 'vent', label: 'Vent' },
  { id: 'gaming', label: 'Gaming' },
  { id: 'music', label: 'Music' },
  { id: 'ai-tech', label: 'AI & Tech' },
  { id: 'random', label: 'Random' },
];

function formatRemaining(expiresAt?: string): string {
  if (!expiresAt) return '2h';
  const ms = new Date(expiresAt).getTime() - Date.now();
  if (ms <= 0) return 'Expiring';
  const mins = Math.floor(ms / 60000);
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  return h > 0 ? `${h}h ${m}m left` : `${m}m left`;
}

export function TablesPanel({ onJoinedTable }: Props) {
  const [selected, setSelected] = useState<string[]>(['coding']);
  const [matching, setMatching] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const token = useAuthStore((s) => s.accessToken);
  const tables = useRoomStore((s) => s.tables);
  const activeRoomId = useRoomStore((s) => s.activeRoomId);
  const matchTable = useRoomStore((s) => s.matchTable);
  const setActiveRoom = useRoomStore((s) => s.setActiveRoom);

  const toggleTag = (id: string) => {
    setSelected((prev) => {
      if (prev.includes(id)) {
        return prev.length > 1 ? prev.filter((t) => t !== id) : prev;
      }
      if (prev.length >= 2) {
        return [prev[1], id];
      }
      return [...prev, id];
    });
  };

  const handleFindTable = async () => {
    if (!token || selected.length === 0) return;
    setError(null);
    setMatching(true);
    try {
      await matchTable(token, selected);
      onJoinedTable();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to find a table');
    } finally {
      setMatching(false);
    }
  };

  return (
    <div className="side-view">
      <h2>Join a Table</h2>
      <p style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 16 }}>
        Pick 1–2 moods. Get matched into a 4–8 person 2-hour micro-room with an icebreaker.
      </p>

      {/* Tag Picker */}
      <div className="side-view-section">
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: 14 }}>
          {TABLE_TAGS.map((tag) => {
            const active = selected.includes(tag.id);
            return (
              <button
                key={tag.id}
                type="button"
                onClick={() => toggleTag(tag.id)}
                className={`btn btn-sm ${active ? 'btn-primary' : 'btn-secondary'}`}
              >
                {tag.label}
              </button>
            );
          })}
        </div>

        <button
          type="button"
          disabled={matching || selected.length === 0}
          onClick={() => void handleFindTable()}
          className="btn btn-primary"
          style={{ width: '100%', padding: '10px 16px' }}
        >
          {matching ? 'Finding your table…' : 'Find a Table'}
        </button>

        {error && (
          <p style={{ fontSize: 12, color: 'var(--text-error)', marginTop: 8 }}>{error}</p>
        )}
      </div>

      {/* Active Tables */}
      <div>
        <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 10, color: 'var(--text-primary)' }}>
          Your active tables ({tables.length})
        </h3>
        {tables.length === 0 ? (
          <p style={{ fontSize: 13, color: 'var(--text-muted)' }}>
            No active tables yet. Pick a mood above to start!
          </p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            {tables.map((t) => {
              const active = t.id === activeRoomId;
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => {
                    setActiveRoom(t.id);
                    onJoinedTable();
                  }}
                  className="conv-item"
                  style={{
                    background: active ? 'var(--bg-active)' : 'var(--bg-input)',
                    border: '1px solid var(--border-subtle)',
                    padding: '10px 12px',
                  }}
                >
                  <div className="conv-avatar" style={{ width: 38, height: 38, fontSize: 13, borderRadius: '10px' }}>
                    🪑
                  </div>
                  <div className="conv-info">
                    <div className="conv-name-row">
                      <div className="conv-name" style={{ fontSize: 13 }}>{t.name}</div>
                      <span className="conv-time" style={{ color: 'var(--accent)', fontWeight: 600 }}>
                        {formatRemaining(t.expires_at)}
                      </span>
                    </div>
                    <div className="conv-preview" style={{ fontSize: 11 }}>
                      {t.table_tags?.map((tg) => `#${tg}`).join(' · ')}
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}

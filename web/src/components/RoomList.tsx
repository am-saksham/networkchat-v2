import { useEffect, useState } from 'react';
import type { RoomDTO } from '../lib/api';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  onOpenCreate: () => void;
  onUnlockPrivateRoom: (room: RoomDTO) => void;
}

export function RoomList({ onOpenCreate, onUnlockPrivateRoom }: Props) {
  const [query, setQuery] = useState('');
  const token = useAuthStore((s) => s.accessToken);
  const rooms = useRoomStore((s) => s.rooms);
  const dms = useRoomStore((s) => s.dms);
  const activeRoomId = useRoomStore((s) => s.activeRoomId);
  const setActiveRoom = useRoomStore((s) => s.setActiveRoom);
  const fetchRooms = useRoomStore((s) => s.fetchRooms);

  useEffect(() => {
    if (!token) return;
    const t = window.setTimeout(() => {
      void fetchRooms(token, query);
    }, 200);
    return () => window.clearTimeout(t);
  }, [token, query, fetchRooms]);

  const handleSelect = (room: RoomDTO) => {
    if (room.is_private && !room.is_member) {
      onUnlockPrivateRoom(room);
      return;
    }
    setActiveRoom(room.id);
  };

  const userRooms = rooms.filter((r) => !r.id.startsWith('lounge:') && r.id !== 'global' && !r.is_table);

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      {/* Header */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <h2 style={{ fontSize: 18, fontWeight: 600, margin: 0 }}>Rooms</h2>
        <button type="button" onClick={onOpenCreate} className="btn btn-sm btn-primary">
          + New
        </button>
      </div>

      {/* Search */}
      <input
        type="search"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        placeholder="Search rooms…"
        aria-label="Search rooms"
        className="dialog-input"
      />

      {/* Channels */}
      <div>
        <h3 style={{ fontSize: 13, fontWeight: 600, color: 'var(--text-muted)', marginBottom: 8 }}>
          Channels ({userRooms.length})
        </h3>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 4, maxHeight: 200, overflowY: 'auto' }}>
          {userRooms.length === 0 && (
            <p style={{ fontSize: 13, color: 'var(--text-muted)' }}>No custom rooms yet. Create one above!</p>
          )}
          {userRooms.map((room) => {
            const active = room.id === activeRoomId;
            const locked = room.is_private && !room.is_member;
            return (
              <button
                key={room.id}
                type="button"
                onClick={() => handleSelect(room)}
                className="conv-item"
                style={{
                  background: active ? 'var(--bg-active)' : undefined,
                  padding: '8px 10px',
                }}
              >
                <div className="conv-avatar" style={{ width: 36, height: 36, fontSize: 13 }}>
                  {room.name.slice(0, 2).toUpperCase()}
                </div>
                <div className="conv-info">
                  <div className="conv-name" style={{ fontSize: 13 }}>{room.name}</div>
                  <div className="conv-preview" style={{ fontSize: 11 }}>
                    {locked ? '🔒 Private' : room.is_private ? 'Private (joined)' : 'Public'}
                  </div>
                </div>
              </button>
            );
          })}
        </div>
      </div>

      {/* Direct Messages */}
      <div>
        <h3 style={{ fontSize: 13, fontWeight: 600, color: 'var(--text-muted)', marginBottom: 8 }}>
          Direct Messages ({dms.length})
        </h3>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 4, maxHeight: 160, overflowY: 'auto' }}>
          {dms.length === 0 && (
            <p style={{ fontSize: 13, color: 'var(--text-muted)' }}>
              Click any @username to start a DM.
            </p>
          )}
          {dms.map((dm) => {
            const active = dm.room_id === activeRoomId;
            return (
              <button
                key={dm.room_id}
                type="button"
                onClick={() => setActiveRoom(dm.room_id)}
                className="conv-item"
                style={{
                  background: active ? 'var(--bg-active)' : undefined,
                  padding: '8px 10px',
                }}
              >
                <div className="conv-avatar" style={{ width: 36, height: 36, fontSize: 13 }}>
                  {dm.peer_avatar_url ? (
                    <img src={dm.peer_avatar_url} alt={dm.peer_username} />
                  ) : (
                    (dm.peer_username || '?').slice(0, 2).toUpperCase()
                  )}
                </div>
                <div className="conv-info">
                  <div className="conv-name" style={{ fontSize: 13 }}>@{dm.peer_username}</div>
                  <div className="conv-preview" style={{ fontSize: 11 }}>Direct message</div>
                </div>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

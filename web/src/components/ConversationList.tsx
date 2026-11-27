import { useEffect, useState } from 'react';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface ConversationItem {
  type: 'room' | 'dm';
  id: string;
  name: string;
  subtitle: string;
  avatarUrl?: string;
  initials: string;
  sortTime: number;
  isOnline: boolean;
}

export function ConversationList() {
  const [query, setQuery] = useState('');

  const token = useAuthStore((s) => s.accessToken);
  const rooms = useRoomStore((s) => s.rooms);
  const dms = useRoomStore((s) => s.dms);
  const activeRoomId = useRoomStore((s) => s.activeRoomId);
  const setActiveRoom = useRoomStore((s) => s.setActiveRoom);
  const onlineUsers = useRoomStore((s) => s.onlineUsers);
  const fetchRooms = useRoomStore((s) => s.fetchRooms);

  useEffect(() => {
    if (!token) return;
    const t = window.setTimeout(() => {
      void fetchRooms(token, query);
    }, 200);
    return () => window.clearTimeout(t);
  }, [token, query, fetchRooms]);

  // Build unified conversation list
  const conversations: ConversationItem[] = [
    ...dms.map((dm) => ({
      type: 'dm' as const,
      id: dm.room_id,
      name: dm.peer_display_name || dm.peer_username,
      subtitle: `@${dm.peer_username}`,
      avatarUrl: dm.peer_avatar_url || undefined,
      initials: (dm.peer_username || '?').slice(0, 2).toUpperCase(),
      sortTime: new Date(dm.last_activity_at).getTime(),
      isOnline: onlineUsers.some((u) => u.user_id === dm.peer_id),
    })),
    ...rooms
      .filter((r) => (r.is_table ? r.is_member : r.is_member || !r.is_private))
      .map((room) => ({
        type: 'room' as const,
        id: room.id,
        name: room.name,
        subtitle: room.is_table
          ? '2h Table'
          : room.is_private
            ? 'Private channel'
            : 'Channel',
        avatarUrl: undefined,
        initials: room.is_table ? 'TB' : room.name.slice(0, 2).toUpperCase(),
        sortTime: new Date(room.created_at).getTime(),
        isOnline: false,
      })),
  ].sort((a, b) => b.sortTime - a.sortTime);

  const filtered = query.trim()
    ? conversations.filter((c) =>
        c.name.toLowerCase().includes(query.toLowerCase())
      )
    : conversations;

  const relativeTime = (ms: number): string => {
    const diff = Date.now() - ms;
    const minutes = Math.floor(diff / 60000);
    if (minutes < 1) return 'now';
    if (minutes < 60) return `${minutes}m`;
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return `${hours}h`;
    const days = Math.floor(hours / 24);
    return `${days}d`;
  };

  return (
    <aside className="conv-list">
      {/* Search */}
      <div className="conv-search">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <circle cx="11" cy="11" r="8" />
          <line x1="21" y1="21" x2="16.65" y2="16.65" />
        </svg>
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search"
          aria-label="Search conversations"
        />
      </div>

      {/* Conversation Items */}
      <div className="conv-items">
        {filtered.length === 0 && (
          <p style={{ padding: '16px', textAlign: 'center', color: 'var(--text-muted)', fontSize: '13px' }}>
            No conversations found
          </p>
        )}
        {filtered.map((conv) => (
          <button
            key={conv.id}
            type="button"
            onClick={() => setActiveRoom(conv.id)}
            className={`conv-item ${conv.id === activeRoomId ? 'active' : ''}`}
          >
            {/* Avatar */}
            <div className="conv-avatar">
              {conv.avatarUrl ? (
                <img src={conv.avatarUrl} alt={conv.name} />
              ) : (
                conv.initials
              )}
              {conv.isOnline && <span className="online-dot" />}
            </div>

            {/* Info */}
            <div className="conv-info">
              <div className="conv-name-row">
                <span className="conv-name">{conv.name}</span>
                <span className="conv-time">{relativeTime(conv.sortTime)}</span>
              </div>
              <div className="conv-preview">{conv.subtitle}</div>
            </div>
          </button>
        ))}
      </div>
    </aside>
  );
}

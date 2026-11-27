import type { RoomDTO, DMThreadDTO } from '../lib/api';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  room: RoomDTO | undefined;
  dm: DMThreadDTO | undefined;
  onClose: () => void;
  onSelectUser: (userId: string) => void;
}

export function RoomInfoPanel({ room, dm, onClose, onSelectUser }: Props) {
  const onlineUsers = useRoomStore((s) => s.onlineUsers);
  const dms = useRoomStore((s) => s.dms);
  const contacts = useRoomStore((s) => s.contacts);
  const selfUserId = useAuthStore((s) => s.userId);
  const selfAvatarUrl = useAuthStore((s) => s.avatarUrl);

  const getAvatar = (uid: string) => {
    if (uid === selfUserId && selfAvatarUrl) return selfAvatarUrl;
    return (
      dms.find((d) => d.peer_id === uid)?.peer_avatar_url ||
      contacts.find((c) => c.peer_id === uid)?.peer_avatar_url ||
      undefined
    );
  };

  const roomId = room?.id ?? dm?.room_id;

  // Online users in this room
  const membersOnline = roomId
    ? onlineUsers.filter((u) => u.room_ids?.includes(roomId))
    : [];

  const title = dm ? 'Direct Message' : 'Group Info';

  return (
    <aside className="right-panel-stack">
      {/* Top White Card: Group / DM Info */}
      <div className="right-panel-card">
        <div className="right-panel-header">
          <h3>{title}</h3>
          <button type="button" className="right-panel-close" onClick={onClose} title="Close">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <line x1="18" y1="6" x2="6" y2="18" />
              <line x1="6" y1="6" x2="18" y2="18" />
            </svg>
          </button>
        </div>

        {dm && (
          <div className="right-panel-section">
            <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', padding: '8px 0 12px' }}>
              <div
                className="conv-avatar"
                style={{ width: 68, height: 68, fontSize: 22, marginBottom: 10 }}
              >
                {dm.peer_avatar_url ? (
                  <img src={dm.peer_avatar_url} alt={dm.peer_username} />
                ) : (
                  (dm.peer_username || '?').slice(0, 2).toUpperCase()
                )}
              </div>
              <div style={{ fontWeight: 600, fontSize: 16, color: 'var(--text-primary)' }}>
                {dm.peer_display_name || dm.peer_username}
              </div>
              <div style={{ fontSize: 13, color: 'var(--text-muted)', marginTop: 2 }}>
                @{dm.peer_username}
              </div>
            </div>
          </div>
        )}

        {room && (
          <div className="right-panel-section">
            <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', padding: '8px 0 12px' }}>
              <div
                className="conv-avatar"
                style={{
                  width: 68,
                  height: 68,
                  fontSize: 22,
                  marginBottom: 10,
                  background: '#202022',
                  color: '#ffffff',
                  borderRadius: '18px',
                }}
              >
                {room.name.slice(0, 2).toUpperCase()}
              </div>
              <div style={{ fontWeight: 600, fontSize: 16, color: 'var(--text-primary)' }}>
                {room.name}
              </div>
              <div style={{ fontSize: 13, color: 'var(--text-muted)', marginTop: 2 }}>
                {room.is_private ? 'Private channel' : 'Public channel'}
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Bottom Lavender Card: Members */}
      <div className="right-panel-members-card">
        <div className="right-panel-header">
          <h3>{membersOnline.length} member{membersOnline.length !== 1 ? 's' : ''}</h3>
        </div>
        <div className="right-panel-section">
          {membersOnline.length === 0 && (
            <p style={{ fontSize: 13, color: 'var(--text-muted)' }}>
              No members currently online in this room.
            </p>
          )}
          {membersOnline.map((u) => (
            <button
              key={u.user_id}
              type="button"
              className="member-item"
              onClick={() => onSelectUser(u.user_id)}
              style={{
                background: 'none',
                border: 'none',
                cursor: 'pointer',
                width: '100%',
                textAlign: 'left',
                fontFamily: 'var(--font-app)',
              }}
            >
              <div className="member-avatar" style={{ position: 'relative' }}>
                {getAvatar(u.user_id) ? (
                  <img src={getAvatar(u.user_id)} alt={u.username} />
                ) : (
                  u.username.slice(0, 2).toUpperCase()
                )}
                <span
                  style={{
                    position: 'absolute',
                    bottom: 0,
                    right: 0,
                    width: 10,
                    height: 10,
                    borderRadius: '50%',
                    background: 'var(--online-color)',
                    border: '2px solid var(--bg-members-card)',
                  }}
                />
              </div>
              <span className="member-name" style={{ flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <span>{u.username}</span>
                {room?.admin_id && u.user_id === room.admin_id && (
                  <span className="member-role" style={{ color: 'var(--text-muted)', fontWeight: 400 }}>admin</span>
                )}
              </span>
            </button>
          ))}
        </div>
      </div>
    </aside>
  );
}

import { useState } from 'react';
import type { RoomDTO, DMThreadDTO } from '../lib/api';
import { useAuthStore } from '../stores/authStore';
import { isEphemeralLounge, useChatStore } from '../stores/chatStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  room: RoomDTO | undefined;
  dm: DMThreadDTO | undefined;
  onToggleInfo: () => void;
  onOpenInvite: (room: RoomDTO) => void;
}

export function ChatHeader({ room, dm, onToggleInfo, onOpenInvite }: Props) {
  const [savingTable, setSavingTable] = useState(false);

  const token = useAuthStore((s) => s.accessToken);
  const onlineUsers = useRoomStore((s) => s.onlineUsers);
  const saveTable = useRoomStore((s) => s.saveTable);
  const slowModeByRoom = useChatStore((s) => s.slowModeByRoom);

  const roomId = room?.id ?? dm?.room_id;
  const onlineInRoom = roomId
    ? onlineUsers.filter((u) => u.room_ids?.includes(roomId)).length
    : 0;

  const isLounge = roomId ? isEphemeralLounge(roomId) : false;
  const isSlowMode = roomId ? Boolean(slowModeByRoom[roomId]) : false;
  const isTable = Boolean(room?.is_table);

  const title = dm
    ? dm.peer_display_name || dm.peer_username
    : room?.name ?? 'Select a conversation';

  const subtitle = dm
    ? `@${dm.peer_username}`
    : room
      ? `${onlineInRoom} online${isTable ? ` · max ${room.max_members}` : ''}`
      : '';

  const handleSaveTable = async () => {
    if (!token || !room) return;
    setSavingTable(true);
    try {
      await saveTable(token, room.id);
    } finally {
      setSavingTable(false);
    }
  };

  return (
    <div>
      <header className="chat-header">
        <div className="chat-header-info">
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <h2>{title}</h2>
            {isLounge && (
              <span style={{
                fontSize: 11,
                padding: '2px 8px',
                borderRadius: 8,
                background: 'var(--bg-badge)',
                color: 'var(--accent)',
                fontWeight: 600,
              }}>
                24h ephemeral
              </span>
            )}
            {isTable && (
              <span style={{
                fontSize: 11,
                padding: '2px 8px',
                borderRadius: 8,
                background: 'var(--bg-badge)',
                color: 'var(--accent)',
                fontWeight: 600,
              }}>
                2h Table
              </span>
            )}
            {isSlowMode && (
              <span style={{
                fontSize: 11,
                padding: '2px 8px',
                borderRadius: 8,
                background: 'var(--secondary)',
                color: 'var(--secondary-fg)',
                fontWeight: 600,
              }}>
                Slow mode · 5s
              </span>
            )}
          </div>
          {subtitle && <p>{subtitle}</p>}
        </div>

        <div className="chat-header-actions">
          {isTable && (
            <button
              type="button"
              disabled={savingTable}
              className="btn btn-sm btn-primary"
              onClick={() => void handleSaveTable()}
              title="Convert this temporary table into a permanent private room"
            >
              {savingTable ? 'Saving…' : 'Save Room'}
            </button>
          )}

          {/* Invite button (for group rooms, non-lounges, non-tables) */}
          {room && !isLounge && !isTable && (!room.is_private || room.admin_id) && (
            <button
              type="button"
              className="btn btn-sm btn-secondary"
              onClick={() => onOpenInvite(room)}
            >
              + Invite
            </button>
          )}

          {/* Info toggle */}
          <button type="button" className="chat-header-btn" onClick={onToggleInfo} title="Group info">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <circle cx="12" cy="12" r="1.5" />
              <circle cx="12" cy="5" r="1.5" />
              <circle cx="12" cy="19" r="1.5" />
            </svg>
          </button>
        </div>
      </header>

      {/* Icebreaker Prompt Banner for Tables */}
      {isTable && room?.icebreaker && (
        <div
          style={{
            padding: '10px 20px',
            background: 'var(--accent-light)',
            borderBottom: '1px solid var(--border-subtle)',
            fontSize: 13,
            color: 'var(--text-primary)',
            display: 'flex',
            alignItems: 'center',
            gap: 8,
          }}
        >
          <span style={{ fontWeight: 600, color: 'var(--accent)' }}>Icebreaker:</span>
          <span>{room.icebreaker}</span>
        </div>
      )}
    </div>
  );
}

import { useEffect, useRef } from 'react';
import { useAuthStore } from '../stores/authStore';
import { useChatStore, type ChatItem } from '../stores/chatStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  roomId: string | null;
  onSelectUser: (userId: string) => void;
}

interface GroupedMessage extends ChatItem {
  isGroupStart: boolean;
  isOwn: boolean;
}

export function MessageList({ roomId, onSelectUser }: Props) {
  const endRef = useRef<HTMLDivElement>(null);

  const token = useAuthStore((s) => s.accessToken);
  const userId = useAuthStore((s) => s.userId);

  const messagesByRoom = useChatStore((s) => s.messagesByRoom);
  const loadHistory = useChatStore((s) => s.loadHistory);
  const contacts = useRoomStore((s) => s.contacts);
  const dms = useRoomStore((s) => s.dms);

  const getAvatar = (senderId: string) =>
    dms.find((d) => d.peer_id === senderId)?.peer_avatar_url ||
    contacts.find((c) => c.peer_id === senderId)?.peer_avatar_url ||
    undefined;

  const messages = roomId ? messagesByRoom[roomId] ?? [] : [];

  useEffect(() => {
    if (token && roomId) {
      void loadHistory(token, roomId);
    }
  }, [token, roomId, loadHistory]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages.length]);

  // Group consecutive messages from the same sender
  const grouped: GroupedMessage[] = messages.map((msg, i) => {
    const prev = i > 0 ? messages[i - 1] : null;
    const isGrouped =
      prev &&
      prev.senderId === msg.senderId &&
      !prev.isSystem &&
      !msg.isSystem &&
      msg.timestampMs - prev.timestampMs < 300000; // 5 min

    return {
      ...msg,
      isGroupStart: !isGrouped,
      isOwn: msg.senderId === userId,
    };
  });

  const formatTime = (ms: number) =>
    new Date(ms).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
    });

  if (!roomId) {
    return (
      <div className="empty-state">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
          <path d="M21 15a2 2 0 01-2 2H7l-4 4V5a2 2 0 012-2h14a2 2 0 012 2z" />
        </svg>
        <p>Select a conversation to start chatting</p>
      </div>
    );
  }

  return (
    <div className="message-list">
      {messages.length === 0 && (
        <div className="empty-state">
          <p style={{ fontSize: '13px' }}>No messages yet. Say hello!</p>
        </div>
      )}

      {grouped.map((m) =>
        m.isSystem ? (
          <div key={m.id} className="msg-system">
            {m.content}
          </div>
        ) : (
          <div
            key={m.id}
            className={`msg-group ${m.isOwn ? 'own' : ''} ${!m.isGroupStart ? 'continuation' : ''} ${m.pending ? 'msg-pending' : ''}`}
          >
            {/* Avatar (only for others, only on group start) */}
            {!m.isOwn &&
              (m.isGroupStart ? (
                <button
                  type="button"
                  className="msg-avatar"
                  onClick={() => onSelectUser(m.senderId)}
                  title={`View ${m.senderName}'s profile`}
                >
                  {getAvatar(m.senderId) ? (
                    <img src={getAvatar(m.senderId)} alt={m.senderName} />
                  ) : (
                    m.senderName.slice(0, 2).toUpperCase()
                  )}
                </button>
              ) : (
                <div className="msg-avatar-spacer" />
              ))}

            {/* Message body */}
            <div className="msg-body">
              {/* Bubble */}
              <div
                className={`msg-bubble ${m.isOwn ? 'sent' : 'received'} ${!m.isGroupStart ? 'continuation-bubble' : ''}`}
              >
                {/* Sender name inside bubble (only for others, only on group start) */}
                {!m.isOwn && m.isGroupStart && (
                  <button
                    type="button"
                    className="msg-sender"
                    onClick={() => onSelectUser(m.senderId)}
                    style={{
                      display: 'block',
                      background: 'none',
                      border: 'none',
                      cursor: 'pointer',
                      padding: 0,
                      fontFamily: 'var(--font-app)',
                      textAlign: 'left',
                    }}
                  >
                    {m.senderName}
                  </button>
                )}

                <div>{m.content}</div>

                {/* Timestamp inside bottom-right of bubble */}
                <div
                  className={m.isOwn ? 'msg-time-inline' : ''}
                  style={{
                    fontSize: 10,
                    marginTop: 4,
                    textAlign: 'right',
                    color: m.isOwn ? 'rgba(255, 255, 255, 0.78)' : 'var(--text-muted)',
                  }}
                >
                  {formatTime(m.timestampMs)}
                </div>
              </div>
            </div>
          </div>
        )
      )}
      <div ref={endRef} />
    </div>
  );
}

import { useEffect, useState } from 'react';
import { useAuthStore } from '../stores/authStore';
import { useChatStore } from '../stores/chatStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  onSendMessage: (roomId: string, content: string, clientMsgId: string) => boolean;
}

export function MessageInput({ onSendMessage }: Props) {
  const [draft, setDraft] = useState('');
  const [cooldown, setCooldown] = useState(0);

  const userId = useAuthStore((s) => s.userId);
  const username = useAuthStore((s) => s.username);
  const activeRoomId = useRoomStore((s) => s.activeRoomId);
  const addOptimistic = useChatStore((s) => s.addOptimistic);
  const slowModeByRoom = useChatStore((s) => s.slowModeByRoom);

  const isSlowMode = activeRoomId ? Boolean(slowModeByRoom[activeRoomId]) : false;

  useEffect(() => {
    setCooldown(0);
  }, [activeRoomId]);

  useEffect(() => {
    if (cooldown <= 0) return;
    const t = window.setTimeout(() => setCooldown((c) => Math.max(0, c - 1)), 1000);
    return () => window.clearTimeout(t);
  }, [cooldown]);

  const submitMessage = () => {
    const content = draft.trim();
    if (!content || !activeRoomId || !userId || !username || cooldown > 0) return;

    const clientMsgId = `cli-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    if (onSendMessage(activeRoomId, content, clientMsgId)) {
      addOptimistic({
        id: clientMsgId,
        clientMsgId,
        roomId: activeRoomId,
        senderId: userId,
        senderName: username,
        content,
        timestampMs: Date.now(),
        pending: true,
      });
      setDraft('');
      if (isSlowMode) {
        setCooldown(5);
      }
    }
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    submitMessage();
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      submitMessage();
    }
  };

  if (!activeRoomId) return null;

  return (
    <form onSubmit={handleSubmit} className="msg-input-bar">
      <div className="msg-input-field">
        <textarea
          rows={1}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={handleKeyDown}
          placeholder={
            cooldown > 0
              ? `Slow mode active — wait ${cooldown}s…`
              : isSlowMode
                ? 'Slow mode (5s cooldown) — Your message'
                : 'Your message'
          }
          aria-label="Type a message"
        />
      </div>

      {/* Send button */}
      <button
        type="submit"
        disabled={!draft.trim() || cooldown > 0}
        className="msg-send-btn"
        title={cooldown > 0 ? `Wait ${cooldown}s` : 'Send message'}
      >
        {cooldown > 0 ? (
          <span style={{ fontSize: 12, fontWeight: 700 }}>{cooldown}</span>
        ) : (
          <svg viewBox="0 0 24 24" fill="currentColor">
            <path d="M2.01 21L23 12 2.01 3 2 10l15 2-15 2z" />
          </svg>
        )}
      </button>
    </form>
  );
}

import { useEffect, useId, useRef, useState } from 'react';
import type { RoomDTO } from '../lib/api';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  room: RoomDTO | null;
  onClose: () => void;
}

export function InviteDialog({ room, onClose }: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const [targetUsername, setTargetUsername] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const token = useAuthStore((s) => s.accessToken);
  const currentUsername = useAuthStore((s) => s.username);
  const onlineUsers = useRoomStore((s) => s.onlineUsers);
  const sendInvite = useRoomStore((s) => s.sendInvite);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (room && !dialog.open) {
      setTargetUsername('');
      setError(null);
      setSuccess(null);
      dialog.showModal();
    } else if (!room && dialog.open) {
      dialog.close();
    }
  }, [room]);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog || 'closedBy' in HTMLDialogElement.prototype) return;

    let pressedOutside = false;
    const isOutside = (e: PointerEvent) => {
      const r = dialog.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    const onDown = (e: PointerEvent) => { pressedOutside = isOutside(e); };
    const onUp = (e: PointerEvent) => { if (pressedOutside && isOutside(e)) dialog.close(); };

    dialog.addEventListener('pointerdown', onDown);
    dialog.addEventListener('pointerup', onUp);
    return () => {
      dialog.removeEventListener('pointerdown', onDown);
      dialog.removeEventListener('pointerup', onUp);
    };
  }, []);

  const candidates = onlineUsers.filter((u) => u.username !== currentUsername);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!token || !room || !targetUsername.trim()) return;
    setError(null);
    setSuccess(null);
    setSubmitting(true);
    try {
      await sendInvite(token, room.id, targetUsername.trim());
      setSuccess(`Invite sent to @${targetUsername.trim()}`);
      setTargetUsername('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to send invite');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <dialog
      ref={dialogRef}
      {...({ closedby: 'any' } as Record<string, string>)}
      aria-labelledby={titleId}
      onClose={onClose}
      className="modern-dialog m-auto"
    >
      <h1 id={titleId} className="dialog-title">
        Invite to #{room?.name}
      </h1>
      <p className="dialog-subtitle">
        {room?.is_private
          ? 'Invited members can join without entering the room password.'
          : 'Invite someone to join this public channel.'}
      </p>

      {candidates.length > 0 && (
        <div style={{ marginBottom: 16 }}>
          <span className="dialog-label">Online now</span>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
            {candidates.map((u) => (
              <button
                key={u.user_id}
                type="button"
                onClick={() => setTargetUsername(u.username)}
                className="btn btn-sm btn-secondary"
              >
                @{u.username}
              </button>
            ))}
          </div>
        </div>
      )}

      <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
        <div>
          <label htmlFor="invite-username" className="dialog-label">
            Username
          </label>
          <input
            id="invite-username"
            name="invite-username"
            type="text"
            required
            autoFocus
            spellCheck={false}
            value={targetUsername}
            onChange={(e) => setTargetUsername(e.target.value)}
            placeholder="Enter username"
            className="dialog-input"
          />
        </div>

        {error && (
          <p style={{ fontSize: 13, color: 'var(--text-error)', margin: 0 }}>
            {error}
          </p>
        )}
        {success && (
          <p style={{ fontSize: 13, color: 'var(--accent)', margin: 0 }}>
            {success}
          </p>
        )}

        <div className="dialog-actions">
          <button
            type="button"
            onClick={onClose}
            className="btn btn-secondary"
          >
            Close
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="btn btn-primary"
          >
            {submitting ? 'Sending…' : 'Send invite'}
          </button>
        </div>
      </form>
    </dialog>
  );
}

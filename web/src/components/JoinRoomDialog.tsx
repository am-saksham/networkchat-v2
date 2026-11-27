import { useEffect, useId, useRef, useState } from 'react';
import type { RoomDTO } from '../lib/api';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  room: RoomDTO | null;
  onClose: () => void;
}

export function JoinRoomDialog({ room, onClose }: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const token = useAuthStore((s) => s.accessToken);
  const joinRoom = useRoomStore((s) => s.joinRoom);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (room && !dialog.open) {
      setPassword('');
      setError(null);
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

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!token || !room) return;
    setError(null);
    setSubmitting(true);
    try {
      await joinRoom(token, room.id, password);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Wrong password');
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
        Unlock #{room?.name}
      </h1>
      <p className="dialog-subtitle">
        Enter the password to join this private room.
      </p>

      <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
        <div>
          <label htmlFor="join-room-password" className="dialog-label">
            Password
          </label>
          <input
            id="join-room-password"
            name="join-room-password"
            type="password"
            required
            autoFocus
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Room password"
            className="dialog-input"
          />
        </div>

        {error && (
          <p style={{ fontSize: 13, color: 'var(--text-error)', margin: 0 }}>
            {error}
          </p>
        )}

        <div className="dialog-actions">
          <button
            type="button"
            onClick={onClose}
            className="btn btn-secondary"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="btn btn-primary"
          >
            {submitting ? 'Joining…' : 'Join room'}
          </button>
        </div>
      </form>
    </dialog>
  );
}

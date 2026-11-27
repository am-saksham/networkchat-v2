import { useEffect, useId, useRef, useState } from 'react';
import { apiFetch } from '../lib/api';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface PublicProfile {
  user_id: string;
  username: string;
  display_name: string;
  avatar_url: string;
  created_at: string;
}

interface Props {
  userId: string | null;
  onClose: () => void;
  onOpenedDM: () => void;
}

export function UserProfileDialog({ userId, onClose, onOpenedDM }: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const [profile, setProfile] = useState<PublicProfile | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [actionBusy, setActionBusy] = useState(false);

  const token = useAuthStore((s) => s.accessToken);
  const selfUserId = useAuthStore((s) => s.userId);
  const onlineUsers = useRoomStore((s) => s.onlineUsers);
  const contacts = useRoomStore((s) => s.contacts);
  const openDM = useRoomStore((s) => s.openDM);
  const sendContactRequest = useRoomStore((s) => s.sendContactRequest);
  const acceptContact = useRoomStore((s) => s.acceptContact);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (userId && !dialog.open) {
      dialog.showModal();
    } else if (!userId && dialog.open) {
      dialog.close();
    }
  }, [userId]);

  useEffect(() => {
    if (!userId || !token) return;
    let cancelled = false;
    setLoading(true);
    setError(null);
    setProfile(null);

    apiFetch<PublicProfile>(`/api/v1/users/${encodeURIComponent(userId)}`, {}, token)
      .then((data) => {
        if (!cancelled) setProfile(data);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : 'Failed to load profile');
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [userId, token]);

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

  const isOnline = userId ? onlineUsers.some((u) => u.user_id === userId) : false;
  const isSelf = Boolean(userId && selfUserId && userId === selfUserId);
  const contact = userId ? contacts.find((c) => c.peer_id === userId) : undefined;

  const handleDM = async () => {
    if (!token || !userId) return;
    setActionBusy(true);
    try {
      await openDM(token, userId);
      onClose();
      onOpenedDM();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to open DM');
    } finally {
      setActionBusy(false);
    }
  };

  const handleContactAction = async () => {
    if (!token || !userId) return;
    setActionBusy(true);
    try {
      if (contact?.status === 'pending' && contact.direction === 'incoming') {
        await acceptContact(token, contact.id);
      } else if (!contact) {
        await sendContactRequest(token, { user_id: userId });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Contact action failed');
    } finally {
      setActionBusy(false);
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
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 16 }}>
        <h1 id={titleId} className="dialog-title" style={{ margin: 0 }}>
          User Profile
        </h1>
        <span style={{
          display: 'inline-flex',
          alignItems: 'center',
          gap: 6,
          fontSize: 12,
          fontWeight: 500,
          color: isOnline ? 'var(--online-color)' : 'var(--text-muted)',
        }}>
          <span style={{
            width: 8,
            height: 8,
            borderRadius: '50%',
            background: isOnline ? 'var(--online-color)' : 'var(--text-muted)',
          }} />
          {isOnline ? 'Online' : 'Offline'}
        </span>
      </div>

      {loading && (
        <p style={{ padding: '24px 0', fontSize: 13, color: 'var(--text-muted)', textAlign: 'center' }}>
          Loading profile…
        </p>
      )}

      {error && (
        <p style={{ padding: '12px 0', fontSize: 13, color: 'var(--text-error)', margin: 0 }}>
          {error}
        </p>
      )}

      {profile && (
        <div style={{ display: 'flex', alignItems: 'center', gap: 16, padding: '8px 0 16px' }}>
          <div className="conv-avatar" style={{ width: 68, height: 68, fontSize: 22 }}>
            {profile.avatar_url ? (
              <img src={profile.avatar_url} alt={profile.username} />
            ) : (
              profile.username.slice(0, 2).toUpperCase()
            )}
          </div>

          <div style={{ minWidth: 0, flex: 1 }}>
            <div style={{ fontSize: 16, fontWeight: 600, color: 'var(--text-primary)' }}>
              {profile.display_name || profile.username}
            </div>
            <div style={{ fontSize: 13, color: 'var(--text-muted)', marginTop: 2 }}>
              @{profile.username}
            </div>
            <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 6 }}>
              Joined {new Date(profile.created_at).toLocaleDateString()}
            </div>
          </div>
        </div>
      )}

      <div style={{
        display: 'flex',
        flexWrap: 'wrap',
        alignItems: 'center',
        justifyContent: 'space-between',
        gap: 8,
        marginTop: 12,
        paddingTop: 16,
        borderTop: '1px solid var(--border-subtle)',
      }}>
        {profile && !isSelf ? (
          <div style={{ display: 'flex', gap: 8 }}>
            <button
              type="button"
              disabled={actionBusy}
              onClick={() => void handleDM()}
              className="btn btn-primary btn-sm"
            >
              Message
            </button>
            <button
              type="button"
              disabled={actionBusy || contact?.status === 'accepted' || (contact?.status === 'pending' && contact.direction === 'outgoing')}
              onClick={() => void handleContactAction()}
              className="btn btn-secondary btn-sm"
            >
              {contact?.status === 'accepted'
                ? 'Friends ✓'
                : contact?.status === 'pending' && contact.direction === 'incoming'
                  ? 'Accept friend'
                  : contact?.status === 'pending'
                    ? 'Request sent'
                    : '+ Add friend'}
            </button>
          </div>
        ) : (
          <span />
        )}

        <button
          type="button"
          autoFocus
          onClick={onClose}
          className="btn btn-secondary btn-sm"
        >
          Close
        </button>
      </div>
    </dialog>
  );
}

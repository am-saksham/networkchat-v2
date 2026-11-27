import { useState } from 'react';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

interface Props {
  onOpenedDM: () => void;
}

export function ContactsPanel({ onOpenedDM }: Props) {
  const [username, setUsername] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const token = useAuthStore((s) => s.accessToken);
  const contacts = useRoomStore((s) => s.contacts);
  const onlineUsers = useRoomStore((s) => s.onlineUsers);
  const sendContactRequest = useRoomStore((s) => s.sendContactRequest);
  const acceptContact = useRoomStore((s) => s.acceptContact);
  const declineContact = useRoomStore((s) => s.declineContact);
  const removeContact = useRoomStore((s) => s.removeContact);
  const openDM = useRoomStore((s) => s.openDM);

  const incoming = contacts.filter((c) => c.status === 'pending' && c.direction === 'incoming');
  const outgoing = contacts.filter((c) => c.status === 'pending' && c.direction === 'outgoing');
  const accepted = contacts.filter((c) => c.status === 'accepted');

  const handleAdd = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!token || !username.trim()) return;
    setError(null);
    setStatus(null);
    setSubmitting(true);
    try {
      await sendContactRequest(token, { username: username.trim() });
      setStatus(`Request sent to @${username.trim()}`);
      setUsername('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to send request');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDM = async (peerId: string) => {
    if (!token) return;
    await openDM(token, peerId);
    onOpenedDM();
  };

  return (
    <div className="side-view">
      <h2>Friends</h2>

      {/* Add Contact */}
      <div className="side-view-section">
        <form onSubmit={handleAdd} style={{ display: 'flex', gap: 8 }}>
          <input
            type="text"
            required
            spellCheck={false}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            placeholder="Enter @username"
            className="dialog-input"
            style={{ flex: 1, minWidth: 0 }}
          />
          <button type="submit" disabled={submitting} className="btn btn-primary btn-sm">
            {submitting ? 'Sending…' : 'Add'}
          </button>
        </form>
        {error && <p style={{ fontSize: 12, color: 'var(--text-error)', marginTop: 8 }}>{error}</p>}
        {status && <p style={{ fontSize: 12, color: 'var(--accent)', marginTop: 8 }}>{status}</p>}
      </div>

      {/* Incoming Requests */}
      {incoming.length > 0 && token && (
        <div className="side-view-section">
          <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 12, color: 'var(--text-primary)' }}>
            Requests ({incoming.length})
          </h3>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {incoming.map((c) => (
              <div
                key={c.id}
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 10,
                  padding: '12px',
                  borderRadius: 'var(--radius-btn)',
                  background: 'var(--bg-input)',
                  border: '1px solid var(--border-subtle)',
                }}
              >
                <div className="user-row-info" style={{ gap: 12 }}>
                  <div className="user-row-avatar">
                    {c.peer_avatar_url ? (
                      <img src={c.peer_avatar_url} alt={c.peer_username} />
                    ) : (
                      (c.peer_username || '?').slice(0, 2).toUpperCase()
                    )}
                  </div>
                  <div style={{ minWidth: 0, flex: 1 }}>
                    <div
                      className="user-row-name"
                      style={{ whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}
                    >
                      @{c.peer_username}
                    </div>
                    <div
                      className="user-row-sub"
                      style={{ whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}
                    >
                      {c.peer_display_name}
                    </div>
                  </div>
                </div>
                <div style={{ display: 'flex', gap: 8 }}>
                  <button
                    type="button"
                    onClick={() => void acceptContact(token, c.id)}
                    className="btn btn-sm btn-primary"
                    style={{ flex: 1 }}
                  >
                    Accept
                  </button>
                  <button
                    type="button"
                    onClick={() => void declineContact(token, c.id)}
                    className="btn btn-sm btn-secondary"
                    style={{ flex: 1 }}
                  >
                    Decline
                  </button>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Accepted Contacts */}
      <div className="side-view-section">
        <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 10, color: 'var(--text-primary)' }}>
          Contacts ({accepted.length})
        </h3>
        {accepted.length === 0 ? (
          <p style={{ fontSize: 13, color: 'var(--text-muted)' }}>
            No contacts yet. Add a friend above.
          </p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            {accepted.map((c) => {
              const isOnline = onlineUsers.some((u) => u.user_id === c.peer_id);
              return (
                <div key={c.id} className="user-row" style={{ padding: '8px 6px' }}>
                  <div className="user-row-info" style={{ flex: 1, minWidth: 0 }}>
                    <div className="user-row-avatar" style={{ position: 'relative' }}>
                      {c.peer_avatar_url ? (
                        <img src={c.peer_avatar_url} alt={c.peer_username} />
                      ) : (
                        (c.peer_username || '?').slice(0, 2).toUpperCase()
                      )}
                      {isOnline && (
                        <span style={{
                          position: 'absolute', bottom: 0, right: 0,
                          width: 10, height: 10, borderRadius: '50%',
                          background: 'var(--online-color)', border: '2px solid var(--bg-surface)',
                        }} />
                      )}
                    </div>
                    <div style={{ minWidth: 0, flex: 1 }}>
                      <div
                        className="user-row-name"
                        style={{ whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}
                      >
                        @{c.peer_username}
                      </div>
                      <div
                        className="user-row-sub"
                        style={{ whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}
                      >
                        {c.peer_display_name}
                      </div>
                    </div>
                  </div>
                  <div className="user-row-actions">
                    <button type="button" onClick={() => void handleDM(c.peer_id)} className="btn btn-sm btn-primary">
                      DM
                    </button>
                    {token && (
                      <button type="button" onClick={() => void removeContact(token, c.id)} className="btn btn-sm btn-ghost" style={{ color: 'var(--text-error)' }}>
                        Remove
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Outgoing Pending */}
      {outgoing.length > 0 && token && (
        <div className="side-view-section">
          <h3 style={{ fontSize: 13, fontWeight: 600, marginBottom: 8, color: 'var(--text-muted)' }}>
            Sent requests ({outgoing.length})
          </h3>
          {outgoing.map((c) => (
            <div key={c.id} className="user-row">
              <div className="user-row-info" style={{ minWidth: 0, flex: 1 }}>
                <span className="user-row-name" style={{ fontSize: 13, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                  @{c.peer_username}
                </span>
                <span className="user-row-sub" style={{ marginLeft: 8 }}>Pending</span>
              </div>
              <button type="button" onClick={() => void declineContact(token, c.id)} className="btn btn-sm btn-ghost">
                Cancel
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

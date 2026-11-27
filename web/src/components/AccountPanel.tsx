import { useEffect, useState } from 'react';
import { exportAllHistory, importHistory } from '../lib/localHistory';
import { useAuthStore } from '../stores/authStore';
import { useNotificationStore } from '../stores/notificationStore';
import { useRoomStore } from '../stores/roomStore';
import { useThemeStore } from '../stores/themeStore';

function resizeToAvatarDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error('Failed to read image'));
    reader.onload = () => {
      const img = new Image();
      img.onerror = () => reject(new Error('Invalid image file'));
      img.onload = () => {
        const size = 160;
        const canvas = document.createElement('canvas');
        canvas.width = size;
        canvas.height = size;
        const ctx = canvas.getContext('2d');
        if (!ctx) {
          reject(new Error('Canvas unavailable'));
          return;
        }
        const minSide = Math.min(img.width, img.height);
        const sx = (img.width - minSide) / 2;
        const sy = (img.height - minSide) / 2;
        ctx.drawImage(img, sx, sy, minSide, minSide, 0, 0, size, size);
        resolve(canvas.toDataURL('image/jpeg', 0.82));
      };
      img.src = String(reader.result);
    };
    reader.readAsDataURL(file);
  });
}

export function AccountPanel() {
  const token = useAuthStore((s) => s.accessToken);
  const userId = useAuthStore((s) => s.userId);
  const storedUsername = useAuthStore((s) => s.username);
  const storedDisplayName = useAuthStore((s) => s.displayName);
  const storedAvatarUrl = useAuthStore((s) => s.avatarUrl);
  const updateProfile = useAuthStore((s) => s.updateProfile);

  const colorScheme = useThemeStore((s) => s.colorScheme);
  const setColorScheme = useThemeStore((s) => s.setColorScheme);
  const notifPermission = useNotificationStore((s) => s.permission);
  const requestDesktopPermission = useNotificationStore((s) => s.requestDesktopPermission);
  const notify = useNotificationStore((s) => s.notify);

  const rooms = useRoomStore((s) => s.rooms);
  const deleteRoom = useRoomStore((s) => s.deleteRoom);
  const setActiveRoom = useRoomStore((s) => s.setActiveRoom);

  const [username, setUsername] = useState(storedUsername ?? '');
  const [displayName, setDisplayName] = useState(storedDisplayName ?? storedUsername ?? '');
  const [avatarUrl, setAvatarUrl] = useState(storedAvatarUrl ?? '');
  const [saving, setSaving] = useState(false);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [isError, setIsError] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  useEffect(() => {
    if (storedUsername !== null) setUsername(storedUsername);
    if (storedDisplayName !== null) setDisplayName(storedDisplayName);
    if (storedAvatarUrl !== null) setAvatarUrl(storedAvatarUrl);
  }, [storedUsername, storedDisplayName, storedAvatarUrl]);

  const myRooms = rooms.filter((r) => r.admin_id && r.admin_id === userId && r.id !== 'global');

  const handlePhotoChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setStatusMsg(null);
    setIsError(false);
    try {
      const dataUrl = await resizeToAvatarDataURL(file);
      setAvatarUrl(dataUrl);
    } catch (err) {
      setIsError(true);
      setStatusMsg(err instanceof Error ? err.message : 'Photo upload failed');
    }
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!token || !displayName.trim()) return;
    setSaving(true);
    setStatusMsg(null);
    setIsError(false);
    try {
      const nextUsername = username.trim() !== storedUsername ? username.trim() : undefined;
      await updateProfile(token, displayName.trim(), avatarUrl, nextUsername);
      setStatusMsg('Profile updated');
    } catch (err) {
      setIsError(true);
      setStatusMsg(err instanceof Error ? err.message : 'Update failed');
    } finally {
      setSaving(false);
    }
  };

  const handleDeleteRoom = async (roomId: string) => {
    if (!token) return;
    setDeletingId(roomId);
    setStatusMsg(null);
    setIsError(false);
    try {
      await deleteRoom(token, roomId);
      setConfirmDeleteId(null);
      setStatusMsg('Channel deleted');
    } catch (err) {
      setIsError(true);
      setStatusMsg(err instanceof Error ? err.message : 'Delete failed');
    } finally {
      setDeletingId(null);
    }
  };

  const handleExportBackup = async () => {
    try {
      const json = await exportAllHistory();
      const blob = new Blob([json], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `networkchat-backup-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
      setIsError(false);
      setStatusMsg('Local backup exported');
    } catch (err) {
      setIsError(true);
      setStatusMsg(err instanceof Error ? err.message : 'Export failed');
    }
  };

  const handleImportBackup = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      const text = await file.text();
      const count = await importHistory(text);
      setIsError(false);
      setStatusMsg(`Imported ${count} messages`);
    } catch (err) {
      setIsError(true);
      setStatusMsg(err instanceof Error ? err.message : 'Import failed');
    }
  };

  return (
    <div className="side-view">
      <h2>Profile</h2>

      {/* Appearance */}
      <div className="side-view-section">
        <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 12, color: 'var(--text-primary)' }}>
          Appearance
        </h3>
        <div style={{ display: 'flex', gap: 8 }}>
          {(['system', 'light', 'dark'] as const).map((scheme) => (
            <button
              key={scheme}
              type="button"
              onClick={() => setColorScheme(scheme)}
              className={`btn btn-sm ${colorScheme === scheme ? 'btn-primary' : 'btn-secondary'}`}
            >
              {scheme.charAt(0).toUpperCase() + scheme.slice(1)}
            </button>
          ))}
        </div>
      </div>

      {/* Profile Editor */}
      <div className="side-view-section">
        <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 12, color: 'var(--text-primary)' }}>
          Your profile
        </h3>

        <form onSubmit={handleSave} style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          {/* Avatar */}
          <div style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
            <div className="conv-avatar" style={{ width: 64, height: 64, fontSize: 22 }}>
              {avatarUrl ? (
                <img src={avatarUrl} alt="Avatar" style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
              ) : (
                (storedUsername ?? 'U').slice(0, 2).toUpperCase()
              )}
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <label className="btn btn-sm btn-secondary" style={{ cursor: 'pointer' }}>
                Upload photo
                <input
                  type="file"
                  accept="image/*"
                  onChange={handlePhotoChange}
                  style={{ display: 'none' }}
                />
              </label>
              {avatarUrl && (
                <button type="button" onClick={() => setAvatarUrl('')} className="btn btn-sm btn-ghost" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                  Remove photo
                </button>
              )}
            </div>
          </div>

          {/* Username */}
          <div>
            <label htmlFor="account-username" className="dialog-label">Username</label>
            <input
              id="account-username"
              type="text"
              required
              minLength={3}
              maxLength={32}
              spellCheck={false}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="dialog-input"
            />
          </div>

          {/* Display Name */}
          <div>
            <label htmlFor="account-display-name" className="dialog-label">Display name</label>
            <input
              id="account-display-name"
              type="text"
              required
              maxLength={64}
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              className="dialog-input"
            />
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <button type="submit" disabled={saving} className="btn btn-primary btn-sm">
              {saving ? 'Saving…' : 'Save profile'}
            </button>
            {statusMsg && (
              <span style={{ fontSize: 12, color: isError ? 'var(--text-error)' : 'var(--accent)' }}>
                {statusMsg}
              </span>
            )}
          </div>
        </form>
      </div>

      {/* Desktop Notifications */}
      <div className="side-view-section">
        <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 6, color: 'var(--text-primary)' }}>
          Notifications
        </h3>
        <p style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 10 }}>
          {notifPermission === 'granted'
            ? 'MacBook desktop notifications are enabled.'
            : notifPermission === 'denied'
              ? 'Blocked in browser site settings (click the lock icon in your URL bar to allow).'
              : 'Enable desktop alerts for new DMs, friend requests, and invites.'}
        </p>
        <div style={{ display: 'flex', gap: 8 }}>
          {notifPermission !== 'granted' && notifPermission !== 'unsupported' && (
            <button
              type="button"
              onClick={() => void requestDesktopPermission()}
              className="btn btn-sm btn-primary"
            >
              Enable alerts
            </button>
          )}
          <button
            type="button"
            onClick={() => notify('NetworkChat', 'Desktop notifications are working!')}
            className="btn btn-sm btn-secondary"
          >
            Test notification
          </button>
        </div>
      </div>

      {/* Local History Backup */}
      <div className="side-view-section">
        <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 6, color: 'var(--text-primary)' }}>
          On-device chat history
        </h3>
        <p style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 12 }}>
          Messages are stored locally in your browser once delivered. Export a backup before switching devices.
        </p>
        <div style={{ display: 'flex', gap: 8 }}>
          <button type="button" onClick={() => void handleExportBackup()} className="btn btn-sm btn-secondary">
            Export backup
          </button>
          <label className="btn btn-sm btn-secondary" style={{ cursor: 'pointer' }}>
            Import backup
            <input type="file" accept="application/json" onChange={handleImportBackup} style={{ display: 'none' }} />
          </label>
        </div>
      </div>

      {/* Owned Rooms */}
      <div className="side-view-section">
        <h3 style={{ fontSize: 14, fontWeight: 600, marginBottom: 10, color: 'var(--text-primary)' }}>
          Your channels ({myRooms.length})
        </h3>
        {myRooms.length === 0 ? (
          <p style={{ fontSize: 13, color: 'var(--text-muted)' }}>
            You haven't created any channels yet.
          </p>
        ) : (
          myRooms.map((room) => (
            <div key={room.id} className="user-row">
              <div className="user-row-info" style={{ cursor: 'pointer' }} onClick={() => setActiveRoom(room.id)}>
                <span className="user-row-name">#{room.name}</span>
                <span className="user-row-sub" style={{ marginLeft: 8 }}>
                  {room.is_private ? 'Private' : 'Public'}
                </span>
              </div>
              {confirmDeleteId === room.id ? (
                <div className="user-row-actions">
                  <button
                    type="button"
                    disabled={deletingId === room.id}
                    onClick={() => handleDeleteRoom(room.id)}
                    className="btn btn-sm btn-danger"
                  >
                    {deletingId === room.id ? 'Deleting…' : 'Confirm'}
                  </button>
                  <button type="button" onClick={() => setConfirmDeleteId(null)} className="btn btn-sm btn-secondary">
                    Cancel
                  </button>
                </div>
              ) : (
                <button type="button" onClick={() => setConfirmDeleteId(room.id)} className="btn btn-sm btn-ghost" style={{ color: 'var(--text-error)' }}>
                  Delete
                </button>
              )}
            </div>
          ))
        )}
      </div>
    </div>
  );
}

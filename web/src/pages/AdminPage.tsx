import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { apiFetch } from '../lib/api';
import { useAuthStore } from '../stores/authStore';

interface AdminOverview {
  stats: {
    total_users: number;
    active_rooms: number;
    archived_rooms: number;
    total_dms: number;
    total_messages: number;
    total_contacts: number;
  };
  online_users: number;
}

interface AdminUser {
  user_id: string;
  username: string;
  display_name: string;
  role: 'user' | 'admin';
  has_avatar: boolean;
  created_at: string;
}

interface AdminRoom {
  id: string;
  name: string;
  creator_name: string;
  is_private: boolean;
  is_dm: boolean;
  member_count: number;
  message_count: number;
  last_activity_at: string;
  archived_at?: string;
}

interface AdminMessage {
  id: string;
  room_id: string;
  room_name: string;
  sender_id: string;
  sender_name: string;
  content: string;
  created_at: string;
}

type AdminTab = 'OVERVIEW' | 'USERS' | 'ROOMS' | 'MESSAGES';

export function AdminPage() {
  const token = useAuthStore((s) => s.accessToken);
  const selfId = useAuthStore((s) => s.userId);
  const username = useAuthStore((s) => s.username);

  const [tab, setTab] = useState<AdminTab>('OVERVIEW');
  const [overview, setOverview] = useState<AdminOverview | null>(null);
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [rooms, setRooms] = useState<AdminRoom[]>([]);
  const [messages, setMessages] = useState<AdminMessage[]>([]);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const loadAll = useCallback(async () => {
    if (!token) return;
    setError(null);
    try {
      const [ov, us, rm, ms] = await Promise.all([
        apiFetch<AdminOverview>('/api/v1/admin/overview', {}, token),
        apiFetch<{ users: AdminUser[] }>('/api/v1/admin/users', {}, token),
        apiFetch<{ rooms: AdminRoom[] }>('/api/v1/admin/rooms', {}, token),
        apiFetch<{ messages: AdminMessage[] }>('/api/v1/admin/messages', {}, token),
      ]);
      setOverview(ov);
      setUsers(us.users ?? []);
      setRooms(rm.rooms ?? []);
      setMessages(ms.messages ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load admin data');
    }
  }, [token]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleToggleRole = async (u: AdminUser) => {
    if (!token) return;
    const nextRole = u.role === 'admin' ? 'user' : 'admin';
    try {
      await apiFetch(
        `/api/v1/admin/users/${u.user_id}/role`,
        { method: 'PATCH', body: JSON.stringify({ role: nextRole }) },
        token
      );
      setNotice(`@${u.username} ROLE SET TO ${nextRole.toUpperCase()}.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Role update failed');
    }
  };

  const handleDeleteUser = async (u: AdminUser) => {
    if (!token) return;
    try {
      await apiFetch(`/api/v1/admin/users/${u.user_id}`, { method: 'DELETE' }, token);
      setNotice(`USER @${u.username} PURGED.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Delete user failed');
    }
  };

  const handleDeleteRoom = async (r: AdminRoom) => {
    if (!token) return;
    try {
      await apiFetch(`/api/v1/admin/rooms/${r.id}`, { method: 'DELETE' }, token);
      setNotice(`CHANNEL #${r.name} DELETED.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Delete room failed');
    }
  };

  const handleSweep = async () => {
    if (!token) return;
    try {
      const res = await apiFetch<{ archived: number; deleted_empty: number }>(
        '/api/v1/admin/rooms/sweep',
        { method: 'POST' },
        token
      );
      setNotice(`SWEEP COMPLETE: ${res.archived} ARCHIVED, ${res.deleted_empty} EMPTY DELETED.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Sweep failed');
    }
  };

  const handleDeleteMessage = async (id: string) => {
    if (!token) return;
    try {
      await apiFetch(`/api/v1/admin/messages/${id}`, { method: 'DELETE' }, token);
      setNotice('MESSAGE DELETED.');
      setMessages((prev) => prev.filter((m) => m.id !== id));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Delete message failed');
    }
  };

  return (
    <div className="flex min-h-screen flex-col bg-[var(--bg-app)] p-4 text-[var(--text-primary)]">
      <div className="flex flex-1 flex-col rounded-[var(--radius-app)] bg-[var(--bg-surface)] p-6 shadow-[var(--shadow-box)]">
        <header className="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3 text-xs tracking-wider uppercase">
          <div className="flex items-center gap-4">
            <span className="text-base font-bold normal-case">Admin Control Center · @{username}</span>
            <Link
              to="/chat"
              className="btn btn-sm btn-secondary"
            >
              ← Back to chat
            </Link>
          </div>
          <button
            type="button"
            onClick={() => void loadAll()}
            className="btn btn-sm btn-secondary"
          >
            Refresh
          </button>
        </header>

        {error && (
          <div className="mb-3 rounded-[var(--radius-btn)] border border-[var(--border-primary)] bg-[var(--bg-hover)] px-3 py-2 text-xs text-[var(--text-error)]">
            {error}
          </div>
        )}
        {notice && (
          <div className="mb-3 rounded-[var(--radius-btn)] border border-[var(--border-primary)] bg-[var(--bg-badge)] px-3 py-2 text-xs text-[var(--accent)]">
            {notice}
          </div>
        )}

        <div className="mb-4 flex gap-2">
          {(['OVERVIEW', 'USERS', 'ROOMS', 'MESSAGES'] as const).map((t) => (
            <button
              key={t}
              type="button"
              onClick={() => setTab(t)}
              className={`btn btn-sm ${tab === t ? 'btn-primary' : 'btn-secondary'}`}
            >
              {t}
            </button>
          ))}
        </div>

        <main className="flex-1 overflow-y-auto">
          {tab === 'OVERVIEW' && overview && (
            <div className="space-y-6">
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
                {[
                  ['TOTAL USERS', overview.stats.total_users],
                  ['ONLINE NOW', overview.online_users],
                  ['ACTIVE ROOMS', overview.stats.active_rooms],
                  ['ARCHIVED ROOMS', overview.stats.archived_rooms],
                  ['DM THREADS', overview.stats.total_dms],
                  ['TOTAL MESSAGES', overview.stats.total_messages],
                  ['CONTACTS', overview.stats.total_contacts],
                ].map(([label, val]) => (
                  <div
                    key={String(label)}
                    className="rounded-[var(--radius-app)] border border-[var(--border-subtle)] bg-[var(--bg-input)] p-4"
                  >
                    <div className="text-[10px] tracking-widest uppercase text-[var(--text-muted)]">
                      {label}
                    </div>
                    <div className="mt-1 text-2xl font-bold">{val}</div>
                  </div>
                ))}
              </div>

              <div className="flex flex-wrap items-center gap-3 border-t border-[var(--border-subtle)] pt-4">
                <button
                  type="button"
                  onClick={() => void handleSweep()}
                  className="rounded-[var(--radius-app)] bg-[var(--accent)] px-4 py-2 text-xs font-bold tracking-widest uppercase text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                >
                  RUN ROOM LIFECYCLE SWEEP
                </button>
                <span className="text-xs text-[var(--text-muted)]">
                  Prunes 24h empty rooms &amp; archives 90d idle rooms immediately.
                </span>
              </div>
            </div>
          )}

          {tab === 'USERS' && (
            <div className="space-y-2">
              {users.map((u) => (
                <div
                  key={u.user_id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-app)] border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-2 text-xs tracking-wider uppercase"
                >
                  <div className="min-w-0">
                    <span className="font-bold">@{u.username}</span>
                    <span className="ml-2 text-[var(--text-muted)]">({u.display_name})</span>
                    <span className="ml-2 border border-[var(--border-subtle)] px-1.5 py-0.5 text-[10px]">
                      {u.role}
                    </span>
                  </div>
                  {u.user_id !== selfId && (
                    <div className="flex gap-2">
                      <button
                        type="button"
                        onClick={() => void handleToggleRole(u)}
                        className="rounded-[var(--radius-app)] border border-[var(--border-primary)] px-2.5 py-1 text-[10px] font-bold hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]"
                      >
                        {u.role === 'admin' ? 'DEMOTE' : 'MAKE ADMIN'}
                      </button>
                      <button
                        type="button"
                        onClick={() => void handleDeleteUser(u)}
                        className="rounded-[var(--radius-app)] border border-[var(--border-subtle)] px-2.5 py-1 text-[10px] hover:bg-[var(--bg-hover)]"
                      >
                        PURGE
                      </button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}

          {tab === 'ROOMS' && (
            <div className="space-y-2">
              {rooms.map((r) => (
                <div
                  key={r.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-app)] border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-2 text-xs tracking-wider uppercase"
                >
                  <div className="min-w-0">
                    <span className="font-bold">#{r.name}</span>
                    <span className="ml-2 text-[10px] text-[var(--text-muted)]">
                      BY @{r.creator_name} · {r.member_count} MEMBERS · {r.message_count} MSGS
                      {r.is_dm ? ' · [DM]' : ''}
                      {r.is_private ? ' · [PRIVATE]' : ''}
                      {r.archived_at ? ' · [ARCHIVED]' : ''}
                    </span>
                  </div>
                  {r.id !== 'global' && (
                    <button
                      type="button"
                      onClick={() => void handleDeleteRoom(r)}
                      className="rounded-[var(--radius-app)] border border-[var(--border-primary)] px-2.5 py-1 text-[10px] font-bold hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]"
                    >
                      DELETE
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}

          {tab === 'MESSAGES' && (
            <div className="space-y-2">
              {messages.map((m) => (
                <div
                  key={m.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-app)] border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-2 text-xs"
                >
                  <div className="min-w-0 flex-1">
                    <span className="font-bold uppercase">
                      #{m.room_name} · @{m.sender_name}:
                    </span>{' '}
                    <span className="text-[var(--text-body)]">{m.content}</span>
                  </div>
                  <button
                    type="button"
                    onClick={() => void handleDeleteMessage(m.id)}
                    className="rounded-[var(--radius-app)] border border-[var(--border-subtle)] px-2.5 py-1 text-[10px] uppercase hover:bg-[var(--bg-hover)]"
                  >
                    DELETE
                  </button>
                </div>
              ))}
            </div>
          )}
        </main>
      </div>
    </div>
  );
}

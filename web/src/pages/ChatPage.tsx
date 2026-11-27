import { useEffect, useState } from 'react';
import { ChatHeader } from '../components/ChatHeader';
import { ConversationList } from '../components/ConversationList';
import { ContactsPanel } from '../components/ContactsPanel';
import { AccountPanel } from '../components/AccountPanel';
import { CreateRoomDialog } from '../components/CreateRoomDialog';
import { IconRail, type NavView } from '../components/IconRail';
import { InviteDialog } from '../components/InviteDialog';
import { JoinRoomDialog } from '../components/JoinRoomDialog';
import { LoungesPanel } from '../components/LoungesPanel';
import { MessageInput } from '../components/MessageInput';
import { MessageList } from '../components/MessageList';
import { NotificationToast } from '../components/NotificationToast';
import { RoomInfoPanel } from '../components/RoomInfoPanel';
import { RoomList } from '../components/RoomList';
import { TablesPanel } from '../components/TablesPanel';
import { UserProfileDialog } from '../components/UserProfileDialog';
import { useWebSocket } from '../hooks/useWebSocket';
import type { RoomDTO } from '../lib/api';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

export function ChatPage() {
  const [activeNav, setActiveNav] = useState<NavView>('chats');
  const [showInfo, setShowInfo] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [unlockRoom, setUnlockRoom] = useState<RoomDTO | null>(null);
  const [inviteRoom, setInviteRoom] = useState<RoomDTO | null>(null);
  const [inspectUserId, setInspectUserId] = useState<string | null>(null);

  const token = useAuthStore((s) => s.accessToken);
  const fetchMe = useAuthStore((s) => s.fetchMe);
  const logout = useAuthStore((s) => s.logout);

  const rooms = useRoomStore((s) => s.rooms);
  const tables = useRoomStore((s) => s.tables);
  const dms = useRoomStore((s) => s.dms);
  const activeRoomId = useRoomStore((s) => s.activeRoomId);
  const invites = useRoomStore((s) => s.invites);
  const fetchRooms = useRoomStore((s) => s.fetchRooms);
  const fetchLounges = useRoomStore((s) => s.fetchLounges);
  const fetchTables = useRoomStore((s) => s.fetchTables);
  const fetchDMs = useRoomStore((s) => s.fetchDMs);
  const fetchContacts = useRoomStore((s) => s.fetchContacts);
  const fetchOnlineUsers = useRoomStore((s) => s.fetchOnlineUsers);
  const fetchInvites = useRoomStore((s) => s.fetchInvites);
  const acceptInvite = useRoomStore((s) => s.acceptInvite);
  const declineInvite = useRoomStore((s) => s.declineInvite);
  const setActiveRoom = useRoomStore((s) => s.setActiveRoom);

  const activeRoom =
    rooms.find((r) => r.id === activeRoomId) ??
    tables.find((t) => t.id === activeRoomId);
  const activeDM = dms.find((d) => d.room_id === activeRoomId);

  const { status, lastError, sendMessage } = useWebSocket(token);

  useEffect(() => {
    if (!token) return;
    void fetchMe(token);
    void fetchRooms(token);
    void fetchLounges(token);
    void fetchTables(token);
    void fetchDMs(token);
    void fetchContacts(token);
    void fetchOnlineUsers(token);
    void fetchInvites(token);

    const timer = window.setInterval(() => {
      void fetchOnlineUsers(token);
      void fetchRooms(token);
      void fetchLounges(token);
      void fetchTables(token);
      void fetchInvites(token);
      void fetchContacts(token);
      void fetchDMs(token);
    }, 5000);
    return () => window.clearInterval(timer);
  }, [token, fetchMe, fetchRooms, fetchLounges, fetchTables, fetchDMs, fetchContacts, fetchOnlineUsers, fetchInvites]);

  const handleLogout = () => {
    setActiveRoom(null);
    logout();
  };

  // Render the left panel content based on active nav
  const renderLeftPanel = () => {
    switch (activeNav) {
      case 'chats':
        return <ConversationList />;

      case 'lounges':
        return (
          <aside className="conv-list" style={{ padding: 0 }}>
            <LoungesPanel onJoinedLounge={() => setActiveNav('chats')} />
          </aside>
        );

      case 'tables':
        return (
          <aside className="conv-list" style={{ padding: 0 }}>
            <TablesPanel onJoinedTable={() => setActiveNav('chats')} />
          </aside>
        );

      case 'friends':
        return (
          <aside className="conv-list" style={{ padding: 0 }}>
            <ContactsPanel
              onOpenedDM={() => setActiveNav('chats')}
            />
          </aside>
        );

      case 'rooms':
        return (
          <aside className="conv-list" style={{ padding: '16px' }}>
            <RoomList
              onOpenCreate={() => setCreateOpen(true)}
              onUnlockPrivateRoom={(room) => setUnlockRoom(room)}
            />
          </aside>
        );

      case 'profile':
        return (
          <aside className="conv-list" style={{ padding: 0 }}>
            <AccountPanel />
          </aside>
        );

      default:
        return <ConversationList />;
    }
  };

  return (
    <div className="app-shell">
      {/* Icon Rail */}
      <IconRail
        activeNav={activeNav}
        onNavChange={setActiveNav}
        onLogout={handleLogout}
      />

      {/* Main Content Card */}
      <main className="app-content">
        {/* Left Panel */}
        {renderLeftPanel()}

        {/* Chat Area */}
        <section className="chat-area">
          {/* Invite Notification Bar */}
          {invites.length > 0 && token && (
            <div style={{
              padding: '8px 20px',
              borderBottom: '1px solid var(--border-subtle)',
              display: 'flex',
              flexDirection: 'column',
              gap: '6px',
            }}>
              {invites.map((inv) => (
                <div
                  key={inv.ID}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: '8px',
                    padding: '8px 12px',
                    borderRadius: 'var(--radius-btn)',
                    background: 'var(--accent-light)',
                    fontSize: '13px',
                  }}
                >
                  <span>
                    <strong>@{inv.InviterName}</strong> invited you to <strong>#{inv.RoomName}</strong>
                  </span>
                  <div style={{ display: 'flex', gap: '6px' }}>
                    <button
                      type="button"
                      className="btn btn-sm btn-primary"
                      onClick={() => {
                        void acceptInvite(token, inv.ID).then(() => setActiveNav('chats'));
                      }}
                    >
                      Accept
                    </button>
                    <button
                      type="button"
                      className="btn btn-sm btn-secondary"
                      onClick={() => void declineInvite(token, inv.ID)}
                    >
                      Decline
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}

          {/* Connection status indicator */}
          {status !== 'open' && (
            <div style={{
              padding: '6px 20px',
              textAlign: 'center',
              fontSize: '12px',
              color: status === 'connecting' ? 'var(--accent)' : 'var(--text-error)',
              background: status === 'connecting' ? 'var(--accent-light)' : 'var(--bg-hover)',
              borderBottom: '1px solid var(--border-subtle)',
            }}>
              {status === 'connecting' ? 'Reconnecting…' : 'Disconnected'}
              {lastError && ` — ${lastError}`}
            </div>
          )}

          {/* Chat header */}
          {activeRoomId && (
            <ChatHeader
              room={activeRoom}
              dm={activeDM}
              onToggleInfo={() => setShowInfo(!showInfo)}
              onOpenInvite={(room) => setInviteRoom(room)}
            />
          )}

          {/* Messages */}
          <MessageList
            roomId={activeRoomId}
            onSelectUser={(uid) => setInspectUserId(uid)}
          />

          {/* Input */}
          <MessageInput onSendMessage={sendMessage} />
        </section>
      </main>

      {/* Right Panel (Group Info + Members Cards) */}
      {showInfo && activeRoomId && (
        <RoomInfoPanel
          room={activeRoom}
          dm={activeDM}
          onClose={() => setShowInfo(false)}
          onSelectUser={(uid) => setInspectUserId(uid)}
        />
      )}

      {/* Dialogs */}
      <CreateRoomDialog open={createOpen} onClose={() => setCreateOpen(false)} />
      <JoinRoomDialog room={unlockRoom} onClose={() => setUnlockRoom(null)} />
      <InviteDialog room={inviteRoom} onClose={() => setInviteRoom(null)} />
      <UserProfileDialog
        userId={inspectUserId}
        onClose={() => setInspectUserId(null)}
        onOpenedDM={() => setActiveNav('chats')}
      />
      <NotificationToast />
    </div>
  );
}

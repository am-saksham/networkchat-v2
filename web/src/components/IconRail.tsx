import { Link } from 'react-router-dom';
import { useAuthStore } from '../stores/authStore';
import { useRoomStore } from '../stores/roomStore';

export type NavView = 'chats' | 'lounges' | 'tables' | 'friends' | 'rooms' | 'profile';

interface Props {
  activeNav: NavView;
  onNavChange: (nav: NavView) => void;
  onLogout: () => void;
}

/* ── Inline SVG Icons (Lucide-style, 24×24 viewBox) ──────────────────── */
const icons = {
  chat: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M21 15a2 2 0 01-2 2H7l-4 4V5a2 2 0 012-2h14a2 2 0 012 2z" />
    </svg>
  ),
  lounges: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <circle cx="12" cy="12" r="10" />
      <line x1="2" y1="12" x2="22" y2="12" />
      <path d="M12 2a15.3 15.3 0 014 10 15.3 15.3 0 01-4 10 15.3 15.3 0 01-4-10 15.3 15.3 0 014-10z" />
    </svg>
  ),
  tables: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M17 21v-2a4 4 0 00-4-4H5a4 4 0 00-4 4v2" />
      <circle cx="9" cy="7" r="4" />
      <path d="M23 21v-2a4 4 0 00-3-3.87" />
      <path d="M16 3.13a4 4 0 010 7.75" />
      <line x1="19" y1="8" x2="19" y2="14" />
      <line x1="16" y1="11" x2="22" y2="11" />
    </svg>
  ),
  friends: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M16 21v-2a4 4 0 00-4-4H6a4 4 0 00-4 4v2" />
      <circle cx="9" cy="7" r="4" />
      <path d="M22 21v-2a4 4 0 00-3-3.87" />
      <path d="M16 3.13a4 4 0 010 7.75" />
    </svg>
  ),
  rooms: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <rect x="3" y="3" width="7" height="7" rx="1" />
      <rect x="14" y="3" width="7" height="7" rx="1" />
      <rect x="3" y="14" width="7" height="7" rx="1" />
      <rect x="14" y="14" width="7" height="7" rx="1" />
    </svg>
  ),
  profile: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M20 21v-2a4 4 0 00-4-4H8a4 4 0 00-4 4v2" />
      <circle cx="12" cy="7" r="4" />
    </svg>
  ),
  admin: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
    </svg>
  ),
  logout: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4" />
      <polyline points="16 17 21 12 16 7" />
      <line x1="21" y1="12" x2="9" y2="12" />
    </svg>
  ),
};

const navItems: { id: NavView; label: string; icon: React.ReactNode }[] = [
  { id: 'chats', label: 'All chats', icon: icons.chat },
  { id: 'lounges', label: 'Lounges', icon: icons.lounges },
  { id: 'tables', label: 'Tables', icon: icons.tables },
  { id: 'friends', label: 'Friends', icon: icons.friends },
  { id: 'rooms', label: 'Rooms', icon: icons.rooms },
  { id: 'profile', label: 'Profile', icon: icons.profile },
];

export function IconRail({ activeNav, onNavChange, onLogout }: Props) {
  const role = useAuthStore((s) => s.role);
  const contacts = useRoomStore((s) => s.contacts);

  const pendingCount = contacts.filter(
    (c) => c.status === 'pending' && c.direction === 'incoming'
  ).length;

  return (
    <nav className="icon-rail">
      {/* Logo */}
      <div className="icon-rail-logo">N</div>

      {/* Main navigation */}
      <div className="icon-rail-nav">
        {navItems.map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => onNavChange(item.id)}
            className={`icon-rail-item ${activeNav === item.id ? 'active' : ''}`}
            title={item.label}
          >
            {item.icon}
            <span>{item.label}</span>
            {item.id === 'friends' && pendingCount > 0 && (
              <span className="icon-rail-badge">{pendingCount}</span>
            )}
          </button>
        ))}

        {role === 'admin' && (
          <Link to="/admin" className="icon-rail-item" title="Admin">
            {icons.admin}
            <span>Admin</span>
          </Link>
        )}
      </div>

      {/* Bottom: Logout */}
      <div className="icon-rail-bottom">
        <button
          type="button"
          onClick={onLogout}
          className="icon-rail-item"
          title="Log out"
        >
          {icons.logout}
          <span>Log out</span>
        </button>
      </div>
    </nav>
  );
}

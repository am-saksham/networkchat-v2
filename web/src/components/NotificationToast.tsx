import { useNotificationStore } from '../stores/notificationStore';

export function NotificationToast() {
  const toasts = useNotificationStore((s) => s.toasts);
  const dismissToast = useNotificationStore((s) => s.dismissToast);
  const permission = useNotificationStore((s) => s.permission);
  const requestDesktopPermission = useNotificationStore((s) => s.requestDesktopPermission);

  return (
    <div
      style={{
        position: 'fixed',
        top: 16,
        right: 16,
        zIndex: 100,
        display: 'flex',
        flexDirection: 'column',
        gap: 10,
        width: 320,
        maxWidth: 'calc(100vw - 32px)',
        pointerEvents: 'none',
      }}
    >
      {permission === 'default' && (
        <div
          style={{
            pointerEvents: 'auto',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 10,
            padding: '10px 14px',
            borderRadius: 14,
            background: 'var(--bg-surface)',
            border: '1px solid var(--border-primary)',
            boxShadow: '0 10px 30px rgba(0, 0, 0, 0.16)',
            fontSize: 12,
            color: 'var(--text-primary)',
          }}
        >
          <span>Enable MacBook desktop alerts?</span>
          <button
            type="button"
            onClick={() => void requestDesktopPermission()}
            className="btn btn-sm btn-primary"
          >
            Allow
          </button>
        </div>
      )}

      {toasts.map((t) => (
        <div
          key={t.id}
          role="status"
          style={{
            pointerEvents: 'auto',
            display: 'flex',
            alignItems: 'flex-start',
            gap: 12,
            padding: '12px 14px',
            borderRadius: 16,
            background: 'var(--bg-surface)',
            border: '1px solid var(--border-primary)',
            boxShadow: '0 12px 32px rgba(0, 0, 0, 0.18)',
            backdropFilter: 'blur(12px)',
          }}
        >
          <div className="conv-avatar" style={{ width: 38, height: 38, fontSize: 13 }}>
            {t.avatarUrl ? (
              <img src={t.avatarUrl} alt={t.title} />
            ) : (
              t.title.slice(0, 2).toUpperCase()
            )}
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ fontSize: 13, fontWeight: 600, color: 'var(--text-primary)' }}>
              {t.title}
            </div>
            <div style={{
              fontSize: 12,
              color: 'var(--text-muted)',
              marginTop: 2,
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
            }}>
              {t.body}
            </div>
          </div>
          <button
            type="button"
            onClick={() => dismissToast(t.id)}
            style={{
              border: 'none',
              background: 'transparent',
              color: 'var(--text-muted)',
              cursor: 'pointer',
              fontSize: 16,
              lineHeight: 1,
              padding: 0,
            }}
            aria-label="Dismiss"
          >
            ×
          </button>
        </div>
      ))}
    </div>
  );
}

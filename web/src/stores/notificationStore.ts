import { create } from 'zustand';

export interface ToastNotification {
  id: string;
  title: string;
  body: string;
  avatarUrl?: string;
  createdAt: number;
}

interface NotificationState {
  toasts: ToastNotification[];
  permission: NotificationPermission | 'unsupported';
  pushToast: (title: string, body: string, avatarUrl?: string) => void;
  dismissToast: (id: string) => void;
  requestDesktopPermission: () => Promise<void>;
  notify: (title: string, body: string, avatarUrl?: string) => void;
}

function getInitialPermission(): NotificationPermission | 'unsupported' {
  if (typeof window === 'undefined' || !('Notification' in window)) {
    return 'unsupported';
  }
  return Notification.permission;
}

export const useNotificationStore = create<NotificationState>((set, get) => ({
  toasts: [],
  permission: getInitialPermission(),

  pushToast: (title, body, avatarUrl) => {
    const id = `toast-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
    set((s) => ({
      toasts: [...s.toasts.slice(-3), { id, title, body, avatarUrl, createdAt: Date.now() }],
    }));
    window.setTimeout(() => {
      get().dismissToast(id);
    }, 5000);
  },

  dismissToast: (id) => {
    set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }));
  },

  requestDesktopPermission: async () => {
    if (typeof window === 'undefined' || !('Notification' in window)) return;
    try {
      const perm = await Notification.requestPermission();
      set({ permission: perm });
    } catch {
      // Ignore permission prompt errors
    }
  },

  notify: (title, body, avatarUrl) => {
    // Always show sleek top-right MacBook-style banner in-app
    get().pushToast(title, body, avatarUrl);

    // Also trigger native macOS Notification Center banner if granted
    if (typeof window !== 'undefined' && 'Notification' in window && Notification.permission === 'granted') {
      try {
        new Notification(title, {
          body,
          icon: avatarUrl || '/favicon.svg',
        });
      } catch {
        // Ignore OS notification errors
      }
    }
  },
}));

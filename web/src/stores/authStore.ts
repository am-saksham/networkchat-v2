import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { apiFetch } from '../lib/api';

interface LoginResponse {
  access_token: string;
  user_id: string;
  username: string;
  role?: 'user' | 'admin';
}

interface ProfileResponse {
  user_id: string;
  username: string;
  display_name: string;
  avatar_url: string;
  role?: 'user' | 'admin';
}

interface AuthState {
  accessToken: string | null;
  userId: string | null;
  username: string | null;
  displayName: string | null;
  avatarUrl: string | null;
  role: 'user' | 'admin' | null;
  login: (username: string, password: string) => Promise<void>;
  register: (username: string, displayName: string, password: string) => Promise<void>;
  fetchMe: (token: string) => Promise<void>;
  updateProfile: (token: string, displayName: string, avatarUrl: string, username?: string) => Promise<void>;
  refreshAccessToken: () => Promise<string | null>;
  logout: () => void;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      accessToken: null,
      userId: null,
      username: null,
      displayName: null,
      avatarUrl: null,
      role: null,

      login: async (username, password) => {
        const res = await fetch('/api/v1/auth/login', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ username, password }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          throw new Error(data.error || `Login failed (${res.status})`);
        }
        const loginData = data as LoginResponse;
        set({
          accessToken: loginData.access_token,
          userId: loginData.user_id,
          username: loginData.username,
          role: loginData.role ?? 'user',
        });
      },

      register: async (username, displayName, password) => {
        const res = await fetch('/api/v1/auth/register', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({
            username,
            display_name: displayName,
            password,
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          throw new Error(data.error || `Registration failed (${res.status})`);
        }
      },

      fetchMe: async (token) => {
        try {
          const profile = await apiFetch<ProfileResponse>('/api/v1/users/me', {}, token);
          set({
            userId: profile.user_id,
            username: profile.username,
            displayName: profile.display_name,
            avatarUrl: profile.avatar_url || null,
            role: profile.role ?? 'user',
          });
        } catch (err) {
          const msg = err instanceof Error ? err.message.toLowerCase() : '';
          if (msg.includes('user not found') || msg.includes('unauthorized') || msg.includes('401')) {
            set({
              accessToken: null,
              userId: null,
              username: null,
              displayName: null,
              avatarUrl: null,
              role: null,
            });
          }
          throw err;
        }
      },

      updateProfile: async (token, displayName, avatarUrl, username) => {
        const profile = await apiFetch<ProfileResponse>(
          '/api/v1/users/me',
          {
            method: 'PATCH',
            body: JSON.stringify({
              username: username?.trim() || '',
              display_name: displayName,
              avatar_url: avatarUrl,
            }),
          },
          token
        );
        set({
          username: profile.username,
          displayName: profile.display_name,
          avatarUrl: profile.avatar_url || null,
        });
      },

      refreshAccessToken: async () => {
        try {
          const res = await fetch('/api/v1/auth/refresh', {
            method: 'POST',
            credentials: 'include',
          });
          if (!res.ok) {
            set({ accessToken: null, userId: null, username: null, displayName: null, avatarUrl: null });
            return null;
          }
          const data = (await res.json()) as { access_token: string };
          set({ accessToken: data.access_token });
          return data.access_token;
        } catch {
          set({ accessToken: null, userId: null, username: null, displayName: null, avatarUrl: null });
          return null;
        }
      },

      logout: () =>
        set({
          accessToken: null,
          userId: null,
          username: null,
          displayName: null,
          avatarUrl: null,
          role: null,
        }),
    }),
    {
      name: 'networkchat-auth',
      partialize: (state) => ({
        accessToken: state.accessToken,
        userId: state.userId,
        username: state.username,
      }),
    }
  )
);

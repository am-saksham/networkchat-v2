import { create } from 'zustand';
import {
  apiFetch,
  type ContactDTO,
  type DMThreadDTO,
  type InviteDTO,
  type LoungeDTO,
  type OnlineUserDTO,
  type RoomDTO,
} from '../lib/api';
import { useNotificationStore } from './notificationStore';

interface RoomState {
  rooms: RoomDTO[];
  lounges: LoungeDTO[];
  tables: RoomDTO[];
  dms: DMThreadDTO[];
  contacts: ContactDTO[];
  activeRoomId: string | null;
  onlineUsers: OnlineUserDTO[];
  invites: InviteDTO[];
  setActiveRoom: (roomId: string | null) => void;
  fetchRooms: (token: string, query?: string) => Promise<void>;
  fetchLounges: (token: string) => Promise<void>;
  joinLounge: (token: string, topic: string) => Promise<RoomDTO>;
  fetchTables: (token: string) => Promise<void>;
  matchTable: (token: string, tags: string[]) => Promise<RoomDTO>;
  saveTable: (token: string, roomId: string) => Promise<RoomDTO>;
  createRoom: (token: string, name: string, password?: string) => Promise<RoomDTO>;
  joinRoom: (token: string, roomId: string, password?: string) => Promise<void>;
  deleteRoom: (token: string, roomId: string) => Promise<void>;
  fetchOnlineUsers: (token: string) => Promise<void>;
  fetchInvites: (token: string) => Promise<void>;
  sendInvite: (token: string, roomId: string, username: string) => Promise<void>;
  acceptInvite: (token: string, inviteId: string) => Promise<void>;
  declineInvite: (token: string, inviteId: string) => Promise<void>;
  fetchDMs: (token: string) => Promise<void>;
  openDM: (token: string, peerUserId: string) => Promise<DMThreadDTO>;
  fetchContacts: (token: string) => Promise<void>;
  sendContactRequest: (token: string, target: { user_id?: string; username?: string }) => Promise<void>;
  acceptContact: (token: string, contactId: string) => Promise<void>;
  declineContact: (token: string, contactId: string) => Promise<void>;
  removeContact: (token: string, contactId: string) => Promise<void>;
}

export const useRoomStore = create<RoomState>((set, get) => ({
  rooms: [],
  lounges: [],
  tables: [],
  dms: [],
  contacts: [],
  activeRoomId: null,
  onlineUsers: [],
  invites: [],

  setActiveRoom: (roomId) => set({ activeRoomId: roomId }),

  fetchRooms: async (token, query = '') => {
    const qs = query.trim() ? `?q=${encodeURIComponent(query.trim())}` : '';
    const data = await apiFetch<{ rooms: RoomDTO[] }>(`/api/v1/rooms${qs}`, {}, token);
    const rooms = data.rooms ?? [];
    set((state) => {
      const currentValid =
        state.activeRoomId &&
        (rooms.some((r) => r.id === state.activeRoomId && (!r.is_private || r.is_member)) ||
          state.dms.some((d) => d.room_id === state.activeRoomId));
      if (currentValid) {
        return { rooms };
      }
      // Prefer #general lounge, then Global, otherwise first public or already-joined room.
      const defaultRoom =
        rooms.find((r) => r.id === 'lounge:general') ??
        rooms.find((r) => r.id === 'global' || r.name === 'Global') ??
        rooms.find((r) => !r.is_private || r.is_member) ??
        null;
      return {
        rooms,
        activeRoomId: defaultRoom ? defaultRoom.id : null,
      };
    });
  },

  fetchLounges: async (token) => {
    const data = await apiFetch<{ lounges: LoungeDTO[] }>('/api/v1/lounges', {}, token);
    set({ lounges: data.lounges ?? [] });
  },

  joinLounge: async (token, topic) => {
    const data = await apiFetch<{ room: RoomDTO; slow_mode: boolean }>(
      `/api/v1/lounges/${encodeURIComponent(topic)}/join`,
      { method: 'POST' },
      token
    );
    const joined = { ...data.room, is_member: true };
    const exists = get().rooms.some((r) => r.id === joined.id);
    set({
      rooms: exists
        ? get().rooms.map((r) => (r.id === joined.id ? joined : r))
        : [joined, ...get().rooms],
      activeRoomId: joined.id,
    });
    return joined;
  },

  fetchTables: async (token) => {
    const data = await apiFetch<{ tables: RoomDTO[] }>('/api/v1/tables', {}, token);
    set({ tables: data.tables ?? [] });
  },

  matchTable: async (token, tags) => {
    const data = await apiFetch<{ table: RoomDTO }>(
      '/api/v1/tables/match',
      { method: 'POST', body: JSON.stringify({ tags }) },
      token
    );
    const table = { ...data.table, is_member: true };
    set({
      tables: [table, ...get().tables.filter((t) => t.id !== table.id)],
      rooms: [table, ...get().rooms.filter((r) => r.id !== table.id)],
      activeRoomId: table.id,
    });
    return table;
  },

  saveTable: async (token, roomId) => {
    const data = await apiFetch<{ room: RoomDTO }>(
      `/api/v1/tables/${encodeURIComponent(roomId)}/save`,
      { method: 'POST' },
      token
    );
    const saved = { ...data.room, is_member: true };
    set({
      tables: get().tables.filter((t) => t.id !== roomId),
      rooms: get().rooms.some((r) => r.id === roomId)
        ? get().rooms.map((r) => (r.id === roomId ? saved : r))
        : [saved, ...get().rooms],
    });
    return saved;
  },

  createRoom: async (token, name, password = '') => {
    const created = await apiFetch<{
      room_id: string;
      name: string;
      admin_id?: string;
      is_private: boolean;
      max_members: number;
      created_at: string;
    }>(
      '/api/v1/rooms',
      {
        method: 'POST',
        body: JSON.stringify({ name, password }),
      },
      token
    );

    const room: RoomDTO = {
      id: created.room_id,
      name: created.name,
      admin_id: created.admin_id,
      is_private: created.is_private,
      is_member: true,
      max_members: created.max_members,
      created_at: created.created_at,
    };

    set({
      rooms: [...get().rooms, room],
      activeRoomId: room.id,
    });
    return room;
  },

  joinRoom: async (token, roomId, password = '') => {
    await apiFetch(
      `/api/v1/rooms/${roomId}/join`,
      {
        method: 'POST',
        body: JSON.stringify({ password }),
      },
      token
    );
    set({
      rooms: get().rooms.map((r) => (r.id === roomId ? { ...r, is_member: true } : r)),
      activeRoomId: roomId,
    });
  },

  deleteRoom: async (token, roomId) => {
    await apiFetch(`/api/v1/rooms/${roomId}`, { method: 'DELETE' }, token);
    const remaining = get().rooms.filter((r) => r.id !== roomId);
    const current = get().activeRoomId;
    const nextActive =
      current === roomId
        ? remaining.find((r) => r.id === 'global' || r.name === 'Global')?.id ??
          remaining.find((r) => !r.is_private || r.is_member)?.id ??
          null
        : current;
    set({ rooms: remaining, activeRoomId: nextActive });
  },

  fetchOnlineUsers: async (token) => {
    const data = await apiFetch<{ users: OnlineUserDTO[] }>('/api/v1/users/online', {}, token);
    set({ onlineUsers: data.users ?? [] });
  },

  fetchInvites: async (token) => {
    const prevIds = new Set(get().invites.map((i) => i.ID));
    const hadLoaded = get().invites.length > 0;
    const data = await apiFetch<{ invites: InviteDTO[] }>('/api/v1/invites', {}, token);
    const next = data.invites ?? [];
    if (hadLoaded || prevIds.size > 0) {
      for (const inv of next) {
        if (!prevIds.has(inv.ID)) {
          useNotificationStore.getState().notify(
            `Room invite from @${inv.InviterName}`,
            `Invited you to #${inv.RoomName}`
          );
        }
      }
    }
    set({ invites: next });
  },

  sendInvite: async (token, roomId, username) => {
    await apiFetch(
      `/api/v1/rooms/${roomId}/invite`,
      {
        method: 'POST',
        body: JSON.stringify({ username }),
      },
      token
    );
  },

  acceptInvite: async (token, inviteId) => {
    const res = await apiFetch<{ accepted: boolean; room_id: string }>(
      `/api/v1/invites/${inviteId}/accept`,
      { method: 'POST' },
      token
    );
    set({ invites: get().invites.filter((i) => i.ID !== inviteId) });
    await get().fetchRooms(token);
    set({ activeRoomId: res.room_id });
  },

  declineInvite: async (token, inviteId) => {
    await apiFetch(`/api/v1/invites/${inviteId}/decline`, { method: 'POST' }, token);
    set({ invites: get().invites.filter((i) => i.ID !== inviteId) });
  },

  fetchDMs: async (token) => {
    const data = await apiFetch<{ dms: DMThreadDTO[] }>('/api/v1/dms', {}, token);
    set({ dms: data.dms ?? [] });
  },

  openDM: async (token, peerUserId) => {
    const thread = await apiFetch<DMThreadDTO>(
      '/api/v1/dms',
      {
        method: 'POST',
        body: JSON.stringify({ user_id: peerUserId }),
      },
      token
    );
    const existing = get().dms.filter((d) => d.room_id !== thread.room_id);
    set({
      dms: [thread, ...existing],
      activeRoomId: thread.room_id,
    });
    return thread;
  },

  fetchContacts: async (token) => {
    const prevIncoming = new Set(
      get().contacts
        .filter((c) => c.status === 'pending' && c.direction === 'incoming')
        .map((c) => c.id)
    );
    const hadContacts = get().contacts.length > 0;
    const data = await apiFetch<{ contacts: ContactDTO[] }>('/api/v1/contacts', {}, token);
    const next = data.contacts ?? [];
    if (hadContacts) {
      for (const c of next) {
        if (c.status === 'pending' && c.direction === 'incoming' && !prevIncoming.has(c.id)) {
          useNotificationStore.getState().notify(
            `Friend request from @${c.peer_username}`,
            c.peer_display_name || 'Wants to connect with you',
            c.peer_avatar_url
          );
        }
      }
    }
    set({ contacts: next });
  },

  sendContactRequest: async (token, target) => {
    await apiFetch(
      '/api/v1/contacts/request',
      {
        method: 'POST',
        body: JSON.stringify(target),
      },
      token
    );
    await get().fetchContacts(token);
  },

  acceptContact: async (token, contactId) => {
    await apiFetch(`/api/v1/contacts/${contactId}/accept`, { method: 'POST' }, token);
    await get().fetchContacts(token);
  },

  declineContact: async (token, contactId) => {
    await apiFetch(`/api/v1/contacts/${contactId}/decline`, { method: 'POST' }, token);
    set({ contacts: get().contacts.filter((c) => c.id !== contactId) });
  },

  removeContact: async (token, contactId) => {
    await apiFetch(`/api/v1/contacts/${contactId}`, { method: 'DELETE' }, token);
    set({ contacts: get().contacts.filter((c) => c.id !== contactId) });
  },
}));

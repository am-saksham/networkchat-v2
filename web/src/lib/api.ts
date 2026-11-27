import { useAuthStore } from '../stores/authStore';

export interface RoomDTO {
  id: string;
  name: string;
  admin_id?: string;
  is_private: boolean;
  is_member: boolean;
  is_table?: boolean;
  table_tags?: string[];
  icebreaker?: string;
  expires_at?: string;
  max_members: number;
  created_at: string;
}

export interface MessageDTO {
  ID: string;
  RoomID: string;
  SenderID: string;
  SenderName: string;
  Content: string;
  Type: number;
  CreatedAt: string;
}

export interface OnlineUserDTO {
  user_id: string;
  username: string;
  gateway: string;
  room_ids?: string[];
  status: string;
}

export interface InviteDTO {
  ID: string;
  RoomID: string;
  RoomName: string;
  InviterID: string;
  InviterName: string;
  InviteeID: string;
  Status: string;
  CreatedAt: string;
}

export interface ContactDTO {
  id: string;
  requester_id: string;
  requester_name: string;
  addressee_id: string;
  addressee_name: string;
  peer_id: string;
  peer_username: string;
  peer_display_name: string;
  peer_avatar_url?: string;
  status: 'pending' | 'accepted' | 'declined';
  direction: 'incoming' | 'outgoing';
  created_at: string;
}

export interface DMThreadDTO {
  room_id: string;
  peer_id: string;
  peer_username: string;
  peer_display_name: string;
  peer_avatar_url: string;
  last_activity_at: string;
}

export interface LoungeDTO {
  slug: string;
  name: string;
  description: string;
  room_id: string;
  online_count: number;
  capacity: number;
  slow_mode: boolean;
}

export async function apiFetch<T>(
  path: string,
  options: RequestInit = {},
  token?: string | null
): Promise<T> {
  const doFetch = async (bearer?: string | null) => {
    const headers = new Headers(options.headers);
    if (options.body && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    if (bearer) {
      headers.set('Authorization', `Bearer ${bearer}`);
    }
    return fetch(path, {
      ...options,
      headers,
      credentials: 'include',
    });
  };

  let res = await doFetch(token);

  if (res.status === 401 && token) {
    const newToken = await useAuthStore.getState().refreshAccessToken();
    if (newToken) {
      res = await doFetch(newToken);
    }
  }

  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || `Request failed (${res.status})`);
  }
  return body as T;
}

import { create } from 'zustand';
import { apiFetch, type MessageDTO } from '../lib/api';
import { getRoomMessages, saveMessages } from '../lib/localHistory';
import { ChatMessage_MessageType } from '../proto/chat_pb';
import { useAuthStore } from './authStore';
import { useNotificationStore } from './notificationStore';
import { useRoomStore } from './roomStore';

export interface ChatItem {
  id: string;
  clientMsgId?: string;
  roomId: string;
  senderId: string;
  senderName: string;
  content: string;
  timestampMs: number;
  isSystem?: boolean;
  pending?: boolean;
}

export function isEphemeralLounge(roomId: string): boolean {
  return roomId.startsWith('lounge:') || roomId === 'global';
}

interface ChatState {
  messagesByRoom: Record<string, ChatItem[]>;
  loadedRooms: Record<string, boolean>;
  slowModeByRoom: Record<string, boolean>;
  loadHistory: (token: string, roomId: string) => Promise<void>;
  addOptimistic: (item: ChatItem) => void;
  receiveMessage: (item: ChatItem) => void;
  ackMessage: (clientMsgId: string, serverMsgId: string, timestampMs: number) => void;
  addSystemEvent: (roomId: string, text: string) => void;
}

function mergeByID(local: ChatItem[], remote: ChatItem[]): ChatItem[] {
  const map = new Map<string, ChatItem>();
  for (const m of local) map.set(m.id, m);
  for (const m of remote) map.set(m.id, m);
  return Array.from(map.values()).sort((a, b) => a.timestampMs - b.timestampMs);
}

function sendDeliveryAck(token: string, roomId: string, messageIds: string[]) {
  if (!token || messageIds.length === 0) return;
  void apiFetch(
    `/api/v1/rooms/${roomId}/ack`,
    { method: 'POST', body: JSON.stringify({ message_ids: messageIds }) },
    token
  ).catch(() => {});
}

export const useChatStore = create<ChatState>((set, get) => ({
  messagesByRoom: {},
  loadedRooms: {},
  slowModeByRoom: {},

  loadHistory: async (token, roomId) => {
    if (get().loadedRooms[roomId]) return;

    const ephemeral = isEphemeralLounge(roomId);

    // 1. For DMs & private rooms, load on-device history from IndexedDB immediately.
    const localItems = ephemeral ? [] : await getRoomMessages(roomId);
    if (localItems.length > 0) {
      set((state) => ({
        messagesByRoom: {
          ...state.messagesByRoom,
          [roomId]: mergeByID(localItems, state.messagesByRoom[roomId] ?? []),
        },
      }));
    }

    // 2. Fetch messages from server (Valkey 50-msg ring-buffer for lounges, PostgreSQL pending queue for DMs/private).
    const data = await apiFetch<{ messages: MessageDTO[]; slow_mode?: boolean }>(
      `/api/v1/rooms/${roomId}/messages?limit=50`,
      {},
      token
    );
    const remoteItems: ChatItem[] = (data.messages ?? [])
      .map((m) => ({
        id: m.ID,
        roomId: m.RoomID,
        senderId: m.SenderID,
        senderName: m.SenderName || m.SenderID.slice(0, 8),
        content: m.Content,
        timestampMs: new Date(m.CreatedAt).getTime(),
        isSystem: m.Type === ChatMessage_MessageType.SYSTEM,
      }))
      .reverse();

    if (!ephemeral && remoteItems.length > 0) {
      await saveMessages(remoteItems);
      const selfId = useAuthStore.getState().userId;
      const toAck = remoteItems.filter((m) => m.senderId !== selfId).map((m) => m.id);
      sendDeliveryAck(token, roomId, toAck);
    }

    set((state) => ({
      messagesByRoom: {
        ...state.messagesByRoom,
        [roomId]: mergeByID(localItems, mergeByID(state.messagesByRoom[roomId] ?? [], remoteItems)),
      },
      loadedRooms: { ...state.loadedRooms, [roomId]: true },
      slowModeByRoom: { ...state.slowModeByRoom, [roomId]: Boolean(data.slow_mode) },
    }));
  },

  addOptimistic: (item) => {
    set((state) => {
      const existing = state.messagesByRoom[item.roomId] ?? [];
      return {
        messagesByRoom: {
          ...state.messagesByRoom,
          [item.roomId]: [...existing, item],
        },
      };
    });
  },

  receiveMessage: (item) => {
    const ephemeral = isEphemeralLounge(item.roomId);
    const auth = useAuthStore.getState();
    const isFromOther = Boolean(item.senderId && item.senderId !== auth.userId && !item.isSystem);
    if (!ephemeral) {
      void saveMessages([item]);
      if (auth.accessToken && isFromOther) {
        sendDeliveryAck(auth.accessToken, item.roomId, [item.id]);
      }
    }

    if (isFromOther) {
      const roomState = useRoomStore.getState();
      const isInactive =
        (typeof document !== 'undefined' && document.hidden) ||
        roomState.activeRoomId !== item.roomId;
      if (isInactive) {
        const dm = roomState.dms.find((d) => d.room_id === item.roomId);
        const contact = roomState.contacts.find((c) => c.peer_id === item.senderId);
        useNotificationStore.getState().notify(
          dm ? `@${dm.peer_username}` : `@${item.senderName}`,
          item.content,
          dm?.peer_avatar_url || contact?.peer_avatar_url
        );
      }
    }

    set((state) => {
      const existing = state.messagesByRoom[item.roomId] ?? [];
      if (existing.some((m) => m.id === item.id)) {
        return state;
      }
      return {
        messagesByRoom: {
          ...state.messagesByRoom,
          [item.roomId]: [...existing, item],
        },
      };
    });
  },

  ackMessage: (clientMsgId, serverMsgId, timestampMs) => {
    const updatedToSave: ChatItem[] = [];
    set((state) => {
      const next: Record<string, ChatItem[]> = {};
      for (const [roomId, list] of Object.entries(state.messagesByRoom)) {
        next[roomId] = list.map((m) => {
          if (m.clientMsgId === clientMsgId) {
            const settled = { ...m, id: serverMsgId, timestampMs, pending: false };
            if (!isEphemeralLounge(roomId)) {
              updatedToSave.push(settled);
            }
            return settled;
          }
          return m;
        });
      }
      return { messagesByRoom: next };
    });
    if (updatedToSave.length > 0) {
      void saveMessages(updatedToSave);
    }
  },

  addSystemEvent: (roomId, text) => {
    set((state) => {
      const existing = state.messagesByRoom[roomId] ?? [];
      return {
        messagesByRoom: {
          ...state.messagesByRoom,
          [roomId]: [
            ...existing,
            {
              id: `sys-${Date.now()}-${Math.random()}`,
              roomId,
              senderId: 'system',
              senderName: 'system',
              content: text,
              timestampMs: Date.now(),
              isSystem: true,
            },
          ],
        },
      };
    });
  },
}));

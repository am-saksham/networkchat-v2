import { useCallback, useEffect, useRef, useState } from 'react';
import {
  buildHeartbeatFrame,
  buildJoinRoomFrame,
  buildLeaveRoomFrame,
  buildSendMessageFrame,
  decodeServerEnvelope,
} from '../lib/codec';
import { RoomEvent_EventType } from '../proto/chat_pb';
import { useAuthStore } from '../stores/authStore';
import { useChatStore } from '../stores/chatStore';
import { useRoomStore } from '../stores/roomStore';

export type WSStatus = 'connecting' | 'open' | 'closed';

export function useWebSocket(token: string | null) {
  const [status, setStatus] = useState<WSStatus>('closed');
  const [lastError, setLastError] = useState<string | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const retriesRef = useRef(0);
  const timerRef = useRef<number | null>(null);

  const receiveMessage = useChatStore((s) => s.receiveMessage);
  const ackMessage = useChatStore((s) => s.ackMessage);
  const addSystemEvent = useChatStore((s) => s.addSystemEvent);
  const activeRoomId = useRoomStore((s) => s.activeRoomId);
  const dms = useRoomStore((s) => s.dms);

  const connect = useCallback(() => {
    if (!token) return;
    setStatus('connecting');

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(`${proto}//${window.location.host}/ws/connect?token=${encodeURIComponent(token)}`);
    ws.binaryType = 'arraybuffer';
    let disposed = false;
    let opened = false;

    ws.onopen = () => {
      if (disposed) {
        ws.close();
        return;
      }
      opened = true;
      setStatus('open');
      setLastError(null);
      retriesRef.current = 0;

      const roomState = useRoomStore.getState();
      if (roomState.activeRoomId) {
        ws.send(buildJoinRoomFrame(roomState.activeRoomId));
      }
      // Auto-join all DM rooms so incoming DMs arrive live and trigger notifications.
      for (const dm of roomState.dms) {
        if (dm.room_id !== roomState.activeRoomId) {
          ws.send(buildJoinRoomFrame(dm.room_id));
        }
      }
    };

    ws.onmessage = (event) => {
      if (disposed || !(event.data instanceof ArrayBuffer)) return;
      const env = decodeServerEnvelope(event.data);

      switch (env.payload.case) {
        case 'message': {
          const m = env.payload.value;
          receiveMessage({
            id: m.messageId,
            roomId: m.roomId,
            senderId: m.senderId,
            senderName: m.senderName,
            content: m.content,
            timestampMs: Number(m.timestampMs),
          });
          break;
        }
        case 'ack': {
          const a = env.payload.value;
          ackMessage(a.clientMsgId, a.messageId, Number(a.timestampMs));
          break;
        }
        case 'roomEvent': {
          const e = env.payload.value;
          const roomState = useRoomStore.getState();
          if (e.roomId === '__sync__') {
            switch (e.username) {
              case 'contacts_changed':
                void roomState.fetchContacts(token);
                break;
              case 'invites_changed':
                void roomState.fetchInvites(token);
                break;
              case 'dms_changed':
                void roomState.fetchDMs(token);
                break;
              case 'rooms_changed':
                void roomState.fetchRooms(token);
                break;
              case 'profile_changed':
                void roomState.fetchContacts(token);
                void roomState.fetchDMs(token);
                break;
            }
            break;
          }
          const verb =
            e.type === RoomEvent_EventType.USER_JOINED
              ? 'joined'
              : e.type === RoomEvent_EventType.USER_LEFT
                ? 'left'
                : 'updated';
          addSystemEvent(e.roomId, `${e.username} ${verb} the room (${e.memberCount} online)`);
          void roomState.fetchOnlineUsers(token);
          void roomState.fetchLounges(token);
          break;
        }
        case 'error': {
          setLastError(env.payload.value.message);
          break;
        }
      }
    };

    ws.onclose = () => {
      if (disposed) return;
      setStatus('closed');
      if (!opened && retriesRef.current >= 1) {
        void useAuthStore.getState().refreshAccessToken();
      }
      const delay = Math.min(1000 * 2 ** retriesRef.current, 30000);
      retriesRef.current += 1;
      timerRef.current = window.setTimeout(connect, delay);
    };

    wsRef.current = ws;
    return () => {
      disposed = true;
      if (ws.readyState === WebSocket.OPEN) {
        ws.close();
      }
    };
  }, [token, receiveMessage, ackMessage, addSystemEvent]);

  useEffect(() => {
    const cleanup = connect();
    const hb = window.setInterval(() => {
      if (wsRef.current?.readyState === WebSocket.OPEN) {
        wsRef.current.send(buildHeartbeatFrame());
      }
    }, 15000);

    return () => {
      window.clearInterval(hb);
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
      cleanup?.();
    };
  }, [connect]);

  // Join newly selected room and any DM threads over WebSocket
  useEffect(() => {
    if (wsRef.current?.readyState !== WebSocket.OPEN) return;
    if (activeRoomId) {
      wsRef.current.send(buildJoinRoomFrame(activeRoomId));
    }
    for (const dm of dms) {
      if (dm.room_id !== activeRoomId) {
        wsRef.current.send(buildJoinRoomFrame(dm.room_id));
      }
    }
  }, [activeRoomId, dms]);

  const sendMessage = useCallback(
    (roomId: string, content: string, clientMsgId: string) => {
      if (wsRef.current?.readyState === WebSocket.OPEN) {
        wsRef.current.send(buildSendMessageFrame(roomId, content, clientMsgId));
        return true;
      }
      return false;
    },
    []
  );

  const joinRoomWS = useCallback((roomId: string, password = '') => {
    if (wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(buildJoinRoomFrame(roomId, password));
    }
  }, []);

  const leaveRoomWS = useCallback((roomId: string) => {
    if (wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(buildLeaveRoomFrame(roomId));
    }
  }, []);

  return { status, lastError, sendMessage, joinRoomWS, leaveRoomWS };
}

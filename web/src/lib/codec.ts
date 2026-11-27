import { create, fromBinary, toBinary } from '@bufbuild/protobuf';
import {
  AuthRequestSchema,
  ClientEnvelopeSchema,
  HeartbeatSchema,
  JoinRoomSchema,
  LeaveRoomSchema,
  SendMessageSchema,
  ServerEnvelopeSchema,
  type ClientEnvelope,
  type ServerEnvelope,
} from '../proto/chat_pb';

export function encodeClientEnvelope(
  payload: ClientEnvelope['payload'],
  requestId = BigInt(Date.now())
): ArrayBuffer {
  const env = create(ClientEnvelopeSchema, {
    requestId,
    payload,
  });
  const bytes = toBinary(ClientEnvelopeSchema, env);
  return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
}

export function decodeServerEnvelope(data: ArrayBuffer): ServerEnvelope {
  return fromBinary(ServerEnvelopeSchema, new Uint8Array(data));
}

export function buildAuthFrame(token: string): ArrayBuffer {
  return encodeClientEnvelope({
    case: 'auth',
    value: create(AuthRequestSchema, { token }),
  });
}

export function buildJoinRoomFrame(roomId: string, password = ''): ArrayBuffer {
  return encodeClientEnvelope({
    case: 'joinRoom',
    value: create(JoinRoomSchema, { roomId, password }),
  });
}

export function buildLeaveRoomFrame(roomId: string): ArrayBuffer {
  return encodeClientEnvelope({
    case: 'leaveRoom',
    value: create(LeaveRoomSchema, { roomId }),
  });
}

export function buildSendMessageFrame(
  roomId: string,
  content: string,
  clientMsgId: string
): ArrayBuffer {
  return encodeClientEnvelope({
    case: 'sendMsg',
    value: create(SendMessageSchema, { roomId, content, clientMsgId }),
  });
}

export function buildHeartbeatFrame(): ArrayBuffer {
  return encodeClientEnvelope({
    case: 'heartbeat',
    value: create(HeartbeatSchema, {}),
  });
}

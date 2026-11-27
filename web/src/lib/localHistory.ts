export interface StoredChatItem {
  id: string;
  roomId: string;
  senderId: string;
  senderName: string;
  content: string;
  timestampMs: number;
  isSystem?: boolean;
}

const DB_NAME = 'networkchat-history';
const DB_VERSION = 1;
const STORE_NAME = 'messages';

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === 'undefined') {
      reject(new Error('IndexedDB unavailable'));
      return;
    }
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        const store = db.createObjectStore(STORE_NAME, { keyPath: 'id' });
        store.createIndex('by_room', ['roomId', 'timestampMs'], { unique: false });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('Failed to open IndexedDB'));
  });
}

export async function getRoomMessages(roomId: string): Promise<StoredChatItem[]> {
  try {
    const db = await openDB();
    return await new Promise((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readonly');
      const index = tx.objectStore(STORE_NAME).index('by_room');
      const range = IDBKeyRange.bound([roomId, 0], [roomId, Number.MAX_SAFE_INTEGER]);
      const req = index.getAll(range);
      req.onsuccess = () => {
        const rows = (req.result as StoredChatItem[]) ?? [];
        rows.sort((a, b) => a.timestampMs - b.timestampMs);
        resolve(rows);
      };
      req.onerror = () => reject(req.error);
    });
  } catch {
    return [];
  }
}

export async function saveMessages(items: StoredChatItem[]): Promise<void> {
  if (items.length === 0) return;
  try {
    const db = await openDB();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      const store = tx.objectStore(STORE_NAME);
      for (const item of items) {
        if (!item.id || item.id.startsWith('cli-') || item.id.startsWith('sys-')) continue;
        store.put({
          id: item.id,
          roomId: item.roomId,
          senderId: item.senderId,
          senderName: item.senderName,
          content: item.content,
          timestampMs: item.timestampMs,
          isSystem: item.isSystem,
        });
      }
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error);
    });
  } catch {
    // Best-effort local persistence
  }
}

export async function exportAllHistory(): Promise<string> {
  const db = await openDB();
  const rows = await new Promise<StoredChatItem[]>((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readonly');
    const req = tx.objectStore(STORE_NAME).getAll();
    req.onsuccess = () => resolve((req.result as StoredChatItem[]) ?? []);
    req.onerror = () => reject(req.error);
  });
  return JSON.stringify({ version: 1, exportedAt: new Date().toISOString(), messages: rows }, null, 2);
}

export async function importHistory(jsonText: string): Promise<number> {
  const parsed = JSON.parse(jsonText) as { messages?: StoredChatItem[] };
  if (!Array.isArray(parsed.messages)) {
    throw new Error('Invalid backup format');
  }
  const valid = parsed.messages.filter(
    (m) => m && typeof m.id === 'string' && typeof m.roomId === 'string' && typeof m.content === 'string'
  );
  await saveMessages(valid);
  return valid.length;
}

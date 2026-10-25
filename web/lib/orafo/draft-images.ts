/** Local image bytes, separate from text records. No upload or executable receipt. */
const DATABASE = 'orafo-editor-media-v1';
type ImageRecord = { id: string; namespace: string; data: string };
function openImages(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === 'undefined') { reject(new Error('本机图片保存不可用')); return; }
    const request = indexedDB.open(DATABASE, 1);
    request.onupgradeneeded = () => { if (!request.result.objectStoreNames.contains('images')) request.result.createObjectStore('images', { keyPath: 'id' }); };
    request.onsuccess = () => resolve(request.result); request.onerror = () => reject(new Error('本机图片保存不可用')); request.onblocked = () => reject(new Error('本机图片保存暂时受阻'));
  });
}
export async function saveDraftImage(namespace: string, data: string): Promise<string> {
  if (!namespace || !/^data:image\/(png|jpeg|webp|avif|gif);base64,[a-z\d+/=]+$/i.test(data) || data.length > 28_000_000) throw new Error('参考图片未能保存到本机，请保留原文件');
  const db = await openImages(), id = crypto.randomUUID();
  try { await new Promise<void>((resolve, reject) => { const transaction = db.transaction('images', 'readwrite'); transaction.objectStore('images').add({ id, namespace, data } satisfies ImageRecord); transaction.oncomplete = () => resolve(); transaction.onerror = () => reject(new Error('参考图片未能保存到本机，请保留原文件')); transaction.onabort = () => reject(new Error('参考图片未能保存到本机，请保留原文件')); }); return id; }
  finally { db.close(); }
}
export async function readDraftImage(namespace: string, id: string): Promise<string | null> {
  if (!namespace || !/^[a-f\d-]{36}$/i.test(id)) return null;
  const db = await openImages();
  try { return await new Promise<string | null>((resolve, reject) => { const transaction = db.transaction('images', 'readonly'), request = transaction.objectStore('images').get(id); request.onsuccess = () => { const row = request.result as ImageRecord | undefined; resolve(row?.namespace === namespace && typeof row.data === 'string' && /^data:image\/(png|jpeg|webp|avif|gif);base64,/i.test(row.data) ? row.data : null); }; request.onerror = () => reject(new Error('本机参考图片暂时无法读取')); }); }
  finally { db.close(); }
}

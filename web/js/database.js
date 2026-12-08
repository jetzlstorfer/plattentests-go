const DB_NAME = "plattentests-local";
const DB_VERSION = 1;
const CURRENT_KEY = "current";
let opening;

function openDatabase() {
  if (opening) return opening;
  opening = new Promise((resolve, reject) => {
    if (!("indexedDB" in globalThis)) {
      reject(new Error("This browser does not support offline storage."));
      return;
    }
    const request = indexedDB.open(DB_NAME, DB_VERSION);
    let settled = false;
    const timer = setTimeout(() => {
      settled = true;
      opening = undefined;
      reject(new Error("Local storage did not open in time."));
    }, 5000);
    request.onupgradeneeded = () => {
      const db = request.result;
      if (!db.objectStoreNames.contains("snapshots")) db.createObjectStore("snapshots");
      if (!db.objectStoreNames.contains("meta")) db.createObjectStore("meta");
      if (!db.objectStoreNames.contains("runs")) db.createObjectStore("runs");
    };
    request.onsuccess = () => {
      clearTimeout(timer);
      const db = request.result;
      if (settled) {
        db.close();
        return;
      }
      db.onversionchange = () => db.close();
      settled = true;
      resolve(db);
    };
    request.onerror = () => {
      clearTimeout(timer);
      settled = true;
      opening = undefined;
      reject(request.error || new Error("Could not open local storage."));
    };
    request.onblocked = () => {
      clearTimeout(timer);
      settled = true;
      opening = undefined;
      reject(new Error("Local storage is busy in another tab. Close older app tabs and retry."));
    };
  });
  return opening;
}

function transactionDone(transaction) {
  return new Promise((resolve, reject) => {
    transaction.oncomplete = resolve;
    transaction.onerror = () => reject(transaction.error || new Error("Local storage transaction failed."));
    transaction.onabort = () => reject(transaction.error || new Error("Local storage transaction was aborted."));
  });
}

export async function readLocalState() {
  const db = await openDatabase();
  const tx = db.transaction(["snapshots", "meta", "runs"], "readonly");
  const snapshotRequest = tx.objectStore("snapshots").get(CURRENT_KEY);
  const metaRequest = tx.objectStore("meta").get(CURRENT_KEY);
  const runRequest = tx.objectStore("runs").get("latest");
  const done = transactionDone(tx);
  const [snapshot, meta, run] = await Promise.all([
    new Promise((resolve, reject) => {
      snapshotRequest.onsuccess = () => resolve(snapshotRequest.result);
      snapshotRequest.onerror = () => reject(snapshotRequest.error);
    }),
    new Promise((resolve, reject) => {
      metaRequest.onsuccess = () => resolve(metaRequest.result);
      metaRequest.onerror = () => reject(metaRequest.error);
    }),
    new Promise((resolve, reject) => {
      runRequest.onsuccess = () => resolve(runRequest.result);
      runRequest.onerror = () => reject(runRequest.error);
    }),
    done
  ]);
  return { snapshot: snapshot || null, meta: meta || null, run: run || null };
}

export async function saveSnapshot(snapshot, meta) {
  const db = await openDatabase();
  const tx = db.transaction(["snapshots", "meta"], "readwrite");
  tx.objectStore("snapshots").put(snapshot, CURRENT_KEY);
  tx.objectStore("meta").put(meta, CURRENT_KEY);
  await transactionDone(tx);
}

export async function saveRun(run) {
  const db = await openDatabase();
  const tx = db.transaction("runs", "readwrite");
  tx.objectStore("runs").put(run, "latest");
  await transactionDone(tx);
}

export async function getPendingRunKey(target) {
  const db = await openDatabase();
  const tx = db.transaction("meta", "readwrite");
  const store = tx.objectStore("meta");
  const keyName = `pending-run-${target}`;
  let key;
  const request = store.get(keyName);
  request.onsuccess = () => {
    key = request.result || crypto.randomUUID();
    if (!request.result) store.put(key, keyName);
  };
  await transactionDone(tx);
  return key;
}

export async function clearPendingRunKey(target) {
  const db = await openDatabase();
  const tx = db.transaction("meta", "readwrite");
  tx.objectStore("meta").delete(`pending-run-${target}`);
  await transactionDone(tx);
}

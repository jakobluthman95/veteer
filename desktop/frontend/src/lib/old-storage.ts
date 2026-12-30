// Settings saved when Veteer was called Dogumentor. Imported first, since other
// modules read their settings as they load.
export function renamedKey(key: string): string | null {
  if (/^dgm(?=[.\-:_]|$)/.test(key)) return key.replace(/^dgm/, "vtr");
  if (key.startsWith("dogumentor")) return key.replace(/^dogumentor/, "veteer");
  return null;
}

export function moveOldStorage(storage: Storage) {
  for (const key of Object.keys(storage)) {
    const name = renamedKey(key);
    if (!name) continue;
    const value = storage.getItem(key);
    if (value !== null && storage.getItem(name) === null) storage.setItem(name, value);
    storage.removeItem(key);
  }
}

if (typeof localStorage !== "undefined") {
  try {
    moveOldStorage(localStorage);
  } catch {
    // Without storage there is nothing to move.
  }
}

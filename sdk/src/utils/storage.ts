interface Storage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

// Simple in-memory storage implementation
class MemoryStorage {
  private _data: Record<string, string> = {};
  private _length = 0;

  get length(): number {
    return this._length;
  }

  clear(): void {
    this._data = {};
    this._length = 0;
  }

  getItem(key: string): string | null {
    return this._data[key] || null;
  }

  key(index: number): string | null {
    return Object.keys(this._data)[index] || null;
  }

  removeItem(key: string): void {
    if (key in this._data) {
      delete this._data[key];
      this._length--;
    }
  }

  setItem(key: string, value: string): void {
    if (!(key in this._data)) {
      this._length++;
    }
    this._data[key] = String(value);
  }
}

// Create a storage instance
export const createStorage = (): Storage => {
  // In browser environment, try to use localStorage with fallback to sessionStorage
  if (typeof window !== 'undefined') {
    try {
      const testKey = '__test__';
      window.localStorage.setItem(testKey, testKey);
      window.localStorage.removeItem(testKey);
      return window.localStorage;
    } catch (e) {
      try {
        const testKey = '__test__';
        window.sessionStorage.setItem(testKey, testKey);
        window.sessionStorage.removeItem(testKey);
        console.warn('localStorage not available, using sessionStorage');
        return window.sessionStorage;
      } catch (e) {
        console.warn('Web Storage not available, using in-memory storage');
      }
    }
  }
  
  // Fallback to in-memory storage
  return new MemoryStorage() as unknown as Storage;
};

// Default storage instance
export const storage = createStorage();

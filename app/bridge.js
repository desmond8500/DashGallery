/* Donne à la page l'accès au disque de l'application, avec la même interface que
   File System Access API (Chrome / Edge). La page n'a donc pas de code propre à l'application. */
(() => {
  async function call(name, params = {}, body) {
    const r = await fetch('/api/' + name + (body !== undefined ? '?' + new URLSearchParams(params) : ''), {
      method: 'POST', body: body !== undefined ? body : new URLSearchParams(params),
    });
    if (r.status === 403) throw new Error('DashGallery a été relancée : fermez cette page.');
    const v = await r.json();
    if (!r.ok) throw v.name === 'TypeError' ? new TypeError(v.message) : new DOMException(v.message, v.name);
    return v;
  }
  const MIMES = {
    jpg: 'image/jpeg', jpeg: 'image/jpeg', png: 'image/png', gif: 'image/gif', webp: 'image/webp', avif: 'image/avif',
    bmp: 'image/bmp', svg: 'image/svg+xml', mp4: 'video/mp4', m4v: 'video/mp4', webm: 'video/webm', ogv: 'video/ogg',
    mov: 'video/quicktime', mkv: 'video/x-matroska', json: 'application/json',
  };
  const join = (dir, name) => dir ? dir + '/' + name : name;

  // Fichier lu à la demande : rien n'est chargé en mémoire tant que le contenu n'est pas utilisé
  class DiskFile {
    constructor(root, path, info) {
      this.name = info.name;
      this.size = info.size;
      this.lastModified = info.modified;
      this.type = MIMES[info.name.split('.').pop().toLowerCase()] || '';
      this.url = '/f/' + root + '/' + path.split('/').map(encodeURIComponent).join('/') + '?v=' + info.modified + '-' + info.size;
    }
    async read() {
      const r = await fetch(this.url);
      if (!r.ok) throw new DOMException(await r.text(), r.headers.get('X-Error') || 'NotReadableError');
      return r;
    }
    async text() { return (await this.read()).text(); }
    async arrayBuffer() { return (await this.read()).arrayBuffer(); }
    stream() {
      let reader;
      return new ReadableStream({
        start: async () => { reader = (await this.read()).body.getReader(); },
        pull: async (c) => {
          const { done, value } = await reader.read();
          if (done) c.close(); else c.enqueue(value);
        },
        cancel: () => reader && reader.cancel(),
      });
    }
  }
  const createObjectURL = URL.createObjectURL;
  URL.createObjectURL = (o) => o instanceof DiskFile ? o.url : createObjectURL.call(URL, o);

  class Handle {
    constructor(kind, root, path, name) { Object.assign(this, { kind, root, path, name }); }
    async isSameEntry(o) { return o.kind === this.kind && o.root === this.root && o.path === this.path; }
    async queryPermission() { return 'granted'; }
    async requestPermission() { await call('check', { root: this.root }); return 'granted'; }
  }

  class FileHandle extends Handle {
    constructor(root, path, name, info) {
      super('file', root, path, name);
      // Informations déjà reçues avec la liste du dossier : évite une requête par fichier à l'indexation
      Object.defineProperty(this, 'info', { value: info, writable: true, enumerable: false });
    }
    async getFile() {
      const info = this.info || await call('get', { root: this.root, path: this.path });
      this.info = null;
      return new DiskFile(this.root, this.path, info);
    }
    async createWritable() {
      const id = await call('write', { root: this.root, path: this.path });
      const send = (chunk) => call('append', { id }, chunk);
      const stream = new WritableStream({
        write: send,
        close: () => call('close', { id }, ''),
        abort: () => call('abort', { id }, ''),
      });
      stream.write = async (chunk) => {
        const w = stream.getWriter();
        try { await w.write(chunk); } finally { w.releaseLock(); }
      };
      const close = stream.close;
      stream.close = () => close.call(stream);
      return stream;
    }
    // move(nom) ou move(dossier, nom)
    async move(a, b) {
      const dir = typeof a === 'string' ? this.path.split('/').slice(0, -1).join('/') : a.path;
      const name = typeof a === 'string' ? a : b || this.name;
      const to = join(dir, name);
      await call('move', { root: this.root, path: this.path, to });
      this.path = to; this.name = name; this.info = null;
    }
  }

  class DirectoryHandle extends Handle {
    constructor(root, path, name) { super('directory', root, path, name); }
    child(e) {
      const path = join(this.path, e.name);
      return e.dir ? new DirectoryHandle(this.root, path, e.name) : new FileHandle(this.root, path, e.name, e);
    }
    async *entries() {
      for (const e of await call('list', { root: this.root, path: this.path })) yield [e.name, this.child(e)];
    }
    async get(name, dir, create) {
      if (!name || /[\\/]/.test(name)) throw new TypeError(`nom non autorisé : « ${name} ».`);
      await call('get', { root: this.root, path: join(this.path, name), dir, create: create ? 1 : 0 });
      return this.child({ name, dir });
    }
    async getDirectoryHandle(name, { create = false } = {}) { return this.get(name, 1, create); }
    async getFileHandle(name, { create = false } = {}) {
      const h = await this.get(name, 0, create);
      h.info = null;
      return h;
    }
    async removeEntry(name, { recursive = false } = {}) {
      if (!name || /[\\/]/.test(name)) throw new TypeError(`nom non autorisé : « ${name} ».`);
      await call('remove', { root: this.root, path: join(this.path, name), recursive: recursive ? 1 : 0 });
    }
  }

  window.showDirectoryPicker = async () => {
    const d = await call('pick');
    return new DirectoryHandle(d.root, '', d.name);
  };
  window.dashApp = {
    // Le stockage du navigateur ne garde que les champs d'un dossier récent, pas ses fonctions
    revive: (h) => new DirectoryHandle(h.root, h.path, h.name),
  };
  // Tient l'application ouverte tant que la page l'est (mode navigateur)
  new EventSource('/alive');
})();

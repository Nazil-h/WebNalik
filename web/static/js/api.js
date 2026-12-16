// Shared API client for Nalik
window.NalikAPI = (() => {
  async function request(path, options = {}) {
    const opts = {
      credentials: 'same-origin',
      headers: {
        ...(options.body && !(options.body instanceof FormData)
          ? { 'Content-Type': 'application/json' }
          : {}),
        ...(options.headers || {}),
      },
      ...options,
    };

    const res = await fetch(path, opts);
    let data = null;
    const contentType = res.headers.get('content-type') || '';
    if (contentType.includes('application/json')) {
      data = await res.json();
    }

    if (!res.ok) {
      const err = new Error(data?.message || 'Terjadi kesalahan pada server.');
      err.status = res.status;
      err.code = data?.error || 'unknown_error';
      throw err;
    }
    return data;
  }

  return {
    get: (path) => request(path, { method: 'GET' }),
    post: (path, body) => request(path, { method: 'POST', body: JSON.stringify(body) }),
    postForm: (path, formData) => request(path, { method: 'POST', body: formData }),
    patch: (path, body) => request(path, { method: 'PATCH', body: JSON.stringify(body) }),
    del: (path) => request(path, { method: 'DELETE' }),
  };
})();

(() => {
  const providerSelect = document.getElementById('provider-select');
  const limitInput = document.getElementById('daily-limit-input');
  const usageBadge = document.getElementById('usage-badge');
  const usageBar = document.getElementById('usage-bar');
  const tokensInEl = document.getElementById('usage-tokens-in');
  const tokensOutEl = document.getElementById('usage-tokens-out');
  const errorBox = document.getElementById('settings-error');
  const successBox = document.getElementById('settings-success');
  const saveBtn = document.getElementById('settings-save-btn');

  async function boot() {
    const user = await window.NalikShell.init('settings');
    if (!user) return;
    document.getElementById('acc-username').value = user.username || '';
    await loadSettings();
  }

  async function loadSettings() {
    errorBox.classList.add('hidden');
    try {
      const data = await window.NalikAPI.get('/api/settings');
      applyData(data);
    } catch (err) {
      errorBox.textContent = err.message;
      errorBox.classList.remove('hidden');
    }
  }

  function applyData(data) {
    const s = data.settings || { provider: 'gemini', daily_ai_limit: 100 };
    const u = data.usage_today || { calls: 0, tokens_in: 0, tokens_out: 0 };

    providerSelect.value = s.provider;
    limitInput.value = s.daily_ai_limit;

    const pct = s.daily_ai_limit > 0 ? Math.min(100, Math.round((u.calls / s.daily_ai_limit) * 100)) : 100;
    usageBadge.textContent = `${u.calls} / ${s.daily_ai_limit} panggilan`;
    usageBar.style.width = `${pct}%`;
    usageBar.className = `h-full rounded-full transition-all duration-300 ${
      u.calls >= s.daily_ai_limit ? 'bg-[#E05260]' : 'bg-[#D99B26]'
    }`;
    tokensInEl.textContent = Number(u.tokens_in || 0).toLocaleString('id-ID');
    tokensOutEl.textContent = Number(u.tokens_out || 0).toLocaleString('id-ID');
  }

  document.getElementById('settings-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    errorBox.classList.add('hidden');
    successBox.classList.add('hidden');

    const provider = providerSelect.value;
    const dailyAILimit = Number(limitInput.value);
    if (!Number.isInteger(dailyAILimit) || dailyAILimit < 1 || dailyAILimit > 10000) {
      errorBox.textContent = 'Batas harian harus berupa angka antara 1 sampai 10.000.';
      errorBox.classList.remove('hidden');
      return;
    }

    saveBtn.disabled = true;
    saveBtn.textContent = 'Menyimpan...';
    try {
      const data = await window.NalikAPI.patch('/api/settings', {
        provider,
        daily_ai_limit: dailyAILimit,
      });
      applyData(data);
      successBox.classList.remove('hidden');
    } catch (err) {
      errorBox.textContent = err.message;
      errorBox.classList.remove('hidden');
    } finally {
      saveBtn.disabled = false;
      saveBtn.textContent = 'Simpan Pengaturan';
    }
  });

  document.getElementById('account-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const accErr = document.getElementById('account-error');
    const accOk = document.getElementById('account-success');
    accErr.classList.add('hidden');
    accOk.classList.add('hidden');

    const username = document.getElementById('acc-username').value.trim();
    const currentPassword = document.getElementById('acc-current-pw').value;
    const newPassword = document.getElementById('acc-new-pw').value;

    const btn = document.getElementById('account-save-btn');
    btn.disabled = true;
    try {
      await window.NalikAPI.post('/api/settings/account', {
        username,
        current_password: currentPassword,
        new_password: newPassword,
      });
      document.getElementById('acc-current-pw').value = '';
      document.getElementById('acc-new-pw').value = '';
      accOk.classList.remove('hidden');
    } catch (err) {
      accErr.textContent = err.message;
      accErr.classList.remove('hidden');
    } finally {
      btn.disabled = false;
    }
  });

  document.getElementById('btn-clear-all-chat').addEventListener('click', async () => {
    if (!window.confirm('Yakin ingin menghapus semua riwayat chat materi?')) return;
    const btn = document.getElementById('btn-clear-all-chat');
    btn.disabled = true;
    try {
      await window.NalikAPI.del('/api/settings/chat');
      document.getElementById('clear-chat-status').classList.remove('hidden');
    } catch (err) {
      errorBox.textContent = err.message;
      errorBox.classList.remove('hidden');
    } finally {
      btn.disabled = false;
    }
  });

  boot();
})();

(() => {
  let mode = 'login';

  const tabLogin = document.getElementById('tab-login');
  const tabRegister = document.getElementById('tab-register');
  const heading = document.getElementById('form-heading');
  const subheading = document.getElementById('form-subheading');
  const passwordInput = document.getElementById('password');
  const passwordHelper = document.getElementById('password-helper');
  const submitBtn = document.getElementById('auth-submit');
  const errorBox = document.getElementById('auth-error');
  const form = document.getElementById('auth-form');

  // Redirect if already authenticated
  window.NalikAPI.get('/api/me')
    .then(() => window.location.replace('/index.html'))
    .catch(() => {});

  function setMode(nextMode) {
    mode = nextMode;
    errorBox.classList.add('hidden');
    errorBox.textContent = '';

    if (mode === 'login') {
      tabLogin.className = 'flex-1 py-2.5 rounded-lg text-sm font-semibold bg-[#222520] text-[#F2EFE9] transition-colors min-h-[44px]';
      tabRegister.className = 'flex-1 py-2.5 rounded-lg text-sm font-semibold text-[#A3A89E] hover:text-[#F2EFE9] transition-colors min-h-[44px]';
      tabLogin.setAttribute('aria-selected', 'true');
      tabRegister.setAttribute('aria-selected', 'false');
      heading.textContent = 'Selamat datang kembali';
      subheading.textContent = 'Masuk untuk melanjutkan jalur belajar Anda.';
      passwordInput.setAttribute('autocomplete', 'current-password');
      passwordHelper.classList.add('hidden');
      submitBtn.textContent = 'Masuk';
    } else {
      tabRegister.className = 'flex-1 py-2.5 rounded-lg text-sm font-semibold bg-[#222520] text-[#F2EFE9] transition-colors min-h-[44px]';
      tabLogin.className = 'flex-1 py-2.5 rounded-lg text-sm font-semibold text-[#A3A89E] hover:text-[#F2EFE9] transition-colors min-h-[44px]';
      tabRegister.setAttribute('aria-selected', 'true');
      tabLogin.setAttribute('aria-selected', 'false');
      heading.textContent = 'Buat akun baru';
      subheading.textContent = 'Mulai catat dan susun jalur belajar pribadi Anda.';
      passwordInput.setAttribute('autocomplete', 'new-password');
      passwordHelper.classList.remove('hidden');
      submitBtn.textContent = 'Daftar & Masuk';
    }
  }

  tabLogin.addEventListener('click', () => setMode('login'));
  tabRegister.addEventListener('click', () => setMode('register'));

  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    errorBox.classList.add('hidden');

    const username = document.getElementById('username').value.trim();
    const password = passwordInput.value;

    if (!username || !password) {
      showError('Nama pengguna dan kata sandi wajib diisi.');
      return;
    }
    if (mode === 'register' && password.length < 8) {
      showError('Kata sandi minimal 8 karakter.');
      return;
    }

    submitBtn.disabled = true;
    const originalText = submitBtn.textContent;
    submitBtn.textContent = 'Memproses...';

    try {
      const endpoint = mode === 'login' ? '/api/auth/login' : '/api/auth/register';
      await window.NalikAPI.post(endpoint, { username, password });
      window.location.replace('/index.html');
    } catch (err) {
      showError(err.message);
      submitBtn.disabled = false;
      submitBtn.textContent = originalText;
    }
  });

  function showError(msg) {
    errorBox.textContent = msg;
    errorBox.classList.remove('hidden');
  }
})();

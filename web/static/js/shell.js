// Shared App Shell (auth guard, grouped sidebar, topbar search, mobile bottom nav)
window.NalikShell = (() => {
  const NAV_GROUPS = [
    {
      group: 'Belajar',
      items: [
        {
          id: 'dashboard',
          label: 'Dashboard',
          href: '/index.html',
          icon: `<svg class="w-4 h-4 shrink-0" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/></svg>`,
        },
        {
          id: 'course',
          label: 'Jalur Belajar',
          href: '/course.html',
          icon: `<svg class="w-4 h-4 shrink-0" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="6" cy="6" r="3"/><circle cx="18" cy="12" r="3"/><circle cx="6" cy="18" r="3"/><path d="M8.5 7.5 15.5 10.5"/><path d="M15.5 13.5 8.5 16.5"/></svg>`,
        },
        {
          id: 'flashcards',
          label: 'Flashcard',
          href: '/flashcards.html',
          icon: `<svg class="w-4 h-4 shrink-0" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="6" width="14" height="12" rx="2"/><path d="M7 3h12a2 2 0 0 1 2 2v10"/><path d="M7 11h6"/><path d="M7 14h4"/></svg>`,
        },
        {
          id: 'boss_fight',
          label: 'Boss Fight',
          href: '/exam.html',
          icon: `<svg class="w-4 h-4 shrink-0" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M14.5 17.5 3 6V3h3l11.5 11.5"/><path d="M13 19l6-6"/><path d="M16 16l4 4"/><path d="M19 21l2-2"/></svg>`,
        },
      ],
    },
    {
      group: 'Sistem',
      items: [
        {
          id: 'settings',
          label: 'Pengaturan',
          href: '/settings.html',
          icon: `<svg class="w-4 h-4 shrink-0" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`,
        },
      ],
    },
  ];

  async function init(activeId) {
    let user = null;
    try {
      const data = await window.NalikAPI.get('/api/me');
      user = data.user;
    } catch {
      window.location.replace('/login.html');
      return null;
    }

    renderSidebar(activeId);
    renderTopbar(user);
    renderMobileNav(activeId);
    refreshFlashcardBadge();
    return user;
  }

  async function refreshFlashcardBadge() {
    try {
      const data = await window.NalikAPI.get('/api/flashcards/summary');
      updateFlashcardBadges(Number(data.due_total || 0));
    } catch {
      // Badge is non-critical; keep the app shell usable if it fails.
    }
  }

  function updateFlashcardBadges(count) {
    const label = count > 99 ? '99+' : String(count);
    document.querySelectorAll('[data-flashcard-badge]').forEach((el) => {
      if (count > 0) {
        el.textContent = label;
        el.classList.remove('hidden');
      } else {
        el.textContent = '';
        el.classList.add('hidden');
      }
    });
  }

  function renderSidebar(activeId) {
    const el = document.getElementById('app-sidebar');
    if (!el) return;

    const groupsHTML = NAV_GROUPS.map((grp) => {
      const itemsHTML = grp.items.map((item) => {
        const isActive = item.id === activeId;
        const cls = isActive
          ? 'bg-[#222520] text-[#F2EFE9] font-semibold border-l-2 border-[#D99B26]'
          : 'text-[#A3A89E] hover:text-[#F2EFE9] hover:bg-[#222520]/60 border-l-2 border-transparent';
        const badge = item.id === 'flashcards'
          ? `<span data-flashcard-badge class="hidden ml-auto font-mono-num text-[11px] font-semibold px-1.5 py-0.5 rounded-md bg-[#D99B26] text-[#111210]" aria-label="Jumlah kartu jatuh tempo"></span>`
          : '';
        return `<a href="${item.href}" ${isActive ? 'aria-current="page"' : ''} class="flex items-center gap-3 px-3.5 py-2.5 rounded-r-lg text-sm transition-colors min-h-[44px] ${cls}">
          ${item.icon}
          <span>${item.label}</span>
          ${badge}
        </a>`;
      }).join('');

      return `
        <div class="space-y-1">
          <div class="px-3.5 pb-1 text-[11px] font-medium text-[#A3A89E]">${grp.group}</div>
          ${itemsHTML}
        </div>
      `;
    }).join('');

    el.innerHTML = `
      <div class="flex items-center gap-2.5 px-3 pt-2 pb-7">
        <span class="w-7 h-7 rounded-md bg-[#D99B26] text-[#111210] font-bold text-sm flex items-center justify-center shrink-0" aria-hidden="true">N</span>
        <div class="leading-tight">
          <div class="text-base font-bold tracking-tight text-[#F2EFE9]">Nalik</div>
          <div class="text-[11px] text-[#A3A89E]">Jejak Ilmu Web</div>
        </div>
      </div>
      <nav aria-label="Navigasi utama" class="flex-1 space-y-6">${groupsHTML}</nav>
      <div class="pt-4 border-t border-[#2E322B]">
        <button id="sidebar-logout-btn" type="button" class="btn-tactile w-full flex items-center gap-3 px-3.5 py-2.5 rounded-lg text-sm font-medium text-[#A3A89E] hover:text-[#F2EFE9] hover:bg-[#222520] min-h-[44px]">
          <svg class="w-4 h-4 shrink-0" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" y1="12" x2="9" y2="12"/></svg>
          <span>Keluar</span>
        </button>
      </div>
    `;

    document.getElementById('sidebar-logout-btn')?.addEventListener('click', handleLogout);
  }

  function renderTopbar(user) {
    const el = document.getElementById('app-topbar');
    if (!el) return;

    const initial = (user.username || 'U').charAt(0).toUpperCase();
    el.innerHTML = `
      <div class="flex items-center justify-between gap-4 w-full">
        <div class="flex items-center gap-3 flex-1 max-w-md">
          <a href="/index.html" class="md:hidden flex items-center gap-2 font-bold text-[#F2EFE9] shrink-0">
            <span class="w-7 h-7 rounded-md bg-[#D99B26] text-[#111210] text-xs font-bold flex items-center justify-center" aria-hidden="true">N</span>
            <span>Nalik</span>
          </a>
          <div class="relative flex-1">
            <label for="topbar-search-input" class="sr-only">Cari mata kuliah, topik, atau materi</label>
            <svg class="w-4 h-4 text-[#A3A89E] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>
            <input id="topbar-search-input" type="search" autocomplete="off" placeholder="Cari mata kuliah, topik, atau materi..."
              class="w-full pl-9 pr-3 py-2 rounded-lg bg-[#191B18] border border-[#2E322B] text-sm text-[#F2EFE9] placeholder-[#A3A89E] min-h-[40px]">
            <div id="topbar-search-results" class="hidden absolute left-0 right-0 top-full mt-1.5 rounded-xl bg-[#191B18] border border-[#2E322B] shadow-xl p-1.5 z-30 max-h-80 overflow-y-auto"></div>
          </div>
        </div>
        <div class="relative flex items-center">
          <button id="user-menu-btn" type="button" aria-expanded="false" aria-haspopup="menu" aria-label="Menu pengguna"
            class="btn-tactile flex items-center gap-2.5 px-3 py-1.5 rounded-lg bg-[#191B18] border border-[#2E322B] hover:bg-[#222520] min-h-[44px]">
            <span class="w-6 h-6 rounded-full bg-[#222520] border border-[#D99B26] text-[#F2EFE9] text-xs font-bold flex items-center justify-center" aria-hidden="true">${initial}</span>
            <span class="text-sm font-medium text-[#F2EFE9] hidden sm:inline">${escapeHTML(user.username)}</span>
            <svg class="w-4 h-4 text-[#A3A89E]" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="m6 9 6 6 6-6"/></svg>
          </button>
          <div id="user-menu-dropdown" role="menu" class="hidden absolute right-0 top-full mt-1.5 w-48 rounded-xl bg-[#191B18] border border-[#2E322B] shadow-xl p-1.5 z-30">
            <div class="px-3 py-2 text-xs text-[#A3A89E] border-b border-[#2E322B] mb-1">Akun: <span class="text-[#F2EFE9] font-semibold">${escapeHTML(user.username)}</span></div>
            <button id="topbar-logout-btn" type="button" role="menuitem" class="w-full text-left px-3 py-2 rounded-lg text-sm text-[#F2EFE9] hover:bg-[#222520] flex items-center gap-2 min-h-[40px]">
              <svg class="w-4 h-4 text-[#E05260]" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" y1="12" x2="9" y2="12"/></svg>
              <span>Keluar</span>
            </button>
          </div>
        </div>
      </div>
    `;

    const menuBtn = document.getElementById('user-menu-btn');
    const dropdown = document.getElementById('user-menu-dropdown');
    const searchInput = document.getElementById('topbar-search-input');
    const searchResults = document.getElementById('topbar-search-results');

    function closeMenus() {
      dropdown?.classList.add('hidden');
      menuBtn?.setAttribute('aria-expanded', 'false');
      searchResults?.classList.add('hidden');
    }

    menuBtn?.addEventListener('click', (e) => {
      e.stopPropagation();
      const willOpen = dropdown?.classList.contains('hidden');
      closeMenus();
      if (willOpen) {
        dropdown?.classList.remove('hidden');
        menuBtn.setAttribute('aria-expanded', 'true');
      }
    });

    document.addEventListener('click', closeMenus);
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') closeMenus();
    });

    document.getElementById('topbar-logout-btn')?.addEventListener('click', handleLogout);

    let searchTimer = null;
    searchInput?.addEventListener('input', () => {
      clearTimeout(searchTimer);
      const q = searchInput.value.trim();
      if (!q) {
        searchResults?.classList.add('hidden');
        return;
      }
      searchTimer = setTimeout(async () => {
        try {
          const res = await window.NalikAPI.get(`/api/search?q=${encodeURIComponent(q)}`);
          const items = res.results || [];
          if (!searchResults) return;
          if (items.length === 0) {
            searchResults.innerHTML = `<div class="px-3 py-2.5 text-xs text-[#A3A89E]">Tidak ada hasil untuk "${escapeHTML(q)}".</div>`;
          } else {
            searchResults.innerHTML = items.map((it) => `
              <a href="${it.href}" class="block px-3 py-2 rounded-lg hover:bg-[#222520] transition-colors">
                <div class="text-sm font-medium text-[#F2EFE9] truncate">${escapeHTML(it.title)}</div>
                <div class="text-[11px] text-[#A3A89E] truncate">${escapeHTML(it.subtitle)}</div>
              </a>
            `).join('');
          }
          searchResults.classList.remove('hidden');
        } catch {
          searchResults?.classList.add('hidden');
        }
      }, 220);
    });
    searchInput?.addEventListener('click', (e) => e.stopPropagation());
  }

  function renderMobileNav(activeId) {
    const el = document.getElementById('app-mobile-nav');
    if (!el) return;
    const mobileItems = NAV_GROUPS.flatMap((g) => g.items);
    el.innerHTML = mobileItems.map((item) => {
      const isActive = item.id === activeId;
      const cls = isActive ? 'text-[#D99B26] font-semibold' : 'text-[#A3A89E]';
      const badge = item.id === 'flashcards'
        ? `<span data-flashcard-badge class="hidden absolute top-1 right-1/2 translate-x-5 font-mono-num text-[10px] font-semibold px-1 rounded bg-[#D99B26] text-[#111210]" aria-hidden="true"></span>`
        : '';
      return `<a href="${item.href}" ${isActive ? 'aria-current="page"' : ''} class="relative flex-1 flex flex-col items-center justify-center gap-1 py-2 text-xs min-h-[52px] ${cls}">
        ${item.icon}
        <span>${item.label}</span>
        ${badge}
      </a>`;
    }).join('');
  }

  async function handleLogout() {
    try {
      await window.NalikAPI.post('/api/auth/logout', {});
    } catch {
      // ignore
    }
    window.location.replace('/login.html');
  }

  function escapeHTML(str) {
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  return { init, escapeHTML, refreshFlashcardBadge };
})();

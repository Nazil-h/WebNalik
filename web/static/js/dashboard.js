(() => {
  const elLoading = document.getElementById('dash-loading');
  const elError = document.getElementById('dash-error');
  const elEmpty = document.getElementById('dash-empty');
  const elGrid = document.getElementById('dash-grid');

  async function boot() {
    const user = await window.NalikShell.init('dashboard');
    if (!user) return;

    try {
      const data = await window.NalikAPI.get('/api/dashboard');
      elLoading.classList.add('hidden');
      renderDashboard(data);
    } catch (err) {
      elLoading.classList.add('hidden');
      elError.textContent = err.message;
      elError.classList.remove('hidden');
    }
  }

  function renderDashboard(data) {
    const courses = data.course_progress || [];
    if (courses.length === 0) {
      document.getElementById('dash-empty-greeting').textContent = `Halo, ${data.user.username}!`;
      elEmpty.classList.remove('hidden');
      return;
    }

    elGrid.classList.remove('hidden');
    document.getElementById('dash-greeting').textContent = `Halo, ${data.user.username}!`;
    document.getElementById('dash-summary-line').textContent =
      `Ada ${data.doing_count} topik sedang dipelajari dan ${data.today_attempts} soal dikerjakan hari ini (semua tipe soal).`;

    const recent = data.recent_topics || [];
    const continueBtn = document.getElementById('dash-continue-btn');
    continueBtn.href = recent.length > 0 ? `/topic.html?id=${recent[0].id}` : '/course.html';

    renderProgressBars(courses);
    renderAccuracyDonuts(data.course_accuracy || []);
    renderRecentTopics(recent);
    renderWeakTags(data.weak_tags || []);
  }

  function renderProgressBars(courses) {
    const el = document.getElementById('dash-progress-bars');
    el.innerHTML = courses.map((c) => `
      <div class="space-y-1.5">
        <div class="flex items-center justify-between gap-2 text-sm">
          <span class="font-medium text-[#F2EFE9] truncate">${window.NalikShell.escapeHTML(c.name)}</span>
          <span class="font-mono-num text-xs text-[#A3A89E] shrink-0">${c.done_topics}/${c.total_topics} (${c.percent}%)</span>
        </div>
        <div class="h-2 rounded-full bg-[#191B18] border border-[#2E322B] overflow-hidden">
          <div class="h-full rounded-full transition-all duration-300" style="width: ${c.percent}%; background-color: ${escapeColor(c.color)}"></div>
        </div>
      </div>
    `).join('');
  }

  function renderAccuracyDonuts(list) {
    const el = document.getElementById('dash-accuracy-donuts');
    if (list.length === 0) {
      el.innerHTML = `<p class="text-xs text-[#A3A89E] sm:col-span-2 lg:col-span-3">Belum ada soal objektif yang dinilai. Kerjakan latihan pilihan ganda atau hitungan di salah satu topik untuk melihat akurasi Anda.</p>`;
      return;
    }

    const r = 26;
    const circ = 2 * Math.PI * r;

    el.innerHTML = list.map((item) => {
      const pct = Math.max(0, Math.min(100, item.accuracy_pct || 0));
      const offset = circ - (pct / 100) * circ;
      const strokeColor = escapeColor(item.color);

      return `
        <div class="rounded-xl bg-[#191B18] border border-[#2E322B] p-4 flex items-center gap-3.5">
          <svg class="w-16 h-16 shrink-0 -rotate-90" width="64" height="64" viewBox="0 0 68 68" aria-label="Akurasi ${pct}%">
            <circle cx="34" cy="34" r="${r}" fill="none" stroke="#222520" stroke-width="6.5"/>
            <circle cx="34" cy="34" r="${r}" fill="none" stroke="${strokeColor}" stroke-width="6.5"
              stroke-linecap="round" stroke-dasharray="${circ.toFixed(2)}" stroke-dashoffset="${offset.toFixed(2)}"/>
            <text x="34" y="34" text-anchor="middle" dominant-baseline="central" transform="rotate(90 34 34)"
              class="font-mono-num fill-[#F2EFE9] text-[12px] font-bold">${pct}%</text>
          </svg>
          <div class="min-w-0">
            <div class="text-sm font-semibold text-[#F2EFE9] truncate">${window.NalikShell.escapeHTML(item.course_name)}</div>
            <div class="font-mono-num text-xs text-[#A3A89E]">${item.correct_count}/${item.total_attempts} soal objektif</div>
          </div>
        </div>
      `;
    }).join('');
  }

  function renderRecentTopics(recent) {
    const el = document.getElementById('dash-recent-topics');
    if (recent.length === 0) {
      el.innerHTML = `<p class="text-xs text-[#A3A89E]">Belum ada topik yang dibuka. Buka salah satu topik di Jalur Belajar.</p>`;
      return;
    }

    const statusBadge = {
      todo: { text: 'Belum', cls: 'text-[#A3A89E]' },
      doing: { text: 'Sedang', cls: 'text-[#D99B26]' },
      done: { text: 'Selesai', cls: 'text-[#34A867]' },
    };

    el.innerHTML = recent.map((t) => {
      const st = statusBadge[t.status] || statusBadge.todo;
      return `
        <a href="/topic.html?id=${t.id}" class="block py-3 hover:bg-[#191B18] -mx-2 px-2 rounded-lg transition-colors">
          <div class="flex items-center justify-between gap-2 mb-0.5">
            <span class="text-xs text-[#A3A89E] truncate">${window.NalikShell.escapeHTML(t.course_name)}</span>
            <span class="font-mono-num text-[11px] font-semibold shrink-0 ${st.cls}">${st.text}</span>
          </div>
          <div class="text-sm font-semibold text-[#F2EFE9] truncate">${window.NalikShell.escapeHTML(t.name)}</div>
        </a>
      `;
    }).join('');
  }

  function renderWeakTags(tags) {
    const el = document.getElementById('dash-weak-tags');
    if (tags.length === 0) {
      el.innerHTML = `<p class="text-xs text-[#A3A89E]">Belum ada catatan kesalahan pada latihan soal.</p>`;
      return;
    }

    el.innerHTML = tags.map((t) => {
      const tag = t.topic_tag || '';
      const params = new URLSearchParams();
      params.set('id', String(t.sample_topic_id || ''));
      params.set('retry_tag', tag);
      if ((t.topic_count || 0) > 1) params.set('retry_scope', 'all');
      const retryHref = `/topic.html?${params.toString()}`;

      const bossParams = new URLSearchParams();
      bossParams.set('preset', 'h3');
      if (t.course_id) bossParams.set('course_id', String(t.course_id));
      bossParams.set('focus_tag', tag);
      const bossHref = `/exam.html?${bossParams.toString()}`;

      const safeTag = window.NalikShell.escapeHTML(tag);
      return `
        <div class="py-3 space-y-2">
          <div class="flex items-center justify-between gap-3">
            <span class="text-sm font-medium text-[#F2EFE9] truncate">${safeTag}</span>
            <span class="font-mono-num text-xs font-semibold text-[#E05260] shrink-0">${t.wrong_count} salah</span>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <a href="${retryHref}" aria-label="Ulangi soal yang salah untuk ${safeTag}"
              class="inline-flex items-center px-2.5 py-1.5 rounded-lg bg-[#222520] hover:bg-[#2E322B] text-[11px] font-medium text-[#F2EFE9] min-h-[36px]">
              Ulangi soal yang salah
            </a>
            <a href="${bossHref}" aria-label="Tantang Boss untuk ${safeTag}"
              class="inline-flex items-center px-2.5 py-1.5 rounded-lg bg-[#D99B26]/20 hover:bg-[#D99B26]/30 border border-[#D99B26]/40 text-[11px] font-semibold text-[#F7D794] min-h-[36px]">
              Tantang Boss
            </a>
          </div>
        </div>
      `;
    }).join('');
  }

  function escapeColor(c) {
    return /^#[0-9a-fA-F]{6}$/.test(c || '') ? c : '#D99B26';
  }

  boot();
})();

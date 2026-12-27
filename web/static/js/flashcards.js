(() => {
  const params = new URLSearchParams(window.location.search);
  const SOURCE_LABELS = {
    summary_formula: 'Rumus',
    ai_term: 'Istilah',
    manual: 'Manual',
  };

  const elLoading = document.getElementById('fc-loading');
  const elError = document.getElementById('fc-error');
  const elMain = document.getElementById('fc-main');
  const elSet = document.getElementById('fc-set');
  const elReview = document.getElementById('fc-review');
  const elDone = document.getElementById('fc-done');

  const elNotice = document.getElementById('fc-notice');
  const elSetGrid = document.getElementById('fc-set-grid');
  const elEmpty = document.getElementById('fc-empty');
  const elEmptyText = document.getElementById('fc-empty-text');
  const elSearchInput = document.getElementById('fc-search-input');
  const elCourseFilter = document.getElementById('fc-course-filter');
  const btnReviewAllDue = document.getElementById('btn-review-all-due');

  // Set detail elements
  const elSetCourse = document.getElementById('fc-set-course');
  const elSetTitle = document.getElementById('fc-set-title');
  const elSetMeta = document.getElementById('fc-set-meta');
  const elSetDueBadge = document.getElementById('fc-set-due-badge');
  const btnSetStartReview = document.getElementById('btn-set-start-review');
  const chkSetFormulaOnly = document.getElementById('chk-set-formula-only');
  const btnOpenAddCard = document.getElementById('btn-open-add-card');
  const elSetNotice = document.getElementById('fc-set-notice');
  const elSetError = document.getElementById('fc-set-error');
  const elCardForm = document.getElementById('fc-card-form');
  const elFormTitle = document.getElementById('fc-form-title');
  const elInputFront = document.getElementById('fc-input-front');
  const elInputBack = document.getElementById('fc-input-back');
  const btnCancelCardForm = document.getElementById('btn-cancel-card-form');
  const btnSubmitCardForm = document.getElementById('btn-submit-card-form');
  const elSetCardsLoading = document.getElementById('fc-set-cards-loading');
  const elSetCardsEmpty = document.getElementById('fc-set-cards-empty');
  const elSetCardsList = document.getElementById('fc-set-cards-list');

  // Review elements
  const elSessionTitle = document.getElementById('fc-session-title');
  const elProgressText = document.getElementById('fc-progress-text');
  const elProgressTrack = document.getElementById('fc-progress-track');
  const elProgressBar = document.getElementById('fc-progress-bar');
  const elReviewError = document.getElementById('fc-review-error');
  const elCard = document.getElementById('fc-card');
  const elSwipeHint = document.getElementById('fc-swipe-hint');
  const elFrontMeta = document.getElementById('fc-front-meta');
  const elBackMeta = document.getElementById('fc-back-meta');
  const elFrontContent = document.getElementById('fc-front-content');
  const elBackContent = document.getElementById('fc-back-content');
  const elLearningCounts = Array.from(document.querySelectorAll('[data-learning-count]'));
  const elKnownCounts = Array.from(document.querySelectorAll('[data-known-count]'));
  const btnMoreRatings = document.getElementById('btn-more-ratings');
  const elMoreMenu = document.getElementById('fc-more-menu');
  const ratingButtons = Array.from(document.querySelectorAll('#fc-review [data-rating]'));

  // Done elements
  const elDoneTotal = document.getElementById('fc-done-total');
  const elDoneKnown = document.getElementById('fc-done-known');
  const elDoneLearning = document.getElementById('fc-done-learning');
  const btnRepeatLearning = document.getElementById('btn-repeat-learning');
  const btnDoneFinish = document.getElementById('btn-done-finish');

  let summaryData = null;
  let view = 'main';
  let activeTopicId = null;
  let activeTopicCards = [];
  let editingCardId = null;
  let session = null;
  let submitting = false;
  let returnToViewAfterReview = 'main';

  // Touch / pointer swipe state
  let dragState = null;
  let suppressNextClick = false;

  async function boot() {
    const user = await window.NalikShell.init('flashcards');
    if (!user) return;

    bindEvents();

    try {
      summaryData = await window.NalikAPI.get('/api/flashcards/summary');
    } catch (err) {
      elLoading.classList.add('hidden');
      showGlobalError(err.message);
      return;
    }
    elLoading.classList.add('hidden');

    populateCourseFilter();

    const autoFilters = {
      course_id: params.get('course_id') || '',
      topic_id: params.get('topic_id') || '',
      source: params.get('source') || '',
    };

    if (autoFilters.course_id || autoFilters.topic_id) {
      const started = await startReview(autoFilters);
      if (!started) {
        renderSets();
        showView('main');
      }
    } else {
      renderSets();
      showView('main');
    }
  }

  function bindEvents() {
    elSearchInput.addEventListener('input', renderSets);
    elCourseFilter.addEventListener('change', renderSets);
    btnReviewAllDue.addEventListener('click', () => {
      startReview({ course_id: elCourseFilter.value || '', topic_id: '', source: '' });
    });

    // Set detail events
    document.getElementById('btn-back-to-sets').addEventListener('click', async () => {
      closeCardForm();
      await loadSummary();
      showView('main');
    });
    chkSetFormulaOnly.addEventListener('change', () => {
      updateSetHeader();
      renderSetCards();
    });
    btnSetStartReview.addEventListener('click', () => {
      if (!activeTopicId) return;
      returnToViewAfterReview = 'set';
      startReview({
        course_id: '',
        topic_id: String(activeTopicId),
        source: chkSetFormulaOnly.checked ? 'summary_formula' : '',
      });
    });
    btnOpenAddCard.addEventListener('click', () => openCardForm(null));
    btnCancelCardForm.addEventListener('click', closeCardForm);
    elCardForm.addEventListener('submit', handleCardFormSubmit);

    // Review card flip & swipe
    elCard.addEventListener('click', () => {
      if (suppressNextClick) {
        suppressNextClick = false;
        return;
      }
      toggleFlip();
    });
    bindCardSwipe();

    ratingButtons.forEach((btn) => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        closeMoreMenu();
        rateCard(btn.getAttribute('data-rating'));
      });
    });

    btnMoreRatings.addEventListener('click', (e) => {
      e.stopPropagation();
      const willOpen = elMoreMenu.classList.contains('hidden');
      elMoreMenu.classList.toggle('hidden', !willOpen);
      btnMoreRatings.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
    });
    document.addEventListener('click', closeMoreMenu);

    document.getElementById('btn-exit-review').addEventListener('click', exitReview);
    btnRepeatLearning.addEventListener('click', () => {
      if (!session || session.againCards.size === 0) return;
      const cardsToRepeat = Array.from(session.againCards.values());
      const filters = { ...session.filters };
      const title = `${session.title} · Ulangi`;
      startReviewWithCards(cardsToRepeat, filters, title);
    });
    btnDoneFinish.addEventListener('click', async () => {
      if (returnToViewAfterReview === 'set' && activeTopicId) {
        await openSet(activeTopicId);
      } else {
        await loadSummary();
        showView('main');
      }
    });

    document.addEventListener('keydown', handleKeydown);
  }

  function closeMoreMenu() {
    if (!elMoreMenu) return;
    elMoreMenu.classList.add('hidden');
    btnMoreRatings?.setAttribute('aria-expanded', 'false');
  }

  function showView(next) {
    view = next;
    elMain.classList.toggle('hidden', next !== 'main');
    elSet.classList.toggle('hidden', next !== 'set');
    elReview.classList.toggle('hidden', next !== 'review');
    elDone.classList.toggle('hidden', next !== 'done');
  }

  function showGlobalError(msg) {
    elError.textContent = msg;
    elError.classList.remove('hidden');
  }

  function hideGlobalError() {
    elError.classList.add('hidden');
    elError.textContent = '';
  }

  function showNotice(msg) {
    elNotice.textContent = msg;
    elNotice.classList.remove('hidden');
  }

  function hideNotice() {
    elNotice.classList.add('hidden');
    elNotice.textContent = '';
  }

  function showSetNotice(msg) {
    elSetNotice.textContent = msg;
    elSetNotice.classList.remove('hidden');
  }

  function hideSetNotice() {
    elSetNotice.classList.add('hidden');
    elSetNotice.textContent = '';
  }

  function showSetError(msg) {
    elSetError.textContent = msg;
    elSetError.classList.remove('hidden');
  }

  function hideSetError() {
    elSetError.classList.add('hidden');
    elSetError.textContent = '';
  }

  function showReviewError(msg) {
    elReviewError.textContent = msg;
    elReviewError.classList.remove('hidden');
  }

  function hideReviewError() {
    elReviewError.classList.add('hidden');
    elReviewError.textContent = '';
  }

  function safeColor(color) {
    return /^#[0-9a-fA-F]{3,8}$/.test(String(color || '')) ? color : '#D99B26';
  }

  function populateCourseFilter() {
    const courses = summaryData?.courses || [];
    const current = elCourseFilter.value;
    const esc = window.NalikShell.escapeHTML;
    elCourseFilter.innerHTML = `<option value="">Semua mata kuliah</option>` + courses
      .filter((c) => Number(c.total_count || 0) > 0)
      .map((c) => `<option value="${c.id}">${esc(c.name)}</option>`)
      .join('');
    if (current) elCourseFilter.value = current;
  }

  async function loadSummary() {
    hideGlobalError();
    try {
      summaryData = await window.NalikAPI.get('/api/flashcards/summary');
      populateCourseFilter();
      renderSets();
    } catch (err) {
      showGlobalError(err.message);
    }
  }

  function renderSets() {
    const courses = summaryData?.courses || [];
    const topics = summaryData?.topics || [];
    const courseColorMap = new Map(courses.map((c) => [String(c.id), safeColor(c.color)]));
    const esc = window.NalikShell.escapeHTML;

    const query = (elSearchInput.value || '').trim().toLowerCase();
    const courseFilter = elCourseFilter.value;

    const sets = topics.filter((t) => {
      if (Number(t.total_count || 0) <= 0) return false;
      if (courseFilter && String(t.course_id) !== String(courseFilter)) return false;
      if (query) {
        const hay = `${t.name || ''} ${t.course_name || ''} ${t.unit_name || ''}`.toLowerCase();
        if (!hay.includes(query)) return false;
      }
      return true;
    });

    const totalDueVisible = sets.reduce((sum, s) => sum + Number(s.due_count || 0), 0);
    btnReviewAllDue.disabled = totalDueVisible === 0;

    if (sets.length === 0) {
      elSetGrid.innerHTML = '';
      elEmptyText.textContent = (query || courseFilter)
        ? 'Tidak ada set flashcard yang cocok dengan pencarian atau filter.'
        : 'Belum ada kartu flashcard. Buka topik lalu buat kartu di tab Ringkasan.';
      elEmpty.classList.remove('hidden');
      return;
    }
    elEmpty.classList.add('hidden');

    elSetGrid.innerHTML = sets.map((t) => {
      const total = Number(t.total_count || 0);
      const due = Number(t.due_count || 0);
      const mastered = Math.max(0, total - due);
      const pct = total > 0 ? Math.round((mastered / total) * 100) : 0;
      const dotColor = courseColorMap.get(String(t.course_id)) || '#D99B26';
      const dueBadge = due > 0
        ? `<span class="font-mono-num text-[11px] font-semibold px-2 py-0.5 rounded-md bg-[#D99B26]/20 text-[#F7D794] border border-[#D99B26]/40 shrink-0">${due} jatuh tempo</span>`
        : `<span class="font-mono-num text-[11px] font-medium px-2 py-0.5 rounded-md bg-[#34A867]/15 text-[#8FE0B0] border border-[#34A867]/30 shrink-0">Selesai</span>`;

      return `
        <button type="button" data-open-set="${t.id}"
          class="btn-tactile text-left rounded-2xl bg-[#191B18] hover:bg-[#222520] border border-[#2E322B] hover:border-[#D99B26]/50 p-5 flex flex-col justify-between gap-4 min-h-[148px] transition-colors">
          <div class="space-y-2 w-full">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2 min-w-0">
                <span class="w-2.5 h-2.5 rounded-full shrink-0" style="background-color: ${dotColor}" aria-hidden="true"></span>
                <span class="text-xs text-[#A3A89E] truncate">${esc(t.course_name || '')}</span>
              </div>
              ${dueBadge}
            </div>
            <h2 class="text-base font-bold text-[#F2EFE9] break-words line-clamp-2">${esc(t.name)}</h2>
          </div>

          <div class="w-full space-y-2">
            <div class="flex items-center justify-between text-xs text-[#A3A89E]">
              <span class="font-mono-num">${total} kartu</span>
              <span class="font-mono-num">${pct}% siap</span>
            </div>
            <div class="h-1.5 rounded-full bg-[#222520] overflow-hidden">
              <div class="h-full rounded-full bg-[#D99B26]" style="width: ${pct}%"></div>
            </div>
          </div>
        </button>
      `;
    }).join('');

    elSetGrid.querySelectorAll('[data-open-set]').forEach((btn) => {
      btn.addEventListener('click', () => {
        openSet(Number(btn.getAttribute('data-open-set')));
      });
    });
  }

  async function openSet(topicId) {
    activeTopicId = topicId;
    returnToViewAfterReview = 'set';
    hideSetNotice();
    hideSetError();
    closeCardForm();
    showView('set');
    updateSetHeader();

    elSetCardsList.innerHTML = '';
    elSetCardsEmpty.classList.add('hidden');
    elSetCardsLoading.classList.remove('hidden');

    try {
      const [sumRes, cardsRes] = await Promise.all([
        window.NalikAPI.get('/api/flashcards/summary'),
        window.NalikAPI.get(`/api/topics/${topicId}/flashcards`),
      ]);
      summaryData = sumRes;
      activeTopicCards = cardsRes.flashcards || [];
      elSetCardsLoading.classList.add('hidden');
      updateSetHeader();
      renderSetCards();
    } catch (err) {
      elSetCardsLoading.classList.add('hidden');
      showSetError(err.message);
    }
  }

  function getActiveTopicMeta() {
    return (summaryData?.topics || []).find((t) => Number(t.id) === Number(activeTopicId)) || null;
  }

  function updateSetHeader() {
    const topic = getActiveTopicMeta();
    const formulaOnly = chkSetFormulaOnly.checked;
    if (!topic) {
      elSetCourse.textContent = '';
      elSetTitle.textContent = 'Set Flashcard';
      elSetMeta.textContent = '';
      elSetDueBadge.textContent = '';
      return;
    }
    const total = formulaOnly ? Number(topic.formula_total_count || 0) : Number(topic.total_count || 0);
    const due = formulaOnly ? Number(topic.formula_due_count || 0) : Number(topic.due_count || 0);
    elSetCourse.textContent = `${topic.course_name || ''}${topic.unit_name ? ' · ' + topic.unit_name : ''}`;
    elSetTitle.textContent = topic.name || 'Set Flashcard';
    elSetMeta.textContent = `${total} kartu${formulaOnly ? ' rumus' : ''}`;
    elSetDueBadge.textContent = due > 0 ? `${due} jatuh tempo` : 'Tidak ada jatuh tempo';
    elSetDueBadge.className = due > 0
      ? 'font-mono-num text-xs px-2.5 py-1 rounded-md bg-[#D99B26]/20 border border-[#D99B26]/40 text-[#F7D794]'
      : 'font-mono-num text-xs px-2.5 py-1 rounded-md bg-[#222520] border border-[#2E322B] text-[#A3A89E]';
    btnSetStartReview.disabled = due === 0;
  }

  function renderSetCards() {
    const formulaOnly = chkSetFormulaOnly.checked;
    const filtered = formulaOnly
      ? activeTopicCards.filter((c) => c.source === 'summary_formula')
      : activeTopicCards;

    if (filtered.length === 0) {
      elSetCardsList.innerHTML = '';
      elSetCardsEmpty.textContent = formulaOnly
        ? 'Belum ada kartu rumus pada set ini.'
        : 'Belum ada kartu pada set ini.';
      elSetCardsEmpty.classList.remove('hidden');
      return;
    }
    elSetCardsEmpty.classList.add('hidden');
    elSetCardsList.innerHTML = '';

    filtered.forEach((card) => {
      const row = document.createElement('article');
      row.className = 'rounded-xl bg-[#191B18] border border-[#2E322B] p-4 grid grid-cols-1 md:grid-cols-[minmax(0,1fr)_minmax(0,1.35fr)_auto] gap-3 md:gap-5 items-start';

      const colFront = document.createElement('div');
      colFront.className = 'min-w-0 space-y-1';
      const lblFront = document.createElement('div');
      lblFront.className = 'text-[11px] font-semibold uppercase tracking-wider text-[#A3A89E]';
      lblFront.textContent = SOURCE_LABELS[card.source] || 'Istilah';
      const bodyFront = document.createElement('div');
      bodyFront.className = 'md-prose text-sm font-medium text-[#F2EFE9] break-words';
      renderMarkdownWithMath(bodyFront, card.front_md || '');
      colFront.append(lblFront, bodyFront);

      const colBack = document.createElement('div');
      colBack.className = 'min-w-0 md:border-l md:border-[#2E322B] md:pl-5 space-y-1';
      const lblBack = document.createElement('div');
      lblBack.className = 'text-[11px] font-semibold uppercase tracking-wider text-[#A3A89E] md:hidden';
      lblBack.textContent = 'Definisi';
      const bodyBack = document.createElement('div');
      bodyBack.className = 'md-prose text-sm text-[#D7D5CE] break-words';
      renderMarkdownWithMath(bodyBack, card.back_md || '');
      colBack.append(lblBack, bodyBack);

      const actions = document.createElement('div');
      actions.className = 'flex items-center gap-2 shrink-0 justify-end';

      const btnEdit = document.createElement('button');
      btnEdit.type = 'button';
      btnEdit.className = 'btn-tactile px-3 py-2 rounded-lg bg-[#222520] hover:bg-[#2E322B] text-xs font-semibold text-[#F2EFE9] min-h-[44px]';
      btnEdit.textContent = 'Edit';
      btnEdit.addEventListener('click', () => openCardForm(card));

      const btnDel = document.createElement('button');
      btnDel.type = 'button';
      btnDel.className = 'btn-tactile px-3 py-2 rounded-lg bg-[#E05260]/15 hover:bg-[#E05260]/25 border border-[#E05260]/35 text-xs font-semibold text-[#F8B4BA] min-h-[44px]';
      btnDel.textContent = 'Hapus';
      btnDel.addEventListener('click', () => deleteSetCard(card, btnDel));

      actions.append(btnEdit, btnDel);
      row.append(colFront, colBack, actions);
      elSetCardsList.appendChild(row);
    });
  }

  function openCardForm(card) {
    hideSetError();
    hideSetNotice();
    editingCardId = card ? card.id : null;
    elFormTitle.textContent = card ? 'Edit kartu' : 'Tambah kartu baru';
    elInputFront.value = card ? (card.front_md || '') : '';
    elInputBack.value = card ? (card.back_md || '') : '';
    elCardForm.classList.remove('hidden');
    elInputFront.focus();
  }

  function closeCardForm() {
    editingCardId = null;
    elCardForm.classList.add('hidden');
    elInputFront.value = '';
    elInputBack.value = '';
  }

  async function handleCardFormSubmit(e) {
    e.preventDefault();
    if (!activeTopicId) return;
    hideSetError();
    hideSetNotice();

    const front_md = elInputFront.value.trim();
    const back_md = elInputBack.value.trim();
    if (!front_md || !back_md) {
      showSetError('Istilah dan definisi wajib diisi.');
      return;
    }

    btnSubmitCardForm.disabled = true;
    try {
      if (editingCardId) {
        const res = await window.NalikAPI.patch(`/api/flashcards/${editingCardId}`, { front_md, back_md });
        const updated = res.flashcard;
        activeTopicCards = activeTopicCards.map((c) => (c.id === editingCardId ? updated : c));
        showSetNotice('Kartu berhasil diperbarui.');
      } else {
        const res = await window.NalikAPI.post(`/api/topics/${activeTopicId}/flashcards`, { front_md, back_md });
        activeTopicCards.push(res.flashcard);
        showSetNotice('Kartu baru ditambahkan.');
      }
      closeCardForm();
      renderSetCards();
      summaryData = await window.NalikAPI.get('/api/flashcards/summary');
      updateSetHeader();
      window.NalikShell.refreshFlashcardBadge();
    } catch (err) {
      showSetError(err.message);
    } finally {
      btnSubmitCardForm.disabled = false;
    }
  }

  async function deleteSetCard(card, btn) {
    if (!confirm('Hapus kartu ini?')) return;
    hideSetError();
    hideSetNotice();
    btn.disabled = true;
    try {
      await window.NalikAPI.del(`/api/flashcards/${card.id}`);
      activeTopicCards = activeTopicCards.filter((c) => c.id !== card.id);
      renderSetCards();
      summaryData = await window.NalikAPI.get('/api/flashcards/summary');
      updateSetHeader();
      window.NalikShell.refreshFlashcardBadge();
    } catch (err) {
      btn.disabled = false;
      showSetError(err.message);
    }
  }

  function buildDueQuery(filters, limit) {
    const q = new URLSearchParams();
    if (filters.course_id) q.set('course_id', filters.course_id);
    if (filters.topic_id) q.set('topic_id', filters.topic_id);
    if (filters.source) q.set('source', filters.source);
    q.set('limit', String(limit));
    return q.toString();
  }

  function resolveSessionTitle(filters) {
    let base = '';
    if (filters.topic_id) {
      const topic = (summaryData?.topics || []).find((t) => String(t.id) === String(filters.topic_id));
      if (topic) base = topic.name;
    }
    if (!base && filters.course_id) {
      const course = (summaryData?.courses || []).find((c) => String(c.id) === String(filters.course_id));
      if (course) base = course.name;
    }
    if (!base) base = filters.source === 'summary_formula' ? 'Hafal rumus' : 'Semua kartu';
    return filters.source === 'summary_formula' && base !== 'Hafal rumus' ? `${base} · Rumus` : base;
  }

  async function startReview(filters) {
    hideGlobalError();
    hideSetError();
    let data;
    try {
      data = await window.NalikAPI.get(`/api/flashcards/due?${buildDueQuery(filters, 100)}`);
    } catch (err) {
      if (view === 'set') showSetError(err.message);
      else showGlobalError(err.message);
      return false;
    }

    const cards = data.flashcards || [];
    if (cards.length === 0) {
      let msg = 'Tidak ada kartu yang jatuh tempo saat ini.';
      if (filters.topic_id) msg = 'Tidak ada kartu jatuh tempo pada topik ini.';
      else if (filters.course_id) msg = 'Tidak ada kartu jatuh tempo pada mata kuliah ini.';
      if (view === 'set') {
        showSetNotice(msg);
      } else {
        await loadSummary();
        showView('main');
        showNotice(msg);
      }
      return false;
    }

    hideNotice();
    hideSetNotice();
    startReviewWithCards(cards, filters, resolveSessionTitle(filters));
    return true;
  }

  function startReviewWithCards(cards, filters, title) {
    session = {
      queue: cards.slice(),
      current: null,
      flipped: false,
      completedIds: new Set(),
      knownIds: new Set(),
      againCards: new Map(),
      learningCount: 0,
      knownCount: 0,
      totalUnique: cards.length,
      filters: { ...filters },
      title,
    };
    submitting = false;
    closeMoreMenu();
    showView('review');
    advanceToNext();
  }

  function advanceToNext() {
    if (!session) return;
    hideReviewError();
    closeMoreMenu();
    if (session.queue.length === 0) {
      session.current = null;
      finishSession();
      return;
    }
    session.current = session.queue.shift();
    session.flipped = false;
    submitting = false;
    renderCurrentCard();
  }

  function updateProgress() {
    if (!session) return;
    const total = session.totalUnique || 0;
    const completed = session.completedIds.size;
    const currentIndex = Math.min(completed + 1, total);
    const pct = total > 0 ? Math.round((completed / total) * 100) : 0;

    elSessionTitle.textContent = session.title;
    elProgressText.textContent = `${currentIndex} / ${total}`;
    elProgressBar.style.width = `${pct}%`;
    elProgressTrack.setAttribute('aria-valuenow', String(pct));

    elLearningCounts.forEach((el) => { el.textContent = String(session.learningCount); });
    elKnownCounts.forEach((el) => { el.textContent = String(session.knownCount); });
  }

  function renderCurrentCard() {
    const card = session.current;
    if (!card) return;
    updateProgress();

    elCard.classList.remove('is-flipped');
    elCard.setAttribute('aria-pressed', 'false');
    resetCardDrag();

    const metaParts = [SOURCE_LABELS[card.source] || 'Kartu'];
    if (card.topic_name) metaParts.push(card.topic_name);
    const metaText = metaParts.join(' · ');
    elFrontMeta.textContent = metaText;
    elBackMeta.textContent = metaText;

    renderMarkdownWithMath(elFrontContent, card.front_md || '');
    renderMarkdownWithMath(elBackContent, card.back_md || '');

    fitCardTextSize(elFrontContent, ['fc-size-xl', 'fc-size-lg', 'fc-size-md', 'fc-size-sm']);
    fitCardTextSize(elBackContent, ['fc-size-lg', 'fc-size-md', 'fc-size-sm']);
    setRatingDisabled(false);
  }

  function fitCardTextSize(contentEl, tiers) {
    const bodyEl = contentEl.parentElement;
    if (!bodyEl) return;
    tiers.forEach((cls) => contentEl.classList.remove(cls));
    for (let i = 0; i < tiers.length; i++) {
      contentEl.classList.add(tiers[i]);
      if (bodyEl.scrollHeight <= bodyEl.clientHeight + 2) {
        return;
      }
      if (i < tiers.length - 1) {
        contentEl.classList.remove(tiers[i]);
      }
    }
  }

  function toggleFlip() {
    if (!session || !session.current || submitting) return;
    session.flipped = !session.flipped;
    elCard.classList.toggle('is-flipped', session.flipped);
    elCard.setAttribute('aria-pressed', session.flipped ? 'true' : 'false');
  }

  function setRatingDisabled(disabled) {
    ratingButtons.forEach((btn) => { btn.disabled = disabled; });
    if (btnMoreRatings) btnMoreRatings.disabled = disabled;
  }

  async function rateCard(rating) {
    if (!session || !session.current || submitting) return;
    if (!['again', 'hard', 'good', 'easy'].includes(rating)) return;

    const card = session.current;
    submitting = true;
    hideReviewError();
    setRatingDisabled(true);

    try {
      await window.NalikAPI.post(`/api/flashcards/${card.id}/review`, { rating });
    } catch (err) {
      submitting = false;
      setRatingDisabled(false);
      showReviewError(err.message);
      return;
    }

    if (rating === 'again') {
      session.learningCount += 1;
      session.againCards.set(card.id, card);
      session.queue.push(card);
    } else {
      session.knownCount += 1;
      session.knownIds.add(card.id);
      session.completedIds.add(card.id);
    }

    submitting = false;
    window.NalikShell.refreshFlashcardBadge();
    advanceToNext();
  }

  function finishSession() {
    if (!session) return;
    const totalUnique = session.totalUnique;
    const knownCount = session.knownIds.size;
    const learningCardsCount = session.againCards.size;

    elDoneTotal.textContent = `${totalUnique} kartu dalam sesi ini telah selesai dipelajari.`;
    elDoneKnown.textContent = String(knownCount);
    elDoneLearning.textContent = String(learningCardsCount);

    const hasLearning = learningCardsCount > 0;
    btnRepeatLearning.classList.toggle('hidden', !hasLearning);
    btnRepeatLearning.classList.toggle('inline-flex', hasLearning);

    showView('done');
    window.NalikShell.refreshFlashcardBadge();
  }

  async function exitReview() {
    session = null;
    closeMoreMenu();
    if (returnToViewAfterReview === 'set' && activeTopicId) {
      await openSet(activeTopicId);
    } else {
      await loadSummary();
      showView('main');
    }
    window.NalikShell.refreshFlashcardBadge();
  }

  function bindCardSwipe() {
    const prefersReducedMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    elCard.addEventListener('pointerdown', (e) => {
      if (e.pointerType === 'mouse' && e.button !== 0) return;
      if (!session || !session.current || submitting) return;
      dragState = {
        id: e.pointerId,
        startX: e.clientX,
        startY: e.clientY,
        dx: 0,
        dy: 0,
        dragging: false,
      };
      elCard.style.transition = 'none';
    });

    elCard.addEventListener('pointermove', (e) => {
      if (!dragState || e.pointerId !== dragState.id) return;
      dragState.dx = e.clientX - dragState.startX;
      dragState.dy = e.clientY - dragState.startY;
      if (!dragState.dragging) {
        if (Math.abs(dragState.dx) > 14 && Math.abs(dragState.dx) > Math.abs(dragState.dy) * 1.2) {
          dragState.dragging = true;
        } else {
          return;
        }
      }

      if (!prefersReducedMotion) {
        const moveX = dragState.dx * 0.45;
        const rot = Math.max(-8, Math.min(8, dragState.dx * 0.03));
        elCard.style.transform = `translateX(${moveX}px) rotate(${rot}deg)`;
      }

      if (Math.abs(dragState.dx) > 30) {
        const isRight = dragState.dx > 0;
        elSwipeHint.textContent = isRight ? 'Sudah tahu' : 'Masih belajar';
        elSwipeHint.className = isRight
          ? 'pointer-events-none absolute top-4 left-1/2 -translate-x-1/2 z-20 px-3 py-1 rounded-full text-xs font-bold bg-[#34A867] text-[#111210]'
          : 'pointer-events-none absolute top-4 left-1/2 -translate-x-1/2 z-20 px-3 py-1 rounded-full text-xs font-bold bg-[#E05260] text-[#111210]';
      } else {
        elSwipeHint.className = 'hidden';
      }
    });

    const endDrag = (e) => {
      if (!dragState || e.pointerId !== dragState.id) return;
      const { dx, dragging } = dragState;
      dragState = null;
      resetCardDrag();
      if (dragging) {
        suppressNextClick = true;
        if (Math.abs(dx) >= 72) {
          rateCard(dx < 0 ? 'again' : 'good');
        }
      }
    };

    elCard.addEventListener('pointerup', endDrag);
    elCard.addEventListener('pointercancel', endDrag);
  }

  function resetCardDrag() {
    elCard.style.transition = 'transform 180ms ease';
    elCard.style.transform = '';
    if (elSwipeHint) elSwipeHint.className = 'hidden';
  }

  function handleKeydown(e) {
    if (view !== 'review' || !session || !session.current) return;
    if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
    const target = e.target;
    const active = document.activeElement;
    if (isTypingTarget(target) || isTypingTarget(active)) return;

    if (e.key === 'Escape') {
      closeMoreMenu();
      return;
    }

    if (e.key === ' ' || e.key === 'Spacebar' || e.code === 'Space' || e.key === 'ArrowUp' || e.key === 'ArrowDown') {
      e.preventDefault();
      toggleFlip();
      return;
    }

    if (e.key === 'ArrowLeft') {
      e.preventDefault();
      rateCard('again');
      return;
    }

    if (e.key === 'ArrowRight') {
      e.preventDefault();
      rateCard('good');
      return;
    }

    const ratingByKey = { '1': 'again', '2': 'hard', '3': 'good', '4': 'easy' };
    if (ratingByKey[e.key]) {
      e.preventDefault();
      rateCard(ratingByKey[e.key]);
    }
  }

  function isTypingTarget(el) {
    if (!el || !el.tagName) return false;
    const tag = el.tagName.toUpperCase();
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true;
    if (el.isContentEditable) return true;
    return typeof el.closest === 'function' && Boolean(el.closest('[contenteditable]:not([contenteditable="false"])'));
  }

  function renderMarkdownWithMath(targetEl, rawMd) {
    const text = String(rawMd || '');
    const mathBlocks = [];
    const protectedText = text
      .replace(/\$\$[\s\S]+?\$\$/g, (m) => {
        const idx = mathBlocks.push(m) - 1;
        return `@@NALIK_MATH_${idx}@@`;
      })
      .replace(/\$(?!\s)([^\n$]+?)(?!\s)\$/g, (m) => {
        const idx = mathBlocks.push(m) - 1;
        return `@@NALIK_MATH_${idx}@@`;
      });

    const parsedHtml = window.marked ? window.marked.parse(protectedText) : window.NalikShell.escapeHTML(protectedText);
    const cleanHtml = window.DOMPurify ? window.DOMPurify.sanitize(parsedHtml) : parsedHtml;
    targetEl.innerHTML = cleanHtml.replace(/@@NALIK_MATH_(\d+)@@/g, (_, idx) => {
      return window.NalikShell.escapeHTML(mathBlocks[Number(idx)] || '');
    });
    if (typeof window.renderMathInElement === 'function') {
      window.renderMathInElement(targetEl, {
        delimiters: [
          { left: '$$', right: '$$', display: true },
          { left: '$', right: '$', display: false },
        ],
        throwOnError: false,
      });
    }
  }

  boot();
})();

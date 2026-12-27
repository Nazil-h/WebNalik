(() => {
  const params = new URLSearchParams(window.location.search);
  const topicId = Number(params.get('id'));

  let topicData = null; // { topic, unit, course, materials }
  let inputMode = 'text';
  let extractedSourceType = 'text';
  let limitReached = false;
  let currentSummaryObj = null;
  let chatSplitEnabled = false;
  let topicCards = [];
  let cardsLoaded = false;
  let editingCardId = null;
  const CHAT_SPLIT_STORAGE_KEY = 'nalik_chat_split';

  const elLoading = document.getElementById('topic-loading');
  const elError = document.getElementById('topic-error');
  const elMain = document.getElementById('topic-main');
  const elLimitBanner = document.getElementById('limit-banner');

  const formText = document.getElementById('form-text-material');
  const formFile = document.getElementById('form-file-material');
  const matTitle = document.getElementById('mat-title');
  const matContent = document.getElementById('mat-content');
  const matCharCount = document.getElementById('mat-char-count');
  const extractBadge = document.getElementById('extract-review-badge');
  const btnCancelExtract = document.getElementById('btn-cancel-extract');
  const textMatError = document.getElementById('text-mat-error');

  const fileTitle = document.getElementById('file-title');
  const fileInput = document.getElementById('file-input');
  const fileInputLabel = document.getElementById('file-input-label');
  const fileMatError = document.getElementById('file-mat-error');
  const fileLoading = document.getElementById('file-loading');
  const btnExtractFile = document.getElementById('btn-extract-file');

  const elMaterialsList = document.getElementById('materials-list');
  const summarySelect = document.getElementById('summary-material-select');
  const summaryError = document.getElementById('summary-error');
  const summaryLoading = document.getElementById('summary-loading');
  const summaryEmpty = document.getElementById('summary-empty');
  const summaryOutput = document.getElementById('summary-output');
  const btnGenSummary = document.getElementById('btn-generate-summary');
  const btnForceSummary = document.getElementById('btn-force-summary');
  const btnCopySummary = document.getElementById('btn-copy-summary');

  const ringkasanSubSummary = document.getElementById('ringkasan-sub-summary');
  const ringkasanSubCards = document.getElementById('ringkasan-sub-cards');
  const topicCardsList = document.getElementById('topic-cards-list');
  const topicCardsEmpty = document.getElementById('topic-cards-empty');
  const topicCardsCount = document.getElementById('topic-cards-count');
  const topicCardsMessage = document.getElementById('topic-cards-message');
  const formManualCard = document.getElementById('form-manual-card');
  const manualCardFront = document.getElementById('manual-card-front');
  const manualCardBack = document.getElementById('manual-card-back');
  const manualCardError = document.getElementById('manual-card-error');
  const btnToggleManualCard = document.getElementById('btn-toggle-manual-card');
  const btnFlashcardMenu = document.getElementById('btn-flashcard-menu');
  const flashcardMenu = document.getElementById('flashcard-menu');

  const chatSplit = document.getElementById('chat-split');
  const btnToggleChatSplit = document.getElementById('btn-toggle-chat-split');
  const chatMaterialTitle = document.getElementById('chat-material-title');
  const chatMaterialContent = document.getElementById('chat-material-content');

  async function boot() {
    const user = await window.NalikShell.init('course');
    if (!user) return;

    if (!topicId) {
      elLoading.classList.add('hidden');
      showGlobalError('ID topik tidak ditemukan pada URL.');
      return;
    }

    initChatSplit();
    bindEvents();
    await Promise.all([loadTopic(), checkAILimit()]);
  }

  function initChatSplit() {
    try {
      chatSplitEnabled = window.localStorage.getItem(CHAT_SPLIT_STORAGE_KEY) === '1';
    } catch {
      chatSplitEnabled = false;
    }
    applyChatSplitState();
    btnToggleChatSplit?.addEventListener('click', () => {
      chatSplitEnabled = !chatSplitEnabled;
      try {
        window.localStorage.setItem(CHAT_SPLIT_STORAGE_KEY, chatSplitEnabled ? '1' : '0');
      } catch {
        // ignore storage errors
      }
      applyChatSplitState();
      if (chatSplitEnabled) renderChatMaterial();
    });
  }

  function applyChatSplitState() {
    chatSplit?.classList.toggle('is-split', chatSplitEnabled);
    if (!btnToggleChatSplit) return;
    btnToggleChatSplit.setAttribute('aria-pressed', chatSplitEnabled ? 'true' : 'false');
    btnToggleChatSplit.textContent = chatSplitEnabled ? 'Sembunyikan teks materi' : 'Tampilkan teks materi';
  }

  function renderChatMaterial() {
    if (!chatMaterialContent) return;
    const select = document.getElementById('chat-material-select');
    const matId = Number(select?.value || 0);
    const mat = (topicData?.materials || []).find((m) => m.id === matId);
    if (!mat) {
      if (chatMaterialTitle) chatMaterialTitle.textContent = '';
      chatMaterialContent.innerHTML = '<p class="text-xs text-[#A3A89E]">Pilih materi untuk menampilkan teksnya di sini.</p>';
      return;
    }
    if (chatMaterialTitle) chatMaterialTitle.textContent = mat.title;
    renderMarkdownWithMath(chatMaterialContent, mat.content_text || '');
  }

  async function checkAILimit() {
    try {
      const data = await window.NalikAPI.get('/api/settings');
      const calls = data.usage_today?.calls || 0;
      const limit = data.settings?.daily_ai_limit || 100;
      limitReached = calls >= limit;
      if (limitReached) {
        elLimitBanner.classList.remove('hidden');
        document.querySelectorAll('[data-ai-btn="true"]').forEach((b) => {
          b.disabled = true;
        });
      }
    } catch {
      // non-fatal
    }
  }

  async function loadTopic() {
    try {
      topicData = await window.NalikAPI.get(`/api/topics/${topicId}`);
      elLoading.classList.add('hidden');
      elMain.classList.remove('hidden');
      renderHeader();
      renderMaterials();
      renderSummarySelector();
      loadTopicCards();
      document.dispatchEvent(new CustomEvent('nalik:topic-loaded', { detail: topicData }));
    } catch (err) {
      elLoading.classList.add('hidden');
      showGlobalError(err.message);
    }
  }

  function bindEvents() {
    // Tabs
    document.querySelectorAll('[data-tab]').forEach((btn) => {
      btn.addEventListener('click', () => switchTab(btn.getAttribute('data-tab')));
    });

    // Status buttons
    document.querySelectorAll('[data-status-btn]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const status = btn.getAttribute('data-status-btn');
        try {
          await window.NalikAPI.post(`/api/topics/${topicId}/status`, { status });
          topicData.topic.status = status;
          renderHeader();
        } catch (err) {
          showGlobalError(err.message);
        }
      });
    });

    // Input mode switch
    document.querySelectorAll('[data-input-mode]').forEach((btn) => {
      btn.addEventListener('click', () => setInputMode(btn.getAttribute('data-input-mode')));
    });

    matContent.addEventListener('input', () => {
      const len = matContent.value.length;
      matCharCount.textContent = `${len.toLocaleString('id-ID')} / 60.000`;
    });

    btnCancelExtract.addEventListener('click', () => {
      extractedSourceType = 'text';
      extractBadge.classList.add('hidden');
      btnCancelExtract.classList.add('hidden');
      matTitle.value = '';
      matContent.value = '';
      matCharCount.textContent = '0 / 60.000';
    });

    formText.addEventListener('submit', async (e) => {
      e.preventDefault();
      textMatError.classList.add('hidden');
      const title = matTitle.value.trim();
      const contentText = matContent.value.trim();
      if (!title || !contentText) {
        textMatError.textContent = 'Judul dan isi materi wajib diisi.';
        textMatError.classList.remove('hidden');
        return;
      }

      const btn = document.getElementById('btn-save-text');
      btn.disabled = true;
      btn.textContent = 'Menyimpan...';
      try {
        await window.NalikAPI.post(`/api/topics/${topicId}/materials`, {
          title,
          source_type: extractedSourceType,
          content_text: contentText,
        });
        extractedSourceType = 'text';
        extractBadge.classList.add('hidden');
        btnCancelExtract.classList.add('hidden');
        matTitle.value = '';
        matContent.value = '';
        matCharCount.textContent = '0 / 60.000';
        await loadTopic();
      } catch (err) {
        textMatError.textContent = err.message;
        textMatError.classList.remove('hidden');
      } finally {
        btn.disabled = false;
        btn.textContent = 'Simpan Materi';
      }
    });

    formFile.addEventListener('submit', async (e) => {
      e.preventDefault();
      fileMatError.classList.add('hidden');
      const files = fileInput.files;
      if (!files || files.length === 0) {
        fileMatError.textContent = 'Pilih minimal satu berkas terlebih dahulu.';
        fileMatError.classList.remove('hidden');
        return;
      }

      const fd = new FormData();
      fd.append('preview', 'true');
      if (fileTitle.value.trim()) {
        fd.append('title', fileTitle.value.trim());
      }
      for (const f of files) {
        fd.append('files', f);
      }

      btnExtractFile.disabled = true;
      fileLoading.classList.remove('hidden');
      try {
        const res = await window.NalikAPI.postForm(`/api/topics/${topicId}/materials`, fd);
        await checkAILimit();
        // Switch to text editor with extracted content for user review/correction
        extractedSourceType = res.source_type || inputMode;
        setInputMode('text');
        matTitle.value = res.title || '';
        matContent.value = res.extracted_text || '';
        matCharCount.textContent = `${matContent.value.length.toLocaleString('id-ID')} / 60.000`;
        extractBadge.classList.remove('hidden');
        btnCancelExtract.classList.remove('hidden');
        fileInput.value = '';
        fileTitle.value = '';
      } catch (err) {
        fileMatError.textContent = err.message;
        fileMatError.classList.remove('hidden');
        await checkAILimit();
      } finally {
        fileLoading.classList.add('hidden');
        if (!limitReached) btnExtractFile.disabled = false;
      }
    });

    summarySelect.addEventListener('change', () => {
      renderSelectedSummary();
    });

    btnGenSummary.addEventListener('click', () => requestSummary(false));
    btnForceSummary.addEventListener('click', () => requestSummary(true));
    btnCopySummary.addEventListener('click', copySummaryMarkdown);

    // Ringkasan sub-tabs (Ringkasan / Kartu)
    document.querySelectorAll('[data-ringkasan-tab]').forEach((btn) => {
      btn.addEventListener('click', () => setRingkasanTab(btn.getAttribute('data-ringkasan-tab')));
    });

    // Buat flashcard menu
    btnFlashcardMenu?.addEventListener('click', (e) => {
      e.stopPropagation();
      toggleFlashcardMenu();
    });
    document.addEventListener('click', (e) => {
      if (!flashcardMenu || flashcardMenu.classList.contains('hidden')) return;
      if (btnFlashcardMenu?.contains(e.target) || flashcardMenu.contains(e.target)) return;
      closeFlashcardMenu();
    });
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') closeFlashcardMenu();
    });
    document.querySelectorAll('[data-generate-flashcard]').forEach((btn) => {
      btn.addEventListener('click', () => generateFlashcards(btn.getAttribute('data-generate-flashcard')));
    });

    // Manual card form
    btnToggleManualCard?.addEventListener('click', () => {
      const willOpen = formManualCard.classList.contains('hidden');
      formManualCard.classList.toggle('hidden', !willOpen);
      btnToggleManualCard.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      if (willOpen) {
        manualCardError.classList.add('hidden');
        manualCardFront.focus();
      }
    });
    document.getElementById('btn-cancel-manual-card')?.addEventListener('click', () => {
      formManualCard.classList.add('hidden');
      btnToggleManualCard?.setAttribute('aria-expanded', 'false');
      manualCardError.classList.add('hidden');
      formManualCard.reset();
    });
    formManualCard?.addEventListener('submit', handleManualCardSubmit);
  }

  function toggleFlashcardMenu() {
    if (!flashcardMenu || !btnFlashcardMenu) return;
    const willOpen = flashcardMenu.classList.contains('hidden');
    flashcardMenu.classList.toggle('hidden', !willOpen);
    btnFlashcardMenu.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
  }

  function closeFlashcardMenu() {
    if (!flashcardMenu || !btnFlashcardMenu) return;
    if (flashcardMenu.classList.contains('hidden')) return;
    flashcardMenu.classList.add('hidden');
    btnFlashcardMenu.setAttribute('aria-expanded', 'false');
  }

  function setRingkasanTab(name) {
    document.querySelectorAll('[data-ringkasan-tab]').forEach((btn) => {
      const active = btn.getAttribute('data-ringkasan-tab') === name;
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
      btn.className = active
        ? 'px-3.5 py-2 rounded-md text-xs font-semibold min-h-[40px] bg-[#222520] text-[#F2EFE9]'
        : 'px-3.5 py-2 rounded-md text-xs font-semibold min-h-[40px] text-[#A3A89E] hover:text-[#F2EFE9]';
    });
    ringkasanSubSummary.classList.toggle('hidden', name !== 'summary');
    ringkasanSubCards.classList.toggle('hidden', name !== 'cards');
    if (name === 'cards') {
      if (!cardsLoaded) loadTopicCards();
      else renderTopicCards();
    }
  }

  function showTopicCardsMessage(text, kind = 'success') {
    if (!topicCardsMessage) return;
    const styles = {
      success: 'bg-[#34A867]/15 border border-[#34A867]/40 text-[#8FE0B0]',
      error: 'bg-[#E05260]/15 border border-[#E05260]/40 text-[#F8B4BA]',
      info: 'bg-[#D99B26]/15 border border-[#D99B26]/40 text-[#F7D794]',
    };
    topicCardsMessage.className = `rounded-lg px-4 py-3 text-xs ${styles[kind] || styles.success}`;
    topicCardsMessage.textContent = text;
  }

  function hideTopicCardsMessage() {
    if (!topicCardsMessage) return;
    topicCardsMessage.classList.add('hidden');
    topicCardsMessage.textContent = '';
  }

  async function loadTopicCards() {
    try {
      const data = await window.NalikAPI.get(`/api/topics/${topicId}/flashcards`);
      topicCards = data.flashcards || [];
      cardsLoaded = true;
      renderTopicCards();
    } catch (err) {
      showTopicCardsMessage(err.message, 'error');
    }
  }

  function renderTopicCards() {
    if (!topicCardsList) return;
    if (topicCardsCount) topicCardsCount.textContent = String(topicCards.length);
    topicCardsEmpty.classList.toggle('hidden', topicCards.length > 0);
    if (editingCardId && !topicCards.some((c) => c.id === editingCardId)) {
      editingCardId = null;
    }

    const badgeMap = {
      summary_formula: { label: 'Rumus', cls: 'bg-[#D99B26]/15 text-[#F7D794]' },
      ai_term: { label: 'Istilah AI', cls: 'bg-[#34A867]/15 text-[#8FE0B0]' },
      manual: { label: 'Manual', cls: 'bg-[#222520] text-[#A3A89E]' },
    };
    const esc = window.NalikShell.escapeHTML;

    topicCardsList.innerHTML = topicCards.map((card) => {
      const badge = badgeMap[card.source] || { label: 'Kartu', cls: 'bg-[#222520] text-[#A3A89E]' };
      const isEditing = editingCardId === card.id;
      const actions = isEditing ? '' : `
        <div class="flex items-center gap-2">
          <button type="button" data-card-edit="${card.id}"
            class="btn-tactile px-3 py-2 rounded-lg bg-[#222520] hover:bg-[#2E322B] text-xs font-medium text-[#F2EFE9] min-h-[44px]">Ubah</button>
          <button type="button" data-card-delete="${card.id}"
            class="btn-tactile px-3 py-2 rounded-lg bg-[#E05260]/15 hover:bg-[#E05260]/25 text-xs font-medium text-[#F8B4BA] min-h-[44px]">Hapus</button>
        </div>
      `;
      const body = isEditing ? `
        <form data-card-edit-form="${card.id}" class="pt-3 border-t border-[#2E322B] space-y-3">
          <div class="flex flex-col gap-1.5">
            <label for="edit-card-front-${card.id}" class="text-xs font-medium text-[#A3A89E]">Sisi depan</label>
            <textarea id="edit-card-front-${card.id}" data-edit-front rows="2"
              class="w-full px-3.5 py-2.5 rounded-lg bg-[#111210] border border-[#2E322B] text-sm text-[#F2EFE9] leading-relaxed">${esc(card.front_md)}</textarea>
          </div>
          <div class="flex flex-col gap-1.5">
            <label for="edit-card-back-${card.id}" class="text-xs font-medium text-[#A3A89E]">Sisi belakang (Markdown dan LaTeX)</label>
            <textarea id="edit-card-back-${card.id}" data-edit-back rows="3"
              class="w-full px-3.5 py-2.5 rounded-lg bg-[#111210] border border-[#2E322B] text-sm text-[#F2EFE9] leading-relaxed">${esc(card.back_md)}</textarea>
          </div>
          <p class="hidden text-xs text-[#F8B4BA]" data-edit-error role="alert"></p>
          <div class="flex justify-end gap-2">
            <button type="button" data-edit-cancel="${card.id}"
              class="btn-tactile px-4 py-2.5 rounded-lg bg-[#222520] hover:bg-[#2E322B] text-xs font-semibold text-[#F2EFE9] min-h-[44px]">Batal</button>
            <button type="submit"
              class="btn-tactile px-5 py-2.5 rounded-lg bg-[#D99B26] hover:bg-[#C2881D] text-sm font-bold text-[#111210] min-h-[44px]">Simpan perubahan</button>
          </div>
        </form>
      ` : `
        <div class="space-y-1.5 pt-3 border-t border-[#2E322B]">
          <div class="text-[11px] font-semibold uppercase tracking-wider text-[#A3A89E]">Depan</div>
          <div id="topic-card-front-${card.id}" class="md-prose text-sm text-[#F2EFE9]"></div>
        </div>
        <div class="space-y-1.5 pt-3 border-t border-[#2E322B]">
          <div class="text-[11px] font-semibold uppercase tracking-wider text-[#A3A89E]">Belakang</div>
          <div id="topic-card-back-${card.id}" class="md-prose text-sm"></div>
        </div>
      `;
      return `
        <article class="rounded-xl bg-[#191B18] border border-[#2E322B] p-4 space-y-2" data-card-id="${card.id}">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-[11px] font-semibold px-2 py-0.5 rounded ${badge.cls}">${badge.label}</span>
              <span class="font-mono-num text-[11px] text-[#A3A89E]">Kotak ${Number(card.box || 0)}</span>
            </div>
            ${actions}
          </div>
          ${body}
        </article>
      `;
    }).join('');

    const byId = new Map(topicCards.map((c) => [c.id, c]));
    topicCardsList.querySelectorAll('.md-prose[id^="topic-card-"]').forEach((el) => {
      const id = Number(el.id.replace(/^topic-card-(front|back)-/, ''));
      const card = byId.get(id);
      if (!card) return;
      const isFront = el.id.startsWith('topic-card-front-');
      renderMarkdownWithMath(el, isFront ? card.front_md : card.back_md);
    });

    topicCardsList.querySelectorAll('[data-card-edit]').forEach((btn) => {
      btn.addEventListener('click', () => {
        editingCardId = Number(btn.getAttribute('data-card-edit'));
        hideTopicCardsMessage();
        renderTopicCards();
      });
    });
    topicCardsList.querySelectorAll('[data-card-delete]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const id = Number(btn.getAttribute('data-card-delete'));
        if (!window.confirm('Hapus kartu ini? Tindakan ini tidak dapat dibatalkan.')) return;
        btn.disabled = true;
        try {
          await window.NalikAPI.del(`/api/flashcards/${id}`);
          if (editingCardId === id) editingCardId = null;
          await loadTopicCards();
          showTopicCardsMessage('Kartu berhasil dihapus.', 'success');
          window.NalikShell.refreshFlashcardBadge();
        } catch (err) {
          showTopicCardsMessage(err.message, 'error');
          btn.disabled = false;
        }
      });
    });
    topicCardsList.querySelectorAll('[data-edit-cancel]').forEach((btn) => {
      btn.addEventListener('click', () => {
        editingCardId = null;
        renderTopicCards();
      });
    });
    topicCardsList.querySelectorAll('[data-card-edit-form]').forEach((form) => {
      form.addEventListener('submit', async (e) => {
        e.preventDefault();
        const id = Number(form.getAttribute('data-card-edit-form'));
        const front = form.querySelector('[data-edit-front]').value.trim();
        const back = form.querySelector('[data-edit-back]').value.trim();
        const errEl = form.querySelector('[data-edit-error]');
        errEl.classList.add('hidden');
        if (!front || !back) {
          errEl.textContent = 'Sisi depan dan belakang wajib diisi.';
          errEl.classList.remove('hidden');
          return;
        }
        const submitBtn = form.querySelector('button[type="submit"]');
        submitBtn.disabled = true;
        try {
          await window.NalikAPI.patch(`/api/flashcards/${id}`, { front_md: front, back_md: back });
          editingCardId = null;
          await loadTopicCards();
          showTopicCardsMessage('Perubahan kartu berhasil disimpan.', 'success');
        } catch (err) {
          errEl.textContent = err.message;
          errEl.classList.remove('hidden');
          submitBtn.disabled = false;
        }
      });
    });
  }

  async function handleManualCardSubmit(e) {
    e.preventDefault();
    manualCardError.classList.add('hidden');
    const front = manualCardFront.value.trim();
    const back = manualCardBack.value.trim();
    if (!front || !back) {
      manualCardError.textContent = 'Sisi depan dan belakang wajib diisi.';
      manualCardError.classList.remove('hidden');
      return;
    }
    const btn = document.getElementById('btn-save-manual-card');
    btn.disabled = true;
    btn.textContent = 'Menyimpan...';
    try {
      await window.NalikAPI.post(`/api/topics/${topicId}/flashcards`, {
        front_md: front,
        back_md: back,
      });
      formManualCard.reset();
      formManualCard.classList.add('hidden');
      btnToggleManualCard?.setAttribute('aria-expanded', 'false');
      await loadTopicCards();
      showTopicCardsMessage('Kartu manual berhasil ditambahkan.', 'success');
      window.NalikShell.refreshFlashcardBadge();
    } catch (err) {
      manualCardError.textContent = err.message;
      manualCardError.classList.remove('hidden');
    } finally {
      btn.disabled = false;
      btn.textContent = 'Simpan kartu';
    }
  }

  function setGenerateFlashcardsDisabled(disabled) {
    document.querySelectorAll('[data-generate-flashcard]').forEach((btn) => {
      const isTerms = btn.getAttribute('data-generate-flashcard') === 'terms';
      if (isTerms && limitReached) {
        btn.disabled = true;
        return;
      }
      btn.disabled = disabled;
    });
  }

  async function generateFlashcards(kind) {
    closeFlashcardMenu();
    setRingkasanTab('cards');
    const isTerms = kind === 'terms';
    setGenerateFlashcardsDisabled(true);
    hideTopicCardsMessage();
    showTopicCardsMessage(
      isTerms ? 'Sedang membuat kartu istilah dengan AI...' : 'Sedang membuat kartu rumus dari ringkasan...',
      'info'
    );
    try {
      const res = await window.NalikAPI.post(`/api/topics/${topicId}/flashcards/generate`, { mode: kind });
      await loadTopicCards();
      if (isTerms) await checkAILimit();
      window.NalikShell.refreshFlashcardBadge();
      const label = isTerms ? 'Kartu istilah' : 'Kartu rumus';
      showTopicCardsMessage(
        `${label} selesai dibuat: ${Number(res.created || 0)} kartu baru, ${Number(res.skipped || 0)} dilewati karena sudah ada.`,
        'success'
      );
    } catch (err) {
      if (isTerms) await checkAILimit();
      showTopicCardsMessage(err.message, 'error');
    } finally {
      setGenerateFlashcardsDisabled(false);
    }
  }

  function switchTab(tabName) {
    document.querySelectorAll('[data-tab]').forEach((btn) => {
      const active = btn.getAttribute('data-tab') === tabName;
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
      btn.className = active
        ? 'px-4 py-3 text-sm font-semibold border-b-2 border-[#D99B26] text-[#F2EFE9] whitespace-nowrap min-h-[44px]'
        : 'px-4 py-3 text-sm font-semibold border-b-2 border-transparent text-[#A3A89E] hover:text-[#F2EFE9] whitespace-nowrap min-h-[44px]';
    });
    document.getElementById('panel-materi').classList.toggle('hidden', tabName !== 'materi');
    document.getElementById('panel-ringkasan').classList.toggle('hidden', tabName !== 'ringkasan');
    document.getElementById('panel-latihan').classList.toggle('hidden', tabName !== 'latihan');
    document.getElementById('panel-tanya').classList.toggle('hidden', tabName !== 'tanya');
  }

  function setInputMode(mode) {
    inputMode = mode;
    document.querySelectorAll('[data-input-mode]').forEach((btn) => {
      const active = btn.getAttribute('data-input-mode') === mode;
      btn.className = active
        ? 'px-3 py-1.5 rounded-md text-xs font-semibold bg-[#222520] text-[#F2EFE9] min-h-[36px]'
        : 'px-3 py-1.5 rounded-md text-xs font-semibold text-[#A3A89E] hover:text-[#F2EFE9] min-h-[36px]';
    });

    if (mode === 'text') {
      formText.classList.remove('hidden');
      formFile.classList.add('hidden');
    } else {
      formText.classList.add('hidden');
      formFile.classList.remove('hidden');
      fileMatError.classList.add('hidden');
      if (mode === 'pdf') {
        fileInput.setAttribute('accept', 'application/pdf');
        fileInput.removeAttribute('multiple');
        fileInputLabel.textContent = 'Pilih berkas PDF (maks. 10 MB, sekitar 20 halaman)';
      } else {
        fileInput.setAttribute('accept', 'image/jpeg,image/png,image/webp');
        fileInput.setAttribute('multiple', 'multiple');
        fileInputLabel.textContent = 'Pilih foto materi (bisa lebih dari satu, maks. 10 MB/foto)';
      }
    }
  }

  function renderHeader() {
    document.getElementById('crumb-course').textContent = topicData.course.name;
    document.getElementById('crumb-unit').textContent = topicData.unit.name;
    document.getElementById('topic-title').textContent = topicData.topic.name;

    const status = topicData.topic.status;
    document.querySelectorAll('[data-status-btn]').forEach((btn) => {
      const st = btn.getAttribute('data-status-btn');
      const isActive = st === status;
      if (st === 'done') {
        btn.className = `btn-tactile px-3.5 py-2 rounded-lg border text-xs font-semibold min-h-[40px] ${
          isActive ? 'bg-[#34A867] border-[#34A867] text-[#111210]' : 'bg-[#191B18] border-[#2E322B] text-[#A3A89E] hover:text-[#F2EFE9]'
        }`;
      } else if (st === 'doing') {
        btn.className = `btn-tactile px-3.5 py-2 rounded-lg border text-xs font-semibold min-h-[40px] ${
          isActive ? 'bg-[#D99B26] border-[#D99B26] text-[#111210]' : 'bg-[#191B18] border-[#2E322B] text-[#A3A89E] hover:text-[#F2EFE9]'
        }`;
      } else {
        btn.className = `btn-tactile px-3.5 py-2 rounded-lg border text-xs font-semibold min-h-[40px] ${
          isActive ? 'bg-[#565C52] border-[#565C52] text-[#F2EFE9]' : 'bg-[#191B18] border-[#2E322B] text-[#A3A89E] hover:text-[#F2EFE9]'
        }`;
      }
    });
  }

  function renderMaterials() {
    const list = topicData.materials || [];
    if (list.length === 0) {
      elMaterialsList.innerHTML = `
        <div class="rounded-xl bg-[#191B18] border border-dashed border-[#2E322B] p-8 text-center">
          <p class="text-sm text-[#A3A89E]">Belum ada materi pada topik ini. Tempel teks atau unggah PDF/foto di atas.</p>
        </div>
      `;
      return;
    }

    const badgeMap = { text: 'Teks', pdf: 'PDF', image: 'Foto' };
    elMaterialsList.innerHTML = list.map((m) => `
      <article class="py-5 space-y-3">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div class="flex items-center gap-2 mb-1">
              <span class="font-mono-num text-[11px] font-semibold px-2 py-0.5 rounded bg-[#222520] text-[#A3A89E]">
                ${badgeMap[m.source_type] || m.source_type}
              </span>
              <span class="font-mono-num text-[11px] text-[#A3A89E]">${m.content_text.length.toLocaleString('id-ID')} karakter</span>
            </div>
            <h3 class="text-base font-bold text-[#F2EFE9]">${window.NalikShell.escapeHTML(m.title)}</h3>
          </div>
          <div class="flex items-center gap-2">
            <button type="button" data-mat-summarize="${m.id}" class="btn-tactile px-3.5 py-2 rounded-lg bg-[#D99B26]/15 hover:bg-[#D99B26]/25 text-xs font-semibold text-[#F7D794] min-h-[38px]">
              ${m.summary ? 'Lihat Ringkasan' : 'Ringkas'}
            </button>
            <button type="button" data-mat-delete="${m.id}" class="btn-tactile px-3.5 py-2 rounded-lg bg-[#E05260]/15 hover:bg-[#E05260]/25 text-xs font-medium text-[#F8B4BA] min-h-[38px]">
              Hapus
            </button>
          </div>
        </div>
        <details class="group">
          <summary class="text-xs font-medium text-[#A3A89E] hover:text-[#F2EFE9] select-none py-1">
            Tampilkan isi materi
          </summary>
          <div id="mat-body-${m.id}" class="md-prose mt-3 pt-3 border-t border-[#2E322B] text-sm"></div>
        </details>
      </article>
    `).join('');

    list.forEach((m) => {
      const container = document.getElementById(`mat-body-${m.id}`);
      if (container) renderMarkdownWithMath(container, m.content_text);
    });

    elMaterialsList.querySelectorAll('[data-mat-summarize]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const id = Number(btn.getAttribute('data-mat-summarize'));
        summarySelect.value = String(id);
        switchTab('ringkasan');
        const mat = list.find((x) => x.id === id);
        if (mat && mat.summary) {
          renderSelectedSummary();
        } else {
          requestSummary(false);
        }
      });
    });

    elMaterialsList.querySelectorAll('[data-mat-delete]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const id = Number(btn.getAttribute('data-mat-delete'));
        try {
          await window.NalikAPI.del(`/api/materials/${id}`);
          await loadTopic();
        } catch (err) {
          showGlobalError(err.message);
        }
      });
    });
  }

  function renderSummarySelector() {
    const list = topicData.materials || [];
    if (list.length === 0) {
      summarySelect.innerHTML = '<option value="">Belum ada materi</option>';
      btnGenSummary.disabled = true;
      btnForceSummary.disabled = true;
      renderSelectedSummary();
      return;
    }

    const prev = summarySelect.value;
    summarySelect.innerHTML = list.map((m) =>
      `<option value="${m.id}">${window.NalikShell.escapeHTML(m.title)}</option>`
    ).join('');
    if (prev && list.some((m) => String(m.id) === prev)) {
      summarySelect.value = prev;
    }
    if (!limitReached) {
      btnGenSummary.disabled = false;
      btnForceSummary.disabled = false;
    }
    renderSelectedSummary();
  }

  function renderSelectedSummary() {
    summaryError.classList.add('hidden');
    const id = Number(summarySelect.value);
    const mat = (topicData.materials || []).find((m) => m.id === id);
    if (!mat || !mat.summary) {
      currentSummaryObj = null;
      summaryOutput.classList.add('hidden');
      btnCopySummary.classList.add('hidden');
      summaryEmpty.classList.remove('hidden');
      return;
    }

    summaryEmpty.classList.add('hidden');
    renderSummaryRecord(mat.summary);
  }

  async function requestSummary(force) {
    const id = Number(summarySelect.value);
    if (!id) return;

    summaryError.classList.add('hidden');
    summaryEmpty.classList.add('hidden');
    summaryOutput.classList.add('hidden');
    summaryLoading.classList.remove('hidden');
    btnGenSummary.disabled = true;
    btnForceSummary.disabled = true;

    try {
      const res = await window.NalikAPI.post(`/api/materials/${id}/summary`, { force });
      await checkAILimit();
      const mat = (topicData.materials || []).find((m) => m.id === id);
      if (mat) mat.summary = res.summary;
      renderMaterials();
      renderSummaryRecord(res.summary);
    } catch (err) {
      summaryError.textContent = err.message;
      summaryError.classList.remove('hidden');
      await checkAILimit();
    } finally {
      summaryLoading.classList.add('hidden');
      if (!limitReached) {
        btnGenSummary.disabled = false;
        btnForceSummary.disabled = false;
      }
    }
  }

  function renderSummaryRecord(rec) {
    const content = typeof rec.content === 'string' ? JSON.parse(rec.content) : rec.content;
    currentSummaryObj = content;
    btnCopySummary.classList.remove('hidden');
    summaryOutput.classList.remove('hidden');

    const cacheLabel = rec.cached ? 'Dari cache' : 'Baru dibuat';
    const cacheCls = rec.cached
      ? 'text-[#34A867]'
      : 'text-[#D99B26]';

    const sectionsHTML = (content.sections || []).map((sec, idx) => `
      <div class="pt-5 border-t border-[#2E322B] space-y-2.5">
        <h3 class="text-base font-bold text-[#F2EFE9]">${window.NalikShell.escapeHTML(sec.heading)}</h3>
        <div id="sum-sec-${idx}" class="md-prose text-sm"></div>
      </div>
    `).join('');

    const formulasHTML = (content.formulas && content.formulas.length > 0) ? `
      <div class="pt-5 border-t border-[#2E322B] space-y-3">
        <h3 class="text-sm font-bold text-[#A3A89E]">Rumus Penting</h3>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
          ${content.formulas.map((f, idx) => `
            <div class="rounded-xl bg-[#191B18] border border-[#2E322B] p-4 space-y-2">
              <div class="text-sm font-semibold text-[#F2EFE9]">${window.NalikShell.escapeHTML(f.name)}</div>
              <div id="sum-formula-${idx}" class="formula-block px-3 py-2.5 text-center overflow-x-auto text-[#F2EFE9]"></div>
              <div id="sum-sym-${idx}" class="md-prose text-xs text-[#A3A89E]"></div>
            </div>
          `).join('')}
        </div>
      </div>
    ` : '';

    const keywordsHTML = (content.keywords && content.keywords.length > 0) ? `
      <div class="pt-5 border-t border-[#2E322B] space-y-2.5">
        <h3 class="text-sm font-bold text-[#A3A89E]">Kata Kunci</h3>
        <div class="flex flex-wrap gap-2">
          ${content.keywords.map((kw) => `
            <span class="px-2.5 py-1 rounded-md bg-[#222520] text-xs font-medium text-[#F2EFE9]">
              ${window.NalikShell.escapeHTML(kw)}
            </span>
          `).join('')}
        </div>
      </div>
    ` : '';

    summaryOutput.innerHTML = `
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-xl font-bold text-[#F2EFE9]">${window.NalikShell.escapeHTML(content.title)}</h2>
        <div class="flex items-center gap-3 font-mono-num text-xs">
          <span class="font-semibold ${cacheCls}">${cacheLabel}</span>
          <span class="text-[#A3A89E]">${window.NalikShell.escapeHTML(rec.provider)} · ${window.NalikShell.escapeHTML(rec.prompt_version)}</span>
        </div>
      </div>
      <div class="space-y-5">${sectionsHTML}</div>
      ${formulasHTML}
      ${keywordsHTML}
    `;

    (content.sections || []).forEach((sec, idx) => {
      const el = document.getElementById(`sum-sec-${idx}`);
      if (el) {
        const bulletsMd = (sec.bullets || []).map((b) => `- ${b}`).join('\n');
        renderMarkdownWithMath(el, bulletsMd);
      }
    });

    (content.formulas || []).forEach((f, idx) => {
      const fEl = document.getElementById(`sum-formula-${idx}`);
      if (fEl) {
        const cleanLatex = String(f.latex || '').replace(/^\$\$|\$\$$/g, '').trim();
        fEl.textContent = `$$${cleanLatex}$$`;
        applyKaTeX(fEl);
      }
      const sEl = document.getElementById(`sum-sym-${idx}`);
      if (sEl) renderMarkdownWithMath(sEl, f.symbols || '');
    });
  }

  async function copySummaryMarkdown() {
    if (!currentSummaryObj) return;
    const lines = [`# ${currentSummaryObj.title}\n`];
    for (const sec of currentSummaryObj.sections || []) {
      lines.push(`## ${sec.heading}`);
      for (const b of sec.bullets || []) lines.push(`- ${b}`);
      lines.push('');
    }
    if (currentSummaryObj.formulas?.length) {
      lines.push('## Rumus Penting');
      for (const f of currentSummaryObj.formulas) {
        lines.push(`- **${f.name}**: $$${f.latex}$$ (${f.symbols})`);
      }
      lines.push('');
    }
    if (currentSummaryObj.keywords?.length) {
      lines.push(`**Kata kunci:** ${currentSummaryObj.keywords.join(', ')}`);
    }
    try {
      await navigator.clipboard.writeText(lines.join('\n'));
      const orig = btnCopySummary.textContent;
      btnCopySummary.textContent = 'Tersalin';
      setTimeout(() => { btnCopySummary.textContent = orig; }, 1600);
    } catch {
      // ignore clipboard errors
    }
  }

  function renderMarkdownWithMath(targetEl, rawMd) {
    const text = String(rawMd || '');
    const mathBlocks = [];
    // Protect $$...$$ and $...$ from marked underscore/asterisk parsing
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
    applyKaTeX(targetEl);
  }

  function applyKaTeX(el) {
    if (typeof window.renderMathInElement === 'function') {
      window.renderMathInElement(el, {
        delimiters: [
          { left: '$$', right: '$$', display: true },
          { left: '$', right: '$', display: false },
        ],
        throwOnError: false,
      });
    }
  }

  function showGlobalError(msg) {
    elError.textContent = msg;
    elError.classList.remove('hidden');
  }

  window.NalikTopic = {
    topicId,
    getTopicData: () => topicData,
    renderMarkdownWithMath,
    renderChatMaterial,
    checkAILimit,
    isLimitReached: () => limitReached,
  };

  boot();
})();

(() => {
  let currentQuestions = []; // { id, type, data (parsed), attemptResult? }
  let quizMode = 'single'; // 'single' | 'list'
  let currentIndex = 0;
  let historyItems = [];
  let retrySessionHandled = false;

  const urlParams = new URLSearchParams(window.location.search);
  const retryTag = (urlParams.get('retry_tag') || '').trim();
  const retryScopeAll = urlParams.get('retry_scope') === 'all';

  const quizMatSelect = document.getElementById('quiz-material-select');
  const quizConfigForm = document.getElementById('quiz-config-form');
  const quizError = document.getElementById('quiz-error');
  const quizLoading = document.getElementById('quiz-loading');
  const quizSessionCard = document.getElementById('quiz-session-card');
  const quizSessionTitle = document.getElementById('quiz-session-title');
  const quizSessionProgress = document.getElementById('quiz-session-progress');
  const quizContainer = document.getElementById('quiz-questions-container');
  const quizSingleNav = document.getElementById('quiz-single-nav');
  const quizSummaryBanner = document.getElementById('quiz-summary-banner');
  const btnPrevQ = document.getElementById('btn-prev-q');
  const btnNextQ = document.getElementById('btn-next-q');
  const historyList = document.getElementById('attempts-history-list');
  const btnRetryWrongHistory = document.getElementById('btn-retry-wrong-history');

  const chatMatSelect = document.getElementById('chat-material-select');
  const chatMessages = document.getElementById('chat-messages');
  const chatLoading = document.getElementById('chat-loading');
  const chatError = document.getElementById('chat-error');
  const chatForm = document.getElementById('chat-form');
  const chatInput = document.getElementById('chat-input');
  const btnSendChat = document.getElementById('btn-send-chat');
  const btnClearChat = document.getElementById('btn-clear-chat');

  document.addEventListener('nalik:topic-loaded', (e) => {
    const data = e.detail;
    populateMaterialSelectors(data.materials || []);
    restoreLatestQuiz(data.latest_quiz);
    loadHistory();
    loadChat();
    if (retryTag && !retrySessionHandled) {
      retrySessionHandled = true;
      startRetryTagSession();
    }
  });

  function parseQuestionData(raw) {
    return typeof raw === 'string' ? JSON.parse(raw) : raw;
  }

  function questionFromHistoryAttempt(it) {
    return {
      id: it.question_id,
      type: it.question_type,
      topic_tag: it.topic_tag,
      difficulty: it.difficulty,
      data: parseQuestionData(it.question_data),
      attemptResult: null,
    };
  }

  async function startRetryTagSession() {
    document.querySelector('[data-tab="latihan"]')?.click();
    quizError.classList.add('hidden');

    try {
      let items = [];
      if (retryScopeAll) {
        const res = await window.NalikAPI.get(`/api/attempts/wrong?tag=${encodeURIComponent(retryTag)}`);
        items = (res.questions || []).map(questionFromHistoryAttempt);
      } else {
        const res = await window.NalikAPI.get(
          `/api/topics/${window.NalikTopic.topicId}/attempts?tag=${encodeURIComponent(retryTag)}`
        );
        const latestByQuestion = new Map();
        for (const it of res.attempts || []) {
          if (!latestByQuestion.has(it.question_id)) latestByQuestion.set(it.question_id, it);
        }
        items = Array.from(latestByQuestion.values())
          .filter((it) => it.is_correct === false || it.score < 60)
          .map(questionFromHistoryAttempt);
      }

      if (items.length === 0) {
        quizError.textContent = `Tidak ada soal salah untuk topik "${retryTag}" yang bisa diulang.`;
        quizError.classList.remove('hidden');
        return;
      }

      currentQuestions = items;
      currentIndex = 0;
      quizSessionTitle.textContent = retryScopeAll
        ? `Ulangi Soal yang Salah: ${retryTag} (semua topik)`
        : `Ulangi Soal yang Salah: ${retryTag}`;
      quizSessionCard.classList.remove('hidden');
      renderQuizSession();
      quizSessionCard.scrollIntoView({ behavior: 'smooth', block: 'start' });
    } catch (err) {
      quizError.textContent = err.message;
      quizError.classList.remove('hidden');
    }
  }

  function restoreLatestQuiz(latestQuiz) {
    if (!latestQuiz || !latestQuiz.questions || latestQuiz.questions.length === 0) {
      return;
    }
    // Only restore automatically if we don't already have an active in-memory session
    if (currentQuestions.length > 0) return;

    currentQuestions = latestQuiz.questions.map((q) => {
      const parsedData = typeof q.data === 'string' ? JSON.parse(q.data) : q.data;
      return {
        id: q.id,
        type: q.type,
        topic_tag: q.topic_tag,
        difficulty: q.difficulty,
        data: parsedData,
        attemptResult: q.attempt
          ? {
              attempt: q.attempt,
              explanation_md: parsedData.explanation_md || '',
            }
          : null,
      };
    });

    const firstUnanswered = currentQuestions.findIndex((q) => !q.attemptResult);
    currentIndex = firstUnanswered !== -1 ? firstUnanswered : 0;
    quizSessionTitle.textContent = firstUnanswered !== -1 ? 'Lanjutkan Sesi Latihan' : 'Sesi Latihan Terakhir';
    quizSessionCard.classList.remove('hidden');
    renderQuizSession();
  }

  function populateMaterialSelectors(materials) {
    const html = materials.length
      ? materials.map((m) => `<option value="${m.id}">${window.NalikShell.escapeHTML(m.title)}</option>`).join('')
      : '<option value="">Belum ada materi</option>';

    const prevQuiz = quizMatSelect.value;
    const prevChat = chatMatSelect.value;
    quizMatSelect.innerHTML = html;
    chatMatSelect.innerHTML = html;
    if (prevQuiz && materials.some((m) => String(m.id) === prevQuiz)) quizMatSelect.value = prevQuiz;
    if (prevChat && materials.some((m) => String(m.id) === prevChat)) chatMatSelect.value = prevChat;

    const hasMats = materials.length > 0;
    document.getElementById('btn-generate-quiz').disabled = !hasMats || window.NalikTopic.isLimitReached();
    btnSendChat.disabled = !hasMats || window.NalikTopic.isLimitReached();
  }

  // Quiz mode switcher
  document.querySelectorAll('[data-quiz-mode]').forEach((btn) => {
    btn.addEventListener('click', () => {
      quizMode = btn.getAttribute('data-quiz-mode');
      document.querySelectorAll('[data-quiz-mode]').forEach((b) => {
        const active = b.getAttribute('data-quiz-mode') === quizMode;
        b.className = active
          ? 'px-3 py-1.5 rounded-md text-xs font-semibold bg-[#222520] text-[#F2EFE9] min-h-[36px]'
          : 'px-3 py-1.5 rounded-md text-xs font-semibold text-[#A3A89E] hover:text-[#F2EFE9] min-h-[36px]';
      });
      renderQuizSession();
    });
  });

  btnPrevQ.addEventListener('click', () => {
    if (currentIndex > 0) {
      currentIndex--;
      renderQuizSession();
    }
  });
  btnNextQ.addEventListener('click', () => {
    if (currentIndex < currentQuestions.length - 1) {
      currentIndex++;
      renderQuizSession();
    }
  });

  quizConfigForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    quizError.classList.add('hidden');
    const matId = Number(quizMatSelect.value);
    if (!matId) {
      quizError.textContent = 'Tambahkan materi terlebih dahulu pada tab Materi.';
      quizError.classList.remove('hidden');
      return;
    }

    const count = Number(document.getElementById('quiz-count').value) || 5;
    const difficulty = document.getElementById('quiz-difficulty').value;
    const types = Array.from(document.querySelectorAll('input[name="quiz-type"]:checked')).map((el) => el.value);
    if (types.length === 0) {
      quizError.textContent = 'Pilih minimal satu tipe soal.';
      quizError.classList.remove('hidden');
      return;
    }

    const btn = document.getElementById('btn-generate-quiz');
    btn.disabled = true;
    quizLoading.classList.remove('hidden');
    try {
      const res = await window.NalikAPI.post(`/api/materials/${matId}/quiz`, { count, types, difficulty });
      await window.NalikTopic.checkAILimit();
      currentQuestions = (res.questions || []).map((q) => ({
        id: q.id,
        type: q.type,
        topic_tag: q.topic_tag,
        difficulty: q.difficulty,
        data: typeof q.data === 'string' ? JSON.parse(q.data) : q.data,
        attemptResult: null,
      }));
      currentIndex = 0;
      quizSessionTitle.textContent = 'Sesi Latihan Baru';
      quizSessionCard.classList.remove('hidden');
      renderQuizSession();
    } catch (err) {
      quizError.textContent = err.message;
      quizError.classList.remove('hidden');
      await window.NalikTopic.checkAILimit();
    } finally {
      quizLoading.classList.add('hidden');
      if (!window.NalikTopic.isLimitReached()) btn.disabled = false;
    }
  });

  function renderQuizSession() {
    if (currentQuestions.length === 0) {
      quizSessionCard.classList.add('hidden');
      return;
    }

    const answeredCount = currentQuestions.filter((q) => q.attemptResult).length;
    quizSessionProgress.textContent = `${answeredCount}/${currentQuestions.length} soal diperiksa`;

    const visibleItems = quizMode === 'single'
      ? [{ item: currentQuestions[currentIndex], idx: currentIndex }]
      : currentQuestions.map((item, idx) => ({ item, idx }));

    quizContainer.innerHTML = visibleItems.map(({ item, idx }) => renderQuestionCard(item, idx)).join('');

    visibleItems.forEach(({ item, idx }) => {
      const qEl = document.getElementById(`q-md-${idx}`);
      if (qEl) window.NalikTopic.renderMarkdownWithMath(qEl, item.data.question_md || '');

      if (item.type === 'mcq') {
        (item.data.options || []).forEach((opt, oIdx) => {
          const optEl = document.getElementById(`q-${idx}-opt-${oIdx}`);
          if (optEl) window.NalikTopic.renderMarkdownWithMath(optEl, opt);
        });
      }

      if (item.attemptResult) {
        const fbEl = document.getElementById(`q-fb-${idx}`);
        if (fbEl) window.NalikTopic.renderMarkdownWithMath(fbEl, item.attemptResult.attempt.feedback_md || item.attemptResult.explanation_md || '');
      }
    });

    quizContainer.querySelectorAll('[data-check-q]').forEach((btn) => {
      btn.addEventListener('click', () => checkQuestion(Number(btn.getAttribute('data-check-q'))));
    });

    if (quizMode === 'single') {
      quizSingleNav.classList.remove('hidden');
      btnPrevQ.disabled = currentIndex === 0;
      btnNextQ.disabled = currentIndex >= currentQuestions.length - 1;
    } else {
      quizSingleNav.classList.add('hidden');
    }

    renderSessionSummary();
  }

  function renderQuestionCard(item, idx) {
    const typeLabel = { mcq: 'Pilihan Ganda', calc: 'Hitungan', essay: 'Uraian' }[item.type] || item.type;
    const res = item.attemptResult;

    let inputHTML = '';
    if (item.type === 'mcq') {
      const opts = item.data.options || [];
      inputHTML = `<div class="space-y-2">
        ${opts.map((_, oIdx) => `
          <label class="flex items-start gap-3 p-3 rounded-lg bg-[#111210] border border-[#2E322B] hover:border-[#D99B26]/60 has-[:checked]:border-[#D99B26] has-[:checked]:bg-[#D99B26]/10 cursor-pointer">
            <input type="radio" name="q-radio-${idx}" value="${oIdx}" ${res ? 'disabled' : ''} class="mt-1 text-[#D99B26]">
            <div id="q-${idx}-opt-${oIdx}" class="md-prose text-sm flex-1"></div>
          </label>
        `).join('')}
      </div>
      ${!res ? '<p class="text-[11px] text-[#A3A89E]">tekan 1-4 untuk memilih opsi, Enter untuk memeriksa</p>' : ''}`;
    } else if (item.type === 'calc') {
      const unitHint = item.data.final_answer?.unit ? ` (${window.NalikShell.escapeHTML(item.data.final_answer.unit)})` : '';
      inputHTML = `
        <div class="space-y-3">
          <div class="flex flex-col gap-1.5">
            <label for="q-calc-ans-${idx}" class="text-xs font-medium text-[#A3A89E]">Jawaban akhir${unitHint}</label>
            <input id="q-calc-ans-${idx}" type="text" ${res ? 'disabled' : ''} placeholder="Contoh: 9,81 atau 1,5e-3"
              class="font-mono-num w-full px-4 py-2.5 rounded-lg bg-[#111210] border border-[#2E322B] text-sm text-[#F2EFE9] min-h-[44px]">
          </div>
          <div class="flex flex-col gap-1.5">
            <label for="q-calc-steps-${idx}" class="text-xs font-medium text-[#A3A89E]">Langkah pengerjaan (opsional, diperiksa AI jika diisi)</label>
            <textarea id="q-calc-steps-${idx}" rows="3" ${res ? 'disabled' : ''} placeholder="Tulis langkah perhitungan Anda jika ingin umpan balik..."
              class="w-full px-4 py-2.5 rounded-lg bg-[#111210] border border-[#2E322B] text-sm text-[#F2EFE9]"></textarea>
          </div>
          <p class="text-[11px] text-[#A3A89E]">Dibuat AI, periksa ulang perhitungannya.</p>
        </div>
      `;
    } else {
      inputHTML = `
        <div class="flex flex-col gap-1.5">
          <label for="q-essay-ans-${idx}" class="text-xs font-medium text-[#A3A89E]">Jawaban uraian Anda</label>
          <textarea id="q-essay-ans-${idx}" rows="4" ${res ? 'disabled' : ''} placeholder="Tulis jawaban lengkap berdasarkan materi..."
            class="w-full px-4 py-3 rounded-lg bg-[#111210] border border-[#2E322B] text-sm text-[#F2EFE9]"></textarea>
        </div>
      `;
    }

    let resultHTML = '';
    if (res) {
      const a = res.attempt;
      const isGood = a.is_correct === true || (a.is_correct === null && a.score >= 70);
      const badgeCls = isGood
        ? 'text-[#34A867]'
        : 'text-[#E05260]';
      const label = a.is_correct === true ? 'Benar' : a.is_correct === false ? 'Belum tepat' : `Skor: ${Math.round(a.score)}/100`;

      const missingHTML = (res.missing_points && res.missing_points.length > 0) ? `
        <div class="pt-2">
          <div class="text-xs font-semibold text-[#A3A89E] mb-1">Poin yang terlewat:</div>
          <ul class="list-disc pl-5 text-xs text-[#F8B4BA] space-y-1">
            ${res.missing_points.map((p) => `<li>${window.NalikShell.escapeHTML(p)}</li>`).join('')}
          </ul>
        </div>
      ` : '';

      resultHTML = `
        <div class="pt-3 border-t border-[#2E322B] space-y-2 mt-3">
          <div class="flex items-center justify-between gap-2">
            <span class="font-mono-num text-xs font-bold ${badgeCls}">${label}</span>
            <span class="font-mono-num text-xs text-[#A3A89E]">Nilai: ${Math.round(a.score)}</span>
          </div>
          <div id="q-fb-${idx}" class="md-prose text-xs sm:text-sm"></div>
          ${missingHTML}
        </div>
      `;
    }

    return `
      <div data-question-card="${idx}" tabindex="-1" class="rounded-xl bg-[#191B18] border border-[#2E322B] p-5 space-y-4 focus:outline-none focus-visible:ring-2 focus-visible:ring-[#D99B26]/60">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span class="font-mono-num text-xs font-bold text-[#D99B26]">#${idx + 1}</span>
            <span class="text-xs px-2 py-0.5 rounded bg-[#222520] text-[#F2EFE9]">${typeLabel}</span>
            ${item.topic_tag ? `<span class="text-xs text-[#A3A89E]">${window.NalikShell.escapeHTML(item.topic_tag)}</span>` : ''}
          </div>
          <span class="text-xs text-[#A3A89E]">${window.NalikShell.escapeHTML(item.difficulty || '')}</span>
        </div>

        <div id="q-md-${idx}" class="md-prose text-sm"></div>
        ${inputHTML}

        <div id="q-err-${idx}" class="hidden text-xs text-[#F8B4BA]" role="alert"></div>

        ${!res ? `
          <div class="flex justify-end">
            <button type="button" data-check-q="${idx}" class="btn-tactile px-5 py-2.5 rounded-lg bg-[#D99B26] hover:bg-[#C2881D] text-xs font-bold text-[#111210] min-h-[40px]">
              Periksa
            </button>
          </div>
        ` : resultHTML}
      </div>
    `;
  }

  async function checkQuestion(idx) {
    const item = currentQuestions[idx];
    if (!item) return;
    const errEl = document.getElementById(`q-err-${idx}`);
    errEl.classList.add('hidden');

    const payload = {};
    if (item.type === 'mcq') {
      const checked = document.querySelector(`input[name="q-radio-${idx}"]:checked`);
      if (!checked) {
        errEl.textContent = 'Pilih salah satu opsi terlebih dahulu.';
        errEl.classList.remove('hidden');
        return;
      }
      payload.selected_index = Number(checked.value);
    } else if (item.type === 'calc') {
      const ans = document.getElementById(`q-calc-ans-${idx}`).value.trim();
      if (!ans) {
        errEl.textContent = 'Masukkan jawaban akhir angka.';
        errEl.classList.remove('hidden');
        return;
      }
      payload.answer = ans;
      payload.steps = document.getElementById(`q-calc-steps-${idx}`).value.trim();
    } else {
      const ans = document.getElementById(`q-essay-ans-${idx}`).value.trim();
      if (!ans) {
        errEl.textContent = 'Tulis jawaban uraian terlebih dahulu.';
        errEl.classList.remove('hidden');
        return;
      }
      payload.answer = ans;
    }

    const btn = quizContainer.querySelector(`[data-check-q="${idx}"]`);
    if (btn) {
      btn.disabled = true;
      btn.textContent = 'Memeriksa...';
    }

    try {
      const res = await window.NalikAPI.post(`/api/questions/${item.id}/attempt`, payload);
      item.attemptResult = res;
      await window.NalikTopic.checkAILimit();
      renderQuizSession();
      if (quizMode === 'single') focusQuestionCard(currentIndex);
      loadHistory();
    } catch (err) {
      errEl.textContent = err.message;
      errEl.classList.remove('hidden');
      if (btn) {
        btn.disabled = false;
        btn.textContent = 'Periksa';
      }
    }
  }

  function renderSessionSummary() {
    const allDone = currentQuestions.length > 0 && currentQuestions.every((q) => q.attemptResult);
    if (!allDone) {
      quizSummaryBanner.classList.add('hidden');
      return;
    }

    const totalScore = currentQuestions.reduce((acc, q) => acc + (q.attemptResult.attempt.score || 0), 0);
    const avg = Math.round(totalScore / currentQuestions.length);
    const wrong = currentQuestions.filter((q) => q.attemptResult.attempt.is_correct === false || q.attemptResult.attempt.score < 60);

    quizSummaryBanner.classList.remove('hidden');
    quizSummaryBanner.innerHTML = `
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="text-sm font-bold text-[#F2EFE9]">Sesi Selesai, Skor Rata-rata: <span class="font-mono-num text-[#D99B26]">${avg}/100</span></div>
          <div class="text-xs text-[#A3A89E]">${wrong.length} soal perlu diulang.</div>
        </div>
        ${wrong.length > 0 ? `
          <button id="btn-retry-wrong-session" type="button" class="btn-tactile px-4 py-2 rounded-lg bg-[#D99B26] hover:bg-[#C2881D] text-[#111210] text-xs font-bold min-h-[40px]">
            Ulangi soal yang salah
          </button>
        ` : ''}
      </div>
    `;

    document.getElementById('btn-retry-wrong-session')?.addEventListener('click', () => {
      currentQuestions = wrong.map((q) => ({ ...q, attemptResult: null }));
      currentIndex = 0;
      quizSessionTitle.textContent = 'Ulangi Soal yang Salah';
      renderQuizSession();
    });
  }

  async function loadHistory() {
    try {
      const res = await window.NalikAPI.get(`/api/topics/${window.NalikTopic.topicId}/attempts`);
      historyItems = res.attempts || [];
      renderHistory();
    } catch {
      // ignore
    }
  }

  function renderHistory() {
    const wrongMap = new Map();
    for (const it of historyItems) {
      if (it.is_correct === false || it.score < 60) {
        if (!wrongMap.has(it.question_id)) wrongMap.set(it.question_id, it);
      }
    }
    btnRetryWrongHistory.classList.toggle('hidden', wrongMap.size === 0);

    if (historyItems.length === 0) {
      historyList.innerHTML = `<p class="text-xs text-[#A3A89E]">Belum ada riwayat latihan pada topik ini.</p>`;
      return;
    }

    historyList.innerHTML = historyItems.slice(0, 20).map((it) => {
      const qData = typeof it.question_data === 'string' ? JSON.parse(it.question_data) : it.question_data;
      const badgeCls = (it.is_correct === true || it.score >= 70)
        ? 'text-[#34A867]'
        : 'text-[#E05260]';
      return `
        <div class="py-3.5 flex flex-col sm:flex-row sm:items-center justify-between gap-2">
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <span class="font-mono-num text-[11px] uppercase px-2 py-0.5 rounded bg-[#222520] text-[#A3A89E]">${it.question_type}</span>
              ${it.topic_tag ? `<span class="text-xs text-[#A3A89E]">${window.NalikShell.escapeHTML(it.topic_tag)}</span>` : ''}
            </div>
            <div class="text-xs text-[#F2EFE9] line-clamp-2">${window.NalikShell.escapeHTML(qData.question_md || '')}</div>
          </div>
          <div class="flex items-center gap-3 shrink-0">
            <span class="font-mono-num text-xs font-semibold ${badgeCls}">Skor ${Math.round(it.score)}</span>
          </div>
        </div>
      `;
    }).join('');
  }

  btnRetryWrongHistory.addEventListener('click', () => {
    const wrongMap = new Map();
    for (const it of historyItems) {
      if (it.is_correct === false || it.score < 60) {
        if (!wrongMap.has(it.question_id)) wrongMap.set(it.question_id, it);
      }
    }
    if (wrongMap.size === 0) return;
    currentQuestions = Array.from(wrongMap.values()).map((it) => ({
      id: it.question_id,
      type: it.question_type,
      topic_tag: it.topic_tag,
      difficulty: it.difficulty,
      data: typeof it.question_data === 'string' ? JSON.parse(it.question_data) : it.question_data,
      attemptResult: null,
    }));
    currentIndex = 0;
    quizSessionTitle.textContent = 'Ulangi Soal yang Salah (dari Riwayat)';
    quizSessionCard.classList.remove('hidden');
    renderQuizSession();
    quizSessionCard.scrollIntoView({ behavior: 'smooth', block: 'start' });
  });

  // CHAT
  chatMatSelect.addEventListener('change', loadChat);

  async function loadChat() {
    window.NalikTopic.renderChatMaterial?.();
    const matId = Number(chatMatSelect.value);
    if (!matId) {
      chatMessages.innerHTML = `<p class="text-xs text-[#A3A89E]">Tambahkan materi terlebih dahulu untuk memulai tanya jawab.</p>`;
      return;
    }
    try {
      const res = await window.NalikAPI.get(`/api/materials/${matId}/chat`);
      renderChatMessages(res.messages || []);
    } catch (err) {
      chatError.textContent = err.message;
      chatError.classList.remove('hidden');
    }
  }

  function renderChatMessages(msgs) {
    if (msgs.length === 0) {
      chatMessages.innerHTML = `
        <div class="rounded-xl bg-[#191B18] border border-dashed border-[#2E322B] p-6 text-center">
          <p class="text-xs text-[#A3A89E]">Belum ada percakapan. Ajukan pertanyaan seputar materi ini.</p>
        </div>
      `;
      return;
    }

    chatMessages.innerHTML = msgs.map((m, idx) => {
      if (m.role === 'user') {
        return `
          <div class="flex justify-end">
            <div class="max-w-[85%] rounded-xl rounded-br-sm bg-[#222520] border border-[#D99B26]/40 px-4 py-3 text-sm text-[#F2EFE9]">
              ${window.NalikShell.escapeHTML(m.content)}
            </div>
          </div>
        `;
      }
      return `
        <div class="flex justify-start">
          <div id="chat-msg-${idx}" class="md-prose max-w-[90%] rounded-xl rounded-bl-sm bg-[#191B18] border border-[#2E322B] px-4 py-3 text-sm text-[#F2EFE9]"></div>
        </div>
      `;
    }).join('');

    msgs.forEach((m, idx) => {
      if (m.role === 'assistant') {
        const el = document.getElementById(`chat-msg-${idx}`);
        if (el) window.NalikTopic.renderMarkdownWithMath(el, m.content);
      }
    });
    chatMessages.scrollTop = chatMessages.scrollHeight;
  }

  chatForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    chatError.classList.add('hidden');
    const matId = Number(chatMatSelect.value);
    const msg = chatInput.value.trim();
    if (!matId || !msg) return;

    chatInput.value = '';
    btnSendChat.disabled = true;
    chatLoading.classList.remove('hidden');
    try {
      await window.NalikAPI.post(`/api/materials/${matId}/chat`, { message: msg });
      await window.NalikTopic.checkAILimit();
      await loadChat();
    } catch (err) {
      chatError.textContent = err.message;
      chatError.classList.remove('hidden');
      await window.NalikTopic.checkAILimit();
    } finally {
      chatLoading.classList.add('hidden');
      if (!window.NalikTopic.isLimitReached()) btnSendChat.disabled = false;
    }
  });

  btnClearChat.addEventListener('click', async () => {
    const matId = Number(chatMatSelect.value);
    if (!matId) return;
    try {
      await window.NalikAPI.del(`/api/materials/${matId}/chat`);
      await loadChat();
    } catch (err) {
      chatError.textContent = err.message;
      chatError.classList.remove('hidden');
    }
  });

  function isTypingTarget(el) {
    if (!el || el === document.body) return false;
    const tag = el.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable === true;
  }

  function getActiveQuestionIndex() {
    if (currentQuestions.length === 0) return -1;
    if (quizMode === 'single') return currentIndex;
    const focusedCard = document.activeElement?.closest?.('[data-question-card]');
    if (focusedCard) return Number(focusedCard.getAttribute('data-question-card'));
    const firstUnanswered = currentQuestions.findIndex((q) => !q.attemptResult);
    return firstUnanswered !== -1 ? firstUnanswered : -1;
  }

  function focusQuestionCard(idx) {
    const card = quizContainer.querySelector(`[data-question-card="${idx}"]`);
    if (card) card.focus({ preventScroll: true });
  }

  document.addEventListener('keydown', (e) => {
    if (e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey || e.isComposing) return;
    if (isTypingTarget(document.activeElement) || isTypingTarget(e.target)) return;
    if (quizSessionCard.classList.contains('hidden')) return;
    if (document.getElementById('panel-latihan').classList.contains('hidden')) return;

    if (e.key >= '1' && e.key <= '4' && e.key.length === 1) {
      const idx = getActiveQuestionIndex();
      if (idx < 0) return;
      const item = currentQuestions[idx];
      if (!item || item.type !== 'mcq' || item.attemptResult) return;
      const optIdx = Number(e.key) - 1;
      const opts = item.data?.options || [];
      if (optIdx >= opts.length) return;
      const radio = document.querySelector(`input[name="q-radio-${idx}"][value="${optIdx}"]`);
      if (!radio || radio.disabled) return;
      e.preventDefault();
      radio.checked = true;
      focusQuestionCard(idx);
      return;
    }

    if (e.key === 'Enter') {
      const active = document.activeElement;
      if (active?.closest?.('button, a, summary, select, textarea, input, [contenteditable="true"]')) return;
      if (quizMode === 'list' && !active?.closest?.('[data-question-card]')) return;
      const idx = getActiveQuestionIndex();
      if (idx < 0) return;
      const item = currentQuestions[idx];
      if (!item) return;
      e.preventDefault();
      if (!item.attemptResult) {
        checkQuestion(idx);
        return;
      }
      if (quizMode === 'single' && currentIndex < currentQuestions.length - 1) {
        currentIndex++;
        renderQuizSession();
        focusQuestionCard(currentIndex);
      }
    }
  });
})();

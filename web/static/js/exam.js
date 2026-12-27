(() => {
  const params = new URLSearchParams(window.location.search);
  const FOCUS_STORAGE_KEY = 'nalik_boss_focus_mode';

  // 16x16 pixel-art Boss sprite grid ('.' = transparent, '#' = body, '*' = accent, '@' = core/eyes, '+' = highlight)
  const BOSS_SPRITE_GRID = [
    '....########....',
    '...##########...',
    '..##++++++++##..',
    '..#++++++++++#..',
    '.##++######++##.',
    '.#++#@@@@@@#++#.',
    '.#++#@*##*@#++#.',
    '.#++#@@@@@@#++#.',
    '.##++######++##.',
    '..##++****++##..',
    '.####+****+####.',
    '#++##++##++##++#',
    '#++##++##++##++#',
    '..###..##..###..',
    '..##........##..',
    '.###........###.',
  ];

  const BOSS_THEMES = {
    volt: {
      name: 'Volt Golem',
      palette: { '#': '#334155', '+': '#38bdf8', '*': '#facc15', '@': '#fef08a' },
    },
    matrix: {
      name: 'Matrix Sentinel',
      palette: { '#': '#064e3b', '+': '#059669', '*': '#34d399', '@': '#a7f3d0' },
    },
    glitch: {
      name: 'Glitch Phantom',
      palette: { '#': '#2e1065', '+': '#7c3aed', '*': '#a78bfa', '@': '#ddd6fe' },
    },
  };

  const DIFF_LABELS = {
    mudah: 'Mudah (10 DMG)',
    sedang: 'Sedang (15 DMG)',
    sulit: 'Sulit (20 DMG)',
  };

  const elShell = document.getElementById('exam-shell');
  const elLoading = document.getElementById('exam-loading');
  const elError = document.getElementById('exam-error');
  const elSetup = document.getElementById('exam-setup');
  const elArena = document.getElementById('exam-arena');
  const elResult = document.getElementById('exam-result');

  // Setup elements
  const elXpTotalBadge = document.getElementById('xp-total-badge');
  const elXpCoursesGrid = document.getElementById('xp-courses-grid');
  const elFocusTagBanner = document.getElementById('focus-tag-banner');
  const elSetupCourse = document.getElementById('setup-course');
  const elSetupScopeWrap = document.getElementById('setup-scope-wrap');
  const elSetupScope = document.getElementById('setup-scope');
  const elSetupCount = document.getElementById('setup-count');
  const elSetupEssay = document.getElementById('setup-essay');
  const elStartForm = document.getElementById('exam-start-form');
  const btnStartBoss = document.getElementById('btn-start-boss');
  const presetButtons = Array.from(document.querySelectorAll('[data-preset]'));

  // Arena elements
  const elArenaCourseLabel = document.getElementById('arena-course-label');
  const elArenaProgress = document.getElementById('arena-question-progress');
  const btnToggleFocus = document.getElementById('btn-toggle-focus');
  const btnFinishEarly = document.getElementById('btn-finish-early');
  const elArenaVisualWrap = document.getElementById('arena-visual-wrap');
  const elArenaFocusStrip = document.getElementById('arena-focus-strip');
  const elBossSpriteBox = document.getElementById('boss-sprite-box');
  const elDmgPopup = document.getElementById('dmg-popup');
  const elBossName = document.getElementById('boss-name');
  const elStreakBadge = document.getElementById('streak-badge');
  const elBossHpText = document.getElementById('boss-hp-text');
  const elBossHpBar = document.getElementById('boss-hp-bar');
  const elPlayerHpText = document.getElementById('player-hp-text');
  const elPlayerHpBar = document.getElementById('player-hp-bar');
  const elFocusBossHp = document.getElementById('focus-boss-hp');
  const elFocusPlayerHp = document.getElementById('focus-player-hp');
  const elMundurPanel = document.getElementById('boss-mundur-panel');
  const btnMundurContinue = document.getElementById('btn-mundur-continue');
  const btnMundurFinish = document.getElementById('btn-mundur-finish');
  const elArenaError = document.getElementById('arena-error');

  // Question panel elements
  const elQPanel = document.getElementById('question-panel');
  const elQDiffBadge = document.getElementById('q-diff-badge');
  const elQTagBadge = document.getElementById('q-tag-badge');
  const btnReportQuestion = document.getElementById('btn-report-question');
  const elQCalcNotice = document.getElementById('q-calc-notice');
  const elQText = document.getElementById('q-text');
  const elMcqOptions = document.getElementById('q-mcq-options');
  const elCalcWrap = document.getElementById('q-calc-wrap');
  const elCalcInput = document.getElementById('q-calc-input');
  const elCalcSteps = document.getElementById('q-calc-steps');
  const elEssayWrap = document.getElementById('q-essay-wrap');
  const elEssayInput = document.getElementById('q-essay-input');
  const elFeedbackBox = document.getElementById('q-feedback-box');
  const elFeedbackTitle = document.getElementById('q-feedback-title');
  const elFeedbackBody = document.getElementById('q-feedback-body');
  const btnSubmitAnswer = document.getElementById('btn-submit-answer');
  const btnNextQuestion = document.getElementById('btn-next-question');

  // Result elements
  const elResBossStatus = document.getElementById('res-boss-status');
  const elResSub = document.getElementById('res-sub');
  const elResXp = document.getElementById('res-xp');
  const elResScore = document.getElementById('res-score');
  const elResCorrect = document.getElementById('res-correct');
  const elResWeakTags = document.getElementById('res-weak-tags');
  const elResPostmortemBox = document.getElementById('res-postmortem-box');
  const elResPostmortemText = document.getElementById('res-postmortem-text');
  const elResError = document.getElementById('res-error');
  const btnPostmortem = document.getElementById('btn-postmortem');
  const btnRetryWrong = document.getElementById('btn-retry-wrong');
  const btnPlayAgain = document.getElementById('btn-play-again');

  let courses = [];
  let selectedPreset = params.get('preset') === 'h3' ? 'h3' : 'recall';
  let focusTagParam = params.get('focus_tag') || '';
  let focusMode = localStorage.getItem(FOCUS_STORAGE_KEY) === '1';

  let examState = null;

  async function boot() {
    const user = await window.NalikShell.init('boss_fight');
    if (!user) return;

    bindEvents();
    applyFocusModeUI();
    applyPresetUI();

    try {
      await loadSetupData();
    } catch (err) {
      elLoading.classList.add('hidden');
      showGlobalError(err.message);
      return;
    }

    elLoading.classList.add('hidden');
    showView('setup');
  }

  function bindEvents() {
    presetButtons.forEach((btn) => {
      btn.addEventListener('click', () => {
        selectedPreset = btn.getAttribute('data-preset');
        elSetupCount.value = selectedPreset === 'h3' ? '12' : '5';
        applyPresetUI();
      });
    });

    elSetupCourse.addEventListener('change', () => {
      loadCourseScope(elSetupCourse.value);
    });

    elStartForm.addEventListener('submit', handleStartExam);
    btnToggleFocus.addEventListener('click', () => {
      focusMode = !focusMode;
      localStorage.setItem(FOCUS_STORAGE_KEY, focusMode ? '1' : '0');
      applyFocusModeUI();
    });
    btnFinishEarly.addEventListener('click', submitCurrentExam);
    btnMundurContinue.addEventListener('click', handleContinueExam);
    btnMundurFinish.addEventListener('click', submitCurrentExam);

    btnReportQuestion.addEventListener('click', handleReportQuestion);
    btnSubmitAnswer.addEventListener('click', handleSubmitAnswer);
    btnNextQuestion.addEventListener('click', advanceQuestion);

    btnPostmortem.addEventListener('click', handlePostmortem);
    btnRetryWrong.addEventListener('click', handleRetryWrongQuestions);
    btnPlayAgain.addEventListener('click', async () => {
      await loadSetupData();
      showView('setup');
    });

    document.addEventListener('keydown', handleKeydown);
  }

  function showView(next) {
    elSetup.classList.toggle('hidden', next !== 'setup');
    elArena.classList.toggle('hidden', next !== 'arena');
    elResult.classList.toggle('hidden', next !== 'result');
  }

  function showGlobalError(msg) {
    elError.textContent = msg;
    elError.classList.remove('hidden');
  }

  function hideGlobalError() {
    elError.classList.add('hidden');
    elError.textContent = '';
  }

  function applyPresetUI() {
    presetButtons.forEach((btn) => {
      const active = btn.getAttribute('data-preset') === selectedPreset;
      btn.setAttribute('aria-pressed', active ? 'true' : 'false');
      btn.className = active
        ? 'btn-tactile px-3 py-2.5 rounded-lg text-xs font-bold min-h-[44px] bg-[#D99B26] text-[#111210]'
        : 'btn-tactile px-3 py-2.5 rounded-lg text-xs font-bold min-h-[44px] bg-[#222520] text-[#A3A89E] hover:text-[#F2EFE9]';
    });
    elSetupScopeWrap.classList.toggle('hidden', selectedPreset !== 'recall');
  }

  function applyFocusModeUI() {
    btnToggleFocus.textContent = focusMode ? 'Mode Fokus: Aktif' : 'Mode Fokus: Mati';
    btnToggleFocus.setAttribute('aria-pressed', focusMode ? 'true' : 'false');
    elArenaVisualWrap.classList.toggle('hidden', focusMode);
    elArenaFocusStrip.classList.toggle('hidden', !focusMode);
  }

  async function loadSetupData() {
    hideGlobalError();
    const [courseRes, xpRes] = await Promise.all([
      window.NalikAPI.get('/api/courses'),
      window.NalikAPI.get('/api/xp/summary'),
    ]);
    courses = courseRes.courses || [];
    const esc = window.NalikShell.escapeHTML;

    if (courses.length === 0) {
      elSetupCourse.innerHTML = '<option value="">Belum ada mata kuliah</option>';
      btnStartBoss.disabled = true;
    } else {
      btnStartBoss.disabled = false;
      elSetupCourse.innerHTML = courses
        .map((c) => `<option value="${c.id}">${esc(c.name)}</option>`)
        .join('');
      const paramCourse = params.get('course_id');
      if (paramCourse && courses.some((c) => String(c.id) === String(paramCourse))) {
        elSetupCourse.value = paramCourse;
      }
      await loadCourseScope(elSetupCourse.value);
    }

    if (focusTagParam) {
      elFocusTagBanner.textContent = `Fokus tantangan dari Dashboard: "${focusTagParam}" (preset H-3).`;
      elFocusTagBanner.classList.remove('hidden');
      elSetupCount.value = '12';
    } else {
      elFocusTagBanner.classList.add('hidden');
    }

    // Render XP Summary
    elXpTotalBadge.textContent = `Total XP: ${xpRes.total_xp || 0}`;
    const xpCourses = xpRes.courses || [];
    if (xpCourses.length === 0) {
      elXpCoursesGrid.innerHTML = '<p class="text-xs text-[#A3A89E]">Belum ada mata kuliah.</p>';
    } else {
      elXpCoursesGrid.innerHTML = xpCourses.map((c) => {
        const lvl = c.level || { level: 1, total_xp: 0, xp_in_level: 0, xp_for_next: 100, progress_pct: 0 };
        return `
          <div class="rounded-xl bg-[#191B18] border border-[#2E322B] p-4 space-y-2">
            <div class="flex items-center justify-between gap-2">
              <span class="text-sm font-semibold text-[#F2EFE9] truncate">${esc(c.course_name)}</span>
              <span class="font-pixel text-xs text-[#F7D794] shrink-0">Lv.${lvl.level}</span>
            </div>
            <div class="flex items-center justify-between text-xs text-[#A3A89E] font-mono-num">
              <span>${lvl.total_xp} XP</span>
              <span>${lvl.xp_in_level}/${lvl.xp_for_next}</span>
            </div>
            <div class="h-1.5 rounded-full bg-[#111210] overflow-hidden">
              <div class="h-full rounded-full bg-[#D99B26]" style="width: ${lvl.progress_pct}%"></div>
            </div>
          </div>
        `;
      }).join('');
    }
  }

  async function loadCourseScope(courseId) {
    if (!courseId) {
      elSetupScope.innerHTML = '';
      return;
    }
    try {
      const data = await window.NalikAPI.get(`/api/courses/${courseId}`);
      const units = data.units || [];
      const esc = window.NalikShell.escapeHTML;
      const options = [];
      units.forEach((u) => {
        options.push(`<option value="unit:${u.id}">Unit: ${esc(u.name)}</option>`);
        (u.topics || []).forEach((t) => {
          options.push(`<option value="topic:${t.id}">Topik: ${esc(u.name)} — ${esc(t.name)}</option>`);
        });
      });
      elSetupScope.innerHTML = options.length > 0
        ? options.join('')
        : '<option value="">Belum ada unit/topik</option>';
    } catch {
      elSetupScope.innerHTML = '<option value="">Gagal memuat topik</option>';
    }
  }

  async function handleStartExam(e) {
    e.preventDefault();
    hideGlobalError();
    const courseId = Number(elSetupCourse.value);
    if (!courseId) {
      showGlobalError('Pilih mata kuliah terlebih dahulu.');
      return;
    }

    const payload = {
      preset: selectedPreset,
      count: Number(elSetupCount.value || (selectedPreset === 'h3' ? 12 : 5)),
      include_essay: Boolean(elSetupEssay.checked),
      focus_tag: focusTagParam || '',
    };

    if (selectedPreset === 'recall') {
      const scopeVal = elSetupScope.value || '';
      if (!scopeVal) {
        showGlobalError('Pilih topik atau unit untuk preset Recall.');
        return;
      }
      const [kind, rawId] = scopeVal.split(':');
      if (kind === 'topic') payload.topic_id = Number(rawId);
      else if (kind === 'unit') payload.unit_id = Number(rawId);
    }

    btnStartBoss.disabled = true;
    const origText = btnStartBoss.textContent;
    btnStartBoss.textContent = 'Menyiapkan Boss...';

    try {
      const res = await window.NalikAPI.post(`/api/courses/${courseId}/exam/start`, payload);
      startArenaSession(res.session, res.questions || []);
    } catch (err) {
      showGlobalError(err.message);
    } finally {
      btnStartBoss.disabled = false;
      btnStartBoss.textContent = origText;
    }
  }

  function startArenaSession(session, questions) {
    examState = {
      session,
      questions,
      index: 0,
      selectedMcq: null,
      answeredCurrent: false,
      wrongQuestions: [],
      status: session.status || 'active',
      submitting: false,
    };

    renderBossSprite(session.boss_theme || 'volt');
    elArenaCourseLabel.textContent = `${session.course_name || ''} · ${session.preset === 'h3' ? 'Mode H-3' : 'Mode Recall'}`;
    elMundurPanel.classList.add('hidden');
    elQPanel.classList.remove('hidden');
    elArenaError.classList.add('hidden');
    updateArenaBars();
    showView('arena');
    renderCurrentQuestion();
  }

  function renderBossSprite(themeKey) {
    const theme = BOSS_THEMES[themeKey] || BOSS_THEMES.volt;
    elBossName.textContent = theme.name;

    const rects = [];
    for (let y = 0; y < BOSS_SPRITE_GRID.length; y++) {
      const row = BOSS_SPRITE_GRID[y];
      for (let x = 0; x < row.length; x++) {
        const ch = row[x];
        const color = theme.palette[ch];
        if (color) {
          rects.push(`<rect x="${x}" y="${y}" width="1" height="1" fill="${color}" />`);
        }
      }
    }
    elBossSpriteBox.innerHTML = `<svg viewBox="0 0 16 16" shape-rendering="crispEdges" class="w-full h-full" aria-label="Sprite ${theme.name}">${rects.join('')}</svg>`;
  }

  function updateArenaBars() {
    if (!examState) return;
    const s = examState.session;
    const bossPct = s.boss_hp_max > 0 ? Math.max(0, Math.round((s.boss_hp / s.boss_hp_max) * 100)) : 0;
    const playerPct = Math.max(0, Math.min(100, s.player_hp));

    elBossHpText.textContent = `${s.boss_hp} / ${s.boss_hp_max}`;
    elBossHpBar.style.width = `${bossPct}%`;
    elPlayerHpText.textContent = `${s.player_hp} / 100`;
    elPlayerHpBar.style.width = `${playerPct}%`;

    elFocusBossHp.textContent = `${s.boss_hp} / ${s.boss_hp_max}`;
    elFocusPlayerHp.textContent = `${s.player_hp} / 100`;

    if (s.streak >= 2) {
      elStreakBadge.textContent = `${s.streak}x STREAK`;
      elStreakBadge.classList.remove('hidden');
    } else {
      elStreakBadge.classList.add('hidden');
    }
  }

  function triggerCombatAnim(damage, isCrit, hit) {
    if (focusMode) return;
    const reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    if (hit && damage > 0) {
      elDmgPopup.textContent = isCrit ? `-${damage} CRIT!` : `-${damage}`;
      elDmgPopup.className = `pointer-events-none absolute top-0 left-1/2 font-pixel text-sm sm:text-base font-bold whitespace-nowrap ${isCrit ? 'text-[#FACC15]' : 'text-[#F2EFE9]'} ${reduced ? '' : 'anim-dmg-pop'}`;
      if (!reduced) {
        elBossSpriteBox.classList.remove('anim-boss-hit');
        void elBossSpriteBox.offsetWidth;
        elBossSpriteBox.classList.add('anim-boss-hit');
      }
      if (isCrit && !reduced) {
        elShell.classList.remove('anim-screen-shake');
        void elShell.offsetWidth;
        elShell.classList.add('anim-screen-shake');
      }
    } else if (!hit) {
      elDmgPopup.textContent = '-20 HP';
      elDmgPopup.className = `pointer-events-none absolute top-0 left-1/2 font-pixel text-sm font-bold text-[#E05260] whitespace-nowrap ${reduced ? '' : 'anim-dmg-pop'}`;
    }

    setTimeout(() => {
      elDmgPopup.classList.add('hidden');
    }, 520);
  }

  function renderCurrentQuestion() {
    if (!examState) return;
    const q = examState.questions[examState.index];
    if (!q) {
      submitCurrentExam();
      return;
    }

    examState.selectedMcq = null;
    examState.answeredCurrent = false;
    elArenaError.classList.add('hidden');
    elFeedbackBox.classList.add('hidden');
    btnSubmitAnswer.classList.remove('hidden');
    btnSubmitAnswer.disabled = false;
    btnNextQuestion.classList.add('hidden');
    btnReportQuestion.disabled = false;
    btnReportQuestion.textContent = 'Laporkan soal salah';

    elArenaProgress.textContent = `Soal ${examState.index + 1} / ${examState.questions.length}`;
    elQDiffBadge.textContent = DIFF_LABELS[q.difficulty] || q.difficulty || 'Sedang';
    elQTagBadge.textContent = q.topic_tag || 'Umum';
    elQTagBadge.classList.toggle('hidden', !q.topic_tag);

    elQCalcNotice.classList.toggle('hidden', q.type !== 'calc');
    renderMarkdownWithMath(elQText, q.question_md || '');

    elMcqOptions.classList.toggle('hidden', q.type !== 'mcq');
    elCalcWrap.classList.toggle('hidden', q.type !== 'calc');
    elEssayWrap.classList.toggle('hidden', q.type !== 'essay');

    if (q.type === 'mcq') {
      elMcqOptions.innerHTML = '';
      (q.options || []).forEach((opt, idx) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.setAttribute('data-mcq-idx', String(idx));
        btn.className = 'btn-tactile w-full text-left px-4 py-3 rounded-xl bg-[#111210] hover:bg-[#222520] border border-[#2E322B] flex items-start gap-3 min-h-[48px] transition-colors';

        const keySpan = document.createElement('span');
        keySpan.className = 'font-mono-num text-xs font-bold px-2 py-0.5 rounded bg-[#222520] text-[#A3A89E] shrink-0 mt-0.5';
        keySpan.textContent = String(idx + 1);

        const bodySpan = document.createElement('span');
        bodySpan.className = 'md-prose text-sm text-[#F2EFE9] min-w-0 flex-1';
        renderMarkdownWithMath(bodySpan, opt);

        btn.append(keySpan, bodySpan);
        btn.addEventListener('click', () => selectMcqOption(idx));
        elMcqOptions.appendChild(btn);
      });
    } else if (q.type === 'calc') {
      elCalcInput.value = '';
      elCalcSteps.value = '';
      elCalcInput.focus();
    } else if (q.type === 'essay') {
      elEssayInput.value = '';
      elEssayInput.focus();
    }
  }

  function selectMcqOption(idx) {
    if (!examState || examState.answeredCurrent || examState.submitting) return;
    examState.selectedMcq = idx;
    elMcqOptions.querySelectorAll('[data-mcq-idx]').forEach((btn) => {
      const bIdx = Number(btn.getAttribute('data-mcq-idx'));
      const active = bIdx === idx;
      btn.className = active
        ? 'btn-tactile w-full text-left px-4 py-3 rounded-xl bg-[#D99B26]/15 border border-[#D99B26] flex items-start gap-3 min-h-[48px]'
        : 'btn-tactile w-full text-left px-4 py-3 rounded-xl bg-[#111210] hover:bg-[#222520] border border-[#2E322B] flex items-start gap-3 min-h-[48px]';
    });
  }

  async function handleSubmitAnswer() {
    if (!examState || examState.answeredCurrent || examState.submitting) return;
    const q = examState.questions[examState.index];
    if (!q) return;

    const payload = { question_id: q.id };
    if (q.type === 'mcq') {
      if (examState.selectedMcq === null) {
        showArenaError('Pilih salah satu jawaban terlebih dahulu.');
        return;
      }
      payload.selected_index = examState.selectedMcq;
    } else if (q.type === 'calc') {
      const ans = elCalcInput.value.trim();
      if (!ans) {
        showArenaError('Masukkan angka jawaban akhir.');
        return;
      }
      payload.answer = ans;
      payload.steps = elCalcSteps.value.trim();
    } else if (q.type === 'essay') {
      const ans = elEssayInput.value.trim();
      if (!ans) {
        showArenaError('Jawaban uraian tidak boleh kosong.');
        return;
      }
      payload.answer = ans;
    }

    elArenaError.classList.add('hidden');
    examState.submitting = true;
    btnSubmitAnswer.disabled = true;

    try {
      const res = await window.NalikAPI.post(`/api/exams/${examState.session.id}/answer`, payload);
      examState.answeredCurrent = true;
      const combat = res.combat || {};
      examState.session.player_hp = combat.player_hp ?? examState.session.player_hp;
      examState.session.boss_hp = combat.boss_hp ?? examState.session.boss_hp;
      examState.session.boss_hp_max = combat.boss_hp_max ?? examState.session.boss_hp_max;
      examState.session.streak = combat.streak ?? 0;
      examState.status = combat.status || 'active';

      updateArenaBars();
      triggerCombatAnim(combat.damage || 0, Boolean(combat.is_crit), Boolean(combat.hit));

      if (!combat.hit) {
        examState.wrongQuestions.push(q);
      }

      // Show feedback
      elFeedbackBox.className = combat.hit
        ? 'rounded-xl border border-[#34A867]/40 bg-[#34A867]/10 p-4 space-y-2'
        : 'rounded-xl border border-[#E05260]/40 bg-[#E05260]/10 p-4 space-y-2';
      elFeedbackTitle.className = combat.hit ? 'text-sm font-bold text-[#8FE0B0]' : 'text-sm font-bold text-[#F8B4BA]';
      elFeedbackTitle.textContent = combat.hit
        ? `${combat.attack_type || 'Serangan'} berhasil! (-${combat.damage} HP Boss${combat.is_crit ? ', CRIT!' : ''})`
        : 'Jawaban kurang tepat! Boss menyerang balik (-20 HP).';

      const fbParts = [];
      if (res.attempt?.feedback_md) fbParts.push(res.attempt.feedback_md);
      if (q.type === 'mcq' && res.correct_index !== undefined && res.correct_index !== null) {
        fbParts.push(`**Kunci:** Opsi ${Number(res.correct_index) + 1}`);
      } else if (q.type === 'calc' && res.final_answer) {
        fbParts.push(`**Kunci:** ${res.final_answer.value} ${res.final_answer.unit || ''}`);
      } else if (q.type === 'essay' && res.model_answer) {
        fbParts.push(`**Jawaban Model:** ${res.model_answer}`);
      }
      renderMarkdownWithMath(elFeedbackBody, fbParts.join('\n\n'));
      elFeedbackBox.classList.remove('hidden');

      btnSubmitAnswer.classList.add('hidden');
      if (examState.status === 'boss_mundur') {
        elMundurPanel.classList.remove('hidden');
      } else {
        btnNextQuestion.textContent =
          examState.status === 'boss_defeated' || examState.index >= examState.questions.length - 1
            ? 'Lihat Hasil'
            : 'Soal Berikutnya';
        btnNextQuestion.classList.remove('hidden');
      }
    } catch (err) {
      showArenaError(err.message);
      btnSubmitAnswer.disabled = false;
    } finally {
      examState.submitting = false;
    }
  }

  function advanceQuestion() {
    if (!examState) return;
    if (examState.status === 'boss_defeated' || examState.index >= examState.questions.length - 1) {
      submitCurrentExam();
      return;
    }
    examState.index += 1;
    renderCurrentQuestion();
  }

  async function handleContinueExam() {
    if (!examState) return;
    btnMundurContinue.disabled = true;
    try {
      const res = await window.NalikAPI.post(`/api/exams/${examState.session.id}/continue`, {});
      examState.session.player_hp = res.player_hp ?? 50;
      examState.status = res.status || 'active';
      elMundurPanel.classList.add('hidden');
      updateArenaBars();
      advanceQuestion();
    } catch (err) {
      showArenaError(err.message);
    } finally {
      btnMundurContinue.disabled = false;
    }
  }

  async function handleReportQuestion() {
    if (!examState) return;
    const q = examState.questions[examState.index];
    if (!q) return;
    if (!confirm('Laporkan soal ini salah? Soal akan dikeluarkan dari skor dan HP dihitung ulang.')) return;

    btnReportQuestion.disabled = true;
    try {
      const res = await window.NalikAPI.post(`/api/questions/${q.id}/report`, {});
      if (res.combat) {
        examState.session.player_hp = res.combat.player_hp;
        examState.session.boss_hp = res.combat.boss_hp;
        examState.session.boss_hp_max = res.combat.boss_hp_max;
        examState.session.streak = res.combat.streak;
        updateArenaBars();
      }
      examState.questions.splice(examState.index, 1);
      examState.wrongQuestions = examState.wrongQuestions.filter((wq) => wq.id !== q.id);
      if (examState.questions.length === 0 || examState.index >= examState.questions.length) {
        await submitCurrentExam();
      } else {
        renderCurrentQuestion();
      }
    } catch (err) {
      showArenaError(err.message);
      btnReportQuestion.disabled = false;
    }
  }

  async function submitCurrentExam() {
    if (!examState) return;
    elArenaError.classList.add('hidden');
    try {
      const res = await window.NalikAPI.post(`/api/exams/${examState.session.id}/submit`, {});
      renderResultScreen(res);
    } catch (err) {
      showArenaError(err.message);
    }
  }

  function renderResultScreen(res) {
    const defeated = Boolean(res.boss_defeated);
    elResBossStatus.textContent = defeated ? 'BOSS DIKALAHKAN!' : 'PERTARUNGAN SELESAI';
    elResBossStatus.className = defeated
      ? 'font-pixel text-base sm:text-lg text-[#8FE0B0]'
      : 'font-pixel text-base sm:text-lg text-[#FACC15]';
    elResSub.textContent = defeated
      ? 'Selamat! Anda berhasil menaklukkan Boss pada sesi ini.'
      : 'Sesi selesai. Terus berlatih untuk mengalahkan Boss berikutnya.';

    elResXp.textContent = `+${res.xp_earned || 0} XP`;
    elResScore.textContent = String(Math.round(res.score || 0));
    elResCorrect.textContent = `${res.correct_count || 0} / ${res.total_questions || 0}`;

    const weakTags = res.weak_tags || [];
    const esc = window.NalikShell.escapeHTML;
    if (weakTags.length === 0) {
      elResWeakTags.innerHTML = '<span class="text-xs text-[#A3A89E]">Tidak ada topik yang salah pada sesi ini.</span>';
    } else {
      elResWeakTags.innerHTML = weakTags.map((wt) => `
        <span class="px-3 py-1 rounded-lg bg-[#E05260]/15 border border-[#E05260]/40 text-xs text-[#F8B4BA] font-medium">
          ${esc(wt.topic_tag)} (${wt.wrong_count}x)
        </span>
      `).join('');
    }

    elResPostmortemBox.classList.add('hidden');
    elResError.classList.add('hidden');
    btnPostmortem.disabled = false;
    btnPostmortem.textContent = 'Evaluasi';

    const hasWrong = (examState?.wrongQuestions || []).length > 0;
    btnRetryWrong.classList.toggle('hidden', !hasWrong);

    showView('result');
  }

  async function handlePostmortem() {
    if (!examState) return;
    elResError.classList.add('hidden');
    btnPostmortem.disabled = true;
    btnPostmortem.textContent = 'Menyusun evaluasi...';
    try {
      const res = await window.NalikAPI.post(`/api/exams/${examState.session.id}/postmortem`, {});
      elResPostmortemText.textContent = res.postmortem_md || '';
      elResPostmortemBox.classList.remove('hidden');
      btnPostmortem.textContent = 'Evaluasi selesai';
    } catch (err) {
      elResError.textContent = err.message;
      elResError.classList.remove('hidden');
      btnPostmortem.disabled = false;
      btnPostmortem.textContent = 'Evaluasi';
    }
  }

  function handleRetryWrongQuestions() {
    if (!examState || examState.wrongQuestions.length === 0) return;
    const retryList = examState.wrongQuestions.slice();
    examState.questions = retryList;
    examState.index = 0;
    examState.wrongQuestions = [];
    examState.answeredCurrent = false;
    elMundurPanel.classList.add('hidden');
    showView('arena');
    renderCurrentQuestion();
  }

  function showArenaError(msg) {
    elArenaError.textContent = msg;
    elArenaError.classList.remove('hidden');
  }

  function handleKeydown(e) {
    if (!examState || elArena.classList.contains('hidden')) return;
    if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
    if (isTypingTarget(e.target) || isTypingTarget(document.activeElement)) return;

    const q = examState.questions[examState.index];
    if (!q) return;

    if (!examState.answeredCurrent && q.type === 'mcq' && ['1', '2', '3', '4'].includes(e.key)) {
      const idx = Number(e.key) - 1;
      if (idx < (q.options || []).length) {
        e.preventDefault();
        selectMcqOption(idx);
      }
      return;
    }

    if (e.key === 'Enter') {
      e.preventDefault();
      if (!examState.answeredCurrent) {
        handleSubmitAnswer();
      } else if (!btnNextQuestion.classList.contains('hidden')) {
        advanceQuestion();
      }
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

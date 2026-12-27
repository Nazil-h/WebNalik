(() => {
  const COURSE_COLORS = ['#D99B26', '#34A867', '#2E90D1', '#14B8A6', '#E05260', '#A855F7'];
  const ZIGZAG_PATTERN = [0, -1, 0, 1]; // 0=center, -1=left, 1=right

  let courses = [];
  let activeCourseId = null;
  let activeCourseData = null; // { course, units }
  let selectedTopicId = null;
  let openActionMenu = null;
  let modalSubmitHandler = null;
  let deleteConfirmHandler = null;
  let selectedColor = COURSE_COLORS[0];

  const elTabs = document.getElementById('course-tabs');
  const elLoading = document.getElementById('path-loading');
  const elError = document.getElementById('path-error');
  const elEmpty = document.getElementById('course-empty');
  const elContent = document.getElementById('course-content');
  const elCourseHeader = document.getElementById('course-header');
  const elUnits = document.getElementById('units-container');

  // Drawer elements
  const drawerBackdrop = document.getElementById('topic-drawer-backdrop');
  const drawer = document.getElementById('topic-drawer');
  const drawerUnitLabel = document.getElementById('drawer-unit-label');
  const drawerTopicTitle = document.getElementById('drawer-topic-title');

  // Form modal elements
  const formModalBackdrop = document.getElementById('form-modal-backdrop');
  const formModalTitle = document.getElementById('form-modal-title');
  const formModalLabel = document.getElementById('form-modal-label');
  const formModalName = document.getElementById('form-modal-name');
  const formModalColorGroup = document.getElementById('form-modal-color-group');
  const formModalSwatches = document.getElementById('color-swatches');
  const formModalBossGroup = document.getElementById('form-modal-boss-group');
  const formModalBossTheme = document.getElementById('form-modal-boss-theme');
  const formModalError = document.getElementById('form-modal-error');
  const formModalForm = document.getElementById('form-modal-form');

  // Delete modal elements
  const deleteModalBackdrop = document.getElementById('delete-modal-backdrop');
  const deleteModalTitle = document.getElementById('delete-modal-title');
  const deleteModalMessage = document.getElementById('delete-modal-message');

  async function boot() {
    const user = await window.NalikShell.init('course');
    if (!user) return;

    bindStaticEvents();
    await loadCourses();
  }

  function bindStaticEvents() {
    document.getElementById('btn-add-course').addEventListener('click', openCreateCourseModal);
    document.getElementById('btn-empty-add-course').addEventListener('click', openCreateCourseModal);

    document.getElementById('drawer-close-btn').addEventListener('click', closeDrawer);
    drawerBackdrop.addEventListener('click', closeDrawer);

    document.querySelectorAll('[data-status-btn]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        if (!selectedTopicId) return;
        const status = btn.getAttribute('data-status-btn');
        try {
          await window.NalikAPI.post(`/api/topics/${selectedTopicId}/status`, { status });
          await loadActiveCourse();
          refreshDrawer();
        } catch (err) {
          showError(err.message);
        }
      });
    });

    document.getElementById('drawer-topic-up').addEventListener('click', () => moveTopic(selectedTopicId, 'up'));
    document.getElementById('drawer-topic-down').addEventListener('click', () => moveTopic(selectedTopicId, 'down'));
    document.getElementById('drawer-topic-edit').addEventListener('click', () => {
      const found = findTopic(selectedTopicId);
      if (found) openRenameTopicModal(found.topic);
    });
    document.getElementById('drawer-topic-delete').addEventListener('click', () => {
      const found = findTopic(selectedTopicId);
      if (found) openDeleteTopicModal(found.topic);
    });

    const tabNames = {
      ringkasan: 'Ringkasan',
      latihan: 'Latihan',
      tanya: 'Tanya Materi',
      materi: 'Materi',
    };
    document.querySelectorAll('[data-panel-tab]').forEach((tabBtn) => {
      tabBtn.addEventListener('click', () => {
        document.querySelectorAll('[data-panel-tab]').forEach((b) => {
          b.classList.remove('border-[#2E90D1]', 'text-[#EDF2F7]');
          b.classList.add('border-transparent', 'text-[#94A3B8]');
        });
        tabBtn.classList.add('border-[#2E90D1]', 'text-[#EDF2F7]');
        tabBtn.classList.remove('border-transparent', 'text-[#94A3B8]');
        const key = tabBtn.getAttribute('data-panel-tab');
        document.getElementById('drawer-tab-title').textContent = tabNames[key] || 'Panel Topik';
      });
    });

    document.getElementById('form-modal-cancel').addEventListener('click', closeFormModal);
    formModalForm.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (modalSubmitHandler) await modalSubmitHandler();
    });

    document.getElementById('delete-modal-cancel').addEventListener('click', closeDeleteModal);
    document.getElementById('delete-modal-confirm').addEventListener('click', async () => {
      if (deleteConfirmHandler) await deleteConfirmHandler();
    });

    [elCourseHeader, elUnits].forEach((container) => {
      container.addEventListener('click', handleMenuAreaClick);
      container.addEventListener('keydown', handleMenuKeydown);
      container.addEventListener('focusout', handleMenuFocusOut);
    });

    document.addEventListener('click', (e) => {
      if (openActionMenu && !openActionMenu.root.contains(e.target)) {
        closeActionMenu();
      }
    });

    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        if (openActionMenu) {
          closeActionMenu(true);
          return;
        }
        closeDrawer();
        closeFormModal();
        closeDeleteModal();
      }
    });
  }

  async function loadCourses(preferId = null) {
    elError.classList.add('hidden');
    try {
      const data = await window.NalikAPI.get('/api/courses');
      courses = data.courses || [];
      elLoading.classList.add('hidden');

      if (courses.length === 0) {
        activeCourseId = null;
        activeCourseData = null;
        elTabs.innerHTML = '';
        elContent.classList.add('hidden');
        elEmpty.classList.remove('hidden');
        return;
      }

      elEmpty.classList.add('hidden');
      const targetId = preferId || activeCourseId;
      const exists = courses.some((c) => c.id === targetId);
      activeCourseId = exists ? targetId : courses[0].id;

      renderCourseTabs();
      await loadActiveCourse();
    } catch (err) {
      elLoading.classList.add('hidden');
      showError(err.message);
    }
  }

  function renderCourseTabs() {
    elTabs.innerHTML = courses.map((c) => {
      const isActive = c.id === activeCourseId;
      const cls = isActive
        ? 'bg-[#222520] text-[#F2EFE9] border-[#D99B26]/70'
        : 'bg-[#191B18] text-[#A3A89E] hover:text-[#F2EFE9] border-[#2E322B]';
      return `<button type="button" data-course-tab="${c.id}" class="btn-tactile inline-flex items-center gap-2.5 px-4 py-2 rounded-lg border text-sm font-medium min-h-[44px] ${cls}">
        <span class="w-2.5 h-2.5 rounded-full shrink-0" style="background-color: ${escapeAttr(c.color)}" aria-hidden="true"></span>
        <span>${window.NalikShell.escapeHTML(c.name)}</span>
        <span class="font-mono-num text-xs text-[#A3A89E]">${c.done_topics}/${c.total_topics}</span>
      </button>`;
    }).join('');

    elTabs.querySelectorAll('[data-course-tab]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        activeCourseId = Number(btn.getAttribute('data-course-tab'));
        renderCourseTabs();
        await loadActiveCourse();
      });
    });
  }

  async function loadActiveCourse() {
    if (!activeCourseId) return;
    try {
      const data = await window.NalikAPI.get(`/api/courses/${activeCourseId}`);
      activeCourseData = data;
      // Sync counts in tab list
      const idx = courses.findIndex((c) => c.id === activeCourseId);
      if (idx !== -1) {
        courses[idx].total_topics = data.course.total_topics;
        courses[idx].done_topics = data.course.done_topics;
        renderCourseTabs();
      }
      elContent.classList.remove('hidden');
      renderCourseHeader();
      renderUnits();
    } catch (err) {
      showError(err.message);
    }
  }

  function renderCourseHeader() {
    const c = activeCourseData.course;
    const pct = c.total_topics > 0 ? Math.round((c.done_topics / c.total_topics) * 100) : 0;

    elCourseHeader.innerHTML = `
      <div class="space-y-2 flex-1 min-w-0">
        <div class="flex items-center gap-3 min-w-0">
          <span class="w-3.5 h-3.5 rounded-full shrink-0" style="background-color: ${escapeAttr(c.color)}" aria-hidden="true"></span>
          <h1 class="text-xl sm:text-2xl font-bold tracking-tight text-[#F2EFE9] break-words">${window.NalikShell.escapeHTML(c.name)}</h1>
        </div>
        <div class="flex items-center gap-3 max-w-md">
          <div class="flex-1 h-2 rounded-full bg-[#191B18] overflow-hidden border border-[#2E322B]">
            <div class="h-full rounded-full transition-all duration-300" style="width: ${pct}%; background-color: ${escapeAttr(c.color)}"></div>
          </div>
          <span class="font-mono-num text-xs text-[#A3A89E]">${c.done_topics}/${c.total_topics} topik (${pct}%)</span>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2 shrink-0">
        ${renderActionMenu({
          label: `Aksi mata kuliah ${c.name}`,
          actions: [
            { action: 'edit-course', label: 'Ubah' },
            { action: 'delete-course', label: 'Hapus', danger: true },
          ],
        })}
        <button id="btn-add-unit" type="button" class="btn-tactile inline-flex items-center gap-1.5 px-4 py-2.5 rounded-lg bg-[#D99B26] hover:bg-[#C2881D] text-xs font-bold text-[#111210] min-h-[44px]">
          <svg class="w-4 h-4" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
          <span>Tambah Unit</span>
        </button>
      </div>
    `;

    document.getElementById('btn-add-unit').addEventListener('click', () => openCreateUnitModal(c.id));
  }

  function renderActionMenu({ label, actions }) {
    const safeLabel = window.NalikShell.escapeHTML(label);
    const items = actions.map((item) => {
      const idAttr = item.id != null ? `data-menu-id="${item.id}"` : '';
      const disabledAttr = item.disabled ? 'disabled aria-disabled="true"' : '';
      const tone = item.danger
        ? 'text-[#F8B4BA] hover:bg-[#E05260]/15'
        : 'text-[#F2EFE9] hover:bg-[#222520]';
      return `<button type="button" role="menuitem" data-menu-action="${item.action}" ${idAttr} ${disabledAttr}
        class="btn-tactile w-full text-left px-3 py-2.5 rounded-lg text-sm font-medium min-h-[44px] flex items-center disabled:opacity-35 ${tone}">
        ${window.NalikShell.escapeHTML(item.label)}
      </button>`;
    }).join('');

    return `
      <div class="relative" data-menu-root>
        <button type="button" data-menu-toggle aria-haspopup="menu" aria-expanded="false" aria-label="${safeLabel}"
          class="btn-tactile p-2.5 rounded-lg bg-[#222520] hover:bg-[#2E322B] text-[#F2EFE9] min-w-[44px] min-h-[44px] flex items-center justify-center">
          <svg class="w-5 h-5" aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
            <circle cx="12" cy="5" r="1.7"/><circle cx="12" cy="12" r="1.7"/><circle cx="12" cy="19" r="1.7"/>
          </svg>
        </button>
        <div role="menu" aria-label="${safeLabel}" data-menu-panel
          class="hidden absolute left-0 right-auto sm:left-auto sm:right-0 top-full mt-1.5 w-44 rounded-xl bg-[#191B18] border border-[#2E322B] shadow-xl p-1.5 z-30">
          ${items}
        </div>
      </div>
    `;
  }

  function getEnabledMenuItems(panel) {
    return Array.from(panel.querySelectorAll('[role="menuitem"]:not(:disabled)'));
  }

  function openActionMenuFor(toggle, focusLast = false) {
    const root = toggle.closest('[data-menu-root]');
    if (!root) return;
    const panel = root.querySelector('[data-menu-panel]');
    if (!panel) return;
    closeActionMenu();
    panel.classList.remove('hidden');
    toggle.setAttribute('aria-expanded', 'true');
    openActionMenu = { root, toggle, panel };
    const items = getEnabledMenuItems(panel);
    if (items.length > 0) {
      (focusLast ? items[items.length - 1] : items[0]).focus();
    }
  }

  function closeActionMenu(restoreFocus = false) {
    if (!openActionMenu) return;
    const { toggle, panel } = openActionMenu;
    panel.classList.add('hidden');
    toggle.setAttribute('aria-expanded', 'false');
    openActionMenu = null;
    if (restoreFocus) toggle.focus();
  }

  function handleMenuAreaClick(e) {
    const toggle = e.target.closest('[data-menu-toggle]');
    if (toggle) {
      e.stopPropagation();
      const root = toggle.closest('[data-menu-root]');
      if (openActionMenu && openActionMenu.root === root) {
        closeActionMenu();
      } else {
        openActionMenuFor(toggle);
      }
      return;
    }

    const actionBtn = e.target.closest('[data-menu-action]');
    if (actionBtn && openActionMenu && openActionMenu.panel.contains(actionBtn)) {
      if (actionBtn.disabled) return;
      const action = actionBtn.getAttribute('data-menu-action');
      const id = Number(actionBtn.getAttribute('data-menu-id'));
      closeActionMenu();
      runMenuAction(action, id);
    }
  }

  function handleMenuKeydown(e) {
    const toggle = e.target.closest('[data-menu-toggle]');
    if (toggle) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        openActionMenuFor(toggle, e.key === 'ArrowUp');
      }
      return;
    }
    if (!openActionMenu || !openActionMenu.panel.contains(e.target)) return;
    const items = getEnabledMenuItems(openActionMenu.panel);
    if (items.length === 0) return;
    const idx = items.indexOf(document.activeElement);

    if (e.key === 'ArrowDown') {
      e.preventDefault();
      items[(idx + 1) % items.length].focus();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      items[(idx - 1 + items.length) % items.length].focus();
    } else if (e.key === 'Home') {
      e.preventDefault();
      items[0].focus();
    } else if (e.key === 'End') {
      e.preventDefault();
      items[items.length - 1].focus();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closeActionMenu(true);
    } else if (e.key === 'Tab') {
      closeActionMenu();
    }
  }

  function handleMenuFocusOut(e) {
    if (!openActionMenu) return;
    if (!openActionMenu.root.contains(e.relatedTarget)) {
      closeActionMenu();
    }
  }

  function runMenuAction(action, id) {
    if (action === 'edit-course') {
      if (activeCourseData?.course) openEditCourseModal(activeCourseData.course);
    } else if (action === 'delete-course') {
      if (activeCourseData?.course) openDeleteCourseModal(activeCourseData.course);
    } else if (action === 'unit-up') {
      moveUnit(id, 'up');
    } else if (action === 'unit-down') {
      moveUnit(id, 'down');
    } else if (action === 'edit-unit') {
      const unit = activeCourseData?.units?.find((u) => u.id === id);
      if (unit) openRenameUnitModal(unit);
    } else if (action === 'delete-unit') {
      const unit = activeCourseData?.units?.find((u) => u.id === id);
      if (unit) openDeleteUnitModal(unit);
    }
  }

  function renderUnits() {
    const units = activeCourseData.units || [];
    const courseColor = activeCourseData.course.color || '#D99B26';

    if (units.length === 0) {
      elUnits.innerHTML = `
        <div class="rounded-xl bg-[#191B18] border border-dashed border-[#2E322B] p-8 text-center">
          <p class="text-sm text-[#A3A89E] mb-4">Mata kuliah ini belum memiliki unit belajar.</p>
          <button id="btn-empty-add-unit" type="button" class="btn-tactile px-4 py-2.5 rounded-lg bg-[#D99B26] hover:bg-[#C2881D] text-xs font-bold text-[#111210] min-h-[44px]">
            Tambah unit pertama
          </button>
        </div>
      `;
      document.getElementById('btn-empty-add-unit').addEventListener('click', () => openCreateUnitModal(activeCourseId));
      return;
    }

    elUnits.innerHTML = units.map((unit, uIdx) => {
      const doneCount = unit.topics.filter((t) => t.status === 'done').length;
      const totalCount = unit.topics.length;

      return `
        <div class="space-y-6">
          <!-- Unit Banner -->
          <div class="rounded-xl border p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-[#191B18]"
               style="border-color: ${escapeAttr(courseColor)}55; border-left: 4px solid ${escapeAttr(courseColor)};">
            <div>
              <div class="flex items-center gap-2.5 mb-1">
                <span class="font-mono-num text-xs font-semibold text-[#A3A89E]">Unit ${uIdx + 1}</span>
                <span class="font-mono-num text-xs text-[#A3A89E]">(${doneCount}/${totalCount} topik selesai)</span>
              </div>
              <h2 class="text-lg font-bold text-[#F2EFE9]">${window.NalikShell.escapeHTML(unit.name)}</h2>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
              ${renderActionMenu({
                label: `Aksi unit ${unit.name}`,
                actions: [
                  { action: 'unit-up', label: 'Naikkan unit', id: unit.id, disabled: uIdx === 0 },
                  { action: 'unit-down', label: 'Turunkan unit', id: unit.id, disabled: uIdx === units.length - 1 },
                  { action: 'edit-unit', label: 'Ubah nama', id: unit.id },
                  { action: 'delete-unit', label: 'Hapus', id: unit.id, danger: true },
                ],
              })}
              <button type="button" data-unit-add-topic="${unit.id}" class="btn-tactile inline-flex items-center gap-1 px-3.5 py-2 rounded-lg bg-[#D99B26] hover:bg-[#C2881D] text-xs font-bold text-[#111210] min-h-[44px]">
                <svg class="w-3.5 h-3.5" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
                <span>Topik</span>
              </button>
            </div>
          </div>

          <!-- Zig-Zag Topic Nodes -->
          <div class="flex flex-col items-center py-2">
            ${renderTopicPath(unit)}
          </div>
        </div>
      `;
    }).join('');

    elUnits.querySelectorAll('[data-unit-add-topic]').forEach((b) =>
      b.addEventListener('click', () => openCreateTopicModal(Number(b.getAttribute('data-unit-add-topic'))))
    );

    // Bind topic node clicks -> navigate to topic.html
    elUnits.querySelectorAll('[data-topic-node]').forEach((b) =>
      b.addEventListener('click', () => {
        const id = Number(b.getAttribute('data-topic-node'));
        window.location.href = `/topic.html?id=${id}`;
      })
    );
    elUnits.querySelectorAll('[data-topic-manage]').forEach((b) =>
      b.addEventListener('click', () => openDrawer(Number(b.getAttribute('data-topic-manage'))))
    );
  }

  function renderTopicPath(unit) {
    const topics = unit.topics || [];
    if (topics.length === 0) {
      return `
        <div class="text-center py-4">
          <p class="text-xs text-[#A3A89E] mb-2">Belum ada topik di unit ini.</p>
        </div>
      `;
    }

    return topics.map((topic, idx) => {
      const stepIdx = idx % 4;
      const zigzagClass = `zigzag-${stepIdx}`;
      const nodeMarkup = renderNodeButton(topic, zigzagClass);

      let connector = '';
      if (idx < topics.length - 1) {
        const x1 = 120 + ZIGZAG_PATTERN[idx % 4] * 56;
        const x2 = 120 + ZIGZAG_PATTERN[(idx + 1) % 4] * 56;
        connector = `
          <svg class="w-60 h-10 overflow-visible pointer-events-none select-none" viewBox="0 0 240 40" aria-hidden="true">
            <line x1="${x1}" y1="2" x2="${x2}" y2="38" stroke="#334155" stroke-width="2.5" stroke-dasharray="6 6" stroke-linecap="round"/>
          </svg>
        `;
      }

      return `${nodeMarkup}${connector}`;
    }).join('');
  }

  function topicContextText(topic) {
    const materialCount = Number(topic.material_count || 0);
    const hasScore = topic.last_score !== null && topic.last_score !== undefined;
    if (materialCount === 0 && !hasScore) {
      return 'Belum ada materi';
    }
    const scoreText = hasScore ? `Skor terakhir ${Number(topic.last_score)}%` : 'Belum ada latihan';
    return `${materialCount} materi · ${scoreText}`;
  }

  function renderNodeButton(topic, zigzagClass) {
    let ringCls = 'bg-[#222520] border-[#565C52] text-[#A3A89E] hover:border-[#A3A89E]';
    let icon = `<span class="w-2.5 h-2.5 rounded-full bg-[#565C52]" aria-hidden="true"></span>`;

    if (topic.status === 'done') {
      ringCls = 'bg-[#34A867]/15 border-[#34A867] text-[#34A867] hover:bg-[#34A867]/25';
      icon = `<svg class="w-6 h-6" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>`;
    } else if (topic.status === 'doing') {
      ringCls = 'bg-[#D99B26]/15 border-[#D99B26] text-[#D99B26] ring-2 ring-[#D99B26]/25 hover:bg-[#D99B26]/25';
      icon = `<svg class="w-5 h-5 translate-x-0.5" aria-hidden="true" viewBox="0 0 24 24" fill="currentColor"><polygon points="6 4 20 12 6 20 6 4"/></svg>`;
    }

    const safeName = window.NalikShell.escapeHTML(topic.name);
    return `
      <div class="flex flex-col items-center ${zigzagClass} max-w-[220px]">
        <button type="button" data-topic-node="${topic.id}"
          class="btn-tactile relative w-16 h-16 rounded-full border-[3px] flex items-center justify-center ${ringCls}"
          aria-label="Buka topik ${safeName}">
          ${icon}
        </button>
        <span class="mt-1.5 text-xs sm:text-sm font-medium text-[#F2EFE9] text-center max-w-[160px] leading-snug">
          ${safeName}
        </span>
        <div class="mt-0.5 flex items-center justify-center gap-0.5">
          <span class="text-[11px] text-[#A3A89E] leading-snug text-center">${topicContextText(topic)}</span>
          <button type="button" data-topic-manage="${topic.id}" aria-label="Kelola topik ${safeName}" aria-haspopup="dialog" title="Kelola topik"
            class="btn-tactile -my-3 p-1.5 rounded-lg text-[#A3A89E] hover:text-[#F2EFE9] hover:bg-[#222520] min-w-[44px] min-h-[44px] flex items-center justify-center shrink-0">
            <svg class="w-4 h-4" aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
              <circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/>
            </svg>
          </button>
        </div>
      </div>
    `;
  }

  function findTopic(topicId) {
    if (!activeCourseData) return null;
    for (const unit of activeCourseData.units) {
      const topic = unit.topics.find((t) => t.id === topicId);
      if (topic) return { unit, topic };
    }
    return null;
  }

  function openDrawer(topicId) {
    selectedTopicId = topicId;
    refreshDrawer();
    drawerBackdrop.classList.remove('hidden');
    drawer.classList.remove('hidden');
    document.getElementById('drawer-close-btn')?.focus();
  }

  function refreshDrawer() {
    const found = findTopic(selectedTopicId);
    if (!found) {
      closeDrawer();
      return;
    }
    const { unit, topic } = found;
    drawerUnitLabel.textContent = unit.name;
    drawerTopicTitle.textContent = topic.name;

    document.querySelectorAll('[data-status-btn]').forEach((btn) => {
      const st = btn.getAttribute('data-status-btn');
      const isActive = st === topic.status;
      if (st === 'done') {
        btn.className = `btn-tactile px-3 py-2.5 rounded-lg border text-xs font-semibold min-h-[44px] ${
          isActive ? 'bg-[#34A867] border-[#34A867] text-[#111210]' : 'bg-[#111210] border-[#2E322B] text-[#A3A89E] hover:text-[#F2EFE9]'
        }`;
      } else if (st === 'doing') {
        btn.className = `btn-tactile px-3 py-2.5 rounded-lg border text-xs font-semibold min-h-[44px] ${
          isActive ? 'bg-[#D99B26] border-[#D99B26] text-[#111210]' : 'bg-[#111210] border-[#2E322B] text-[#A3A89E] hover:text-[#F2EFE9]'
        }`;
      } else {
        btn.className = `btn-tactile px-3 py-2.5 rounded-lg border text-xs font-semibold min-h-[44px] ${
          isActive ? 'bg-[#565C52] border-[#565C52] text-[#F2EFE9]' : 'bg-[#111210] border-[#2E322B] text-[#A3A89E] hover:text-[#F2EFE9]'
        }`;
      }
    });
  }

  function closeDrawer() {
    selectedTopicId = null;
    drawerBackdrop.classList.add('hidden');
    drawer.classList.add('hidden');
  }

  async function moveUnit(unitId, direction) {
    try {
      await window.NalikAPI.patch(`/api/units/${unitId}`, { direction });
      await loadActiveCourse();
    } catch (err) {
      showError(err.message);
    }
  }

  async function moveTopic(topicId, direction) {
    if (!topicId) return;
    try {
      await window.NalikAPI.patch(`/api/topics/${topicId}`, { direction });
      await loadActiveCourse();
      refreshDrawer();
    } catch (err) {
      showError(err.message);
    }
  }

  // Modals
  function renderColorSwatches() {
    formModalSwatches.innerHTML = COURSE_COLORS.map((hex) => {
      const selected = hex === selectedColor;
      return `<button type="button" data-swatch="${hex}" class="w-8 h-8 rounded-full border-2 transition-transform ${selected ? 'scale-110 border-white' : 'border-transparent opacity-80 hover:opacity-100'}" style="background-color: ${hex}" aria-label="Pilih warna ${hex}"></button>`;
    }).join('');
    formModalSwatches.querySelectorAll('[data-swatch]').forEach((btn) => {
      btn.addEventListener('click', () => {
        selectedColor = btn.getAttribute('data-swatch');
        renderColorSwatches();
      });
    });
  }

  function openFormModal({ title, label, initialName = '', showColors = false, initialColor = COURSE_COLORS[0], showBossTheme = false, initialBossTheme = 'volt', onSubmit }) {
    formModalTitle.textContent = title;
    formModalLabel.textContent = label;
    formModalName.value = initialName;
    formModalError.classList.add('hidden');
    selectedColor = initialColor;

    if (showColors) {
      formModalColorGroup.classList.remove('hidden');
      formModalColorGroup.classList.add('flex');
      renderColorSwatches();
    } else {
      formModalColorGroup.classList.add('hidden');
      formModalColorGroup.classList.remove('flex');
    }

    if (showBossTheme && formModalBossGroup && formModalBossTheme) {
      formModalBossGroup.classList.remove('hidden');
      formModalBossGroup.classList.add('flex');
      formModalBossTheme.value = initialBossTheme || 'volt';
    } else if (formModalBossGroup) {
      formModalBossGroup.classList.add('hidden');
      formModalBossGroup.classList.remove('flex');
    }

    modalSubmitHandler = async () => {
      const name = formModalName.value.trim();
      if (!name) {
        formModalError.textContent = 'Nama tidak boleh kosong.';
        formModalError.classList.remove('hidden');
        return;
      }
      try {
        const bossTheme = formModalBossTheme ? formModalBossTheme.value : 'volt';
        await onSubmit(name, selectedColor, bossTheme);
        closeFormModal();
      } catch (err) {
        formModalError.textContent = err.message;
        formModalError.classList.remove('hidden');
      }
    };

    formModalBackdrop.classList.remove('hidden');
    formModalName.focus();
  }

  function closeFormModal() {
    formModalBackdrop.classList.add('hidden');
    modalSubmitHandler = null;
  }

  function openDeleteModal({ title, message, onConfirm }) {
    deleteModalTitle.textContent = title;
    deleteModalMessage.textContent = message;
    deleteConfirmHandler = async () => {
      try {
        await onConfirm();
        closeDeleteModal();
      } catch (err) {
        closeDeleteModal();
        showError(err.message);
      }
    };
    deleteModalBackdrop.classList.remove('hidden');
  }

  function closeDeleteModal() {
    deleteModalBackdrop.classList.add('hidden');
    deleteConfirmHandler = null;
  }

  function openCreateCourseModal() {
    openFormModal({
      title: 'Tambah Mata Kuliah',
      label: 'Nama mata kuliah',
      showColors: true,
      onSubmit: async (name, color) => {
        const res = await window.NalikAPI.post('/api/courses', { name, color });
        await loadCourses(res.course.id);
      },
    });
  }

  function openEditCourseModal(course) {
    openFormModal({
      title: 'Ubah Mata Kuliah',
      label: 'Nama mata kuliah',
      initialName: course.name,
      showColors: true,
      initialColor: course.color,
      showBossTheme: true,
      initialBossTheme: course.boss_theme || 'volt',
      onSubmit: async (name, color, bossTheme) => {
        await window.NalikAPI.patch(`/api/courses/${course.id}`, { name, color, boss_theme: bossTheme });
        await loadCourses(course.id);
      },
    });
  }

  function openDeleteCourseModal(course) {
    openDeleteModal({
      title: 'Hapus Mata Kuliah',
      message: `Hapus "${course.name}" beserta seluruh unit dan topik di dalamnya? Tindakan ini tidak dapat dibatalkan.`,
      onConfirm: async () => {
        await window.NalikAPI.del(`/api/courses/${course.id}`);
        await loadCourses();
      },
    });
  }

  function openCreateUnitModal(courseId) {
    openFormModal({
      title: 'Tambah Unit',
      label: 'Nama unit atau bab',
      onSubmit: async (name) => {
        await window.NalikAPI.post(`/api/courses/${courseId}/units`, { name });
        await loadActiveCourse();
      },
    });
  }

  function openRenameUnitModal(unit) {
    openFormModal({
      title: 'Ubah Nama Unit',
      label: 'Nama unit atau bab',
      initialName: unit.name,
      onSubmit: async (name) => {
        await window.NalikAPI.patch(`/api/units/${unit.id}`, { name });
        await loadActiveCourse();
      },
    });
  }

  function openDeleteUnitModal(unit) {
    openDeleteModal({
      title: 'Hapus Unit',
      message: `Hapus unit "${unit.name}" beserta semua topik di dalamnya?`,
      onConfirm: async () => {
        await window.NalikAPI.del(`/api/units/${unit.id}`);
        await loadActiveCourse();
      },
    });
  }

  function openCreateTopicModal(unitId) {
    openFormModal({
      title: 'Tambah Topik',
      label: 'Nama topik belajar',
      onSubmit: async (name) => {
        await window.NalikAPI.post(`/api/units/${unitId}/topics`, { name });
        await loadActiveCourse();
      },
    });
  }

  function openRenameTopicModal(topic) {
    openFormModal({
      title: 'Ubah Nama Topik',
      label: 'Nama topik belajar',
      initialName: topic.name,
      onSubmit: async (name) => {
        await window.NalikAPI.patch(`/api/topics/${topic.id}`, { name });
        await loadActiveCourse();
        refreshDrawer();
      },
    });
  }

  function openDeleteTopicModal(topic) {
    openDeleteModal({
      title: 'Hapus Topik',
      message: `Hapus topik "${topic.name}" dari jalur belajar?`,
      onConfirm: async () => {
        await window.NalikAPI.del(`/api/topics/${topic.id}`);
        closeDrawer();
        await loadActiveCourse();
      },
    });
  }

  function showError(msg) {
    elError.textContent = msg;
    elError.classList.remove('hidden');
  }

  function escapeAttr(str) {
    return String(str).replace(/[^#a-zA-Z0-9_-]/g, '');
  }

  boot();
})();

(() => {
  const MAX_CODE_BYTES = 16 * 1024;
  const STORAGE_DRAFTS = "tour_pvtr_drafts_v1";
  const STORAGE_COMPLETED = "tour_pvtr_completed_v1";
  const STORAGE_THEME = "tour_pvtr_theme_v1";

  let allLessons = [];
  let filteredLessons = [];
  let activeIndex = 0;
  let activeTrack = "all";
  let runRequestSeq = 0;
  let activeAbortController = null;

  const drafts = new Map();
  const completed = new Set();
  const lastResults = new Map();

  // DOM references
  const workspaceEl = document.getElementById("main-workspace");
  const sidebarEl = document.getElementById("sidebar-drawer");
  const sidebarBackdropEl = document.getElementById("sidebar-backdrop");
  const sidebarToggleBtn = document.getElementById("sidebar-toggle");
  const sidebarCloseBtn = document.getElementById("sidebar-close");

  const lessonListEl = document.getElementById("lesson-list");
  const completedLabelEl = document.getElementById("completed-label");
  const resetProgressBtn = document.getElementById("reset-progress-btn");
  const progressBarContainer = document.getElementById("progress-bar-container");
  const progressBarFill = document.getElementById("progress-bar-fill");

  const lessonPaneEl = document.getElementById("lesson-pane");
  const lessonLoadingEl = document.getElementById("lesson-loading");
  const lessonErrorEl = document.getElementById("lesson-error");
  const lessonErrorMsgEl = document.getElementById("lesson-error-msg");
  const retryLoadBtn = document.getElementById("retry-load-btn");
  const lessonContentEl = document.getElementById("lesson-content");

  const trackEl = document.getElementById("lesson-track");
  const donePillEl = document.getElementById("lesson-done-pill");
  const progressEl = document.getElementById("lesson-progress");
  const titleEl = document.getElementById("lesson-title");
  const summaryEl = document.getElementById("lesson-summary");
  const conceptsEl = document.getElementById("lesson-concepts");
  const bodyEl = document.getElementById("lesson-body");
  const hintBoxEl = document.getElementById("hint-box");
  const hintEl = document.getElementById("lesson-hint");
  const expectedWrapEl = document.getElementById("expected-out-wrap");
  const expectedEl = document.getElementById("lesson-expected");
  const completionBannerEl = document.getElementById("completion-banner");

  const editorLabelEl = document.getElementById("editor-label");
  const modifiedBadgeEl = document.getElementById("modified-badge");
  const quickCommandsEl = document.getElementById("quick-commands");
  const quickCommandsListEl = document.getElementById("quick-commands-list");
  const lineNumbersEl = document.getElementById("line-numbers");
  const editorEl = document.getElementById("code-editor");
  const cursorPosEl = document.getElementById("cursor-pos");
  const byteCounterEl = document.getElementById("byte-counter");

  const outputEl = document.getElementById("output-box");
  const statusEl = document.getElementById("run-status");
  const durationEl = document.getElementById("run-duration");
  const copyOutputBtn = document.getElementById("copy-output-btn");
  const clearOutputBtn = document.getElementById("clear-output-btn");

  const prevBtn = document.getElementById("prev-btn");
  const nextBtn = document.getElementById("next-btn");
  const runBtn = document.getElementById("run-btn");
  const runSpinnerEl = document.getElementById("run-spinner");
  const runBtnIconEl = document.getElementById("run-btn-icon");
  const runBtnTextEl = document.getElementById("run-btn-text");
  const runKbdEl = document.getElementById("run-kbd");
  const resetBtn = document.getElementById("reset-btn");

  const envPillEl = document.getElementById("env-status-pill");
  const envTextEl = document.getElementById("env-status-text");
  const themeToggleBtn = document.getElementById("theme-toggle");
  const sunIconEl = document.getElementById("theme-icon-sun");
  const moonIconEl = document.getElementById("theme-icon-moon");
  const splitterEl = document.getElementById("pane-splitter");
  const toastContainerEl = document.getElementById("toast-container");

  const modeLabels = {
    env: "pvtr CLI Command",
    config: "config.yml",
    go_embed: "lesson.go (Go + io/fs)",
    go_step: "lesson.go (SDK Step)",
  };

  // Safe localStorage helpers
  function loadJSONStorage(key, fallback) {
    try {
      const raw = window.localStorage.getItem(key);
      return raw ? JSON.parse(raw) : fallback;
    } catch {
      return fallback;
    }
  }

  function saveJSONStorage(key, value) {
    try {
      window.localStorage.setItem(key, JSON.stringify(value));
    } catch {
      // Ignore storage quota / privacy mode errors
    }
  }

  function restorePersistedState() {
    const savedDrafts = loadJSONStorage(STORAGE_DRAFTS, {});
    if (savedDrafts && typeof savedDrafts === "object") {
      Object.entries(savedDrafts).forEach(([id, code]) => {
        if (typeof code === "string") drafts.set(id, code);
      });
    }
    const savedCompleted = loadJSONStorage(STORAGE_COMPLETED, []);
    if (Array.isArray(savedCompleted)) {
      savedCompleted.forEach((id) => {
        if (typeof id === "string") completed.add(id);
      });
    }

    const savedTheme = loadJSONStorage(STORAGE_THEME, "dark");
    applyTheme(savedTheme === "light" ? "light" : "dark", false);
  }

  function persistDrafts() {
    saveJSONStorage(STORAGE_DRAFTS, Object.fromEntries(drafts.entries()));
  }

  function persistCompleted() {
    saveJSONStorage(STORAGE_COMPLETED, Array.from(completed));
  }

  function applyTheme(theme, persist = true) {
    document.documentElement.setAttribute("data-theme", theme);
    const isDark = theme === "dark";
    sunIconEl.classList.toggle("hidden", !isDark);
    moonIconEl.classList.toggle("hidden", isDark);
    themeToggleBtn.setAttribute(
      "aria-label",
      isDark ? "Switch to light theme" : "Switch to dark theme"
    );
    if (persist) {
      saveJSONStorage(STORAGE_THEME, theme);
    }
  }

  function showToast(message, variant = "") {
    const toast = document.createElement("div");
    toast.className = "toast" + (variant ? " " + variant : "");
    toast.textContent = message;
    toastContainerEl.appendChild(toast);
    window.setTimeout(() => {
      toast.remove();
    }, 2800);
  }

  async function copyText(text, successMsg = "Copied to clipboard") {
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        document.execCommand("copy");
        ta.remove();
      }
      showToast(successMsg);
    } catch {
      showToast("Could not copy to clipboard", "fail");
    }
  }

  function currentLesson() {
    return filteredLessons[activeIndex] || null;
  }

  function isLessonModified(lesson) {
    if (!lesson) return false;
    const draft = drafts.has(lesson.id) ? drafts.get(lesson.id) : lesson.starterCode;
    return draft !== lesson.starterCode;
  }

  function saveDraft() {
    const lesson = currentLesson();
    if (!lesson) return false;
    const wasModified = isLessonModified(lesson);
    const val = editorEl.value;
    if (val === lesson.starterCode) {
      drafts.delete(lesson.id);
    } else {
      drafts.set(lesson.id, val);
    }
    persistDrafts();
    updateModifiedUI();
    return wasModified !== isLessonModified(lesson);
  }

  function updateModifiedUI() {
    const lesson = currentLesson();
    const modified = isLessonModified(lesson);
    modifiedBadgeEl.classList.toggle("hidden", !modified);
    resetBtn.disabled = !lesson || !modified;
  }

  function updateProgressUI() {
    const total = allLessons.length;
    const doneCount = allLessons.filter((l) => completed.has(l.id)).length;
    completedLabelEl.textContent = `${doneCount} / ${total} completed`;
    progressBarContainer.setAttribute("aria-valuemax", String(total));
    progressBarContainer.setAttribute("aria-valuenow", String(doneCount));
    const pct = total > 0 ? Math.round((doneCount / total) * 100) : 0;
    progressBarFill.style.width = `${pct}%`;
    resetProgressBtn.classList.toggle("hidden", doneCount === 0);

    const allDone = total > 0 && doneCount === total;
    completionBannerEl.classList.toggle("hidden", !allDone);
  }

  function updateTabCounts() {
    const cliCount = allLessons.filter((l) => l.track === "cli").length;
    const sdkCount = allLessons.filter((l) => l.track === "sdk").length;
    const counts = { all: allLessons.length, cli: cliCount, sdk: sdkCount };
    document.querySelectorAll(".tab-count").forEach((el) => {
      const key = el.dataset.count;
      if (key in counts) {
        el.textContent = String(counts[key]);
      }
    });
  }

  function syncHash(lesson) {
    if (!lesson) return;
    const targetHash = "#" + lesson.id;
    if (window.location.hash !== targetHash) {
      try {
        window.history.replaceState(null, "", targetHash);
      } catch {
        // Ignore history restrictions
      }
    }
  }

  function applyTrack(track, preserveLessonId = null) {
    saveDraft();
    const prevId = preserveLessonId || (currentLesson() ? currentLesson().id : null);

    activeTrack = track;
    filteredLessons =
      track === "all"
        ? allLessons.slice()
        : allLessons.filter((l) => l.track === track);

    const keptIdx = prevId ? filteredLessons.findIndex((l) => l.id === prevId) : -1;
    activeIndex = keptIdx >= 0 ? keptIdx : 0;

    document.querySelectorAll(".tab").forEach((btn) => {
      const selected = btn.dataset.track === track;
      btn.classList.toggle("active", selected);
      btn.setAttribute("aria-selected", String(selected));
    });

    renderSidebar();
    renderLesson();
  }

  function selectLessonByIndex(idx) {
    if (idx < 0 || idx >= filteredLessons.length) return;
    saveDraft();
    activeIndex = idx;
    renderSidebar();
    renderLesson();
    closeMobileSidebar();
  }

  function selectLessonById(id) {
    if (!id) return false;
    let idx = filteredLessons.findIndex((l) => l.id === id);
    if (idx >= 0) {
      selectLessonByIndex(idx);
      return true;
    }
    const exists = allLessons.some((l) => l.id === id);
    if (exists) {
      applyTrack("all", id);
      return true;
    }
    return false;
  }

  function renderSidebar() {
    lessonListEl.innerHTML = "";
    filteredLessons.forEach((lesson, idx) => {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      const isDone = completed.has(lesson.id);
      const isActive = idx === activeIndex;

      btn.className =
        "lesson-btn" +
        (isActive ? " active" : "") +
        (isDone ? " completed" : "");
      if (isActive) {
        btn.setAttribute("aria-current", "step");
      }
      btn.addEventListener("click", () => selectLessonByIndex(idx));

      const num = document.createElement("span");
      num.className = "lesson-num";
      num.setAttribute("aria-hidden", "true");
      num.textContent = isDone ? "✓" : String(lesson.number).padStart(2, "0");

      const body = document.createElement("span");
      body.className = "lesson-item-body";

      const title = document.createElement("span");
      title.className = "lesson-item-title";
      title.textContent = lesson.title;

      const meta = document.createElement("span");
      meta.className = "lesson-item-meta";

      const trackBadge = document.createElement("span");
      trackBadge.className = "mini-track";
      trackBadge.textContent = lesson.track === "cli" ? "CLI" : "SDK";
      meta.appendChild(trackBadge);

      if (isDone) {
        const doneText = document.createElement("span");
        doneText.textContent = "· Passed";
        meta.appendChild(doneText);
      }

      if (isLessonModified(lesson)) {
        const dot = document.createElement("span");
        dot.className = "modified-dot";
        dot.title = "Modified snippet";
        meta.appendChild(dot);
      }

      body.appendChild(title);
      body.appendChild(meta);
      btn.appendChild(num);
      btn.appendChild(body);
      li.appendChild(btn);
      lessonListEl.appendChild(li);
    });
    updateProgressUI();
  }

  function enhanceLessonCodeBlocks() {
    bodyEl.querySelectorAll("pre").forEach((pre) => {
      if (pre.parentElement && pre.parentElement.classList.contains("code-block-wrap")) {
        return;
      }
      const wrap = document.createElement("div");
      wrap.className = "code-block-wrap";
      pre.parentNode.insertBefore(wrap, pre);
      wrap.appendChild(pre);

      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "copy-code-btn";
      copyBtn.textContent = "Copy";
      copyBtn.addEventListener("click", () => {
        const text = pre.textContent.trim();
        copyText(text, "Command copied");
        copyBtn.textContent = "Copied!";
        window.setTimeout(() => {
          copyBtn.textContent = "Copy";
        }, 1400);
      });
      wrap.appendChild(copyBtn);
    });
  }

  function renderQuickCommands(lesson) {
    quickCommandsListEl.innerHTML = "";
    const cmds = Array.isArray(lesson.quickCommands) ? lesson.quickCommands : [];
    if (cmds.length === 0) {
      quickCommandsEl.classList.add("hidden");
      return;
    }
    quickCommandsEl.classList.remove("hidden");
    cmds.forEach((cmd) => {
      const chip = document.createElement("button");
      chip.type = "button";
      chip.className = "cmd-chip";
      chip.textContent = cmd;
      chip.title = `Load & run "${cmd}"`;
      chip.addEventListener("click", () => {
        editorEl.value = cmd;
        updateEditorMetrics();
        saveDraft();
        renderSidebar();
        executeCurrent();
      });
      quickCommandsListEl.appendChild(chip);
    });
  }

  function renderOutputState(state) {
    outputEl.classList.remove("state-idle", "state-running", "state-pass", "state-fail");
    if (!state) {
      outputEl.classList.add("state-idle");
      outputEl.textContent = "Click Run (or press Ctrl+Enter) to execute this step.";
      statusEl.className = "status-badge";
      statusEl.textContent = "Ready";
      durationEl.classList.add("hidden");
      durationEl.textContent = "";
      return;
    }
    outputEl.classList.add(state.boxClass);
    outputEl.textContent = state.output;
    statusEl.className = "status-badge " + (state.badgeClass || "");
    statusEl.textContent = state.statusText;
    if (typeof state.durationMs === "number") {
      durationEl.textContent = formatDuration(state.durationMs);
      durationEl.classList.remove("hidden");
    } else {
      durationEl.classList.add("hidden");
      durationEl.textContent = "";
    }
  }

  function formatDuration(ms) {
    if (ms < 1000) return `${ms} ms`;
    return `${(ms / 1000).toFixed(2)} s`;
  }

  function updateEditorMetrics() {
    const val = editorEl.value;
    const lineCount = val.split("\n").length;
    const nums = [];
    for (let i = 1; i <= lineCount; i++) {
      nums.push(String(i));
    }
    lineNumbersEl.textContent = nums.join("\n");
    lineNumbersEl.scrollTop = editorEl.scrollTop;

    // Cursor line/col
    const pos = editorEl.selectionStart || 0;
    const before = val.slice(0, pos);
    const linesBefore = before.split("\n");
    const ln = linesBefore.length;
    const col = linesBefore[linesBefore.length - 1].length + 1;
    cursorPosEl.textContent = `Ln ${ln}, Col ${col}`;

    // UTF-8 byte count
    const bytes = new TextEncoder().encode(val).length;
    const kb = (MAX_CODE_BYTES / 1024).toFixed(0);
    byteCounterEl.textContent =
      bytes < 1024
        ? `${bytes} B / ${kb} KB`
        : `${(bytes / 1024).toFixed(1)} KB / ${kb} KB`;
    byteCounterEl.classList.toggle("warn-limit", bytes > MAX_CODE_BYTES);
  }

  function setRunningUI(isRunning) {
    runBtn.disabled = isRunning;
    runSpinnerEl.classList.toggle("hidden", !isRunning);
    runBtnIconEl.classList.toggle("hidden", isRunning);
    runBtnTextEl.textContent = isRunning ? "Running…" : "Run";
  }

  function renderLesson() {
    const lesson = currentLesson();
    if (!lesson) return;

    // Cancel any previous running status indicator when navigating
    if (activeAbortController) {
      activeAbortController.abort();
      activeAbortController = null;
      setRunningUI(false);
    }

    syncHash(lesson);

    trackEl.textContent = lesson.track === "cli" ? "Part 1: CLI" : "Part 2: SDK";
    donePillEl.classList.toggle("hidden", !completed.has(lesson.id));
    progressEl.textContent = `${activeIndex + 1} / ${filteredLessons.length}`;
    titleEl.textContent = `${lesson.number}. ${lesson.title}`;
    summaryEl.textContent = lesson.summary;

    conceptsEl.innerHTML = "";
    (lesson.concepts || []).forEach((c) => {
      const chip = document.createElement("span");
      chip.className = "concept-chip";
      chip.textContent = c;
      conceptsEl.appendChild(chip);
    });

    bodyEl.innerHTML = lesson.bodyHtml;
    enhanceLessonCodeBlocks();

    hintEl.textContent = lesson.hint;
    hintBoxEl.open = false;

    if (lesson.expectedOut) {
      expectedEl.textContent = lesson.expectedOut;
      expectedWrapEl.classList.remove("hidden");
    } else {
      expectedWrapEl.classList.add("hidden");
    }

    editorLabelEl.textContent = modeLabels[lesson.runnerMode] || "Editor";
    editorEl.value = drafts.has(lesson.id) ? drafts.get(lesson.id) : lesson.starterCode;
    updateEditorMetrics();
    updateModifiedUI();
    renderQuickCommands(lesson);

    renderOutputState(lastResults.get(lesson.id) || null);

    prevBtn.disabled = activeIndex === 0;
    nextBtn.disabled = activeIndex === filteredLessons.length - 1;
    if (activeIndex < filteredLessons.length - 1) {
      const nextLesson = filteredLessons[activeIndex + 1];
      nextBtn.title = `Next: ${nextLesson.number}. ${nextLesson.title}`;
    } else {
      nextBtn.title = "You are on the last lesson in this track";
    }

    // Reset lesson scroll position to top
    lessonPaneEl.scrollTop = 0;

    // Retrigger subtle entrance animation
    lessonContentEl.style.animation = "none";
    void lessonContentEl.offsetWidth;
    lessonContentEl.style.animation = "";
  }

  async function executeCurrent() {
    const lesson = currentLesson();
    if (!lesson) return;

    saveDraft();
    renderSidebar();

    const byteLen = new TextEncoder().encode(editorEl.value).length;
    if (byteLen > MAX_CODE_BYTES) {
      const overState = {
        boxClass: "state-fail",
        badgeClass: "fail",
        statusText: "Too Large",
        output: `Input is ${byteLen} bytes, which exceeds the ${MAX_CODE_BYTES}-byte limit.`,
      };
      lastResults.set(lesson.id, overState);
      renderOutputState(overState);
      return;
    }

    if (activeAbortController) {
      activeAbortController.abort();
    }
    activeAbortController = new AbortController();
    const mySeq = ++runRequestSeq;
    const lessonId = lesson.id;

    setRunningUI(true);
    renderOutputState({
      boxClass: "state-running",
      badgeClass: "running",
      statusText: "Running…",
      output: lesson.runnerMode.startsWith("go_")
        ? "Compiling and running `go test -v` in isolated temp workspace…"
        : "Executing…",
    });

    try {
      const resp = await fetch("/api/run", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        signal: activeAbortController.signal,
        body: JSON.stringify({
          lessonId,
          code: editorEl.value,
        }),
      });

      const contentType = resp.headers.get("content-type") || "";
      let data = null;
      if (contentType.includes("application/json")) {
        data = await resp.json();
      } else {
        const text = await resp.text();
        data = { error: text || `HTTP ${resp.status}` };
      }

      if (mySeq !== runRequestSeq) return;

      if (!resp.ok) {
        const errState = {
          boxClass: "state-fail",
          badgeClass: "fail",
          statusText: `Error (${resp.status})`,
          output: (data && data.error) || `Request failed with status ${resp.status}`,
        };
        lastResults.set(lessonId, errState);
        if (currentLesson() && currentLesson().id === lessonId) {
          renderOutputState(errState);
        }
        return;
      }

      const passed = Boolean(data.passed);
      const resultState = {
        boxClass: passed ? "state-pass" : "state-fail",
        badgeClass: passed ? "pass" : "fail",
        statusText: passed
          ? `Passed (${data.modeUsed})`
          : `Needs Work (${data.modeUsed})`,
        output: data.output || "(no output)",
        durationMs: typeof data.durationMs === "number" ? data.durationMs : undefined,
      };
      lastResults.set(lessonId, resultState);

      const wasCompleted = completed.has(lessonId);
      if (passed && !wasCompleted) {
        completed.add(lessonId);
        persistCompleted();
        const doneCount = allLessons.filter((l) => completed.has(l.id)).length;
        if (doneCount === allLessons.length) {
          showToast("All 5 modules completed! Great work!", "pass");
        } else {
          showToast(`Module ${lesson.number} completed (${doneCount}/${allLessons.length})`, "pass");
        }
      }

      if (currentLesson() && currentLesson().id === lessonId) {
        renderOutputState(resultState);
        donePillEl.classList.toggle("hidden", !completed.has(lessonId));
        renderSidebar();
      }
    } catch (err) {
      if (err && err.name === "AbortError") return;
      if (mySeq !== runRequestSeq) return;
      const netState = {
        boxClass: "state-fail",
        badgeClass: "fail",
        statusText: "Network Error",
        output: `Could not reach the server.\n${String(err)}`,
      };
      lastResults.set(lessonId, netState);
      if (currentLesson() && currentLesson().id === lessonId) {
        renderOutputState(netState);
      }
    } finally {
      if (mySeq === runRequestSeq) {
        activeAbortController = null;
        setRunningUI(false);
      }
    }
  }

  // Mobile sidebar helpers
  function openMobileSidebar() {
    sidebarEl.classList.add("open");
    sidebarBackdropEl.classList.remove("hidden");
    sidebarToggleBtn.setAttribute("aria-expanded", "true");
  }

  function closeMobileSidebar() {
    sidebarEl.classList.remove("open");
    sidebarBackdropEl.classList.add("hidden");
    sidebarToggleBtn.setAttribute("aria-expanded", "false");
  }

  // Draggable splitter (desktop)
  function initSplitter() {
    let dragging = false;
    let ratio = 0.5;

    function applyRatio(r) {
      ratio = Math.max(0.28, Math.min(0.72, r));
      workspaceEl.style.setProperty("--lesson-width", `${ratio}fr`);
      workspaceEl.style.setProperty("--runner-width", `${1 - ratio}fr`);
    }

    splitterEl.addEventListener("pointerdown", (e) => {
      dragging = true;
      splitterEl.classList.add("dragging");
      splitterEl.setPointerCapture(e.pointerId);
      document.body.style.userSelect = "none";
    });

    splitterEl.addEventListener("pointermove", (e) => {
      if (!dragging) return;
      const rect = workspaceEl.getBoundingClientRect();
      const sidebarWidth = sidebarEl.getBoundingClientRect().width;
      const available = rect.width - sidebarWidth - 6;
      if (available <= 0) return;
      const offset = e.clientX - (rect.left + sidebarWidth);
      applyRatio(offset / available);
    });

    function stopDrag() {
      if (!dragging) return;
      dragging = false;
      splitterEl.classList.remove("dragging");
      document.body.style.userSelect = "";
    }

    splitterEl.addEventListener("pointerup", stopDrag);
    splitterEl.addEventListener("pointercancel", stopDrag);
    splitterEl.addEventListener("dblclick", () => applyRatio(0.5));
    splitterEl.addEventListener("keydown", (e) => {
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        applyRatio(ratio - 0.04);
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        applyRatio(ratio + 0.04);
      } else if (e.key === "Home") {
        e.preventDefault();
        applyRatio(0.5);
      }
    });
  }

  // Editor keyboard enhancements (Tab / Shift+Tab / Ctrl+Enter / Escape)
  function handleEditorKeydown(e) {
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      e.preventDefault();
      executeCurrent();
      return;
    }

    if (e.key === "Escape") {
      editorEl.blur();
      return;
    }

    if (e.key === "Tab") {
      e.preventDefault();
      const lesson = currentLesson();
      const indent = lesson && lesson.runnerMode === "config" ? "  " : "\t";
      const start = editorEl.selectionStart;
      const end = editorEl.selectionEnd;
      const value = editorEl.value;

      if (!e.shiftKey && start === end) {
        editorEl.value = value.slice(0, start) + indent + value.slice(end);
        editorEl.selectionStart = editorEl.selectionEnd = start + indent.length;
      } else {
        const lineStart = value.lastIndexOf("\n", start - 1) + 1;
        const selected = value.slice(lineStart, end);
        const lines = selected.split("\n");
        let deltaStart = 0;
        let deltaEnd = 0;

        const transformed = lines.map((line, i) => {
          if (e.shiftKey) {
            if (line.startsWith(indent)) {
              if (i === 0) deltaStart = -indent.length;
              deltaEnd -= indent.length;
              return line.slice(indent.length);
            }
            if (line.startsWith("  ")) {
              if (i === 0) deltaStart = -2;
              deltaEnd -= 2;
              return line.slice(2);
            }
            if (line.startsWith("\t") || line.startsWith(" ")) {
              if (i === 0) deltaStart = -1;
              deltaEnd -= 1;
              return line.slice(1);
            }
            return line;
          }
          if (i === 0) deltaStart = indent.length;
          deltaEnd += indent.length;
          return indent + line;
        });

        editorEl.value =
          value.slice(0, lineStart) + transformed.join("\n") + value.slice(end);
        editorEl.selectionStart = Math.max(lineStart, start + deltaStart);
        editorEl.selectionEnd = Math.max(editorEl.selectionStart, end + deltaEnd);
      }

      updateEditorMetrics();
      saveDraft();
      renderSidebar();
    }
  }

  async function loadEnvironmentStatus() {
    try {
      const resp = await fetch("/api/status");
      if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
      const data = await resp.json();
      envPillEl.classList.remove("live", "simulated");
      if (data.pvtrMode === "live") {
        envPillEl.classList.add("live");
        envTextEl.textContent = "pvtr: Live";
        envPillEl.title = "Local pvtr binary detected — CLI lessons execute live read-only commands.";
      } else {
        envPillEl.classList.add("simulated");
        envTextEl.textContent = "pvtr: Simulated";
        envPillEl.title = "pvtr not on PATH — CLI lessons use simulated output. Set PVTR_BIN to run live.";
      }
    } catch {
      envTextEl.textContent = "Env unavailable";
    }
  }

  async function loadLessons() {
    lessonLoadingEl.classList.remove("hidden");
    lessonErrorEl.classList.add("hidden");
    lessonContentEl.classList.add("hidden");
    runBtn.disabled = true;
    resetBtn.disabled = true;

    try {
      const resp = await fetch("/api/lessons");
      if (!resp.ok) {
        throw new Error(`Server returned HTTP ${resp.status}`);
      }
      const data = await resp.json();
      if (!Array.isArray(data) || data.length === 0) {
        throw new Error("No lessons were returned by the server.");
      }

      allLessons = data;
      updateTabCounts();
      lessonLoadingEl.classList.add("hidden");
      lessonContentEl.classList.remove("hidden");
      runBtn.disabled = false;

      const hashId = window.location.hash.replace(/^#/, "").trim();
      applyTrack("all", hashId || null);
    } catch (err) {
      lessonLoadingEl.classList.add("hidden");
      lessonErrorEl.classList.remove("hidden");
      lessonErrorMsgEl.textContent = String(err);
      renderOutputState({
        boxClass: "state-fail",
        badgeClass: "fail",
        statusText: "Load Error",
        output: String(err),
      });
    }
  }

  // Event bindings
  prevBtn.addEventListener("click", () => selectLessonByIndex(activeIndex - 1));
  nextBtn.addEventListener("click", () => selectLessonByIndex(activeIndex + 1));

  resetBtn.addEventListener("click", () => {
    const lesson = currentLesson();
    if (!lesson) return;
    drafts.delete(lesson.id);
    persistDrafts();
    editorEl.value = lesson.starterCode;
    updateEditorMetrics();
    updateModifiedUI();
    renderSidebar();
    showToast("Snippet reset to starter code");
  });

  resetProgressBtn.addEventListener("click", () => {
    completed.clear();
    persistCompleted();
    renderSidebar();
    const lesson = currentLesson();
    if (lesson) {
      donePillEl.classList.add("hidden");
    }
    showToast("Progress cleared");
  });

  runBtn.addEventListener("click", executeCurrent);

  copyOutputBtn.addEventListener("click", () => {
    copyText(outputEl.textContent || "", "Output copied");
  });

  clearOutputBtn.addEventListener("click", () => {
    const lesson = currentLesson();
    if (lesson) {
      lastResults.delete(lesson.id);
    }
    renderOutputState(null);
  });

  editorEl.addEventListener("keydown", handleEditorKeydown);
  editorEl.addEventListener("input", () => {
    updateEditorMetrics();
    if (saveDraft()) {
      renderSidebar();
    }
  });
  editorEl.addEventListener("click", updateEditorMetrics);
  editorEl.addEventListener("keyup", updateEditorMetrics);
  editorEl.addEventListener("scroll", () => {
    lineNumbersEl.scrollTop = editorEl.scrollTop;
  });

  document.querySelectorAll(".tab").forEach((btn) => {
    btn.addEventListener("click", () => applyTrack(btn.dataset.track));
  });

  document.querySelectorAll(".pane-tab").forEach((btn) => {
    btn.addEventListener("click", () => {
      const pane = btn.dataset.pane;
      workspaceEl.setAttribute("data-mobile-pane", pane);
      document.querySelectorAll(".pane-tab").forEach((t) => {
        const active = t === btn;
        t.classList.toggle("active", active);
        t.setAttribute("aria-selected", String(active));
      });
    });
  });

  sidebarToggleBtn.addEventListener("click", () => {
    if (sidebarEl.classList.contains("open")) {
      closeMobileSidebar();
    } else {
      openMobileSidebar();
    }
  });
  sidebarCloseBtn.addEventListener("click", closeMobileSidebar);
  sidebarBackdropEl.addEventListener("click", closeMobileSidebar);

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && sidebarEl.classList.contains("open")) {
      closeMobileSidebar();
    }
  });

  themeToggleBtn.addEventListener("click", () => {
    const current = document.documentElement.getAttribute("data-theme") || "dark";
    applyTheme(current === "dark" ? "light" : "dark");
  });

  retryLoadBtn.addEventListener("click", loadLessons);

  window.addEventListener("hashchange", () => {
    const hashId = window.location.hash.replace(/^#/, "").trim();
    if (hashId && (!currentLesson() || currentLesson().id !== hashId)) {
      selectLessonById(hashId);
    }
  });

  // Adapt shortcut badge on macOS
  if (navigator.platform && /Mac|iPhone|iPad/i.test(navigator.platform)) {
    runKbdEl.textContent = "⌘+↵";
  }

  restorePersistedState();
  initSplitter();
  loadEnvironmentStatus();
  loadLessons();
})();

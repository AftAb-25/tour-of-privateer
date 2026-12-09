(() => {
  let allLessons = [];
  let filteredLessons = [];
  let activeIndex = 0;
  let activeTrack = "all";
  const drafts = new Map();

  const lessonListEl = document.getElementById("lesson-list");
  const trackEl = document.getElementById("lesson-track");
  const progressEl = document.getElementById("lesson-progress");
  const titleEl = document.getElementById("lesson-title");
  const summaryEl = document.getElementById("lesson-summary");
  const conceptsEl = document.getElementById("lesson-concepts");
  const bodyEl = document.getElementById("lesson-body");
  const hintEl = document.getElementById("lesson-hint");
  const editorEl = document.getElementById("code-editor");
  const editorLabelEl = document.getElementById("editor-label");
  const outputEl = document.getElementById("output-box");
  const statusEl = document.getElementById("run-status");
  const prevBtn = document.getElementById("prev-btn");
  const nextBtn = document.getElementById("next-btn");
  const runBtn = document.getElementById("run-btn");
  const resetBtn = document.getElementById("reset-btn");

  const modeLabels = {
    env: "pvtr CLI Command",
    config: "config.yml",
    go_embed: "lesson.go (Go + io/fs)",
    go_step: "lesson.go (SDK Step)",
  };

  function applyTrack(track) {
    activeTrack = track;
    filteredLessons =
      track === "all"
        ? allLessons
        : allLessons.filter((l) => l.track === track);
    activeIndex = 0;
    document.querySelectorAll(".tab").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.track === track);
    });
    renderSidebar();
    renderLesson();
  }

  function renderSidebar() {
    lessonListEl.innerHTML = "";
    filteredLessons.forEach((lesson, idx) => {
      const li = document.createElement("li");
      li.className = "lesson-item" + (idx === activeIndex ? " active" : "");
      li.addEventListener("click", () => {
        saveDraft();
        activeIndex = idx;
        renderSidebar();
        renderLesson();
      });

      const num = document.createElement("span");
      num.className = "lesson-num";
      num.textContent = String(lesson.number).padStart(2, "0");

      const text = document.createElement("span");
      text.textContent = lesson.title;

      li.appendChild(num);
      li.appendChild(text);
      lessonListEl.appendChild(li);
    });
  }

  function currentLesson() {
    return filteredLessons[activeIndex];
  }

  function saveDraft() {
    const lesson = currentLesson();
    if (lesson) {
      drafts.set(lesson.id, editorEl.value);
    }
  }

  function renderLesson() {
    const lesson = currentLesson();
    if (!lesson) return;

    trackEl.textContent = lesson.track === "cli" ? "Part 1: CLI" : "Part 2: SDK";
    progressEl.textContent = `${activeIndex + 1} / ${filteredLessons.length}`;
    titleEl.textContent = `${lesson.number}. ${lesson.title}`;
    summaryEl.textContent = lesson.summary;
    bodyEl.innerHTML = lesson.bodyHtml;
    hintEl.textContent = lesson.hint;
    editorLabelEl.textContent = modeLabels[lesson.runnerMode] || "Editor";
    editorEl.value = drafts.has(lesson.id)
      ? drafts.get(lesson.id)
      : lesson.starterCode;

    conceptsEl.innerHTML = "";
    lesson.concepts.forEach((c) => {
      const chip = document.createElement("span");
      chip.className = "concept-chip";
      chip.textContent = c;
      conceptsEl.appendChild(chip);
    });

    outputEl.textContent = "Click Run (or press Ctrl+Enter) to execute this step.";
    outputEl.style.color = "var(--muted)";
    statusEl.className = "status-badge";
    statusEl.textContent = "Ready";

    prevBtn.disabled = activeIndex === 0;
    nextBtn.disabled = activeIndex === filteredLessons.length - 1;
  }

  async function executeCurrent() {
    const lesson = currentLesson();
    if (!lesson) return;
    saveDraft();

    runBtn.disabled = true;
    statusEl.className = "status-badge";
    statusEl.textContent = "Running...";
    outputEl.textContent = "Running...";
    outputEl.style.color = "var(--muted)";

    try {
      const resp = await fetch("/api/run", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          lessonId: lesson.id,
          code: editorEl.value,
        }),
      });
      const data = await resp.json();
      if (!resp.ok) {
        statusEl.className = "status-badge fail";
        statusEl.textContent = "Error";
        outputEl.textContent = data.error || "Request failed";
        outputEl.style.color = "var(--fail)";
        return;
      }
      statusEl.className = "status-badge " + (data.passed ? "pass" : "fail");
      statusEl.textContent = data.passed
        ? `Passed (${data.modeUsed})`
        : `Needs Work (${data.modeUsed})`;
      outputEl.textContent = data.output;
      outputEl.style.color = data.passed ? "#d1fae5" : "#fecaca";
    } catch (err) {
      statusEl.className = "status-badge fail";
      statusEl.textContent = "Network Error";
      outputEl.textContent = String(err);
      outputEl.style.color = "var(--fail)";
    } finally {
      runBtn.disabled = false;
    }
  }

  prevBtn.addEventListener("click", () => {
    if (activeIndex > 0) {
      saveDraft();
      activeIndex--;
      renderSidebar();
      renderLesson();
    }
  });

  nextBtn.addEventListener("click", () => {
    if (activeIndex < filteredLessons.length - 1) {
      saveDraft();
      activeIndex++;
      renderSidebar();
      renderLesson();
    }
  });

  resetBtn.addEventListener("click", () => {
    const lesson = currentLesson();
    if (!lesson) return;
    drafts.delete(lesson.id);
    editorEl.value = lesson.starterCode;
    renderLesson();
  });

  runBtn.addEventListener("click", executeCurrent);
  editorEl.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      e.preventDefault();
      executeCurrent();
    }
  });

  document.querySelectorAll(".tab").forEach((btn) => {
    btn.addEventListener("click", () => applyTrack(btn.dataset.track));
  });

  fetch("/api/lessons")
    .then((r) => r.json())
    .then((data) => {
      allLessons = data;
      applyTrack("all");
    })
    .catch((err) => {
      titleEl.textContent = "Failed to load lessons";
      outputEl.textContent = String(err);
    });
})();

"use strict";

const STATUSES = {
  created: "создана",
  processing: "обрабатывается",
  transcribed: "транскрибирована",
  summarized: "саммаризирована",
  completed: "завершена",
  failed: "ошибка",
};

const $ = (id) => document.getElementById(id);

const authView = $("auth-view");
const mainView = $("main-view");
const authError = $("auth-error");
const loginForm = $("login-form");
const registerForm = $("register-form");
const createForm = $("create-form");
const createMessage = $("create-message");
const listMessage = $("list-message");
const meetingsTable = $("meetings-table");
const meetingsTbody = $("meetings-tbody");
const modal = $("modal");

// ---------- API helpers ----------

async function apiJSON(url, options) {
  const resp = await fetch(url, options);
  if (resp.status === 204) return { ok: true, status: 204, body: null };
  let body = null;
  try {
    body = await resp.json();
  } catch {
    /* non-JSON responses (http.Error) carry a plain-text body */
  }
  return { ok: resp.ok, status: resp.status, body };
}

function showError(el, text) {
  el.textContent = text;
  el.classList.remove("hidden");
}

function hideError(el) {
  el.textContent = "";
  el.classList.add("hidden");
}

// ---------- views ----------

function showAuth() {
  clearSessionData();
  mainView.classList.add("hidden");
  authView.classList.remove("hidden");
}

function clearSessionData() {
  closeModal();

  createForm.reset();
  createMessage.classList.add("hidden");
  hideError(createMessage);

  meetingsTbody.innerHTML = "";
  meetingsTable.classList.add("hidden");
  listMessage.classList.add("hidden");
  hideError(listMessage);

  searchForm.reset();
  searchTbody.innerHTML = "";
  searchTable.classList.add("hidden");
  searchMessage.classList.add("hidden");
  hideError(searchMessage);
}

function showMain() {
  authView.classList.add("hidden");
  mainView.classList.remove("hidden");
  loadMeetings();
}

// ---------- auth ----------

$("tab-login").addEventListener("click", () => switchTab("login"));
$("tab-register").addEventListener("click", () => switchTab("register"));

function switchTab(tab) {
  const isLogin = tab === "login";
  $("tab-login").classList.toggle("active", isLogin);
  $("tab-register").classList.toggle("active", !isLogin);
  loginForm.classList.toggle("hidden", !isLogin);
  registerForm.classList.toggle("hidden", isLogin);
  hideError(authError);
}

async function submitAuth(form, url) {
  hideError(authError);
  const data = Object.fromEntries(new FormData(form));
  const result = await apiJSON(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  if (!result) return;
  if (result.ok) {
    form.reset();
    showMain();
    return;
  }
  if (result.status === 401) {
    showError(authError, "Неверный логин или пароль");
  } else if (result.status === 409) {
    showError(authError, "Такой логин уже занят");
  } else {
    showError(authError, "Не удалось выполнить запрос (код " + result.status + ")");
  }
}

loginForm.addEventListener("submit", (e) => {
  e.preventDefault();
  submitAuth(loginForm, "/api/user/login");
});

registerForm.addEventListener("submit", (e) => {
  e.preventDefault();
  submitAuth(registerForm, "/api/user/register");
});

$("logout-btn").addEventListener("click", async () => {
  await apiJSON("/api/user/logout", { method: "POST" });
  showAuth();
});

// ---------- meetings list ----------

function formatDate(rfc3339) {
  const d = new Date(rfc3339);
  if (isNaN(d)) return rfc3339;
  return d.toLocaleString("ru-RU", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

async function loadMeetings() {
  hideError(listMessage);
  const result = await apiJSON("/api/meeting/list");
  if (!result) return;
  if (result.status === 401) {
    showAuth();
    return;
  }
  if (!result.ok) {
    showError(listMessage, "Не удалось загрузить список встреч");
    meetingsTable.classList.add("hidden");
    return;
  }

  const meetings = result.body;
  if (!meetings || meetings.length === 0) {
    meetingsTbody.innerHTML = "";
    meetingsTable.classList.add("hidden");
    listMessage.textContent = "Встреч пока нет — создайте первую выше.";
    listMessage.classList.remove("hidden");
    return;
  }

  listMessage.classList.add("hidden");
  meetingsTable.classList.remove("hidden");
  renderMeetings(meetingsTbody, meetings);
}

function renderMeetings(tbody, meetings) {
  tbody.innerHTML = "";

  for (const m of meetings) {
    const tr = document.createElement("tr");

    const tdTitle = document.createElement("td");
    tdTitle.textContent = m.title;

    const tdCreated = document.createElement("td");
    tdCreated.textContent = formatDate(m.created_at);

    const tdUpdated = document.createElement("td");
    tdUpdated.textContent = formatDate(m.updated_at);

    const tdStatus = document.createElement("td");
    const badge = document.createElement("span");
    badge.className = "status status-" + m.status;
    badge.textContent = STATUSES[m.status] || m.status;
    badge.title = m.status === "failed" && m.error_message ? m.error_message : "";
    tdStatus.appendChild(badge);

    tr.append(tdTitle, tdCreated, tdUpdated, tdStatus);
    tr.addEventListener("click", () => openMeeting(m.id));
    tbody.appendChild(tr);
  }
}

$("refresh-btn").addEventListener("click", loadMeetings);

// ---------- search ----------

const navMeetings = $("nav-meetings");
const navSearch = $("nav-search");
const pageMeetings = $("page-meetings");
const pageSearch = $("page-search");
const searchForm = $("search-form");
const searchMessage = $("search-message");
const searchTable = $("search-table");
const searchTbody = $("search-tbody");

navMeetings.addEventListener("click", () => switchPage("meetings"));
navSearch.addEventListener("click", () => switchPage("search"));

function switchPage(page) {
  const isMeetings = page === "meetings";
  navMeetings.classList.toggle("active", isMeetings);
  navSearch.classList.toggle("active", !isMeetings);
  pageMeetings.classList.toggle("hidden", !isMeetings);
  pageSearch.classList.toggle("hidden", isMeetings);
}

searchForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  hideError(searchMessage);

  const query = new FormData(searchForm).get("query").trim();
  if (!query) return;

  const result = await apiJSON("/api/search?query=" + encodeURIComponent(query));
  if (!result) return;
  if (result.status === 401) {
    showAuth();
    return;
  }
  if (!result.ok) {
    showError(searchMessage, "Не удалось выполнить поиск");
    searchTable.classList.add("hidden");
    return;
  }

  const meetings = result.body;
  if (!meetings || meetings.length === 0) {
    searchTbody.innerHTML = "";
    searchTable.classList.add("hidden");
    searchMessage.textContent = "Ничего не найдено.";
    searchMessage.classList.remove("hidden");
    return;
  }

  searchMessage.classList.add("hidden");
  searchTable.classList.remove("hidden");
  renderMeetings(searchTbody, meetings);
});

// ---------- create meeting ----------

createForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  hideError(createMessage);
  createMessage.classList.remove("error");

  const formData = new FormData(createForm);
  const result = await apiJSON("/api/meeting/create", {
    method: "POST",
    body: formData,
  });
  if (!result) return;
  if (result.ok) {
    createForm.reset();
    createMessage.textContent = "Встреча создана, обработка началась.";
    createMessage.classList.remove("hidden");
    loadMeetings();
    return;
  }
  if (result.status === 413) {
    showError(createMessage, "Файл слишком большой");
  } else {
    showError(createMessage, "Не удалось создать встречу (код " + result.status + ")");
  }
});

// ---------- meeting modal ----------

let currentMeetingId = null;

function formatBytes(bytes) {
  if (bytes == null) return "—";
  const units = ["Б", "КБ", "МБ", "ГБ"];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return value.toFixed(unit === 0 ? 0 : 1) + " " + units[unit];
}

function formatDuration(seconds) {
  if (seconds == null) return "—";
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  const pad = (n) => String(n).padStart(2, "0");
  return h > 0 ? h + ":" + pad(m) + ":" + pad(s) : m + ":" + pad(s);
}

async function openMeeting(id) {
  currentMeetingId = id;

  const details = $("transcript-details");
  const summary = $("summary-details");
  details.open = false;
  summary.open = false;
  resetLazySection(details);
  resetLazySection(summary);
  hideError($("modal-error"));
  $("modal-description").classList.add("hidden");

  modal.classList.remove("hidden");

  const result = await apiJSON("/api/meeting/" + id);
  if (!result) return;
  if (result.status === 401) {
    closeModal();
    showAuth();
    return;
  }
  if (currentMeetingId !== id) return; // modal was closed or another meeting opened
  if (!result.ok) {
    showError($("modal-error"), "Не удалось загрузить встречу");
    return;
  }

  const m = result.body;
  $("modal-title").textContent = m.title;

  const badge = document.createElement("span");
  badge.className = "status status-" + m.status;
  badge.textContent = STATUSES[m.status] || m.status;
  const statusCell = $("modal-status");
  statusCell.innerHTML = "";
  statusCell.appendChild(badge);

  $("modal-created").textContent = formatDate(m.created_at);
  $("modal-updated").textContent = formatDate(m.updated_at);
  $("modal-duration").textContent = formatDuration(m.audio_duration_s);
  $("modal-size").textContent = formatBytes(m.audio_size_bytes);

  const desc = $("modal-description");
  if (m.description) {
    desc.textContent = m.description;
    desc.classList.remove("hidden");
  } else {
    desc.classList.add("hidden");
  }

  if (m.status === "failed" && m.error_message) {
    showError($("modal-error"), m.error_message);
  }
}

function closeModal() {
  currentMeetingId = null;
  modal.classList.add("hidden");
}

$("modal-close").addEventListener("click", closeModal);
modal.addEventListener("click", (e) => {
  if (e.target === modal) closeModal();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !modal.classList.contains("hidden")) closeModal();
});

// ---------- lazy transcript/summary ----------

const ENDPOINTS = {
  transcript: {
    path: (id) => "/api/meeting/" + id + "/transcript",
    retryStage: "transcribe",
    render: (data) => data.full_text,
  },
  summary: {
    path: (id) => "/api/meeting/" + id + "/summary",
    retryStage: "summarize",
    render: (data) => data.summary,
  },
};

function resetLazySection(details) {
  const body = details.querySelector(".lazy-body");
  body.textContent = "";
  body.classList.remove("muted");
  delete body.dataset.loaded;
}

async function loadLazySection(details) {
  const body = details.querySelector(".lazy-body");
  const kind = body.dataset.endpoint;
  const endpoint = ENDPOINTS[kind];
  const meetingId = currentMeetingId;

  body.textContent = "Загрузка…";

  const result = await apiJSON(endpoint.path(meetingId));
  if (currentMeetingId !== meetingId || !details.open) return;

  if (!result) return;
  if (result.status === 404) {
    body.textContent = "Нет данных";
    body.classList.add("muted");
    return;
  }
  if (!result.ok) {
    body.classList.add("muted");
    body.textContent = "Не удалось загрузить данные.";
    return;
  }

  const text = endpoint.render(result.body);
  if (!text) {
    body.textContent = "Нет данных";
    body.classList.add("muted");
    return;
  }

  body.textContent = "";

  const textEl = document.createElement("div");
  textEl.className = "lazy-text";
  textEl.textContent = text;
  body.appendChild(textEl);

  const retryBtn = document.createElement("button");
  retryBtn.type = "button";
  retryBtn.className = "btn retry-btn";
  retryBtn.textContent = "Повторить";
  retryBtn.addEventListener("click", () => retryStage(details, body, retryBtn, endpoint, meetingId));
  body.appendChild(retryBtn);

  body.dataset.loaded = "1";
}

async function retryStage(details, body, retryBtn, endpoint, meetingId) {
  retryBtn.disabled = true;

  const result = await apiJSON(
    "/api/meeting/" + meetingId + "/retry?stage=" + endpoint.retryStage,
    { method: "POST" },
  );
  if (currentMeetingId !== meetingId) return;

  if (result && result.ok) {
    resetLazySection(details);
    details.open = false;
    return;
  }

  retryBtn.disabled = false;
  let message = "Не удалось перезапустить обработку.";
  if (result && result.status === 409) {
    message = "Встреча уже обрабатывается.";
  }
  showErrorInLazyBody(body, message);
}

function showErrorInLazyBody(body, message) {
  let errEl = body.querySelector(".error");
  if (!errEl) {
    errEl = document.createElement("span");
    errEl.className = "error";
    body.appendChild(errEl);
  }
  errEl.textContent = message;
}

for (const details of document.querySelectorAll(".lazy-section")) {
  details.addEventListener("toggle", () => {
    const body = details.querySelector(".lazy-body");
    if (details.open && !body.dataset.loaded && currentMeetingId != null) {
      loadLazySection(details);
    }
  });
}

// ---------- startup ----------

async function init() {
  const result = await apiJSON("/api/meeting/list");
  if (result && result.status === 401) {
    showAuth();
  } else if (result) {
    showMain();
  } else {
    showAuth();
  }
}

init();
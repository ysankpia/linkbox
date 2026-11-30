const API = "/api/links";
const PAGE_SIZE = 200;
const DEBOUNCE_MS = 250;
const STATUS_MS = 4000;

const ui = {
  form: document.querySelector("#add-form"),
  url: document.querySelector("#url"),
  title: document.querySelector("#title"),
  tag: document.querySelector("#tag"),
  search: document.querySelector("#search"),
  tagFilter: document.querySelector("#tag-filter"),
  links: document.querySelector("#links"),
  count: document.querySelector("#count"),
  empty: document.querySelector("#empty"),
  error: document.querySelector("#error"),
  status: document.querySelector("#status"),
};

let filters = { q: "", tag: "" };
let loadCount = 0;
let statusTimer;

async function readJSON(response) {
  return response.json().catch(() => ({}));
}

async function load() {
  const params = new URLSearchParams({ limit: String(PAGE_SIZE) });
  if (filters.q) params.set("q", filters.q);
  if (filters.tag) params.set("tag", filters.tag);

  const current = ++loadCount;
  try {
    const response = await fetch(`${API}?${params}`);
    const body = await readJSON(response);
    if (current !== loadCount) return;
    if (!response.ok) throw new Error(body.error || `Request failed with ${response.status}`);
    render(body.items || [], body.total || 0);
    hideError();
  } catch (err) {
    if (current !== loadCount) return;
    showError(err.message || "Could not load links.");
  }
}

function render(items, total) {
  const cards = items.map(card);
  ui.links.replaceChildren(...cards);
  ui.count.textContent = total === 1 ? "1 link" : `${total} links`;

  const filtered = Boolean(filters.q || filters.tag);
  ui.empty.textContent = filtered
    ? "No links match this filter."
    : "No links yet. Add your first one above.";
  ui.empty.hidden = items.length > 0;
}

function card(item) {
  const heading = document.createElement("div");
  heading.className = "card-head";

  const title = document.createElement("a");
  title.className = "card-title";
  title.href = item.url;
  title.rel = "noreferrer";
  title.target = "_blank";
  title.textContent = item.title;

  const remove = document.createElement("button");
  remove.className = "delete";
  remove.type = "button";
  remove.textContent = "Delete";
  remove.setAttribute("aria-label", `Delete ${item.title}`);
  remove.addEventListener("click", () => deleteLink(item));

  heading.append(title, remove);

  const url = document.createElement("a");
  url.className = "card-url";
  url.href = item.url;
  url.rel = "noreferrer";
  url.target = "_blank";
  url.textContent = item.url;

  const meta = document.createElement("div");
  meta.className = "card-meta";

  if (item.tag) {
    const pill = document.createElement("span");
    pill.className = "pill";
    pill.textContent = item.tag;
    meta.append(pill);
  }

  const created = document.createElement("time");
  created.className = "card-date";
  created.dateTime = item.created_at;
  created.textContent = formatDate(item.created_at);
  meta.append(created);

  const li = document.createElement("li");
  li.className = "card";
  li.append(heading, url, meta);
  return li;
}

function formatDate(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

async function deleteLink(item) {
  try {
    const response = await fetch(`${API}/${item.id}`, { method: "DELETE" });
    if (!response.ok && response.status !== 404) {
      const body = await readJSON(response);
      throw new Error(body.error || `Delete failed with ${response.status}`);
    }
    announce(`Deleted "${item.title}".`);
    await load();
  } catch (err) {
    showError(err.message || "Could not delete the link.");
  }
}

ui.form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const payload = {
    url: ui.url.value.trim(),
    title: ui.title.value.trim(),
    tag: ui.tag.value.trim(),
  };

  try {
    const response = await fetch(API, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    const body = await readJSON(response);
    if (!response.ok) throw new Error(body.error || `Save failed with ${response.status}`);
    ui.form.reset();
    announce(`Added "${body.title}".`);
    await load();
  } catch (err) {
    showError(err.message || "Could not save the link.");
  }
});

const onFilterInput = debounce(() => {
  filters = {
    q: ui.search.value.trim(),
    tag: ui.tagFilter.value.trim().toLowerCase(),
  };
  load();
}, DEBOUNCE_MS);

ui.search.addEventListener("input", onFilterInput);
ui.tagFilter.addEventListener("input", onFilterInput);

function debounce(fn, wait) {
  let timer;
  return () => {
    clearTimeout(timer);
    timer = setTimeout(fn, wait);
  };
}

function showError(message) {
  ui.error.textContent = message;
  ui.error.hidden = false;
}

function hideError() {
  ui.error.textContent = "";
  ui.error.hidden = true;
}

function announce(message) {
  ui.status.textContent = message;
  clearTimeout(statusTimer);
  statusTimer = setTimeout(() => {
    ui.status.textContent = "";
  }, STATUS_MS);
}

load();

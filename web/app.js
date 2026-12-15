import { messagePage, request } from "./api.js";
import { createChatClient } from "./chat-client.js";
import { setupChatDialogs } from "./chat-dialogs.js";
import { attempt, button, element, showError } from "./dom.js";

const $ = selector => document.querySelector(selector);
const timeline = $("#timeline");
const workspace = $("#workspace");
const time = new Intl.DateTimeFormat("ru", { hour: "2-digit", minute: "2-digit" });
const day = new Intl.DateTimeFormat("ru", { day: "numeric", month: "short" });
let session = null;
let authMode = "login";
let chats = [];
let selection = null;
let refreshTimer;
let pollTimer;
let listRequest;
let searchRequest;
let search = null;
let readTimer;
let editTarget = null;

async function api(path, options = {}) {
  const owner = session;
  try {
    return await request(path, { ...options, token: owner.token });
  } catch (error) {
    if (owner === session && error.status === 401) signOut("Войдите снова");
    throw error;
  }
}

const dialogs = setupChatDialogs({
  api, getProfile: () => session.profile,
  getChat: () => selection?.chat,
  refreshChats, selectChat,
  onMembers(chatID, items) {
    if (selection?.chat.id !== chatID) return;
    selection.members = new Map(items.map(item => [item.id, item]));
    selection.client.updateReads(items);
    renderConversation();
  }
});

function chatName(chat) {
  return chat.kind === "group" ? chat.title : chat.peer?.display_name || "Личный чат";
}

function renderChats() {
  const query = $("#chat-filter").value.trim().toLowerCase().replace(/^@/, "");
  const rows = chats.filter(chat => [chatName(chat), chat.peer?.username].some(
    value => value?.toLowerCase().includes(query)
  ));
  const list = $("#chat-list");
  list.replaceChildren();
  if (!rows.length) {
    list.append(element("p", "", query ? "Чаты не найдены" : "У вас пока нет чатов"));
    return;
  }

  for (const chat of rows) {
    const row = button("", () => selectChat(chat), "chat-row");
    if (selection?.chat.id === chat.id) row.setAttribute("aria-current", "true");
    const when = chat.last_message && new Date(chat.last_message.created_at);
    const timestamp = when && (when.toDateString() === new Date().toDateString() ? time : day).format(when);
    row.append(element("strong", "", chatName(chat)), element("time", "", timestamp || ""),
      element("span", "preview", chat.last_message?.body || ""),
      element("span", "unread", chat.unread_count ? String(chat.unread_count) : ""));
    list.append(row);
  }
}

async function refreshChats() {
  if (!session) return;
  listRequest?.abort();
  const controller = new AbortController();
  listRequest = controller;
  try {
    const result = await api("/chats", { signal: controller.signal });
    if (controller.signal.aborted) return;
    chats = result.items;
    if (selection) {
      const current = chats.find(chat => chat.id === selection.chat.id);
      if (!current) {
        closeConversation();
        showError("#list-error", "Чат больше недоступен");
        return;
      }
      selection.chat = current;
      $("#chat-title").textContent = chatName(current);
      const positions = [{ id: session.profile.id, last_read_seq: current.last_read_seq }];
      if (current.peer) positions.push({ id: current.peer.id, last_read_seq: current.peer_last_read_seq ?? 0 });
      selection.client.updateReads(positions);
    }
    showError("#list-error");
    renderChats();
  } catch (error) {
    if (!controller.signal.aborted && session) showError("#list-error", error);
  }
}

function queueRefresh() {
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(refreshChats, 180);
}

function showProfile() {
  const { display_name, username } = session.profile;
  $("#profile").textContent = username ? display_name + " · @" + username : display_name;
}

function signOut(message = "") {
  listRequest?.abort();
  clearInterval(pollTimer);
  clearTimeout(refreshTimer);
  closeConversation();
  for (const dialog of document.querySelectorAll("dialog[open]")) dialog.close();
  session = null;
  chats = [];
  workspace.hidden = true;
  $("#auth").hidden = false;
  $("#auth-form").elements.password.value = "";
  $("#chat-filter").value = "";
  showError("#auth-error", message);
}

for (const tab of document.querySelectorAll("[data-auth]")) {
  tab.addEventListener("click", () => {
    authMode = tab.dataset.auth;
    const register = authMode === "register";
    $("#name-field").hidden = !register;
    $("#name-field input").required = register;
    const password = $("#auth-form").elements.password;
    password.autocomplete = register ? "new-password" : "current-password";
    password.minLength = register ? 12 : 1;
    $("#auth-form button[type=submit]").textContent = register ? "Зарегистрироваться" : "Войти";
    for (const item of document.querySelectorAll("[data-auth]")) {
      item.setAttribute("aria-pressed", String(item === tab));
    }
    showError("#auth-error");
  });
}

$("#auth-form").addEventListener("submit", event => {
  event.preventDefault();
  const form = event.currentTarget;
  const { email, password, display_name } = Object.fromEntries(new FormData(form));
  attempt(event.submitter, "#auth-error", async () => {
    if (authMode === "register") await request("/auth/register", {
      method: "POST", body: { email, password, display_name }
    });
    const result = await request("/auth/login", { method: "POST", body: { email, password } });
    const profile = await request("/me", { token: result.access_token });
    session = { token: result.access_token, profile };
    form.elements.password.value = "";
    $("#auth").hidden = true;
    workspace.hidden = false;
    showProfile();
    await refreshChats();
    if (session) pollTimer = setInterval(refreshChats, 15000);
  });
});

$("#logout").onclick = () => signOut();
$("#chat-filter").oninput = renderChats;
$("#new-chat").onclick = dialogs.openNew;
$("#members").onclick = dialogs.openMembers;
$("#back").onclick = closeConversation;

$("#profile").onclick = () => {
  $("#profile-form").elements.username.value = session.profile.username || "";
  showError("#profile-error");
  $("#profile-dialog").showModal();
};

$("#profile-form").onsubmit = event => {
  if (event.submitter.formMethod === "dialog") return;
  event.preventDefault();
  const username = event.currentTarget.elements.username.value;
  attempt(event.submitter, "#profile-error", async () => {
    await api("/me/username", { method: "PUT", body: { username } });
    session.profile = await api("/me");
    showProfile();
    $("#profile-dialog").close();
    await refreshChats();
  });
};

function closeConversation() {
  clearTimeout(readTimer);
  const old = selection;
  selection = null;
  old?.client.stop();
  if ($("#members-dialog").open) $("#members-dialog").close();
  if ($("#edit-dialog").open) $("#edit-dialog").close();
  closeSearch(false);
  workspace.classList.remove("chat-open");
  $("#conversation").hidden = true;
  $("#chat-empty").hidden = false;
  $("#send-form").reset();
  renderChats();
}

function selectChat(chat) {
  chat = chats.find(item => item.id === chat.id) || chat;
  if (!session || selection?.chat.id === chat.id) return;
  closeConversation();
  const current = { chat, members: new Map(), reading: false, follow: true };
  current.client = createChatClient({
    chatID: chat.id,
    getToken: () => session.token,
    onChange(state) {
      if (selection !== current) return;
      renderConversation(state);
      if (state.state === "blocked") queueRefresh();
    },
    onActivity(frame) {
      queueRefresh();
      const actor = frame.message?.author_id ?? frame.read?.user_id;
      if (chat.kind === "group" && (frame.type === "ready" || actor && !current.members.has(actor))) {
        dialogs.refreshMembers(chat.id);
      }
    }
  });
  selection = current;
  workspace.classList.add("chat-open");
  $("#chat-empty").hidden = true;
  $("#conversation").hidden = false;
  $("#members").hidden = chat.kind !== "group";
  $("#chat-title").textContent = chatName(chat);
  showError("#chat-error");
  showError("#list-error");
  current.client.start();
  renderChats();
}

function renderMessage(message, state) {
  const chat = selection.chat;
  const own = message.author_id === session.profile.id;
  const entry = element("li", "message" + (own ? " own" : "") + (message.deleted_at ? " deleted" : ""));
  if (!own && chat.kind === "group") {
    entry.append(element("p", "message-author", selection.members.get(message.author_id)?.display_name || "Участник"));
  }
  entry.append(element("p", "message-body", message.deleted_at ? "Сообщение удалено" : message.body));
  const meta = element("div", "message-meta");
  const stamp = element("time", "", time.format(new Date(message.created_at)));
  stamp.dateTime = message.created_at;
  stamp.title = new Date(message.created_at).toLocaleString("ru");
  meta.append(stamp);
  if (!message.deleted_at && message.edited_at) meta.append(element("span", "", "изменено"));

  if (own && !message.deleted_at) {
    const readers = chat.kind === "direct" ? [chat.peer].filter(Boolean) : [...selection.members.values()];
    const count = readers.filter(reader => reader.id !== session.profile.id &&
      (state.reads.get(reader.id) || 0) >= message.seq).length;
    meta.append(element("span", "", count ? (chat.kind === "group" ? "Прочитали: " + count : "Прочитано") : "Доставлено"));
    meta.append(button("Изменить", () => openEdit(message)), button("Удалить", control => removeMessage(message, control)));
  }
  entry.append(meta);
  return entry;
}

function renderConversation(state = selection?.client.getState()) {
  if (!selection || !state) return;
  const statuses = { connecting: "Подключение", syncing: "Загрузка истории", offline: "Переподключение", blocked: "Доступ к чату закрыт" };
  $("#chat-status").textContent = statuses[state.state] || "";
  $("#send-form button").disabled = state.state === "blocked";
  const list = $("#message-list");
  const previousHeight = timeline.scrollHeight;
  const previousTop = timeline.scrollTop;
  const known = new Map(state.messages.map(message => [message.id, message]));
  timeline.classList.toggle("search-results", Boolean(search));
  const messages = search
    ? search.items.flatMap(message => {
      const current = known.get(message.id);
      if (!current || current.version <= message.version) return [message];
      const stillMatches = !current.deleted_at && current.body.toLowerCase().includes(search.query.toLowerCase());
      return stillMatches ? [current] : [];
    })
    : state.messages;
  const paging = $("#load-older");
  paging.hidden = !(search ? search.before : state.hasOlder);
  paging.disabled = search ? search.loading : state.loading || state.state !== "ready";
  $("#timeline-empty").textContent = messages.length || (!search && state.pending.length) ? "" :
    search ? (search.loading ? "Поиск…" : "Сообщения не найдены") : (state.state === "ready" ? "Сообщений пока нет" : "");
  list.replaceChildren(...messages.map(message => renderMessage(message, state)));
  if (!search) {
    const stored = new Set(state.messages.filter(message => message.author_id === session.profile.id).map(message => message.client_message_id));
    for (const item of state.pending) {
      if (stored.has(item.clientMessageID)) continue;
      const bubble = element("li", "message own");
      const meta = element("div", "message-meta", item.error || (state.state === "ready" ? "Отправляется" : "Ожидает подключения"));
      if (item.error) meta.append(button("Повторить", () => selection.client.retry(item.clientMessageID)));
      bubble.append(element("p", "message-body", item.body), meta);
      list.append(bubble);
    }
    if (selection.follow) timeline.scrollTop = timeline.scrollHeight;
    else if (selection.prepending) timeline.scrollTop = previousTop + timeline.scrollHeight - previousHeight;
  }
  scheduleRead(state);
}

function scheduleRead(state = selection?.client.getState()) {
  if (!selection || search || document.hidden || !document.hasFocus() ||
      state.state !== "ready" || !selection.follow || selection.reading) return;
  const latest = state.messages.at(-1);
  const myID = session.profile.id;
  if (!latest || latest.seq <= (state.reads.get(myID) || 0)) return;
  clearTimeout(readTimer);
  const current = selection;
  readTimer = setTimeout(async () => {
    if (selection !== current || search || !current.follow || document.hidden || !document.hasFocus()) return;
    current.reading = true;
    try {
      const { last_read_seq } = await api("/chats/" + current.chat.id + "/read", {
        method: "PUT", body: { message_id: latest.id }
      });
      if (selection === current) current.client.updateReads([{ id: myID, last_read_seq }]);
      queueRefresh();
    } catch (error) {
      if (selection === current) showError("#chat-error", error);
      return;
    } finally {
      current.reading = false;
    }
    if (selection === current) scheduleRead();
  }, 250);
}

timeline.onscroll = () => {
  if (!selection || search) return;
  selection.follow = timeline.scrollHeight - timeline.clientHeight - timeline.scrollTop < 32;
  if (selection.follow) scheduleRead();
};
window.addEventListener("focus", () => scheduleRead());
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && session) {
    scheduleRead();
    queueRefresh();
  }
});

$("#send-form").onsubmit = event => {
  event.preventDefault();
  if (!selection) return;
  const field = event.currentTarget.elements.body;
  if (!field.value.trim()) return;
  showError("#chat-error");
  closeSearch(false);
  selection.follow = true;
  selection.client.send(field.value);
  field.value = "";
  field.focus();
};

$("#load-older").onclick = async () => {
  const current = selection;
  if (!current) return;
  if (search) {
    await findMessages(search.query, true);
    return;
  }
  current.follow = false;
  current.prepending = true;
  try {
    await current.client.loadOlder();
  } catch (error) {
    if (selection === current && error.name !== "AbortError") showError("#chat-error", error);
  } finally {
    current.prepending = false;
  }
};

$("#search-toggle").onclick = () => {
  $("#search-form").hidden = false;
  $("#search-toggle").setAttribute("aria-expanded", "true");
  $("#search-form").elements.query.focus();
};
$("#search-close").onclick = () => closeSearch();
$("#search-form").onsubmit = event => {
  event.preventDefault();
  const query = event.currentTarget.elements.query.value.trim();
  if (query) findMessages(query);
};

function closeSearch(render = true) {
  searchRequest?.abort();
  clearTimeout(readTimer);
  search = null;
  $("#search-form").hidden = true;
  $("#search-form").reset();
  $("#search-toggle").setAttribute("aria-expanded", "false");
  if (render) renderConversation();
}

async function findMessages(query, more = false) {
  const chatID = selection.chat.id;
  searchRequest?.abort();
  clearTimeout(readTimer);
  searchRequest = new AbortController();
  const { signal } = searchRequest;
  if (!more) {
    search = { query, items: [], before: "" };
    timeline.scrollTop = 0;
  }
  search.loading = true;
  showError("#chat-error");
  renderConversation();
  try {
    const page = await messagePage(chatID, { query, before: search.before, token: session.token, signal });
    if (signal.aborted) return;
    search.items.push(...page.items);
    search.before = page.next_before;
  } catch (error) {
    if (signal.aborted) return;
    if (error.status === 401) signOut("Войдите снова");
    else showError("#chat-error", error);
  } finally {
    if (!signal.aborted) {
      search.loading = false;
      renderConversation();
    }
  }
}

function openEdit(message) {
  editTarget = { selection, message };
  $("#edit-form").elements.body.value = message.body;
  showError("#edit-error");
  $("#edit-dialog").showModal();
}

$("#edit-form").onsubmit = event => {
  if (event.submitter.formMethod === "dialog") return;
  event.preventDefault();
  const target = editTarget;
  const body = event.currentTarget.elements.body.value;
  attempt(event.submitter, "#edit-error", async () => {
    const updated = await api("/chats/" + target.selection.chat.id + "/messages/" + target.message.id, {
      method: "PATCH", body: { body }
    });
    if (selection !== target.selection) return;
    selection.client.updateMessage(updated);
    $("#edit-dialog").close();
    queueRefresh();
  });
};

function removeMessage(message, control) {
  const current = selection;
  if (!window.confirm("Удалить это сообщение?")) return;
  attempt(control, "#chat-error", async () => {
    await api("/chats/" + current.chat.id + "/messages/" + message.id, { method: "DELETE" });
    if (selection === current) {
      const known = current.client.getState().messages.find(item => item.id === message.id) || message;
      if (!known.deleted_at) current.client.updateMessage({
        ...known, body: "", deleted_at: new Date().toISOString(), version: known.version + 1
      });
    }
    queueRefresh();
  });
}

import { messagePage, request } from "./api.js";
import { setupAttachments } from "./chat-attachments.js";
import { createChatClient } from "./chat-client.js";
import { setupChatDialogs } from "./chat-dialogs.js";
import { attempt, button, element, showError } from "./dom.js";

const $ = selector => document.querySelector(selector);
const timeline = $("#timeline");
const workspace = $("#workspace");
const time = new Intl.DateTimeFormat("ru", { hour: "2-digit", minute: "2-digit" });
const day = new Intl.DateTimeFormat("ru", { day: "numeric", month: "short" });
const reactions = {
  like: ["👍", "Нравится"], laugh: ["😂", "Смешно"], heart: ["❤️", "Любовь"],
  wow: ["😮", "Удивление"], sad: ["😢", "Грусть"], angry: ["😠", "Злость"]
};
let session = null;
let sessionGeneration = 0;
const authEvents = typeof BroadcastChannel === "function" ? new BroadcastChannel("messenger-auth") : null;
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
  if (!owner) throw Object.assign(new Error("Войдите снова"), { status: 401 });
  const token = owner.token;
  try {
    return await request(path, { ...options, token });
  } catch (error) {
    if (error.status !== 401 || owner !== session) throw error;
    await refreshAccess(owner, token);
    if (owner !== session) throw new DOMException("Session changed", "AbortError");
    return request(path, { ...options, token: owner.token });
  }
}

function authRequest(path, body = {}) {
  const run = () => request("/auth/" + path, { method: "POST", body });
  return navigator.locks ? navigator.locks.request("messenger-auth", run) : run();
}

async function refreshAccess(owner, rejectedToken) {
  if (!owner || owner !== session) throw new DOMException("Session changed", "AbortError");
  if (owner.token !== rejectedToken) return;
  if (!owner.refreshing) {
    owner.refreshing = authRequest("refresh").then(result => {
      if (owner !== session) throw new DOMException("Session changed", "AbortError");
      if (result.user_id !== owner.profile.id) {
        signOut("Войдите снова");
        throw Object.assign(new Error("Войдите снова"), { status: 401 });
      }
      owner.token = result.access_token;
    }).catch(error => {
      if (error.status === 401 && owner === session) signOut("Войдите снова");
      throw error;
    }).finally(() => { owner.refreshing = null; });
  }
  await owner.refreshing;
}

const attachments = setupAttachments({ api, getCurrent: () => selection });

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
    const indicators = element("span", "chat-indicators");

    if (chat.muted) {
      const mute = element("span", "mute-indicator", "🔕");
      mute.title = "Без уведомлений";
      mute.setAttribute("role", "img");
      mute.setAttribute("aria-label", mute.title);
      indicators.append(mute);
    }
    if (chat.has_unread_mention) {
      const mention = element("span", "mention-mark", "@");
      mention.setAttribute("aria-label", "Непрочитанное упоминание");
      indicators.append(mention);
    }
    if (chat.unread_count) {
      indicators.append(element("span", chat.muted ? "unread muted" : "unread", String(chat.unread_count)));
    }

    const title = element("strong", "", chatName(chat));
    title.title = title.textContent;
    row.append(
      title,
      element("time", "", timestamp || ""),
      element("span", "preview", chat.last_message ? chat.last_message.body || "Вложение" : ""),
      indicators
    );

    list.append(row);
  }
}

function renderMute(chat) {
  $("#mute").setAttribute("aria-pressed", String(Boolean(chat.muted)));
}

function renderChatHeader(chat) {
  const title = $("#chat-title");
  title.textContent = chatName(chat);
  title.title = title.textContent;
  renderMute(chat);
}

$("#mute").onclick = event => {
  const current = selection;
  if (!current) return;

  const muted = !current.chat.muted;
  attempt(event.currentTarget, "#chat-error", async () => {
    await api("/chats/" + current.chat.id + "/mute", {
      method: "PUT",
      body: { muted }
    });

    if (selection === current) {
      current.chat = { ...current.chat, muted };
      renderMute(current.chat);
    }
    chats = chats.map(chat => chat.id === current.chat.id ? { ...chat, muted } : chat);
    renderChats();
    queueRefresh();
  });
};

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
      renderChatHeader(current);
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
  sessionGeneration += 1;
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

authEvents?.addEventListener("message", () => signOut());

async function openSession(token, generation) {
  const profile = await request("/me", { token });
  if (generation !== sessionGeneration) return;
  clearInterval(pollTimer);
  session = { token, profile };
  $("#auth-form").elements.password.value = "";
  $("#auth").hidden = true;
  workspace.hidden = false;
  showProfile();
  await refreshChats();
  if (session?.profile === profile) pollTimer = setInterval(refreshChats, 15000);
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
    const generation = ++sessionGeneration;
    const result = await authRequest("login", { email, password });
    authEvents?.postMessage("changed");
    await openSession(result.access_token, generation);
  });
});

$("#logout").onclick = event => attempt(event.currentTarget, "#list-error", async () => {
  await authRequest("logout");
  signOut();
  authEvents?.postMessage("changed");
});

async function restoreSession() {
  const generation = sessionGeneration;
  const submit = $("#auth-form button[type=submit]");
  submit.disabled = true;
  try {
    const result = await authRequest("refresh");
    await openSession(result.access_token, generation);
  } catch (error) {
    if (error.status !== 401 && generation === sessionGeneration) showError("#auth-error", error);
  } finally {
    submit.disabled = false;
  }
}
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
  old?.filesController.abort();
  old?.client.stop();
  attachments.closePreview();
  if ($("#reaction-dialog").open) $("#reaction-dialog").close();
  if ($("#members-dialog").open) $("#members-dialog").close();
  if ($("#edit-dialog").open) $("#edit-dialog").close();
  closeSearch(false);
  workspace.classList.remove("chat-open");
  $("#conversation").hidden = true;
  $("#chat-empty").hidden = false;
  $("#send-form").reset();
  attachments.renderDraft();
  renderReplyDraft();
  renderChats();
}

function selectChat(chat) {
  chat = chats.find(item => item.id === chat.id) || chat;
  if (!session || selection?.chat.id === chat.id) return;
  closeConversation();
  const current = {
    chat, members: new Map(), reading: false, follow: true,
    files: [], filesController: new AbortController(), uploading: false, reacting: new Set()
  };
  current.client = createChatClient({
    chatID: chat.id,
    getPage: (id, options) => messagePage(id, { ...options, send: api }),
    getToken: () => session.token,
    refreshToken: token => refreshAccess(session, token),
    onChange(state) {
      if (selection !== current) return;
      renderConversation(state);
      if (state.state === "blocked") {
        current.filesController.abort();
        attachments.closePreview();
        attachments.renderDraft();
        queueRefresh();
      }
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
  renderChatHeader(chat);
  showError("#chat-error");
  showError("#list-error");
  current.client.start();
  attachments.renderDraft();
  renderChats();
}

function renderReplyDraft() {
  const reply = selection?.replyDraft;
  $("#reply-draft").hidden = !reply;
  $("#reply-draft-text").textContent = reply ? reply.body || "Вложение" : "";
}

$("#reply-cancel").onclick = () => {
  if (selection) selection.replyDraft = null;
  renderReplyDraft();
};

async function jumpToReply(id) {
  const current = selection;
  if (!current || current.jumping) return;

  current.jumping = true;
  current.follow = false;
  closeSearch(false);

  try {
    while (selection === current) {
      const state = current.client.getState();

      if (state.messages.some(message => message.id === id)) {
        renderConversation(state);
        const selector = '[data-message-id="' + CSS.escape(id) + '"]';
        const node = timeline.querySelector(selector);
        node?.scrollIntoView({ block: "center" });
        node?.focus({ preventScroll: true });
        return;
      }

      if (!state.hasOlder || state.loading || state.state !== "ready") break;
      await current.client.loadOlder();
    }

    if (selection === current) {
      showError("#chat-error", "Не удалось открыть оригинал сообщения");
    }
  } catch (error) {
    if (selection === current && error.name !== "AbortError") {
      showError("#chat-error", error);
    }
  } finally {
    current.jumping = false;
  }
}

function messageBody(body) {
  const node = element("p", "message-body");
  const mentions = /(?<![@_\p{L}\p{N}])@[A-Za-z0-9_]{3,32}(?![_\p{L}\p{N}])/gu;
  let end = 0;
  for (const match of body.matchAll(mentions)) {
    node.append(body.slice(end, match.index), element("span", "mention-mark", match[0]));
    end = match.index + match[0].length;
  }
  node.append(body.slice(end));
  return node;
}

async function setReaction(current, message, kind) {
  if (selection !== current || current.reacting.has(message.id)) return;
  current.reacting.add(message.id);
  showError("#chat-error");
  renderConversation();
  const mine = message.reactions?.some(item => item.kind === kind && item.mine);
  try {
    const updated = await api("/chats/" + current.chat.id + "/messages/" + message.id + "/reactions/" + kind, {
      method: mine ? "DELETE" : "PUT"
    });
    if (selection === current) current.client.updateMessage(updated);
  } catch (error) {
    if (selection === current) showError("#chat-error", error);
  } finally {
    current.reacting.delete(message.id);
    if (selection === current) renderConversation();
  }
}

function reactionButton(current, message, kind, summary, action) {
  const [emoji, label] = reactions[kind];
  const control = button(emoji + (summary ? " " + summary.count : ""), action, "reaction");
  control.dataset.reaction = kind;
  control.title = label;
  control.setAttribute("aria-label", summary ? label + ", " + summary.count : label);
  control.setAttribute("aria-pressed", String(Boolean(summary?.mine)));
  control.disabled = current.reacting.has(message.id);
  return control;
}

function openReactions(current, message) {
  const dialog = $("#reaction-dialog");
  $("#reaction-options").replaceChildren(...Object.keys(reactions).map(kind =>
    reactionButton(current, message, kind, message.reactions?.find(item => item.kind === kind), () => {
      dialog.close();
      const latest = current.client.getState().messages.find(item => item.id === message.id) || message;
      if (!latest.deleted_at) setReaction(current, latest, kind);
    })
  ));
  dialog.showModal();
}

function renderMessage(message, state, known) {
  const current = selection;
  const chat = selection.chat;
  const own = message.author_id === session.profile.id;
  const entry = element("li", "message" + (own ? " own" : "") + (message.deleted_at ? " deleted" : ""));
  entry.dataset.messageId = message.id;
  entry.tabIndex = -1;
  if (!own && chat.kind === "group") {
    entry.append(element("p", "message-author", selection.members.get(message.author_id)?.display_name || "Участник"));
  }

  if (!message.deleted_at && message.reply) {
    const original = known.get(message.reply.id);
    const preview = original && original.version >= message.reply.version
      ? { body: original.body.slice(0, 120), deleted: Boolean(original.deleted_at) }
      : message.reply;

    entry.append(button(
      preview.deleted ? "Сообщение удалено" : preview.body || "Вложение",
      () => jumpToReply(message.reply.id),
      "quiet reply-preview"
    ));
  }

  if (message.deleted_at) {
    entry.append(element("p", "message-body", "Сообщение удалено"));
  } else {
    if (message.body) entry.append(messageBody(message.body));
    if (message.attachments?.length) entry.append(attachments.renderList(current, message.attachments));
    const summaries = (message.reactions || []).filter(item => Object.hasOwn(reactions, item.kind));
    if (summaries.length) {
      const row = element("div", "message-reactions");
      row.append(...summaries.map(item =>
        reactionButton(current, message, item.kind, item, () => setReaction(current, message, item.kind))
      ));
      entry.append(row);
    }
  }
  const meta = element("div", "message-meta");
  const stamp = element("time", "", time.format(new Date(message.created_at)));
  stamp.dateTime = message.created_at;
  stamp.title = new Date(message.created_at).toLocaleString("ru");
  meta.append(stamp);
  if (!message.deleted_at && message.edited_at) meta.append(element("span", "", "изменено"));

  if (!message.deleted_at) {
    const reply = button("Ответить", () => {
      if (current.uploading) return;
      selection.replyDraft = message;
      renderReplyDraft();
      $("#send-form textarea").focus();
    });
    const react = button("Реакция", () => openReactions(current, message));
    react.disabled = current.reacting.has(message.id);
    meta.append(reply, react);
  }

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
  renderComposer(state);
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
  list.replaceChildren(...messages.map(message => renderMessage(message, state, known)));
  if (!search) {
    const stored = new Set(state.messages.filter(message => message.author_id === session.profile.id).map(message => message.client_message_id));
    for (const item of state.pending) {
      if (stored.has(item.clientMessageID)) continue;
      const bubble = element("li", "message own");
      const meta = element("div", "message-meta", item.error || (state.state === "ready" ? "Отправляется" : "Ожидает подключения"));
      if (item.error) meta.append(button("Повторить", () => selection.client.retry(item.clientMessageID)));
      if (item.body) bubble.append(messageBody(item.body));
      if (item.attachments.length) bubble.append(attachments.renderList(selection, item.attachments, true));
      bubble.append(meta);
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

function renderComposer(state = selection?.client.getState()) {
  const uploading = Boolean(selection?.uploading);
  const blocked = state?.state === "blocked";
  $("#send-form").elements.body.readOnly = uploading || blocked;
  $("#reply-cancel").disabled = uploading;
  $("#send").disabled = uploading || blocked;
  $("#send").textContent = uploading ? "Загрузка…" : "Отправить";
}

$("#send-form textarea").onkeydown = event => {
  if (event.key !== "Enter" || event.shiftKey || event.isComposing || event.keyCode === 229) return;
  event.preventDefault();
  if (!event.repeat && !$("#send").disabled) $("#send-form").requestSubmit($("#send"));
};

$("#send-form").onsubmit = async event => {
  event.preventDefault();
  const current = selection;
  if (!current || current.uploading || current.client.getState().state === "blocked") return;
  const field = event.currentTarget.elements.body;
  const body = field.value;
  if (!body.trim() && !current.files.length) return;
  showError("#chat-error");
  let files = [];
  if (current.files.length) {
    current.uploading = true;
    renderComposer();
    attachments.renderDraft();
    try {
      files = await attachments.upload(current);
    } catch (error) {
      if (selection === current && error.name !== "AbortError") showError("#chat-error", error);
      return;
    } finally {
      current.uploading = false;
      if (selection === current) {
        renderComposer();
        attachments.renderDraft();
      }
    }
  }
  if (selection !== current || current.filesController.signal.aborted) return;
  closeSearch(false);
  current.follow = true;
  current.client.send(body, current.replyDraft?.id, files);
  current.replyDraft = null;
  current.files = [];
  renderReplyDraft();
  attachments.renderDraft();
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
    const page = await messagePage(chatID, { query, before: search.before, signal, send: api });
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

restoreSession();

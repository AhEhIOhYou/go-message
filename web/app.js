import { messagePage, request } from "./api.js";
import { setupAttachments } from "./chat-attachments.js?v=202612211401";
import { createChatClient } from "./chat-client.js";
import { setupChatDialogs } from "./chat-dialogs.js";
import { attempt, button, element, showError, trackViewport } from "./dom.js?v=202612211401";
import { setupPush } from "./push.js";

trackViewport();

const $ = selector => document.querySelector(selector);
const timeline = $("#timeline");
const workspace = $("#workspace");
const authForm = $("#auth-form");
const authTabs = [...authForm.querySelectorAll("[data-auth]")];
const usernameForm = $("#username-form");
const profileForm = $("#profile-form");
const messageActionsDialog = $("#message-actions-dialog");
const time = new Intl.DateTimeFormat("ru", { hour: "2-digit", minute: "2-digit" });
const day = new Intl.DateTimeFormat("ru", { day: "numeric", month: "short" });
const reactions = {
  like: ["👍", "Нравится"], laugh: ["😂", "Смешно"], heart: ["❤️", "Любовь"],
  wow: ["😮", "Удивление"], sad: ["😢", "Грусть"], angry: ["😠", "Злость"]
};
let session = null;
let sessionGeneration = 0;
const push = setupPush({
  api,
  getSession: () => session
});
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
let messageActionTarget = null;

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
  const control = $("#mute");
  control.setAttribute("aria-pressed", String(Boolean(chat.muted)));
  control.title = chat.muted ? "Включить уведомления" : "Отключить уведомления";
  control.querySelector(".bell-active")?.toggleAttribute("hidden", Boolean(chat.muted));
  control.querySelector(".bell-muted")?.toggleAttribute("hidden", !chat.muted);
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
  session?.controller.abort();
  listRequest?.abort();
  clearInterval(pollTimer);
  clearTimeout(refreshTimer);
  closeConversation();
  for (const dialog of document.querySelectorAll("dialog[open]")) dialog.close();
  session = null;
  chats = [];
  workspace.hidden = true;
  $("#username-step").hidden = true;
  usernameForm.reset();
  usernameForm.elements.username.removeAttribute("aria-invalid");
  showError("#username-error");
  $("#auth").hidden = false;
  authForm.elements.password.value = "";
  $("#chat-filter").value = "";
  showError("#auth-error", message);
  push.clear();
}

authEvents?.addEventListener("message", () => signOut());

async function openSession(token, generation) {
  const profile = await request("/me", { token });
  if (generation !== sessionGeneration) return;
  clearInterval(pollTimer);
  session = { token, profile, controller: new AbortController() };
  authForm.elements.password.value = "";
  $("#auth").hidden = true;
  if (!profile.username) {
    workspace.hidden = true;
    $("#username-step").hidden = false;
    return;
  }
  await openWorkspace();
}

async function openWorkspace() {
  $("#username-step").hidden = true;
  workspace.hidden = false;
  showProfile();
  void push.prepare(session);
  clearInterval(pollTimer);
  pollTimer = setInterval(refreshChats, 15000);
  await refreshChats();
}

function setAuthMode(mode) {
  authMode = mode;
  const register = mode === "register";
  $("#name-field").hidden = !register;
  authForm.elements.display_name.required = register;
  authForm.elements.password.autocomplete = register ? "new-password" : "current-password";
  authForm.elements.password.minLength = register ? 12 : 1;
  authForm.querySelector("button[type=submit]").textContent = register ? "Зарегистрироваться" : "Войти";
  for (const tab of authTabs) tab.setAttribute("aria-pressed", String(tab.dataset.auth === mode));
  showError("#auth-error");
}

for (const tab of authTabs) tab.addEventListener("click", () => setAuthMode(tab.dataset.auth));

authForm.addEventListener("submit", event => {
  event.preventDefault();
  const submit = event.submitter || authForm.querySelector("button[type=submit]");
  if (session || submit.disabled) return;
  const { email, password, display_name } = Object.fromEntries(new FormData(authForm));
  const register = authMode === "register";
  const generation = ++sessionGeneration;
  attempt(submit, "#auth-error", async () => {
    let accountCreated = false;
    for (const tab of authTabs) tab.disabled = true;
    try {
      if (register) {
        await request("/auth/register", { method: "POST", body: { email, password, display_name } });
        if (generation !== sessionGeneration) return;
        accountCreated = true;
        setAuthMode("login");
      }
      const result = await authRequest("login", { email, password });
      if (generation !== sessionGeneration) return;
      authEvents?.postMessage("changed");
      await openSession(result.access_token, generation);
    } catch (error) {
      if (generation !== sessionGeneration) return;
      if (register && error.code === "email_taken") {
        setAuthMode("login");
        throw new Error("Этот email уже зарегистрирован. Войдите, чтобы продолжить.");
      }
      if (accountCreated) throw new Error("Аккаунт создан. Войдите, чтобы продолжить.");
      throw error;
    } finally {
      for (const tab of authTabs) tab.disabled = false;
    }
  });
});

for (const [control, errorID] of [["#logout", "#list-error"], ["#username-logout", "#username-error"]]) {
  $(control).onclick = event => attempt(event.currentTarget, errorID, async () => {
    const owner = session;
    await authRequest("logout");
    if (session !== owner) return;
    signOut();
    authEvents?.postMessage("changed");
  });
}

async function restoreSession() {
  const generation = sessionGeneration;
  const submit = authForm.querySelector("button[type=submit]");
  submit.disabled = true;
  try {
    const result = await authRequest("refresh");
    await openSession(result.access_token, generation);
  } catch (error) {
    if (error.status !== 401 && generation === sessionGeneration) showError("#auth-error", error);
  } finally {
    submit.disabled = false;
    if (generation === sessionGeneration && !session) $("#auth").hidden = false;
  }
}
$("#chat-filter").oninput = renderChats;
$("#new-chat").onclick = dialogs.openNew;
$("#members").onclick = dialogs.openMembers;
$("#back").onclick = closeConversation;
$("#close-chat").onclick = closeConversation;

$("#profile").onclick = () => {
  profileForm.elements.username.value = session.profile.username || "";
  profileForm.elements.username.removeAttribute("aria-invalid");
  showError("#profile-error");
  $("#profile-dialog").showModal();
};

function submitUsername(event, errorID, onSaved) {
  if (event.submitter?.formMethod === "dialog") return;
  event.preventDefault();
  const form = event.currentTarget;
  const field = form.elements.username;
  const submit = event.submitter || form.querySelector('button[type="submit"]');
  const cancel = form.querySelector('[formmethod="dialog"]');
  const owner = session;
  if (!owner || submit.disabled) return;
  const raw = field.value.trim().replace(/^@/, "");
  if (!/^[A-Za-z0-9_]{3,32}$/.test(raw)) {
    field.setAttribute("aria-invalid", "true");
    showError(errorID, "Введите от 3 до 32 латинских букв, цифр или знаков подчёркивания.");
    field.focus({ preventScroll: true });
    return;
  }
  const username = raw.toLowerCase();
  attempt(submit, errorID, async () => {
    field.readOnly = true;
    if (cancel) cancel.disabled = true;
    try {
      await api("/me/username", {
        method: "PUT", body: { username }, signal: owner.controller.signal
      });
      if (owner !== session) return;
      owner.profile = { ...owner.profile, username };
      await onSaved();
    } catch (error) {
      if (owner !== session) return;
      if (error.code === "username_taken") {
        field.setAttribute("aria-invalid", "true");
        throw new Error("Этот username уже занят. Выберите другой.");
      }
      if (error.status === 401) {
        signOut("Войдите снова, чтобы продолжить");
        return;
      }
      if (!error.status || error.status >= 500) throw new Error("Не удалось сохранить username. Повторите попытку.");
      throw error;
    } finally {
      field.readOnly = false;
      if (cancel) cancel.disabled = false;
    }
  });
}

for (const [form, errorID] of [[usernameForm, "#username-error"], [profileForm, "#profile-error"]]) {
  form.elements.username.addEventListener("input", event => {
    event.target.removeAttribute("aria-invalid");
    showError(errorID);
  });
}

usernameForm.onsubmit = event => submitUsername(event, "#username-error", openWorkspace);
$("#profile-dialog").addEventListener("cancel", event => {
  if (profileForm.elements.username.readOnly) event.preventDefault();
});
profileForm.onsubmit = event => submitUsername(event, "#profile-error", async () => {
  showProfile();
  $("#profile-dialog").close();
  await refreshChats();
});

function closeConversation() {
  cancelScheduledRead();
  const old = selection;
  selection = null;
  old?.filesController.abort();
  old?.client.stop();
  attachments.closePreview();
  if (messageActionsDialog.open) messageActionsDialog.close();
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
        if (node) {
          const item = node.getBoundingClientRect();
          const viewport = timeline.getBoundingClientRect();
          timeline.scrollTop += item.top - viewport.top - (viewport.height - item.height) / 2;
          node.focus({ preventScroll: true });
        }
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

function messageControl(id, selector = ".message-more") {
  return timeline.querySelector('[data-message-id="' + CSS.escape(id) + '"] ' + selector);
}

messageActionsDialog.addEventListener("close", () => {
  if (messageActionsDialog.open) return;
  const target = messageActionTarget;
  messageActionTarget = null;
  if (target && selection === target.current && document.activeElement === document.body) {
    messageControl(target.id)?.focus({ preventScroll: true });
  }
});

function replyToMessage(current, message) {
  if (selection !== current || current.uploading || current.client.getState().state === "blocked") return;
  const latest = current.client.getState().messages.find(item => item.id === message.id) || message;
  if (latest.deleted_at) return;
  current.replyDraft = latest;
  renderReplyDraft();
  $("#send-form textarea").focus({ preventScroll: true });
}

function openMessageActions(current, message, own, delivery) {
  messageActionTarget = { current, id: message.id };
  const latest = () => current.client.getState().messages.find(item => item.id === message.id) || message;
  const action = run => control => {
    const item = latest();
    messageActionsDialog.close();
    if (selection === current && !item.deleted_at) run(item, control);
  };
  $("#message-actions-info").textContent = [
    time.format(new Date(message.created_at)), message.edited_at && "Изменено", delivery
  ].filter(Boolean).join(" · ");
  $("#reaction-options").replaceChildren(...Object.keys(reactions).map(kind =>
    reactionButton(current, message, kind, message.reactions?.find(item => item.kind === kind),
      action(item => setReaction(current, item, kind)))
  ));
  const actions = $("#message-actions");
  actions.replaceChildren();
  if (own) {
    if (message.body) actions.append(button("Изменить", action(openEdit)));
    actions.append(button("Удалить", action(removeMessage), "quiet danger"));
  }
  messageActionsDialog.showModal();
}

function renderMessage(message, state, known) {
  const current = selection;
  const chat = selection.chat;
  const own = message.author_id === session.profile.id;
  const row = element("li", "message-row" + (own ? " own" : ""));
  row.dataset.messageId = message.id;
  row.tabIndex = -1;
  const entry = element("div", "message" + (message.deleted_at ? " deleted" : ""));
  row.append(entry);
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
      const reactionRow = element("div", "message-reactions");
      reactionRow.append(...summaries.map(item =>
        reactionButton(current, message, item.kind, item, () => setReaction(current, message, item.kind))
      ));
      entry.append(reactionRow);
    }
  }
  const meta = element("div", "message-meta");
  const stamp = element("time", "", time.format(new Date(message.created_at)));
  stamp.dateTime = message.created_at;
  stamp.title = new Date(message.created_at).toLocaleString("ru");
  if (!message.deleted_at && message.edited_at) {
    const edited = element("abbr", "message-edited", "изм.");
    edited.title = "Изменено";
    meta.append(edited);
  }
  meta.append(stamp);
  let delivery = "";
  if (own && !message.deleted_at) {
    const readers = chat.kind === "direct" ? [chat.peer].filter(Boolean) : [...selection.members.values()];
    const count = readers.filter(reader => reader.id !== session.profile.id &&
      (state.reads.get(reader.id) || 0) >= message.seq).length;
    delivery = count ? (chat.kind === "group" ? "Прочитали: " + count : "Прочитано") : "Доставлено";
    const mark = element("span", "delivery-mark" + (count ? " read" : ""), count ? "✓✓" : "✓");
    mark.setAttribute("aria-hidden", "true");
    mark.title = delivery;
    meta.append(mark, element("span", "sr-only", delivery));
  }
  entry.append(meta);

  if (!message.deleted_at) {
    const reply = button("↩", () => replyToMessage(current, message), "quiet icon-button message-reply");
    reply.setAttribute("aria-label", "Ответить");
    reply.title = "Ответить";
    reply.disabled = current.uploading || state.state === "blocked";
    const more = button("⋯", () => openMessageActions(current, message, own, delivery), "quiet icon-button message-more");
    more.setAttribute("aria-label", "Действия с сообщением");
    more.setAttribute("aria-haspopup", "dialog");
    more.title = "Действия с сообщением";
    const controls = element("div", "message-controls");
    controls.append(reply, more);
    if (own) row.prepend(controls);
    else row.append(controls);
  }
  return row;
}

function renderConversation(state = selection?.client.getState()) {
  if (!selection || !state) return;
  const statuses = { connecting: "Подключение", syncing: "Загрузка истории", offline: "Переподключение", blocked: "Доступ к чату закрыт" };
  $("#chat-status").textContent = statuses[state.state] || "";
  renderComposer(state);
  const list = $("#message-list");
  const focusedControl = document.activeElement?.matches(".message-more, .message-reply")
    ? {
      id: document.activeElement.closest("[data-message-id]").dataset.messageId,
      selector: document.activeElement.matches(".message-reply") ? ".message-reply" : ".message-more"
    } : null;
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
      const row = element("li", "message-row own");
      const bubble = element("div", "message");
      const meta = element("div", "message-meta pending-meta", item.error || (state.state === "ready" ? "Отправляется" : "Ожидает подключения"));
      if (item.error) meta.append(button("Повторить", () => selection.client.retry(item.clientMessageID)));
      if (item.body) bubble.append(messageBody(item.body));
      if (item.attachments.length) bubble.append(attachments.renderList(selection, item.attachments, true));
      bubble.append(meta);
      row.append(bubble);
      list.append(row);
    }
    if (selection.follow) timeline.scrollTop = timeline.scrollHeight;
    else if (selection.prepending) timeline.scrollTop = previousTop + timeline.scrollHeight - previousHeight;
  }
  if (focusedControl) messageControl(focusedControl.id, focusedControl.selector)?.focus({ preventScroll: true });
  scheduleRead(state);
}

function cancelScheduledRead() {
  clearTimeout(readTimer);
  readTimer = undefined;
}

function scheduleRead(state = selection?.client.getState()) {
  if (!selection || search || document.hidden || !document.hasFocus() ||
      state.state !== "ready" || !selection.follow || selection.reading || readTimer !== undefined) return;
  const latest = state.messages.at(-1);
  const myID = session.profile.id;
  if (!latest || latest.seq <= (state.reads.get(myID) || 0)) return;
  const current = selection;
  readTimer = setTimeout(async () => {
    readTimer = undefined;
    if (selection !== current || search || !current.follow || document.hidden || !document.hasFocus()) return;
    const currentState = current.client.getState();
    const latest = currentState.messages.at(-1);
    if (currentState.state !== "ready" || !latest || latest.seq <= (currentState.reads.get(myID) || 0)) return;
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
new ResizeObserver(() => {
  if (selection?.follow && !search) timeline.scrollTop = timeline.scrollHeight;
}).observe(timeline);
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && session) {
    scheduleRead();
    queueRefresh();
  }
});

function renderComposer(state = selection?.client.getState()) {
  const uploading = Boolean(selection?.uploading);
  const blocked = state?.state === "blocked";
  const send = $("#send");
  $("#send-form").elements.body.readOnly = uploading || blocked;
  $("#reply-cancel").disabled = uploading;
  for (const reply of timeline.querySelectorAll(".message-reply")) {
    reply.disabled = uploading || blocked;
  }
  send.disabled = uploading || blocked;
  send.textContent = uploading ? "…" : "↑";
  send.title = uploading ? "Загрузка вложений" : "Отправить";
  send.setAttribute("aria-label", send.title);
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
  field.focus({ preventScroll: true });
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
  $("#search-form").elements.query.focus({ preventScroll: true });
};
$("#search-close").onclick = () => closeSearch();
$("#search-form").onsubmit = event => {
  event.preventDefault();
  const query = event.currentTarget.elements.query.value.trim();
  if (query) findMessages(query);
};

function closeSearch(render = true) {
  searchRequest?.abort();
  cancelScheduledRead();
  search = null;
  $("#search-form").hidden = true;
  $("#search-form").reset();
  $("#search-toggle").setAttribute("aria-expanded", "false");
  if (render) renderConversation();
}

async function findMessages(query, more = false) {
  const chatID = selection.chat.id;
  searchRequest?.abort();
  cancelScheduledRead();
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

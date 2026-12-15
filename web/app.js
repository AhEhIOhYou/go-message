import { createChatClient } from "./chat-client.js";

const $ = selector => document.querySelector(selector);
const stateLabels = { stopped: "Отключён", connecting: "Подключение", syncing: "Сверка истории", ready: "На связи", offline: "Переподключение", blocked: "Доступ отклонён" };
let token = "";
let userID = "";
let accountEpoch = 0;
let authMode = "login";
let chats = [];
let selectedChat = null;
const conversation = { root: $("#conversation"), client: null, lastSent: null };
const logs = [];
let lastHTTPMessage = null;

function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function sanitize(value) {
  if (Array.isArray(value)) return value.map(sanitize);
  if (value && typeof value === "object") {
    return Object.fromEntries(Object.entries(value).map(([key, item]) => [
      key, /password|token|authorization|secret/i.test(key) ? "[скрыто]" : sanitize(item)
    ]));
  }
  return value;
}

function pretty(value) {
  const text = JSON.stringify(sanitize(value), null, 2);
  return text && text.length > 20000 ? text.slice(0, 20000) + "\n… ответ сокращён в журнале" : text;
}

function addLog(protocol, label, data = {}, bad = false) {
  logs.unshift({ protocol, label, data: sanitize(data), bad, time: new Date() });
  if (logs.length > 160) logs.length = 160;
  renderLogs();
}

function renderLogs() {
  $("#log-count").textContent = String(logs.length);
  const target = $("#log-list");
  target.replaceChildren();
  const filter = $("#log-filter").value;
  const visible = logs.filter(entry => filter === "all" || entry.protocol === filter);
  for (const entry of visible) {
    const details = element("details", "log-entry" + (entry.bad ? " bad" : ""));
    const summary = element("summary");
    const time = element("time", "", entry.time.toLocaleTimeString("ru-RU"));
    const protocol = element("span", "protocol" + (entry.protocol === "WS" ? " ws" : ""), entry.protocol);
    summary.append(time, protocol, element("span", "log-summary", entry.label));
    details.append(summary, element("pre", "", pretty(entry.data)));
    target.append(details);
  }
}

function feedback(id, message = "") {
  const target = $(id);
  target.textContent = message;
}

async function api(path, { method = "GET", body, authenticated = true } = {}) {
  const url = new URL(path, location.origin);
  if (url.origin !== location.origin) throw new Error("Запросы доступны только к этому API.");
  const headers = {};
  if (authenticated && token) headers.Authorization = "Bearer " + token;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  addLog("HTTP", method + " " + url.pathname + url.search, { body });
  try {
    const response = await fetch(url, {
      method, headers, body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(10000), cache: "no-store"
    });
    const text = await response.text();
    let data;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    addLog("HTTP", response.status + " " + method + " " + url.pathname, data, !response.ok);
    if (!response.ok) {
      const error = new Error((data && data.error ? data.error : "Ошибка запроса") + " · HTTP " + response.status);
      error.status = response.status;
      error.data = data;
      throw error;
    }
    return { status: response.status, data };
  } catch (error) {
    if (!error.status) addLog("HTTP", "Ошибка сети · " + method + " " + url.pathname, { error: error.message }, true);
    throw error;
  }
}

function setAuthMode(mode) {
  authMode = mode;
  for (const button of document.querySelectorAll("[data-auth-mode]")) {
    button.classList.toggle("selected", button.dataset.authMode === mode);
  }
  $("#display-name-label").hidden = mode !== "register";
  $("#display-name").required = mode === "register";
  $("#password").autocomplete = mode === "register" ? "new-password" : "current-password";
  $("#auth-submit").textContent = mode === "register" ? "Зарегистрироваться" : "Войти";
  feedback("#auth-feedback");
}

function updateAuthUI() {
  $("#auth-fields").hidden = Boolean(token);
  $("#session").hidden = !token;
  $("#refresh-chats").disabled = !token;
  for (const control of document.querySelectorAll("[data-needs-auth]")) control.disabled = !token;
  for (const option of document.querySelectorAll('#request-preset option')) {
    if (["history", "send", "conflict"].includes(option.value)) option.disabled = !selectedChat;
  }
}

function disposeConversation() {
  conversation.client?.stop();
  conversation.client = null;
  conversation.lastSent = null;
  const root = conversation.root;
  root.querySelector('[data-role="state"]').textContent = "";
  root.querySelector('[data-role="message-count"]').textContent = "0";
  root.querySelector('[data-role="messages"]').replaceChildren();
  root.querySelector('[data-role="pending"]').hidden = true;
  root.querySelector('[data-role="body"]').value = "";
  for (const control of root.querySelectorAll("button, textarea")) control.disabled = true;
}

function logout() {
  accountEpoch++;
  disposeConversation();
  token = "";
  userID = "";
  chats = [];
  selectedChat = null;
  lastHTTPMessage = null;
  $("#active-chat-title").textContent = "Чат";
  $("#active-chat-id").textContent = "";
  $("#request-result").textContent = "";
  $("#request-preset").value = "chats";
  applyPreset();
  renderChats();
  updateAuthUI();
  feedback("#auth-feedback");
}

async function loadChats(preferredID = selectedChat?.id) {
  const epoch = accountEpoch;
  const { data } = await api("/chats");
  if (epoch !== accountEpoch) return;
  chats = data.items;
  renderChats();
  const next = chats.find(chat => chat.id === preferredID) || chats[0];
  if (next && selectedChat?.id !== next.id) selectChat(next);
}

function chatName(chat) {
  return chat.title || "Личный чат · " + chat.id.slice(0, 8);
}

function renderChats() {
  const target = $("#chat-list");
  target.replaceChildren();
  $("#chat-count").textContent = String(chats.length);
  for (const chat of chats) {
    const button = element("button", "chat-option" + (chat.id === selectedChat?.id ? " active" : ""));
    button.type = "button";
    button.textContent = chatName(chat);
    button.title = chat.id;
    button.addEventListener("click", () => selectChat(chat));
    target.append(button);
  }
}

function timestampKey(value) {
  const match = String(value).match(/^(.*?)(?:\.(\d+))?(Z|[+-]\d{2}:\d{2})$/);
  if (!match) return BigInt(Date.parse(value) || 0) * 1000000n;
  return BigInt(Date.parse(match[1] + match[3])) * 1000000n +
    BigInt((match[2] || "").padEnd(9, "0").slice(0, 9));
}

function renderConversation(snapshot) {
  const root = conversation.root;
  const connectionState = root.querySelector('[data-role="state"]');
  connectionState.textContent = stateLabels[snapshot.state] || snapshot.state;
  root.querySelector('[data-action="connect"]').disabled = !["stopped", "blocked"].includes(snapshot.state);
  root.querySelector('[data-action="disconnect"]').disabled = ["stopped", "blocked"].includes(snapshot.state);
  root.querySelector('[data-role="body"]').disabled = false;
  root.querySelector('[data-role="send"]').disabled = false;
  root.querySelector('[data-role="send"]').textContent = snapshot.state === "ready" ? "Отправить" : "В очередь";
  root.querySelector('[data-action="send-disconnect"]').disabled = false;
  root.querySelector('[data-action="repeat"]').disabled = !conversation.lastSent;
  root.querySelector('[data-role="message-count"]').textContent = String(snapshot.messages.length);
  const list = root.querySelector('[data-role="messages"]');
  const atBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 70;
  const scrollTop = list.scrollTop;
  const messages = [...snapshot.messages].sort((a, b) => {
    const left = timestampKey(a.created_at);
    const right = timestampKey(b.created_at);
    return left < right ? -1 : left > right ? 1 : a.id.localeCompare(b.id);
  });
  list.replaceChildren();
  for (const message of messages) {
    const node = element("article", "message" + (message.author_id === userID ? " own" : ""));
    node.dataset.messageId = message.id;
    const meta = element("div", "message-meta");
    meta.append(element("span", "", message.author_id === userID ? "Вы" : message.author_id.slice(0, 8)),
      element("time", "", new Date(message.created_at).toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit", second: "2-digit" })));
    const id = element("span", "message-id mono", message.id.slice(0, 8));
    id.title = "message.id: " + message.id + "\nclient_message_id: " + (message.client_message_id || "нет");
    node.append(meta, element("div", "message-bubble", message.body), id);
    list.append(node);
  }
  if (atBottom) list.scrollTop = list.scrollHeight;
  else list.scrollTop = scrollTop;
  const pending = root.querySelector('[data-role="pending"]');
  pending.hidden = snapshot.pending.length === 0;
  pending.replaceChildren(element("strong", "", "Без подтверждения: " + snapshot.pending.length));
  for (const item of snapshot.pending) {
    const row = element("div", "pending-row");
    row.append(element("span", "", item.body.slice(0, 80) + " · " + (item.error || (item.requestID ? "ожидает ответа" : "в очереди"))));
    if (item.error) {
      const retry = element("button", "button small", "Повторить");
      retry.type = "button";
      retry.addEventListener("click", () => conversation.client.retry(item.clientMessageID));
      row.append(retry);
    }
    pending.append(row);
  }
}

function selectChat(chat) {
  if (selectedChat?.id === chat.id && conversation.client) return;
  disposeConversation();
  selectedChat = chat;
  lastHTTPMessage = null;
  $("#active-chat-title").textContent = chatName(chat);
  $("#active-chat-id").textContent = chat.id;
  renderChats();
  updateAuthUI();
  conversation.client = createChatClient({
    chatID: chat.id,
    getToken: () => token,
    onChange: renderConversation,
    onEvent: event => addLog(event.protocol, event.label, event.data, event.bad)
  });
  conversation.client.start();
  if (["history", "send", "conflict"].includes($("#request-preset").value)) applyPreset();
}

function sendMessage(disconnect = false) {
  if (!conversation.client) return;
  const field = conversation.root.querySelector('[data-role="body"]');
  if (!field.value.trim()) { field.reportValidity(); return; }
  const body = field.value;
  const clientMessageID = conversation.client.send(body);
  conversation.lastSent = { body, clientMessageID };
  field.value = "";
  if (disconnect) conversation.client.stop();
  renderConversation(conversation.client.getState());
}

function applyPreset() {
  const kind = $("#request-preset").value;
  const chatPath = selectedChat ? "/chats/" + selectedChat.id + "/messages" : "/chats";
  const method = $("#request-method");
  const path = $("#request-path");
  let body = null;
  method.value = "GET";
  if (kind === "chats") path.value = "/chats";
  if (kind === "me") path.value = "/me";
  if (kind === "history") path.value = chatPath + "?limit=100";
  if (kind === "health") path.value = "/healthz";
  if (kind === "readiness") path.value = "/readyz";
  if (kind === "send" || kind === "conflict") {
    method.value = "POST";
    path.value = chatPath;
    const saved = lastHTTPMessage || conversation.client?.getState().messages.find(message => message.author_id === userID && message.client_message_id);
    body = kind === "conflict" ? {
      client_message_id: saved?.client_message_id || "",
      body: saved ? saved.body + " — другой текст" : "Сначала отправь сообщение"
    } : { client_message_id: crypto.randomUUID(), body: "Сообщение через HTTP" };
  }
  $("#request-body").value = body ? JSON.stringify(body, null, 2) : "";
  updateRequestBodyVisibility();
}

function updateRequestBodyVisibility() {
  const visible = !["GET", "HEAD"].includes($("#request-method").value);
  $("#request-body-label").hidden = !visible;
  $("#new-message-key").hidden = !visible;
}

for (const button of document.querySelectorAll("[data-auth-mode]")) button.addEventListener("click", () => setAuthMode(button.dataset.authMode));

$("#auth-form").addEventListener("submit", async event => {
  event.preventDefault();
  const button = $("#auth-submit");
  button.disabled = true;
  feedback("#auth-feedback");
  const email = $("#email").value.trim();
  const password = $("#password").value;
  try {
    if (authMode === "register") {
      await api("/auth/register", { method: "POST", authenticated: false, body: { email, password, display_name: $("#display-name").value } });
    }
    const { data } = await api("/auth/login", { method: "POST", authenticated: false, body: { email, password } });
    logout();
    token = data.access_token;
    $("#password").value = "";
    $("#session-email").textContent = email;
    updateAuthUI();
    const me = await api("/me");
    userID = me.data.id;
    $("#user-id").textContent = "ID: " + userID;
    await loadChats();
  } catch (error) {
    feedback("#auth-feedback", error.message);
  } finally { button.disabled = false; }
});

$("#logout").addEventListener("click", logout);
$("#refresh-chats").addEventListener("click", () => loadChats().catch(error => feedback("#chat-feedback", error.message)));

for (const [selector, path, body] of [
  ["#group-form", "/chats/groups", () => ({ title: $("#group-title").value })],
  ["#direct-form", "/chats/direct", () => ({ user_id: $("#peer-id").value.trim() })]
]) {
  $(selector).addEventListener("submit", async event => {
    event.preventDefault();
    feedback("#chat-feedback");
    const button = event.currentTarget.querySelector("button");
    button.disabled = true;
    try {
      const response = await api(path, { method: "POST", body: body() });
      await loadChats(response.data.id);
      event.target.reset();
    } catch (error) { feedback("#chat-feedback", error.message); }
    finally { button.disabled = !token; }
  });
}

const root = conversation.root;
root.querySelector('[data-action="connect"]').addEventListener("click", () => conversation.client?.start());
root.querySelector('[data-action="disconnect"]').addEventListener("click", () => conversation.client?.stop());
root.querySelector('[data-action="repeat"]').addEventListener("click", () => {
  const previous = conversation.lastSent;
  if (previous) conversation.client.send(previous.body, previous.clientMessageID);
});
root.querySelector('[data-role="composer"]').addEventListener("submit", event => {
  event.preventDefault();
  sendMessage();
});
root.querySelector('[data-action="send-disconnect"]').addEventListener("click", () => sendMessage(true));
root.querySelector('[data-role="body"]').addEventListener("keydown", event => {
  if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
    event.preventDefault();
    sendMessage();
  }
});

$("#request-preset").addEventListener("change", applyPreset);
$("#request-method").addEventListener("change", updateRequestBodyVisibility);
$("#new-message-key").addEventListener("click", () => {
  try {
    const body = JSON.parse($("#request-body").value || "{}");
    body.client_message_id = crypto.randomUUID();
    $("#request-body").value = JSON.stringify(body, null, 2);
  } catch (error) { $("#request-result").textContent = "Некорректный JSON: " + error.message; }
});
$("#request-form").addEventListener("submit", async event => {
  event.preventDefault();
  const button = event.currentTarget.querySelector('button[type="submit"]');
  button.disabled = true;
  try {
    const method = $("#request-method").value;
    const body = ["GET", "HEAD"].includes(method) ? undefined : JSON.parse($("#request-body").value || "{}");
    if ($("#request-preset").value === "conflict" && !body?.client_message_id) {
      throw new Error("Сначала отправь сообщение, затем заново выбери «Конфликт ключа».");
    }
    const response = await api($("#request-path").value, { method, body });
    $("#request-result").textContent = "HTTP " + response.status + "\n" + pretty(response.data);
    if (method === "POST" && response.data?.client_message_id) lastHTTPMessage = { client_message_id: response.data.client_message_id, body: response.data.body };
  } catch (error) { $("#request-result").textContent = error.message + (error.data ? "\n" + pretty(error.data) : ""); }
  finally { button.disabled = false; }
});

$("#health-check").addEventListener("click", async () => {
  try {
    await api("/readyz", { authenticated: false });
    $("#health-status").textContent = "200";
  } catch (error) {
    $("#health-status").textContent = error.status || "Ошибка сети";
  }
});
$("#clear-log").addEventListener("click", () => { logs.length = 0; renderLogs(); });
$("#log-filter").addEventListener("change", renderLogs);
$("#server-address").textContent = location.host;
updateAuthUI();
applyPreset();

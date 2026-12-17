import { messagePage, newID } from "./api.js";

export function createChatClient({
  chatID, getToken, baseURL = location.origin, onChange = () => {}, onActivity = () => {},
  getPage = messagePage, openSocket = url => new WebSocket(url), refreshToken
}) {
  const messages = new Map();
  const pending = new Map();
  const reads = new Map();
  let socket = null;
  let controller = null;
  let stopped = true;
  let state = "stopped";
  let before = "";
  let floor = null;
  let loading = false;
  let retryTimer;
  let retryDelay = 500;

  const getState = () => ({
    state, hasOlder: Boolean(before), loading,
    messages: [...messages.values()].sort((a, b) => a.seq - b.seq),
    pending: [...pending.values()], reads: new Map(reads)
  });
  const notify = () => onChange(getState());

  function merge(message) {
    const saved = messages.get(message.id);
    if (!saved || message.version >= saved.version) messages.set(message.id, message);
  }

  function mergeRead(userID, seq) {
    if (seq <= (reads.get(userID) || 0)) return false;
    reads.set(userID, seq);
    return true;
  }

  function resetAttempts() {
    for (const item of pending.values()) item.requestID = null;
  }

  function flush() {
    if (state !== "ready" || socket?.readyState !== 1) return;
    for (const item of pending.values()) {
      if (item.requestID || item.error) continue;
      item.requestID = newID();
      try {
        socket.send(JSON.stringify({
          type: "message.send",
          request_id: item.requestID,
          client_message_id: item.clientMessageID,
          body: item.body,
          reply_to: item.replyTo || undefined,
          attachment_ids: item.attachments.length ? item.attachments.map(file => file.id) : undefined
        }));
      } catch {
        item.requestID = null;
        socket.close();
        return;
      }
    }
  }

  function applyPage(page) {
    page.items.forEach(merge);
    before = page.next_before;
    floor = page.items.at(-1)?.seq ?? floor;
  }

  async function synchronize(current, token, signal) {
    const previousFloor = floor;
    let cursor = "";
    let oldestPage;
    do {
      oldestPage = await getPage(chatID, { token, before: cursor, signal });
      if (socket !== current || signal.aborted) return;
      oldestPage.items.forEach(merge);
      cursor = oldestPage.next_before;
    } while (cursor && previousFloor !== null && oldestPage.items.at(-1)?.seq > previousFloor);

    before = cursor;
    floor = oldestPage.items.at(-1)?.seq ?? floor;
  }

  function halt(nextState) {
    stopped = true;
    clearTimeout(retryTimer);
    controller?.abort();
    const current = socket;
    socket = null;
    current?.close(1000, "client stopped");
    loading = false;
    resetAttempts();
    state = nextState;
    notify();
  }

  function reconnect() {
    if (stopped) return;
    retryTimer = setTimeout(connect, retryDelay);
    retryDelay = Math.min(retryDelay * 2, 10000);
  }

  function connect() {
    state = "connecting";
    notify();
    const token = getToken();
    const url = new URL("/chats/" + encodeURIComponent(chatID) + "/ws", baseURL);
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    const current = openSocket(url);
    const abort = new AbortController();
    controller = abort;
    socket = current;
    const isCurrent = () => !stopped && socket === current;
    const readyTimer = setTimeout(() => current.close(), 10000);

    current.onopen = () => {
      if (isCurrent()) current.send(JSON.stringify({ type: "auth", token }));
    };

    current.onmessage = async event => {
      if (!isCurrent()) return;
      let frame;
      try {
        frame = JSON.parse(event.data);
      } catch {
        current.close();
        return;
      }
      switch (frame.type) {
        case "ready":
          clearTimeout(readyTimer);
          state = "syncing";
          notify();
          try {
            await synchronize(current, token, abort.signal);
            if (!isCurrent() || abort.signal.aborted) return;
            state = "ready";
            retryDelay = 500;
            flush();
            notify();
            onActivity(frame);
          } catch (error) {
            if (!isCurrent()) return;
            if (error.status === 401 || error.status === 404) halt("blocked");
            else current.close();
          }
          break;
        case "message.created":
        case "message.updated":
        case "message.accepted":
          merge(frame.message);
          if (frame.type === "message.accepted") pending.delete(frame.message.client_message_id);
          notify();
          onActivity(frame);
          break;
        case "read.updated":
          if (mergeRead(frame.read.user_id, frame.read.last_read_seq)) notify();
          onActivity(frame);
          break;
        case "error": {
        const item = [...pending.values()].find(entry => entry.requestID === frame.request_id);
        if (item) {
          item.requestID = null;
          item.error = frame.retry_after > 0
            ? "Слишком много сообщений. Повтори через " + frame.retry_after + " с."
            : frame.error || frame.code;
          notify();
        }
        break;
      }
      }
    };

    current.onclose = async event => {
      clearTimeout(readyTimer);
      if (!isCurrent()) return;
      abort.abort();
      socket = null;
      loading = false;
      resetAttempts();
      if (event.code === 1008) {
        halt("blocked");
        return;
      }
      state = "offline";
      notify();
      if (event.code === 4001 && refreshToken) {
        try {
          await refreshToken(token);
        } catch (error) {
          if (error.status === 401 && !stopped) halt("blocked");
        }
      }
      reconnect();
    };
  }

  return {
    getState,
    start() {
      if (stopped) {
        stopped = false;
        connect();
      }
    },
    stop() {
      halt("stopped");
    },
    async loadOlder() {
      if (state !== "ready" || loading || !before) return;
      const current = socket;
      const signal = controller.signal;
      loading = true;
      notify();
      try {
        const page = await getPage(chatID, { token: getToken(), before, signal });
        if (socket === current && !signal.aborted) applyPage(page);
      } finally {
        if (socket === current) {
          loading = false;
          notify();
        }
      }
    },
    updateMessage(message) {
      merge(message);
      notify();
    },
    updateReads(items) {
      let changed = false;
      for (const item of items) {
        if (mergeRead(item.id, item.last_read_seq)) changed = true;
      }
      if (changed) notify();
    },
    send(body, replyTo = "", attachments = []) {
      const clientMessageID = newID();
      pending.set(clientMessageID, {
        clientMessageID, body, replyTo, attachments: [...attachments], requestID: null, error: null
      });
      flush();
      notify();
    },
    retry(clientMessageID) {
      const item = pending.get(clientMessageID);
      if (!item || item.requestID) return;
      item.error = null;
      flush();
      notify();
    }
  };
}

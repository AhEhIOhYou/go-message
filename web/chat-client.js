export function createChatClient({
  chatID,
  getToken,
  baseURL = location.origin,
  onChange = () => {},
  onEvent = () => {}
}) {
  const messages = new Map();
  const pending = new Map();
  let socket = null;
  let controller = null;
  let stopped = true;
  let state = "stopped";
  let retryTimer;
  let retryDelay = 500;

  const trace = (protocol, label, data = {}, bad = false) =>
    onEvent({ protocol, label, data, bad });
  const sendFrame = (current, frame) => {
    trace("WS", "→ " + frame.type, frame.type === "auth" ? { type: "auth", token: "[скрыто]" } : frame);
    current.send(JSON.stringify(frame));
  };

  const getState = () => ({
    state,
    messages: [...messages.values()],
    pending: [...pending.values()].map(item => ({ ...item }))
  });
  const notify = () => onChange(getState());
  const merge = message => messages.set(message.id, message);
  const resetAttempts = () => {
    for (const item of pending.values()) item.requestID = null;
  };

  function flush() {
    if (state !== "ready" || socket?.readyState !== WebSocket.OPEN) return;
    for (const item of pending.values()) {
      if (item.requestID || item.error) continue;
      item.requestID = crypto.randomUUID();
      try {
        sendFrame(socket, {
          type: "message.send",
          request_id: item.requestID,
          client_message_id: item.clientMessageID,
          body: item.body
        });
      } catch {
        item.requestID = null;
        socket.close();
        return;
      }
    }
  }

  async function loadHistory(current, token, signal) {
    let before = "";
    do {
      const url = new URL("/chats/" + encodeURIComponent(chatID) + "/messages", baseURL);
      url.searchParams.set("limit", "100");
      if (before) url.searchParams.set("before", before);
      trace("HTTP", "GET " + url.pathname + url.search);
      const response = await fetch(url, {
        headers: { Authorization: "Bearer " + token },
        signal: AbortSignal.any([signal, AbortSignal.timeout(10000)])
      });
      trace("HTTP", response.status + " · история", { status: response.status }, !response.ok);
      if (!response.ok) {
        const error = new Error("History HTTP " + response.status);
        error.status = response.status;
        throw error;
      }
      const page = await response.json();
      if (signal.aborted || socket !== current) return;
      page.items.forEach(merge);
      notify();
      before = page.next_before;
    } while (before);
  }

  function halt(nextState) {
    stopped = true;
    clearTimeout(retryTimer);
    controller?.abort();
    const current = socket;
    socket = null;
    current?.close(1000, "client stopped");
    resetAttempts();
    state = nextState;
    notify();
  }

  function connect() {
    if (stopped) return;
    state = "connecting";
    notify();
    const token = getToken();
    const url = new URL("/chats/" + encodeURIComponent(chatID) + "/ws", baseURL);
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    const current = new WebSocket(url);
    trace("WS", "Подключение", { url: url.href });
    const abort = new AbortController();
    socket = current;
    controller = abort;
    const isCurrent = () => !stopped && socket === current;
    const readyTimer = setTimeout(() => current.close(), 10000);

    current.onopen = () => {
      if (isCurrent()) sendFrame(current, { type: "auth", token });
    };

    current.onmessage = async event => {
      if (!isCurrent()) return;
      let frame;
      try {
        frame = JSON.parse(event.data);
      } catch {
        trace("WS", "Некорректный JSON от сервера", {}, true);
        current.close(1000, "invalid JSON");
        return;
      }
      trace("WS", "← " + frame.type, frame, frame.type === "error");
      if (frame.type === "ready") {
        clearTimeout(readyTimer);
        state = "syncing";
        notify();
        try {
          await loadHistory(current, token, abort.signal);
          if (!isCurrent() || abort.signal.aborted) return;
          state = "ready";
          retryDelay = 500;
          flush();
          notify();
        } catch (error) {
          if (!isCurrent()) return;
          trace("HTTP", "Ошибка сверки истории", { error: error.message }, true);
          if (error.status === 401 || error.status === 404) halt("blocked");
          else current.close();
        }
        return;
      }
      if (frame.type === "message.created" || frame.type === "message.accepted") {
        merge(frame.message);
        if (frame.type === "message.accepted") {
          pending.delete(frame.message.client_message_id);
        }
        notify();
      } else if (frame.type === "error") {
        const item = [...pending.values()].find(x => x.requestID === frame.request_id);
        if (item) {
          item.requestID = null;
	          item.error = frame.error || frame.code;
          notify();
        }
      }
    };

    current.onclose = event => {
      clearTimeout(readyTimer);
      if (!isCurrent()) return;
      trace("WS", "Соединение закрыто", { code: event.code, reason: event.reason }, event.code !== 1000);
      abort.abort();
      socket = null;
      resetAttempts();
      if (event.code === 1008) {
        halt("blocked");
        return;
      }
      state = "offline";
      notify();
      retryTimer = setTimeout(connect, retryDelay);
      retryDelay = Math.min(retryDelay * 2, 10000);
    };

    current.onerror = () => {
      if (isCurrent()) trace("WS", "Ошибка соединения", {}, true);
    };
  }

  return {
    getState,
    start() {
      if (!stopped) return;
      stopped = false;
      connect();
    },
    stop() {
      halt("stopped");
    },
    send(body, clientMessageID = crypto.randomUUID()) {
      const existing = pending.get(clientMessageID);
      if (existing) {
        if (existing.body !== body) throw new Error("У этого ключа уже есть неподтверждённое сообщение.");
        flush();
        return clientMessageID;
      }
      pending.set(clientMessageID, { clientMessageID, body, requestID: null, error: null });
      flush();
      notify();
      return clientMessageID;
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

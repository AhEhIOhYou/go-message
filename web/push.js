import { attempt, showError } from "./dom.js";

function decodeKey(encoded) {
  const base64 = encoded
    .replace(/-/g, "+")
    .replace(/_/g, "/")
    .padEnd(Math.ceil(encoded.length / 4) * 4, "=");

  return Uint8Array.from(
    atob(base64),
    char => char.charCodeAt(0)
  );
}

export function setupPush({ api, getSession }) {
  const settings = document.querySelector("#push-settings");
  const enable = document.querySelector("#push-enable");
  const disable = document.querySelector("#push-disable");

  let current = null;

  function clear() {
    current = null;
    settings.hidden = true;
    showError("#push-error");
  }

  function render() {
    enable.hidden = Boolean(current?.registered);
    enable.disabled = !current;
    disable.hidden = !current?.subscription;
  }

  async function save(state, subscription) {
    const { endpoint, keys } = subscription.toJSON();

    await api("/auth/push/subscription", {
      method: "PUT",
      signal: state.owner.controller.signal,
      body: {
        endpoint,
        p256dh: keys.p256dh,
        auth: keys.auth
      }
    });
  }

  async function prepare(owner) {
    clear();

    if (!window.isSecureContext ||
        !("serviceWorker" in navigator) ||
        !("PushManager" in window)) {
      return;
    }

    try {
      const { public_key } = await api("/auth/push/key", {
        signal: owner.controller.signal
      });

      await navigator.serviceWorker.register("/assets/sw.js", {
        scope: "/assets/"
      });

      const registration = await navigator.serviceWorker.ready;

      if (getSession() !== owner) return;

      const state = {
        owner,
        registration,
        key: decodeKey(public_key),
        subscription: null,
        registered: false
      };

      current = state;
      settings.hidden = false;

      const subscription =
        await registration.pushManager.getSubscription();

      if (current !== state) return;

      if (subscription) {
        state.subscription = subscription;
        await save(state, subscription);
        state.registered = true;
      }

      if (current === state) render();
    } catch (error) {
      if (getSession() !== owner || error.status === 404) return;

      settings.hidden = false;
      render();
      showError("#push-error", error);
    }
  }

  enable.onclick = () => {
    const state = current;
    if (!state) return;

    attempt(enable, "#push-error", async () => {
      const subscription =
        await state.registration.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: state.key
        });

      if (current !== state) return;

      state.subscription = subscription;

      await save(state, subscription);

      if (current !== state) return;

      state.registered = true;
      render();

      await state.registration.showNotification("Go Мессенджер", {
        body: "Уведомления включены"
      });
    });
  };

  disable.onclick = () => {
    const state = current;
    if (!state?.subscription) return;

    attempt(disable, "#push-error", async () => {
      const sub = state.subscription;
      await sub.unsubscribe();

      if (current !== state) return;

      state.subscription = null;
      state.registered = false;
      render();

      await api("/auth/push/subscription", {
        method: "DELETE",
        signal: state.owner.controller.signal,
        body: { endpoint: sub.endpoint }
      });
    });
  };

  return { prepare, clear };
}
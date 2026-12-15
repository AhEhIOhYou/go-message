import { attempt, button, element, showError } from "./dom.js";

const $ = selector => document.querySelector(selector);
const newDialog = $("#new-dialog");
const membersDialog = $("#members-dialog");

export function setupChatDialogs({ api, getProfile, getChat, refreshChats, selectChat, onMembers }) {
  let mode = "direct";
  let memberChat = "";
  let membersRequest;
  const picked = new Map();

  function personRow(person, description) {
    const row = element("li");
    const identity = element("span", "", person.display_name);
    identity.append(element("small", "", description.filter(Boolean).join(" · ")));
    row.append(identity);
    return row;
  }

  function bindSearch(formID, resultsID, errorID, current, action) {
    const form = $(formID);
    const results = $(resultsID);
    let version = 0;
    form.addEventListener("reset", () => { version += 1; results.replaceChildren(); });
    form.onsubmit = event => {
      event.preventDefault();
      const query = form.elements.query.value.trim().replace(/^@/, "").toLowerCase();
      if (!/^[a-z0-9_]{2,32}$/.test(query)) {
        showError(errorID, "Введите от 2 до 32 символов username");
        return;
      }
      const searchVersion = ++version;
      const scope = current();
      attempt(event.submitter, errorID, async () => {
        const { items } = await api("/users?" + new URLSearchParams({ q: query }));
        if (scope !== current() || searchVersion !== version) return;
        const people = items.filter(person => person.id !== getProfile().id);
        results.replaceChildren(...people.map(person => {
          const row = personRow(person, [person.username && "@" + person.username]);
          row.append(action(person, scope, row));
          return row;
        }));
        if (!people.length) results.append(element("li", "", "Пользователи не найдены"));
      });
    };
  }

  function setMode(nextMode) {
    mode = nextMode;
    $("#group-form").hidden = mode !== "group";
    $("#people-form").reset();
    showError("#new-error");
    for (const tab of document.querySelectorAll("[data-chat-mode]")) {
      tab.setAttribute("aria-pressed", String(tab.dataset.chatMode === mode));
    }
  }

  function renderPicked() {
    $("#selected-people").replaceChildren(...Array.from(picked.values(), person =>
      button("Убрать " + person.display_name, () => {
        picked.delete(person.id);
        renderPicked();
        renderChoices();
      })
    ));
  }

  function renderChoices() {
    for (const control of $("#people-results").querySelectorAll("[data-person]")) {
      const added = picked.has(control.dataset.person);
      control.textContent = added ? "В списке" : "Выбрать";
      control.disabled = added;
    }
  }

  bindSearch("#people-form", "#people-results", "#new-error", () => newDialog.open ? mode : "", (person, kind) => {
    if (kind === "direct") return button("Написать", control => attempt(control, "#new-error", async () => {
      const chat = await api("/chats/direct", { method: "POST", body: { user_id: person.id } });
      await refreshChats();
      newDialog.close();
      selectChat(chat);
    }));

    const control = button(picked.has(person.id) ? "В списке" : "Выбрать", () => {
      picked.set(person.id, person);
      renderPicked();
      renderChoices();
    });
    control.dataset.person = person.id;
    control.disabled = picked.has(person.id);
    return control;
  });

  for (const tab of document.querySelectorAll("[data-chat-mode]")) {
    tab.onclick = () => setMode(tab.dataset.chatMode);
  }

  $("#group-form").onsubmit = event => {
    event.preventDefault();
    const title = event.currentTarget.elements.title.value.trim();
    const people = [...picked.values()];
    attempt(event.submitter, "#new-error", async () => {
      const chat = await api("/chats/groups", { method: "POST", body: { title } });
      const failures = [];
      for (const person of people) {
        try {
          await api("/chats/" + chat.id + "/members", { method: "POST", body: { user_id: person.id } });
        } catch (error) {
          failures.push(person.display_name + " — " + error.message);
          if (error.status === 401) return;
        }
      }
      await refreshChats();
      newDialog.close();
      selectChat(chat);
      if (failures.length) await openMembers(failures.join(" · "));
    });
  };

  function renderMembers(chatID, items) {
    const me = getProfile().id;
    const myRole = items.find(person => person.id === me)?.role;
    const admin = myRole === "admin";
    $("#invite-form").hidden = !admin;
    $("#rename-form").hidden = !admin;
    const adminCount = items.filter(person => person.role === "admin").length;
    $("#member-list").replaceChildren(...items.map(person => {
      const row = personRow(person, [
        person.username && "@" + person.username,
        person.role === "admin" ? "Администратор" : "Участник"
      ]);
      if (admin && person.role !== "admin") {
        row.append(button("Сделать админом", control => attempt(control, "#member-error", async () => {
          await api("/chats/" + chatID + "/members/" + person.id + "/admin", { method: "PUT" });
          await refreshMembers(chatID);
        })));
      }
      if (admin && (person.role !== "admin" || adminCount > 1)) {
        const text = person.id === me ? "Выйти из группы" : "Удалить";
        row.append(button(text, control => {
          if (!window.confirm(person.id === me ? "Выйти из группы?" : "Удалить участника из группы?")) return;
          attempt(control, "#member-error", async () => {
            await api("/chats/" + chatID + "/members/" + person.id, { method: "DELETE" });
            if (person.id !== me) await refreshMembers(chatID);
            await refreshChats();
          });
        }));
      }
      return row;
    }));
  }

  async function refreshMembers(chatID) {
    if (getChat()?.id !== chatID) return;
    membersRequest?.abort();
    const controller = new AbortController();
    membersRequest = controller;
    try {
      const result = await api("/chats/" + chatID + "/members", { signal: controller.signal });
      if (controller.signal.aborted || getChat()?.id !== chatID) return;
      onMembers(chatID, result.items);
      if (membersDialog.open && memberChat === chatID) renderMembers(chatID, result.items);
    } catch (error) {
      if (!controller.signal.aborted && membersDialog.open && memberChat === chatID) showError("#member-error", error);
    }
  }

  async function openMembers(message = "") {
    const chat = getChat();
    if (chat?.kind !== "group") return;
    memberChat = chat.id;
    $("#member-list").replaceChildren();
    $("#invite-form").hidden = true;
    $("#invite-form").reset();
    $("#rename-form").hidden = true;
    $("#rename-form").elements.title.value = chat.title;
    showError("#member-error", message);
    membersDialog.showModal();
    await refreshMembers(chat.id);
  }

  $("#rename-form").onsubmit = event => {
    event.preventDefault();
    const title = event.currentTarget.elements.title.value.trim();
    attempt(event.submitter, "#member-error", async () => {
      await api("/chats/" + memberChat, { method: "PATCH", body: { title } });
      await refreshChats();
    });
  };

  bindSearch("#invite-form", "#invite-results", "#member-error", () => membersDialog.open ? memberChat : "", (person, chatID, row) =>
    button("Добавить", control => attempt(control, "#member-error", async () => {
      await api("/chats/" + chatID + "/members", { method: "POST", body: { user_id: person.id } });
      row.remove();
      await refreshMembers(chatID);
      await refreshChats();
    }))
  );

  return {
    openNew() {
      picked.clear();
      renderPicked();
      $("#group-form").reset();
      setMode("direct");
      newDialog.showModal();
    },
    openMembers: () => openMembers(),
    refreshMembers
  };
}

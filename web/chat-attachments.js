import { attempt, button, element, showError } from "./dom.js";

const maxFiles = 4;
const maxBytes = 10 * 1024 * 1024;
const $ = selector => document.querySelector(selector);

function attachmentPath(chat, file) {
  const base = "/chats/" + encodeURIComponent(chat.chat.id) + "/attachments";
  return file ? base + "/" + encodeURIComponent(file.id) : base;
}

function attachmentSize(bytes) {
  if (bytes < 1024) return bytes + " Б";
  if (bytes < 1024 * 1024) return Math.round(bytes / 1024) + " КиБ";
  return (bytes / (1024 * 1024)).toFixed(1).replace(".", ",") + " МиБ";
}

export function setupAttachments({ api, getCurrent }) {
  const input = $("#attachment-input");
  const attach = $("#attach");
  const draft = $("#attachment-draft");
  const conversation = $("#conversation");
  const dialog = $("#attachment-dialog");
  const image = $("#attachment-image");
  const status = $("#attachment-status");
  let previewRequest;
  let previewURL;
  let dragDepth = 0;

  function canAddFiles(chat) {
    return chat && !chat.uploading && chat.client.getState().state !== "blocked";
  }

  function clearDrop() {
    dragDepth = 0;
    conversation.classList.remove("file-drop-active");
  }

  function renderDraft() {
    const chat = getCurrent();
    const files = chat?.files || [];
    attach.disabled = !canAddFiles(chat) || files.length >= maxFiles;
    if (!canAddFiles(chat)) clearDrop();
    draft.hidden = !files.length;
    draft.replaceChildren(...files.map(entry => {
      const row = element("li");
      const name = element("span", "attachment-name", entry.file.name);
      name.title = entry.file.name;
      const remove = button("Убрать", () => {
        chat.files = chat.files.filter(item => item !== entry);
        showError("#chat-error");
        renderDraft();
      });
      remove.setAttribute("aria-label", "Убрать " + entry.file.name);
      remove.disabled = chat.uploading;
      row.append(name, remove);
      return row;
    }));
  }

  function addFiles(files) {
    const chat = getCurrent();
    if (!canAddFiles(chat) || !files.length) return;
    if (chat.files.length + files.length > maxFiles) {
      showError("#chat-error", "К сообщению можно прикрепить до четырёх файлов.");
      return;
    }
    const invalid = files.find(file => file.size === 0 || file.size > maxBytes);
    if (invalid) {
      showError("#chat-error", invalid.name + (invalid.size ? " превышает 10 МиБ." : " — пустой файл."));
      return;
    }
    chat.files.push(...files.map(file => ({ file, uploaded: null })));
    showError("#chat-error");
    renderDraft();
  }

  attach.onclick = () => input.click();
  input.onchange = () => {
    const files = [...input.files];
    input.value = "";
    addFiles(files);
  };

  function isFileDrag(event) {
    return Array.from(event.dataTransfer?.types || []).includes("Files") || Boolean(event.dataTransfer?.files?.length);
  }

  conversation.addEventListener("dragenter", event => {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    dragDepth += 1;
    conversation.classList.toggle("file-drop-active", Boolean(canAddFiles(getCurrent())));
  });

  conversation.addEventListener("dragover", event => {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    const allowed = Boolean(canAddFiles(getCurrent()));
    event.dataTransfer.dropEffect = allowed ? "copy" : "none";
    conversation.classList.toggle("file-drop-active", allowed);
  });

  conversation.addEventListener("dragleave", () => {
    dragDepth = Math.max(0, dragDepth - 1);
    if (dragDepth === 0) clearDrop();
  });

  conversation.addEventListener("drop", event => {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    clearDrop();
    if (!canAddFiles(getCurrent())) return;
    const items = Array.from(event.dataTransfer.items || []);
    if (items.some(item => item.webkitGetAsEntry?.()?.isDirectory)) {
      showError("#chat-error", "Перетащите отдельные файлы.");
      return;
    }
    addFiles(Array.from(event.dataTransfer.files || []));
  });

  document.addEventListener("dragover", event => {
    if (isFileDrag(event)) event.preventDefault();
  });
  document.addEventListener("drop", event => {
    if (isFileDrag(event)) event.preventDefault();
    clearDrop();
  });
  document.addEventListener("dragend", clearDrop);

  async function upload(chat) {
    for (const entry of chat.files) {
      if (entry.uploaded) continue;
      const form = new FormData();
      form.append("file", entry.file);
      entry.uploaded = await api(attachmentPath(chat), {
        method: "POST", form, signal: chat.filesController.signal, timeoutMs: 75000
      });
    }
    return chat.files.map(entry => entry.uploaded);
  }

  function clearPreview() {
    previewRequest?.abort();
    previewRequest = undefined;
    image.onload = null;
    image.onerror = null;
    image.removeAttribute("src");
    image.hidden = true;
    if (previewURL) URL.revokeObjectURL(previewURL);
    previewURL = undefined;
  }

  function closePreview() {
    clearPreview();
    if (dialog.open) dialog.close();
  }

  dialog.addEventListener("close", () => {
    if (!dialog.open) clearPreview();
  });

  async function preview(chat, file) {
    if (getCurrent() !== chat) return;
    clearPreview();
    const controller = new AbortController();
    previewRequest = controller;
    $("#attachment-title").textContent = file.name;
    status.textContent = "Загрузка…";
    image.alt = file.name;
    if (!dialog.open) dialog.showModal();
    try {
      const blob = await api(attachmentPath(chat, file), {
        responseType: "blob", signal: controller.signal, timeoutMs: 60000
      });
      if (controller.signal.aborted) return;
      previewURL = URL.createObjectURL(blob);
      image.onload = () => {
        image.hidden = false;
        status.textContent = "";
      };
      image.onerror = () => { status.textContent = "Не удалось открыть изображение."; };
      image.src = previewURL;
    } catch (error) {
      if (!controller.signal.aborted) status.textContent = error.message;
    }
  }

  function renderList(chat, files, pending = false) {
    const list = element("ul", "attachment-list");
    for (const file of files) {
      const row = element("li");
      const name = element("span", "attachment-name", file.name);
      name.title = file.name;
      const size = element("span", "attachment-size", attachmentSize(file.size_bytes));
      row.append(name, size);
      if (!pending) {
        if (file.content_type.startsWith("image/")) {
          row.append(button("Открыть", () => preview(chat, file)));
        }
        const download = button("Скачать", control => attempt(control, "#chat-error", async () => {
          try {
            const blob = await api(attachmentPath(chat, file), {
              responseType: "blob", signal: chat.filesController.signal, timeoutMs: 60000
            });
            if (getCurrent() !== chat) return;
            const url = URL.createObjectURL(blob);
            const link = element("a");
            link.href = url;
            link.download = file.name;
            link.click();
            setTimeout(() => URL.revokeObjectURL(url), 1000);
          } catch (error) {
            if (getCurrent() === chat) throw error;
          }
        }));
        download.setAttribute("aria-label", "Скачать " + file.name);
        row.append(download);
      }
      list.append(row);
    }
    return list;
  }

  return { renderDraft, upload, closePreview, renderList };
}

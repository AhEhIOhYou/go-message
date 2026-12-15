const $ = selector => document.querySelector(selector);

export function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export function button(text, action, className = "quiet") {
  const control = element("button", className, text);
  control.type = "button";
  control.addEventListener("click", () => action(control));
  return control;
}

export function showError(id, error = "") {
  $(id).textContent = error.message || error;
}

export async function attempt(control, errorID, action) {
  if (control.disabled) return;
  control.disabled = true;
  showError(errorID);
  try {
    await action();
  } catch (error) {
    if (error.name !== "AbortError") showError(errorID, error);
  } finally {
    control.disabled = false;
  }
}


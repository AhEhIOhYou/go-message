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

export function trackViewport() {
  const viewport = window.visualViewport;
  const keyboard = navigator.virtualKeyboard;
  const root = document.documentElement;
  const touch = window.matchMedia("(any-pointer: coarse)").matches || navigator.maxTouchPoints > 0;
  const phone = touch && Math.min(window.screen.width, window.screen.height) <= 500;
  if (touch && keyboard) {
    try {
      keyboard.overlaysContent = true;
    } catch {
    }
  }
  let frame = 0;
  let focusInterval;
  let settleTimer;
  let previousHeight;
  let previousTop;

  const isEditing = () => document.activeElement?.matches("input, textarea, [contenteditable=true]");
  const update = () => {
    frame = 0;
    root.toggleAttribute("data-compact-layout", window.innerWidth <= 680 || phone);
    const layoutHeight = window.innerHeight || root.clientHeight;
    const useVisual = viewport?.height > 0 && (Math.abs(viewport.scale - 1) < 0.01 || isEditing());
    const top = useVisual ? Math.max(0, viewport.offsetTop) : 0;
    let height = useVisual ? Math.min(viewport.height, layoutHeight - top) : layoutHeight;

    const rect = keyboard?.boundingRect;
    if (rect?.height > 0 && rect.top < top + height && rect.bottom > top) {
      height = Math.min(height, rect.top - top);
    }

    if (height <= 0) return;
    if (height === previousHeight && top === previousTop) return;
    previousHeight = height;
    previousTop = top;
    root.style.setProperty("--visible-height", height + "px");
    root.style.setProperty("--visible-top", top + "px");
    root.toggleAttribute("data-short-viewport", height < 300);

    const field = document.activeElement;
    const composer = field?.closest(".composer");
    if (composer && isEditing()) {
      const fieldBounds = field.getBoundingClientRect();
      const composerBounds = composer.getBoundingClientRect();
      if (fieldBounds.bottom > composerBounds.bottom) composer.scrollTop += fieldBounds.bottom - composerBounds.bottom;
    }
  };
  const schedule = () => {
    if (!frame) frame = requestAnimationFrame(update);
  };

  function trackFocus() {
    clearInterval(focusInterval);
    clearTimeout(settleTimer);
    schedule();
    settleTimer = setTimeout(schedule, 750);
    if (touch && isEditing() && !document.hidden) focusInterval = setInterval(schedule, 150);
  }

  viewport?.addEventListener("resize", schedule);
  viewport?.addEventListener("scroll", schedule);
  keyboard?.addEventListener("geometrychange", schedule);
  window.addEventListener("resize", schedule);
  window.addEventListener("orientationchange", trackFocus);
  window.addEventListener("pageshow", schedule);
  document.addEventListener("focusin", trackFocus);
  document.addEventListener("focusout", trackFocus);
  document.addEventListener("visibilitychange", trackFocus);
  update();
}

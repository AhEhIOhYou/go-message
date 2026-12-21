self.addEventListener("push", event => {
  let payload = {};

  try {
    payload = event.data?.json() || {};
  } catch {
  }

  event.waitUntil(
    self.registration.showNotification(
      payload.title || "Go Мессенджер",
      {
        body: payload.body || "Новое сообщение",
        tag: payload.tag,
        data: payload.data || {}
      }
    )
  );
});

self.addEventListener("notificationclick", event => {
  event.notification.close();

  event.waitUntil((async () => {
    const windows = await self.clients.matchAll({
      type: "window",
      includeUncontrolled: true
    });

    const existing = windows.find(client =>
      new URL(client.url).pathname.startsWith("/assets/")
    );

    if (existing) {
      await existing.focus();
      return;
    }

    await self.clients.openWindow("/assets/");
  })());
});
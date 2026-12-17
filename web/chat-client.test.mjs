import assert from "node:assert/strict";
import { test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import { createChatClient } from "./chat-client.js";

const chatID = "room";
const message = (seq, version = 1, extra = {}) => ({ id: String(seq), seq, version, ...extra });
const page = (items, next_before = "") => ({ items, next_before });

function fixture(t, getPage, options = {}) {
  const sockets = [];
  const client = createChatClient({
    chatID, getToken: () => "test-token", baseURL: "http://localhost", getPage, ...options,
    openSocket() {
      const current = {
        readyState: 1, sent: [],
        send(data) { this.sent.push(JSON.parse(data)); },
        close(code = 1006) { this.onclose({ code }); },
        receive(type, payload = {}) { return this.onmessage({ data: JSON.stringify({ type, ...payload }) }); }
      };
      sockets.push(current);
      return current;
    }
  });
  t.after(() => client.stop());
  client.start();
  sockets[0].onopen();
  return { client, sockets };
}

test("initial history uses one page and loads older messages through the cursor", async t => {
  const calls = [];
  const { client, sockets } = fixture(t, async (_, { before }) => {
    calls.push(before);
    return before ? page([message(1)]) : page([message(3), message(2)], "2");
  });
  await sockets[0].receive("ready");
  assert.deepEqual(calls, [""]);
  assert.deepEqual(client.getState().messages.map(m => m.seq), [2, 3]);
  await client.loadOlder();
  assert.deepEqual(calls, ["", "2"]);
  assert.deepEqual(client.getState().messages.map(m => m.seq), [1, 2, 3]);
  assert.equal(client.getState().hasOlder, false);
});

test("history and WS preserve the latest version and read cursor", async t => {
  let finishPage;
  const { client, sockets } = fixture(t, () => new Promise(resolve => { finishPage = resolve; }));
  const ready = sockets[0].receive("ready");
  await sockets[0].receive("message.updated", { message: message(1, 3, { deleted_at: "now" }) });
  await sockets[0].receive("message.updated", { message: message(1, 2, { body: "old" }) });
  await sockets[0].receive("read.updated", { read: { user_id: "peer", last_read_seq: 10 } });
  client.updateReads([{ id: "peer", last_read_seq: 8 }]);
  finishPage(page([message(1)]));
  await ready;
  assert.equal(client.getState().messages[0].version, 3);
  assert.equal(client.getState().messages[0].deleted_at, "now");
  assert.equal(client.getState().reads.get("peer"), 10);
});

test("reconnect refetches the loaded window and retries with the original client key", { timeout: 5000 }, async t => {
  const calls = [];
  let connectedBefore = false;
  const { client, sockets } = fixture(t, async (_, { before }) => {
    calls.push(before);
    if (!connectedBefore) return page([message(2)], "2");
    return before ? page([message(2, 2)], "2") : page([message(3)], "3");
  });
  await sockets[0].receive("ready");
  const attachments = [{ id: "image-file" }, { id: "text-file" }];
  client.send("hello", "reply-target", attachments);
  attachments.reverse();
  const original = sockets[0].sent.at(-1);
  sockets[0].close();
  connectedBefore = true;
  while (!sockets[1]) await delay(30);
  await sockets[1].receive("ready");
  assert.deepEqual(calls, ["", "", "3"]);
  assert.equal(client.getState().messages[0].version, 2);
  assert.equal(sockets[1].sent.at(-1).client_message_id, original.client_message_id);
  assert.notEqual(sockets[1].sent.at(-1).request_id, original.request_id);
  assert.equal(sockets[1].sent.at(-1).reply_to, "reply-target");
  assert.deepEqual(sockets[1].sent.at(-1).attachment_ids, ["image-file", "text-file"]);
  await sockets[1].receive("message.accepted", { message: message(4, 1, { client_message_id: original.client_message_id }) });
  assert.equal(client.getState().pending.length, 0);
});

test("an expired WebSocket session refreshes before reconnecting", { timeout: 5000 }, async t => {
  let token = "expired";
  const { client, sockets } = fixture(t, async () => page([]), {
    getToken: () => token,
    async refreshToken(rejected) {
      assert.equal(rejected, "expired");
      token = "fresh";
    }
  });
  await sockets[0].receive("ready");
  client.send("pending");
  const original = sockets[0].sent.at(-1);
  sockets[0].close(4001);
  while (!sockets[1]) await delay(30);
  sockets[1].onopen();
  assert.equal(sockets[1].sent[0].token, "fresh");
  await sockets[1].receive("ready");
  assert.equal(sockets[1].sent.at(-1).client_message_id, original.client_message_id);
});

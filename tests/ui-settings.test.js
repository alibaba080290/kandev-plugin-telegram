import assert from "node:assert/strict";
import test from "node:test";

let importCount = 0;

function element(type, props, ...children) {
  return { type, props: props || {}, children: children.flat() };
}

const ui = new Proxy({}, { get: (_, name) => String(name) });

function textOf(node) {
  if (node === null || node === undefined || node === false) return "";
  if (typeof node === "string" || typeof node === "number") return String(node);
  return node.children.map(textOf).join(" ");
}

function findAll(node, predicate) {
  if (!node || typeof node !== "object") return [];
  const here = predicate(node) ? [node] : [];
  return here.concat(node.children.flatMap((child) => findAll(child, predicate)));
}

function buttonByText(tree, text) {
  const matches = findAll(tree, (n) => n.type === "Button" && textOf(n).includes(text));
  assert.equal(matches.length, 1, `one "${text}" button`);
  return matches[0];
}

function jsonResponse(status, body) {
  return { ok: status >= 200 && status < 300, status, json: async () => body };
}

function makeHost(responses = {}) {
  const calls = [];
  const toasts = [];
  const host = {
    jsx: element,
    ui,
    React: {
      useState: (initial) => [initial, () => {}],
      useEffect: (fn) => fn(),
      useCallback: (fn) => fn,
      useRef: (initial) => ({ current: initial }),
    },
    api: {
      async fetch(path, init) {
        calls.push({ path, method: init?.method });
        const handler = responses[path];
        if (!handler) throw new Error("network down");
        return handler();
      },
    },
    toast: {
      success: (msg) => toasts.push({ kind: "success", msg }),
      error: (msg) => toasts.push({ kind: "error", msg }),
    },
  };
  return { host, calls, toasts };
}

async function loadPlugin() {
  let pluginId;
  let definition;
  Object.defineProperty(globalThis, "window", {
    configurable: true,
    value: {
      registerKandevPlugin(id, pluginDefinition) {
        pluginId = id;
        definition = pluginDefinition;
      },
    },
  });
  const mod = await import(new URL(`../ui/bundle.js?settings-test=${importCount++}`, import.meta.url));
  return { pluginId, definition, mod };
}

const noop = { onRefresh() {}, onTest() {}, testing: false };

test("registers one plugin-settings component under the manifest id", async () => {
  const { pluginId, definition } = await loadPlugin();
  assert.equal(pluginId, "kandev-plugin-telegram");
  const registrations = [];
  const registry = new Proxy(
    {},
    {
      get: (_, method) => (...args) => registrations.push({ method, slot: args[0] }),
    },
  );
  definition.initialize(registry, makeHost().host);
  assert.deepEqual(registrations, [{ method: "registerComponent", slot: "plugin-settings" }]);
});

test("loading state shows a spinner", async () => {
  const { mod } = await loadPlugin();
  const tree = mod.renderStatusCard(makeHost().host, { phase: "loading" }, noop);
  assert.equal(findAll(tree, (n) => n.type === "Spinner").length, 1);
  assert.match(textOf(tree), /Chargement de l’état du bot/);
});

test("error state explains the failure and keeps Refresh", async () => {
  const { mod } = await loadPlugin();
  const tree = mod.renderStatusCard(makeHost().host, { phase: "error", message: "HTTP 500" }, noop);
  assert.equal(findAll(tree, (n) => n.type === "Alert").length, 1);
  assert.match(textOf(tree), /Impossible de charger l’état du bot/);
  assert.match(textOf(tree), /HTTP 500/);
  buttonByText(tree, "Actualiser");
});

test("not configured state lists missing settings and disables Test", async () => {
  const { mod } = await loadPlugin();
  const data = { configured: false, missing: ["bot_token"], running: false, connected: false };
  const tree = mod.renderStatusCard(makeHost().host, { phase: "ready", data }, noop);
  const badge = findAll(tree, (n) => n.type === "Badge")[0];
  assert.equal(textOf(badge), "Configuration requise");
  assert.match(textOf(tree), /Paramètres manquants : Jeton du bot/);
  assert.equal(buttonByText(tree, "Envoyer un message de test").props.disabled, true);
});

test("connected state shows bot, users and last update", async () => {
  const { mod } = await loadPlugin();
  const data = {
    configured: true,
    missing: [],
    running: true,
    connected: true,
    username: "kandev_bot",
    allowed_users: 2,
    last_update_at: "",
    last_error: "",
  };
  const tree = mod.renderStatusCard(makeHost().host, { phase: "ready", data }, noop);
  assert.equal(textOf(findAll(tree, (n) => n.type === "Badge")[0]), "Connecté");
  const text = textOf(tree);
  assert.match(text, /@kandev_bot/);
  assert.match(text, /Utilisateurs autorisés : 2/);
  assert.match(text, /Dernière mise à jour : Jamais/);
  assert.equal(buttonByText(tree, "Envoyer un message de test").props.disabled, false);
  assert.doesNotMatch(text, /—/);
});

test("a stale connected flag is not shown as connected when the bot is not running", async () => {
  const { mod } = await loadPlugin();
  const data = { configured: true, missing: [], running: false, connected: true, last_error: "Jeton refusé par Telegram" };
  const tree = mod.renderStatusCard(makeHost().host, { phase: "ready", data }, noop);
  assert.equal(textOf(findAll(tree, (n) => n.type === "Badge")[0]), "Déconnecté");
  assert.match(textOf(tree), /Dernière erreur : Jeton refusé par Telegram/);
});

test("settings warnings are shown without blocking Test", async () => {
  const { mod } = await loadPlugin();
  const data = { configured: true, missing: [], running: true, connected: true, warnings: ["kandev_url pointe vers cet ordinateur"] };
  const tree = mod.renderStatusCard(makeHost().host, { phase: "ready", data }, noop);
  assert.equal(textOf(findAll(tree, (n) => n.type === "Badge")[0]), "Connecté");
  assert.match(textOf(tree), /Avertissement : kandev_url pointe vers cet ordinateur/);
  assert.equal(buttonByText(tree, "Envoyer un message de test").props.disabled, false);
});

test("a refused alert is shown in the card", async () => {
  const { mod } = await loadPlugin();
  const data = { configured: true, missing: [], running: true, connected: true, last_error: "", alert_error: "Telegram a refusé la requête" };
  const tree = mod.renderStatusCard(makeHost().host, { phase: "ready", data }, noop);
  assert.match(textOf(tree), /Dernier incident de notification : Telegram a refusé la requête/);
});

test("loadStatus reads the status webhook and rejects on HTTP errors", async () => {
  const { mod } = await loadPlugin();
  const ok = makeHost({ "/webhooks/status": () => jsonResponse(200, { configured: true }) });
  assert.deepEqual(await mod.loadStatus(ok.host), { configured: true });
  assert.deepEqual(ok.calls, [{ path: "/webhooks/status", method: "GET" }]);

  const failing = makeHost({ "/webhooks/status": () => jsonResponse(503, { error: "Le plugin est en cours de démarrage" }) });
  await assert.rejects(mod.loadStatus(failing.host), /Le plugin est en cours de démarrage/);
});

test("runTest posts to the test webhook and toasts the outcome", async () => {
  const { mod } = await loadPlugin();
  const ok = makeHost({ "/webhooks/test": () => jsonResponse(200, { ok: true, sent: 2 }) });
  await mod.runTest(ok.host);
  assert.deepEqual(ok.calls, [{ path: "/webhooks/test", method: "POST" }]);
  assert.deepEqual(ok.toasts, [{ kind: "success", msg: "Message de test envoyé à 2 utilisateurs." }]);

  const refused = makeHost({ "/webhooks/test": () => jsonResponse(200, { ok: false, error: "Aucun utilisateur Telegram autorisé." }) });
  await mod.runTest(refused.host);
  assert.deepEqual(refused.toasts, [{ kind: "error", msg: "Aucun utilisateur Telegram autorisé." }]);

  const down = makeHost();
  await mod.runTest(down.host);
  assert.deepEqual(down.toasts, [{ kind: "error", msg: "Impossible de joindre le plugin Telegram." }]);
});

test("the mounted card fetches the status once", async () => {
  const { mod } = await loadPlugin();
  const { host, calls } = makeHost({ "/webhooks/status": () => jsonResponse(200, { configured: false, missing: [] }) });
  const Card = mod.makeStatusCard(host);
  const tree = Card();
  assert.match(textOf(tree), /Chargement de l’état du bot/);
  assert.deepEqual(calls, [{ path: "/webhooks/status", method: "GET" }]);
});

test("the card lists the enabled alerts and configured human steps", async () => {
  const { mod } = await loadPlugin();
  const data = {
    configured: true,
    alerts: {
      interactions: true, completed: false, failed: false, review: true,
      column_moves: false, human_steps: true, human_step_names: ["Validation humaine", "Bloqué"],
    },
  };
  const host = makeHost().host;
  const render = () => textOf(mod.renderStatusCard(host, { phase: "ready", data }, noop));
  assert.match(render(), /Alertes actives : demandes officielles, revues, interventions humaines \(Validation humaine, Bloqué\)/);
  assert.doesNotMatch(render(), /changements de colonne/);
  data.alerts = {};
  assert.match(render(), /Alertes actives : aucune/);
});

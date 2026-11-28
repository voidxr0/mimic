/* Macro Maker — liquid glass UI
   Theme engine, rebindable trigger keys, floating always-on-top window and
   shareable macro links. The capture stream itself is simulated so the
   interface can be reviewed without the Windows build. */

const $ = (id) => document.getElementById(id);

const ui = {
  app: $("app"),
  record: $("recordBtn"),
  recordCaption: $("recordCaption"),
  play: $("playBtn"),
  stop: $("stopBtn"),
  minus: $("minusBtn"),
  plus: $("plusBtn"),
  repeat: $("repeatValue"),
  statusLabel: $("statusLabel"),
  statusTime: $("statusTime"),
  list: $("stepsList"),
  empty: $("emptyState"),
  counter: $("counter"),
  progress: $("progressBar"),
  statDuration: $("statDuration"),
  statSteps: $("statSteps"),
  save: $("saveBtn"),
  load: $("loadBtn"),
  clear: $("clearBtn"),
  toast: $("toast"),
  hintRecord: $("hintRecord"),
  hintPlay: $("hintPlay"),
  settingsBtn: $("settingsBtn"),
  sheet: $("settingsSheet"),
  closeSettings: $("closeSettings"),
  macrosBtn: $("macrosBtn"),
  macrosSheet: $("macrosSheet"),
  closeMacros: $("closeMacros"),
  macroList: $("macroList"),
  macroHint: $("macroHint"),
  newMacroBtn: $("newMacroBtn"),
  saveMacroBtn: $("saveMacroBtn"),
  macroNameInput: $("macroNameInput"),
  fileLabel: $("fileLabel"),
  recordKeyBtn: $("recordKeyBtn"),
  playKeyBtn: $("playKeyBtn"),
  floatSwitch: $("floatSwitch"),
  shareBtn: $("shareBtn"),
  importBtn: $("importBtn"),
  shareInput: $("shareInput"),
  themes: document.querySelector(".themes"),
  createBtn: $("createThemeBtn"),
  createLabel: $("createThemeLabel"),
  createSub: $("createThemeSub"),
  unlockBadge: $("unlockBadge"),
  editor: $("editorModal"),
  closeEditor: $("closeEditor"),
  themeName: $("themeName"),
  cA: $("cA"),
  cB: $("cB"),
  cC: $("cC"),
  cBase: $("cBase"),
  previewGlow: $("previewGlow"),
  saveTheme: $("saveThemeBtn"),
  deleteTheme: $("deleteThemeBtn"),
  paywall: $("paywall"),
  planQuarterly: $("planQuarterly"),
  planLifetime: $("planLifetime"),
  demoUnlock: $("demoUnlockBtn"),
  payNote: $("payNote"),
  licenseKey: $("licenseKey"),
  redeemBtn: $("redeemBtn"),
  redeemNote: $("redeemNote"),
  claimBox: $("claimBox"),
  claimInput: $("claimInput"),
  claimBtn: $("claimBtn"),
  claimNote: $("claimNote"),
  versionLabel: $("versionLabel"),
  updateNote: $("updateNote"),
  updateBtn: $("updateBtn"),
};

const THEMES = ["aurora", "graphite", "sunset", "sea", "ink"];
const STORAGE_KEY = "mm.prefs";
const CUSTOM_KEY = "mm.customThemes";

/* Pricing for custom themes. Each plan needs its own product in a store that
   issues license keys (Gumroad, Lemon Squeezy, Paddle…). Paying sends the buyer
   a key, and the key — not a URL — is what unlocks the feature: the Worker in
   worker/index.js verifies it with the store before anything is granted.

   The checkout links are not kept in this file: they come from the deployment
   via GET /api/store, so changing stores needs no source edit and no rebuild. */
const PLANS = {
  quarterly: { price: "€1", period: "/ 3 months" },
  lifetime: { price: "€10", period: "once" },
};

const API = { redeem: "/api/redeem", store: "/api/store", claim: "/api/claim" };

let STORE = { quarterly: "", lifetime: "", paypal: "", configured: false };

/* Which plan the buyer is paying for right now, so the receipt they paste is
   recorded against the right one. */
let pendingPlan = "lifetime";
let pendingUpdate = null; // a newer release this copy can install itself
let latestPage = ""; // the release page, when this copy can only point at it

const DEFAULTS = {
  theme: "aurora",
  recordKey: "F9",
  playKey: "F10",
  plan: "none",
  planExpires: "",
  licenseKey: "",
  licenseChecked: "",
};
const prefs = { ...DEFAULTS };

let customThemes = [];
let editingThemeId = null;

const state = {
  mode: "idle", // idle | recording | playing
  repeat: 1,
  started: 0,
  captureTimer: 0,
  clockTimer: 0,
  playToken: 0,
  sequenceIndex: 0,
  steps: [], // rendered <li> elements
  items: [], // serialisable step data (used by share)
};

/* ============================================================== preferences */

function loadPrefs() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) Object.assign(prefs, JSON.parse(raw));
  } catch (err) {
    /* storage unavailable — defaults are fine */
  }
  // older saves used a single boolean unlock
  if (prefs.customUnlocked) {
    if (!prefs.plan || prefs.plan === "none") prefs.plan = "lifetime";
    delete prefs.customUnlocked;
  }
  if (!THEMES.includes(prefs.theme)) prefs.theme = DEFAULTS.theme;
  if (typeof prefs.recordKey !== "string") prefs.recordKey = DEFAULTS.recordKey;
  if (typeof prefs.playKey !== "string") prefs.playKey = DEFAULTS.playKey;
  if (!["none", "quarterly", "lifetime"].includes(prefs.plan)) prefs.plan = "none";
}

function savePrefs() {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(prefs));
  } catch (err) {
    /* ignore */
  }
}

/* --- colour maths for custom palettes ---------------------------------- */

function hexToRgb(hex) {
  const value = parseInt(String(hex).replace("#", ""), 16);
  if (Number.isNaN(value)) return [10, 12, 20];
  return [(value >> 16) & 255, (value >> 8) & 255, value & 255];
}

function rgba(hex, alpha) {
  const [r, g, b] = hexToRgb(hex);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

function shade(hex, factor) {
  const [r, g, b] = hexToRgb(hex);
  const clamp = (v) => Math.round(Math.max(0, Math.min(255, v * factor)));
  return `rgb(${clamp(r)}, ${clamp(g)}, ${clamp(b)})`;
}

function customVars(theme) {
  return {
    "--blob-a": theme.a,
    "--blob-b": theme.b,
    "--blob-c": theme.c,
    "--blob-d": theme.a,
    "--rib-1": rgba(theme.a, 0.5),
    "--rib-2": rgba(theme.b, 0.45),
    "--rib-3": rgba(theme.c, 0.42),
    "--base-1": theme.base,
    "--base-2": shade(theme.base, 0.45),
    "--base-3": shade(theme.base, 0.2),
    "--cool": theme.c,
  };
}

const CUSTOM_VAR_KEYS = Object.keys(
  customVars({ a: "#000000", b: "#000000", c: "#000000", base: "#000000" })
);

function paintThemeFor(element, custom) {
  if (custom) {
    element.dataset.theme = "custom";
    Object.entries(customVars(custom)).forEach(([key, value]) => element.style.setProperty(key, value));
  } else {
    element.dataset.theme = prefs.theme;
    CUSTOM_VAR_KEYS.forEach((key) => element.style.removeProperty(key));
  }
}

function applyTheme(themeId) {
  const custom = customThemes.find((theme) => theme.id === themeId);
  prefs.theme = custom ? themeId : THEMES.includes(themeId) ? themeId : "aurora";

  paintThemeFor(document.documentElement, custom);
  // the panel may be living in the floating window, sync it too
  if (pipWindow) paintThemeFor(pipWindow.document.documentElement, custom);

  markActiveChip();
  syncUnlockUI();
}

function markActiveChip() {
  document.querySelectorAll(".theme-chip").forEach((chip) => {
    const active = chip.dataset.theme === prefs.theme;
    chip.classList.toggle("is-active", active);
    chip.setAttribute("aria-checked", String(active));
  });
}

function applyKeys() {
  ui.hintRecord.textContent = prefs.recordKey;
  ui.hintPlay.textContent = prefs.playKey;
  ui.recordKeyBtn.textContent = prefs.recordKey;
  ui.playKeyBtn.textContent = prefs.playKey;
}

/* ========================================================== custom themes */

function loadCustomThemes() {
  try {
    const raw = localStorage.getItem(CUSTOM_KEY);
    const list = raw ? JSON.parse(raw) : [];
    customThemes = Array.isArray(list)
      ? list.filter((theme) => theme && theme.id && theme.a && theme.b && theme.c && theme.base)
      : [];
  } catch (err) {
    customThemes = [];
  }
}

function saveCustomThemes() {
  try {
    localStorage.setItem(CUSTOM_KEY, JSON.stringify(customThemes));
  } catch (err) {
    /* ignore */
  }
}

function renderThemeChips() {
  ui.themes.querySelectorAll(".theme-chip.is-custom").forEach((chip) => chip.remove());
  customThemes.forEach((theme) => {
    const chip = document.createElement("button");
    chip.type = "button";
    chip.className = "theme-chip is-custom";
    chip.dataset.theme = theme.id;
    chip.setAttribute("role", "radio");
    chip.setAttribute("aria-checked", "false");
    chip.title = "Click again to edit";

    const swatch = document.createElement("i");
    swatch.style.background = `linear-gradient(150deg, ${theme.a}, ${theme.b} 56%, ${theme.c})`;
    const label = document.createElement("span");
    label.textContent = theme.name;

    chip.append(swatch, label);
    ui.themes.append(chip);
  });
  markActiveChip();
}

function syncUnlockUI() {
  const unlocked = hasPaidPlan();
  ui.unlockBadge.hidden = unlocked;
  const active = customThemes.find((theme) => theme.id === prefs.theme);
  if (active) {
    ui.createLabel.textContent = `Edit “${active.name}”`;
    ui.createSub.textContent = "Change colours or delete it";
  } else {
    ui.createLabel.textContent = unlocked ? "Create another theme" : "Create your own theme";
    ui.createSub.textContent = unlocked ? "Pick your own glow colours" : "From €1 — see plans";
  }
}

/* --- editor ------------------------------------------------------------ */

function modalOpen(modal, open) {
  modal.classList.toggle("is-open", open);
  modal.setAttribute("aria-hidden", String(!open));
}

function openEditor(theme) {
  editingThemeId = theme ? theme.id : null;
  ui.themeName.value = theme ? theme.name : "";
  ui.cA.value = theme ? theme.a : "#4f6bff";
  ui.cB.value = theme ? theme.b : "#17d4d0";
  ui.cC.value = theme ? theme.c : "#ff4fa8";
  ui.cBase.value = theme ? theme.base : "#1b2447";
  ui.deleteTheme.hidden = !theme;
  ui.editor.querySelector("h2").textContent = theme ? "Edit theme" : "Create theme";
  updatePreview();
  modalOpen(ui.editor, true);
  ui.themeName.focus();
}

function updatePreview() {
  const a = ui.cA.value;
  const b = ui.cB.value;
  const c = ui.cC.value;
  const base = ui.cBase.value;
  ui.previewGlow.style.background =
    `radial-gradient(circle at 22% 28%, ${rgba(a, 0.95)}, transparent 58%),` +
    `radial-gradient(circle at 76% 30%, ${rgba(b, 0.9)}, transparent 60%),` +
    `radial-gradient(circle at 52% 92%, ${rgba(c, 0.85)}, transparent 62%),` +
    `linear-gradient(160deg, ${base}, ${shade(base, 0.3)})`;
}

function saveTheme() {
  const name = (ui.themeName.value.trim() || "My theme").slice(0, 18);
  const palette = { name, a: ui.cA.value, b: ui.cB.value, c: ui.cC.value, base: ui.cBase.value };
  let target = editingThemeId;

  if (editingThemeId) {
    const existing = customThemes.find((theme) => theme.id === editingThemeId);
    if (existing) Object.assign(existing, palette);
  } else {
    target = `custom-${Date.now().toString(36)}`;
    customThemes.push({ id: target, ...palette });
  }

  saveCustomThemes();
  renderThemeChips();
  applyTheme(target);
  savePrefs();
  modalOpen(ui.editor, false);
  toast(`Theme “${name}” saved`);
}

function deleteTheme() {
  if (!editingThemeId) return;
  const theme = customThemes.find((item) => item.id === editingThemeId);
  customThemes = customThemes.filter((item) => item.id !== editingThemeId);
  saveCustomThemes();
  renderThemeChips();
  if (prefs.theme === editingThemeId) applyTheme("aurora");
  savePrefs();
  modalOpen(ui.editor, false);
  toast(theme ? `Deleted “${theme.name}”` : "Theme deleted");
}

/* --- paid plans --------------------------------------------------------- */

function hasPaidPlan() {
  if (prefs.plan === "lifetime") return true;
  if (prefs.plan === "quarterly") {
    const until = Date.parse(prefs.planExpires || "");
    return Number.isFinite(until) ? until > Date.now() : false;
  }
  return false;
}

function planExpiryLabel() {
  const until = Date.parse(prefs.planExpires || "");
  if (!Number.isFinite(until)) return "";
  return new Date(until).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

function grantPlan(plan, expiresAt) {
  prefs.plan = plan === "quarterly" ? "quarterly" : "lifetime";
  prefs.planExpires = prefs.plan === "quarterly" ? expiresAt || "" : "";
  prefs.licenseChecked = new Date().toISOString();
  savePrefs();
  syncUnlockUI();
}

function openPaywall() {
  const configured = STORE.quarterly || STORE.lifetime;
  if (prefs.plan === "quarterly" && !hasPaidPlan()) {
    ui.payNote.textContent = `Your 3-month pass ended on ${planExpiryLabel()}. Renew to keep creating themes.`;
  } else if (configured) {
    ui.payNote.textContent =
      "Paying at the store gives you a license key — paste it below to unlock.";
  } else {
    ui.payNote.textContent =
      "No store links configured yet, so keys can't be bought — only the demo unlock works.";
  }
  modalOpen(ui.paywall, true);
}

function demoUnlock() {
  grantPlan("lifetime");
  modalOpen(ui.paywall, false);
  toast("Demo unlock — no payment taken");
  openEditor(null);
}

/* PayPal.Me takes the amount in the link, so the two plans need no account
   setup on our side — just the name. */
function paypalLinkFor(plan) {
  if (!STORE.paypal) return "";
  const amount = String(PLANS[plan].price).replace(/[^0-9.]/g, "");
  return `https://www.paypal.me/${STORE.paypal}/${amount}EUR`;
}

function startCheckout(plan) {
  const storeLink = STORE[plan];
  const paypalLink = paypalLinkFor(plan);
  const link = storeLink || paypalLink;
  if (!link) {
    ui.payNote.textContent = `No ${plan} checkout yet — set PAYPAL_ME (or CHECKOUT_${plan.toUpperCase()}_URL) on the deployment and this button works.`;
    toast(`No ${plan} checkout configured`);
    return;
  }

  pendingPlan = plan;
  if (storeLink) {
    ui.payNote.textContent =
      "Opening the store in a new tab — come back with the license key from your receipt.";
  } else {
    ui.payNote.textContent = `Paying ${PLANS[plan].price} opens PayPal in a new tab. When it's done, paste the transaction ID from the receipt below.`;
    ui.claimBox.hidden = false;
    ui.claimInput.focus();
  }
  window.open(link, "_blank", "noopener");
}

/* PayPal cannot tell an app that a personal transfer happened, so the receipt's
   transaction ID is the proof: it is recorded once, server-side, and the seller
   can revoke it if the money never showed up. */
async function claimPaypal() {
  const txn = ui.claimInput.value.trim().toUpperCase();
  if (!txn) {
    setClaimNote("Paste the transaction ID from your PayPal receipt.", true);
    ui.claimInput.focus();
    return;
  }

  ui.claimBtn.disabled = true;
  setClaimNote("Recording that receipt…", false);
  try {
    const res = await fetch(API.claim, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ txn, plan: pendingPlan }),
    });
    const data = await res.json().catch(() => null);
    if (!res.ok || !data || !data.plan) {
      throw new Error((data && data.error) || "That receipt wasn't accepted.");
    }

    grantPlan(data.plan, data.expiresAt || "");
    setClaimNote("", false);
    ui.claimInput.value = "";
    modalOpen(ui.paywall, false);
    toast(
      data.plan === "lifetime"
        ? "Lifetime unlocked — thank you!"
        : `Three-month pass active until ${planExpiryLabel()}`
    );
    openEditor(null);
  } catch (err) {
    setClaimNote(err.message || "Couldn't record that receipt.", true);
  } finally {
    ui.claimBtn.disabled = false;
  }
}

function setClaimNote(message, isError) {
  ui.claimNote.textContent = message || "One PayPal receipt unlocks one copy.";
  ui.claimNote.classList.toggle("is-error", Boolean(isError) && Boolean(message));
}

/* ---------------- license redemption ---------------- */

async function redeemKey(key) {
  const res = await fetch(API.redeem, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ key }),
  });
  const data = await res.json().catch(() => null);

  if (!res.ok || !data || !data.plan) {
    const error = new Error((data && data.error) || "Couldn't reach the license server.");
    error.status = res.status;
    throw error;
  }
  if (data.plan === "quarterly" && !Number.isFinite(Date.parse(data.expiresAt || ""))) {
    throw new Error("The store didn't say when that pass ends.");
  }
  return data;
}

function setRedeemNote(message, isError) {
  ui.redeemNote.textContent = message;
  ui.redeemNote.classList.toggle("is-error", Boolean(isError) && Boolean(message));
}

async function submitLicense() {
  const key = ui.licenseKey.value.trim();
  if (!key) {
    setRedeemNote("Paste the key from your receipt first.", true);
    ui.licenseKey.focus();
    return;
  }

  ui.redeemBtn.disabled = true;
  setRedeemNote("Checking with the store…", false);

  try {
    const data = await redeemKey(key);
    prefs.licenseKey = key;
    grantPlan(data.plan, data.expiresAt);
    setRedeemNote("", false);
    modalOpen(ui.paywall, false);
    toast(
      data.plan === "lifetime"
        ? "Lifetime unlocked — thank you!"
        : `Quarterly pass active until ${planExpiryLabel()}`
    );
    openEditor(null);
  } catch (err) {
    setRedeemNote(err.message || "Couldn't verify that key.", true);
  } finally {
    ui.redeemBtn.disabled = false;
  }
}

/* A stored key is re-checked at most once a day while the page is open, so a
   renewal extends the pass on its own. An explicit refusal from the store —
   refunded, charged back, subscription over — ends access straight away; a
   network failure changes nothing and keeps whatever the device already has. */
const LICENSE_CHECK_MS = 24 * 3600 * 1000;

async function refreshLicense() {
  if (!prefs.licenseKey) return;
  const checked = Date.parse(prefs.licenseChecked || "");
  if (Number.isFinite(checked) && Date.now() - checked < LICENSE_CHECK_MS) return;

  try {
    const data = await redeemKey(prefs.licenseKey);
    prefs.plan = data.plan;
    prefs.planExpires = data.expiresAt || "";
    prefs.licenseChecked = new Date().toISOString();
    savePrefs();
    syncUnlockUI();
  } catch (err) {
    if (err.status !== 403 && err.status !== 404) return; // offline, or the store is down
    prefs.plan = "none";
    prefs.planExpires = "";
    prefs.licenseKey = "";
    prefs.licenseChecked = "";
    savePrefs();
    syncUnlockUI();
    toast(err.message || "That licence is no longer valid");
  }
}

/* Checkout links and the "can keys be checked" flag both come from the
   deployment, so a live store never offers the free demo unlock. */
async function loadStore() {
  try {
    const res = await fetch(API.store, { cache: "no-store" });
    if (!res.ok) return;
    const data = await res.json();
    STORE = {
      quarterly: String(data.quarterly || ""),
      lifetime: String(data.lifetime || ""),
      paypal: String(data.paypal || ""),
      configured: Boolean(data.configured),
    };
    ui.demoUnlock.hidden = STORE.configured;
    ui.claimBox.hidden = !STORE.paypal;
    if (STORE.paypal && !STORE.quarterly && !STORE.lifetime) {
      for (const plan of ["quarterly", "lifetime"]) {
        const cta = $(`plan${plan[0].toUpperCase()}${plan.slice(1)}`).querySelector(".plan-cta");
        if (cta) cta.textContent = `Pay ${PLANS[plan].price} with PayPal`;
      }
    }
  } catch (err) {
    /* no Worker behind the page: the preview keeps the demo unlock */
  }
}

/* A store can send the buyer straight back here with the key in the URL —
   Gumroad fills __license_key__ into a product link, Lemon Squeezy fills
   [license_key] into a button link — so paying can end in an unlocked app
   instead of a key to copy by hand. */
async function redeemFromLink() {
  const params = new URLSearchParams(location.search);
  const key = (params.get("key") || params.get("license_key") || "").trim();
  if (!key) return false;

  // Never leave a paid key sitting in the address bar or in history.
  params.delete("key");
  params.delete("license_key");
  const rest = params.toString();
  history.replaceState(null, "", location.pathname + (rest ? `?${rest}` : "") + location.hash);

  ui.licenseKey.value = key;
  try {
    const data = await redeemKey(key);
    prefs.licenseKey = key;
    grantPlan(data.plan, data.expiresAt);
    toast(
      data.plan === "lifetime"
        ? "Lifetime unlocked — thank you!"
        : `Quarterly pass active until ${planExpiryLabel()}`
    );
    openEditor(null);
    return true;
  } catch (err) {
    openPaywall();
    setRedeemNote(err.message || "That key didn't verify.", true);
    return false;
  }
}

/* ---------------- updates ---------------- */

/* The exe asks GitHub itself and can install what it finds; the hosted panel
   can only point at the release page. */
async function checkForUpdates() {
  ui.updateBtn.disabled = true;
  ui.updateNote.textContent = "Asking GitHub…";
  try {
    const res = await fetch("/api/version", { cache: "no-store" });
    const data = await res.json().catch(() => null);
    if (!res.ok || !data) throw new Error((data && data.error) || "GitHub didn't answer.");

    latestPage = data.url || "";
    if (data.current) ui.versionLabel.textContent = `Mimic ${data.current}`;

    if (!data.current) {
      // The hosted panel has no build to compare, so it can only link out.
      pendingUpdate = null;
      ui.updateNote.textContent = data.latest ? `Newest release: ${data.latest}` : "Newest release";
      ui.updateBtn.textContent = "Open release";
    } else if (data.newer && data.exeUrl) {
      pendingUpdate = data;
      ui.updateNote.textContent = `${data.latest} is ready to install`;
      ui.updateBtn.textContent = "Update";
    } else {
      pendingUpdate = null;
      ui.updateNote.textContent = data.latest
        ? `Up to date — ${data.latest} is the newest release`
        : "Up to date";
      ui.updateBtn.textContent = "Check again";
    }
  } catch (err) {
    pendingUpdate = null;
    ui.updateNote.textContent = err.message || "Couldn't check — are you online?";
    ui.updateBtn.textContent = "Check again";
  } finally {
    ui.updateBtn.disabled = false;
  }
}

async function runUpdate() {
  if (!pendingUpdate) {
    checkForUpdates();
    return;
  }

  if (!pendingUpdate.exeUrl) {
    window.open(pendingUpdate.url, "_blank", "noopener");
    ui.updateNote.textContent = "Opened the release page — download it there.";
    return;
  }

  ui.updateBtn.disabled = true;
  ui.updateNote.textContent = "Downloading the new build…";
  try {
    const res = await fetch("/api/update", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ url: pendingUpdate.exeUrl }),
    });
    const data = await res.json().catch(() => null);
    if (!res.ok || !data) throw new Error((data && data.error) || "The download failed.");

    ui.updateNote.textContent = `Installing ${pendingUpdate.latest} — Mimic reopens by itself.`;
    ui.updateBtn.textContent = "Restarting";
  } catch (err) {
    ui.updateNote.textContent = err.message || "The update failed.";
    ui.updateBtn.textContent = "Try again";
    ui.updateBtn.disabled = false;
  }
}

/* ============================================================ step records */

const ICONS = {
  key: '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="6" width="18" height="12" rx="3"/><path d="M7 10h.01M11 10h.01M15 10h.01M8 14h8"/></svg>',
  click: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 4.5v11l2.6-2.6 2 4.6 2.5-1.1-2-4.5 3.6-.3z"/></svg>',
  move: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v18M3 12h18M12 3l-2.5 2.5M12 3l2.5 2.5M21 12l-2.5-2.5M21 12l-2.5 2.5"/></svg>',
  scroll: '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="8" y="3" width="8" height="18" rx="4"/><path d="M12 7.5v2.5"/></svg>',
};

function keyChips(keys) {
  const wrap = document.createDocumentFragment();
  keys.forEach((key, i) => {
    if (i > 0) {
      const plus = document.createElement("span");
      plus.className = "step-meta";
      plus.textContent = "+";
      wrap.append(plus);
    }
    const kbd = document.createElement("kbd");
    kbd.textContent = key;
    wrap.append(kbd);
  });
  return wrap;
}

function renderStep(item) {
  const row = document.createElement("li");
  row.className = "step";

  const icon = document.createElement("span");
  icon.className = "step-icon";
  icon.innerHTML = ICONS[item.kind] || ICONS.key;

  const body = document.createElement("span");
  body.className = "step-body";
  if (Array.isArray(item.keys) && item.keys.length) {
    body.append(keyChips(item.keys));
  } else {
    const text = document.createElement("b");
    text.textContent = item.text || item.kind;
    body.append(text);
  }

  const meta = document.createElement("span");
  meta.className = "step-meta";
  meta.textContent = `${Number(item.at || 0).toFixed(2)}s`;

  row.append(icon, body, meta);
  ui.list.append(row);
  state.steps.push(row);

  while (state.steps.length > 80) {
    state.steps.shift().remove();
    state.items.shift();
  }

  ui.list.scrollTop = ui.list.scrollHeight;
  updateCount();
}

function addStep(item, at) {
  const data = {
    kind: item.kind || "key",
    keys: item.keys,
    text: item.text,
    at: Number.isFinite(at) ? at : 0,
  };
  state.items.push(data);
  renderStep(data);
}

function rebuildSteps(items) {
  state.steps.forEach((row) => row.remove());
  state.steps = [];
  state.items = [];
  items.slice(0, 80).forEach((item, index) => {
    const data = {
      kind: item.kind || "key",
      keys: Array.isArray(item.keys) ? item.keys.map(String).slice(0, 4) : undefined,
      text: typeof item.text === "string" ? item.text : undefined,
      at: Number(item.at) || (index + 1) * 0.4,
    };
    state.items.push(data);
    renderStep(data);
  });
  updateCount();
}

/* ============================================================== transport */

function elapsed() {
  return (performance.now() - state.started) / 1000;
}

function setMode(mode) {
  state.mode = mode;
  ui.app.dataset.state = mode;
  ui.record.setAttribute("aria-pressed", String(mode === "recording"));

  if (mode === "idle") {
    ui.statusLabel.textContent = "Ready";
    ui.statusTime.textContent = "0.0s";
    ui.recordCaption.textContent = "Record";
  } else if (mode === "recording") {
    ui.statusLabel.textContent = "Recording";
    ui.recordCaption.textContent = "Stop";
  } else {
    ui.statusLabel.textContent = "Playing";
    ui.recordCaption.textContent = "Record";
  }

  ui.record.disabled = mode === "playing";
  ui.play.disabled = mode !== "idle" || state.steps.length === 0;
  ui.stop.disabled = mode === "idle";
  ui.save.disabled = mode !== "idle";
  ui.load.disabled = mode !== "idle";
  ui.clear.disabled = mode !== "idle" || state.steps.length === 0;
  ui.minus.disabled = mode === "playing";
  ui.plus.disabled = mode === "playing";
}

function setProgress(ratio) {
  ui.progress.style.width = `${Math.max(0, Math.min(1, ratio)) * 100}%`;
}

function updateCount() {
  const count = state.steps.length;
  ui.counter.textContent = String(count);
  ui.statSteps.textContent = String(count);
  ui.empty.hidden = count > 0;
  ui.play.disabled = state.mode !== "idle" || count === 0;
  ui.clear.disabled = state.mode !== "idle" || count === 0;
}

function toast(message) {
  ui.toast.textContent = message;
  ui.toast.classList.add("is-visible");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => ui.toast.classList.remove("is-visible"), 2200);
}

/* A believable capture sequence, cycled while recording. */
const SEQUENCE = [
  { kind: "move", text: "Pointer to 812, 436" },
  { kind: "click", text: "Left click" },
  { kind: "key", keys: ["h"] },
  { kind: "key", keys: ["e"] },
  { kind: "key", keys: ["l"] },
  { kind: "key", keys: ["l"] },
  { kind: "key", keys: ["o"] },
  { kind: "key", keys: ["Space"] },
  { kind: "key", keys: ["w"] },
  { kind: "key", keys: ["o"] },
  { kind: "key", keys: ["r"] },
  { kind: "key", keys: ["l"] },
  { kind: "key", keys: ["d"] },
  { kind: "move", text: "Pointer to 1 104, 208" },
  { kind: "click", text: "Left click" },
  { kind: "key", keys: ["Ctrl", "S"] },
  { kind: "key", keys: ["Enter"] },
  { kind: "scroll", text: "Wheel −120" },
];

function startRecording() {
  if (state.mode === "playing") return;
  if (state.mode === "recording") {
    stopEverything("Recorded");
    return;
  }

  state.started = performance.now();
  state.sequenceIndex = 0;
  setMode("recording");
  setProgress(0);
  ui.statDuration.textContent = "0.0s";

  state.clockTimer = setInterval(() => {
    const seconds = `${elapsed().toFixed(1)}s`;
    ui.statusTime.textContent = seconds;
    ui.statDuration.textContent = seconds;
  }, 100);

  const tick = () => {
    if (state.mode !== "recording") return;
    const item = SEQUENCE[state.sequenceIndex % SEQUENCE.length];
    state.sequenceIndex += 1;
    addStep(item, elapsed());
    state.captureTimer = setTimeout(tick, 190 + Math.random() * 260);
  };
  tick();
}

function startPlayback() {
  if (state.mode !== "idle" || state.steps.length === 0) return;

  const token = ++state.playToken;
  const steps = [...state.steps];
  setMode("playing");
  state.started = performance.now();
  setProgress(0);

  const pause = 260;
  let index = 0;

  const loop = async () => {
    while (index < steps.length) {
      if (token !== state.playToken) return;
      steps.forEach((row) => row.classList.remove("is-active"));
      const row = steps[index];
      row.classList.add("is-active");
      row.scrollIntoView({ block: "nearest", behavior: "smooth" });
      ui.statusTime.textContent = `${((index + 1) * (pause / 1000)).toFixed(1)}s`;
      setProgress((index + 1) / steps.length);
      await new Promise((resolve) => setTimeout(resolve, pause));
      index += 1;
    }
    if (token !== state.playToken) return;
    steps.forEach((row) => row.classList.remove("is-active"));
    setProgress(1);
    setMode("idle");
    ui.statusTime.textContent = "0.0s";
    toast(`Playback finished — ${steps.length} steps ×${state.repeat}`);
  };

  loop();
}

function stopEverything(prefix) {
  if (state.mode === "idle") return;
  const wasRecording = state.mode === "recording";

  state.playToken += 1;
  clearInterval(state.clockTimer);
  clearTimeout(state.captureTimer);
  state.steps.forEach((row) => row.classList.remove("is-active"));
  setProgress(0);
  setMode("idle");
  ui.statusTime.textContent = "0.0s";

  toast(wasRecording ? `${prefix} ${state.steps.length} steps` : "Playback stopped");
}

function setRepeat(next) {
  state.repeat = Math.min(99, Math.max(1, next));
  ui.repeat.textContent = String(state.repeat);
}

/* ============================================================ settings UI */

function settingsOpen() {
  return ui.sheet.classList.contains("is-open");
}

function openSettings(open) {
  ui.sheet.classList.toggle("is-open", open);
  ui.sheet.setAttribute("aria-hidden", String(!open));
  ui.settingsBtn.setAttribute("aria-expanded", String(open));
  if (open) ui.closeSettings.focus();
  else ui.settingsBtn.focus();
}

/* --- rebinding ---------------------------------------------------------- */

const capture = { target: null };

function keyName(event) {
  const key = event.key;
  if (!key || key === "Shift" || key === "Control" || key === "Alt" || key === "Meta" || key === "CapsLock") {
    return null;
  }
  if (key === " ") return "Space";
  if (key.length === 1) return key.toUpperCase();
  return key;
}

function startCapture(target) {
  capture.target = target;
  const btn = target === "recordKey" ? ui.recordKeyBtn : ui.playKeyBtn;
  ui.recordKeyBtn.classList.remove("is-listening");
  ui.playKeyBtn.classList.remove("is-listening");
  btn.classList.add("is-listening");
  btn.textContent = "Press a key…";
}

function endCapture() {
  capture.target = null;
  ui.recordKeyBtn.classList.remove("is-listening");
  ui.playKeyBtn.classList.remove("is-listening");
  applyKeys();
}

function captureKey(event) {
  if (!capture.target) return;
  event.preventDefault();
  event.stopImmediatePropagation();

  if (event.key === "Escape") {
    endCapture();
    return;
  }

  const key = keyName(event);
  if (!key) return; // modifier alone: keep listening

  const other = capture.target === "recordKey" ? "playKey" : "recordKey";
  if (prefs[other] === key) {
    toast(`${key} already triggers the other action`);
    endCapture();
    return;
  }

  prefs[capture.target] = key;
  savePrefs();
  endCapture();
  toast(`Trigger set to ${key}`);
}

/* --- always on top ------------------------------------------------------ */

let pipWindow = null;

function syncFloat() {
  ui.floatSwitch.setAttribute("aria-checked", String(!!pipWindow));
}

function copyStyles(doc) {
  for (const sheet of document.styleSheets) {
    let css = "";
    try {
      css = [...sheet.cssRules].map((rule) => rule.cssText).join("\n");
    } catch (err) {
      continue; // cross-origin sheet, skip
    }
    const style = doc.createElement("style");
    style.textContent = css;
    doc.head.append(style);
  }
}

async function setAlwaysOnTop(on) {
  if (on) {
    if (!("documentPictureInPicture" in window)) {
      toast("Always on top needs Chrome or Edge 116+");
      syncFloat();
      return;
    }
    try {
      const pip = await window.documentPictureInPicture.requestWindow({ width: 1160, height: 820 });
      copyStyles(pip.document);
      pip.document.documentElement.dataset.theme = prefs.theme;
      pip.document.body.classList.add("floating");

      const scene = document.querySelector(".scene");
      if (scene) pip.document.body.append(scene.cloneNode(true));

      pip.document.body.append(ui.app);
      pip.addEventListener("pagehide", restoreFromFloat);
      pipWindow = pip;
      toast("Panel stays on top");
    } catch (err) {
      toast("Could not open the floating window");
    }
  } else if (pipWindow) {
    pipWindow.close();
  }
  syncFloat();
}

function restoreFromFloat() {
  pipWindow = null;
  document.body.append(ui.app);
  syncFloat();
}

/* --- share links -------------------------------------------------------- */

function b64encode(text) {
  const bytes = new TextEncoder().encode(text);
  let binary = "";
  for (let i = 0; i < bytes.length; i += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function b64decode(code) {
  const normalised = code.replace(/-/g, "+").replace(/_/g, "/");
  const padded = normalised + "=".repeat((4 - (normalised.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}

function shareURL() {
  const payload = {
    v: 1,
    theme: prefs.theme,
    recordKey: prefs.recordKey,
    playKey: prefs.playKey,
    custom: customThemes,
    steps: state.items,
  };
  return `${location.origin}${location.pathname}#m=${b64encode(JSON.stringify(payload))}`;
}

function decodeShare(text) {
  if (!text) return null;
  const match = String(text).match(/[#&]m=([A-Za-z0-9\-_]+)/) || String(text).trim().match(/^([A-Za-z0-9\-_]{16,})$/);
  if (!match) return null;
  try {
    const data = JSON.parse(b64decode(match[1]));
    return data && data.v === 1 ? data : null;
  } catch (err) {
    return null;
  }
}

function applyShare(data) {
  if (!data) {
    toast("That doesn't look like a share link");
    return false;
  }
  if (Array.isArray(data.custom)) {
    data.custom.forEach((theme) => {
      if (!theme || !theme.id || !theme.a) return;
      const clean = {
        id: String(theme.id),
        name: String(theme.name || "Shared").slice(0, 18),
        a: theme.a,
        b: theme.b || theme.a,
        c: theme.c || theme.a,
        base: theme.base || "#1b2447",
      };
      const index = customThemes.findIndex((item) => item.id === clean.id);
      if (index >= 0) customThemes[index] = clean;
      else customThemes.push(clean);
    });
    saveCustomThemes();
    renderThemeChips();
  }
  if (data.theme) applyTheme(data.theme);
  if (typeof data.recordKey === "string" && data.recordKey) prefs.recordKey = data.recordKey;
  if (typeof data.playKey === "string" && data.playKey) prefs.playKey = data.playKey;
  savePrefs();
  applyKeys();
  if (Array.isArray(data.steps)) rebuildSteps(data.steps);
  setMode("idle");
  return true;
}

async function copyShare() {
  const url = shareURL();
  ui.shareInput.value = url;
  try {
    await navigator.clipboard.writeText(url);
    toast("Share link copied");
  } catch (err) {
    ui.shareInput.focus();
    ui.shareInput.select();
    toast("Press Ctrl+C to copy the link");
  }
}

/* ================================================================ wiring */

ui.record.addEventListener("click", () => {
  if (BRIDGE.active) return bridgeAction(state.mode === "recording" ? "stop" : "record");
  if (state.mode === "recording") stopEverything("Recorded");
  else startRecording();
});

ui.play.addEventListener("click", () => {
  if (BRIDGE.active) return bridgeAction("play");
  startPlayback();
});

ui.stop.addEventListener("click", () => {
  if (BRIDGE.active) return bridgeAction("stop");
  stopEverything("Recorded");
});

ui.minus.addEventListener("click", () => {
  setRepeat(state.repeat - 1);
  if (BRIDGE.active) bridgeAction("repeats", state.repeat);
});

ui.plus.addEventListener("click", () => {
  setRepeat(state.repeat + 1);
  if (BRIDGE.active) bridgeAction("repeats", state.repeat);
});

ui.clear.addEventListener("click", () => {
  if (BRIDGE.active) return bridgeAction("clear");
  if (state.mode !== "idle") return;
  state.steps.forEach((row) => row.remove());
  state.steps = [];
  state.items = [];
  setProgress(0);
  ui.statDuration.textContent = "0.0s";
  updateCount();
  toast("Cleared");
});

ui.save.addEventListener("click", () => {
  if (BRIDGE.active) return bridgeAction("save");
  toast(`Saved ${state.steps.length} steps to macro.json`);
});

ui.load.addEventListener("click", () => {
  if (BRIDGE.active) return bridgeAction("load");
  if (state.mode !== "idle") return;
  if (state.steps.length > 0) {
    toast("macro.json is already loaded");
    return;
  }
  SEQUENCE.slice(0, 8).forEach((item, i) => {
    const data = { kind: item.kind, keys: item.keys, text: item.text, at: (i + 1) * 0.38 };
    state.items.push(data);
    renderStep(data);
  });
  updateCount();
  toast("Loaded 8 steps from macro.json");
});

/* settings sheet */
ui.settingsBtn.addEventListener("click", () => openSettings(!settingsOpen()));
ui.closeSettings.addEventListener("click", () => openSettings(false));
ui.sheet.addEventListener("click", (event) => {
  if (event.target.closest("[data-close]")) openSettings(false);
});

ui.themes.addEventListener("click", (event) => {
  const chip = event.target.closest(".theme-chip");
  if (!chip) return;
  const id = chip.dataset.theme;
  const custom = customThemes.find((theme) => theme.id === id);

  // clicking the active custom theme opens it for editing
  if (custom && prefs.theme === id) {
    openEditor(custom);
    return;
  }

  applyTheme(id);
  savePrefs();
  toast(`${chip.textContent.trim()} theme`);
});

ui.createBtn.addEventListener("click", () => {
  if (!hasPaidPlan()) {
    openPaywall();
    return;
  }
  openEditor(customThemes.find((theme) => theme.id === prefs.theme) || null);
});

ui.closeEditor.addEventListener("click", () => modalOpen(ui.editor, false));
ui.editor.addEventListener("click", (event) => {
  if (event.target.closest("[data-close-editor]")) modalOpen(ui.editor, false);
});

[ui.cA, ui.cB, ui.cC, ui.cBase].forEach((input) => input.addEventListener("input", updatePreview));
ui.saveTheme.addEventListener("click", saveTheme);
ui.deleteTheme.addEventListener("click", deleteTheme);

ui.planQuarterly.addEventListener("click", () => startCheckout("quarterly"));
ui.planLifetime.addEventListener("click", () => startCheckout("lifetime"));
ui.claimBtn.addEventListener("click", claimPaypal);
ui.claimInput.addEventListener("keydown", (event) => {
  if (event.key === "Enter") claimPaypal();
});
ui.updateBtn.addEventListener("click", () => {
  if (pendingUpdate) {
    runUpdate();
  } else if (latestPage) {
    window.open(latestPage, "_blank", "noopener");
  } else {
    checkForUpdates();
  }
});

ui.redeemBtn.addEventListener("click", submitLicense);
ui.licenseKey.addEventListener("keydown", (event) => {
  if (event.key === "Enter") submitLicense();
});
ui.demoUnlock.addEventListener("click", demoUnlock);
ui.paywall.addEventListener("click", (event) => {
  if (event.target.closest("[data-close-paywall]")) modalOpen(ui.paywall, false);
});

ui.recordKeyBtn.addEventListener("click", () => startCapture("recordKey"));
ui.playKeyBtn.addEventListener("click", () => startCapture("playKey"));

ui.floatSwitch.addEventListener("click", () => {
  const next = ui.floatSwitch.getAttribute("aria-checked") !== "true";
  setAlwaysOnTop(next);
});

ui.shareBtn.addEventListener("click", copyShare);
ui.importBtn.addEventListener("click", () => {
  const text = ui.shareInput.value.trim() || location.href;
  if (applyShare(decodeShare(text))) toast("Imported macro and settings");
});

/* trigger keys (also mirror the desktop build) */
window.addEventListener("keydown", captureKey, true);

window.addEventListener("keydown", (event) => {
  if (capture.target) return;
  if (event.target instanceof HTMLElement && /^(INPUT|TEXTAREA)$/.test(event.target.tagName)) return;

  if (event.key === "Escape") {
    if (ui.editor.classList.contains("is-open")) { modalOpen(ui.editor, false); return; }
    if (ui.paywall.classList.contains("is-open")) { modalOpen(ui.paywall, false); return; }
    if (settingsOpen()) { openSettings(false); return; }
  }

  const key = keyName(event);
  if (!key) return;

  if (key === prefs.recordKey) {
    event.preventDefault();
    if (state.mode === "recording") stopEverything("Recorded");
    else startRecording();
  } else if (key === prefs.playKey) {
    event.preventDefault();
    if (state.mode === "idle") startPlayback();
    else stopEverything("Recorded");
  }
});

/* specular sheen follows the pointer across the panel */
ui.app.addEventListener("pointermove", (event) => {
  const box = ui.app.getBoundingClientRect();
  ui.app.style.setProperty("--mx", `${event.clientX - box.left}px`);
  ui.app.style.setProperty("--my", `${event.clientY - box.top}px`);
});

/* ================================================================= boot */

loadPrefs();
loadCustomThemes();
renderThemeChips();
syncUnlockUI();
applyTheme(prefs.theme);
applyKeys();
syncFloat();
setRepeat(1);
updateCount();
setMode("idle");

loadStore();
redeemFromLink();
refreshLicense();

/* ========================================================== recorder bridge */

/* When the page is served by mimic.exe the recorder answers on /api/state, and
   the transport controls drive real recording instead of the demo animation.
   Opened from a plain web server, the panel stays a preview. */
const BRIDGE = { active: false, timer: 0, macro: "" };

async function detectBridge() {
  try {
    const res = await fetch("/api/state", { cache: "no-store" });
    const type = res.headers.get("content-type") || "";
    if (!res.ok || !type.includes("application/json")) return false;
    const snapshot = await res.json();
    if (!snapshot || !snapshot.bridge) return false;
    BRIDGE.active = true;
    ui.macrosBtn.hidden = false;
    applyBridgeState(snapshot);
    BRIDGE.timer = setInterval(refreshBridge, 400);
    return true;
  } catch (err) {
    return false;
  }
}

async function bridgeAction(action, extra) {
  const body = { do: action };
  if (typeof extra === "number") body.value = extra;
  else if (extra && typeof extra === "object") Object.assign(body, extra);

  let res;
  try {
    res = await fetch("/api/action", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
    });
  } catch (err) {
    toast("Couldn't reach the recorder");
    return false;
  }
  if (!res.ok) {
    const message = await res.text().catch(() => "");
    toast(message.trim() || "The recorder refused that");
    return false;
  }
  refreshBridge();
  return true;
}

async function refreshBridge() {
  try {
    const res = await fetch("/api/state", { cache: "no-store" });
    if (!res.ok) return;
    const snapshot = await res.json();
    if (snapshot && snapshot.bridge) applyBridgeState(snapshot);
  } catch (err) {
    /* the recorder window is closing; keep the last known state */
  }
}

function applyBridgeState(snapshot) {
  const mode = snapshot.recording ? "recording" : snapshot.playing ? "playing" : "idle";
  setMode(mode);

  if (snapshot.version) ui.versionLabel.textContent = `Mimic ${snapshot.version}`;

  const seconds = `${(Number(snapshot.durationMs || 0) / 1000).toFixed(1)}s`;
  ui.statusTime.textContent = seconds;
  ui.statDuration.textContent = seconds;

  BRIDGE.macro = typeof snapshot.macro === "string" ? snapshot.macro : "";
  ui.fileLabel.textContent = BRIDGE.macro || "unsaved";

  const steps = Number(snapshot.steps || 0);
  if (state.items.length !== steps) {
    rebuildSteps(
      (snapshot.events || []).map((event) => ({
        kind: event.kind,
        text: event.text,
        at: Number(event.at || 0) / 1000,
      }))
    );
  }

  const repeats = Number(snapshot.repeats || 0);
  if (repeats > 0 && repeats !== state.repeat) setRepeat(repeats);
}

detectBridge();

if (location.hash.startsWith("#m=")) {
  if (applyShare(decodeShare(location.hash))) toast("Shared macro loaded");
}

/* ============================================================ macro library */

function macrosOpen() {
  return ui.macrosSheet.classList.contains("is-open");
}

async function openMacros(open) {
  ui.macrosSheet.classList.toggle("is-open", open);
  ui.macrosSheet.setAttribute("aria-hidden", String(!open));
  ui.macrosBtn.setAttribute("aria-expanded", String(open));
  if (open) {
    await renderMacros();
    ui.closeMacros.focus();
  } else {
    ui.macrosBtn.focus();
  }
}

const PENCIL_PATH = "M4 20h4L20 8l-4-4L4 16z";
const TRASH_PATH = "M5 7h14M10 7V5h4v2M7.5 7l.8 13h7.4l.8-13";

function smallIconButton(label, path, onClick) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "icon-btn icon-btn-sm";
  button.setAttribute("aria-label", label);

  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  const shape = document.createElementNS("http://www.w3.org/2000/svg", "path");
  shape.setAttribute("d", path);
  svg.append(shape);
  button.append(svg);

  button.addEventListener("click", onClick);
  return button;
}

async function renderMacros() {
  let list = [];
  try {
    const res = await fetch("/api/macros", { cache: "no-store" });
    if (!res.ok) throw new Error("unavailable");
    list = (await res.json()).macros || [];
  } catch (err) {
    ui.macroList.replaceChildren();
    ui.macroHint.textContent = "Couldn't read the macro folder.";
    return;
  }

  ui.macroList.replaceChildren();

  if (list.length === 0) {
    const empty = document.createElement("li");
    empty.className = "macro-empty";
    empty.textContent = "No macros yet — record something, then save it.";
    ui.macroList.append(empty);
    ui.macroHint.textContent = "Saved macros appear here.";
    return;
  }

  ui.macroHint.textContent = "Click a macro to open it.";

  list.forEach((meta) => {
    const row = document.createElement("li");
    row.className = "macro-row";
    if (meta.name === BRIDGE.macro) row.classList.add("is-current");

    const open = document.createElement("button");
    open.type = "button";
    open.className = "macro-open";
    const name = document.createElement("b");
    name.textContent = meta.name;
    const detail = document.createElement("small");
    const seconds = (Number(meta.durationMs || 0) / 1000).toFixed(1);
    detail.textContent = `${meta.steps} step${meta.steps === 1 ? "" : "s"} · ${seconds}s`;
    open.append(name, detail);
    open.addEventListener("click", async () => {
      if (!(await bridgeAction("open", { name: meta.name }))) return;
      await renderMacros();
      await openMacros(false);
      toast(`Opened “${meta.name}”`);
    });

    const rename = smallIconButton("Rename macro", PENCIL_PATH, async () => {
      const next = window.prompt("Rename macro", meta.name);
      if (!next || next.trim() === "" || next.trim() === meta.name) return;
      if (await bridgeAction("rename", { name: meta.name, to: next.trim() })) await renderMacros();
    });

    const remove = smallIconButton("Delete macro", TRASH_PATH, async () => {
      if (!window.confirm(`Delete “${meta.name}”?`)) return;
      if (!(await bridgeAction("delete", { name: meta.name }))) return;
      await renderMacros();
      toast(`Deleted “${meta.name}”`);
    });

    row.append(open, rename, remove);
    ui.macroList.append(row);
  });
}

ui.macrosBtn.addEventListener("click", () => openMacros(!macrosOpen()));
ui.closeMacros.addEventListener("click", () => openMacros(false));
ui.macrosSheet.addEventListener("click", (event) => {
  if (event.target.closest("[data-close-macros]")) openMacros(false);
});

ui.newMacroBtn.addEventListener("click", async () => {
  if (!(await bridgeAction("new"))) return;
  await renderMacros();
  await openMacros(false);
  toast("New macro ready — press Record");
});

ui.saveMacroBtn.addEventListener("click", async () => {
  const name = ui.macroNameInput.value.trim();
  if (!name) {
    ui.macroNameInput.focus();
    toast("Give the macro a name first");
    return;
  }
  if (!(await bridgeAction("save", { name }))) return;
  ui.macroNameInput.value = "";
  await renderMacros();
  toast(`Saved “${name}”`);
});

ui.macroNameInput.addEventListener("keydown", (event) => {
  if (event.key === "Enter") ui.saveMacroBtn.click();
});

/* Cirrus web UI — no build step, no dependencies. */
(() => {
"use strict";

// ---------- tiny helpers ----------
const $ = (sel, root = document) => root.querySelector(sel);
const app = $("#app");

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (v == null || v === false) continue;
      if (k === "class") el.className = v;
      else if (k === "html") el.innerHTML = v; // only used for static icon markup
      else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else if (k === "value") el.value = v;
      else if (k === "checked") el.checked = !!v;
      else el.setAttribute(k, v === true ? "" : v);
    }
  }
  for (const kid of kids.flat()) {
    if (kid == null || kid === false) continue;
    el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
  }
  return el;
}

const P = {
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  file: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="m21 16-5-5-9 9"/>',
  video: '<rect x="3" y="5" width="14" height="14" rx="2"/><path d="m17 10 4-2v8l-4-2"/>',
  audio: '<path d="M9 18V5l11-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="17" cy="16" r="3"/>',
  pdf: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5M8 13h8M8 17h5"/>',
  archive: '<rect x="3" y="4" width="18" height="5" rx="1"/><path d="M5 9v10a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9M10 13h4"/>',
  code: '<path d="m8 8-4 4 4 4M16 8l4 4-4 4M14 5l-4 14"/>',
  upload: '<path d="M12 16V4M7 9l5-5 5 5M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>',
  folderUp: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M12 16v-5M9.5 13.5 12 11l2.5 2.5"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  folderPlus: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M12 11v5M9.5 13.5h5"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
  grid: '<rect x="4" y="4" width="7" height="7" rx="1"/><rect x="13" y="4" width="7" height="7" rx="1"/><rect x="4" y="13" width="7" height="7" rx="1"/><rect x="13" y="13" width="7" height="7" rx="1"/>',
  list: '<path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01"/>',
  more: '<circle cx="12" cy="5" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="12" cy="19" r="1"/>',
  download: '<path d="M12 4v12M7 11l5 5 5-5M4 20h16"/>',
  share: '<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="m8.6 13.5 6.8 4M15.4 6.5l-6.8 4"/>',
  edit: '<path d="M4 20h4L19 9l-4-4L4 16z"/>',
  move: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M10 13h6M13.5 10.5 16 13l-2.5 2.5"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V4h6v3"/>',
  link: '<path d="M10 14a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1"/><path d="M14 10a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1"/>',
  copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V6a2 2 0 0 1 2-2h9"/>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
  home: '<path d="m3 11 9-7 9 7v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/>',
  logout: '<path d="M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3M10 17l5-5-5-5M15 12H3"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  chevL: '<path d="m15 18-6-6 6-6"/>',
  chevR: '<path d="m9 18 6-6-6-6"/>',
  menu: '<path d="M4 6h16M4 12h16M4 18h16"/>',
  wifi: '<path d="M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0M12 19.5h.01M2 9a15 15 0 0 1 20 0"/>',
  lock: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
  external: '<path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>',
  drive: '<rect x="3" y="13" width="18" height="7" rx="2"/><path d="M5 13 7.5 5h9L19 13M7 16.5h.01"/>',
  check: '<path d="M5 12l5 5L20 7"/>',
  restore: '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>',
};
const icon = (name, cls = "i") => {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("viewBox", "0 0 24 24");
  s.setAttribute("class", cls);
  s.innerHTML = P[name] || P.file;
  return s;
};

function fmtSize(n) {
  if (n == null || n < 0) return "—";
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i === 0 ? n : n.toFixed(n < 10 ? 1 : 0)) + " " + u[i];
}
function fmtDate(s) {
  const d = new Date(s);
  if (isNaN(d)) return "";
  const now = new Date();
  if (d.toDateString() === now.toDateString())
    return d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
  return d.toLocaleDateString([], { day: "numeric", month: "short", year: d.getFullYear() === now.getFullYear() ? undefined : "numeric" });
}
const joinPath = (a, b) => [a, b].filter(Boolean).join("/");
const parentOf = p => p.split("/").slice(0, -1).join("/");
const baseName = p => p.split("/").pop();
const enc = encodeURIComponent;

function toast(msg, err = false) {
  const t = h("div", { class: "toast" + (err ? " err" : "") }, msg);
  $("#toasts").append(t);
  setTimeout(() => t.remove(), err ? 5000 : 2600);
}

async function api(method, url, body) {
  const opt = { method, headers: {}, credentials: "same-origin" };
  if (method !== "GET") opt.headers["X-Cirrus"] = "1";
  if (body !== undefined) {
    opt.headers["Content-Type"] = "application/json";
    opt.body = JSON.stringify(body);
  }
  const res = await fetch(url, opt);
  let data = null;
  try { data = await res.json(); } catch { /* empty */ }
  if (res.status === 401 && !url.includes("/api/login") && !url.includes("/api/password")) {
    boot();
    throw new Error("Please sign in again");
  }
  if (!res.ok) throw new Error((data && data.error) || res.statusText);
  return data;
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const ta = h("textarea", { style: "position:fixed;opacity:0" });
    ta.value = text;
    document.body.append(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
  }
  toast("Copied to clipboard");
}

// ---------- file kinds ----------
const TEXT_EXT = /\.(txt|md|markdown|json|csv|tsv|log|ya?ml|toml|ini|conf|cfg|xml|html?|css|js|mjs|ts|tsx|jsx|go|py|rb|rs|java|kt|c|h|cpp|hpp|cs|php|sh|bash|zsh|ps1|bat|sql|env|gitignore|dockerfile|srt|vtt)$/i;
function kind(e) {
  if (e.isDir) return "folder";
  const m = e.mime || "";
  if (m.startsWith("image/") || /\.(jpe?g|png|gif|webp|heic|bmp|svg)$/i.test(e.name)) return "image";
  if (/\.(mp4|mov|mkv|webm|avi|3gp)$/i.test(e.name) && !m) return "video";
  if (/\.(mp3|m4a|wav|flac|ogg|opus|aac)$/i.test(e.name) && !m) return "audio";
  if (m.startsWith("video/")) return "video";
  if (m.startsWith("audio/")) return "audio";
  if (m === "application/pdf") return "pdf";
  if (/\.(zip|rar|7z|tar|gz|tgz|bz2|xz|apk)$/i.test(e.name)) return "archive";
  if (TEXT_EXT.test(e.name) || m.startsWith("text/")) return "code";
  return "file";
}
const KIND_COLOR = {
  folder: ["#f59e0b", "#fef3c7"], image: ["#10b981", "#d1fae5"], video: ["#ef4444", "#fee2e2"],
  audio: ["#8b5cf6", "#ede9fe"], pdf: ["#dc2626", "#fee2e2"], archive: ["#6b7280", "#e5e7eb"],
  code: ["#2563eb", "#dbeafe"], file: ["#64748b", "#e2e8f0"],
};
const dark = matchMedia("(prefers-color-scheme: dark)").matches;
function fileIcon(e) {
  const k = kind(e);
  const [fg, bg] = KIND_COLOR[k];
  const box = h("div", { class: "ficon", style: `color:${fg};background:${dark ? fg + "22" : bg}` });
  box.append(icon(k === "code" ? "code" : k));
  return box;
}
const fileURL = (p, dl) => `/api/file?path=${enc(p)}${dl ? "&dl=1" : ""}`;

// ---------- state ----------
const S = {
  info: null,       // /api/state
  status: null,     // /api/status
  view: "files",
  path: "",
  entries: [],
  selected: new Set(),
  search: "",
  results: null,
  layout: localStorage.getItem("cirrus.layout") || "list",
  sideOpen: false,
  loading: false,
};

// ---------- boot / routing ----------
async function boot() {
  try {
    S.info = await api("GET", "/api/state");
  } catch (e) {
    app.replaceChildren(h("div", { class: "center" }, h("div", { class: "card" }, h("h1", null, "Can't reach Cirrus"), h("p", { class: "lead" }, e.message))));
    return;
  }
  if (!S.info.configured) return S.info.local ? renderSetup(1) : renderSetupElsewhere();
  if (!S.info.authed) return renderLogin();
  route();
}

function route() {
  const hash = decodeURIComponent(location.hash.slice(1));
  if (hash.startsWith("/shares")) S.view = "shares";
  else if (hash.startsWith("/trash")) S.view = "trash";
  else if (hash.startsWith("/device")) S.view = "device";
  else {
    S.view = "files";
    const p = hash.startsWith("/files") ? hash.slice(6).replace(/^\/+/, "") : "";
    if (p !== S.path || !S.entries.length) { S.path = p; S.selected.clear(); }
  }
  S.search = ""; S.results = null;
  renderApp();
  if (S.view === "files") loadFolder();
  refreshStatus();
}
window.addEventListener("hashchange", () => { if (S.info && S.info.authed) route(); });

function go(view, path = "") {
  const target = view === "files" ? "#/files/" + path.split("/").map(enc).join("/") : "#/" + view;
  if (location.hash === target) route(); else location.hash = target;
}

// ---------- setup wizard ----------
const setupData = { deviceName: "", storageDir: "", password: "" };

function brand() {
  return h("div", { class: "brand" }, h("img", { src: "/favicon.svg", alt: "" }), "Cirrus");
}
function steps(n, total = 4) {
  return h("div", { class: "steps" }, Array.from({ length: total }, (_, i) => h("i", { class: i < n ? "on" : "" })));
}

function renderSetupElsewhere() {
  app.replaceChildren(h("div", { class: "center" }, h("div", { class: "card" }, brand(),
    h("h1", null, "Almost there"),
    h("p", { class: "lead" }, "Finish setting up Cirrus on the device it's installed on. For your security, setup can't be done from another device."))));
}

function renderSetup(step) {
  const err = h("p", { class: "err" });
  let body;
  if (step === 1) {
    const name = h("input", { class: "input", value: setupData.deviceName || defaultName(), maxlength: 40, autofocus: true });
    body = [
      h("h1", null, "Turn this device into your cloud"),
      h("p", { class: "lead" }, "Cirrus keeps your files on this device and lets you open them from any phone or computer, anywhere in the world."),
      h("label", { class: "field" }, h("span", null, "Give this device a name"), name),
      h("p", { class: "muted small" }, "It becomes part of your personal link, so keep it short (e.g. \"old-pixel\")."),
      h("div", { class: "row end" }, h("button", { class: "btn primary lg", onclick: () => { setupData.deviceName = name.value.trim() || defaultName(); renderSetup(2); } }, "Continue")),
    ];
  } else if (step === 2) {
    const dir = h("input", { class: "input mono", value: setupData.storageDir || S.info.defaultStorage });
    const android = S.info.platform === "android";
    body = [
      h("h1", null, "Where should files be stored?"),
      h("p", { class: "lead" }, "Everything you upload lands in this folder. You can also drop files into it directly on this device."),
      h("label", { class: "field" }, h("span", null, "Storage folder"), dir),
      android ? h("p", { class: "muted small" }, "Tip: to use an SD card, pick a folder on it here. Grant \"All files access\" when asked so Cirrus can write to it.") : h("p", { class: "muted small" }, "The default is a Cirrus folder in your home folder. An external drive works too."),
      h("div", { class: "row between" }, h("button", { class: "btn ghost", onclick: () => renderSetup(1) }, "Back"),
        h("button", { class: "btn primary lg", onclick: () => { setupData.storageDir = dir.value.trim(); renderSetup(3); } }, "Continue")),
    ];
  } else if (step === 3) {
    // A real <form> with a hidden username field, like the login page.
    const user = h("input", { type: "text", name: "username", autocomplete: "username", tabindex: "-1", "aria-hidden": "true",
      value: setupData.deviceName || "cirrus", style: "position:absolute;left:-9999px;width:1px;height:1px;opacity:0" });
    const pw = h("input", { class: "input", type: "password", name: "new-password", autocomplete: "new-password" });
    const pw2 = h("input", { class: "input", type: "password", name: "confirm-password", autocomplete: "new-password" });
    const show = h("input", { type: "checkbox", onchange: () => { pw.type = pw2.type = show.checked ? "text" : "password"; } });
    const btn = h("button", { class: "btn primary lg", type: "submit" }, "Create my cloud");
    const submit = async () => {
      err.textContent = "";
      if (pw.value.length < 8) return (err.textContent = "Use at least 8 characters.");
      if (pw.value !== pw2.value) return (err.textContent = "The passwords don't match.");
      btn.disabled = true; btn.replaceChildren(h("span", { class: "spinner sm" }), "Setting up…");
      try {
        await api("POST", "/api/setup", { deviceName: setupData.deviceName, storageDir: setupData.storageDir, password: pw.value });
        S.info = await api("GET", "/api/state");
        renderSetup(4);
      } catch (e) {
        err.textContent = e.message; btn.disabled = false; btn.textContent = "Create my cloud";
      }
    };
    setTimeout(() => pw.focus(), 60);
    body = [
      h("h1", null, "Choose a password"),
      h("p", { class: "lead" }, "You'll use it to open your files from other devices. Make it strong; with a public link, it's what protects your files."),
      h("form", { onsubmit: ev => { ev.preventDefault(); submit(); } },
        user,
        h("label", { class: "field" }, h("span", null, "Password"), pw),
        h("label", { class: "field" }, h("span", null, "Confirm password"), pw2),
        h("label", { class: "row small muted", style: "margin:-6px 0 12px;gap:6px;cursor:pointer" }, show, "Show passwords"),
        err,
        h("div", { class: "row between" }, h("button", { class: "btn ghost", type: "button", onclick: () => renderSetup(2) }, "Back"), btn)),
    ];
  } else {
    body = [h("h1", null, "Access it from anywhere"), remoteWizard()];
  }
  app.replaceChildren(h("div", { class: "center" }, h("div", { class: "card wide" }, brand(), steps(step), body)));
}

function defaultName() {
  const p = (S.info && S.info.platform) || "";
  return { android: "my-phone", windows: "my-pc", darwin: "my-mac", linux: "my-computer" }[p] || "my-cloud";
}

// The remote-access flow, used by setup and the Device page.
function remoteWizard() {
  const box = h("div", { class: "stack" });
  let timer = null;
  let started = false;
  let waitingSince = 0;
  let autoOpened = false;

  const draw = st => {
    const r = st.remote || {};
    const kids = [];
    if (!r.available) {
      kids.push(h("p", { class: "lead" }, "This build doesn't include remote access. You can still use Cirrus on your home network:"),
        ...st.localURLs.map(u => linkBox(u)),
        h("div", { class: "row end" }, h("button", { class: "btn primary lg", onclick: finish }, "Open my files")));
    } else if (!started && !st.remoteEnabled) {
      kids.push(
        h("p", { class: "lead" }, "Cirrus uses Tailscale, a free and secure network, to give this device a private link that works from any network. It takes one sign-in with Google, Microsoft, GitHub or Apple, and there's nothing else to install."),
        h("div", { class: "row between" },
          h("button", { class: "btn ghost", onclick: finish }, "Skip for now"),
          h("button", { class: "btn primary lg", onclick: start }, icon("globe"), "Connect")));
    } else if (r.error) {
      kids.push(h("div", { class: "notice" }, "Couldn't start remote access: " + r.error),
        h("div", { class: "row end" }, h("button", { class: "btn", onclick: start }, "Try again")));
    } else if (r.state === "NeedsLogin" && r.authURL) {
      // In the Android app, open the sign-in page in the browser by itself.
      if (!autoOpened && S.info && S.info.platform === "android") {
        autoOpened = true;
        setTimeout(() => { location.href = r.authURL; }, 400);
      }
      kids.push(
        h("p", { class: "lead" }, "Sign in to Tailscale to link this device to your account. If you don't have an account, one is created for free when you sign in."),
        h("div", { class: "row" }, h("a", { class: "btn primary lg", href: r.authURL, target: "_blank", rel: "noopener" }, icon("external"), "Sign in to Tailscale")),
        h("p", { class: "muted small row" }, h("span", { class: "spinner sm" }), "Waiting for you to finish signing in…"));
    } else if (r.state === "NeedsMachineAuth") {
      kids.push(h("div", { class: "notice" }, "Your Tailscale admin needs to approve this device in the admin console."));
    } else if (r.state !== "Running") {
      if (!waitingSince) waitingSince = Date.now();
      kids.push(h("p", { class: "muted row" }, h("span", { class: "spinner sm" }), "Connecting…"));
      if (Date.now() - waitingSince > 20000) {
        kids.push(
          h("p", { class: "muted small" }, "This is taking longer than usual. State: " + (r.state || "starting")),
          h("div", { class: "row" }, h("button", { class: "btn", onclick: restart }, "Try again")),
          h("details", null, h("summary", { class: "muted small" }, "Show details"),
            h("pre", { class: "mono small", style: "white-space:pre-wrap;max-height:240px;overflow:auto" }, (r.log || []).join("\n") || "(no messages yet)")));
      }
    } else {
      waitingSince = 0;
      kids.push(h("p", { class: "lead" }, h("span", { class: "pill ok" }, h("span", { class: "dot" }), "Connected"), " ", r.account ? "as " + r.account : ""));
      if (r.publicURL) {
        kids.push(h("p", null, h("b", null, "Your link: "), "open this on any phone or computer, anywhere:"), linkBox(r.publicURL, true));
      } else if (r.publicError) {
        kids.push(h("div", { class: "notice" }, r.publicError, " ",
          r.enableURL ? h("a", { href: r.enableURL, target: "_blank", rel: "noopener" }, "Turn it on here (one click)") : h("span", null, "Turn on HTTPS and Funnel in the Tailscale admin console."),
          ". Cirrus will pick it up automatically."));
        if (r.tailnetURL) kids.push(h("p", { class: "muted small" }, "Meanwhile, devices signed in to the same Tailscale account can use:"), linkBox(r.tailnetURL));
      } else {
        kids.push(h("p", { class: "muted row" }, h("span", { class: "spinner sm" }), "Creating your public link… (the first time takes up to a minute)"));
      }
      kids.push(h("div", { class: "row end" }, h("button", { class: "btn primary lg", onclick: finish }, "Open my files")));
    }
    box.replaceChildren(...kids);
  };

  async function poll() {
    try { const st = await api("GET", "/api/status"); S.status = st; draw(st); } catch { /* keep polling */ }
  }
  async function start() {
    started = true;
    try {
      await api("POST", "/api/remote/public", { enabled: true });
      await api("POST", "/api/remote", { enabled: true });
    } catch (e) { toast(e.message, true); }
    poll();
  }
  async function restart() {
    waitingSince = Date.now();
    try {
      await api("POST", "/api/remote", { enabled: false });
      await api("POST", "/api/remote", { enabled: true });
    } catch (e) { toast(e.message, true); }
    poll();
  }
  function finish() { clearInterval(timer); go("files"); boot(); }

  box.append(h("p", { class: "muted row" }, h("span", { class: "spinner sm" }), "Checking…"));
  poll();
  timer = setInterval(() => { if (!document.body.contains(box)) clearInterval(timer); else poll(); }, 2000);
  return box;
}

function linkBox(url, primary) {
  return h("div", { class: "linkbox" },
    h("span", { class: "mono" }, url),
    h("button", { class: "btn icon ghost", title: "Copy", onclick: () => copyText(url) }, icon("copy")),
    h("a", { class: "btn icon ghost" + (primary ? "" : ""), href: url, target: "_blank", rel: "noopener", title: "Open" }, icon("external")));
}

// ---------- login ----------
function renderLogin() {
  // A real <form> with a (hidden) username field is the shape browsers'
  // password managers expect; without it some desktop browsers misbehave.
  const user = h("input", { type: "text", name: "username", autocomplete: "username", tabindex: "-1", "aria-hidden": "true",
    value: S.info.deviceName || "cirrus", style: "position:absolute;left:-9999px;width:1px;height:1px;opacity:0" });
  const pw = h("input", { class: "input", type: "password", name: "password", autocomplete: "current-password" });
  const show = h("input", { type: "checkbox", onchange: () => { pw.type = show.checked ? "text" : "password"; pw.focus(); } });
  const err = h("p", { class: "err" });
  const btn = h("button", { class: "btn primary lg", type: "submit", style: "width:100%;justify-content:center" }, "Sign in");
  const form = h("form", { onsubmit: async ev => {
    ev.preventDefault();
    err.textContent = ""; btn.disabled = true;
    try { await api("POST", "/api/login", { password: pw.value }); boot(); }
    catch (e) { err.textContent = e.message; btn.disabled = false; pw.select(); }
  } },
    user,
    h("label", { class: "field" }, h("span", null, "Password"), pw),
    h("label", { class: "row small muted", style: "margin:-6px 0 12px;gap:6px;cursor:pointer" }, show, "Show password"),
    err, btn);
  app.replaceChildren(h("div", { class: "center" }, h("div", { class: "card" }, brand(),
    h("h1", null, S.info.deviceName || "Cirrus"),
    h("p", { class: "lead" }, "Enter your password to open your files."),
    form)));
  setTimeout(() => pw.focus(), 60);
}

// ---------- app shell ----------
function renderApp() {
  const nav = (view, ic, label) => h("button", {
    class: "nav" + (S.view === view ? " on" : ""),
    onclick: () => { S.sideOpen = false; go(view); },
  }, icon(ic), label);

  const side = h("aside", { class: "side" + (S.sideOpen ? " open" : "") },
    brand(),
    nav("files", "drive", "My files"),
    nav("shares", "link", "Shared links"),
    nav("trash", "trash", "Trash"),
    nav("device", "settings", "Device & access"),
    h("div", { class: "grow" }),
    h("div", { class: "usage", id: "usage" }, usageView()),
    h("button", { class: "nav", onclick: logout }, icon("logout"), "Sign out"));

  const search = h("input", { class: "input", placeholder: "Search your files", value: S.search, type: "search" });
  let t;
  search.oninput = () => {
    clearTimeout(t);
    t = setTimeout(() => runSearch(search.value.trim()), 300);
  };

  const top = h("header", { class: "top" },
    h("button", { class: "btn icon ghost menu-btn", onclick: () => { S.sideOpen = true; renderApp(); } }, icon("menu")),
    h("div", { class: "search" }, icon("search"), search));

  const content = h("div", { class: "content", id: "content" });
  const main = h("main", { class: "main" }, top, content);
  app.replaceChildren(h("div", { class: "layout" }, side, S.sideOpen ? h("div", { class: "scrim", onclick: () => { S.sideOpen = false; renderApp(); } }) : null, main));
  renderContent();
}

function usageView() {
  const st = S.status;
  if (!st) return "";
  const usedBytes = st.used >= 0 ? st.used : 0;
  const pct = st.diskTotal ? Math.min(100, ((st.diskTotal - st.diskFree) / st.diskTotal) * 100) : 0;
  return [
    h("div", null, h("b", { style: "color:var(--text)" }, fmtSize(usedBytes)), " in Cirrus"),
    h("div", { class: "bar" }, h("div", { style: `width:${pct.toFixed(1)}%` })),
    h("div", null, fmtSize(st.diskFree) + " free of " + fmtSize(st.diskTotal)),
  ];
}

async function refreshStatus() {
  try {
    S.status = await api("GET", "/api/status");
    const u = $("#usage");
    if (u) u.replaceChildren(...[usageView()].flat());
  } catch { /* ignore */ }
}

async function logout() {
  await api("POST", "/api/logout").catch(() => {});
  location.hash = "";
  boot();
}

function renderContent() {
  const c = $("#content");
  if (!c) return;
  if (S.results) return renderSearch(c);
  if (S.view === "shares") return renderShares(c);
  if (S.view === "trash") return renderTrash(c);
  if (S.view === "device") return renderDevice(c);
  renderFiles(c);
}

// ---------- files ----------
async function loadFolder() {
  S.loading = true;
  const want = S.path;
  try {
    const d = await api("GET", "/api/list?path=" + enc(want));
    if (S.path !== want) return;
    S.entries = d.entries;
  } catch (e) {
    toast(e.message, true);
    if (S.path) { go("files", parentOf(S.path)); return; }
    S.entries = [];
  }
  S.loading = false;
  [...S.selected].forEach(p => { if (!S.entries.some(e => e.path === p)) S.selected.delete(p); });
  renderContent();
}

async function runSearch(q) {
  S.search = q;
  if (!q) { S.results = null; renderContent(); return; }
  try {
    const d = await api("GET", "/api/search?q=" + enc(q));
    if (S.search !== q) return;
    S.results = d;
    renderContent();
  } catch (e) { toast(e.message, true); }
}

function crumbs() {
  const parts = S.path ? S.path.split("/") : [];
  const el = h("div", { class: "crumbs" }, h("button", { onclick: () => go("files") }, "My files"));
  parts.forEach((p, i) => {
    el.append(h("span", { class: "sep" }, icon("chevR")));
    el.append(h("button", { onclick: () => go("files", parts.slice(0, i + 1).join("/")) }, p));
  });
  return el;
}

function renderFiles(c) {
  const fileIn = h("input", { type: "file", multiple: true, class: "hidden" });
  fileIn.onchange = () => { enqueue([...fileIn.files].map(f => ({ file: f, rel: f.name })), S.path); fileIn.value = ""; };
  const dirIn = h("input", { type: "file", multiple: true, webkitdirectory: true, class: "hidden" });
  dirIn.onchange = () => { enqueue([...dirIn.files].map(f => ({ file: f, rel: f.webkitRelativePath || f.name })), S.path); dirIn.value = ""; };

  const toolbar = h("div", { class: "toolbar" }, crumbs(),
    h("button", { class: "btn primary", onclick: () => fileIn.click() }, icon("upload"), h("span", { class: "hide-sm" }, "Upload")),
    h("button", { class: "btn hide-sm", onclick: () => dirIn.click() }, icon("folderUp"), "Upload folder"),
    h("button", { class: "btn", onclick: newFolder, title: "New folder" }, icon("folderPlus"), h("span", { class: "hide-sm" }, "New folder")),
    h("button", { class: "btn icon ghost", title: S.layout === "list" ? "Grid view" : "List view", onclick: () => {
      S.layout = S.layout === "list" ? "grid" : "list";
      localStorage.setItem("cirrus.layout", S.layout);
      renderContent();
    } }, icon(S.layout === "list" ? "grid" : "list")),
    fileIn, dirIn);

  const kids = [toolbar];
  if (S.selected.size) kids.push(selectionBar());

  if (S.loading && !S.entries.length) {
    kids.push(h("div", { class: "empty" }, h("div", { class: "spinner", style: "margin:auto" })));
  } else if (!S.entries.length) {
    kids.push(h("div", { class: "empty" }, icon("upload"),
      h("h3", null, S.path ? "This folder is empty" : "Your cloud is ready"),
      h("p", null, "Drag files here, or use Upload.")));
  } else {
    kids.push(S.layout === "grid" ? gridView(S.entries) : listView(S.entries));
  }
  kids.push(h("button", { class: "btn primary fab", onclick: () => fileIn.click(), title: "Upload" }, icon("plus")));
  c.replaceChildren(...kids);
  c.classList.toggle("selecting", S.selected.size > 0);
}

function selectionBar() {
  const paths = [...S.selected];
  return h("div", { class: "selbar" },
    h("button", { class: "btn icon ghost", title: "Clear", onclick: () => { S.selected.clear(); renderContent(); } }, icon("x")),
    h("span", { class: "grow" }, `${paths.length} selected`),
    h("button", { class: "btn ghost", onclick: () => downloadMany(paths) }, icon("download"), h("span", { class: "hide-sm" }, "Download")),
    h("button", { class: "btn ghost", onclick: () => moveDialog(paths) }, icon("move"), h("span", { class: "hide-sm" }, "Move")),
    h("button", { class: "btn ghost danger", onclick: () => deleteDialog(paths) }, icon("trash"), h("span", { class: "hide-sm" }, "Delete")));
}

function toggleSel(e, on) {
  if (on) S.selected.add(e.path); else S.selected.delete(e.path);
  renderContent();
}

function openEntry(e, list) {
  if (e.isDir) go("files", e.path);
  else viewer(e, list || S.entries);
}

function listView(entries, showPath) {
  const list = h("div", { class: "list" },
    h("div", { class: "hdr" }, h("span"), h("span", null, "Name"), h("span", null, "Size"), h("span", null, "Modified"), h("span")));
  for (const e of entries) {
    const sel = S.selected.has(e.path);
    const row = h("div", { class: "item" + (sel ? " sel" : "") },
      h("input", { type: "checkbox", class: "check", checked: sel, onclick: ev => { ev.stopPropagation(); toggleSel(e, ev.target.checked); } }),
      h("div", { class: "name" }, fileIcon(e),
        h("div", { style: "min-width:0" },
          h("span", { style: "display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" }, e.name),
          showPath ? h("span", { class: "muted small", style: "display:block" }, "/" + parentOf(e.path)) :
            h("span", { class: "sub" }, e.isDir ? fmtDate(e.modTime) : fmtSize(e.size) + " · " + fmtDate(e.modTime)))),
      h("span", { class: "meta size" }, e.isDir ? "—" : fmtSize(e.size)),
      h("span", { class: "meta date" }, fmtDate(e.modTime)),
      h("button", { class: "btn icon ghost", onclick: ev => { ev.stopPropagation(); ctxMenu(e, ev); } }, icon("more")));
    row.onclick = () => (S.selected.size ? toggleSel(e, !S.selected.has(e.path)) : openEntry(e, entries));
    row.oncontextmenu = ev => { ev.preventDefault(); ctxMenu(e, ev); };
    list.append(row);
  }
  return list;
}

function gridView(entries) {
  const grid = h("div", { class: "grid" });
  for (const e of entries) {
    const sel = S.selected.has(e.path);
    const thumb = h("div", { class: "thumb" });
    if (kind(e) === "image") thumb.append(h("img", { src: "/api/thumb?path=" + enc(e.path) + "&v=" + enc(e.modTime), loading: "lazy", alt: "" }));
    else thumb.append(fileIcon(e));
    const tile = h("div", { class: "tile" + (sel ? " sel" : "") },
      h("input", { type: "checkbox", class: "check", checked: sel, onclick: ev => { ev.stopPropagation(); toggleSel(e, ev.target.checked); } }),
      thumb,
      h("div", { class: "cap" }, h("span", { title: e.name }, e.name),
        h("button", { class: "btn icon ghost", onclick: ev => { ev.stopPropagation(); ctxMenu(e, ev); } }, icon("more"))));
    tile.onclick = () => (S.selected.size ? toggleSel(e, !S.selected.has(e.path)) : openEntry(e, entries));
    tile.oncontextmenu = ev => { ev.preventDefault(); ctxMenu(e, ev); };
    grid.append(tile);
  }
  return grid;
}

function renderSearch(c) {
  const r = S.results;
  const kids = [h("div", { class: "toolbar" }, h("div", { class: "crumbs" }, `Results for “${S.search}”`))];
  if (!r.entries.length) kids.push(h("div", { class: "empty" }, icon("search"), h("h3", null, "Nothing found")));
  else kids.push(listView(r.entries, true));
  if (r.truncated) kids.push(h("p", { class: "muted small" }, "Showing the first matches. Refine your search for more."));
  c.replaceChildren(...kids);
}

// ---------- context menu ----------
function ctxMenu(e, ev) {
  closeMenus();
  const item = (ic, label, fn, cls) => h("button", { class: cls || "", onclick: () => { closeMenus(); fn(); } }, icon(ic), label);
  const m = h("div", { class: "ctx" },
    e.isDir ? item("folder", "Open", () => go("files", e.path)) : item("external", "Open", () => viewer(e, S.entries)),
    e.isDir ? item("download", "Download as zip", () => downloadMany([e.path])) : item("download", "Download", () => download(e.path)),
    item("share", "Share link", () => shareDialog(e)),
    h("hr"),
    item("edit", "Rename", () => renameDialog(e)),
    item("move", "Move", () => moveDialog([e.path])),
    h("hr"),
    item("trash", "Delete", () => deleteDialog([e.path]), "danger"));
  document.body.append(m);
  const r = m.getBoundingClientRect();
  const x = Math.min(ev.clientX, innerWidth - r.width - 8);
  const y = Math.min(ev.clientY, innerHeight - r.height - 8);
  m.style.left = Math.max(8, x) + "px";
  m.style.top = Math.max(8, y) + "px";
  setTimeout(() => document.addEventListener("click", closeMenus, { once: true }), 0);
}
function closeMenus() { document.querySelectorAll(".ctx").forEach(m => m.remove()); }

function download(path) {
  const a = h("a", { href: fileURL(path, true), download: "" });
  document.body.append(a); a.click(); a.remove();
}
function downloadMany(paths) {
  if (paths.length === 1) {
    const e = [...S.entries, ...((S.results && S.results.entries) || [])].find(x => x.path === paths[0]);
    if (e && !e.isDir) return download(e.path);
  }
  const q = paths.map(p => "path=" + enc(p)).join("&");
  const a = h("a", { href: "/api/zip?" + q, download: "" });
  document.body.append(a); a.click(); a.remove();
}

// ---------- modals ----------
function modal(title, body, actions) {
  const bg = h("div", { class: "modal-bg" });
  const close = () => { bg.remove(); document.removeEventListener("keydown", esc); };
  const esc = ev => ev.key === "Escape" && close();
  document.addEventListener("keydown", esc);
  bg.onclick = ev => ev.target === bg && close();
  const acts = actions(close);
  bg.append(h("div", { class: "modal" }, h("h2", null, title), body, h("div", { class: "actions" }, acts)));
  document.body.append(bg);
  const f = bg.querySelector("input,select");
  if (f) f.focus();
  return close;
}

function promptDialog(title, value, okLabel, fn) {
  const input = h("input", { class: "input", value });
  const err = h("p", { class: "err" });
  const close = modal(title, h("div", null, input, err), close => {
    const ok = h("button", { class: "btn primary" }, okLabel);
    ok.onclick = async () => {
      ok.disabled = true;
      try { await fn(input.value.trim()); close(); } catch (e) { err.textContent = e.message; ok.disabled = false; }
    };
    input.onkeydown = ev => ev.key === "Enter" && ok.click();
    return [h("button", { class: "btn", onclick: close }, "Cancel"), ok];
  });
  const dot = value.lastIndexOf(".");
  input.setSelectionRange(0, dot > 0 ? dot : value.length);
  return close;
}

function newFolder() {
  promptDialog("New folder", "", "Create", async name => {
    await api("POST", "/api/mkdir", { path: S.path, name });
    loadFolder();
  });
}

function renameDialog(e) {
  promptDialog("Rename", e.name, "Rename", async name => {
    if (name === e.name) return;
    await api("POST", "/api/rename", { path: e.path, newName: name });
    S.selected.delete(e.path);
    S.results ? runSearch(S.search) : loadFolder();
  });
}

function deleteDialog(paths) {
  const what = paths.length === 1 ? `“${baseName(paths[0])}”` : `${paths.length} items`;
  modal("Move " + what + " to Trash?", h("p", { class: "muted" }, "You can restore it from Trash for 30 days. After that it's deleted permanently."), close => [
    h("button", { class: "btn", onclick: close }, "Cancel"),
    h("button", { class: "btn primary", style: "background:var(--danger);border-color:var(--danger)", onclick: async () => {
      close();
      try {
        const r = await api("POST", "/api/delete", { paths });
        if (r.failed && r.failed.length) toast(`Couldn't delete ${r.failed.length} item(s)`, true);
        else toast("Moved to Trash");
      } catch (e) { toast(e.message, true); }
      paths.forEach(p => S.selected.delete(p));
      S.results ? runSearch(S.search) : loadFolder();
      refreshStatus();
    } }, "Move to Trash"),
  ]);
}

function moveDialog(paths) {
  let cur = "";
  const pick = h("div", { class: "picker" });
  const where = h("p", { class: "muted small" });
  const load = async () => {
    where.textContent = "Move to: /" + cur;
    pick.replaceChildren(h("div", { style: "padding:14px" }, h("span", { class: "spinner sm" })));
    try {
      const d = await api("GET", "/api/list?path=" + enc(cur));
      const rows = [];
      if (cur) rows.push(h("button", { onclick: () => { cur = parentOf(cur); load(); } }, icon("chevL"), ".."));
      d.entries.filter(e => e.isDir && !paths.includes(e.path)).forEach(e =>
        rows.push(h("button", { onclick: () => { cur = e.path; load(); } }, fileIcon(e), e.name)));
      if (rows.length === (cur ? 1 : 0)) rows.push(h("div", { class: "muted small", style: "padding:12px" }, "No folders here"));
      pick.replaceChildren(...rows);
    } catch (e) { pick.replaceChildren(h("p", { class: "err", style: "padding:12px" }, e.message)); }
  };
  load();
  modal(`Move ${paths.length === 1 ? "“" + baseName(paths[0]) + "”" : paths.length + " items"}`, h("div", null, where, pick), close => [
    h("button", { class: "btn", onclick: close }, "Cancel"),
    h("button", { class: "btn primary", onclick: async () => {
      close();
      try {
        const r = await api("POST", "/api/move", { paths, dest: cur });
        if (r.failed && r.failed.length) toast(`Couldn't move ${r.failed.length} item(s)`, true); else toast("Moved");
      } catch (e) { toast(e.message, true); }
      paths.forEach(p => S.selected.delete(p));
      loadFolder();
    } }, "Move here"),
  ]);
}

function bestBaseURL() {
  const r = (S.status && S.status.remote) || {};
  return r.publicURL || r.tailnetURL || location.origin;
}

function shareDialog(e) {
  const exp = h("select", { class: "input" },
    h("option", { value: "0" }, "Never expires"),
    h("option", { value: "24" }, "Expires in 1 day"),
    h("option", { value: "168", selected: true }, "Expires in 7 days"),
    h("option", { value: "720" }, "Expires in 30 days"));
  const out = h("div");
  const r = (S.status && S.status.remote) || {};
  const warn = !r.publicURL ? h("div", { class: "notice small" },
    "Your public link isn't on, so this link only works on your home network or for your own Tailscale devices. Turn it on under Device & access.") : null;
  modal("Share “" + e.name + "”", h("div", null,
    h("p", { class: "muted" }, "Anyone with the link can view and download " + (e.isDir ? "this folder (as a zip)" : "this file") + ". No password needed."),
    h("label", { class: "field" }, h("span", null, "Link expiry"), exp), warn, out), close => {
    const btn = h("button", { class: "btn primary" }, icon("link"), "Create link");
    btn.onclick = async () => {
      btn.disabled = true;
      try {
        const sh = await api("POST", "/api/shares", { path: e.path, expiresHours: +exp.value });
        const url = bestBaseURL() + "/s/" + sh.token;
        out.replaceChildren(linkBox(url));
        copyText(url);
        btn.remove();
      } catch (err) { toast(err.message, true); btn.disabled = false; }
    };
    return [h("button", { class: "btn", onclick: close }, "Done"), btn];
  });
}

// ---------- viewer ----------
function viewer(e, list) {
  const items = list.filter(x => !x.isDir);
  let idx = Math.max(0, items.findIndex(x => x.path === e.path));
  const bg = h("div", { class: "viewer" });
  const title = h("div", { class: "title" });
  const stage = h("div", { class: "stage" });
  const close = () => { bg.remove(); document.removeEventListener("keydown", keys); };
  const keys = ev => {
    if (ev.key === "Escape") close();
    if (ev.key === "ArrowRight") step(1);
    if (ev.key === "ArrowLeft") step(-1);
  };
  const step = d => { if (items.length > 1) { idx = (idx + d + items.length) % items.length; show(); } };
  const dl = h("button", { class: "btn", onclick: () => download(items[idx].path) }, icon("download"), h("span", { class: "hide-sm" }, "Download"));
  const sh = h("button", { class: "btn icon", title: "Share", onclick: () => shareDialog(items[idx]) }, icon("share"));
  bg.append(h("div", { class: "vbar" },
    h("button", { class: "btn icon", onclick: close }, icon("x")), title, sh, dl), stage);

  async function show() {
    const it = items[idx];
    title.textContent = it.name;
    const url = fileURL(it.path);
    const k = kind(it);
    const kids = [];
    if (k === "image") kids.push(h("img", { src: url, alt: it.name }));
    else if (k === "video") kids.push(h("video", { src: url, controls: true, autoplay: true, playsinline: true }));
    else if (k === "audio") kids.push(h("audio", { src: url, controls: true, autoplay: true }));
    else if (k === "pdf") kids.push(h("iframe", { src: url, title: it.name }));
    else if (k === "code" && it.size < 2 * 1024 * 1024) {
      const pre = h("pre", null, "Loading…");
      kids.push(pre);
      fetch(url, { credentials: "same-origin" }).then(r => r.text()).then(t => { pre.textContent = t; }).catch(() => { pre.textContent = "Couldn't load file."; });
    } else {
      kids.push(h("div", { class: "nofmt" }, fileIcon(it), h("p", null, "No preview for this file type."), h("p", { class: "muted" }, fmtSize(it.size)),
        h("button", { class: "btn primary", onclick: () => download(it.path) }, icon("download"), "Download")));
    }
    if (items.length > 1) {
      kids.push(h("button", { class: "btn nav-arrow l", onclick: () => step(-1) }, icon("chevL")),
        h("button", { class: "btn nav-arrow r", onclick: () => step(1) }, icon("chevR")));
    }
    stage.replaceChildren(...kids);
  }
  // Swipe on touch screens.
  let sx = null;
  stage.addEventListener("touchstart", ev => { sx = ev.touches[0].clientX; }, { passive: true });
  stage.addEventListener("touchend", ev => {
    if (sx == null) return;
    const dx = ev.changedTouches[0].clientX - sx;
    if (Math.abs(dx) > 60) step(dx < 0 ? 1 : -1);
    sx = null;
  });
  document.addEventListener("keydown", keys);
  document.body.append(bg);
  show();
}

// ---------- uploads ----------
const UP = { queue: [], active: 0, items: [], panel: null, refreshTimer: null };
const MAX_PARALLEL = 3;

function enqueue(files, baseDir) {
  for (const { file, rel } of files) {
    const item = { file, path: joinPath(baseDir, rel), loaded: 0, state: "queued", xhr: null };
    UP.items.push(item);
    UP.queue.push(item);
  }
  drawUploads();
  pump();
}

function pump() {
  while (UP.active < MAX_PARALLEL && UP.queue.length) {
    const it = UP.queue.shift();
    UP.active++;
    it.state = "uploading";
    const xhr = new XMLHttpRequest();
    it.xhr = xhr;
    xhr.open("PUT", "/api/upload?path=" + enc(it.path));
    xhr.setRequestHeader("X-Cirrus", "1");
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    if (it.file.lastModified) xhr.setRequestHeader("X-Last-Modified", new Date(it.file.lastModified).toISOString());
    xhr.upload.onprogress = ev => { it.loaded = ev.loaded; drawUploads(); };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) { it.state = "done"; it.loaded = it.file.size; }
      else { it.state = "failed"; try { it.error = JSON.parse(xhr.responseText).error; } catch { it.error = xhr.statusText; } }
      finish();
    };
    xhr.onerror = () => { it.state = "failed"; it.error = "Network error"; finish(); };
    xhr.onabort = () => { it.state = "cancelled"; finish(); };
    xhr.send(it.file);
    function finish() {
      UP.active--;
      drawUploads();
      clearTimeout(UP.refreshTimer);
      UP.refreshTimer = setTimeout(() => {
        if (S.view === "files" && !S.results) loadFolder();
        refreshStatus(); setTimeout(refreshStatus, 2500); // usage is recounted in the background
        // Tidy away the panel a while after everything succeeded.
        if (UP.items.length && UP.items.every(i => i.state === "done")) {
          const snapshot = UP.items.length;
          setTimeout(() => { if (UP.items.length === snapshot && UP.items.every(i => i.state === "done")) { UP.items = []; drawUploads(); } }, 6000);
        }
      }, 400);
      pump();
    }
  }
}

function drawUploads() {
  if (!UP.items.length) { if (UP.panel) UP.panel.remove(); UP.panel = null; return; }
  if (!UP.panel) { UP.panel = h("div", { class: "uploads" }); document.body.append(UP.panel); }
  const done = UP.items.filter(i => i.state === "done").length;
  const failed = UP.items.filter(i => i.state === "failed").length;
  const busy = UP.items.some(i => i.state === "uploading" || i.state === "queued");
  const total = UP.items.reduce((a, i) => a + i.file.size, 0);
  const loaded = UP.items.reduce((a, i) => a + Math.min(i.loaded, i.file.size), 0);
  const head = busy ? `Uploading ${done}/${UP.items.length} · ${total ? Math.floor((loaded / total) * 100) : 0}%`
    : `${done} uploaded` + (failed ? `, ${failed} failed` : "");
  const rows = UP.items.slice(-60).reverse().map(i => {
    const pct = i.file.size ? (Math.min(i.loaded, i.file.size) / i.file.size) * 100 : (i.state === "done" ? 100 : 0);
    return h("div", { class: "u " + (i.state === "done" ? "done" : i.state === "failed" ? "fail" : "") },
      h("div", { class: "row" }, h("span", { class: "n", title: i.path }, baseName(i.path)),
        h("span", { class: "muted small" }, i.state === "failed" ? (i.error || "Failed") : i.state === "done" ? fmtSize(i.file.size) : i.state === "queued" ? "Waiting" : Math.floor(pct) + "%")),
      h("div", { class: "bar" }, h("div", { style: `width:${pct}%` })));
  });
  UP.panel.replaceChildren(
    h("div", { class: "uh" }, busy ? h("span", { class: "spinner sm", style: "flex:none" }) : icon("check"), h("span", null, head),
      h("button", { class: "btn icon ghost", title: busy ? "Cancel all" : "Close", onclick: () => {
        if (busy) { UP.queue.length = 0; UP.items.forEach(i => i.xhr && i.state === "uploading" && i.xhr.abort()); }
        UP.items = []; drawUploads();
      } }, icon("x"))),
    h("div", { class: "ul" }, rows));
}

window.addEventListener("beforeunload", ev => {
  if (UP.items.some(i => i.state === "uploading" || i.state === "queued")) { ev.preventDefault(); ev.returnValue = ""; }
});

// Drag & drop files and folders anywhere on the files view.
let dragDepth = 0, dropEl = null;
const hasFiles = ev => ev.dataTransfer && [...ev.dataTransfer.types].includes("Files");
window.addEventListener("dragenter", ev => {
  if (!hasFiles(ev) || S.view !== "files" || !$("#content")) return;
  ev.preventDefault();
  if (dragDepth++ === 0) {
    dropEl = h("div", { class: "drop" }, h("div", null, icon("upload"), "Drop to upload to " + (S.path ? "/" + S.path : "My files")));
    document.body.append(dropEl);
  }
});
window.addEventListener("dragover", ev => { if (hasFiles(ev)) ev.preventDefault(); });
window.addEventListener("dragleave", () => { if (--dragDepth <= 0) { dragDepth = 0; dropEl && dropEl.remove(); } });
window.addEventListener("drop", async ev => {
  if (!hasFiles(ev)) return;
  ev.preventDefault();
  dragDepth = 0; dropEl && dropEl.remove();
  if (S.view !== "files") return;
  const base = S.path;
  const items = [...ev.dataTransfer.items].map(i => i.webkitGetAsEntry && i.webkitGetAsEntry()).filter(Boolean);
  if (!items.length) { enqueue([...ev.dataTransfer.files].map(f => ({ file: f, rel: f.name })), base); return; }
  const out = [];
  const walk = async (entry, prefix) => {
    if (entry.isFile) {
      const file = await new Promise((res, rej) => entry.file(res, rej));
      out.push({ file, rel: joinPath(prefix, file.name) });
    } else if (entry.isDirectory) {
      const reader = entry.createReader();
      let batch;
      do {
        batch = await new Promise((res, rej) => reader.readEntries(res, rej));
        for (const child of batch) await walk(child, joinPath(prefix, entry.name));
      } while (batch.length);
    }
  };
  for (const it of items) await walk(it, "");
  enqueue(out, base);
});

// ---------- shares page ----------
async function renderShares(c) {
  c.replaceChildren(h("div", { class: "page" }, h("h2", null, "Shared links"), h("div", { class: "spinner" })));
  let d;
  try { d = await api("GET", "/api/shares"); } catch (e) { toast(e.message, true); return; }
  if (S.view !== "shares") return;
  const panel = h("div", { class: "panel" });
  if (!d.shares.length) {
    panel.append(h("div", { class: "empty", style: "padding:30px" }, icon("link"), h("h3", null, "No shared links yet"),
      h("p", null, "Use “Share link” on any file or folder to send it to someone.")));
  }
  for (const sh of d.shares) {
    const url = bestBaseURL() + "/s/" + sh.token;
    const expired = sh.expiresAt && new Date(sh.expiresAt) < new Date();
    panel.append(h("div", { class: "share-row" },
      h("div", { style: "min-width:0" },
        h("div", { style: "font-weight:600;overflow:hidden;text-overflow:ellipsis" }, "/" + sh.path),
        h("div", { class: "muted small" },
          `Created ${fmtDate(sh.createdAt)} · ${sh.downloads} download${sh.downloads === 1 ? "" : "s"} · `,
          expired ? h("span", { style: "color:var(--danger)" }, "Expired") : sh.expiresAt ? "Expires " + fmtDate(sh.expiresAt) : "Never expires")),
      h("div", { class: "row" },
        h("button", { class: "btn icon ghost", title: "Copy link", onclick: () => copyText(url) }, icon("copy")),
        h("button", { class: "btn icon ghost danger", title: "Remove link", onclick: async () => {
          await api("DELETE", "/api/shares/" + enc(sh.token)).catch(e => toast(e.message, true));
          renderShares(c);
        } }, icon("trash")))));
  }
  c.replaceChildren(h("div", { class: "page" }, h("h2", null, "Shared links"), panel));
}

// ---------- trash page ----------
async function renderTrash(c) {
  const page = h("div", { class: "page" });
  c.replaceChildren(page);
  page.append(h("h2", null, "Trash"), h("div", { class: "spinner" }));
  let d;
  try { d = await api("GET", "/api/trash"); } catch (e) { toast(e.message, true); return; }
  if (S.view !== "trash") return;
  const act = async (url, ids, msg) => {
    try {
      const r = await api("POST", url, { ids });
      if (r.failed && r.failed.length) toast(`${r.failed.length} item(s) failed`, true); else toast(msg);
    } catch (e) { toast(e.message, true); }
    refreshStatus();
    renderTrash(c);
  };
  const head = h("div", { class: "row between", style: "margin-bottom:12px" },
    h("p", { class: "muted", style: "margin:0" }, `Items are deleted permanently after ${d.retentionDays} days.`),
    d.items.length ? h("button", { class: "btn danger", onclick: () => modal("Empty Trash?", h("p", { class: "muted" }, "All items in Trash will be deleted permanently. This can't be undone."), close => [
      h("button", { class: "btn", onclick: close }, "Cancel"),
      h("button", { class: "btn primary", style: "background:var(--danger);border-color:var(--danger)", onclick: async () => {
        close();
        await api("POST", "/api/trash/empty").catch(e => toast(e.message, true));
        refreshStatus(); renderTrash(c);
      } }, "Empty Trash")]) }, icon("trash"), "Empty Trash") : null);
  if (!d.items.length) {
    page.replaceChildren(h("h2", null, "Trash"), h("div", { class: "empty" }, icon("trash"), h("h3", null, "Trash is empty"), h("p", null, "Deleted files show up here for 30 days.")));
    return;
  }
  const list = h("div", { class: "list trashlist" },
    h("div", { class: "hdr" }, h("span"), h("span", null, "Name"), h("span", null, "Size"), h("span", null, "Deleted"), h("span")));
  for (const it of d.items) {
    const e = { name: it.name, isDir: it.isDir, mime: "" };
    list.append(h("div", { class: "item" },
      h("span"),
      h("div", { class: "name" }, fileIcon(e), h("div", { style: "min-width:0" },
        h("span", { style: "display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" }, it.name),
        h("span", { class: "muted small", style: "display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" }, "from /" + parentOf(it.origPath)))),
      h("span", { class: "meta size" }, fmtSize(it.size)),
      h("span", { class: "meta date" }, fmtDate(it.deletedAt)),
      h("div", { class: "row", style: "gap:2px" },
        h("button", { class: "btn icon ghost", title: "Restore", onclick: () => act("/api/trash/restore", [it.id], "Restored") }, icon("restore")),
        h("button", { class: "btn icon ghost danger hide-sm", title: "Delete forever", onclick: () => act("/api/trash/delete", [it.id], "Deleted permanently") }, icon("x")))));
  }
  page.replaceChildren(h("h2", null, "Trash"), head, list);
}

// ---------- device page ----------
function logText(r) {
  const n = (r.notable || []).slice(-30), l = r.log || [];
  if (!n.length && !l.length) return "(no messages yet)";
  return "== Certificates, HTTPS and errors ==\n" + (n.join("\n") || "(none)") + "\n\n== Recent activity ==\n" + l.slice(-30).join("\n");
}
function renderDevice(c) {
  const page = h("div", { class: "page" });
  c.replaceChildren(page);
  let timer;
  let logOpen = false, logPre = null;
  const draw = st => {
    const r = st.remote || {};
    const remoteOn = st.remoteEnabled;
    const stateLabel = !r.available ? h("span", { class: "pill" }, "Not included in this build")
      : !remoteOn ? h("span", { class: "pill" }, "Off")
      : r.state === "Running" ? h("span", { class: "pill ok" }, h("span", { class: "dot" }), "Connected")
      : r.state === "NeedsLogin" ? h("span", { class: "pill warn" }, h("span", { class: "dot" }), "Sign-in needed")
      : h("span", { class: "pill warn" }, h("span", { class: "dot" }), r.state || "Starting");

    const remoteSwitch = h("label", { class: "switch" }, h("input", { type: "checkbox", checked: remoteOn, disabled: !r.available, onchange: async ev => {
      try { await api("POST", "/api/remote", { enabled: ev.target.checked }); } catch (e) { toast(e.message, true); }
      poll();
    } }), h("span"));
    const publicSwitch = h("label", { class: "switch" }, h("input", { type: "checkbox", checked: st.publicEnabled, disabled: !remoteOn, onchange: async ev => {
      try { await api("POST", "/api/remote/public", { enabled: ev.target.checked }); } catch (e) { toast(e.message, true); }
      poll();
    } }), h("span"));

    const remotePanel = h("div", { class: "panel" },
      h("div", { class: "row between" }, h("h3", null, icon("globe"), "Access from anywhere"), h("div", { class: "row" }, stateLabel, remoteSwitch)),
      h("p", { class: "desc" }, "Uses an embedded, encrypted Tailscale connection, so no router setup or port forwarding is needed."));
    if (remoteOn && r.available) {
      if (r.state === "NeedsLogin" && r.authURL)
        remotePanel.append(h("a", { class: "btn primary", href: r.authURL, target: "_blank", rel: "noopener" }, icon("external"), "Sign in to Tailscale"));
      if (r.state === "Running") {
        remotePanel.append(
          h("div", { class: "row between", style: "margin:10px 0 4px" },
            h("div", null, h("b", null, "Public link"), h("div", { class: "muted small" }, "Works in any browser, on any network. Protected by your Cirrus password.")),
            publicSwitch));
        if (st.publicEnabled) {
          if (r.publicURL) {
            remotePanel.append(linkBox(r.publicURL, true));
            if (r.certError) remotePanel.append(h("div", { class: "notice" }, h("b", null, "Secure certificate problem: "), r.certError));
            else if (!r.certOK) remotePanel.append(h("p", { class: "muted row small" }, h("span", { class: "spinner sm" }), "Getting the HTTPS certificate… this can take a minute."));
          }
          else if (r.publicError) remotePanel.append(h("div", { class: "notice" }, r.publicError, " ",
            r.enableURL ? h("a", { href: r.enableURL, target: "_blank", rel: "noopener" }, "Turn it on here") : "Enable HTTPS and Funnel in the Tailscale admin console", "."));
          else remotePanel.append(h("p", { class: "muted row small" }, h("span", { class: "spinner sm" }), "Setting up your public link…"));
        }
        if (r.tailnetURL) remotePanel.append(h("div", { style: "margin-top:12px" }, h("b", null, "Private link"),
          h("div", { class: "muted small" }, "For your own devices signed in to the same Tailscale account."), linkBox(r.tailnetURL)));
        remotePanel.append(h("div", { class: "row between", style: "margin-top:12px" },
          h("span", { class: "muted small" }, r.account ? "Tailscale account: " + r.account : ""),
          h("button", { class: "btn ghost danger", onclick: async () => {
            if (!confirm("Disconnect this device from your Tailscale account? Remote links stop working until you connect again.")) return;
            await api("POST", "/api/remote/logout").catch(e => toast(e.message, true));
            poll();
          } }, "Disconnect account")));
      }
    }

    if (remoteOn && r.available) {
      logPre = h("pre", { class: "mono small", style: "white-space:pre-wrap;max-height:260px;overflow:auto;margin:8px 0 0" }, logText(r));
      const det = h("details", { style: "margin-top:12px", ontoggle: () => { logOpen = det.open; } },
        h("summary", { class: "muted small", style: "cursor:pointer" }, "Connection details"), logPre);
      if (logOpen) det.open = true;
      remotePanel.append(det);
    }

    const lanPanel = h("div", { class: "panel" },
      h("h3", null, icon("wifi"), "On your home network"),
      h("p", { class: "desc" }, "Devices on the same Wi-Fi can open these addresses directly."),
      st.localURLs.length ? st.localURLs.map(u => linkBox(u)) : h("p", { class: "muted" }, "Not connected to a local network."));

    const davBase = (r.publicURL || r.tailnetURL || (st.localURLs[0] || location.origin)) + "/dav/";
    const davPanel = h("div", { class: "panel" },
      h("h3", null, icon("drive"), "Use it like a drive"),
      h("p", { class: "desc" }, "Connect Finder (Go → Connect to Server), Windows Explorer (Map network drive), or a WebDAV app on your phone. Use any username and your Cirrus password."),
      linkBox(davBase));

    const pct = st.diskTotal ? ((st.diskTotal - st.diskFree) / st.diskTotal) * 100 : 0;
    const storagePanel = h("div", { class: "panel" },
      h("h3", null, icon("drive"), "Storage"),
      h("div", { class: "kv", style: "margin-top:10px" },
        h("span", { class: "k" }, "Folder"), h("span", { class: "mono" }, st.storageDir),
        h("span", { class: "k" }, "Used by Cirrus"), h("span", null, st.used >= 0 ? fmtSize(st.used) : "Calculating…"),
        h("span", { class: "k" }, "Disk"), h("div", null, h("div", { class: "bar" }, h("div", { style: `width:${pct}%` })), fmtSize(st.diskFree) + " free of " + fmtSize(st.diskTotal))));

    const nameIn = h("input", { class: "input", value: st.deviceName, style: "max-width:280px" });
    const devicePanel = h("div", { class: "panel" },
      h("h3", null, icon("settings"), "Device"),
      h("div", { class: "kv", style: "margin-top:10px" },
        h("span", { class: "k" }, "Name"), h("div", { class: "row" }, nameIn, h("button", { class: "btn", onclick: async () => {
          try { await api("POST", "/api/settings", { deviceName: nameIn.value }); toast("Saved. The new name applies to your link after Cirrus restarts."); } catch (e) { toast(e.message, true); }
        } }, "Save")),
        h("span", { class: "k" }, "Password"), h("div", null, h("button", { class: "btn", onclick: passwordDialog }, icon("lock"), "Change password")),
        h("span", { class: "k" }, "Version"), h("span", { class: "muted" }, `Cirrus ${st.version} · ${st.platform}`)));

    page.replaceChildren(h("h2", null, "Device & access"), remotePanel, lanPanel, davPanel, storagePanel, devicePanel);
  };
  async function poll() {
    try {
      const st = await api("GET", "/api/status");
      S.status = st;
      if (S.view !== "device" || !document.body.contains(page)) return clearInterval(timer);
      // While the details are open, only refresh the log so it doesn't jump around.
      if (logOpen && logPre && page.contains(logPre)) { logPre.textContent = logText(st.remote || {}); return; }
      // Don't redraw while the user is typing.
      if (document.activeElement && document.activeElement.tagName === "INPUT" && document.activeElement.type === "text" && page.contains(document.activeElement)) return;
      draw(st);
    } catch { /* ignore */ }
  }
  page.append(h("div", { class: "spinner" }));
  poll();
  timer = setInterval(poll, 3000);
}

function passwordDialog() {
  const cur = h("input", { class: "input", type: "password", autocomplete: "current-password" });
  const nw = h("input", { class: "input", type: "password", autocomplete: "new-password" });
  const err = h("p", { class: "err" });
  modal("Change password", h("div", null,
    h("label", { class: "field" }, h("span", null, "Current password"), cur),
    h("label", { class: "field" }, h("span", null, "New password (8+ characters)"), nw), err), close => [
    h("button", { class: "btn", onclick: close }, "Cancel"),
    h("button", { class: "btn primary", onclick: async () => {
      try { await api("POST", "/api/password", { current: cur.value, new: nw.value }); close(); toast("Password changed. Other devices will need to sign in again."); }
      catch (e) { err.textContent = e.message; }
    } }, "Change"),
  ]);
}

boot();
})();

"use strict";

const main = document.getElementById("main");
let state = null, shown = "", ticks = null, vault = null, pasting = false, choice = "tools", chosenBackup = "";

// el makes one element. Text always goes in as text.
function el(name, more = {}, ...inside) {
  const e = document.createElement(name);
  for (const [k, v] of Object.entries(more)) {
    if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (k in e && k !== "list") e[k] = v;
    else e.setAttribute(k, v);
  }
  e.append(...inside.flat().filter(x => x !== null && x !== undefined && x !== false && x !== ""));
  return e;
}
const button = (text, onclick, cls = "") => el("button", { type: "button", className: cls, onclick }, text);
const count = (n, one, many) => `${n} ${n === 1 ? one : many}`;

async function ask(path, body) {
  let r;
  try {
    r = await fetch("/api/" + path, { method: body === undefined ? "GET" : "POST", headers: { "X-Installer": "1" }, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    gone();
    throw new Error("closed");
  }
  const v = await r.json();
  if (!r.ok) throw new Error(v.Error);
  return v;
}

async function act(path, body = {}) {
  try {
    await ask(path, body);
    await refresh();
  } catch (e) {
    if (e.message !== "closed") { state = { ...state, Error: e.message }; shown = ""; draw(); }
  }
}
const open = what => act("open", { What: what });

function gone() {
  clearTimeout(timer);
  main.replaceChildren(el("h1", {}, "The installer was closed"), el("p", { className: "lead" }, "You can close this window. To go on, start the installer again. It knows where it stopped."));
}

let timer;
async function refresh() {
  clearTimeout(timer);
  state = await ask("state");
  draw();
  timer = setTimeout(() => refresh().catch(() => {}), state.Running ? 300 : 2000);
}

// draw changes the page only when something is different, so that nothing
// jumps while you read or type.
function draw() {
  const s = state;
  if (s.Running && shown === "running" && document.querySelector("progress")) return progress();
  const now = s.Running ? "running" : JSON.stringify(s);
  if (now === shown) return;
  shown = now;
  const at = document.activeElement?.id, top = scrollY;
  const view = s.Running ? running : s.Undone ? undone : s.Done ? done : s.Phase === "placing" || s.Phase === "undoing" ? halfway : s.Look ? undoing : first;
  const was = main.dataset.view;
  main.replaceChildren(...view().flat().filter(Boolean));
  main.dataset.view = view.name;
  if (was === view.name) { scrollTo(0, top); if (at) document.getElementById(at)?.focus(); }
  else scrollTo(0, 0);
  if (s.Running) progress();
}

function problem() {
  if (!state.Error) return null;
  return el("div", { className: "error", role: "alert" }, el("p", {}, state.Error),
    state.Files?.length > 5 ? files("All of them", state.Files) : null,
    state.Files?.length ? el("p", { className: "soft" }, "Close the program that has them open, and try again.") : null);
}

function files(title, list) {
  return el("details", {}, el("summary", {}, title), el("ul", { className: "files" }, list.slice(0, 500).map(f => el("li", {}, f)),
    list.length > 500 ? el("li", {}, `and ${list.length - 500} more`) : null));
}

function first() {
  const s = state, there = s.Upgrades.some(u => u.Installed);
  if (!ticks) ticks = new Set(s.Want?.length ? s.Want : s.Upgrades.filter(u => !u.Waits && !there).map(u => u.ID));
  if (vault === null) vault = s.Vault || s.Vaults?.[0] || "";
  const list = [...new Set([...(s.Vaults || []), vault].filter(Boolean))];
  const go = button("", () => act("install", { Vault: vault, Want: [...ticks] }));
  const label = () => {
    const n = s.Upgrades.filter(u => ticks.has(u.ID) && !u.Installed).length;
    go.textContent = n || !there ? `Back up and install ${n}` : "Check, and repair if needed";
    go.disabled = !n && !there;
  };
  const input = id => document.getElementById("t-" + id);
  const row = u => el("label", { className: "tick" + (u.Installed ? " there" : "") },
    el("input", { type: "checkbox", id: "t-" + u.ID, checked: u.Installed || ticks.has(u.ID), disabled: u.Installed,
      onchange: e => {
        e.target.checked ? ticks.add(u.ID) : ticks.delete(u.ID);
        for (const other of e.target.checked ? u.With || [] : []) { ticks.add(other); input(other).checked = true; }
        if (!e.target.checked) for (const v of s.Upgrades) if (v.With?.includes(u.ID) && !v.Installed) { ticks.delete(v.ID); input(v.ID).checked = false; }
        label();
      } }),
    el("span", {}, el("b", {}, u.Name, " ", el("em", {}, u.Installed ? "installed" : "")), el("span", {}, u.Does), el("small", {}, u.Needs)));
  label();
  return [
    el("h1", {}, "Second Brain installer"),
    el("p", { className: "lead" }, there ? "Tick what you want to add. Your vault is backed up again first." : "First it makes a full copy of your vault and checks the copy. Then it puts the tools you tick beside the vault. Nothing is written into the vault."),
    problem(),
    s.Stopped ? el("div", { className: "note" }, "Stopped. Nothing was changed.") : null,
    el("h2", {}, "Your vault"),
    there ? el("p", {}, s.Vault) : pasting || !list.length
      ? el("div", {}, el("input", { type: "text", id: "vault", value: vault, "aria-label": "Folder of your vault", placeholder: "C:\\Users\\...\\Second Brain", oninput: e => vault = e.target.value }),
        el("p", { className: "soft" }, "Open your vault's folder in the File Explorer, click the address bar, copy it and paste it here."))
      : el("div", {}, el("select", { id: "vault", "aria-label": "Your vault", onchange: e => vault = e.target.value }, list.map(v => el("option", { value: v, selected: v === vault }, v))),
        el("p", {}, button("It is another folder", () => { pasting = true; shown = ""; draw(); document.getElementById("vault").focus(); }, "link"))),
    el("h2", {}, "Tools"),
    s.Python ? null : el("div", { className: "note" }, "Thonny was not found on this computer. You can install now. The tools that need it get their shortcut when you start this installer again after installing Thonny."),
    el("div", { className: "ticks" }, s.Upgrades.map(row)),
    el("div", { className: "row" }, go, there ? button("Undo…", () => act("look"), "plain") : null, there ? button("Open the tools", () => open("tools"), "plain") : null),
    el("p", { className: "soft" }, `The tools go to ${s.Tools}, and the backups to ${s.Backups}. `, `Version ${s.Version}. This installer works offline and sends nothing.`),
  ];
}

function running() {
  const title = { install: "Installing", look: "Comparing your notes with the backup", undo: "Undoing" }[state.Job];
  return [el("h1", {}, title), el("p", { className: "lead", id: "what" }), el("progress", { max: 1, "aria-label": "Progress" }),
    el("p", { className: "soft" }, state.Job === "undo" ? "Please leave Obsidian closed until this is finished." : "You can keep working. With many pictures in the vault this can take a few minutes."),
    el("div", { className: "row" }, button("Stop", e => { e.target.disabled = true; act("stop"); }, "plain"))];
}

function progress() {
  const p = state.Progress, bar = document.querySelector("progress");
  document.getElementById("what").textContent = p.Text + (p.Total > 1 ? `: ${p.Done} of ${p.Total}` : "");
  if (p.Total > 1) bar.value = p.Done / p.Total; else bar.removeAttribute("value");
}

function halfway() {
  const undo = state.Phase === "undoing";
  return [el("h1", {}, undo ? "The undo is not finished" : "The install is not finished"), problem(),
    el("p", { className: "lead" }, undo
      ? (state.Undoing ? "Part of your vault is back and part is not. Your notes from before the undo are safe in a second backup. Close Obsidian and go on." : "Some tools are still there. Your vault was not touched.")
      : "Some tools are in place and some are not. Your vault was not changed, and its backup is complete."),
    el("div", { className: "row" }, button("Go on", () => act("go-on")), undo ? null : button("Undo…", () => act("look"), "plain"),
      undo && state.Undoing ? button("Show the backups", () => open("backups"), "plain") : null)];
}

function done() {
  const r = state.Done;
  return [el("h1", {}, r.Already ? "Everything is already there" : "Installed"),
    el("p", { className: "lead" }, r.Already ? "All files are in place, so nothing was changed." : "Your vault was copied and checked first, and nothing was written into it."),
    problem(),
    (r.Notes || []).map(n => el("div", { className: "note" }, n)),
    r.VaultChanges?.length ? el("div", { className: "note" }, el("p", {}, `While this ran, ${count(r.VaultChanges.length, "file", "files")} in your vault changed. That was you, Obsidian or a sync program, not the installer.`), files("Show", r.VaultChanges)) : null,
    state.Steps?.length ? el("h2", {}, "What only you can do") : null,
    state.Steps?.length ? el("ol", { className: "steps" }, state.Steps.map(t => el("li", {}, el("b", {}, t.Title), el("br"), t.Text, t.Open ? el("br") : null, t.Open ? button("Show the files", () => open(t.Open), "plain") : null))) : null,
    el("div", { className: "row" }, button("Open the tools", () => open("tools")), button("Open START HERE", () => open("start"), "plain"), button("Back", again, "plain")),
    el("p", { className: "soft" }, "There is a shortcut to the tools on your desktop. The same list is in START HERE.", r.Backup ? ` The backup: ${r.Backup}` : ""),
    el("p", { className: "soft" }, "You can close this window.")];
}

function again() { ticks = null; choice = "tools"; chosenBackup = ""; act("back"); }

function undoing() {
  const l = state.Look, changed = (l.Changed || []).length + (l.New || []).length + (l.Gone || []).length;
  const pick = (value, title, text) => el("label", { className: "tick" }, el("input", { type: "radio", name: "how", id: "how-" + value, checked: choice === value, onchange: () => { choice = value; shown = ""; draw(); } }),
    el("span", {}, el("b", {}, title), el("span", {}, text)));
  const back = choice === "vault" && l.Backup;
  return [el("h1", {}, "Undo"), problem(),
    el("p", { className: "lead" }, "The tools never changed your vault by being installed. So usually it is enough to take the tools away."),
    el("div", { className: "ticks" },
      pick("tools", "Take the tools away", "Your vault stays exactly as it is now, with everything you wrote."),
      l.Backup ? pick("vault", "Take the tools away and put the vault back", `Every note becomes what it was on ${l.Made}. What you wrote since then leaves the vault, but it is kept in a second backup.`)
        : el("p", { className: "note" }, "There is no usable backup, so the vault itself cannot be put back from here. It was not changed by the install.")),
    l.Backup ? el("div", {}, el("h2", {}, "Your vault since that backup"),
      changed ? el("p", {}, `${count(changed, "file is", "files are")} different. Putting the vault back would undo these:`) : el("p", {}, "No note is different."),
      l.Changed?.length ? files(`${l.Changed.length} changed`, l.Changed) : null,
      l.New?.length ? files(`${l.New.length} new`, l.New) : null,
      l.Gone?.length ? files(`${l.Gone.length} deleted or moved`, l.Gone) : null,
      l.AppFiles ? el("p", { className: "soft" }, `Also ${count(l.AppFiles, "file", "files")} of Obsidian's own settings and plugins.`) : null,
      l.Backups?.length > 1 ? el("p", {}, el("label", { for: "backup" }, "Another backup: "), el("select", { id: "backup", onchange: e => { chosenBackup = e.target.value; act("look", { Backup: chosenBackup }); } },
        l.Backups.map((b, i) => el("option", { value: b.File, selected: b.File === l.Backup }, b.Made + (i ? "" : ", before the first install"))))) : null) : null,
    l.Kept?.length ? el("div", {}, el("h2", {}, "These are yours and stay"), el("ul", { className: "files" }, l.Kept.map(k => el("li", {}, k)))) : null,
    back && state.Obsidian ? el("div", { className: "note" }, "Obsidian is open. Close it first, and pause any program that syncs the vault.") : null,
    el("div", { className: "row" }, el("button", { type: "button", id: "undo", disabled: !!(back && state.Obsidian), onclick: () => act("undo", { Restore: !!back, Backup: l.Backup, Code: l.Code }) }, back ? "Put the vault back" : "Take the tools away"),
      button("Back", again, "plain"))];
}

function undone() {
  const u = state.Undone;
  return [el("h1", {}, "Undone"),
    el("p", { className: "lead" }, u.Restored ? "The tools are gone, and your vault is as it was in the backup." : "The tools are gone. Your vault was not touched."),
    u.Before ? el("p", {}, "Your vault from just before the undo, with everything you wrote, is here: " + u.Before) : null,
    u.Late ? el("div", { className: "note" }, "Something was saved in the vault while the undo ran. It is kept here: " + u.Late) : null,
    u.Kept?.length ? el("div", {}, el("h2", {}, "These are yours and were left"), el("ul", { className: "files" }, u.Kept.map(k => el("li", {}, k)))) : null,
    el("p", {}, "If you uploaded skills in the Claude app, remove them there under Plugins, or Customize and Skills."),
    el("div", { className: "row" }, button("Show the backups", () => open("backups")), button("Back", again, "plain")),
    el("p", { className: "soft" }, `The backups stay until you delete them. The folder ${state.Tools} now holds only this installer and what is yours. You can delete it once this window is closed.`)];
}

fetch("/api/stay", { headers: { "X-Installer": "1" } }).then(r => r.body.getReader().read()).then(gone, gone);
refresh().catch(() => {});

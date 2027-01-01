// Walks through the page of the installer in Edge, in a made-up home folder, and takes pictures.
//   node check/page.mjs PROGRAM HOME FOLDER_WITH_PYTHON PICTURES
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { edge, sleep } from "./edge.mjs";

const [program, home, python, pictures] = process.argv.slice(2), port = 8791;
fs.mkdirSync(pictures, { recursive: true });
const run = spawn(program, ["-home", home, "-python", python, "-port", port, "-no-window"], { stdio: "inherit" });
process.on("exit", () => run.kill());
const { send, say, shot, open, close, wrong, asked } = await edge(200000);
let bad = 0;
const check = (ok, what) => { console.log((ok ? "ok    " : "WRONG ") + what); if (!ok) bad++; };
const until = async (e, what, limit = 90000) => { for (const end = Date.now() + limit; Date.now() < end; await sleep(50)) if (await say(e)) return; await shot(path.join(pictures, "0 failed.png")); console.log(await say("document.body.innerText")); throw new Error("never came: " + what); };
const heading = t => until(`document.querySelector("h1")?.textContent === ${JSON.stringify(t)}`, t);
const press = async t => { if (!await say(`(() => { const b = [...document.querySelectorAll("button")].find(b => b.textContent === ${JSON.stringify(t)} && !b.disabled); b?.click(); return !!b; })()`)) throw new Error("no button: " + t); };
const tick = id => say(`document.getElementById("${id}").click()`);
const on = id => say(`document.getElementById("${id}").checked`);
const size = (w, h) => send("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: false });
const picture = async name => {  // the whole page
  await size(1000, 800); await size(1000, Math.max(800, await say("document.documentElement.scrollHeight"))); await sleep(150);
  await shot(path.join(pictures, name + ".png")); await size(1000, 800);
};
const look = dark => send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: dark ? "dark" : "light" }] });
const wide = async what => { await size(420, 800); await sleep(100); check(await say("document.documentElement.scrollWidth <= innerWidth"), "no sideways scrolling in a narrow window: " + what); await size(1000, 800); };
const vault = path.join(home, "Documents", "Second Brain"), note = path.join(vault, "Ghi chú mới.md");
try {
  await sleep(1000); await look(false); await size(1000, 800);
  await open(`http://127.0.0.1:${port}/`);
  await heading("Second Brain installer"); await picture("1 first"); await look(true); await picture("1 first, dark"); await look(false); await wide("first");
  const label = () => say(`document.querySelector(".row button").textContent`);
  check(await label() === "Back up and install 9", "nine tools are ticked: " + await label());
  await tick("t-book"); check(await on("t-importer"), "the book brings the importer");
  await tick("t-importer"); check(!await on("t-book"), "without the importer there is no book");
  await press(await label());
  await until(`!!document.querySelector("progress")`, "the progress"); await picture("2 running");
  await heading("Installed"); await picture("3 installed"); await wide("installed");
  await press("Back"); await heading("Second Brain installer"); await picture("4 again");
  check(await label() === "Check, and repair if needed", "the button the second time: " + await label());
  await press("Check, and repair if needed"); await heading("Everything is already there"); await picture("5 already there");
  await press("Back"); await heading("Second Brain installer");
  fs.writeFileSync(note, "written after the install\n");
  await press("Undo…"); await heading("Undo"); await picture("6 undo");
  await tick("how-vault"); await sleep(300); check(await on("how-vault"), "the other undo can be picked"); await picture("7 undo, with the vault");
  await say(`document.querySelectorAll("details").forEach(d => d.open = true)`); check((await say("document.body.innerText")).includes("Ghi chú mới.md"), "the new note is named before the undo");
  await wide("undo");
  await press("Put the vault back"); await heading("Undone"); await picture("8 undone");
  check(!fs.existsSync(note), "the vault is as it was");
  await press("Back"); await heading("Second Brain installer");
  await press(await label()); await until(`!!document.querySelector("progress")`, "the progress"); await press("Stop");
  await until(`!document.querySelector("progress")`, "the end after Stop"); console.log("after Stop: " + await say(`document.querySelector("h1").textContent`)); await picture("9 stopped");
  const errors = wrong.splice(0);
  check(!errors.length, "no error in the page " + errors.join(" / "));
  const strange = [...asked].filter(u => !u.startsWith(`http://127.0.0.1:${port}/`)); check(!strange.length, "nothing is asked from the internet " + strange);
  run.kill(); await heading("The installer was closed"); await picture("10 closed");
} catch (e) { check(false, e.message); }
await close();
console.log(bad ? bad + " wrong" : "the page is fine");
process.exit(bad ? 1 : 0);

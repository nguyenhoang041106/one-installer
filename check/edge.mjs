// Edge as it comes with Windows, driven without any package.
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

export const sleep = ms => new Promise(r => setTimeout(r, ms));
export async function edge(limit = 100000) {
  const program = process.env.EDGE || ["C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe", "C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe"].find(p => fs.existsSync(p));
  if (!program) { console.log("Edge was not found"); process.exit(1); }
  const own = fs.mkdtempSync(path.join(os.tmpdir(), "edge-")), wrong = [], asked = new Set();
const run = spawn(program, ["--headless=new", "--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync", "--mute-audio", "--window-size=1360,860",
  "--remote-debugging-port=0", "--user-data-dir=" + own, ...(process.env.EDGE_MORE || "").split(" ").filter(Boolean), "about:blank"], { stdio: "ignore" });
setTimeout(() => { console.log("too slow"); run.kill(); process.exit(1); }, limit).unref();
let port;
for (let i = 0; i < 200 && !port; i++) { try { port = fs.readFileSync(path.join(own, "DevToolsActivePort"), "utf8").split("\n")[0]; } catch { await sleep(100); } }
const tab = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find(t => t.type === "page");
const socket = new WebSocket(tab.webSocketDebuggerUrl);
await new Promise(r => socket.onopen = r);
let last = 0; const waiting = new Map();
socket.onmessage = m => {
  const d = JSON.parse(m.data), p = d.params;
  if (d.id) { waiting.get(d.id)?.(d.result ?? d); waiting.delete(d.id); }
  else if (d.method === "Runtime.exceptionThrown") wrong.push("error: " + (p.exceptionDetails.exception?.description || p.exceptionDetails.text).slice(0, 400));
  else if (d.method === "Runtime.consoleAPICalled" && p.type === "error") wrong.push("console: " + p.args.map(a => a.value ?? a.description).join(" ").slice(0, 300));
  else if (d.method === "Log.entryAdded" && p.entry.level === "error") wrong.push("log: " + p.entry.text.slice(0, 200) + " " + (p.entry.url || "").slice(0, 100));
  else if (d.method === "Network.requestWillBeSent" && /^(https?|wss?):/.test(p.request.url)) asked.add(p.request.url);
  else if (d.method === "Page.javascriptDialogOpening") send("Page.handleJavaScriptDialog", { accept: true });
};
const send = (method, params = {}) => new Promise(r => { waiting.set(++last, r); socket.send(JSON.stringify({ id: last, method, params })); });
const say = async e => { const r = await send("Runtime.evaluate", { expression: e, returnByValue: true, awaitPromise: true }); return r.result?.value; };
const shot = async to => fs.writeFileSync(to, Buffer.from((await send("Page.captureScreenshot", { format: "png" })).data, "base64"));
  for (const d of ["Runtime", "Log", "Network", "Page"]) await send(d + ".enable");
  await send("Browser.setDownloadBehavior", { behavior: "deny" });
  const open = async url => { await send("Page.navigate", { url }); };
  const close = async () => { socket.close(); run.kill(); await sleep(500); try { fs.rmSync(own, { recursive: true, force: true }); } catch { } };
  return { send, say, shot, open, close, wrong, asked };
}

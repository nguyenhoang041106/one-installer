"""Checks of the finished program on a Windows machine that is thrown away afterwards.

    python check/run.py lab|page|real "path of Second Brain installer.exe"

lab    installs and undoes everything in the vault test lab
page   walks through the page in Edge and takes pictures (needs Node)
real   starts the program as a person would, in the real Documents folder and with the real Thonny.
       Only for a test machine: it writes into your Documents folder and your desktop.
"""
import csv
import glob
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.request
import zipfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WORK = os.path.join(os.environ.get("RUNNER_TEMP") or tempfile.gettempdir(), f"Thư mục thử {os.getpid()}")
PICTURES = os.path.join(ROOT, "pictures")
PY = sys.executable
NL = chr(10)
bad = []


def check(ok, what, more=""):
    print(("ok    " if ok else "WRONG ") + what + ("" if ok or not more else NL + str(more)[:4000]), flush=True)
    if not ok:
        bad.append(what)
    return ok


def unzip(name, to):
    os.makedirs(to, exist_ok=True)
    zipfile.ZipFile(glob.glob(os.path.join(ROOT, "payload", name))[0]).extractall(to)
    return to


def lab():
    at = glob.glob(os.path.join(unzip("vault-test-lab-*.zip", os.path.join(WORK, "lab")), "*", "vault_test_lab.py"))
    return at[0] if at else glob.glob(os.path.join(WORK, "lab", "*.py"))[0]


def shell(script, **env):
    r = subprocess.run(["powershell", "-NoProfile", "-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8; $ErrorActionPreference='Stop'; " + script],
                       env={**os.environ, **env}, capture_output=True, timeout=120)
    if r.returncode:
        print("powershell:", r.stderr.decode("utf-8", "replace")[-800:], flush=True)
    return r.stdout.decode("utf-8", "replace")


def screen(name):
    os.makedirs(PICTURES, exist_ok=True)
    shell("Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[Windows.Forms.SystemInformation]::VirtualScreen; $i=New-Object Drawing.Bitmap $b.Width,$b.Height; "
          "$g=[Drawing.Graphics]::FromImage($i); $g.CopyFromScreen($b.Left,$b.Top,0,0,$i.Size); $i.Save($env:TO)", TO=os.path.join(PICTURES, name + ".png"))


def paper(page, name):
    """A picture of a whole page, as Edge shows it."""
    os.makedirs(PICTURES, exist_ok=True)
    edge = os.path.join(os.environ["ProgramFiles(x86)"], "Microsoft", "Edge", "Application", "msedge.exe")
    subprocess.run([edge, "--headless", "--user-data-dir=" + os.path.join(WORK, "edge"), "--window-size=1000,2100", "--screenshot=" + os.path.join(PICTURES, name + ".png"), "file:///" + page.replace(os.sep, "/").replace(" ", "%20")], capture_output=True, timeout=60)


def lab_trial(program):
    here = lab()
    for name, want in (("all", "all"), ("some", "centre,guard,desk")):
        t = os.path.join(WORK, "trial " + name)
        for undo in ("tools", "vault") if name == "all" else ("tools",):
            # the undo with the vault takes back what was written later, which is what it says; undo_test.go checks that it is kept
            only = ["--only", "once", "undo", "odd", "stopped"] if undo == "vault" else [] if name == "all" else ["--only", "once", "twice", "undo-later", "odd"]
            r = subprocess.run([PY, here, "try", t + undo, "--rules", os.path.join(ROOT, "upgrade-rules.json"), *only,
                                "--run", f'"{program}" -home "{{work}}/Nguyễn Hoàng" -vault "{{vault}}" -install {want}',
                                "--undo", f'"{program}" -home "{{work}}/Nguyễn Hoàng" -vault "{{vault}}" -undo {undo}'], capture_output=True, timeout=800, cwd=WORK)
            said = (r.stdout + r.stderr).decode("utf-8", "replace")
            check(r.returncode in (0, 1) and "No damage" in said or r.returncode == 0, f"vault test lab, {name}, undo {undo}: code {r.returncode}", said)
            print(said[said.find("LOOK AT"):] if r.returncode else "", flush=True)


def page(program):
    home = os.path.join(WORK, "Nguyễn Hoàng")
    os.makedirs(os.path.join(home, "Documents"))
    os.makedirs(os.path.join(home, "Desktop"))
    subprocess.run([PY, lab(), "make", os.path.join(WORK, "made")], check=True, stdout=subprocess.DEVNULL)
    shutil.copytree(os.path.join(WORK, "made", "Made-up vault"), os.path.join(home, "Documents", "Second Brain"))
    r = subprocess.run(["node", os.path.join(ROOT, "check", "page.mjs"), program, home, os.path.dirname(PY), PICTURES], timeout=280)
    check(r.returncode == 0, "the walk through the page")


def processes(name):
    rows = shell("Get-CimInstance Win32_Process -Filter \"Name='$env:N'\" | Select-Object ProcessId,CommandLine,@{n='Title';e={(Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue).MainWindowTitle}} | ConvertTo-Csv -NoTypeInformation", N=name)
    return list(csv.DictReader(rows.splitlines()))


def kill(pid):
    subprocess.run(["taskkill", "/F", "/T", "/PID", str(pid)], capture_output=True)


def until(what, limit=60):
    end = time.monotonic() + limit
    while time.monotonic() < end:
        if r := what():
            return r
        time.sleep(0.3)
    return None


def start(program):
    """Starts the program as a double-click does, and returns the address of its page."""
    old = {p["ProcessId"] for p in processes("msedge.exe")}
    subprocess.Popen(["cmd", "/c", "start", "", program], cwd=os.path.dirname(program))
    found = until(lambda: [p for p in processes("msedge.exe") if p["ProcessId"] not in old and "--app=http://127.0.0.1:" in (p["CommandLine"] or "")], 40)
    if not check(bool(found), "a window opens by itself"):
        screen("no window")
        return "", ""
    return found[0]["CommandLine"].split("--app=")[1].split('"')[0].split(" ")[0], found[0]["ProcessId"]


def ask(address, path, body=None):
    r = urllib.request.Request(address + "api/" + path, headers={"X-Installer": "1"}, data=None if body is None else json.dumps(body).encode())
    try:
        return json.load(urllib.request.urlopen(r, timeout=60))
    except urllib.error.HTTPError as e:
        return json.load(e)


def finished(address):
    return until(lambda: (lambda s: not s["Running"] and s)(ask(address, "state")), 240)


def tree(folder):
    import hashlib
    return {os.path.relpath(os.path.join(d, f), folder): hashlib.sha256(open(os.path.join(d, f), "rb").read()).hexdigest() for d, _, fs in os.walk(folder) for f in fs}


def links(folder):
    rows = shell("$s=New-Object -ComObject WScript.Shell; Get-ChildItem -LiteralPath $env:F -Filter *.lnk | ForEach-Object { $l=(New-Object -ComObject Shell.Application).NameSpace($env:F).ParseName($_.Name).GetLink; "
                 "[pscustomobject]@{Name=$_.Name;Target=$l.Path;Arguments=$l.Arguments;Folder=$l.WorkingDirectory} } | ConvertTo-Csv -NoTypeInformation", F=folder)
    return list(csv.DictReader(rows.splitlines()))


def real(program):
    subprocess.run(["reg", "add", r"HKLM\SOFTWARE\Policies\Microsoft\Edge", "/v", "HideFirstRunExperience", "/t", "REG_DWORD", "/d", "1", "/f"], check=True, capture_output=True)  # no welcome of Edge over the pictures
    documents, desktop = [x.strip() for x in shell("[Environment]::GetFolderPath('MyDocuments'); [Environment]::GetFolderPath('Desktop')").split(NL)[:2]]
    vault, tools = os.path.join(documents, "Second Brain"), os.path.join(documents, "Second Brain tools")
    print("documents:", documents, "desktop:", desktop)
    subprocess.run([PY, lab(), "make", os.path.join(WORK, "made")], check=True, stdout=subprocess.DEVNULL)
    shutil.copytree(os.path.join(WORK, "made", "Made-up vault"), vault)
    outside = os.path.join(WORK, "Ở ngoài")
    os.makedirs(outside)
    open(os.path.join(outside, "secret.md"), "w").write("outside")
    subprocess.run(["cmd", "/c", "mklink", "/J", os.path.join(vault, "junction"), outside], check=True, capture_output=True)
    os.makedirs(os.path.join(os.environ["APPDATA"], "obsidian"), exist_ok=True)
    json.dump({"vaults": {"abc": {"path": vault, "ts": 1, "open": True}}}, open(os.path.join(os.environ["APPDATA"], "obsidian", "obsidian.json"), "w"))
    before = tree(vault)

    zipped = os.path.join(WORK, "Tải về", "Second Brain installer 1.0.0.zip")  # as it comes from the download
    os.makedirs(os.path.dirname(zipped))
    sys.path.insert(0, ROOT)
    from pack import pack
    check(pack(program, os.path.dirname(zipped)) == zipped, "the ZIP is packed as for the download")
    shell("Expand-Archive -LiteralPath $env:A -DestinationPath $env:B", A=zipped, B=zipped[:-4])
    program = glob.glob(os.path.join(glob.escape(zipped[:-4]), "*", "*.exe"))[0]

    address, edge = start(program)
    if not address:
        return
    time.sleep(3)
    screen("real 1 first window")
    s = ask(address, "state")
    check(s["Vaults"] == [vault], "the vault is found", s["Vaults"])
    check(bool(s["Python"]), "a Python is found: " + s["Python"])
    ask(address, "install", {"Vault": vault, "Want": [u["ID"] for u in s["Upgrades"]]})
    s = finished(address)
    check(s.get("Done") and not s.get("Error"), "everything is installed", json.dumps(s, ensure_ascii=False)[:3000])
    print("notes:", (s.get("Done") or {}).get("Notes"), flush=True)
    time.sleep(2)
    screen("real 2 installed")
    check(tree(vault) == before, "the vault is as it was")
    backup = (s.get("Done") or {}).get("Backup")
    check(backup and not any("secret" in n for n in zipfile.ZipFile(backup).namelist()), "the backup does not follow the junction")

    paper(os.path.join(tools, "START HERE.html"), "page START HERE")
    paper(os.path.join(os.path.dirname(program), "Guide.html"), "page Guide")
    found = links(tools)
    print(NL.join(f"  {x['Name']}: {x['Target']} {x['Arguments']}" for x in found), flush=True)
    check(len(found) >= 9, f"{len(found)} shortcuts")
    check(all("\\Thonny\\" in x["Target"] for x in found if x["Target"].endswith("pythonw.exe")), "the Python in them is the one inside Thonny")
    for x in found + links(desktop):
        if x["Name"].startswith("Second Brain tools") or x in found:
            check(os.path.exists(x["Target"]) and all(os.path.exists(a) for a in x["Arguments"].split('"')[1::2]), f"{x['Name']} points to something that is there", x)
    check(any(x["Name"] == "Second Brain tools.lnk" for x in links(desktop)), "a shortcut on the desktop")

    for x in found:  # open each one as a double-click does
        if not x["Target"].lower().endswith("pythonw.exe"):
            continue
        old = {p["ProcessId"] for p in processes("pythonw.exe")}
        pages = {p["Title"] for p in processes("msedge.exe")}
        os.startfile(os.path.join(tools, x["Name"]))  # some open a window of their own, others a page in the browser
        seen = until(lambda: [p for p in processes("pythonw.exe") if p["ProcessId"] not in old and p["Title"]] or [p for p in processes("msedge.exe") if p["Title"] not in pages and "Untitled" not in p["Title"] and "New tab" not in p["Title"]], 30)
        time.sleep(2)
        screen("tool " + x["Name"][:-4])
        check(bool(seen), f"{x['Name']} opens: " + (seen[0]["Title"] if seen else ""), processes("pythonw.exe") + processes("msedge.exe"))
        for p in processes("pythonw.exe"):
            if p["ProcessId"] not in old:
                kill(p["ProcessId"])
    importer = [x for x in found if x["Target"].lower().endswith("lifearchiveimporter.exe")]
    if check(bool(importer), "the importer has a shortcut"):
        os.startfile(os.path.join(tools, importer[0]["Name"]))
        check(bool(until(lambda: processes("LifeArchiveImporter.exe"), 20)), "the importer starts")
        time.sleep(4)
        screen("tool importer")
        for p in processes("LifeArchiveImporter.exe"):
            kill(p["ProcessId"])
    check(tree(vault) == before, "the vault is as it was after every tool was opened")

    kill(edge)
    check(bool(until(lambda: not processes("Second Brain installer.exe"), 40)), "the program ends after its window is closed")
    kept = os.path.join(tools, "Programs", "Parts brain", "my own file.txt")
    open(kept, "w").write("mine")
    again = os.path.join(tools, "Add tools or undo.lnk")
    address, edge = start(again)
    if not address:
        return
    held = open(os.path.join(tools, "Programs", "Command centre", "command_centre.py"), "rb")
    import msvcrt  # noqa: F401 (only Windows has it)
    lock = subprocess.Popen(["powershell", "-NoProfile", "-Command", "$f=[IO.File]::Open($env:F,'Open','Read','None'); 'held'; [Console]::In.ReadLine()"], env={**os.environ, "F": os.path.join(tools, "START HERE.html")}, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    held.close()
    lock.stdout.readline()
    ask(address, "undo", {"Restore": False})
    s = finished(address)
    check("START HERE.html" in json.dumps(s, ensure_ascii=False) and s.get("Error"), "a file that another program holds open is named: " + str(s.get("Error")), s)
    time.sleep(2)
    screen("real 3 file in use")
    lock.communicate(b"\n")
    ask(address, "go-on", {}) if s["Phase"] == "undoing" else ask(address, "undo", {"Restore": False})
    s = finished(address)
    check(bool(s.get("Undone")), "the tools are taken away", s)
    time.sleep(2)
    screen("real 4 undone")
    left = sorted(os.path.relpath(os.path.join(d, f), tools) for d, _, fs in os.walk(tools) for f in fs)
    print("left:", left)
    check(os.path.exists(kept) and not any(x.endswith((".lnk", ".py", ".html")) for x in left), "only his file and the installer stay", left)
    check(not any(x["Name"].startswith("Second Brain tools") for x in links(desktop)), "the shortcut on the desktop is gone")
    check(tree(vault) == before, "the vault is as it was after the undo")
    kill(edge)


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    os.makedirs(WORK, exist_ok=True)
    {"lab": lab_trial, "page": page, "real": real}[sys.argv[1]](os.path.abspath(sys.argv[2]))
    print(NL + (f"{len(bad)} wrong: " + "; ".join(bad) if bad else "everything is fine"))
    sys.exit(bool(bad))

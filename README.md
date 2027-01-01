# Second Brain installer

One Windows program that adds twelve finished tools to an Obsidian vault and can take all of them back.

- It copies the whole vault into a ZIP first and compares every file in the copy with the original.
- It puts the ticked tools in `Documents\Second Brain tools`. It writes nothing into the vault.
- It can be stopped at any moment and then go on, or undo.
- Undo takes the tools away. If you choose so, it also puts the vault back as it was, after it has listed what you wrote since and kept it in a second backup.
- It works offline and sends nothing.

The tools themselves are in `payload/` as they were released.

## Build and test

Needs Go 1.27, nothing else.

    sh build.sh                    builds "Second Brain installer.exe"
    python3 pack.py EXE FOLDER     packs the ZIP for the download
    sh test.sh                     runs the tests in six groups side by side
    python check/run.py lab EXE    installs and undoes everything in the vault test lab
    python check/run.py page EXE   walks through the page in Edge (Windows, Node)
    python check/run.py real EXE   starts it like a person; only for a test machine

The workflow `windows.yml` runs all of this on a Windows machine of GitHub.

## Where things are

| File | What it does |
|---|---|
| `backup.go` | the copy of the vault, its check, and reading it back |
| `catalog.go` | the list of tools, what each one needs, and the files it brings |
| `app.go` | the install, its record, and going on after a stop |
| `undo.go` | comparing the vault with a backup, and the undo |
| `server.go`, `web/` | the page |
| `system_windows.go` | folders, shortcuts, Thonny and windows |

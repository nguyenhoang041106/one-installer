# STATUS: one installer

- Date: 1 January 2027
- Second Brain installer 1.0.0, file `Second Brain installer 1.0.0.zip`. Finished
- Repository: https://github.com/nguyenhoang041106/one-installer (private)

## What works

- Full backup that is read back and compared, tick list with twelve tools, one undo with or without the vault.
- It writes nothing into the vault. Tools, backups and the desk get their own folders in Documents.
- A stopped run goes on or is undone. Files in use are named. His own changes and files stay.

## Tested, on made-up vaults only

- On GitHub's Windows machine and on Linux: single tools, mixed choices and all twelve, install twice, install then undo, both ways of undo.
- A stop at 31 points of an install and as many of an undo, spread over about 1,000 steps each: every one could go on, and every install could also be undone.
- Notes that change during and after the install, a file held open by another program, Vietnamese names, spaces, long paths, a folder link that leads outside the vault.
- A rare crash while making a shortcut was found in these runs and fixed. Its test failed before the fix and passes now.
- The vault test lab, in its hard situations: no damage.
- On Windows also as a person does it: ZIP extracted by Windows, started by double-click, the window in Edge, Python found inside Thonny 5.0.1, the seven tools that are programs opened from their shortcuts, undo with a file in use.

## Not tested

- His laptop, his real vault, OneDrive folders on a real account, an open Obsidian beside it, and the upload of the two skills in the Claude app.
- Windows 11 with Smart App Control on. It could block an unsigned program without offering "Run anyway".
- The tools with his real data. Each tool's own STATUS or RESULT file says more.

## Choices that affect other upgrades

- `upgrade-rules.json` has empty lists: the installer may change nothing in a vault.
- Settings that the tools would ask for at their first start (the path of the vault, where the freshness report and the money summary are) are filled in.
- The simulator, the importer and the book are not ticked at first.
- A newer installer replaces only files that it brought itself.

## Next step

- Hoàng installs after his exams. The steps are in `Guide.html` in the ZIP.

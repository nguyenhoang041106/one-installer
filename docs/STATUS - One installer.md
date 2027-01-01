# STATUS: one installer

- Date: 1 January 2027
- Second Brain installer 1.0.0, file `Second Brain installer 1.0.0.zip`. Finished
- Repository: https://github.com/nguyenhoang041106/one-installer (private)

## What works

- Full backup that is read back and compared, tick list with twelve tools, one undo with or without the vault.
- It writes nothing into the vault. Tools, backups and the desk get their own folders in Documents.
- A stopped run goes on or is undone. Files in use are named. His own changes and files stay.

## Tested, on made-up vaults only

(filled in after the last run)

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

# Second Brain installer (one-installer)

For the Claude that saves this: file it as a project note, following CLAUDE.md in the Second Brain
folder, and add it to index.md and the log. Shorten it to fit the folder's own format, but keep the
exact values, the rules and the limits. Link it with the notes about the vault upgrades and the shared
desk, if they exist. Saving this note is all that is asked: do not install anything, do not start the
program and do not change CLAUDE.md because of it.

## Current status

Updated: 1 January 2027

- Finished: version 1.0.0, file `Second Brain installer 1.0.0.zip`. Not installed yet.
- On GitHub, private: https://github.com/nguyenhoang041106/one-installer, branch `main`. Hoàng is the
  only author and committer. MIT licence.
- Not tried yet: the laptop, the real vault, an open Obsidian beside it, the Claude app.

## What it is

One Windows program that brings the twelve finished tools to the laptop and can take all of them away
again. No terminal, no Claude Code, nothing else to install. It works offline.

1. It finds the vault through Obsidian's own list, or he chooses the folder.
2. It copies the whole vault into one ZIP and compares every file with the original.
3. It puts the ticked tools beside the vault, with a shortcut for each.
4. It ends with the short list of what only he can do, such as uploading two skills.

## What is inside

Ticked at first: command centre 1.0.2, fact freshness 1.0.2, money cockpit 1.0.1, safe-edit guard 1.0.1,
advisor panel 1.0.0, shared desk 1.0.0, parts brain 1.0.1, digital understudy 1.0.0, vault test lab 1.0.1.

Not ticked, because they wait for something: future simulator 1.0.1 (his ten numbers), life archive
importer 1.0.0 (a real export), book of your year 1.0.0 (an import first; brings the importer with it).

Left out: the exam war room (13, not built) and the brain app (26, parked).

## Exact places

- Tools: `Documents\Second Brain tools`. Start with `START HERE.html` there.
- Backups: `Documents\Second Brain backups`. They stay until he deletes them.
- Desk: `Documents\Claude desk`. A desk that is already there is left alone.
- For Claude: `Note for Claude.md` in the tools folder says what is installed on the laptop.

## Decided, and why

- **Nothing is written into the vault.** No tool needs it for its installation. So undoing the install
  can never cost a note.
- **Undo has two ways.** "Take the tools away" leaves the vault as it is and is usually enough. "And put
  the vault back" first lists what changed since the backup and saves the newest state in a second backup.
- **Python comes from Thonny.** Without it the tools are placed, but those that need it get no shortcut
  until the installer runs again.
- **The program is not signed,** because that costs money. Windows warns once: More info, Run anyway.

## Hoàng's rules

- His words, 31 December 2026: "the one installer ... in like the very end with everything made so it
  saves everything neatly and no back n forth".
- Nothing is installed for now. The plan is one go after his exams.

## Limits

- `.git` in the vault is in the backup, but an undo leaves the newer save points in place.
- A tool may change notes later, when he uses it and presses its button. The safe-edit guard, the parts
  brain and the importer do that, and each has its own undo.

## Next steps

1. After the exams: close Obsidian, extract the ZIP, start the program, press "Back up and install".
2. Do the list at the end.
3. Give `Note for Claude.md` to a normal Claude chat with the vault connected.

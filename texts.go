package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"net/url"
	"strings"
)

//go:embed assets/start-here.html
var startHere string

var startPage = template.Must(template.New("").Parse(startHere))

// Step is something that only he can do.
type Step struct {
	Title, Text string
	Open        string // what a button beside it opens; "" for none
}

// steps are what is left for him after the install.
func (a *App) steps() []Step {
	var out []Step
	var skills []string
	for _, u := range catalog {
		if _, ok := a.state.Installed[u.ID]; ok && u.skill != "" {
			skills = append(skills, u.skill)
		}
	}
	if len(skills) > 0 {
		out = append(out, Step{"Upload in the Claude app",
			"In the Claude app, open Plugins in the sidebar, then Add, then Upload plugin. Choose " + strings.Join(skills, ", then the same again for ") +
				". Do not extract a ZIP. In an older layout it is Customize, Skills, the + button, Upload a skill. Under Settings, Capabilities, code execution and file creation has to be on.", "skills"})
	}
	for _, u := range catalog {
		if _, ok := a.state.Installed[u.ID]; ok && u.step != "" {
			title, text, _ := strings.Cut(u.step, ": ")
			out = append(out, Step{title, strings.ToUpper(text[:1]) + text[1:], ""})
		}
	}
	return out
}

// texts are the files that the installer writes about what it did.
func (a *App) texts() map[string]string {
	type tool struct {
		Name, Version, Does, First, Folder, Guide string
		Shortcut                                  bool
	}
	var tools []tool
	var lines, off bytes.Buffer
	for _, u := range catalog {
		v, ok := a.state.Installed[u.ID]
		if !ok {
			fmt.Fprintf(&off, "- %s %s: %s\n", u.Name, u.Version, u.Does)
			continue
		}
		folder := (&url.URL{Path: u.folder() + "/"}).EscapedPath()
		t := tool{Name: u.Name, Version: v, Does: u.Does, First: u.first, Folder: folder, Shortcut: u.open != "" && (!u.python || a.python.Window != "")}
		if strings.HasSuffix(u.guide, ".html") { // a browser cannot show the others
			t.Guide = folder + (&url.URL{Path: u.guide}).EscapedPath()
		}
		tools = append(tools, t)
		fmt.Fprintf(&lines, "- %s %s: %s Guide: `Programs\\%s\\%s`\n", u.Name, v, u.Does, u.Name, strings.ReplaceAll(u.guide, "/", `\`))
	}
	var page bytes.Buffer
	first := ""
	if len(a.state.Backups) > 0 {
		first = a.state.Backups[0].File
	}
	if err := startPage.Execute(&page, map[string]any{"Version": version, "Vault": a.state.Vault, "Tools": tools, "Steps": a.steps(),
		"Backup": first, "Backups": a.backups, "Python": a.python.Window != ""}); err != nil {
		panic(err) // the page is part of the program, so a test finds this
	}
	note := fmt.Sprintf(noteText, version, a.state.Vault, a.tools, a.backups, first, lines.String())
	if _, ok := a.state.Installed["desk"]; ok {
		note += fmt.Sprintf("\nThe shared desk uses the folder `%s`.\n", a.desk())
	}
	if off.Len() > 0 {
		note += "\n## Not installed yet\n\n" + off.String()
	}
	return map[string]string{"tools/START HERE.html": page.String(), "tools/Note for Claude.md": note}
}

const noteText = `# Second Brain tools on this laptop

Written by the Second Brain installer %s. It writes this note new each time, so do not add to it here.

- Vault: ` + "`%s`" + `
- Tools: ` + "`%s`" + ` (outside the vault; nothing was written into the vault)
- Backups of the whole vault: ` + "`%s`" + `
- The vault before the first install: ` + "`%s`" + `
- To add a tool or undo everything: the shortcut "Add tools or undo" in the folder of the tools

## Installed

%s`

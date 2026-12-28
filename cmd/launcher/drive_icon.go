package main

import (
	"carryondrive/web"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Set a Finder custom icon only on the extracted, temporary bundle.
// Leave Chromium resources, identity and signature intact.
func applyDriveIcon(parent context.Context, exe string) bool {
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Base(app) != "Chromium.app" {
		return false
	}
	icon, err := web.Assets.ReadFile("dist/carryon.svg")
	path := filepath.Join(filepath.Dir(app), "carryon.svg")
	if err != nil || os.WriteFile(path, icon, 0600) != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	const script = `ObjC.import('AppKit')
 function run(args) {
 const icon=$.NSImage.alloc.initWithContentsOfFile(args[0])
 if (!icon.isValid || !$.NSWorkspace.sharedWorkspace.setIconForFileOptions(icon,args[1],0)) throw Error('icon')
 }`
	return exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script, path, app).Run() == nil
}

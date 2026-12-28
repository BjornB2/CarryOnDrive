package main

import (
	"fmt"
	"io"
	"os"

	"path/filepath"
)

// A portable distribution may live in any folder, including one named
// Launchers. Match the shipped entry points before trying the old layout.
func portableRoot(parent string) (string, error) {
	root := filepath.Join(parent, "CarryOnData")
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		if e := os.Mkdir(root, 0700); e != nil && !os.IsExist(e) {
			return "", fmt.Errorf("kan CarryOnData niet aanmaken. Plaats de starter in een beschrijfbare map (%w)", e)
		}
		info, err = os.Lstat(root)
	}
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("CarryOnData moet een toegankelijke map zijn naast de starter")
	}
	return root, nil
}

func nativeRoot(binary string) (string, error) {
	dir := filepath.Dir(binary)
	app := filepath.Dir(filepath.Dir(dir))
	launch := filepath.Dir(app)
	if filepath.Ext(app) == ".app" && filepath.Join(app, "Contents", "MacOS", "CarryOnServer") == binary {
		if filepath.Base(app) == "Start macOS.app" {
			return portableRoot(launch)
		}
		if filepath.Base(launch) == "Launchers" {
			return filepath.Dir(launch), nil
		}
	}
	return "", fmt.Errorf("open Start macOS.app naast CarryOnData of CarryOnDrive.app vanuit Launchers")
}

func launcherRoot(binary string, native bool) (string, error) {
	if native || filepath.Base(binary) == "CarryOnServer" {
		return nativeRoot(binary)
	}
	folder := filepath.Dir(binary)
	switch filepath.Base(binary) {
	case "Start macOS", "Start Windows.exe", "Start Linux x64", "Start Linux ARM64":
		return portableRoot(folder)
	}
	if filepath.Base(folder) == "Launchers" {
		return filepath.Dir(folder), nil
	}
	return "", fmt.Errorf("open de starter naast CarryOnData of vanuit Launchers")
}

func nativeSession(in io.Reader, out io.Writer, url string, offline bool, stop func()) error {
	mode := "ONLINE"
	if offline {
		mode = "OFFLINE"
	}
	if _, err := fmt.Fprintln(out, mode, url); err != nil {
		return err
	}
	go func() { _, _ = io.Copy(io.Discard, in); stop() }()
	return nil
}

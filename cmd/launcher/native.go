package main

import (
	"fmt"
	"io"
	"os"

	"path/filepath"
)

// A portable distribution may live in any folder, including one named
// Launchers. The executable name does not identify a portable data directory.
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
	if native || nativeBundleExecutable(binary) {
		return nativeRoot(binary)
	}
	folder := filepath.Dir(binary)
	switch filepath.Base(binary) {
	case "Start macOS", "Start Windows.exe", "Start Windows ARM64.exe", "Start Linux x64", "Start Linux ARM64":
		return portableRoot(folder)
	}
	if filepath.Base(folder) == "Launchers" {
		// These were the shipped names in the old layout, where Launchers
		// lives inside the data directory rather than beside CarryOnData.
		switch filepath.Base(binary) {
		case "CarryOnDrive", "CarryOnDrive.exe", "CarryOnDrive-linux-x64", "CarryOnDrive-linux-arm64":
			return filepath.Dir(folder), nil
		}
		// A renamed old launcher must still find its existing data. Do not
		// create a second library when the old Config is damaged/inaccessible.
		if _, err := os.Lstat(filepath.Join(filepath.Dir(folder), "Config")); !os.IsNotExist(err) {
			return filepath.Dir(folder), nil
		}
	}
	return portableRoot(folder)
}

// A standalone launcher can itself be renamed CarryOnServer. Only an actual
// .app/Contents/MacOS/CarryOnServer path uses the native bundle layout.
func nativeBundleExecutable(binary string) bool {
	dir := filepath.Dir(binary)
	contents := filepath.Dir(dir)
	return filepath.Base(binary) == "CarryOnServer" && filepath.Base(dir) == "MacOS" &&
		filepath.Base(contents) == "Contents" && filepath.Ext(filepath.Dir(contents)) == ".app"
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

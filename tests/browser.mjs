import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium } from "playwright-core";

// Use COD_TEST_CHROMIUM=/usr/bin/chromium on Linux without branded Chrome.
export function launchBrowser() {
  const executablePath = process.env.COD_TEST_CHROMIUM;
  return chromium.launch(executablePath ? { executablePath } : { channel: "chrome" });
}

let screenshots;
export function screenshotPath(name) {
  screenshots ??= mkdtempSync(join(tmpdir(), "carryon-screenshots-"));
  return join(screenshots, name);
}

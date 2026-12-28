export async function setupDutch(page) {
  await page.locator("h1").first().waitFor();
  if (await page.locator(".welcome").count()) {
    await page
      .getByRole("button", { name: "Nederlands verwijderen" })
      .waitFor();
    // Keep existing manual download tests offline during onboarding.
    const unavailable = (route) =>
      route.fulfill({ status: 503, body: "Offline" });
    const setup = /\/api\/wiki\/(reader|refresh|setup-catalogue)$/;
    await page.route(setup, unavailable);
    // Exercise the Dutch-only filter used in the Kiwix fixtures.
    await page.getByRole("button", { name: "Engels verwijderen" }).click();
    await page.getByRole("button", { name: "Volgende", exact: true }).click();
    for (let i = 0; i < 2; i++) {
      await page.getByRole("button", { name: "Volgende", exact: true }).click();
    }
    await page.locator(".model-choice input").first().check();
    await page.getByRole("button", { name: "Later instellen", exact: true }).click();
    await page.getByRole("button", { name: "Later instellen", exact: true }).click();
    await page.getByRole("button",{name:"Aan de slag"}).click();
    await page.locator(".setup-tips button").first().click();
    await verifyManage(page);
    await page.unroute(setup, unavailable);
  }
}
export async function verifyManage(page) {
  await page
    .locator('.wk-tabs button[aria-pressed="true"]')
    .filter({ hasText: "Losse content" })
    .waitFor();
  await page.getByTestId("tool-updates").waitFor();
  await page
    .locator(".wiki [role=status]")
    .waitFor({ state: "hidden", timeout: 220000 });
  await page.getByRole("button", { name: "CarryOnDrive voorpagina" }).click();
  await page.locator(".mode").waitFor();
}

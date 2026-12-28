import assert from "node:assert/strict";
export async function selection(page, width) {
  const click = (name) => page.getByText(name, { exact: true }).first().click();
  await click("Themapakketten");
  const country = page.getByLabel("Hoofdland");
  await country.waitFor();
  assert.equal(await country.inputValue(), "");
  await country.selectOption("NL");
  await page.getByText("Mijn buurt in Nederland").waitFor();
  await country.selectOption("BE");
  await page.getByText("Mijn gemeente in België").waitFor();
  await country.selectOption("JP");
  await page.getByText(/geen lokaal pakket/).waitFor();
  await page.getByText(/Wikipedia/).waitFor();
  await page.getByLabel("Interface language").selectOption("en");
  await page.getByText("Household contact plan").waitFor();
  assert.equal(await page.getByLabel("Main country").inputValue(), "JP");
  await page.getByLabel("Interface language").selectOption("nl");
  await country.selectOption("NL");
  await click("Voyager");
  await page.getByText(/Kaartstijl/).waitFor();
  await click("Maritime");
  await click("Voyager");
  await page
    .getByText(/Reisnotitie Europa/)
    .locator("..")
    .locator("input:not(:checked)")
    .waitFor();
  assert.equal(await page.getByText(/Kaartstijl/).count(), 1);
  assert.ok(await page.getByLabel(/Kaartproef/).isChecked());
  assert.equal(await page.locator("input[type=number]").count(), 0);
  assert.ok(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await page.screenshot({
    path: "out/selection-" + width + ".png",
    fullPage: true,
  });
  await click("Schijfstatus");
}

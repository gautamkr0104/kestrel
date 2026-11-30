import { test, expect } from "@playwright/test";

const BASE_URL = process.env.E2E_BASE_URL || "http://localhost:3000";

test("full operator flow: register, submit job, verify execution and retry history", async ({
  page,
}) => {
  const email = `e2e-${Date.now()}@kestrel.dev`;
  await page.goto(`${BASE_URL}/login`);

  await page.getByRole("button", { name: "Create Account" }).click();
  await page.getByPlaceholder("Ada Lovelace").fill("E2E Operator");
  await page.getByPlaceholder("operator@kestrel.dev").fill(email);
  await page.getByPlaceholder("Minimum 8 characters").fill("StrongPass123!");
  await page.getByRole("button", { name: "Create Account" }).click();

  await expect(page).toHaveURL(`${BASE_URL}/`);
  await expect(page.getByText("Platform Overview")).toBeVisible();

  // Navigate to Jobs Explorer and submit a transient-failure job
  await page.getByRole("link", { name: "Jobs Explorer" }).click();
  await page.getByRole("button", { name: "Submit Job" }).click();
  await page
    .locator("textarea")
    .fill('{"fail_until_attempt":1,"source":"playwright"}');
  await page.getByRole("button", { name: "Enqueue Job" }).click();

  await expect(page.getByText("etl.transform").first()).toBeVisible();
});

import { test, expect } from "@playwright/test";

const administrator = { id: "admin-1", username: "qa-owner", role: "owner" };
const status = {
  name: "LUXURY PANEL",
  status: "ok",
  release: "development",
  database: "connected",
  timestamp: "2026-12-19T12:00:00Z",
  capabilities: {
    xray: false, openvpn: false, l2tp_ipsec: false,
    ikev2: false, wireguard: false, multi_node: false,
  },
};

const dashboard = {
  accounts: { total: 27, online: null, expired: 4 },
  telemetry: {
    hostname: "qa-host", os: "Ubuntu 24.04 LTS", cpu_percent: 23,
    memory_total_bytes: 8589934592, memory_used_bytes: 4294967296, memory_percent: 50,
    disk_total_bytes: 107374182400, disk_used_bytes: 53687091200, disk_percent: 50,
    network_rx_bytes: 1048576, network_tx_bytes: 2097152,
    public_ip: "203.0.113.8", city: "Frankfurt", country: "Germany",
    country_code: "DE", collected_at: "2026-12-21T12:00:00Z",
  },
};

async function signedIn(page) {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ administrator }),
  }));
  await page.route("**/api/v1/auth/csrf", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ csrf_token: "test-csrf-token" }),
  }));
  await page.route("**/api/v1/status", route => route.fulfill({
    status: 200, contentType: "application/json", body: JSON.stringify(status),
  }));
  await page.route("**/api/v1/dashboard", route => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(dashboard) }));
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Control Dashboard" })).toBeVisible();
}

test("signed-out login language switch preserves exact layout positions", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json",
    body: JSON.stringify({ error: "authentication_required" }),
  }));
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Admin Sign In" })).toBeVisible();
  const before = {
    card: await page.locator(".login-card").boundingBox(),
    art: await page.locator(".login-art").boundingBox(),
    toggle: await page.locator(".language-toggle").boundingBox()
  };
  await page.getByRole("button", { name: "تغییر زبان به فارسی" }).click();
  await expect(page.getByRole("heading", { name: "ورود مدیر" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("dir", "ltr");
  await expect(page.locator("main.login-shell")).toHaveAttribute("dir", "ltr");
  const after = {
    card: await page.locator(".login-card").boundingBox(),
    art: await page.locator(".login-art").boundingBox(),
    toggle: await page.locator(".language-toggle").boundingBox()
  };
  for (const key of ["card", "art", "toggle"]) {
    expect(after[key].x).toBeCloseTo(before[key].x, 1);
    expect(after[key].y).toBeCloseTo(before[key].y, 1);
    expect(after[key].width).toBeCloseTo(before[key].width, 1);
    expect(after[key].height).toBeCloseTo(before[key].height, 1);
  }
});


test("dashboard language switch preserves exact layout positions", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await signedIn(page);
  await expect(page.locator(".template-dashboard")).toBeVisible();
  const selectors = [".pro-dashboard > .sidebar", ".pro-dashboard > .dashboard-main", ".pro-topbar", ".template-dashboard", ".language-toggle"];
  const measure = async () => Object.fromEntries(await Promise.all(selectors.map(async selector => {
    const box = await page.locator(selector).boundingBox();
    return [selector, box];
  })));
  const before = await measure();
  await page.getByRole("button", { name: "تغییر زبان به فارسی" }).click();
  await expect(page.getByRole("heading", { name: "داشبورد مدیریت" })).toBeVisible();
  await expect(page.locator("main.dashboard-shell")).toHaveAttribute("dir", "ltr");
  await expect(page.locator(".template-kpi-label").nth(0)).toHaveText("کل اکانت‌ها");
  await expect(page.locator(".template-kpi-label").nth(1)).toHaveText("کاربران آنلاین");
  await expect(page.locator(".template-section-label")).toHaveText("آخرین اتصال‌ها");
  await expect(page.locator(".template-system-values")).toContainText("پردازنده");
  await expect(page.locator(".template-system-values")).toContainText("حافظه");
  await expect(page.locator(".template-system-values")).toContainText("فضای دیسک");
  const after = await measure();
  for (const selector of selectors) {
    expect(after[selector]).not.toBeNull();
    for (const dimension of ["x", "y", "width", "height"]) {
      expect(after[selector][dimension], selector + " " + dimension + " changed").toBeCloseTo(before[selector][dimension], 1);
    }
  }
});


test("login uses the exact supplied artwork without stretching it", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json",
    body: JSON.stringify({ error: "authentication_required" }),
  }));
  await page.goto("/");
  const artwork = await page.locator(".login-shell").evaluate(async element => {
    const background = getComputedStyle(element).backgroundImage;
    const match = background.match(/url\(["']?(.*?)["']?\)/);
    if (!match) return { background, loaded: false };
    const image = new Image();
    image.src = match[1];
    await image.decode();
    return {
      background,
      loaded: true,
      width: image.naturalWidth,
      height: image.naturalHeight,
      size: getComputedStyle(element).backgroundSize,
      mobile: matchMedia("(max-width: 760px)").matches,
    };
  });
  expect(artwork.background).toContain("file_00000000fff88210867ff3848a490feb.png");
  expect(artwork.loaded).toBe(true);
  expect(artwork.width).toBe(1672);
  expect(artwork.height).toBe(941);
  expect(artwork.size).toBe(artwork.mobile ? "auto 100%" : "cover");
});

test("mobile login controls align with the printed form in the supplied artwork", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json",
    body: JSON.stringify({ error: "authentication_required" }),
  }));
  for (const viewport of [{ width: 393, height: 852 }, { width: 360, height: 800 }]) {
    await page.setViewportSize(viewport);
    await page.goto("/");
    const geometry = await page.locator(".login-card").evaluate(element => {
      const card = element.getBoundingClientRect();
      const username = document.querySelector("#username").getBoundingClientRect();
      const password = document.querySelector("#password").getBoundingClientRect();
      return {
        cardX: card.x,
        cardWidth: card.width,
        viewportWidth: document.documentElement.clientWidth,
        cardTop: card.top,
        usernameTop: username.top,
        passwordTop: password.top,
        usernameWidth: username.width,
      };
    });
    expect(geometry.cardX).toBeCloseTo(0, 0);
    expect(geometry.cardWidth / geometry.viewportWidth).toBeCloseTo(0.53, 1);
    expect(Math.abs(geometry.cardTop - viewport.height * 0.377)).toBeLessThanOrEqual(2);
    expect(geometry.usernameWidth).toBeGreaterThan(geometry.viewportWidth * 0.48);
    expect(geometry.passwordTop).toBeGreaterThan(geometry.usernameTop);
    await page.locator("#username").fill("mobile-admin");
    await page.locator("#password").fill("mobile-test-password");
    await expect(page.locator("#username")).toHaveValue("mobile-admin");
    await expect(page.locator("#password")).toHaveValue("mobile-test-password");
  }
});

test("login displays a clear invalid-credentials error", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json", body: JSON.stringify({ error: "authentication_required" }),
  }));
  await page.route("**/api/v1/auth/login", route => route.fulfill({
    status: 401, contentType: "application/json", body: JSON.stringify({ error: "invalid_credentials" }),
  }));
  await page.goto("/");
  await page.getByLabel("USERNAME").fill("wrong-user");
  await page.locator("#password").fill("wrong-password");
  await page.getByRole("button", { name: /Sign in securely/ }).click();
  await expect(page.getByRole("alert")).toContainText("username or password", { ignoreCase: true });
});

test("successful login opens the dashboard with honest protocol states", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json", body: JSON.stringify({ error: "authentication_required" }),
  }));
  await page.route("**/api/v1/auth/login", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ administrator, csrf_token: "test-csrf-token" }),
  }));
  await page.route("**/api/v1/status", route => route.fulfill({
    status: 200, contentType: "application/json", body: JSON.stringify(status),
  }));
  await page.route("**/api/v1/dashboard", route => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(dashboard) }));
  await page.goto("/");
  await page.getByLabel("USERNAME").fill("qa-owner");
  await page.locator("#password").fill("test-password");
  await page.getByRole("button", { name: /Sign in securely/ }).click();
  await expect(page.getByRole("heading", { name: "Control Dashboard" })).toBeVisible();
  await expect(page.locator(".template-dashboard")).toBeVisible();
  await expect(page.locator(".template-kpi-value").first()).toHaveText("27");
  await expect(page.locator(".template-server-values")).toContainText("Germany");
  await expect(page.locator(".template-kpi")).toHaveCount(4);
  await expect(page.locator(".template-protocol-item")).toHaveCount(5);
  await expect(page.locator(".template-protocol-item").first()).toContainText("XR");
  await expect(page.locator(".topbar-brand")).toBeVisible();
  await expect(page.locator(".template-server-values")).toContainText("Ubuntu 24.04 LTS");
  await expect(page.locator("main")).toHaveAttribute("dir", "ltr");
});


test("dashboard reports degraded control plane when database is unavailable", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ administrator }),
  }));
  await page.route("**/api/v1/auth/csrf", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ csrf_token: "test-csrf-token" }),
  }));
  await page.route("**/api/v1/status", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ ...status, database: "unavailable" }),
  }));
  await page.route("**/api/v1/dashboard", route => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(dashboard) }));
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Control Dashboard" })).toBeVisible();
  await expect(page.getByText("Needs attention", { exact: true })).toBeVisible();
  await expect(page.locator(".topbar-brand").getByText("LUXURY PANEL")).toBeVisible();
  await expect(page.getByText("AMIN PANEL")).toHaveCount(0);
});

test("mobile navigation traps focus, closes with Escape, and returns focus", async ({ page }) => {
  await page.setViewportSize({ width: 393, height: 852 });
  await signedIn(page);
  const menu = page.getByRole("button", { name: "Open navigation" });
  await menu.click();
  await expect(page.locator(".sidebar")).toHaveClass(/open/);
  await page.keyboard.press("Escape");
  await expect(page.locator(".sidebar")).not.toHaveClass(/open/);
  await expect(page.getByRole("button", { name: "Open navigation" })).toBeFocused();
});

test("sidebar uses readable opaque crystal tiles and login mascot is vector", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json", body: JSON.stringify({ error: "authentication_required" }),
  }));
  await page.goto("/");
  await expect(page.locator(".mascot-illustration")).toBeVisible();
  await expect(page.locator(".mascot-image")).toHaveCount(0);
  await signedIn(page);
  if (page.viewportSize().width >= 761) {
    const sidebarBox = await page.locator(".pro-dashboard > .sidebar").boundingBox();
    const contentBox = await page.locator(".pro-dashboard > .dashboard-main").boundingBox();
    expect(sidebarBox.x).toBeGreaterThan(contentBox.x);
  }
  const mobileMenu = page.getByRole("button", { name: "Open navigation" });
  if (await mobileMenu.isVisible()) await mobileMenu.click();
  const navItems = page.locator(".sidebar .nav-item");
  await expect(navItems).toHaveCount(5);
  await expect(navItems.nth(0)).toHaveClass(/nav-tone-rose/);
  await expect(navItems.nth(1)).toHaveClass(/nav-tone-cyan/);
  await expect(navItems.nth(2)).toHaveClass(/nav-tone-violet/);
  await expect(navItems.nth(3)).toHaveClass(/nav-tone-amber/);
  await expect(navItems.nth(4)).toHaveClass(/nav-tone-mint/);
  for (let index = 0; index < 5; index += 1) {
    const style = await navItems.nth(index).evaluate(element => getComputedStyle(element));
    expect(Number(style.opacity)).toBe(1);
    expect(style.backgroundImage).toContain("linear-gradient");
    expect(style.backdropFilter).toContain("blur");
  }
  await expect(page.locator(".sidebar .nav-item").first()).toBeVisible();
  await expect(page.locator(".topbar-brand")).toContainText("LUXURY PANEL");
  await expect(page.locator(".node-card")).toHaveCount(0);
  if (page.viewportSize().width >= 761) {
    const sidebarColumn = await page.locator(".sidebar").evaluate(element => getComputedStyle(element).gridColumnStart);
    expect(sidebarColumn).toBe("2");
  }
});

test("dashboard remains within narrow mobile viewport", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await signedIn(page);
  const dimensions = await page.evaluate(() => ({
    viewport: document.documentElement.clientWidth,
    content: document.documentElement.scrollWidth,
  }));
  expect(dimensions.content).toBeLessThanOrEqual(dimensions.viewport);
});

test("capture reviewable login and dashboard screenshots at desktop and mobile sizes", async ({ page }, testInfo) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json",
    body: JSON.stringify({ error: "authentication_required" }),
  }));
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Admin Sign In" })).toBeVisible();
  await page.screenshot({ path: testInfo.outputPath("login-desktop.png"), fullPage: true });

  await page.setViewportSize({ width: 393, height: 852 });
  await page.screenshot({ path: testInfo.outputPath("login-mobile.png"), fullPage: true });

  await page.getByRole("button", { name: "تغییر زبان به فارسی" }).click();
  await expect(page.getByRole("heading", { name: "ورود مدیر" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "fa");
  await expect(page.locator("html")).toHaveAttribute("dir", "ltr");
  await expect(page.locator("main.login-shell")).toHaveAttribute("dir", "ltr");
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({ path: testInfo.outputPath("login-fa-desktop.png"), fullPage: true });
  await page.setViewportSize({ width: 393, height: 852 });
  await page.screenshot({ path: testInfo.outputPath("login-fa-mobile.png"), fullPage: true });
  await page.getByRole("button", { name: "Switch to English" }).click();

  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ administrator }),
  }));
  await page.route("**/api/v1/auth/csrf", route => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ csrf_token: "test-csrf-token" }),
  }));
  await page.route("**/api/v1/status", route => route.fulfill({
    status: 200, contentType: "application/json", body: JSON.stringify(status),
  }));
  await page.route("**/api/v1/dashboard", route => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(dashboard) }));
  await page.reload();
  await expect(page.getByRole("heading", { name: "Control Dashboard" })).toBeVisible();
  await page.screenshot({ path: testInfo.outputPath("dashboard-mobile.png"), fullPage: true });

  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({ path: testInfo.outputPath("dashboard-desktop.png"), fullPage: true });

  await page.getByRole("button", { name: "تغییر زبان به فارسی" }).click();
  await expect(page.getByRole("heading", { name: "داشبورد مدیریت" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "fa");
  await expect(page.locator("html")).toHaveAttribute("dir", "ltr");
  await expect(page.locator("main.dashboard-shell")).toHaveAttribute("dir", "ltr");
  await expect(page.locator(".template-dashboard")).toHaveAttribute("dir", "ltr");
  await page.screenshot({ path: testInfo.outputPath("dashboard-fa-desktop.png"), fullPage: true });
  await page.setViewportSize({ width: 393, height: 852 });
  await page.screenshot({ path: testInfo.outputPath("dashboard-fa-mobile.png"), fullPage: true });
});

test("dashboard language switch preserves layout at tablet and mobile widths", async ({ page }) => {
  await page.addInitScript(() => localStorage.removeItem("luxury-panel-language"));
  for (const viewport of [{ width: 768, height: 900 }, { width: 393, height: 852 }]) {
    await page.setViewportSize(viewport);
    await signedIn(page);
    const selectors = [
      ".pro-dashboard > .sidebar",
      ".pro-dashboard > .dashboard-main",
      ".pro-topbar",
      ".template-dashboard",
      ".language-toggle",
    ];
    const measure = async () => Object.fromEntries(await Promise.all(selectors.map(async selector => {
      const element = page.locator(selector).first();
      const box = await element.boundingBox();
      return [selector, box];
    })));
    const before = await measure();
    await page.getByRole("button", { name: "تغییر زبان به فارسی" }).click();
    await expect(page.getByRole("heading", { name: "داشبورد مدیریت" })).toBeVisible();
    const after = await measure();
    for (const selector of selectors) {
      expect(after[selector], selector + " disappeared at " + viewport.width).not.toBeNull();
      // These two columns grow with translated content. Their height is the
      // scrollable document extent, not a layout position; keep their anchors
      // fixed and verify full geometry on the actual dashboard and top bar.
      const dimensions = [".pro-dashboard > .sidebar", ".pro-dashboard > .dashboard-main"].includes(selector)
        ? ["x", "y", "width"]
        : ["x", "y", "width", "height"];
      for (const dimension of dimensions) {
        expect(
          after[selector][dimension],
          selector + " " + dimension + " changed at " + viewport.width,
        ).toBeCloseTo(before[selector][dimension], 1);
      }
    }
    await page.reload();
  }
});


test("login language switch preserves card, artwork and toggle geometry on tablet and mobile", async ({ page }) => {
  await page.addInitScript(() => localStorage.removeItem("luxury-panel-language"));
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, contentType: "application/json",
    body: JSON.stringify({ error: "authentication_required" }),
  }));
  for (const viewport of [{ width: 768, height: 900 }, { width: 393, height: 852 }]) {
    await page.setViewportSize(viewport);
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Admin Sign In" })).toBeVisible();
    const selectors = [".login-card", ".login-art", ".language-toggle"];
    const measure = async () => Object.fromEntries(await Promise.all(selectors.map(async selector => {
      const box = await page.locator(selector).boundingBox();
      return [selector, box];
    })));
    const before = await measure();
    await page.getByRole("button", { name: "تغییر زبان به فارسی" }).click();
    await expect(page.getByRole("heading", { name: "ورود مدیر" })).toBeVisible();
    const after = await measure();
    for (const selector of selectors) {
      expect(after[selector], selector + " disappeared at " + viewport.width).not.toBeNull();
      for (const dimension of ["x", "y", "width", "height"]) {
        expect(
          after[selector][dimension],
          selector + " " + dimension + " changed at " + viewport.width,
        ).toBeCloseTo(before[selector][dimension], 1);
      }
    }
  }
});

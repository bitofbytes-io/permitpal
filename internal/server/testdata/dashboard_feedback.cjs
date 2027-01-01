// Drives the dashboard's htmx forms in Chromium and checks the save feedback
// each form shows. TestDashboardSaveFeedbackInBrowser runs it with the server
// URL and scenario name as arguments and the Playwright module path in
// PERMITPAL_PLAYWRIGHT_MODULE.
const assert = require("node:assert/strict");
const { chromium } = require(process.env.PERMITPAL_PLAYWRIGHT_MODULE);

const [, , baseURL, scenario = "save-feedback", driver = "aiden"] = process.argv;

// countRequests counts sent requests in window.sent as they are sent, and
// finished ones in window.loaded, a task after every load listener the page
// added before sending, so htmx and the page have handled the response by
// the time it changes.
function countRequests() {
  window.sent = 0;
  window.loaded = 0;
  const send = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.send = function (...args) {
    window.sent++;
    this.addEventListener("loadend", () => setTimeout(() => window.loaded++));
    return send.apply(this, args);
  };
}

// settle runs action and waits until count more requests have been handled
// and htmx has settled any swapped content. htmx wires up swapped-in rows
// only when it settles them, and removes the classes below once it has.
async function settle(page, action, count = 1) {
  const loaded = await page.evaluate(() => window.loaded);
  await action();
  await page.waitForFunction(
    (want) => window.loaded >= want && !document.querySelector(".htmx-swapping, .htmx-settling, .htmx-added"),
    loaded + count,
    { timeout: 5000 },
  );
}

async function until(check) {
  for (let i = 0; !check(); i++) {
    if (i === 500) {
      throw new Error("timed out waiting for requests");
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

async function assertDuskPalette(page) {
  for (const colorScheme of ["dark", "light"]) {
    await page.emulateMedia({ colorScheme });
    const palette = await page.evaluate(() => {
      const { backgroundColor, color, colorScheme } = getComputedStyle(document.documentElement);
      return { backgroundColor, color, colorScheme };
    });
    assert.deepEqual(palette, {
      backgroundColor: "rgb(7, 11, 20)",
      color: "rgb(238, 243, 251)",
      colorScheme: "dark",
    }, `Dusk palette on ${page.url()} with a ${colorScheme} system theme`);
  }
}

async function captureScreenshots(page, suffix = "") {
  const dir = process.env.PERMITPAL_BROWSER_SCREENSHOT_DIR;
  const prefix = dir + "/" + new URL(baseURL).port + suffix;
  const desktop = page.viewportSize();
  if (dir) await page.screenshot({ path: prefix + "-desktop.png", fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  if (dir) await page.screenshot({ path: prefix + "-mobile.png", fullPage: true });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, "mobile page overflows");
  await page.setViewportSize(desktop);
}

// Only visible alerts and statuses count: hidden ones are not feedback.
const alerts = (scope) => scope.getByRole("alert").allInnerTexts();
const statuses = (scope) => scope.getByRole("status").allInnerTexts();

(async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ hasTouch: scenario === "road" || scenario === "minutes" });
    if (scenario === "save-feedback" || scenario === "cumulative-limit") {
      await page.emulateMedia({ reducedMotion: "reduce" });
    }
    await page.addInitScript(countRequests);
    const problems = [];
    page.on("pageerror", (err) => problems.push(err.message));
    page.on("dialog", (dialog) => {
      problems.push("dialog: " + dialog.message());
      dialog.dismiss();
    });
    page.on("console", (msg) => {
      if (msg.text().includes("Content Security Policy")) {
        problems.push(msg.text());
      }
    });

    await page.goto(baseURL + "/login");
    if (scenario === "cumulative-limit") await assertDuskPalette(page);
    const username = page.getByLabel("Username");
    await username.fill(driver);
    // Simulate a focusable password-manager control inserted after Username.
    await username.evaluate((el) => el.after(document.createElement("button")));
    await username.press("Tab");
    assert.equal(await page.getByLabel("Password").evaluate((el) => el === document.activeElement), true);
    await page.getByLabel("Password").fill("test-password");
    await Promise.all([page.waitForURL(baseURL + "/"), page.getByRole("button", { name: "Sign in" }).click()]);
    await page.waitForFunction(() => window.htmx);

    // Check the actual requests, including Clear and forms replaced by htmx.
    // An older replica would accept the legacy paths without checking the driver.
    page.on("request", (request) => {
      if (request.method() !== "POST") return;
      const path = new URL(request.url()).pathname;
      if (!path.startsWith("/save/") || new URLSearchParams(request.postData()).get("form_driver") !== driver) {
        problems.push("Unguarded dashboard save to " + path);
      }
    });

    const progress = page.locator("form.progress-form");
    const panel = page.locator("#progress-panel");
    const saveProgress = () => settle(page, () => progress.getByRole("button", { name: "Save progress" }).click());
    async function openSkill(key) {
      const row = page.locator("#requirement-" + key);
      if (!await row.locator("[name=notes]").isVisible()) await row.locator(".skill-link").click();
    }
    const road = page.locator("#road");
    const waitRoad = (name, value) => page.waitForFunction(
      ([key, expected]) => document.getElementById("road").dataset[key] === expected, [name, String(value)],
    );
    if (scenario === "original-checklist") {
      await page.emulateMedia({ reducedMotion: "reduce" });
      await waitRoad("ready", true);

      const rows = page.locator(".checklist-row");
      const ids = await rows.evaluateAll(rows => rows.map(row => row.id));
      assert.equal(ids.length, 13);
      assert.ok(ids.includes("requirement-starting-the-car"));
      for (const id of ids) {
        const key = id.slice("requirement-".length);
        await page.locator("#" + id + " .skill-link").click();
        assert.ok(await page.locator("#" + id + " [name=notes]").isVisible());
        assert.equal(await page.locator("#" + id).getAttribute("action"), "/save/requirements/" + key);
      }
      assert.deepEqual(problems, []);
      return;
    }
    if (scenario === "fallback") {
      // Both failures still allow real, guarded saves through the same queue.
      await page.route("**/static/road.js", route => route.fulfill({ status: 404 }));
      await page.reload();
      await page.waitForFunction(() => window.htmx);
      assert.equal(await road.locator("h1").isVisible(), true);
      await settle(page, () => page.getByRole("button", { name: "Add 1 hour" }).click());
      await page.unrouteAll();
      await page.route("**/static/road/**", route => route.abort());
      await page.reload();
      await page.waitForFunction(() => window.htmx);
      assert.ok(await road.locator("h1").isVisible());
      await page.getByRole("button", { name: "Decrease Daytime" }).click();
      await page.getByRole("button", { name: "Decrease Daytime" }).click();
      await page.getByRole("button", { name: "Increase Night" }).click();
      await page.getByRole("button", { name: "Increase Night" }).click();
      await settle(page, () => page.getByRole("button", { name: "Add 1 hour" }).click());
      assert.equal(await page.locator("#total_hours").inputValue(), "2.0");
      assert.deepEqual(problems, []);
      return;
    }
    if (scenario === "road") {
      await waitRoad("ready", true);
      await waitRoad("scene", "mountains");
      await waitRoad("lamps", 0);
      assert.match(await road.locator("h1").innerText(), /Hayesville\s+in 1 h 20 m/);
      assert.deepEqual(await road.locator(".destination-row span").allTextContents(),
        ["Hayesville", "1 h 20 m", "Franklin", "4 h 30 m", "Manteo", "60 h"]);
      for (const [width, height] of [[320, 640], [390, 844], [667, 375], [768, 1024],
        [1366, 650], [1440, 940], [1920, 1080]]) {
        await page.setViewportSize({ width, height });
        await page.evaluate(() => document.fonts.ready);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width);
        assert.ok(await page.evaluate(() => {
          const sign = document.querySelector(".road-sign").getBoundingClientRect();
          const box = document.querySelector(".landscape img").getBoundingClientRect();
          const [w,x,y,sw,sh] = innerWidth < 600 ? [390,184,98,192,84] : [1920,1240,96,392,222];
          const scale = box.width / w;
          const close = (a,b) => Math.abs(a-b) < 1;
          return close(sign.left, box.left + x * scale) && close(sign.top, box.top + y * scale)
            && close(sign.width, sw * scale) && close(sign.height, sh * scale)
            && Array.from(document.querySelectorAll(".destination-row span")).every(span => {
              const r = span.getBoundingClientRect();
              return r.left > sign.left && r.right < sign.right && r.top > sign.top && r.bottom < sign.bottom;
            });
        }), "sign alignment at " + width);
        if (width === 1366) {
          const add = await page.locator("#drive-form .primary").boundingBox();
          assert.ok(add.y > 0 && add.y + add.height <= height, "Add below viewport");
        }
      }
      await page.locator('nav a[href="#skills"]').click();
      await page.locator('nav a[href="#today"]').click();
      assert.equal(await page.evaluate(() => scrollY), 0);
      assert.deepEqual(problems, []);
      return;
    }

    if (scenario === "image-budget") {
      for (const [width, height, scale, budget, view] of [[390,844,3,350000,"phone"], [1440,940,2,700000,"desk"]]) {
        // Isolate the HTTP cache. Playwright request routing disables it.
        const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: scale,
          storageState: await page.context().storageState() });
        const tab = await context.newPage();
        const frames = new Set();
        tab.on("request", request => {
          const path = new URL(request.url()).pathname;
          if (/-(desk|phone)-/.test(path)) frames.add(path);
        });
        const visit = async () => {
          await tab.goto(baseURL + "/");
          await tab.waitForSelector('#road[data-ready="true"]');
          return tab.evaluate(() => performance.getEntriesByType("resource")
            .filter(entry => /\.(webp|svg|png|jpe?g)(\?|$)/.test(entry.name))
            .reduce((n, entry) => n + entry.transferSize, 0));
        };
        const bytes = await visit();
        assert.deepEqual([...frames].sort(), [6,7].map(n => "/static/road/v1/city-" + view + "-" + n + ".webp"));
        assert.ok(bytes > 0 && bytes <= budget, view + " loaded " + bytes + " image bytes");
        assert.equal(await tab.evaluate(() => [...document.images].every(img => img.naturalWidth > 0)), true);
        await tab.goto("about:blank");
        assert.equal(await visit(), 0, "images downloaded again");
        await context.close();
      }
      return;
    }

    if (scenario === "crossing") {
      await waitRoad("ready", true);
      await waitRoad("scene", "city");
      await waitRoad("lamps", 6);
      const scene = page.locator(".scene");
      const start = await page.locator("#car").getAttribute("transform");
      for (let i = 0; i < 6; i++) await page.getByRole("button", { name: "Increase Night" }).click();
      await waitRoad("draft", 240);
      await settle(page, () => page.locator("#drive-form .primary").click());
      await waitRoad("minutes", 2400);
      await waitRoad("scene", "coast");
      await waitRoad("lamps", 9);
      assert.match(await scene.locator("img").first().getAttribute("src"), /coast-desk-9/);
      assert.match(await road.locator("h1").innerText(), /Rocky Mount/);
      assert.notEqual(await page.locator("#car").getAttribute("transform"), start);
      await page.locator("#total_hours").fill("36");
      await page.locator("#night_hours").fill("6.5");
      await saveProgress();
      await waitRoad("minutes", 2160);
      await waitRoad("scene", "city");
      await waitRoad("lamps", 6);
      assert.equal(await page.locator("#car").getAttribute("transform"), start);
      assert.match(await scene.locator("img").last().getAttribute("src"), /city-desk-7/);
      assert.deepEqual(problems, []);
      return;
    }

    if (scenario === "keyboard") {
      // 1440 x 940 at twice normal zoom has a 720 x 470 CSS viewport.
      await page.setViewportSize({width: 720, height: 470});
      const add = page.locator("#drive-form .primary");
      for (let i = 0; i < 25 && !await add.evaluate(el => el === document.activeElement); i++)
        await page.keyboard.press("Tab");
      assert.ok(await add.evaluate(el => el === document.activeElement));
      await settle(page, () => page.keyboard.press("Enter"));
      await waitRoad("minutes", 60);
      const native = await browser.newPage({ javaScriptEnabled: false,
        storageState: await page.context().storageState(), viewport: {width: 390, height: 844} });
      await native.goto(baseURL + "/");
      await native.getByLabel("Daytime hours").fill("0");
      await native.getByLabel("Night hours", {exact:true}).fill("1:00");
      const [response] = await Promise.all([
        native.waitForResponse(r => r.url() === baseURL + "/save/drive"),
        native.locator("#drive-form .primary").press("Enter"),
      ]);
      assert.equal(response.status(), 303);
      await native.waitForSelector('#road[data-minutes="120"][data-lamps="1"]');
      await native.close();
      assert.deepEqual(problems, []);
      return;
    }

    if (scenario === "minutes") {
      await page.emulateMedia({ reducedMotion: "reduce" });
      await page.setViewportSize({ width: 320, height: 640 });
      await waitRoad("ready", true);
      const drive = page.locator("#drive-form");
      const button = name => drive.getByRole("button", { name });
      const dialog = page.getByRole("dialog");
      const hours = dialog.getByLabel("Hours");
      const mins = dialog.getByLabel("Minutes");
      const apply = dialog.getByRole("button", { name: "Set time" });
      await button(/Edit Daytime time/).tap();
      assert.equal(await hours.inputValue(), "1");
      await hours.fill("0");
      await mins.fill("60");
      await apply.tap();
      assert.match((await alerts(dialog))[0], /0 to 59/);
      await mins.fill("45");
      await apply.tap();
      await button("Increase Daytime").tap();
      await button(/Edit Daytime time/).tap();
      assert.equal(await hours.inputValue(), "1");
      assert.equal(await mins.inputValue(), "15");
      await mins.fill("42");
      await dialog.getByRole("button", { name: "Cancel" }).tap();
      await button("Decrease Daytime").tap();
      await button(/Edit Night time/).tap();
      await mins.fill("17");
      await mins.press("Enter");
      await waitRoad("draft", 62);
      assert.equal(await page.locator("#total_hours").inputValue(), "0.0");
      await settle(page, () => button("Add 1 h 2 min").tap());
      await page.evaluate(() => scrollTo(0, 0));
      await waitRoad("minutes", 62);
      await page.reload();
      await waitRoad("minutes", 62);
      assert.equal(await page.locator("#total_hours").inputValue(), "1:02");
      assert.equal(await page.locator("#night_hours").inputValue(), "0:17");
      await page.locator("#road_test_date").fill("2028-03-15");
      await saveProgress();
      await button(/Edit Night time/).tap();
      await mins.fill("1");
      await apply.tap();
      await settle(page, () => button("Add 1 min").tap());
      await page.evaluate(() => scrollTo(0, 0));
      await waitRoad("minutes", 63);
      assert.equal(await page.locator("#total_hours").inputValue(), "1:03");
      assert.equal(await page.locator("#road_test_date").inputValue(), "2028-03-15");
      assert.deepEqual(problems, []);
      return;
    }
    if (scenario === "drive-preview") {
      const drive = page.locator("#drive-form");
      const button = name => drive.getByRole("button", { name });
      await waitRoad("ready", true);
      await waitRoad("minutes", 0);
      await page.emulateMedia({ colorScheme: "dark", reducedMotion: "no-preference" });
      await button("Increase Night").click();
      await waitRoad("draft", 90);
      assert.equal(await road.getAttribute("data-minutes"), "0", "a pending drive changed credited minutes");
      assert.match(await drive.innerText(), /1 h 30 min total, including 30 min at night/);
      await captureScreenshots(page, "-preview");

      // A failed request must leave the pending drive editable.
      await page.route("**/save/drive", route => route.fulfill({ status: 400, body: "Please retry" }));
      await settle(page, () => button("Add 1 h 30 min").click());
      assert.deepEqual(await alerts(drive), ["Please retry"]);
      assert.equal(await road.getAttribute("data-minutes"), "0");
      assert.equal(await road.getAttribute("data-draft"), "90");
      await page.unrouteAll();

      // Count values written by the renderer, including intermediate frames.
      await page.evaluate(() => {
        const el = document.getElementById("road");
        window.drawn = [];
        new MutationObserver(() => window.drawn.push(Number(el.dataset.minutes)))
          .observe(el, { attributes: true, attributeFilter: ["data-minutes"] });
      });
      await settle(page, () => button("Add 1 h 30 min").click());
      await waitRoad("minutes", 90);
      assert.ok(await page.evaluate(() => window.drawn.some(n => n > 0 && n < 90)), "minutes jumped to the end");
      assert.equal(await road.getAttribute("data-draft"), "0");
      assert.equal(await page.locator("#total_hours").inputValue(), "1.5");
      assert.equal(await page.locator("#night_hours").inputValue(), "0.5");
      assert.deepEqual(await statuses(panel), ["Progress saved"]);
      assert.equal(await button("Add hours").isDisabled(), true);

      // A rejected editor save must leave the empty quick entry disabled.
      await page.locator("#night_hours").fill("3");
      await saveProgress();
      assert.equal(await button("Add hours").isDisabled(), true);
      assert.equal(await button("Decrease Night").isDisabled(), true);
      await page.locator("#night_hours").fill("0.5");

      await page.emulateMedia({ reducedMotion: "reduce" });
      await page.evaluate(() => { window.drawn = []; });
      await button("Increase Night").click();
      // A quick save must not discard an unsaved edit in the totals form.
      await page.locator("#permit_issue_date").fill("2025-01-01");
      await button("Add 30 min").click();
      assert.match((await alerts(drive))[0], /Save your edits/);
      assert.equal(await page.locator("#permit_issue_date").inputValue(), "2025-01-01");
      await saveProgress();
      assert.equal(await page.locator("#permit_issue_date").inputValue(), "2025-01-01");
      assert.equal(await button("Add 30 min").isEnabled(), true);
      assert.equal(await button("Decrease Daytime").isDisabled(), true);
      assert.match(await drive.innerText(), /2 h total, including 1 h at night/);
      await settle(page, () => button("Add 30 min").click());
      await waitRoad("minutes", 120);
      assert.deepEqual(await page.evaluate(() => window.drawn), [120], "reduced motion animated minutes");
      assert.equal(await page.locator("#night_hours").inputValue(), "1.0");
      assert.equal(await page.locator("#total_hours").inputValue(), "2.0");
      assert.match(await page.locator(".credit-meter.week").innerText(), /2 h of 10 h/);
      await waitRoad("lamps", 1);
      await page.reload();
      await waitRoad("minutes", 120);
      // Night credit can displace daytime credit in a full week.
      await page.locator("#total_hours").fill("10");
      await saveProgress();
      await waitRoad("minutes", 600);
      await button("Increase Night").click();
      await button("Increase Night").click();
      await waitRoad("draft", 0);
      assert.equal(await page.locator(".night .rail i").evaluate(el => el.style.width), "20%");
      await settle(page, () => button("Add 1 hour").click());
      await waitRoad("lamps", 2);
      assert.equal(await road.getAttribute("data-minutes"), "600");
      assert.equal(await page.locator("#total_hours").inputValue(), "11.0");
      await page.locator('nav a[href="#skills"]').click();
      await page.locator('#practice-focus a[href="#requirement-quick-stop"]').click();
      assert.equal(await page.locator("#requirement-quick-stop:target").isVisible(), true);
      assert.deepEqual(problems, []);
      return;
    }


    if (scenario === "cumulative-limit") {
      await assertDuskPalette(page);
      // The server fixture recorded 60 total/20 night last week. Only 10 of
      // each was credited; this week's new hours must remain recordable.
      const credit = panel.getByLabel("Weekly credited hours");
      assert.equal(await page.locator("#total_hours").inputValue(), "60.0");
      assert.match(await credit.innerText(), /10.0 total, including 10.0 night/);
      await page.locator("#total_hours").fill("61");
      await page.locator("#night_hours").fill("21");
      await saveProgress();
      assert.deepEqual(await alerts(progress), []);
      assert.match(await credit.innerText(), /11.0 total, including 11.0 night/);
      await saveProgress(); // An unchanged next-week submit earns nothing.
      assert.match(await credit.innerText(), /11.0 total, including 11.0 night/);
      await captureScreenshots(page, "-cumulative");
      const quick = page.locator("#drive-form");
      assert.equal(await quick.getByRole("button", { name: "Add hours" }).isDisabled(), true);
      await quick.getByRole("button", { name: "Increase Daytime" }).click();
      await quick.getByRole("button", { name: "Increase Daytime" }).click();
      await page.locator("#total_hours").fill("1000");
      await saveProgress();
      assert.deepEqual(await alerts(progress), []);
      // The correction left no room for the draft. Allow reducing it to zero.
      assert.equal(await quick.getByRole("button", { name: "Add 1 hour" }).isDisabled(), true);
      await quick.getByRole("button", { name: "Decrease Daytime" }).click();
      await quick.getByRole("button", { name: "Decrease Daytime" }).click();
      assert.equal(await quick.getByRole("button", { name: "Decrease Daytime" }).isDisabled(), true);
      for (const field of ["total_hours", "night_hours"]) {
        const input = page.locator("#" + field);
        for (const [value, valid] of [[".5", true], ["1000", true], ["1000.0", true], ["1000.1", false], ["1.23", false], ["1:45", true], ["1:60", false], ["1000:01", false]]) {
          await input.fill(value);
          assert.equal(await input.evaluate((el) => el.checkValidity()), valid, `${field} validity for ${value}`);
        }
        await input.fill(field === "total_hours" ? "1000" : "21");
      }
      await page.locator("#total_hours").fill("61");
      await page.locator("#night_hours").fill("21");
      await saveProgress();
      await page.reload();
      await page.waitForFunction(() => window.htmx);
      assert.equal(await page.locator("#total_hours").inputValue(), "61.0");
      assert.equal(await page.locator("#night_hours").inputValue(), "21.0");
      assert.match(await credit.innerText(), /11.0 total, including 11.0 night/);
      // A previous dashboard script does not load htmx. The page must
      // not enable its old queue by loading htmx independently.
      await page.route("**/static/dashboard.js", (route) => route.fulfill({
        contentType: "application/javascript", body: "window.previousScriptLoaded = true;",
      }));
      await page.reload();
      assert.equal(await page.evaluate(() => window.previousScriptLoaded && !window.htmx), true);
      await page.unrouteAll();

      // A missing script must not turn a save into a GET containing notes.
      await page.route("**/static/htmx.min.js", (route) => route.abort());
      await page.reload();
      assert.equal(await page.evaluate(() => !!window.htmx), false);
      const skill = page.locator("#requirement-quick-stop");
      const notes = skill.locator("[name=notes]");
      const nativeSave = async (path, action, status = 303) => {
        const [response] = await Promise.all([
          page.waitForResponse((res) => res.url() === baseURL + path && res.request().method() === "POST"),
          page.waitForEvent("framenavigated", (frame) => frame === page.mainFrame()),
          action(),
        ]);
        await page.waitForLoadState("domcontentloaded");
        assert.equal(response.status(), status);
        assert.equal(page.url(), baseURL + (status === 303 ? "/" : path));
      };
      await openSkill("quick-stop");
      await skill.locator("input[value=good]").check();
      const draft = 'A <test> & "quotes" ' + "x".repeat(1001);
      await notes.fill(draft);
      await nativeSave("/save/requirements/quick-stop", () => notes.press("Enter"), 400);
      assert.deepEqual(await alerts(page), ["Notes must be 1000 characters or fewer"]);
      assert.equal(await notes.inputValue(), draft);
      assert.equal(await skill.locator("input[value=good]").isChecked(), true);
      await notes.fill("Native edit");
      await nativeSave("/save/requirements/quick-stop", () => notes.press("Enter"));
      assert.equal(await notes.inputValue(), "Native edit");
      assert.equal(await skill.locator("input[value=good]").isChecked(), true);
      await openSkill("quick-stop");
      await nativeSave("/save/requirements/quick-stop", () => skill.locator(".clear-rating").click());
      assert.equal(await skill.locator("input:checked").count(), 0);
      assert.equal(await notes.inputValue(), "Native edit");
      // An older form can omit the appointment. A retry must leave a
      // change from another tab alone, even if it happened after the 400.
      await page.locator("#road_test_date").evaluate((el) => el.remove());
      await page.locator("#night_hours").fill("61.5");
      await nativeSave("/save/profile", () => progress.locator("button").click(), 400);
      assert.deepEqual(await alerts(page), ["Night hours cannot be more than total hours"]);
      await assertDuskPalette(page);
      assert.equal(await page.locator("#total_hours").inputValue(), "61.0");
      assert.equal(await page.locator("#night_hours").inputValue(), "61.5");
      assert.equal(await page.locator("#road_test_date").isDisabled(), true);
      const appointment = await page.request.post(baseURL + "/save/profile", {
        form: {
          form_driver: "aiden", total_hours: "61", night_hours: "21", road_test_date: "2028-03-15",
          base_total: "61", base_night: "21", base_entries: "4",
        },
        maxRedirects: 0,
      });
      assert.equal(appointment.status(), 303);
      await page.locator("#night_hours").fill("21");
      await nativeSave("/save/profile", () => progress.locator("button").click());
      assert.equal(await page.locator("#road_test_date").inputValue(), "2028-03-15");
      assert.deepEqual(problems, []);
      return;
    }

    assert.equal(scenario, "save-feedback");
    await page.locator("#total_hours").fill("4");
    await page.locator("#night_hours").fill("1");
    await saveProgress();
    assert.deepEqual(await statuses(panel), ["Progress saved"]);
    assert.deepEqual(await alerts(progress), []);

    // A rejected save shows the server's message and drops the stale success.
    await page.locator("#night_hours").fill("4.5");
    await saveProgress();
    assert.deepEqual(await alerts(progress), ["Night hours cannot be more than total hours"]);
    assert.deepEqual(await statuses(panel), []);
    assert.equal(await page.locator("#night_hours").inputValue(), "4.5");
    assert.equal(await panel.getByLabel("1.0 night hours").count(), 1, "rejected hours were shown as saved");

    await page.locator("#night_hours").fill("1");
    await page.locator("#permit_issue_date").fill("2099-01-01");
    await saveProgress();
    assert.deepEqual(await alerts(progress), ["Permit issue date cannot be in the future"]);
    assert.equal(await page.locator("#permit_issue_date").inputValue(), "2099-01-01");

    await page.locator("#permit_issue_date").fill("2025-01-01");
    await saveProgress();
    assert.deepEqual(await alerts(progress), []);
    assert.deepEqual(await statuses(panel), ["Progress saved"]);

    // The row locators re-resolve after htmx swaps a saved row.
    const row = page.locator("#requirement-use-of-lane");
    const other = page.locator("#requirement-quick-stop");
    const update = (form, title) => settle(page, () => form.getByRole("button", { name: "Update " + title }).click());
    const clear = (form, title) => settle(page, () => form.getByRole("button", { name: "Clear rating for " + title }).click());

    await openSkill("use-of-lane");
    await row.locator("input[value=good]").check();
    await row.locator("[name=rated_on]").fill("2025-01-01");
    await row.locator("[name=notes]").fill("Original");
    await update(row, "Use of lane");
    assert.deepEqual(await statuses(row), ["Saved"]);
    assert.deepEqual(await alerts(row), []);
    assert.equal(await row.locator(".mastered-status-text").innerText(), "Mastered Jan 1, 2025");

    // Leaving the date field keeps the edited sign-off date on screen.
    await row.locator("[name=rated_on]").fill("2025-03-15");
    await row.locator("[name=notes]").focus();
    assert.equal(await row.locator(".mastered-status-text").innerText(), "Mastered Mar 15, 2025");
    await row.locator("[name=rated_on]").fill("2025-01-01");

    // A save already in flight must not move another row and drop what is being typed.
    const heldSave = [];
    await page.route("**/requirements/use-of-lane", (route) => {
      heldSave.push(route);
    });
    await row.getByRole("button", { name: "Update Use of lane" }).click();
    await until(() => heldSave.length === 1);
    const otherNotes = other.locator("[name=notes]");
    await openSkill("quick-stop");
    await otherNotes.click();
    await otherNotes.fill("Keep typing");
    await settle(page, () => heldSave.shift().continue());
    assert.equal(await otherNotes.evaluate((el) => document.activeElement === el), true, "another row lost focus during a save");
    assert.equal(await otherNotes.inputValue(), "Keep typing");
    await page.unrouteAll();

    await row.locator("[name=rated_on]").fill("2099-01-01");
    await row.locator("[name=notes]").fill("Retry later");
    await update(row, "Use of lane");
    assert.deepEqual(await alerts(row), ["Last rated date cannot be in the future"]);
    assert.deepEqual(await statuses(row), []);
    assert.equal(await row.locator("[name=rated_on]").inputValue(), "2099-01-01");
    assert.equal(await row.locator("[name=notes]").inputValue(), "Retry later");
    assert.equal(await row.locator("input[value=good]").isChecked(), true);
    assert.deepEqual(await alerts(other), [], "another row showed this row's error");
    assert.deepEqual(await alerts(progress), [], "the progress form showed a row's error");

    // Errors from the nested clear button land in its row and replace the last one.
    await row.locator("[name=notes]").fill("x".repeat(1001));
    await clear(row, "Use of lane");
    assert.deepEqual(await alerts(row), ["Notes must be 1000 characters or fewer"]);

    await row.locator("[name=rated_on]").fill("2025-02-01");
    await row.locator("[name=notes]").fill("Fixed");
    await update(row, "Use of lane");
    assert.deepEqual(await alerts(row), []);
    assert.deepEqual(await statuses(row), ["Saved"]);
    assert.equal(await row.locator("[name=notes]").inputValue(), "Fixed");

    // A successful clear also removes an earlier error.
    await row.locator("[name=rated_on]").fill("2099-01-01");
    await update(row, "Use of lane");
    assert.deepEqual(await alerts(row), ["Last rated date cannot be in the future"]);
    await clear(row, "Use of lane");
    assert.deepEqual(await alerts(row), []);
    assert.deepEqual(await statuses(row), ["Saved"]);
    assert.equal(await row.locator("input[name=rating]:checked").count(), 0);

    // Error text is shown as text, never parsed as markup.
    const markup = '<img src=x onerror="window.injected=true">Bad <b>input</b>';
    await page.route("**/requirements/quick-stop", (route) =>
      route.fulfill({ status: 400, contentType: "text/plain; charset=utf-8", body: markup + "\n" }),
    );
    await update(other, "Quick stop");
    assert.deepEqual(await alerts(other), [markup]);
    assert.equal(await other.locator("[role=alert] *").count(), 0);
    assert.equal(await page.evaluate(() => window.injected), undefined);
    await page.unrouteAll();

    // Only 400 bodies are shown. Other failures use safe, form-local text.
    const failed = ["Couldn’t confirm the save. Please try again in a moment."];
    // A previous replica returns 404 for a new form during a rollout.
    for (const status of [404, 500]) {
      await page.route("**/save/requirements/quick-stop", (route) =>
        route.fulfill({ status, contentType: "text/plain; charset=utf-8", body: "Unable to save requirement\n" }),
      );
      await update(other, "Quick stop");
      assert.deepEqual(await alerts(other), failed);
      await page.unrouteAll();
    }

    // A row sends one save at a time, so an update and a clear never race on
    // the server. While a save is held in flight, the row's controls are
    // disabled and trying the other one sends nothing; other rows stay usable.
    let held = [];
    await page.route("**/requirements/use-of-lane", (route) => {
      held.push(route);
    });
    const rowState = (form) =>
      form.evaluate((el) => ({
        rating: el.querySelector("input[name=rating]:checked")?.value ?? "",
        ratedOn: el.querySelector("[name=rated_on]").value,
        notes: el.querySelector("[name=notes]").value,
      }));
    const controls = (form) => form.locator("button, input");
    const updateRow = () => row.getByRole("button", { name: "Update Use of lane" }).click();
    const clearRow = () => row.getByRole("button", { name: "Clear rating for Use of lane" }).click();
    // Every way to send another save from the row: clicks that bypass the
    // disabled controls, and scripted submits that bypass them entirely.
    const secondSaves = [
      () => row.getByRole("button", { name: "Update Use of lane" }).click({ force: true }),
      () => row.getByRole("button", { name: "Clear rating for Use of lane" }).click({ force: true }),
      () => row.evaluate((form) => form.requestSubmit()),
      () => row.evaluate((form) => window.htmx.trigger(form.querySelector(".clear-rating"), "click")),
      () => row.evaluate((form) => window.htmx.trigger(form, "submit")),
    ];
    // holdFirst sends a save with send and holds it before it reaches the
    // server. While it waits, the row is busy, other rows are not, and no
    // second save is sent. The returned release lets the first save through
    // and checks that no second save was queued behind it either.
    const holdFirst = async (send) => {
      await send();
      await until(() => held.length === 1);
      for (const control of await controls(row).all()) {
        assert.equal(await control.isDisabled(), true, "a row control stayed enabled during a save");
      }
      for (const control of await controls(other).all()) {
        assert.equal(await control.isDisabled(), false, "another row was disabled by this row's save");
      }
      const sent = await page.evaluate(() => window.sent);
      for (const save of secondSaves) {
        await save();
      }
      assert.equal(await page.evaluate(() => window.sent), sent, "a second save was sent while the first was in flight");
      assert.equal(held.length, 1);
      return async () => {
        await settle(page, () => held.shift().continue());
        assert.equal(await page.evaluate(() => window.sent), sent, "a second save was queued behind the first");
        assert.equal(held.length, 0);
      };
    };
    // through sends a request with click and lets it reach the server.
    const through = async (click) => {
      await click();
      await until(() => held.length === 1);
      await settle(page, () => held.shift().continue());
    };
    // reloadedRow reloads the dashboard and returns the row's saved state.
    const reloadedRow = async () => {
      await page.reload();
      await page.waitForFunction(() => window.htmx);
      await openSkill("use-of-lane");
      return rowState(row);
    };

    // The review's case: an update to "bad", then a clear. The clear can only
    // be sent after the update has been saved, so the clear is what persists.
    await row.locator("input[value=bad]").check();
    await row.locator("[name=rated_on]").fill("2025-03-01");
    await row.locator("[name=notes]").fill("Older");
    await (await holdFirst(updateRow))();
    assert.deepEqual(await statuses(row), ["Saved"]);
    assert.deepEqual(await rowState(row), { rating: "bad", ratedOn: "2025-03-01", notes: "Older" });
    await through(clearRow);
    assert.deepEqual(await statuses(row), ["Saved"]);
    const cleared = await rowState(row);
    assert.deepEqual(cleared, { rating: "", ratedOn: "", notes: "Older" });
    assert.deepEqual(await reloadedRow(), cleared, "the saved row differs from what the page showed");
    assert.ok(!(await page.locator("#practice-focus").innerText()).includes("Use of lane"));

    // A held update the server rejects: the row stays busy until the
    // rejection arrives, then shows it with the rejected values and is usable
    // again. A corrected save then persists.
    const tooLong = "<b>" + "x".repeat(1000);
    await openSkill("use-of-lane");
    await row.locator("input[value=good]").check();
    await row.locator("[name=rated_on]").fill("2025-04-01");
    await row.locator("[name=notes]").fill(tooLong);
    await (await holdFirst(updateRow))();
    assert.deepEqual(await alerts(row), ["Notes must be 1000 characters or fewer"]);
    assert.equal(await row.locator("[role=alert] *").count(), 0);
    assert.deepEqual(await statuses(row), []);
    assert.deepEqual(await rowState(row), { rating: "good", ratedOn: "2025-04-01", notes: tooLong }, "the rejected values were not kept");
    for (const control of await controls(row).all()) {
      assert.equal(await control.isDisabled(), false, "a rejected row stayed disabled");
    }
    assert.deepEqual(await reloadedRow(), cleared, "a rejected update changed the saved row");

    await openSkill("use-of-lane");
    await row.locator("input[value=good]").check();
    await row.locator("[name=rated_on]").fill("2025-04-01");
    await row.locator("[name=notes]").fill("Corrected");
    await through(updateRow);
    assert.deepEqual(await alerts(row), []);
    assert.deepEqual(await statuses(row), ["Saved"]);
    const corrected = { rating: "good", ratedOn: "2025-04-01", notes: "Corrected" };
    assert.deepEqual(await rowState(row), corrected);
    assert.deepEqual(await reloadedRow(), corrected, "the corrected save did not persist");

    // The reverse direction: a clear, then an update. The update can only be
    // sent after the clear has been saved, so the update is what persists.
    await (await holdFirst(clearRow))();
    assert.deepEqual(await statuses(row), ["Saved"]);
    assert.deepEqual(await rowState(row), { rating: "", ratedOn: "", notes: "Corrected" });
    await row.locator("input[value=fair]").check();
    await row.locator("[name=rated_on]").fill("2025-05-01");
    await row.locator("[name=notes]").fill("After clear");
    await through(updateRow);
    assert.deepEqual(await statuses(row), ["Saved"]);
    const updated = { rating: "fair", ratedOn: "2025-05-01", notes: "After clear" };
    assert.deepEqual(await rowState(row), updated);
    assert.deepEqual(await reloadedRow(), updated, "the update after a clear did not persist");
    await page.unrouteAll();

    // The progress form also sends one save at a time. While a rejected save
    // is held, its controls are disabled and even a scripted resubmit is
    // neither sent nor queued. The rejection then shows with the entered
    // values, and a correction saves without leaving the old error behind.
    held = [];
    await page.route("**/profile", (route) => {
      held.push(route);
    });
    const progressForm = page.locator("#progress-form");
    const hours = async () => [await page.locator("#total_hours").inputValue(), await page.locator("#night_hours").inputValue()];
    await page.locator("#total_hours").fill("6");
    await page.locator("#night_hours").fill("6.5");
    await progressForm.getByRole("button", { name: "Save progress" }).click();
    await until(() => held.length === 1);
    for (const control of await controls(progressForm).all()) {
      assert.equal(await control.isDisabled(), true, "a progress control stayed enabled during a save");
    }
    for (const control of await controls(other).all()) {
      assert.equal(await control.isDisabled(), false, "a row was disabled by the progress save");
    }
    const sent = await page.evaluate(() => window.sent);
    await progressForm.getByRole("button", { name: "Save progress" }).click({ force: true });
    await progressForm.evaluate((form) => form.requestSubmit());
    await progressForm.evaluate((form) => window.htmx.trigger(form, "submit"));
    await settle(page, () => held.shift().continue());
    assert.equal(await page.evaluate(() => window.sent), sent, "a second progress save was sent or queued during the first");
    assert.equal(held.length, 0);
    assert.deepEqual(await alerts(progressForm), ["Night hours cannot be more than total hours"]);
    assert.deepEqual(await statuses(panel), []);
    assert.deepEqual(await hours(), ["6", "6.5"], "the rejected hours were not kept");
    for (const control of await controls(progressForm).all()) {
      assert.equal(await control.isDisabled(), false, "a rejected progress form stayed disabled");
    }
    await page.reload();
    await page.waitForFunction(() => window.htmx);
    assert.deepEqual(await hours(), ["4.0", "1.0"], "a rejected progress save changed the saved hours");

    await page.locator("#total_hours").fill("6");
    await page.locator("#night_hours").fill("2");
    await through(() => progressForm.getByRole("button", { name: "Save progress" }).click());
    assert.deepEqual(await alerts(progressForm), []);
    assert.deepEqual(await statuses(panel), ["Progress saved"]);
    await page.reload();
    await page.waitForFunction(() => window.htmx);
    assert.deepEqual(await hours(), ["6.0", "2.0"], "the corrected progress did not persist");

    // An hours save and a skill save both replace the readiness card. The
    // skill save is held until the hours response has been applied, so the
    // hours response cannot put the old skill list back afterward. The hours
    // values are unchanged, so this save adds no journal entry.
    const cardText = () => page.locator("#road-test-readiness").evaluate((el) => el.textContent);
    assert.match(await cardText(), /Quick stop/);
    assert.match(await cardText(), /54\.0 total hours left/);
    await progressForm.getByRole("button", { name: "Save progress" }).click();
    await until(() => held.length === 1);
    const sentDuringHold = await page.evaluate(() => window.sent);
    await openSkill("quick-stop");
    await other.locator("input[value=good]").check();
    await other.locator("[name=rated_on]").fill("2025-06-01");
    await other.getByRole("button", { name: "Update Quick stop" }).click();
    assert.equal(await page.evaluate(() => window.sent), sentDuringHold, "a skill save was sent while an hours save was in flight");
    assert.equal(held.length, 1);
    assert.match(await cardText(), /Quick stop/);
    for (const control of await controls(other).all()) {
      assert.equal(await control.isDisabled(), false, "a queued skill row was disabled before its save was sent");
    }
    await settle(page, () => held.shift().continue(), 2);
    assert.equal(await page.evaluate(() => window.sent), sentDuringHold + 1, "the waiting skill save was not sent after the hours save");
    assert.equal(held.length, 0);
    const afterOverlap = await cardText();
    assert.doesNotMatch(afterOverlap, /Quick stop/);
    assert.match(afterOverlap, /54\.0 total hours left/);
    assert.match(afterOverlap, /8\.0 night hours left/);
    assert.match(afterOverlap, /Use of lane/);
    assert.deepEqual(await statuses(other), ["Saved"]);
    await page.unrouteAll();

    // Editing queued saves cancels them without losing the draft or
    // blocking another row. Even a valid change needs a new click.
    held = [];
    await page.route("**/requirements/backing", (route) => {
      held.push(route);
    });
    const backing = page.locator("#requirement-backing");
    await openSkill("backing");
    await backing.locator("input[value=fair]").check();
    await backing.locator("[name=rated_on]").fill("2025-07-01");
    await backing.getByRole("button", { name: "Update Backing" }).click();
    await until(() => held.length === 1);
    const sentBeforeQueue = await page.evaluate(() => window.sent);
    await page.locator("#total_hours").fill("7");
    await progressForm.getByRole("button", { name: "Save progress" }).click();
    await progressForm.getByRole("button", { name: "Save progress" }).click();
    const changed = ["Changed since you clicked Save. Save again."];
    await page.locator("#total_hours").fill("7.5");
    assert.deepEqual(await alerts(progressForm), changed);
    await other.locator(".clear-rating").click();
    await otherNotes.fill("New draft");
    assert.deepEqual(await alerts(other), changed);
    await openSkill("use-of-lane");
    await row.locator(".row-save").click();
    await row.locator("[name=notes]").fill("Unsent draft");
    assert.deepEqual(await alerts(row), changed);
    // A queued Clear must still clear after focus moves to the next row.
    const parking = page.locator("#requirement-parking");
    await openSkill("parking");
    await parking.locator("input[value=bad]").check();
    await parking.locator(".clear-rating").click();
    const following = page.locator("#requirement-following");
    await openSkill("following");
    await following.locator("input[value=fair]").check();
    await following.locator("[name=rated_on]").fill("2025-07-02");
    await following.getByRole("button", { name: "Update Following" }).click();
    assert.equal(await page.evaluate(() => window.sent), sentBeforeQueue, "a queued save was sent while another save was in flight");
    await settle(page, () => held.shift().continue(), 3);
    assert.equal(await parking.locator("input:checked").count(), 0, "queued clear was lost");
    assert.equal(await page.evaluate(() => window.sent), sentBeforeQueue + 2, "a save behind a halted request stayed queued");
    assert.equal(held.length, 0);
    assert.deepEqual(await statuses(following), ["Saved"]);
    assert.equal(await page.locator("#total_hours").inputValue(), "7.5");
    assert.equal(await otherNotes.inputValue(), "New draft");
    assert.equal(await row.locator("[name=notes]").inputValue(), "Unsent draft");
    await page.reload();
    await page.waitForFunction(() => window.htmx);
    assert.equal(await page.locator("#total_hours").inputValue(), "6.0");
    assert.equal(await other.locator("input[value=good]").isChecked(), true);
    assert.notEqual(await otherNotes.inputValue(), "New draft");
    assert.notEqual(await row.locator("[name=notes]").inputValue(), "Unsent draft");
    await page.locator("#total_hours").fill("6");
    await page.unrouteAll();

    // Cumulative inputs stay unchanged while the separate entry-week credit
    // and limiting estimate refresh through the real htmx save response.
    assert.equal(await progressForm.locator("[name=recorded_on], [name=drive_date], [name=weekly_hours]").count(), 0);
    let celebrationEnded = false;
    for (const [total, credited, night] of [[15, 10, 10], [15, 10, 10], [12, 10, 10], [8, 8, 8], [6, 6, 2]]) {
      await page.locator("#total_hours").fill(String(total));
      await page.locator("#night_hours").fill(String(night));
      await saveProgress();
      if (!celebrationEnded) {
        // The save that crossed 10 hours shows the one-time banner. A skill
        // save, which does not replace the progress panel, ends it.
        assert.equal(await panel.locator(".milestone-banner").count(), 1, "crossing 10 hours was not celebrated");
        // A save that is rejected or never arrives keeps the earned banner.
        await openSkill("quick-stop");
        await other.locator("[name=notes]").fill("After the celebration");
        await page.route("**/requirements/quick-stop", (route) =>
          route.fulfill({ status: 400, contentType: "text/plain; charset=utf-8", body: "Rejected\n" }),
        );
        await update(other, "Quick stop");
        assert.deepEqual(await alerts(other), ["Rejected"]);
        assert.equal(await panel.locator(".milestone-banner").count(), 1, "a rejected save removed the milestone banner");
        await page.unrouteAll();
        await page.route("**/requirements/quick-stop", (route) => route.abort());
        await update(other, "Quick stop");
        assert.deepEqual(await alerts(other), failed);
        assert.equal(await otherNotes.inputValue(), "After the celebration");
        assert.equal(await panel.locator(".milestone-banner").count(), 1, "a failed save removed the milestone banner");
        await page.unrouteAll();
        await update(other, "Quick stop");
        assert.deepEqual(await statuses(other), ["Saved"]);
        assert.equal(await panel.locator(".milestone-banner").count(), 0, "a skill save left the milestone banner");
        celebrationEnded = true;
      }
      assert.match(await panel.getByLabel("Weekly credited hours").innerText(), new RegExp(`Weekly credited hours: ${credited}\\.0 total, including ${night}\\.0 night`));
      assert.match(await panel.innerText(), /Last dated entry was today/);
      assert.match(await panel.innerText(), /The entry date is the save date, not the actual drive date/);
      if (total > 10) {
        assert.match(await panel.innerText(), /Waiting on 10-hour weekly cap/);
        if (total === 15) await captureScreenshots(page);
      }
    }
    await page.reload();
    await page.waitForFunction(() => window.htmx);
    assert.deepEqual(await hours(), ["6.0", "2.0"]);

    // The checklist view toggle. Quick stop is mastered from the skill save
    // above; the other skills are still in practice.
    const view = (name) => page.locator("[data-checklist-view=" + name + "]");
    const shownSkills = () =>
      page.locator(".checklist-row:visible").evaluateAll((rows) => rows.map((el) => el.id.replace("requirement-", "")));
    const emptyNote = page.locator("#checklist-empty");
    const sheetOrder = ["quick-stop", "turn-about", "stop-on-grade", "start-on-grade", "backing", "approach-corner", "right-turns", "left-turns", "traffic-lights", "use-of-controls", "starts", "use-of-lane", "use-of-brake", "following", "attention", "stop-signs", "parking"];
    assert.deepEqual(await shownSkills(), sheetOrder);
    assert.equal(await view("sheet").getAttribute("aria-pressed"), "true");
    assert.equal(await view("recent").getAttribute("aria-pressed"), "false");

    await view("recent").click();
    assert.deepEqual(await shownSkills(), ["quick-stop"], "Recently mastered showed a skill still in practice");
    assert.equal(await view("recent").getAttribute("aria-pressed"), "true");
    assert.equal(await view("sheet").getAttribute("aria-pressed"), "false");
    assert.equal(await emptyNote.isHidden(), true);

    // Skills still in practice are hidden in this view, so master two more
    // from the full sheet. Newest sign-off comes first, and skills signed off
    // on the same date keep their sheet order.
    const master = async (key, title, date) => {
      const form = page.locator("#requirement-" + key);
      await openSkill(key);
      await form.locator("input[value=good]").check();
      await form.locator("[name=rated_on]").fill(date);
      await update(form, title);
      assert.deepEqual(await statuses(form), ["Saved"]);
    };
    await view("sheet").click();
    await master("backing", "Backing", "2025-08-01");
    await master("following", "Following", "2025-06-01");
    assert.deepEqual(await shownSkills(), sheetOrder);
    await view("recent").click();
    assert.deepEqual(await shownSkills(), ["backing", "quick-stop", "following"]);

    // A save made while the view is on re-sorts it without resetting it.
    const quickStop = page.locator("#requirement-quick-stop");
    await openSkill("quick-stop");
    await quickStop.locator("[name=rated_on]").fill("2025-09-01");
    await update(quickStop, "Quick stop");
    assert.deepEqual(await shownSkills(), ["quick-stop", "backing", "following"]);
    assert.equal(await view("recent").getAttribute("aria-pressed"), "true", "a save reset the checklist view");

    // A readiness link should reveal its hidden skill even after a save replaces the card.
    await page.locator('#road-test-readiness a[href="#requirement-use-of-lane"]').click();
    const target = await page.locator("#requirement-use-of-lane:target").boundingBox();
    assert.ok(target && target.y >= 0 && target.y < page.viewportSize().height, "Use of lane should scroll into view");
    assert.deepEqual(await shownSkills(), sheetOrder);
    assert.equal(await view("sheet").getAttribute("aria-pressed"), "true");
    assert.equal(await view("recent").getAttribute("aria-pressed"), "false");
    assert.deepEqual(await page.locator(".checklist-row").evaluateAll((rows) => rows.map((el) => el.id.replace("requirement-", ""))), sheetOrder, "All skills did not restore the sheet order");

    assert.deepEqual(problems, []);
  } finally {
    await browser.close();
  }
})().catch((err) => {
  console.error(err);
  process.exit(1);
});

// Replacement for test-support/browser/render-icons.cjs.
// Usage: node render-icons.cjs [icons directory]. Rasterizes favicon.svg for
// platforms that need fixed-size icons. pinned-tab.svg is drawn by hand,
// because Safari needs one flat shape and the tile uses gradients.
const { chromium } = require(process.env.PERMITPAL_PLAYWRIGHT_MODULE || "playwright");
const { readFileSync, writeFileSync } = require("node:fs");
const path = require("node:path");

const icons = path.resolve(process.argv[2] || path.join(__dirname, "../../static/icons"));
const save = (file, data) => writeFileSync(path.join(icons, file), data);

async function render(page) {
  const svg = readFileSync(path.join(icons, "favicon.svg"), "utf8");
  await page.setContent('<style>body{margin:0}svg{display:block;width:100%}</style>' + svg);
  const mark = page.locator("svg");
  const png = async size => {
    await page.setViewportSize({ width: size, height: size });
    return mark.screenshot({ omitBackground: true });
  };

  // ICO directory entries point at the original PNGs, smallest first.
  const images = [];
  for (const size of [16, 32, 48]) images.push(await png(size));
  const index = Buffer.alloc(6 + 16 * images.length);
  index.writeUInt16LE(1, 2);
  index.writeUInt16LE(images.length, 4);
  let offset = index.length;
  images.forEach((image, i) => {
    const entry = 6 + 16 * i;
    index[entry] = index[entry + 1] = image.readUInt32BE(16);
    index.writeUInt16LE(1, entry + 4);
    index.writeUInt16LE(32, entry + 6);
    index.writeUInt32LE(image.length, entry + 8);
    index.writeUInt32LE(offset, entry + 12);
    offset += image.length;
  });
  save("favicon.ico", Buffer.concat([index, ...images]));
  save("permitpal-logo-mark.png", await png(256));
  for (const size of [192, 512]) save(`icon-${size}.png`, await png(size));

  // The OS supplies the mask. The scene bleeds to every edge and the bend of
  // the road stays inside the maskable safe circle, so only square the tile.
  await page.locator("#tile").evaluate(tile => tile.removeAttribute("rx"));
  save("apple-touch-icon.png", await png(180));
  save("icon-maskable-512.png", await png(512));
}

(async () => {
  const browser = await chromium.launch();
  try {
    await render(await browser.newPage());
  } finally {
    await browser.close();
  }
})();

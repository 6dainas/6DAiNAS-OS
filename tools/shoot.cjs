const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const manifest = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
  const outDir = process.argv[3];
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1100, height: 800 }, deviceScaleFactor: 1.5 });
  for (const m of manifest) {
    await page.goto('file://' + m.html);
    await page.locator('#card').screenshot({ path: `${outDir}/issue-${m.issue}-${m.side}.png` });
  }
  await browser.close();
  console.log('shot', manifest.length);
})();

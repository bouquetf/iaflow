// Optional browser regression checks. See docs/dashboard-requirements.md.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { chromium } = require('playwright-core');

const template = readFileSync('dashboard_view.html', 'utf8');
const candidate = 'a'.repeat(40);
const tested = 'b'.repeat(40);
const time = '2026-01-15T12:05:00Z';

function story(name, run = 'run') {
  const request = {
    type: 'decision.requested', eventId: name, decisionId: 'owner', decisionGroup: 'channel',
    question: 'Choose a reviewer?', options: ['Defer'], revision: candidate, cycle: '001'
  };
  return {
    Story: name, RunID: run, Cycle: '001', Revision: candidate, Started: time, Updated: time,
    Session: 'waiting', Decision: request, History: [request], CI: 'unknown',
    LocalSHA: candidate, RemoteSHA: 'c'.repeat(40), CIAction: 'reconcile-heads',
    LastCI: { revision: tested, ci: 'SUCCESS', timestamp: time }, CIFreshness: 'stale'
  };
}

test('Scoped decisions, keyboard navigation and grouped notifications', async () => {
  const browser = await chromium.launch();
  try {
    for (const width of [360, 1280]) {
      const page = await browser.newPage({ viewport: { width, height: 800 } });
      const errors = [];
      page.on('pageerror', e => errors.push(e.message));
      const initial = { Stories: [], Notifications: true, RefreshSeconds: 300 };
      await page.route('**/*', route => route.fulfill({
        contentType: 'text/html', body: template.replace('SNAPSHOT_DATA', JSON.stringify(initial))
      }));
      await page.addInitScript(() => {
        window.alerts = [];
        window.Notification = class {
          static permission = 'granted';
          static async requestPermission() { return this.permission; }
          constructor(title, options) { window.alerts.push(options.body); }
        };
      });
      await page.goto('https://dashboard.invalid/');
      await page.locator('#notify').click();
      const update = stories => page.evaluate(snapshot => window.iaflowUpdate(snapshot), { ...initial, Stories: stories });
      const a = story('A');
      const b = story('B');
      const c = story('C', 'other');
      const d = story('D');
      delete d.Decision;
      d.Session = 'completed';
      d.Wait = { type: 'phase.changed', eventId: 'wait', phase: 'wait.external', actor: 'operations', message: '<img src=x>' };
      d.History = [d.Wait];
      for (const stories of [[a], [a, b, c, d]]) {
        await update(stories);
        assert.equal(await page.locator('#stories article').count(), stories.length);
        const groups = stories.length === 1 ? 1 : 2;
        assert.equal(await page.locator('#attention h2').count(), groups);
        assert.equal(await page.evaluate(() => window.alerts.length), groups);
        assert.equal(await page.locator('img').count(), 0);
        const first = await page.locator('#stories article').first().innerText();
        for (const label of ['Stale', candidate, tested, 'Local SHA', 'Published head', 'c'.repeat(40), 'Tested SHA', 'Tested base', 'Reconcile local']) assert.ok(first.includes(label));
        assert.ok(await page.locator('#attention').innerText().then(x => x.includes('Missing evidence')));
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        await page.locator('#notify').focus();
        await page.keyboard.press('Tab');
        assert.equal(await page.locator('#attention button:focus').count(), 1);
        for (let i = 0; i < stories.length + 4; i++) {
          await page.keyboard.press('Tab');
          if (await page.evaluate(() => document.activeElement.textContent.startsWith('Timeline'))) break;
        }
        await page.keyboard.press('Enter');
        assert.equal(await page.locator('#stories details[open] ol').count(), 1);
        await page.keyboard.press('Enter');
      }
      assert.equal(await page.locator('#attention section').first().locator('button').count(), 2);
      await page.locator('#filter').selectOption({ label: 'External waits' });
      assert.match(await page.locator('#stories').innerText(), /External wait[\s\S]*operations/);
      for (const [kind, rgb] of [['external', 'rgb(216, 186, 255)'], ['dependency', 'rgb(138, 203, 255)']]) {
        await page.locator('#filter').selectOption({ index: 0 });
        d.Wait.phase = 'wait.' + kind;
        await update([a, b, c, d]);
        const colors = await page.locator('#stories .' + kind).evaluateAll(nodes =>
          nodes.map(node => getComputedStyle(node).color));
        assert.deepEqual(colors, [rgb, rgb]);
      }
      await page.locator('#filter').selectOption({ label: 'Dependency waits' });
      assert.equal(await page.locator('#stories article').count(), 1);
      const unlinked = story('E');
      delete unlinked.Decision.decisionGroup;
      await update([a, b, c, d, unlinked]);
      assert.equal(await page.evaluate(() => window.alerts.length), 3);
      assert.equal(await page.locator('#attention > article').count(), 1);
      const different = story('F');
      different.Decision.options = ['Review'];
      await update([a, b, c, d, unlinked, different]);
      assert.equal(await page.locator('#attention h2').count(), 3);
      assert.equal(await page.evaluate(() => window.alerts.length), 4);
      const later = story('G');
      later.Decision.causationId = 'report';
      later.History.unshift({ type: 'report.available', eventId: 'report' });
      await update([later, story('H')]);
      assert.equal(await page.evaluate(() => window.alerts.length), 5);
      initial.Language = 'fr';
      initial.Stories = [a, { ...b, CIAction: 'verify-heads' }, { ...c, CIAction: 'verify-base-and-revision' }];
      await page.reload();
      const french = await page.locator('#stories').innerText();
      for (const label of ['Tête publiée', 'SHA testé', 'Base testée', 'Réconcilier les révisions', 'Vérifier les deux têtes', 'Vérifier la révision testée']) {
        assert.ok(french.includes(label), label);
      }
      assert.deepEqual(errors, []);
      await page.close();
    }
  } finally {
    await browser.close();
  }
});

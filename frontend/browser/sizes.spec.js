import { expect, pages, test } from './console.js'

for (const [width, height, deviceScaleFactor] of [
  [1920, 1080, 1],
  [2560, 1440, 1],
  [3840, 2160, 1],
  [1920, 1080, 2], // 4K with the system at 200%
]) {
  test.describe(`${width}x${height} at ${deviceScaleFactor * 100}%`, () => {
    test.use({ viewport: { width, height }, deviceScaleFactor })
    test('the dashboard fits the window, with its cards aligned', async ({ page }) => {
      // what the bars of a browser leave, with ten interfaces and warnings
      await page.setViewportSize({ width, height: height - Math.round(height / 9) })
      await page.route('**/api/status', async (route) => {
        const r = await route.fetch()
        const x = await r.json()
        x.links = Array.from({ length: 10 }, (_, i) => ({
          ...x.links[0],
          name: `eth${i}`,
          ...(i === 3 && { name: 'lan0.20', card: 'lan0', tag: 20 }),
        }))
        x.warnings = [{ message: 'one' }, { message: 'two' }, { message: 'three' }]
        await route.fulfill({ json: x })
      })
      await page.goto('/')
      await expect(page.locator('main canvas')).toHaveCount(4)
      await expect(page.getByRole('cell', { name: 'lan0 (VLAN 20)' })).toBeVisible()
      await page.screenshot({ path: `${process.env.RESULTS}/pages/${width}@${deviceScaleFactor}-dashboard.png` })
      const main = await page.locator('main').evaluate((e) => [e.scrollHeight - e.clientHeight, e.scrollWidth - e.clientWidth])
      expect(main).toEqual([0, 0])
      const box = await page.locator('main section.section').evaluateAll((all) => all.map((e) => e.getBoundingClientRect().toJSON()))
      const [facts, , features, interfaces, traffic, packets] = box
      const near = (a, b) => expect(Math.abs(a - b)).toBeLessThan(1.5)
      const sheet = await page.locator('.folder').evaluate((e) => e.getBoundingClientRect().toJSON())
      near(facts.left, sheet.left)
      near(interfaces.right, sheet.right)
      near(features.right, traffic.right)
      near(interfaces.left, packets.left)
      near(traffic.left - sheet.left, sheet.right - packets.right)
      near(facts.bottom, features.bottom)
      near(facts.bottom, interfaces.bottom)
      expect(traffic.height).toBeGreaterThan(height / 6)
    })
    test('the settings fit the window', async ({ page }) => {
      await page.setViewportSize({ width, height: height - Math.round(height / 9) })
      const settings = pages.filter((p) => /^\/management\/(system|hostname|time|console|shell)$|advanced|icmp/.test(p))
      for (const path of settings) {
        await page.goto(path)
        await expect(page.getByRole('button', { name: 'Apply' }).first()).toBeVisible()
        if (path.endsWith('shell')) {
          // with all its fields, as a machine whose sign-in is set here
          await page.getByLabel('Sign-in of root').selectOption({ index: 1 })
          await page.getByRole('button', { name: 'Add a key' }).click()
          await page.screenshot({ path: `${process.env.RESULTS}/pages/${width}@${deviceScaleFactor}-shell-full.png` })
        }
        const over = await page.evaluate(() =>
          [document.documentElement, document.querySelector('main')].map((e) => [
            e.scrollHeight - e.clientHeight,
            e.scrollWidth - e.clientWidth,
          ]),
        )
        expect(over, path).toEqual([
          [0, 0],
          [0, 0],
        ])
      }
    })
    test('pages and dialogs have the same measures', async ({ page }) => {
      const seen = { height: new Set(), radius: new Set() }
      const measure = async () => {
        const all = await page.evaluate(() =>
          [...document.querySelectorAll('main :is(.btn, .field), dialog :is(.btn, .field)')]
            .filter((e) => e.checkVisibility() && !e.closest('td, .section-title'))
            .map((e) => [e.getBoundingClientRect().height.toFixed(1), getComputedStyle(e).borderTopLeftRadius]),
        )
        for (const [height, radius] of all) {
          seen.height.add(height)
          seen.radius.add(radius)
        }
      }
      const edge = (e) => e.getBoundingClientRect().left + parseFloat(getComputedStyle(e).paddingLeft)
      for (const [path, button] of [
        ['/definitions/users', 'New user…'],
        ['/protection/firewall/rules', 'New rule…'],
        ['/interfaces/interfaces', 'New interface…'],
      ]) {
        await page.goto(path)
        await expect(page.getByRole('row').nth(1)).toBeVisible()
        // the first button over the list, and what is under it, start on one line
        const left = (await page.locator('main .section .btn').first().boundingBox()).x
        expect(Math.abs((await page.locator('thead th').first().evaluate(edge)) - left), path).toBeLessThan(1)
        // the arrow of a button stands beside its text
        const actions = await page.locator('main tbody .actions-btn').first().boundingBox()
        const arrow = await page.locator('main tbody .actions-btn svg').first().boundingBox()
        expect(arrow.y + arrow.height, 'the arrow of the actions').toBeLessThanOrEqual(actions.y + actions.height)
        // the actions of the chosen lines stand beside the search
        const choose = page.locator('main tbody input[type=checkbox]')
        if (await choose.count()) await choose.first().check()
        await measure()
        await page.getByRole('button', { name: button }).click()
        await measure()
      }
      await page.goto('/management/shell')
      await expect(page.getByRole('button', { name: 'Apply' }).first()).toBeVisible()
      await measure()
      expect([...seen.height], 'one height').toHaveLength(1)
      expect([...seen.radius], 'one corner').toHaveLength(1)
    })
    test('nothing is cut or overlaps', async ({ page }) => {
      test.setTimeout(process.env.CI ? 240_000 : 90_000)
      const wrong = []
      for (const path of pages) {
        await page.goto(path)
        await expect(page.getByRole('navigation', { name: 'Main menu' })).toBeVisible()
        await page.waitForTimeout(150)
        await page.screenshot({ path: `${process.env.RESULTS}/pages/${width}@${deviceScaleFactor}${path.replaceAll('/', '_')}.png` })
        wrong.push(
          ...(await page.evaluate((path) => {
            const out = []
            for (const e of [document.documentElement, document.querySelector('main'), document.querySelector('nav')])
              if (e.scrollWidth > e.clientWidth) out.push(`${path}: ${e.tagName} scrolls ${e.scrollWidth - e.clientWidth}px sideways`)
            // things to click never cover each other
            const boxes = [...document.querySelectorAll('main button, main input, main select, header button')]
              .slice(0, 300)
              .map((e) => [e, e.getBoundingClientRect()])
              .filter(([e, r]) => r.width && r.height && !(r.bottom > (e.closest('.scroller')?.getBoundingClientRect().bottom ?? Infinity)))
            for (const [i, [a, x]] of boxes.entries())
              for (const [b, y] of boxes.slice(i + 1))
                if (!a.contains(b) && x.left < y.right - 1 && y.left < x.right - 1 && x.top < y.bottom - 1 && y.top < x.bottom - 1)
                  out.push(`${path}: ${a.outerHTML.slice(0, 80)} over ${b.outerHTML.slice(0, 80)}`)
            // a cell whose text goes out of it
            for (const e of document.querySelectorAll('main td, main th, main dd, main .btn'))
              if (e.scrollWidth > e.clientWidth + 1) out.push(`${path}: cut: ${e.textContent.trim().slice(0, 60)}`)
            return out
          }, path)),
        )
      }
      expect(wrong).toEqual([])
      for (const [path, button] of [
        ['/protection/firewall/rules', 'New rule…'],
        ['/interfaces/interfaces', 'New interface…'],
        ['/protection/nat/rules', 'New NAT rule…'],
        ['/definitions/users', 'New user…'],
        ['/definitions/networks', 'New network definition…'],
        ['/definitions/time-periods', 'New time period…'],
      ]) {
        await page.goto(path)
        await page.getByRole('button', { name: button }).click()
        const box = await page.getByRole('dialog').boundingBox()
        expect(box.y, button).toBeGreaterThan(0)
        expect(box.y + box.height, button).toBeLessThanOrEqual(height)
        await expect(page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true })).toBeInViewport()
        await page.screenshot({ path: `${process.env.RESULTS}/pages/${width}@${deviceScaleFactor}${path.replaceAll('/', '_')}-form.png` })
      }
    })
  })
}

test('the chosen tab and what is under it are one sheet', async ({ page }) => {
  let seen = 0
  for (const path of [...pages, '/reporting/usage-host?address=10.10.0.10&view=alerts']) {
    await page.goto(path)
    await expect(page.locator('main')).toBeVisible()
    const parts = await page.locator('.tabs').evaluateAll((all) =>
      all.map((tabs) => {
        const tab = tabs.querySelector('.on, .router-link-exact-active')
        let sheet = tabs.nextElementSibling
        while (sheet && !parseFloat(getComputedStyle(sheet).borderTopWidth)) sheet = sheet.firstElementChild
        const first = sheet?.matches('.folder') ? sheet : sheet?.firstElementChild
        const [a, b] = [tab, sheet].map((e) => e && getComputedStyle(e))
        const paint = [first, sheet].map((e) => e && getComputedStyle(e).backgroundColor).find((c) => c && c !== 'rgba(0, 0, 0, 0)')
        return {
          gap: Math.round(sheet?.getBoundingClientRect().top - tabs.getBoundingClientRect().bottom),
          line: a?.borderLeftColor === b?.borderTopColor,
          colour: a?.backgroundColor === paint,
          corner: b?.borderTopLeftRadius,
        }
      }),
    )
    seen += parts.length
    for (const part of parts) expect(part, path).toEqual({ gap: 0, line: true, colour: true, corner: '0px' })
  }
  expect(seen).toBeGreaterThan(30)
})

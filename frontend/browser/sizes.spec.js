import { expect, pages, test } from './console.js'

for (const [width, height, deviceScaleFactor] of [
  [1920, 1080, 1],
  [2560, 1440, 1],
  [3840, 2160, 1],
  [1920, 1080, 2], // 4K with the system at 200%
]) {
  test.describe(`${width}x${height} at ${deviceScaleFactor * 100}%`, () => {
    test.use({ viewport: { width, height }, deviceScaleFactor })
    test('nothing is cut or overlaps', async ({ page }) => {
      test.setTimeout(90_000)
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
              .filter(([, r]) => r.width && r.height)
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

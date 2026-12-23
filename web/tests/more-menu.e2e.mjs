// The ⋯ menu on its own fixture page (tests/fixtures/more-menu.html): its name and state, the keyboard, links, where it opens, and scrolling.
import { chromium, expect } from '@playwright/test'
import { startHarness } from './helpers/harness.mjs'

const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const harness = await startHarness()
const errors = []
async function open(options) {
  const context = await browser.newContext(options)
  const page = await context.newPage()
  page.on('pageerror', e => errors.push(e.message))
  await page.goto(`${harness.url}/tests/fixtures/more-menu.html`)
  return { context, page }
}
try {
  {
    const { context, page } = await open({ viewport: { width: 900, height: 600 } })
    const button = page.getByRole('button', { name: 'Actions for Top', exact: true })
    const menu = page.getByRole('menu', { name: 'Actions for Top', exact: true })
    const item = name => menu.getByRole('menuitem', { name, exact: true })
    await expect(button).toHaveText('⋯')
    await expect(button).toHaveAttribute('aria-haspopup', 'menu')
    await expect(button).toHaveAttribute('aria-expanded', 'false')

    // Keyboard: it opens on the first item, the arrows pass the disabled one, and Escape hands focus back.
    await button.press('Enter')
    await expect(button).toHaveAttribute('aria-expanded', 'true')
    await expect(item('Rename')).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(item('Open the guide')).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(item('Delete')).toBeFocused()
    await expect(item('Export')).toBeDisabled()
    await expect(menu.locator('hr')).toHaveCount(1)
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    await expect(button).toBeFocused()

    // It opens under the button, right edges together, and Delete is in the danger colour.
    await button.click()
    const at = await button.boundingBox(), box = await menu.boundingBox()
    expect(box.y).toBeGreaterThanOrEqual(at.y + at.height)
    expect(Math.abs(box.x + box.width - (at.x + at.width))).toBeLessThanOrEqual(1)
    const colour = name => item(name).evaluate(el => getComputedStyle(el).color)
    expect(await colour('Delete')).not.toBe(await colour('Rename'))
    // A second press closes it.
    await button.click()
    await expect(menu).toHaveCount(0)

    // An action runs once, with the menu closed and focus back on the button.
    await button.click()
    await item('Delete').click()
    await expect(menu).toHaveCount(0)
    await expect(button).toBeFocused()
    expect(await page.evaluate(() => window.__ran)).toEqual(['Delete'])

    // A link is a real link: it goes where it says, and closes the menu.
    await button.click()
    await expect(item('Open the guide')).toHaveAttribute('href', '#guide')
    await item('Open the guide').click()
    await expect(page).toHaveURL(/#guide$/)
    await expect(menu).toHaveCount(0)
    await context.close()
  }

  // The menu does not follow its button, so it closes when the page scrolls the button away, and focus goes back to the
  // button without moving the page. A button that stays where it is keeps its menu.
  {
    const { context, page } = await open({ viewport: { width: 900, height: 600 } })
    const top = page.getByRole('button', { name: 'Actions for Top', exact: true })
    const menus = page.getByRole('menu')
    await top.click()
    await expect(menus).toBeVisible()
    await page.mouse.move(300, 300)
    await page.mouse.wheel(0, 400)
    await expect(menus).toHaveCount(0)
    await expect(top).toBeFocused()
    await expect.poll(() => page.evaluate(() => scrollY)).toBe(400)
    await page.getByRole('button', { name: 'Actions for Foot', exact: true }).click()
    await expect(menus).toBeVisible()
    await page.mouse.wheel(0, 200)
    await expect.poll(() => page.evaluate(() => scrollY)).toBe(600)
    await expect(menus).toBeVisible()
    await context.close()
  }

  // In a window too short for it the menu itself scrolls, and stays open while it does.
  {
    const { context, page } = await open({ viewport: { width: 390, height: 140 } })
    await page.getByRole('button', { name: 'Actions for Top', exact: true }).click()
    const menu = page.getByRole('menu')
    const box = await menu.boundingBox()
    await page.mouse.move(box.x + 40, box.y + 40)
    await page.mouse.wheel(0, 60)
    await expect.poll(() => menu.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    await expect(menu).toBeVisible()
    await context.close()
  }

  // At the foot of a phone's window it opens above the button, on screen, with targets a thumb can hit.
  {
    const { context, page } = await open({ viewport: { width: 390, height: 700 }, hasTouch: true, isMobile: true })
    const button = page.getByRole('button', { name: 'Actions for Foot', exact: true })
    const at = await button.boundingBox()
    expect(at.height).toBeGreaterThanOrEqual(44)
    expect(at.width).toBeGreaterThanOrEqual(44)
    await button.click()
    const menu = page.getByRole('menu', { name: 'Actions for Foot', exact: true })
    await expect(menu).toBeVisible()
    await expect.poll(async () => { const b = await menu.boundingBox(); return b.y >= 0 && b.y + b.height <= at.y && b.x >= 0 && b.x + b.width <= 390 }).toBe(true)
    expect((await menu.getByRole('menuitem', { name: 'Rename' }).boundingBox()).height).toBeGreaterThanOrEqual(44)
    await context.close()
  }
  expect(errors).toEqual([])
  console.log('More menu: named, keyboard driven, links work, it stays clear of its button and closes when the page scrolls.')
} finally {
  await browser.close()
  await harness.close()
}

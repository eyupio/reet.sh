import { chromium, expect } from '@playwright/test'
import { startHarness } from './helpers/harness.mjs'

const harness = await startHarness()
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const errors = []
try {
  const page = await browser.newPage()
  page.on('pageerror', error => errors.push(error.message))
  await page.goto(`${harness.url}/tests/fixtures/gaffer-artwork.html`)
  const portrait = page.getByRole('region', { name: 'Grid portrait' }).locator('.gaffer-avatar')
  const bust = page.getByRole('region', { name: 'Phosphor bust' }).locator('.gaffer-avatar')
  await expect(portrait).toHaveAttribute('data-artwork', 'portrait')
  await expect(bust).toHaveAttribute('data-artwork', 'bust')
  // His face is a drawing of parts, cut out of the ink colour: no picture to load, and nothing beside him loses its clicks.
  for (const avatar of [portrait, bust]) {
    await expect(avatar.locator('image')).toHaveCount(0)
    await expect(avatar.locator('.gaffer-rig .part.brow')).toHaveCount(2)
    expect(await avatar.locator('rect[mask]').getAttribute('pointer-events')).toBe('none')
  }
  for (const [button, scene, row] of [['Greeting', 'greeting', 0], ['Reading', 'reading', 1], ['Tea', 'tea', 2], ['Biscuit', 'biscuit', 0], ['Shrug', 'shrug', 1], ['Steady on', 'huff', 2]]) {
    await page.getByRole('button', { name: button, exact: true }).click()
    await expect(bust).toHaveAttribute('data-artwork', scene)
    expect(Number(await bust.locator('.scene:not(.leaving) .frames').getAttribute('y'))).toBeCloseTo(-row * 1024 / 3)
    const duration = await bust.locator('.scene:not(.leaving) .frames').evaluate(el => parseFloat(getComputedStyle(el).animationDuration) * 1000)
    // A human pace: long enough to read as anticipation, action and settle, short enough not to drag.
    expect(duration).toBeGreaterThanOrEqual(2_400)
    expect(duration).toBeLessThanOrEqual(3_800)
    // Sample anticipation, action, held expression, and the still resting frame after playback.
    for (const [fraction, x] of [[0, 0], [.24, -384], [.5, -768], [.8, -1152], [1.01, -1152]]) {
      expect(await bust.locator('.scene:not(.leaving) .frames').evaluate((el, time) => {
        const [animation] = el.getAnimations(); animation.pause(); animation.currentTime = time
        return new DOMMatrix(getComputedStyle(el).transform).m41
      }, duration * fraction)).toBe(x)
    }
  }
  // A nod or a ponder takes over from the reading sheet and is played by the face itself.
  for (const [button, reaction] of [['Reading nod', 'nod'], ['Reading ponder', 'ponder']]) {
    await page.getByRole('button', { name: button, exact: true }).click()
    await expect(bust).toHaveAttribute('data-artwork', 'bust')
    await expect(bust.locator('.scene:not(.leaving) .gaffer-rig')).toHaveAttribute('data-act', reaction)
  }
  // Every performance of the face moves him, on the bust and on the face alone, and leaves him as it found him.
  await page.getByRole('button', { name: 'Rest', exact: true }).click()
  await page.clock.install()
  for (const [button, act] of [['Wink', 'wink'], ['Eyebrow', 'eyebrow'], ['Whistle', 'whistle'], ['Yawn', 'yawn'], ['Chuckle', 'chuckle'], ['Straighten cap', 'straighten-cap'], ['Doze', 'doze'], ['Thumbs up', 'thumbs-up']]) {
    await page.getByRole('button', { name: button, exact: true }).click()
    for (const avatar of [portrait, bust]) {
      const rig = avatar.locator('.scene:not(.leaving) .gaffer-rig')
      await expect(rig).toHaveAttribute('data-act', act)
      expect(await rig.locator('.part').evaluateAll(parts => parts.some(part => !/^translate\(0px(, 0px)?\)$/.test(part.style.transform))), `${act} moves him`).toBe(true)
    }
    await page.clock.runFor(5_000)
    for (const avatar of [portrait, bust]) await expect(avatar.locator('.scene:not(.leaving) .gaffer-rig')).not.toHaveAttribute('data-act', act)
  }
  await page.getByRole('button', { name: 'Reading', exact: true }).click()
  await page.getByRole('button', { name: 'Pause', exact: true }).click()
  expect(await bust.evaluate(el => el.getAnimations({ subtree: true }).length)).toBe(0)
  expect(await bust.locator('.scene:not(.leaving) .frames').evaluate(el => new DOMMatrix(getComputedStyle(el).transform).m41)).toBe(-1152)
  await page.getByRole('button', { name: 'Resume', exact: true }).click()
  await page.getByRole('button', { name: 'Disable animation', exact: true }).click()
  expect(await bust.evaluate(el => el.getAnimations({ subtree: true }).length)).toBe(0)
  await page.getByRole('button', { name: 'Enable animation', exact: true }).click()
  for (const [button, badge] of [['Error', '.snag'], ['Approval', '.question']]) {
    await page.getByRole('button', { name: button, exact: true }).click()
    await expect(bust).toHaveAttribute('data-artwork', 'bust')
    await expect(bust.locator(badge)).toHaveCount(1)
    await expect(bust.locator('.scene:not(.leaving) .frames')).toHaveCount(0)
  }
  const reduced = await browser.newPage({ reducedMotion: 'reduce' })
  await reduced.goto(`${harness.url}/tests/fixtures/gaffer-artwork.html`)
  for (const scene of ['Greeting', 'Reading', 'Tea', 'Biscuit', 'Shrug', 'Steady on', 'Yawn', 'Whistle', 'Thumbs up']) {
    await reduced.getByRole('button', { name: scene, exact: true }).click()
    expect(await reduced.locator('.gaffer-avatar').evaluateAll(avatars => avatars.every(el => el.getAnimations({ subtree: true }).length === 0))).toBe(true)
  }
  // The stylesheet holds his face still by itself: the page hears of a changed setting a few frames after the browser does.
  expect(await reduced.locator('.gaffer-rig').evaluateAll(rigs => rigs.length > 0 && rigs.every(rig => {
    rig.classList.remove('still')
    return [rig, ...rig.querySelectorAll('.part')].every(part => getComputedStyle(part).transitionProperty === 'none')
  }))).toBe(true)
  expect(errors).toEqual([])
  console.log('Gaffer artwork: both portraits, all six sheets, the eight performances of the face, frame bounds, resting frames, pause, preference, reduced motion and status priority passed.')
} finally {
  await browser.close()
  await harness.close()
}

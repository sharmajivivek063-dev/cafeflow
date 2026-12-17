import { expect, test } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'

test('home, category filter, and option preview work across viewports', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/Good coffee\.\s*Easy days\./)
  await expect(page.getByText('Demo mode · Sample menu and prices')).toBeVisible()
  const hero = page.getByRole('img', { name: /coffee pouring/i })
  await expect.poll(() => hero.evaluate((image: HTMLImageElement) => image.naturalWidth)).toBeGreaterThan(0)
  expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze()).violations).toEqual([])
  await page.getByRole('link', { name: 'Explore the menu' }).click()
  await page.getByRole('button', { name: 'Hot coffee' }).click()
  await page.getByRole('searchbox').fill('coffee')
  await expect(page.getByRole('button', { name: 'Hot coffee' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('link', { name: 'Iced Coffee' })).toHaveCount(0)
  await page.getByRole('link', { name: 'South Indian Filter Coffee' }).click()
  await expect(page.getByRole('heading', { name: 'South Indian Filter Coffee' })).toBeVisible()
  await page.getByRole('radio', { name: /Large/ }).check()
  await expect(page.getByRole('status')).toHaveText('Estimated price ₹85')
  expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze()).violations).toEqual([])
})

test('keyboard users can skip navigation and open the menu', async ({ page }) => {
  await page.goto('/')
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.locator('main')).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Explore the menu' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'The menu.' })).toBeVisible()
  await expect(page.locator('main')).toBeFocused()
})

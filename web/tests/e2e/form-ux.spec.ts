import { expect, type Page } from '@playwright/test'
import { test } from './ui-fixture'

async function setup(page: Page, url: string) {
  await page.goto(url)
  await page.getByLabel('Timezone', { exact: true }).fill('Etc/UTC')
  await page.getByRole('button', { name: 'Confirmar timezone' }).click()
  await expect(page.getByRole('heading', { name: 'Nueva cuenta' })).toBeVisible()
}

test('timezone required and server errors stay next to the input without discarding it', async ({ page, appURL }) => {
  await page.goto(appURL)
  await page.getByRole('button', { name: 'Confirmar timezone' }).click()
  await expect(page.getByLabel('Timezone', { exact: true })).toBeFocused()
  await expect(page.locator('#timezone-error')).toContainText('Escribe')
  await page.getByLabel('Timezone', { exact: true }).fill('not/a-zone')
  await page.getByRole('button', { name: 'Confirmar timezone' }).click()
  await expect(page.getByLabel('Timezone', { exact: true })).toBeFocused()
  await expect(page.getByLabel('Timezone', { exact: true })).toHaveValue('not/a-zone')
  await expect(page.locator('#timezone-error')).toBeVisible()
  await page.getByLabel('Timezone', { exact: true }).fill('Etc/UTC')
  await page.getByRole('button', { name: 'Confirmar timezone' }).click()
  await expect(page.getByRole('heading', { name: 'Nueva cuenta' })).toBeVisible()
})

test('text inputs start empty and remain empty after explicit zero opening', async ({ page, appURL }) => {
  await page.goto(appURL)
  await expect(page.getByLabel('Timezone', { exact: true })).toHaveValue('')
  await expect(page.getByRole('button', { name: 'Usar zona detectada' })).toBeVisible()
  await page.getByRole('button', { name: 'Usar zona detectada' }).click()
  await expect(page.getByLabel('Timezone', { exact: true })).not.toHaveValue('')
  await page.getByRole('button', { name: 'Confirmar timezone' }).click()
  await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('')
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveAttribute('placeholder', 'Ej. 2500.00…')
  await page.getByLabel('Nombre de cuenta').fill('Synthetic zero')
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toBeFocused()
  await expect(page.locator('#opening-amount-error')).toContainText('escribe 0')
  await page.getByLabel('Saldo inicial', { exact: true }).fill('0')
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  await expect(page.locator('.balance')).toHaveText('S/ 0.00')
  await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('')
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveValue('')
})

test('multiple errors focus a linked summary, single error focuses the field and keeps input', async ({ page, appURL }) => {
  await setup(page, appURL)
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  await expect(page.locator('#account-error-summary')).toBeFocused()
  await page.getByRole('link', { name: /Nombre de cuenta:/ }).click()
  await expect(page.getByLabel('Nombre de cuenta')).toBeFocused()
  await page.getByLabel('Nombre de cuenta').fill('Synthetic inline')
  await page.getByLabel('Saldo inicial', { exact: true }).fill('1,2')
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toBeFocused()
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveAttribute('aria-invalid', 'true')
  await expect(page.locator('#opening-amount-error')).toBeInViewport()
  await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('Synthetic inline')
  await page.screenshot({ path: 'test-results/form-inline-error-desktop.png', fullPage: true })
  await page.getByLabel('Saldo inicial', { exact: true }).fill('12.50')
  await expect(page.locator('#opening-amount-error')).toHaveCount(0)
  await expect(page.getByLabel('Saldo inicial', { exact: true })).not.toHaveAttribute('aria-invalid', 'true')
})

test('duplicate name is an inline server error without clearing the remaining values', async ({ page, appURL, request }) => {
  await setup(page, appURL)
  const response = await request.post(`${appURL}/api/accounts`, {
    headers: { 'Idempotency-Key': 'synthetic-existing' },
    data: { name: 'Duplicate', currency: 'USD', kind: 'cash', liquidity: 'liquid', opening: { amount_minor: '0', effective_date: '2026-01-01' } },
  })
  expect(response.status()).toBe(201)
  await page.getByLabel('Nombre de cuenta').fill('Duplicate')
  await page.getByLabel('Moneda', { exact: true }).selectOption('USD')
  await page.getByLabel('Saldo inicial', { exact: true }).fill('25.50')
  await page.getByLabel('Fecha de apertura').fill('2026-01-01')
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  await expect(page.getByLabel('Nombre de cuenta')).toBeFocused()
  await expect(page.locator('#account-name-error')).toContainText('Ya existe')
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveValue('25.50')
  await expect(page.getByLabel('Moneda', { exact: true })).toHaveValue('USD')
  await expect(page.getByLabel('Fecha de apertura')).toHaveValue('2026-01-01')
  await expect(page.getByRole('button', { name: 'Crear cuenta', exact: true })).toBeEnabled()
  await page.getByLabel('Nombre de cuenta').press('Tab')
  await expect(page.locator('#account-name-error')).toBeVisible()
  await page.getByLabel('Nombre de cuenta').fill('Different name')
  await expect(page.locator('#account-name-error')).toHaveCount(0)
})

test('mobile network error is visible at the form and retry preserves the key', async ({ page, appURL }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await setup(page, appURL)
  await page.getByLabel('Nombre de cuenta').fill('Synthetic offline')
  await page.getByLabel('Saldo inicial', { exact: true }).fill('10')
  const keys: string[] = []
  await page.route('**/api/accounts', async route => {
    if (route.request().method() !== 'POST') return route.continue()
    keys.push(route.request().headers()['idempotency-key'])
    if (keys.length === 1) return route.abort('failed')
    await route.continue()
  })
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  await expect(page.locator('#account-request-error')).toBeFocused()
  await expect(page.locator('#account-request-error')).toBeInViewport()
  await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('Synthetic offline')
  await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveValue('10')
  await page.screenshot({ path: 'test-results/form-network-error-mobile.png', fullPage: true })
  await page.getByRole('button', { name: 'Reintentar mismo envío' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Cuenta creada' })).toContainText('Cuenta creada')
  expect(keys).toHaveLength(2)
  expect(keys[0]).toBe(keys[1])
})

test('confirmed creation followed by read failure retries only GET, not POST', async ({ page, appURL }) => {
  await setup(page, appURL)
  let confirmed = false
  let posts = 0
  await page.route('**/api/accounts**', async route => {
    if (route.request().method() === 'POST') {
      posts++
      const response = await route.fetch()
      confirmed = true
      return route.fulfill({ response })
    }
    if (confirmed) return route.fulfill({ status: 503, json: { error: { message: 'Synthetic read failure' } } })
    return route.continue()
  })
  await page.getByLabel('Nombre de cuenta').fill('Synthetic committed')
  await page.getByLabel('Saldo inicial', { exact: true }).fill('100')
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Cuenta creada' })).toContainText('Cuenta creada')
  await expect(page.locator('#created-read-error')).toContainText('ya está registrada')
  await expect(page.getByRole('button', { name: 'Reintentar mismo envío' })).toHaveCount(0)
  await page.unroute('**/api/accounts**')
  await page.getByRole('button', { name: 'Actualizar cuenta creada' }).click()
  await expect(page.locator('.balance')).toHaveText('S/ 100.00')
  expect(posts).toBe(1)
})

test('native selects reserve arrow space, support keyboard and high contrast fallback', async ({ page, appURL }) => {
  await setup(page, appURL)
  const select = page.getByLabel('Moneda', { exact: true })
  await select.focus()
  // Native closed-select typeahead avoids OS-specific popup key sequences.
  await page.keyboard.press('u')
  await page.keyboard.press('Tab')
  await expect(select).toHaveValue('USD')
  expect(await select.evaluate(el => parseFloat(getComputedStyle(el).paddingRight))).toBeGreaterThanOrEqual(40)
  await page.emulateMedia({ forcedColors: 'active', reducedMotion: 'reduce' })
  expect(await select.evaluate(el => getComputedStyle(el).appearance)).toBe('auto')
  await page.setViewportSize({ width: 375, height: 812 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({ path: 'test-results/form-high-contrast-mobile.png', fullPage: true })
})

test('movement confirmation survives a failed history read on mobile', async ({ page, appURL }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await setup(page, appURL)
  await page.getByLabel('Nombre de cuenta').fill('Cuenta sintética')
  await page.getByLabel('Saldo inicial', { exact: true }).fill('10')
  await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
  const form = page.getByRole('form', { name: 'Registrar movimiento' })
  await form.getByLabel('Importe (PEN)').fill('0')
  await form.getByRole('button', { name: 'Registrar gasto' }).click()
  await expect(form.getByLabel('Importe (PEN)')).toBeFocused()
  await form.getByLabel('Importe (PEN)').fill('0.50')
  let posts = 0
  let failRead = true
  await page.route('**/api/accounts/*/events', async route => {
    if (route.request().method() === 'POST') posts++
    else if (failRead) return route.fulfill({ status: 503, json: { error: { message: 'Lectura pendiente' } } })
    await route.continue()
  })
  await form.getByRole('button', { name: 'Registrar gasto' }).click()
  await expect(form.getByRole('status')).toHaveText('Gasto registrado.')
  await expect(form.getByRole('alert')).toBeFocused()
  failRead = false
  await form.getByRole('button', { name: 'Actualizar saldo e historial' }).click()
  await expect(page.locator('.balance')).toHaveText('S/ 9.50')
  await expect(page.locator('#account-detail tbody tr')).toHaveCount(2)
  expect(posts).toBe(1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({ path: 'test-results/movement-mobile.png', fullPage: true })
})

import { expect } from '@playwright/test'
import { test } from './ui-fixture'

test('liquidity explains competing coverage, mixed accounts, inclusive horizon and overdue expectations', async ({ page, appURL, request }) => {
  const post = async (path: string, body: object, key: string) => {
    const response = await request.post(`${appURL}/api${path}`, { data: body, headers: { 'Idempotency-Key': key } })
    expect(response.status(), await response.text()).toBe(201)
    return response.json()
  }
  expect((await request.put(`${appURL}/api/settings`, { data: { timezone: 'Etc/UTC' } })).status()).toBe(200)
  const today = new Date().toISOString().slice(0, 10)
  const tomorrow = new Date(Date.now() + 86400000).toISOString().slice(0, 10)
  const later = new Date(Date.now() + 2 * 86400000).toISOString().slice(0, 10)
  const yesterday = new Date(Date.now() - 86400000).toISOString().slice(0, 10)
  for (const [liquidity, amount] of [['liquid', '20000'], ['reserved', '80000']]) {
    await post('/accounts', { name: `Caja ${liquidity} demo`, currency: 'PEN', kind: 'cash', liquidity, opening: { amount_minor: amount, effective_date: today } }, liquidity)
  }
  const fund = await post('/funds', { name: 'Servicios demo', currency: 'PEN', purpose: 'saving', group: '', target_minor: '', milestone_minor: '' }, 'fund')
  await post('/allocations', { source: '', destination: fund.fund_id, currency: 'PEN', amount_minor: '30000', effective_date: today }, 'allocation')
  for (const [index, [description, kind, amount_minor, date, fund_id]] of [
    ['Primero demo', 'commitment', '8000', yesterday, fund.fund_id],
    ['Segundo demo', 'commitment', '27000', yesterday, fund.fund_id],
    ['Mismo día demo', 'commitment', '5000', tomorrow, ''],
    ['Fuera demo', 'commitment', '1000', later, fund.fund_id],
    ['Atrasado demo', 'expected_income', '900000', yesterday, ''],
    ['Próximo demo', 'expected_income', '900000', tomorrow, ''],
  ].entries()) {
    await post('/plans', { description, kind, amount_minor, date, fund_id, currency: 'PEN', category_id: '', account_id: '' }, `plan-${index}`)
  }
  await page.setViewportSize({ width: 375, height: 740 })
  await page.goto(appURL)
  const panel = page.getByRole('region', { name: 'Liquidez y capacidad de gasto' })
  await expect(panel.getByText(`Horizonte hasta ${tomorrow}, inclusive.`, { exact: false })).toBeVisible()
  await expect(panel.locator('.liquidity-result')).toHaveText('Déficit estimadoS/ -200.00')
  const table = panel.getByRole('region', { name: 'Cobertura de compromisos' })
  await expect(table.getByRole('row', { name: /Primero demo/ })).toContainText('S/ 80.00')
  const second = table.getByRole('row', { name: /Segundo demo/ })
  await expect(second.locator('td').nth(1)).toHaveText('S/ 220.00')
  await expect(second.locator('td').nth(2)).toHaveText('S/ 50.00')
  await expect(table.getByRole('row', { name: /Mismo día demo/ })).toContainText('S/ 50.00')
  await expect(table.getByRole('row', { name: /Fuera demo/ })).toContainText('Fuera del horizonte')
  await panel.getByText('Ingresos esperados del horizonte', { exact: true }).click()
  await expect(panel.getByRole('list', { name: 'Esperados de liquidez' })).toContainText('Atrasado: no fija horizonte')
  await panel.getByLabel('Nuevo buffer (PEN)', { exact: true }).fill('50')
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  await expect(panel.locator('.liquidity-result')).toHaveText('Déficit estimadoS/ -250.00')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await panel.screenshot({ path: 'test-results/liquidity-mobile.png' })
  await page.setViewportSize({ width: 1280, height: 1100 })
  await panel.screenshot({ path: 'test-results/liquidity-desktop.png' })
  await panel.getByLabel('Moneda de liquidez').selectOption('USD')
  await expect(panel.locator('.liquidity-result')).toHaveText('Disponible estimadoUS$ 0.00')
})

test('buffer preserves errors, retries lost responses after reload and only reads after confirmed writes', async ({ page, appURL }) => {
  await page.goto(appURL)
  await page.getByLabel('Timezone', { exact: true }).fill('Etc/UTC')
  await page.getByRole('button', { name: 'Confirmar timezone' }).click()
  const panel = page.getByRole('region', { name: 'Liquidez y capacidad de gasto' })
  await expect(panel.locator('.liquidity-result')).toHaveText('Disponible estimadoS/ 0.00')
  const input = panel.getByLabel('Nuevo buffer (PEN)', { exact: true })
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  await expect(input).toBeFocused()
  await expect(panel.locator('#liquidity-buffer-error')).toBeVisible()
  await input.fill('1.001')
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  await expect(input).toHaveValue('1.001')
  await input.fill('50')
  let posts = 0
  await page.route('**/api/liquidity/buffer', async route => {
    posts++
    expect((await route.fetch()).status()).toBe(201)
    await route.abort()
  }, { times: 1 })
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  await expect(panel.locator('#liquidity-request-error')).toBeFocused()
  await page.reload()
  await expect(input).toHaveValue('50.00')
  await panel.getByRole('button', { name: 'Reintentar buffer pendiente' }).click()
  await expect(panel.getByRole('status')).toHaveText('Buffer guardado. No se movió dinero.')
  await expect(panel.locator('.liquidity-result')).toHaveText('Déficit estimadoS/ -50.00')
  await panel.getByText('Historial del buffer', { exact: true }).click()
  await expect(panel.getByRole('list', { name: 'Versiones del buffer' }).locator('li')).toHaveCount(1)
  let fail = false
  await page.route('**/api/liquidity/buffer', async route => {
    posts++
    const response = await route.fetch()
    fail = true
    await route.fulfill({ response })
  })
  await page.route('**/api/liquidity?*', async route => {
    if (fail) await route.fulfill({ status: 503, contentType: 'application/json', body: '{"error":{"message":"Synthetic read failure"}}' })
    else await route.continue()
  })
  await input.fill('0')
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  await expect(panel.locator('#liquidity-read-warning')).toBeFocused()
  await expect(panel.getByRole('status')).toHaveText('Buffer guardado. No se movió dinero.')
  fail = false
  await panel.getByRole('button', { name: 'Reintentar consulta de liquidez' }).click()
  await expect(panel.locator('#liquidity-read-warning')).toHaveCount(0)
  expect(posts).toBe(2)
  await expect(panel.locator('.liquidity-result')).toHaveText('Disponible estimadoS/ 0.00')
  await panel.getByText('Historial del buffer', { exact: true }).click()
  await expect(panel.getByRole('list', { name: 'Versiones del buffer' }).locator('li')).toHaveCount(2)
})

test('buffer rejects a stale recovered attempt with its values intact, then permits an explicit refresh', async ({ page, appURL, request }) => {
  await page.goto(appURL)
  await page.getByLabel('Timezone', { exact: true }).fill('Etc/UTC')
  await page.getByRole('button', { name: 'Confirmar timezone' }).click()
  const panel = page.getByRole('region', { name: 'Liquidez y capacidad de gasto' })
  const input = panel.getByLabel('Nuevo buffer (PEN)', { exact: true })
  await expect(panel.locator('.liquidity-result')).toBeVisible()
  await input.fill('12.34')
  // This request never reaches the server; a second client changes the buffer.
  await page.route('**/api/liquidity/buffer', route => route.abort(), { times: 1 })
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  await expect(panel.locator('#liquidity-request-error')).toBeFocused()
  expect((await request.post(`${appURL}/api/liquidity/buffer`, {
    data: { currency: 'PEN', amount_minor: '100', version_id: '' }, headers: { 'Idempotency-Key': 'other-client' },
  })).status()).toBe(201)
  await page.reload()
  await panel.getByRole('button', { name: 'Reintentar buffer pendiente' }).click()
  await expect(panel.locator('#liquidity-request-error')).toBeFocused()
  await expect(panel.locator('#liquidity-request-error')).toContainText('El buffer cambió')
  await expect(input).toHaveValue('12.34')
  await expect(input).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Reintentar buffer pendiente' })).toHaveCount(0)
  await panel.getByRole('button', { name: 'Actualizar liquidez', exact: true }).click()
  await expect(panel.locator('.liquidity-result')).toHaveText('Déficit estimadoS/ -1.00')
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  await expect(panel.locator('.liquidity-result')).toHaveText('Déficit estimadoS/ -12.34')
  await panel.getByText('Historial del buffer', { exact: true }).click()
  await expect(panel.getByRole('list', { name: 'Versiones del buffer' }).locator('li')).toHaveCount(2)
})

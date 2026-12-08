import { expect, type Page } from '@playwright/test'

// After planning/plans: liquid 3.50, protected Surplus 3.25, no open plans.
export async function exerciseLiquidity(page: Page) {
  const panel = page.getByRole('region', { name: 'Liquidez y capacidad de gasto' })
  await expect(panel.locator('.liquidity-result')).toHaveText('Disponible estimadoS/ 0.25')
  await panel.getByLabel('Nuevo buffer (PEN)', { exact: true }).fill('1')
  const posted = page.waitForResponse(r => r.url().endsWith('/api/liquidity/buffer') && r.request().method() === 'POST')
  await panel.getByRole('button', { name: 'Guardar buffer', exact: true }).click()
  expect((await posted).status()).toBe(201)
  await expect(panel.getByRole('status')).toHaveText('Buffer guardado. No se movió dinero.')
  await expect(panel.locator('.liquidity-result')).toHaveText('Déficit estimadoS/ -0.75')
  await expect(page.locator('.balance')).toHaveText('S/ 3.50')
  await panel.getByLabel('Moneda de liquidez').selectOption('USD')
  await expect(panel.locator('.liquidity-result')).toHaveText('Disponible estimadoUS$ 0.00')
  await panel.getByLabel('Moneda de liquidez').selectOption('PEN')
  await expect(panel.locator('.liquidity-result')).toHaveText('Déficit estimadoS/ -0.75')
  await panel.getByText('Historial del buffer', { exact: true }).click()
  await expect(panel.getByRole('list', { name: 'Versiones del buffer' }).locator('li')).toHaveCount(1)
}

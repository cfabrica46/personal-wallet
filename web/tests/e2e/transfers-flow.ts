import { expect, type Page } from '@playwright/test'

// Browser writes exercise the real origin/proxy and confirmation path.
export async function exerciseTransfers(page: Page) {
  const base = new URL(page.url()).origin
  const today = (await (await page.request.get(`${base}/api/settings`)).json()).today as string
  const create = async (name: string, amount: string, liquidity: string) => {
    await page.getByLabel('Nombre de cuenta').fill(name)
    await page.getByLabel('Moneda', { exact: true }).selectOption('PEN')
    await page.getByLabel('Liquidez', { exact: true }).selectOption(liquidity)
    await page.getByLabel('Saldo inicial', { exact: true }).fill(amount)
    await page.getByLabel('Fecha de apertura').fill(today)
    await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Cuenta creada' })).toBeVisible()
    await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('')
  }
  await create('Origen traslado demo', '1000', 'liquid')
  await create('Destino traslado demo', '500', 'reserved')
  const panel = page.getByRole('region', { name: 'Transferencias entre cuentas', exact: true })
  await panel.getByLabel('Cuenta origen').selectOption({ label: 'Origen traslado demo · PEN' })
  await panel.getByLabel('Cuenta destino').selectOption({ label: 'Destino traslado demo · PEN' })
  await panel.getByLabel('Importe a transferir (PEN)', { exact: true }).fill('300')
  await panel.getByLabel('Fecha de transferencia').fill(today)
  const before = await (await page.request.get(`${base}/api/wallet/PEN`)).json()
  const liquidityBefore = await (await page.request.get(`${base}/api/liquidity?currency=PEN`)).json()
  await panel.getByRole('button', { name: 'Revisar transferencia' }).click()
  const summary = panel.getByRole('region', { name: 'Resumen de transferencia' })
  await expect(summary).toBeFocused()
  await expect(summary).toContainText('Sale de Origen traslado demo: S/ 300.00')
  await expect(summary).toContainText('Entra en Destino traslado demo: S/ 300.00')
  await expect(summary).toContainText('cambia la liquidez elegible')
  // Preview has no financial side effects.
  expect(await (await page.request.get(`${base}/api/wallet/PEN`)).json()).toEqual(before)
  const response = page.waitForResponse(r => r.url().endsWith('/api/transfers') && r.request().method() === 'POST')
  await panel.getByRole('button', { name: 'Confirmar transferencia', exact: true }).click()
  const posted = await response
  expect(posted.status()).toBe(201)
  const receipt = await posted.json()
  const body = posted.request().postDataJSON()
  const key = posted.request().headers()['idempotency-key']
  await expect(panel.getByRole('status')).toHaveText('Transferencia registrada. No se creó un ingreso ni un gasto.')
  expect(await (await page.request.get(`${base}/api/wallet/PEN`)).json()).toEqual(before)
  const after = await (await page.request.get(`${base}/api/liquidity?currency=PEN`)).json()
  expect(BigInt(after.available_minor)).toBe(BigInt(liquidityBefore.available_minor) - 30000n)
  await page.getByRole('button', { name: /Origen traslado demo/ }).click()
  await expect(page.locator('.balance')).toHaveText('S/ 700.00')
  await expect(page.locator('#account-detail tbody tr').filter({ hasText: 'Transferencia' })).toContainText('Hacia: Destino traslado demo')
  await page.getByRole('button', { name: /Destino traslado demo/ }).click()
  await expect(page.locator('.balance')).toHaveText('S/ 800.00')
  await expect(page.locator('#account-detail tbody tr').filter({ hasText: 'Transferencia' })).toContainText('Desde: Origen traslado demo')
  return { body, key, receipt }
}

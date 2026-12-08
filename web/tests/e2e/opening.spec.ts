import { test, expect } from '@playwright/test'
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { resolve, join } from 'node:path'
import { once } from 'node:events'

test('browser opening, exact money, lost response replay and actual process restart', async ({ page, request }) => {
  const temp = mkdtempSync(join(tmpdir(), 'wallet-e2e-'))
  const serverDir = resolve('../server')
  const binary = join(temp, 'wallet')
  execFileSync('go', ['build', '-o', binary, './cmd/wallet'], { cwd: serverDir })
  let child: ChildProcess | undefined
  let address = '127.0.0.1:0'
  async function start(): Promise<string> {
    child = spawn(binary, ['-db', join(temp, 'synthetic.db'), '-addr', address, '-static', resolve('dist')], { stdio: ['ignore', 'pipe', 'pipe'] })
    return new Promise((resolve, reject) => {
      let output = ''
      let diagnostics = ''
      child!.stderr!.on('data', chunk => { diagnostics += chunk.toString() })
      child!.stdout!.on('data', chunk => {
        output += chunk.toString()
        const found = output.match(/http:\/\/127\.0\.0\.1:\d+/)
        if (found) { address = new URL(found[0]).host; resolve(found[0]) }
      })
      child!.once('error', reject)
      child!.once('exit', code => reject(new Error(`Server exited ${code}: ${diagnostics}`)))
    })
  }
  async function stop() {
    if (child && child.exitCode === null) { const exited = once(child, 'exit'); child.kill('SIGTERM'); await exited }
  }
  try {
    const origin = await start()
    await page.goto(origin)
    await page.getByLabel('Timezone', { exact: true }).fill('Etc/UTC')
    await page.getByRole('button', { name: 'Confirmar timezone' }).click()
    await expect(page.getByRole('heading', { name: 'Nueva cuenta' })).toBeVisible()
    await page.getByLabel('Nombre de cuenta').fill('Synthetic USD')
    await page.getByLabel('Moneda', { exact: true }).selectOption('USD')
    await page.getByLabel('Saldo inicial', { exact: true }).fill('1,2')
    await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
    await expect(page.getByRole('alert')).toContainText('Usa punto decimal')
    expect((await (await request.get(`${origin}/api/accounts`)).json()).length).toBe(0)
    await page.getByLabel('Saldo inicial', { exact: true }).fill('90071992547409.93')
    await page.getByLabel('Fecha de apertura').fill('2026-01-01')
    // Commit on the real server, then lose only the response on the browser side.
    let committed = false
    await page.route('**/api/accounts', async route => {
      if (route.request().method() === 'POST' && !committed) {
        const response = await route.fetch()
        expect(response.status()).toBe(201)
        committed = true
        await route.abort('failed')
      } else { await route.continue() }
    })
    await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
    await expect(page.getByRole('button', { name: 'Reintentar mismo envío' })).toBeVisible()
    await page.reload()
    await page.getByRole('button', { name: 'Reintentar mismo envío' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Cuenta creada' })).toContainText('Cuenta creada')
    await expect(page.locator('.balance')).toHaveText('US$ 90,071,992,547,409.93')
    await expect(page.getByRole('cell', { name: '2026-01-01', exact: true })).toBeVisible()
    expect((await (await request.get(`${origin}/api/accounts`)).json()).length).toBe(1)
    const key = 'e2e-after-restart'
    const data = { name: 'Synthetic zero', currency: 'PEN', kind: 'cash', liquidity: 'liquid', opening: { amount_minor: '0', effective_date: '2026-01-01' } }
    const first = await request.post(`${origin}/api/accounts`, { data, headers: { 'Idempotency-Key': key } })
    expect(first.status()).toBe(201)
    const ids = await first.json()
    let movementKey = ''
    await page.route('**/api/accounts/*/events', async route => {
      if (route.request().method() !== 'POST') return route.continue()
      const key = route.request().headers()['idempotency-key']
      if (movementKey) {
        expect(key).toBe(movementKey)
        return route.continue()
      }
      movementKey = key
      expect((await route.fetch()).status()).toBe(201)
      await route.abort('failed')
    })
    await page.getByLabel('Importe (USD)').fill('0.01')
    await page.getByRole('button', { name: 'Registrar gasto' }).click()
    await expect(page.getByRole('button', { name: 'Reintentar movimiento pendiente' })).toBeEnabled()
    await stop()
    const restarted = await start()
    const replay = await request.post(`${restarted}/api/accounts`, { data, headers: { 'Idempotency-Key': key } })
    expect(replay.status()).toBe(201)
    expect(await replay.json()).toEqual(ids)
    const conflict = await request.post(`${restarted}/api/accounts`, { data: { ...data, name: 'Different' }, headers: { 'Idempotency-Key': key } })
    expect(conflict.status()).toBe(409)
    await page.goto(restarted)
    await page.getByRole('button', { name: /Synthetic USD/ }).click()
    await page.getByRole('button', { name: 'Reintentar movimiento pendiente' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Gasto registrado' })).toContainText('Gasto registrado')
    await expect(page.locator('.balance')).toHaveText('US$ 90,071,992,547,409.92')
    await expect(page.locator('#account-detail tbody tr')).toHaveCount(2)
    await page.getByRole('button', { name: /Synthetic zero/ }).click()
    await expect(page.locator('.balance')).toHaveText('S/ 0.00')
    await expect(page.locator('#account-detail tbody tr')).toHaveCount(1)
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(page.getByRole('heading', { name: 'Nueva cuenta' })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.screenshot({ path: 'test-results/opening-mobile.png', fullPage: true })
  } finally { await stop(); rmSync(temp, { recursive: true, force: true }) }
})

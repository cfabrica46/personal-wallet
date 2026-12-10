import { test, expect } from '@playwright/test'
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { once } from 'node:events'
import { createServer } from 'node:net'
import { exercisePlanning } from './planning-flow'
import { exercisePlans } from './plans-flow'
import { exerciseLiquidity } from './liquidity-flow'
import { exerciseTransfers } from './transfers-flow'

let temporary: string
let binary: string
test.beforeAll(() => {
  temporary = mkdtempSync(join(tmpdir(), 'wallet-origins-'))
  binary = join(temporary, 'wallet')
  execFileSync('go', ['build', '-o', binary, './cmd/wallet'], { cwd: resolve('../server') })
})
test.afterAll(() => rmSync(temporary, { recursive: true, force: true }))

async function freePort(): Promise<number> {
  const socket = createServer()
  socket.listen(0, '127.0.0.1')
  await once(socket, 'listening')
  const port = (socket.address() as { port: number }).port
  await new Promise<void>(resolve => socket.close(() => resolve()))
  return port
}

function start(command: string, args: string[], env = process.env) {
  const child = spawn(command, args, { env, stdio: ['ignore', 'pipe', 'pipe'] })
  const ready = new Promise<string>((resolve, reject) => {
    let output = '', diagnostics = ''
    const timeout = setTimeout(() => reject(new Error(`Local server not ready: ${diagnostics}`)), 15_000)
    child.stdout!.on('data', chunk => {
      output += chunk.toString()
      const url = output.match(/http:\/\/127\.0\.0\.1:\d+/)
      if (url) { clearTimeout(timeout); resolve(url[0]) }
    })
    child.stderr!.on('data', chunk => { diagnostics += chunk.toString() })
    child.once('error', err => { clearTimeout(timeout); reject(err) })
    child.once('exit', code => { clearTimeout(timeout); reject(new Error(`Server exited ${code}: ${diagnostics}`)) })
  })
  return { child, ready }
}
async function stop(child?: ChildProcess) {
  if (child && child.exitCode === null && child.signalCode === null) {
    const exited = once(child, 'exit')
    child.kill('SIGTERM')
    await exited
  }
}

for (const mode of ['static', 'vite'] as const) {
  for (const hostname of ['127.0.0.1', 'localhost']) {
    test(`account creation via ${mode} on ${hostname}`, async ({ page, request }) => {
      const devPort = mode === 'vite' ? await freePort() : 0
      const args = ['-db', join(temporary, `${mode}-${hostname}.db`), '-addr', '127.0.0.1:0', '-static', resolve('dist')]
      if (mode === 'vite') args.push('-dev', '-dev-port', String(devPort))
      let backend = start(binary, args)
      let vite: ReturnType<typeof start> | undefined
      try {
        const backendURL = await backend.ready
        let uiURL = backendURL
        if (mode === 'vite') {
          vite = start(process.execPath, [resolve('node_modules/vite/bin/vite.js'), '--host', '127.0.0.1', '--port', String(devPort), '--strictPort'], {
            ...process.env, NO_COLOR: '1', WALLET_API_TARGET: backendURL,
          })
          uiURL = await vite.ready
        }
        const url = new URL(uiURL)
        url.hostname = hostname
        const response = await page.goto(url.toString())
        expect(response?.status()).toBe(200)
        await page.getByLabel('Timezone', { exact: true }).fill('Etc/UTC')
        const configured = page.waitForResponse(r => r.url().endsWith('/api/settings') && r.request().method() === 'PUT')
        await page.getByRole('button', { name: 'Confirmar timezone' }).click()
        expect((await configured).status()).toBe(200)
        await expect(page.getByRole('heading', { name: 'Nueva cuenta' })).toBeVisible()
        await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('')
        await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveValue('')
        await page.getByLabel('Nombre de cuenta').fill(`Synthetic ${mode} ${hostname}`)
        await page.getByLabel('Saldo inicial', { exact: true }).fill('2500.00')
        await page.getByLabel('Fecha de apertura').fill('2026-01-01')
        const posted = page.waitForResponse(r => r.url().endsWith('/api/accounts') && r.request().method() === 'POST')
        await page.getByRole('button', { name: 'Crear cuenta', exact: true }).click()
        expect((await posted).status()).toBe(201)
        await expect(page.getByRole('status').filter({ hasText: 'Cuenta creada' })).toContainText('Cuenta creada')
        await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('')
        await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveValue('')
        await expect(page.locator('.balance')).toHaveText('S/ 2,500.00')
        await expect(page.locator('#account-detail tbody tr')).toHaveCount(1)
        const amount = page.getByLabel('Importe (PEN)', { exact: true })
        const date = page.getByLabel('Fecha efectiva', { exact: true })
        const kind = page.getByLabel('Tipo de movimiento')
        await amount.fill('180.50')
        await date.fill('2026-01-02')
        await page.getByRole('button', { name: 'Registrar gasto' }).click()
        await expect(page.locator('.balance')).toHaveText('S/ 2,319.50')
        await expect(page.getByRole('row', { name: /Gasto/ })).toContainText('S/ -180.50')
        await kind.selectOption('income')
        await amount.fill('200')
        await date.fill('2026-01-03')
        await page.getByRole('button', { name: 'Registrar ingreso' }).click()
        await expect(page.locator('.balance')).toHaveText('S/ 2,519.50')
        await kind.selectOption('expense')
        await amount.fill('2500')
        await date.fill('2026-01-01')
        await page.getByRole('button', { name: 'Registrar gasto' }).click()
        await expect(amount).toBeFocused()
        await expect(page.locator('#movement-amount-error')).toContainText('2026-01-02')
        await expect(page.locator('#account-detail tbody tr')).toHaveCount(3)
        await date.fill('2026-01-03')
        await page.getByRole('button', { name: 'Registrar gasto' }).click()
        await expect(page.locator('.balance')).toHaveText('S/ 19.50')
        expect((await (await request.get(`${backendURL}/api/accounts`)).json()).length).toBe(1)
        const wallet = page.getByRole('region', { name: 'Cuentas virtuales' })
        await wallet.getByText('Abrir cuenta virtual', {exact:true}).click()
        await wallet.getByLabel('Nombre virtual').fill('Comida demo')
        await wallet.getByLabel('Propósito', {exact:true}).selectOption('monthly')
        await wallet.getByRole('button',{name:'Crear cuenta virtual'}).click()
        await expect(wallet.getByRole('status')).toHaveText('Cuenta virtual creada.')
        await wallet.getByText('Distribuir dinero',{exact:true}).click()
        await wallet.getByLabel('Hacia').selectOption({label:'Comida demo'})
        await wallet.getByLabel('Importe a distribuir').fill('10')
        await wallet.getByLabel('Fecha de distribución').fill('2026-01-04')
        await wallet.getByRole('button',{name:'Registrar distribución'}).click()
        await expect(wallet.getByText('Sobrante · S/ 10.00',{exact:true})).toBeVisible()
        await page.getByLabel('Cargar gasto a').selectOption({label:'Comida demo'})
        await amount.fill('7.50')
        await date.fill('2026-01-05')
        await page.getByRole('button',{name:'Registrar gasto'}).click()
        await expect(page.locator('.balance')).toHaveText('S/ 12.00')
        await expect(wallet.getByText('Sobrante · S/ 2.50',{exact:true})).toBeVisible()
        await wallet.getByLabel('Desde').selectOption({label:'Sobrante'})
        await wallet.getByLabel('Hacia').selectOption({label:'Comida demo'})
        await wallet.getByLabel('Importe a distribuir').fill('2.50')
        await wallet.getByLabel('Fecha de distribución').fill('2026-02-01')
        await wallet.getByRole('button',{name:'Registrar distribución'}).click()
        await wallet.getByText('Comida demo · S/ 0.00',{exact:true}).click()
        const activity = wallet.getByRole('list', {name:'Actividad de Comida demo'})
        await expect(activity.getByText(/2026-02-01 · Reasignación · S\/ 2.50/)).toBeVisible()
        await wallet.getByLabel('Moneda de la billetera').selectOption('USD')
        await wallet.getByText('Abrir cuenta virtual',{exact:true}).click()
        await wallet.getByLabel('Nombre virtual').fill('Salud demo')
        await wallet.getByLabel('Meta en USD').fill('100000')
        await wallet.getByLabel('Intervalo de hitos').fill('20000')
        await wallet.getByRole('button',{name:'Crear cuenta virtual'}).click()
        await wallet.getByText('Salud demo · US$ 0.00',{exact:true}).click()
        await expect(wallet.getByText(/Faltan US\$ 100,000.00.*Próximo hito: US\$ 20,000.00/)).toBeVisible()
        await wallet.getByLabel('Grupo de Salud demo').fill('Ahorro demo')
        await wallet.getByRole('button',{name:'Guardar grupo'}).click()
        await expect(wallet.getByText('Ahorro continuo. Ahorro demo',{exact:true})).toBeVisible()
        const budgets = page.getByRole('region', { name: 'Presupuestos mensuales' })
        await budgets.getByText('Gestionar categorías de gasto', { exact: true }).click()
        await budgets.getByLabel('Nombre de categoría', { exact: true }).fill('Comida categoría demo')
        await budgets.getByRole('button', { name: 'Crear categoría', exact: true }).click()
        await expect(budgets.getByRole('status').filter({ hasText: 'Categoría creada.' })).toHaveText('Categoría creada.')
        await budgets.getByLabel('Mes del presupuesto').fill('2026-01')
        await budgets.getByText('Configurar límite mensual', { exact: true }).click()
        await budgets.getByLabel('Categoría del presupuesto', { exact: true }).selectOption({ label: 'Comida categoría demo' })
        await budgets.getByLabel('Límite mensual (PEN)', { exact: true }).fill('5')
        await budgets.getByRole('button', { name: 'Guardar límite mensual' }).click()
        await expect(budgets.getByRole('status').filter({ hasText: 'Límite mensual guardado.' })).toHaveText('Límite mensual guardado.')
        await page.getByLabel('Cargar gasto a').selectOption('')
        await page.getByLabel('Categoría del gasto (opcional)').selectOption({ label: 'Comida categoría demo' })
        await amount.fill('8')
        await date.fill('2026-01-06')
        await page.getByRole('button', { name: 'Registrar gasto', exact: true }).click()
        await expect(page.locator('.balance')).toHaveText('S/ 4.00')
        const budgetRow = budgets.getByRole('row', { name: /Comida categoría demo/ })
        await expect(budgetRow).toContainText('S/ 8.00')
        await expect(budgetRow).toContainText('S/ -3.00')
        await expect(budgetRow).toContainText('Límite excedido')
        await budgets.getByLabel('Moneda del presupuesto').selectOption('USD')
        await expect(budgets.getByRole('row', { name: /Comida categoría demo/ })).toContainText('Sin presupuesto')
        await expect(budgets.getByRole('row', { name: /Comida categoría demo/ })).toContainText('US$ 0.00')
        await exercisePlanning(page)
        await exercisePlans(page)
        await exerciseLiquidity(page)
        const transfer = await exerciseTransfers(page)
        // Real restart on the original bound port keeps Vite's proxy target valid.
        const restartArgs = args.map(a => a === '127.0.0.1:0' ? new URL(backendURL).host : a)
        await stop(backend.child)
        backend = start(binary, restartArgs)
        await backend.ready
        await page.reload()
        await page.getByRole('button', { name: /Origen traslado demo/ }).click()
        await expect(page.locator('.balance')).toHaveText('S/ 700.00')
        const replay = await page.evaluate(async ({ body, key }) => {
          const r = await fetch('/api/transfers', { method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': key }, body: JSON.stringify(body) })
          return { status: r.status, body: await r.json() }
        }, transfer)
        expect(replay).toEqual({ status: 201, body: transfer.receipt })
        await expect(page.locator('#account-detail tbody tr')).toHaveCount(2)
      } finally {
        await stop(vite?.child)
        await stop(backend.child)
      }
    })
  }
}

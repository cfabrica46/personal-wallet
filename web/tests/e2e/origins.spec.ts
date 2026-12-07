import { test, expect } from '@playwright/test'
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { once } from 'node:events'
import { createServer } from 'node:net'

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
      const backend = start(binary, args)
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
        await expect(page.getByRole('status')).toContainText('Cuenta creada')
        await expect(page.getByLabel('Nombre de cuenta')).toHaveValue('')
        await expect(page.getByLabel('Saldo inicial', { exact: true })).toHaveValue('')
        await expect(page.locator('.balance')).toHaveText('S/ 2,500.00')
        await expect(page.locator('tbody tr')).toHaveCount(1)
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
        await expect(page.locator('tbody tr')).toHaveCount(3)
        await date.fill('2026-01-03')
        await page.getByRole('button', { name: 'Registrar gasto' }).click()
        await expect(page.locator('.balance')).toHaveText('S/ 19.50')
        expect((await (await request.get(`${backendURL}/api/accounts`)).json()).length).toBe(1)
      } finally {
        await stop(vite?.child)
        await stop(backend.child)
      }
    })
  }
}

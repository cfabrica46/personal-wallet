import { test as base, expect } from '@playwright/test'
import { execFileSync, spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { once } from 'node:events'

// Isolated synthetic application for UI regressions; never uses the owner's DB.
export const test = base.extend<{ appURL: string }>({
  page: async ({ page }, use) => {
    const errors: Error[] = []
    page.on('pageerror', error => errors.push(error))
    await use(page)
    expect(errors, 'No uncaught browser exceptions').toEqual([])
  },
  appURL: async ({}, use) => {
    const temporary = mkdtempSync(join(tmpdir(), 'wallet-ux-'))
    const binary = join(temporary, 'wallet')
    execFileSync('go', ['build', '-o', binary, './cmd/wallet'], { cwd: resolve('../server') })
    const child = spawn(binary, ['-db', join(temporary, 'synthetic.db'), '-addr', '127.0.0.1:0', '-static', resolve('dist')], { stdio: ['ignore', 'pipe', 'pipe'] })
    try {
      const url = await new Promise<string>((resolve, reject) => {
        let stdout = '', stderr = ''
        const timeout = setTimeout(() => reject(new Error(`Server not ready: ${stderr}`)), 15_000)
        child.stdout.on('data', chunk => {
          stdout += chunk.toString()
          const found = stdout.match(/http:\/\/127\.0\.0\.1:\d+/)
          if (found) { clearTimeout(timeout); resolve(found[0]) }
        })
        child.stderr.on('data', chunk => { stderr += chunk.toString() })
        child.once('error', error => { clearTimeout(timeout); reject(error) })
        child.once('exit', code => { clearTimeout(timeout); reject(new Error(`Server exited ${code}: ${stderr}`)) })
      })
      await use(url)
    } finally {
      if (child.exitCode === null && child.signalCode === null) {
        const exited = once(child, 'exit')
        child.kill('SIGTERM')
        await exited
      }
      rmSync(temporary, { recursive: true, force: true })
    }
  },
})

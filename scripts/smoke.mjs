import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { copyFile, mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'
import { createInterface } from 'node:readline'

const source = process.argv[2]
const dir = await mkdtemp(join(tmpdir(), 'Quiz Night '))
const binary = join(dir, basename(source))
try {
  await copyFile(source, binary)
  const app = spawn(binary, ['-no-browser', '-no-recovery'], { cwd: dir, stdio: ['ignore', 'pipe', 'inherit'] })
  const closed = once(app, 'close')
  const timeout = setTimeout(() => app.kill(), 15000)
  try {
    const lines = createInterface({ input: app.stdout })
    const { value: url } = await lines[Symbol.asyncIterator]().next()
    assert.match(url, /^http:\/\/127\.0\.0\.1:\d+\/$/)
    const page = await fetch(url)
    assert.equal(page.status, 200)
    const html = await page.text()
    assert.match(html, /<title>Quiz Night<\/title>/)
    const assets = [...html.matchAll(/(?:src|href)="([^"]+)"/g)].map(match => match[1])
    for (const ext of ['.js', '.css']) assert(assets.some(path => path.endsWith(ext)))
    for (const path of assets) {
      const target = new URL(path, url)
      assert.equal(target.origin, new URL(url).origin)
      const response = await fetch(target)
      assert.equal(response.status, 200)
      assert((await response.text()).length > 0)
    }
    console.log('Standalone launch and embedded assets verified')
  } finally {
    clearTimeout(timeout)
    app.kill()
    await closed
  }
} finally {
  await rm(dir, { recursive: true, force: true })
}

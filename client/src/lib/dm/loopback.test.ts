import { describe, expect, it } from 'vitest'
import { isLoopback } from './dm.svelte'

describe('isLoopback', () => {
  it('spots this-machine hosts', () => {
    for (const h of ['127.0.0.1:7700', 'localhost:7711', '[::1]:7700', '127.5.0.1:1']) expect(isLoopback(h)).toBe(true)
    for (const h of ['myserver.example-tailnet.ts.net:7700', '100.64.0.5:7700', '[fe80::1]:7700']) expect(isLoopback(h)).toBe(false)
  })
})

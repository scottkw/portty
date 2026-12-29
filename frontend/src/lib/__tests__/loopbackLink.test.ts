import { describe, it, expect } from 'vitest'
import { opensLoopback } from '../loopbackLink'

describe('opensLoopback (SSHT-09)', () => {
  const loopback = [
    'localhost', 'LOCALHOST', 'localhost.', 'app.localhost', '127.0.0.1', '127.1', '2130706433', '0x7f000001',
    '0.0.0.0', '[::1]', '[::]', '[::ffff:127.0.0.1]', '[::ffff:0.0.0.0]', '%6cocalhost', 'ｌｏｃａｌｈｏｓｔ',
  ]

  it.each(loopback)('%s is this machine, in every shape of address', (host) => {
    for (const uri of [
      `http://${host}`, `https://${host}`, `http://${host}:8000`, `http://user:pw@${host}/`,
      `https://${host}:8443/path?q=1#f`, `http://${host}:3000/).`,
    ]) {
      expect(opensLoopback(uri), uri).toBe(true)
    }
  })

  it('counts an address that cannot be parsed', () => {
    for (const uri of ['', 'http://', 'http://[::1', 'http://exa mple.com', 'localhost:8000']) {
      // "localhost:8000" parses as a scheme with no host: not a web address either way.
      expect(opensLoopback(uri), uri).toBe(uri !== 'localhost:8000')
    }
  })

  it('counts a backslash: macOS opens localhost where the browser parser sees evil.com', () => {
    expect(opensLoopback('http://evil.com\\@localhost:8080/x')).toBe(true)
  })

  it.each([
    'http://example.com', 'https://example.com:8443/localhost', 'http://128.0.0.1/', 'http://localhost.example.com/',
    'http://notlocalhost/', 'http://127.0.0.1.example.com/', 'http://localhost@example.com/', 'mailto:someone@example.com',
    'http://[2001:db8::1]', 'http://[2001:db8::1]:8000/x', 'http://example.com:8000).',
  ])('%s is another machine', (uri) => {
    expect(opensLoopback(uri)).toBe(false)
  })
})

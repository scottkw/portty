/**
 * Phase 28 (SSHT-09): whether a link names the viewer's own machine, so that a
 * link an SSH server prints or hides can't reach a service on it.
 *
 * Not classifyLoopbackUrl: it knows only plain http and fixed spellings, and is
 * pinned to a Go twin.
 */
import { trimLinkTail } from './localhostUrl'

// The URL parser has already folded short, decimal, hexadecimal and full-width forms.
const LOOPBACK = /^(?:(?:.*\.)?localhost\.?|127\.\d+\.\d+\.\d+|0\.0\.0\.0|\[::1?\]|\[::ffff:(?:7f[0-9a-f]{2}:[0-9a-f]{1,4}|0:0)\])$/

function hostOf(uri: string): string | null {
  try {
    return new URL(uri).hostname
  } catch {
    return null
  }
}

/** Also true for an address that can't be parsed: macOS might still repair it into a localhost one. */
export function opensLoopback(uri: string): boolean {
  // The browser's parser reads "\" as "/" and macOS's doesn't, so they can see different hosts.
  if (uri.includes('\\')) return true
  // The untrimmed text second: trimming takes the "]" off a bare IPv6 address.
  const host = hostOf(trimLinkTail(uri)) ?? hostOf(uri)
  return host === null || LOOPBACK.test(host)
}

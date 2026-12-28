// A strong password from the chance of the browser made for keys. No characters that look alike: it may be read aloud.
export const alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789-_.+'

export function newPassword(length = 20, random = (a) => crypto.getRandomValues(a)) {
  const fair = 256 - (256 % alphabet.length) // a byte above it would favour the first characters
  let out = ''
  while (out.length < length)
    for (const b of random(new Uint8Array(32))) if (b < fair && out.length < length) out += alphabet[b % alphabet.length]
  return out
}

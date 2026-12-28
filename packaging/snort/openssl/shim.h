// The few functions of OpenSSL that Snort calls, over GnuTLS. Snort is GPL version 2 only and has no exception for
// OpenSSL 3, whose licence is Apache 2.0; GnuTLS and what it needs may be used under terms that fit the GPL 2.
// Licence of this file: GPL version 2, as Snort.
#pragma once
#include <cstring>
#include <gnutls/crypto.h>
#include <gnutls/gnutls.h>

#define SSLEAY_VERSION 0
#define OPENSSL_INIT_LOAD_CONFIG 0
inline int OPENSSL_init_crypto(unsigned long, const void*) { return gnutls_global_init() == 0; }
inline const char* OpenSSL_version(int) { return "GnuTLS (in the place of OpenSSL)"; }
inline int CRYPTO_memcmp(const void* a, const void* b, size_t n) { return gnutls_memcmp(a, b, n); }
inline int RAND_bytes(unsigned char* to, int n) { return gnutls_rnd(GNUTLS_RND_KEY, to, n) == 0; }

using EVP_MD = gnutls_digest_algorithm_t;
struct EVP_MD_CTX { gnutls_hash_hd_t hash = nullptr; unsigned size = 0; };
inline EVP_MD EVP_md5() { return GNUTLS_DIG_MD5; }
inline EVP_MD EVP_sha256() { return GNUTLS_DIG_SHA256; }
inline EVP_MD EVP_sha512() { return GNUTLS_DIG_SHA512; }

inline void EVP_drop(EVP_MD_CTX* c) { if (c->hash) gnutls_hash_deinit(c->hash, nullptr); c->hash = nullptr; }
inline EVP_MD_CTX* EVP_MD_CTX_new() { return new EVP_MD_CTX; }
inline void EVP_MD_CTX_free(EVP_MD_CTX* c) { if (c) { EVP_drop(c); delete c; } }
inline int EVP_DigestInit_ex(EVP_MD_CTX* c, EVP_MD md, const void*)
{
    if (!c) return 0;
    EVP_drop(c);
    c->size = gnutls_hash_get_len(md);
    return gnutls_hash_init(&c->hash, md) == 0;
}
inline int EVP_DigestUpdate(EVP_MD_CTX* c, const void* data, size_t n)
{ return c && c->hash && (n == 0 || gnutls_hash(c->hash, data, n) == 0); }
inline int EVP_DigestFinal_ex(EVP_MD_CTX* c, unsigned char* to, unsigned* n)
{
    if (!c || !c->hash) return 0;
    gnutls_hash_output(c->hash, to);
    if (n) *n = c->size;
    return 1;
}
inline int EVP_MD_CTX_copy_ex(EVP_MD_CTX* to, const EVP_MD_CTX* from)
{
    EVP_drop(to);
    to->size = from->size;
    to->hash = from->hash ? gnutls_hash_copy(from->hash) : nullptr;
    return to->hash != nullptr;
}
inline unsigned char* HMAC(EVP_MD md, const void* key, int k, const unsigned char* data, size_t n, unsigned char* to, unsigned* size)
{
    if (gnutls_hmac_fast(static_cast<gnutls_mac_algorithm_t>(md), key, k, data, n, to) != 0) return nullptr;
    if (size) *size = gnutls_hash_get_len(md);
    return to;
}
// as in OpenSSL, the length counts the padding: always a multiple of 3
inline int EVP_DecodeBlock(unsigned char* to, const unsigned char* from, int n)
{
    gnutls_datum_t in = { const_cast<unsigned char*>(from), static_cast<unsigned>(n) }, out = { nullptr, 0 };
    if (n % 4 || gnutls_base64_decode2(&in, &out) != 0) return -1;
    memcpy(to, out.data, out.size);
    int size = (out.size + 2) / 3 * 3;
    gnutls_free(out.data);
    return size;
}

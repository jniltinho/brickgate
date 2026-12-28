"""Our changes to Snort: GnuTLS in the place of OpenSSL, and no raw socket. Every replacement has to match once, or the build stops."""
import pathlib, re, sys

root = pathlib.Path(sys.argv[1])


def change(name, *pairs):
    file = root / name
    text = file.read_text()
    for old, new in pairs:
        text, n = re.subn(old, lambda _: new, text, flags=re.S)
        if n != 1:
            sys.exit(f"{name}: {n} matches for {old[:50]}")
    file.write_text("// Changed by BrickGate, see packaging/snort/patch.py there.\n" + text if name.endswith(".cc") else text)


READ = '''gnutls_x509_crt_t cert = nullptr;

        int cert_len = ntoh3(data);
        data += 3;
        len -= 3;
        if (len < cert_len)
            break;

        const gnutls_datum_t der = { const_cast<uint8_t*>(data), static_cast<unsigned>(cert_len) };
        data += cert_len;
        len -= cert_len;
        if (gnutls_x509_crt_init(&cert) != 0)
            break;
        if (gnutls_x509_crt_import(cert, &der, GNUTLS_X509_FMT_DER) != 0)
        {
            gnutls_x509_crt_deinit(cert);
            break;
        }

        auto name = [&](char*& to, int& to_len, int (*get)(gnutls_x509_crt_t, gnutls_datum_t*, unsigned))
        {
            gnutls_datum_t dn = { nullptr, 0 };
            if (to or get(cert, &dn, 0) != 0)
                return;
            to_len = dn.size;
            to = ssl_strdup_strip_nulls(reinterpret_cast<const char*>(dn.data), dn.size, found_null);
            if (found_null)
                result = ParseResult::EMBEDDED_NULL_FIELD;
            gnutls_free(dn.data);
        };
        name(server_cert_data->issuer_info, server_cert_data->issuer_info_strlen, gnutls_x509_crt_get_issuer_dn3);
        name(server_cert_data->subject_info, server_cert_data->subject_info_strlen, gnutls_x509_crt_get_dn3);

        auto field = [&](char*& to, int& to_len, const char* oid, bool host)
        {
            char text[1024];
            size_t size = sizeof(text);
            if (to or gnutls_x509_crt_get_dn_by_oid(cert, oid, 0, 0, text, &size) != 0 or size < 1)
                return;
            const char* from = text;
            if (host and size > 2 and text[0] == '*' and text[1] == '.')
            {
                from += 2; // remove leading *.
                size -= 2;
            }
            to_len = size;
            to = ssl_strdup_strip_nulls(from, size, found_null);
            if (found_null)
                result = ParseResult::EMBEDDED_NULL_FIELD;
        };
        field(common_name, common_name_len, GNUTLS_OID_X520_COMMON_NAME, true);
        field(org_unit, org_unit_len, GNUTLS_OID_X520_ORGANIZATIONAL_UNIT_NAME, false);

        gnutls_x509_crt_deinit(cert);'''

change("src/protocols/ssl.cc",
       (r"#include <openssl/ssl\.h>\n#include <openssl/x509\.h>", "#include <gnutls/x509.h>"),
       (r"SSL_CTX\* global_ssl_ctxt = nullptr;\nSSL\* global_ssl = nullptr;\n", ""),
       (r"X509\* cert = nullptr;.*?\n        X509_free\(cert\);(?=\n    }\n\n    if \(common_name\))", READ))
change("cmake/include_libraries.cmake", (r"find_package\(OpenSSL[^)]*\)", "pkg_check_modules(GNUTLS REQUIRED gnutls)\nset(OPENSSL_CRYPTO_LIBRARY ${GNUTLS_LINK_LIBRARIES})"))
# Without this it ends when it may not open a raw socket, which only the answers to an attacker need. We send none.
change("src/packet_io/active.cc", (r'FatalError\("%s: can.t open ip\\n", "Active response"\);', "return false;"))

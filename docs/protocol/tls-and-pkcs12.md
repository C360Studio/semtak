# TLS and PKCS#12

Tags and source keys are explained in [README.md](README.md).

## TLS on the stream

- The client always presents a certificate; ATAK refuses to set up a TLS stream without one `[P: A]`. TAK Server requires one `[P: T]`.
- **Versions:** ATAK lets its TLS library negotiate and sets no limits of its own `[P: A]`. That library is a fork of OpenSSL 3.0 `[P: A]`, so TLS 1.2 and 1.3 are available `[I]`. TAK Server's default is TLS 1.2 and 1.3 `[P: T]`. bbops requires 1.2 or later `[P: B]`.
- **Ciphers:** ATAK sets no cipher list on the stream, so it offers the library's defaults `[P: A]`. OpenSSL 3.6.3's defaults are `[M]`:
  - TLS 1.3: AES-256-GCM, ChaCha20-Poly1305, AES-128-GCM.
  - TLS 1.2: ECDHE (ECDSA and RSA) and DHE-RSA with AES-GCM, ChaCha20-Poly1305 and AES-CBC; then plain RSA key exchange with AES.

  The defaults of 3.0 should be close to this `[I]`. They include the ECDHE AES-GCM suites that Go offers for TLS 1.2 `[I]`.
- No ALPN is set on the TLS stream; ATAK uses the name `takstream` for its QUIC transport `[P: A]`.

ATAK's **HTTPS** calls to the server differ: they exclude ECDHE for TLS 1.2 `[P: A]`, leaving only DHE-RSA and plain RSA key exchange there `[M]`. Go's TLS has no DHE suites, and plain RSA key exchange is off by default, so a Go HTTPS server would reach ATAK only over TLS 1.3 `[I]`. This matters from Tier 2, not to the 8089 stream.

## Keys

- Every source uses RSA. TAK Server's scripts create 2048-bit RSA keys and SHA-256 signatures for the authority, servers and clients, and ATAK generates 2048-bit RSA for its own certificate `[P: T, A]`.
- EC keys: nothing in ATAK's stream code rejects them `[P: A]`, and no source shows them working.

TAK Server's certificate profiles `[P: T]`:

| Certificate | Lifetime | Extensions, all critical |
| --- | --- | --- |
| Root | 3652 days | `CA:TRUE`; key usage certificate and CRL signing |
| Issuing authority | 730 days | as the root |
| Server | 730 days | `CA:FALSE`; digital signature, key encipherment; extended usage client **and** server authentication. Its name is also given as a subject alternative name, IP or DNS (not critical) |
| Client | 730 days | `CA:FALSE`; digital signature, key encipherment; extended usage client authentication |

The client certificate's common name is the user name `[P: T]`.

## What the client verifies

**ATAK, on the stream** `[P: A]`:

- It builds a chain from the server's certificate using **only the certificates in its trust store**. Intermediates the server sends in the handshake are ignored.
- It does not compare the certificate with the host name or address. This is deliberate.
- It states no required purpose, so the extended key usage is not checked `[I]`. Validity dates are checked `[I]`.

OpenSSL, given no extra certificates, rejects a server certificate issued by an intermediate when the trust store holds only the root, and also when it holds only the intermediate. It accepts it when the store holds both `[M]`.

**For SemTak:** with a root and an issuing authority (#7), the trust store given to clients must contain **both** certificates.

**bbops** uses Go's normal verification: the chain must lead to its CA file, and the certificate must match the configured server name `[P: B]`. Go reads only subject alternative names, so the server certificate must carry every address or name that bbops is configured with `[I]`.

**iTAK and WinTAK:** not confirmed.

## What the server must allow for

ATAK sends **only its own certificate**, without the issuing authority, even when its PKCS#12 file contains the chain `[P: A]`. The server must already hold the issuing certificate to verify clients `[I]`.

## PKCS#12 files

ATAK takes two files: the client identity and the trust store `[P: A]`.

| | Client identity | Trust store |
| --- | --- | --- |
| Must contain | One certificate and its private key | One or more CA certificates |
| Must not contain | | A private key with a matching certificate: that certificate is set aside and **not** trusted |
| Error if wrong | "No certificate" or "no private key" | "No CA certificate chain" |

All `[P: A]`.

- **Encryption:** use the old algorithms. TAK Server's scripts ask OpenSSL 3 for its legacy mode `[P: T]`, and so does OpenTAKServer `[S: O]`. ATAK writes its own files with 3DES for the key, 40-bit RC2 for the certificates and a SHA-1 MAC, because the Java library it uses did not support the newer defaults `[P: A]`.

  | | Key | Certificates | MAC |
  | --- | --- | --- | --- |
  | Legacy, what clients expect `[M]` | PBE SHA-1 and 3-key 3DES | PBE SHA-1 and 40-bit RC2 | SHA-1, 2048 rounds |
  | OpenSSL 3 default, not confirmed `[M]` | PBES2, AES-256-CBC | PBES2, AES-256-CBC | SHA-256, 2048 rounds |

  ATAK loads the legacy algorithms explicitly `[P: A]`. TAK Server's scripts offer an AES-256 and SHA-256 variant, and for the trust store then also write a legacy copy `[P: T]`. This encryption is weak: treat the file as if it were unprotected `[I]`.
- **Aliases:** ATAK's stream does not look at aliases (friendly names) `[P: A]`. TAK Server names the client entry after the user, and the trust store entry after the authority `[P: T]`.
- **Passwords:** each file has its own, given in the preferences. The TAK convention, and the default in TAK Server's scripts, is `atakatak` for both `[P: T]`. A wrong password is reported separately from a damaged file `[P: A]`. Empty passwords are not confirmed.
- Java outside Android may not treat plain certificate entries in a PKCS#12 file as trusted. This does not affect ATAK `[I]`.

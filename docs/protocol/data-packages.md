# Onboarding data packages

Tags and source keys are explained in [README.md](README.md). A package is a zip with three payload files: a preference file, the trust store and the client identity (see [tls-and-pkcs12.md](tls-and-pkcs12.md#pkcs12-files)). It contains a private key and its password.

## The manifest

An XML file whose path in the zip is `MANIFEST/manifest.xml`. ATAK finds it by that ending, with that capitalisation `[P: A]`.

- Root `MissionPackageManifest` with `version="2"` `[P: A]`.
- `Configuration` holds `Parameter` elements with `name` and `value`. `uid` and `name` are required `[P: A]`.
- `Contents` holds one `Content` per payload file, with `zipEntry` (the exact path in the zip) and optional `ignore`, `false` for a file to import `[P: A]`.

| Parameter | Effect in ATAK `[P: A]` |
| --- | --- |
| `uid`, `name` | Identify the package |
| `onReceiveImport` | Import the contents. Default `true` |
| `onReceiveDelete` | Delete the zip after importing. Default `false`; connection packages set `true` `[S: O, F, W2, W3]` |

Without a valid manifest ATAK treats the file as a plain zip and still tries to import its files `[P: A]`.

## The preference file

The name must end in `.pref`. ATAK checks the first 8192 characters for `<preferences` and `<entry key` `[P: A]`. Root `preferences`; under it, `preference` elements with `version="1"` and a `name`; in each, `entry` elements with `key`, `class` and a text value `[P: A]`.

`class` is one of these exact strings `[P: A]`: `class java.lang.String`, `class java.lang.Boolean`, `class java.lang.Integer`, `class java.lang.Long`, `class java.lang.Float`.

### Connection keys: `preference name="cot_streams"`

`N` counts from 0. All `[P: A]`:

| Key | Class | Value |
| --- | --- | --- |
| `count` | Integer | Number of connections. Without it none are read |
| `descriptionN` | String | Name shown to the user |
| `enabledN` | Boolean | `true` to connect. Missing means `false` |
| `connectStringN` | String | `host:port:ssl`. This form cannot hold an IPv6 address, as the value is split at each colon |
| `caLocationN` | String | Trust store, `cert/<file name>` |
| `caPasswordN` | String | Its password |
| `certificateLocationN` | String | Client identity, `cert/<file name>` |
| `clientPasswordN` | String | Its password |
| `useAuthN`, `cacheCredsN` | Boolean, String | User name and password login; not used with a client certificate |
| `enrollForCertificateWithTrustN`, `enrollUseTrustN`, `expirationN` | Boolean, Boolean, Long | Enrolment (Tier 2). |

### Application keys: `preference name="com.atakmap.app_preferences"`

ATAK also accepts `com.atakmap.civ_preferences` here `[P: A]`.

| Key | Class | Value |
| --- | --- | --- |
| `caLocation`, `caPassword`, `certificateLocation`, `clientPassword` | String | The same four values without a number: the older form, applied to the default connection or to the one being added `[P: A]` |
| `displayServerConnectionWidget` | Boolean | `true` shows the connection status `[S: O, F, W1]` |
| `locationCallsign`, `locationTeam`, `atakRoleType` | String | Callsign, team colour, role `[S: W1, Y]` |

### Where the certificates are found

ATAK files every `.p12` under its `cert` folder whatever its path in the zip, then resolves `cert/<file name>` from its own data folder `[P: A]`. So the location is always `cert/…`, even when the zip folder has another name. The file name must match exactly.

After a successful import ATAK deletes the certificate files and removes the passwords and locations from the saved preferences `[P: A]`.

## Layouts

### ATAK

Confirmed from ATAK's importer `[P: A]`; the folder name is free.

```text
MANIFEST/manifest.xml
<folder>/<name>.pref
<folder>/<truststore>.p12
<folder>/<user>.p12
```

Use the numbered connection keys.

### iTAK

Secondary sources only. Files at the top of the zip, with no folder:

```text
config.pref
<truststore>.p12
<user>.p12
```

| Source | Manifest | Certificate keys | Location value |
| --- | --- | --- | --- |
| OpenTAKServer `[S: O]` | none | unnumbered, application block | `cert/<file name>` |
| mytecknet `[S: W1]` | none | unnumbered, application block | `cert/<file name>`; its author could not make folders in the zip work |
| aerial-defence `[S: W2]` | `manifest.xml` at the root | unnumbered, application block | `cert/<file name>` |
| Cloud-RF `[S: W3]` | `manifest.xml` at the root | unnumbered, application block | `cert/<file name>` |
| pytak `[S: Y]` | yes, listing root paths | numbered, connection block | `<file name>`, no `cert/` |

The best-supported choice is no folder, `config.pref`, and the unnumbered keys with `cert/<file name>` `[I]`. Whether iTAK reads the numbered keys, or the manifest at all, is not confirmed.

The user imports it with Settings, Network, Servers, "+", Upload Server Package `[S: W2]`.

### WinTAK

Secondary sources only, and they differ:

- **Nested:** an outer package whose only content is an inner package in the ATAK layout. OpenTAKServer and FreeTAKServer build this, and OpenTAKServer gives it to ATAK as well `[S: O, F]`.

  ```text
  MANIFEST/manifest.xml          names <outer>/<inner>.zip
  <outer>/<inner>.zip            MANIFEST/manifest.xml, <folder>/…, as for ATAK
  ```

  The outer manifest has `uid` and `name` only, and the two packages have different `uid` values.
- **Keys:** OpenTAKServer uses the numbered keys; FreeTAKServer uses the unnumbered ones with an Android absolute path `[S: O, F]`. So the folder part of the path may not matter to WinTAK `[I]`.
- Whether WinTAK imports a plain, unnested ATAK package is not confirmed. It may need a restart before it connects `[S: W4]`.

**For SemTak:** #9 should mark iTAK and WinTAK as untested until #13 has tried them.

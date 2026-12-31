---
layout: default
title: Privacy policy
description: What data zbxcli stores and transmits, how credentials are protected, and how to delete them.
permalink: /privacy.html
---

# Privacy policy

**Effective date:** December 31, 2026

This policy applies to the `zbxcli` command-line application published by John Blesener, on every platform and however it was installed, including through Windows Package Manager. "zbxcli" and "the application" refer to that software. "Zabbix server" means the server at the URL you configure.

## Summary

- zbxcli has no telemetry, analytics, advertising, crash reporting, or update checks.
- The publisher does not receive your credentials, profiles, queries, or Zabbix data through the application.
- zbxcli stores connection profiles on your computer and API tokens in your operating system's credential manager.
- zbxcli sends requests to the Zabbix server you choose. A proxy, or in older versions a server redirect, can route those requests through other systems, as described below.

## Data stored on your computer

### Connection profiles

`auth login` creates a file named `profiles.json`. For each profile, it contains:

- the profile name and Zabbix API URL;
- your Zabbix username;
- the Zabbix API version;
- the API token's ID and expiry time, but not the token itself;
- for HTTPS connections, the SHA-256 thumbprint of the server's certificate; and
- whether you allowed unencrypted HTTP for the profile.

The file is stored in your user configuration directory:

| Platform | Default location |
| --- | --- |
| Windows | `%AppData%\zbxcli\profiles.json` |
| macOS | `~/Library/Application Support/zbxcli/profiles.json` |
| Linux | `$XDG_CONFIG_HOME/zbxcli/profiles.json`, or `~/.config/zbxcli/profiles.json` |

This file is not encrypted by zbxcli. Do not put credentials in the Zabbix URL, because the URL is saved in this file.

### API tokens

zbxcli stores each API token in the operating system's credential manager, under the service name `zbxcli` and the profile name:

- **Windows:** Windows Credential Manager, as a generic credential named `zbxcli:<profile>`
- **macOS:** Keychain
- **Linux:** the Secret Service provider for your desktop session, such as GNOME Keyring

### Data that is not saved

zbxcli does not save your Zabbix password, the temporary login session, or the results of queries. It does not write a log file. Output goes to your terminal, or wherever you redirect it. Your shell may separately keep a history of the commands you type.

## Data sent over the network

zbxcli contacts the Zabbix server only when you run a command that needs it. Depending on the command, it sends:

- **Login and token rotation:** your username and password, to open a temporary session; then the new token's name and expiry time. By default, the token name includes the profile name and creation time. zbxcli asks the server to close the session when the command finishes.
- **Authenticated commands:** your API token, with the details needed for the request. These include search terms, query parameters, and the names, descriptions, times, hosts, and host groups of maintenance windows.
- **Revocation:** the ID of the token to delete.

The purpose of these transmissions is to authenticate you and carry out the command you ran. As with any network connection, the server can also see your IP address and standard request headers.

The server's operator controls what the server does with this information, including logging and retention. That operator's privacy practices apply to it.

### Proxies and redirects

- If the `HTTP_PROXY` or `HTTPS_PROXY` environment variables are set, requests use that proxy, subject to `NO_PROXY`.
- zbxcli does not follow HTTP redirects. It stops with an error that shows the new address. **Versions 1.6.0 and earlier do follow redirects**, which can send a request, including the credentials in it, to the address the server specifies. With those versions, configure the final URL of a server you trust.

## How credentials are protected

- The password is read from an interactive terminal without being displayed. There is no command-line option for it.
- For `https://` URLs, traffic is encrypted with TLS. Certificates are verified by default when you first log in. After that, zbxcli requires the certificate whose thumbprint was saved in the profile.
- `--insecure-skip-tls-verify` accepts an unverified certificate during login. Use it only for a server and network you trust.
- **`http://` URLs are not encrypted.** zbxcli refuses them unless you log in with `--allow-insecure-http` or the address is on your own computer. **Versions 1.6.0 and earlier permit them without a warning.** Over HTTP, your password and token can be read by others on the network path. Use `https://`.
- On macOS and Linux, `profiles.json` is readable and writable only by your user account, and its directory is accessible only to your account. On Windows, the file relies on the permissions of your user profile directory.
- Tokens are displayed only when you use `--show-token` or `auth token show`. Treat that output as a secret.

Protection of stored tokens also depends on the security of your operating-system account. Software running as you may be able to read them.

## Retention and deletion

Profiles and tokens remain on your computer until you replace or remove them. API tokens expire on the Zabbix server after 90 days by default; you can choose another lifetime, or no expiry, with `--expires-in`. Expiry does not delete the local profile or stored token.

**Uninstalling zbxcli does not delete profiles or tokens, or revoke tokens on the Zabbix server.** Before uninstalling, remove each profile:

```sh
zbxcli auth profile list
zbxcli auth remove production
```

`auth remove` revokes the token on the Zabbix server, then deletes the stored token and the profile. If revocation fails, for example because the server is unreachable or the token has expired, zbxcli keeps the local data. You can then delete it manually:

1. Delete the token in the Zabbix web interface, or ask your Zabbix administrator to do so.
2. Delete the `zbxcli` entry for the profile from Windows Credential Manager, Keychain Access, or your Linux keyring application.
3. Remove the profile from `profiles.json`, or delete the file to remove all profiles.

Backups or synchronization that you or your organization have configured may keep additional copies. Contact the server's operator about data held on the Zabbix server.

## Your controls

| To do this | Use |
| --- | --- |
| Review saved profile data | `zbxcli auth profile list --output json` |
| View a stored token | `zbxcli auth token show --profile NAME` |
| Choose a token's lifetime | `zbxcli auth login --expires-in 30d` |
| Replace a token and revoke the old one | `zbxcli auth rotate --profile NAME` |
| Revoke a token and delete its profile | `zbxcli auth remove NAME` |

If zbxcli cannot revoke the old token when you log in again or rotate, it prints a warning with the token's ID so that you can delete it in Zabbix.

## Sharing with others

The application does not send data to the publisher, and the publisher does not sell or share data from it. Data is sent only as described in [Data sent over the network](#data-sent-over-the-network).

Services you use to obtain zbxcli or read its documentation, such as GitHub, Homebrew, and Windows Package Manager, have their own privacy policies. If you contact the project through GitHub, the information you post is handled by GitHub and may be public.

## Changes to this policy

Changes will be published at this address with a new effective date. Earlier versions are available in the [revision history](https://github.com/jblesener/zbxcli/commits/main/docs/privacy.md).

## Contact

For privacy questions, [open an issue on GitHub](https://github.com/jblesener/zbxcli/issues). Issues are public, so do not include passwords, tokens, or other sensitive information.

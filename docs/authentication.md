---
layout: default
title: Authenticate with Zabbix
---

# Authenticate with Zabbix

Create a profile and Zabbix API token:

```sh
zbxcli auth login --url https://zabbix.example/zabbix --username Admin
```

The password is requested from the interactive terminal. zbxcli stores the resulting token in the operating-system credential manager and saves only connection metadata under the user configuration directory. See the [privacy policy](privacy.html) for the exact data stored, transmitted, and how to delete it.

## Profiles and expiry

Use a profile for each Zabbix connection and set a token lifetime that matches your policy:

```sh
zbxcli auth login --profile production --url https://zabbix.example --username Admin --expires-in 30d
```

The default lifetime is 90 days. Use `--expires-in never` only when your token policy permits a non-expiring token. Re-running login for a profile replaces the local credential and attempts to revoke the prior token.

## Server URL

Use the final `https://` URL of your Zabbix server. zbxcli does not follow HTTP redirects, because they can send credentials to another address. If the server redirects, the error shows the new address; run `auth login` again with that URL if you trust it.

zbxcli refuses unencrypted `http://` URLs, because others on the network can read your credentials and data. If you accept that risk, allow it for the profile when you log in:

```sh
zbxcli auth login --profile lab --url http://zabbix.example --username Admin --allow-insecure-http
```

Later commands for that profile, including `auth rotate`, continue to work and print a warning to standard error. HTTP profiles created before this check was added must log in again with the flag. Addresses on your own computer, such as `localhost`, do not need it.

## Script access and TLS

`auth token show --profile production` writes only the token and trailing newline. Treat it as a secret and keep it out of shell history and logs.

HTTPS profiles pin the SHA-256 thumbprint of the leaf certificate after their first successful login. If a trusted private deployment has a self-signed certificate, use `auth login --insecure-skip-tls-verify` once to bootstrap the pin. Later profile commands require that exact certificate and do not accept a TLS-bypass flag.

When an administrator intentionally replaces a pinned certificate, rerun `auth login` with `--trust-new-certificate`. Combine it with `--insecure-skip-tls-verify` only when the replacement certificate is not CA-trusted.

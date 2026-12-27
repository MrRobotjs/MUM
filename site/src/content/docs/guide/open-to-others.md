---
title: Open MUM to other people
description: Let people reach MUM at home or over the internet, safely.
---

In Docker, MUM can be reached by every computer on your network. Without Docker it answers only on its own computer until you change that.

## At home

Skip this part if you use Docker.

1. Stop MUM.
2. Open `mum-config.json` in the [data folder](../install/#where-your-data-is) and set `"listen": "0.0.0.0:5699"`.
3. Start MUM. If Windows asks, allow it on **Private networks**.
4. Others open `http://<this computer's address>:5699`, for example `http://192.168.1.20:5699`.

## Over the internet

Use a domain name and a reverse proxy, which gives MUM an `https://` address. MUM needs its own name, such as `mum.example.com`. It can't live under a path like `example.com/mum`.

:::caution[Don't just open the port]
Forwarding port 5699 in your router works, but plain `http://` isn't encrypted. Passwords and invite links can be read on the way.
:::

**Caddy** gets the certificate for you. In the `Caddyfile`:

```text
mum.example.com {
	reverse_proxy 127.0.0.1:5699
}
```

**nginx**, inside a `server` block that already has a certificate:

```nginx
location / {
    proxy_pass http://127.0.0.1:5699;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Host $host;
    # Live updates use a WebSocket.
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
}
```

### Tell MUM about the proxy

MUM then sees each visitor's real address and knows the connection is encrypted.

Without Docker, in `mum-config.json`:

```json
{
  "listen": "127.0.0.1:5699",
  "secure_cookies": true,
  "trusted_proxies": ["127.0.0.1"]
}
```

With Docker, under `environment`:

```yaml
MUM_TRUSTED_PROXIES: "172.16.0.0/12" # your proxy's address or range
MUM_SECURE_COOKIES: "true" # only if everyone uses https
```

[Startup options](../startup-options/) lists all of these settings. List only your own proxy. If people can also reach port 5699 directly, block that, for example with a firewall rule.

## Set the public address

Enter the address under **Settings → General → Public Address**. MUM uses it for invite links and for signing in with Discord.

## How people sign in

Under **Settings → Users → General**:

- **Allow users to sign in with their media server login:** people use the name and password they already have, or their Plex account. Turn this on if you want invited people to use MUM.
- **Allow administrators to sign in with their media server login:** best left off. Then a stolen media server password can't be used to run MUM.

**Sign out after inactivity** and **Maximum sign-in length** decide how long people stay signed in. Both are under **Settings → General**.

## Put it on a phone

Open MUM's `https://` address on the phone. On an iPhone use Safari's Share menu and **Add to Home Screen**. In Chrome or Edge choose the install option. MUM then opens like an app.

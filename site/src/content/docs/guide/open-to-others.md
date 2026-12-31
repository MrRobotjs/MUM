---
title: Open MUM to other people
description: Let people reach MUM at home or over the internet, safely.
---

In Docker, MUM can be reached by every computer on your network. Without Docker it answers only on its own computer until you change that.

## At home

Skip this part if you use Docker.

1. Open **Settings → System → Network** and set **Who can reach MUM** to **Every device on your network**.
2. Save, then close MUM.
3. Start MUM again. If Windows asks, allow it on **Private networks**.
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

1. Open **Settings → System → Network**.
2. If you opened MUM through its `https://` address, the note under **Trusted Proxies** names the address your proxy uses. Choose **Add** next to it. Otherwise enter it yourself: `127.0.0.1` if the proxy runs on the same computer as MUM, or often `172.16.0.0/12` in Docker.
3. Save, then restart MUM. The page shows how.

**You should see** "This visit is secure, and so are its sign-in cookies" when you open the page through `https://` again.

Leave **Secure Cookies** off, unless everyone opens MUM with `https://`. Visits over `https://` get secure cookies without it. Turning it on forces them for every visit, so signing in at a local `http://` address stops working.

You can also set these where MUM is started. See [Startup options](../startup-options/). List only your own proxy. If people can also reach port 5699 directly, block that, for example with a firewall rule.

## Set the public address

Enter the address under **Settings → System → Network → Public Address**. Type only the domain, such as `mum.example.com`. MUM puts `https://` in front, or `http://` for an address on your home network. You can choose the other one. MUM uses the address for invite links, for signing in with Discord and for [approving a sign-in with a phone](../authenticator-app/#approve-with-your-phone).

### Test it with your phone

1. Save the address, then choose **Show a QR code** under **Test with your phone**.
2. To check that it works away from home, turn off Wi-Fi on your phone.
3. Scan the QR code with your phone's camera.

**You should see** "Your phone can reach MUM" on the phone and "Your phone reached MUM" in the settings. The test only involves your phone and MUM, no other service.

## Show MUM in a dashboard

Other websites can't show MUM inside their own pages, where someone could be tricked into clicking something. If you use a dashboard that does this, turn on **Allow MUM inside other websites** under **Settings → System → Network** and enter the dashboard's address.

People stay signed in there only if both share a domain, such as `dashboard.example.com` and `mum.example.com`.

## How people sign in

Under **Settings → Users & Access → General**:

- **Allow users to sign in with their media server login:** people use the name and password they already have, or their Plex account. Turn this on if you want invited people to use MUM.
- **Allow people with admin roles to sign in with their media server login:** they can then manage MUM without a MUM password. While it's off, they need their MUM password for that. If you turn it on, also require an authenticator app for them, so a stolen media server password isn't enough. Only the owner and administrators can change it.
- **Authenticator app:** choose who also has to enter a code from an app on their phone. Only the owner can change it. See [Use an authenticator app](../authenticator-app/#choose-who-has-to-use-one).

**Sign out after inactivity** and **Maximum sign-in length** decide how long people stay signed in. Both are under **Settings → Users & Access → General**.

## Put it on a phone

Open MUM's `https://` address on the phone. On an iPhone use Safari's Share menu and **Add to Home Screen**. In Chrome or Edge choose the install option. MUM then opens like an app.

It can also send [notifications to the phone](../notifications/#get-notifications-on-your-phone-or-computer), such as when a request is ready.

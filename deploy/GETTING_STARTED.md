# Getting started with MUM

This page covers installing, reaching and backing up MUM. The [full guide](https://mrrobotjs.github.io/MUM/guide/install/) also explains every feature.

MUM is one program file. You don't need to install Python, Node.js, a database or Docker. Download the file for your computer, start it, and open the dashboard in your web browser.

| Your computer | File |
|---|---|
| Windows (64-bit) | `mum-windows-amd64.exe` |
| Linux (64-bit Intel/AMD) | `mum-linux-amd64` |
| Mac with Apple silicon (M1 or later) | `mum-macos-arm64` |

Prefer containers? See [Running with Docker](#running-with-docker).

## 1. Start MUM

### Windows

1. Put `mum-windows-amd64.exe` in a folder of your choice and double-click it.
2. The first time, Windows may show **"Windows protected your PC"**. MUM is not code-signed, so Windows doesn't recognise the publisher. Click **More info**, then **Run anyway**.
3. A console window opens and shows something like:

   ```text
   MUM dashboard: http://127.0.0.1:5699
   Data directory: C:\Users\you\AppData\Roaming\MUM
   ```

4. Open the dashboard address in your browser. Keep the window open while you use MUM.

If something stops MUM from starting, the window stays open with an explanation and closes when you press Enter.

### macOS

1. Double-click `mum-macos-arm64`. If it opens as a text file, open **Terminal** and run `chmod +x ~/Downloads/mum-macos-arm64`, then double-click it again. Change the path if you saved the file somewhere else.
2. macOS will say the app **can't be opened because Apple cannot check it**. MUM is not notarized. Open **System Settings → Privacy & Security**, scroll down to the message about `mum-macos-arm64` and click **Open Anyway**. Then start it again and confirm.
3. A Terminal window shows the dashboard address. Open it in your browser.

### Linux

```sh
chmod +x mum-linux-amd64
./mum-linux-amd64
```

Open the dashboard address it prints in your browser.

## 2. Finish setup

On the first visit, MUM opens the setup wizard. Create the owner account, then add your media servers. Until setup is finished, every page leads back to the wizard.

MUM works with **Plex, Jellyfin, Emby, Kavita, Audiobookshelf, Komga, RomM and Tofa**. Support for each is built in; there is nothing to install. Features differ between servers, and the dashboard offers only what a server supports.

## 3. Stop MUM

Press **Ctrl+C** in MUM's window. MUM finishes saving and exits. Closing the window also stops it, but Ctrl+C gives it more time to save.

## Where MUM keeps its data

| System | Default data folder |
|---|---|
| Windows | `%AppData%\MUM` (for example `C:\Users\you\AppData\Roaming\MUM`) |
| macOS | `~/Library/Application Support/MUM` |
| Linux | `~/.config/MUM` |

To use another folder, start MUM with `--data-dir "path/to/folder"` or set the `MUM_DATA_DIR` environment variable.

The folder contains:

- `mum.sqlite` (with `mum.sqlite-wal` and `mum.sqlite-shm`): the database.
- `mum-config.json`: network settings (see below).
- `invitation.key` and `plex.key`: encryption keys. **These cannot be recreated.** Without them, encrypted invitation links and Plex credentials are lost.
- `authenticator.key`: protects people's authenticator apps, if anyone uses one. **It cannot be recreated.** Without it their codes can't be checked, so they can't sign in.
- `stripe.key`: protects your Stripe key, if you take payments. Without it, enter the Stripe key again.
- `discord.key`: protects your Discord bot's token, if you use the bot. Without it, paste the token again.
- `backup.key`: protects the backup password, if you set one. Without it, enter the password again.
- `backups`: the backups MUM makes, unless you chose another folder.
- `Image Cache`: cached server images, organized by service and server. Configure the shared or per-server disk limit under **Settings → System → Cache**; the default shared limit is 1 GiB. Cached images can be removed and fetched again when available.
- `.mum.lock`: stops two copies of MUM from using the same folder. Leave it alone.

### Backups

MUM makes a backup of everything each night and keeps the newest seven. The owner can change this, make one right away, download one and restore one under **Settings → System → Backups**. Choose a folder on another disk there, or download a backup now and then, so a broken disk doesn't take the backups with it.

To copy everything by hand instead:

1. Stop MUM.
2. Copy the **whole data folder** somewhere safe.
3. Start MUM again.

To restore that copy, stop MUM and put the folder back. A copy of the database alone is not a complete backup, because the key files are needed too.

### Updating

1. Stop MUM.
2. Replace the program file with the new version.
3. Start MUM. It updates the database automatically, and makes a backup first when the database has to change.

Don't go back to an older version with data from a newer one; MUM refuses to start in that case.

### Locked out of the owner account

Stop MUM, then run this in a terminal and follow the prompts:

```sh
mum-windows-amd64.exe --recover-owner --data-dir "C:\Users\you\AppData\Roaming\MUM"
```

Use your own file name and data folder.

## Letting other people reach MUM

At first MUM only answers on the computer it runs on (`127.0.0.1:5699`). You choose how others reach it under **Settings → System → Network**, then restart MUM. The page shows what is waiting for the restart. The same settings are in `mum-config.json` in the data folder, in case you need to correct one without opening MUM:

```json
{
  "listen": "127.0.0.1:5699",
  "secure_cookies": false,
  "trusted_proxies": [],
  "open_browser": true
}
```

| Setting | What it does |
|---|---|
| `listen` | Address and port MUM listens on. `127.0.0.1:5699` = this computer only. `0.0.0.0:5699` = every network connection on this computer. |
| `secure_cookies` | `true` makes browsers send the login cookie over HTTPS only. Turn it on only if everyone uses an `https://` address, or logging in over plain `http://` will stop working. HTTPS visits get secure cookies without it, once your proxy is in `trusted_proxies`. |
| `open_browser` | `true` opens MUM in the default browser of this computer when it starts. Not used in Docker. |
| `log_level` | How much MUM writes to its window: `debug`, `info`, `warn` or `error`. You can also change it under **Settings → System → Info**. |
| `trusted_proxies` | IP addresses (or ranges like `172.16.0.0/12`) of reverse proxies that MUM should trust for the visitor's real address and for HTTPS. |

If the file contains a mistake, such as a misspelled setting, MUM refuses to start and names the file and the problem. Each setting can also be given when starting MUM, and that wins over the file and the settings pages: `--listen`, `--secure-cookies`, `--trusted-proxies`, `--log-level`, or the environment variables `MUM_LISTEN`, `MUM_SECURE_COOKIES`, `MUM_TRUSTED_PROXIES`, `MUM_LOG_LEVEL`.

### Option A: your home network only

1. Under **Settings → System → Network**, set **Who can reach MUM** to **Every device on your network**. Save and restart MUM. It now prints `listening on all network interfaces`.
2. On Windows, allow MUM through the firewall when asked. Choose **Private networks**.
3. Others on your network open `http://<this computer's IP>:5699`, for example `http://192.168.1.20:5699`.

### Option B: port forwarding (reach MUM from the internet by IP or domain)

1. Do Option A first.
2. In your router, forward **TCP port 5699** to this computer's local IP address. Give the computer a fixed (reserved) IP so the forward keeps working.
3. People open `http://<your public IP or domain>:5699`.

Plain `http://` over the internet is **not encrypted**: passwords and invitation links can be read on the way. For anything beyond a quick test, use a reverse proxy with HTTPS (Option C).

### Option C: a reverse proxy with HTTPS (recommended for internet access)

A reverse proxy such as Caddy, nginx or Traefik gives MUM a proper `https://` address and certificate. Keep MUM's `listen` on `127.0.0.1:5699` when the proxy runs on the same computer, and list the proxy in `trusted_proxies`. MUM then sees each visitor's real address (for login rate limits and the History tab) and knows the connection was HTTPS, so the login cookie is sent over HTTPS only. Logging in works through the proxy even before you list it.

MUM needs its own domain or subdomain, such as `mum.example.com`. It cannot be served from a sub-path like `example.com/mum`.

**Caddy** (gets HTTPS certificates automatically). In the `Caddyfile`:

```text
mum.example.com {
	reverse_proxy 127.0.0.1:5699
}
```

**nginx** (inside a `server` block that already has your certificate):

```nginx
location / {
    proxy_pass http://127.0.0.1:5699;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Host $host;
    # Live updates use a WebSocket at /ws.
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
}
```

`mum-config.json` for a proxy on the same computer:

```json
{
  "listen": "127.0.0.1:5699",
  "secure_cookies": true,
  "trusted_proxies": ["127.0.0.1"]
}
```

If the proxy runs on another machine, set `listen` to `0.0.0.0:5699` and put that machine's IP address in `trusted_proxies`. Make sure only the proxy can reach port 5699, for example with a firewall rule.

### Install MUM as a web app

Open your MUM HTTPS address in a browser. On iPhone or iPad, use Safari’s Share menu and choose **Add to Home Screen**. In Chrome or Edge, use the browser’s install option. The app opens your server in its own window and needs a connection to that server.

Phones and computers can also show MUM’s notifications. Each person turns them on under **Account Settings → Notifications**. This needs the HTTPS address, and the machine running MUM must be able to reach the notification services of Apple, Google, Mozilla and Microsoft over the internet.

## Starting MUM automatically

- **Windows:** press **Win+R**, type `shell:startup` and press Enter. Put a shortcut to `mum-windows-amd64.exe` in the folder that opens. MUM then starts when you sign in.
- **Linux (systemd):** create `/etc/systemd/system/mum.service`. Adjust the user and paths:

  ```ini
  [Unit]
  Description=MUM dashboard
  After=network-online.target
  Wants=network-online.target

  [Service]
  User=mum
  ExecStart=/opt/mum/mum-linux-amd64 --data-dir /var/lib/mum
  Restart=on-failure
  TimeoutStopSec=30

  [Install]
  WantedBy=multi-user.target
  ```

  Then run `sudo systemctl enable --now mum`. Make sure the user owns `/var/lib/mum`.

## Running with Docker

Docker is optional. Use it if you already run your other services in containers.

**Using the published image** (`ghcr.io/mrrobotjs/mum`): copy the `docker-compose.yml` example from the project README, set `TZ`, run `docker compose up -d` and open `http://<docker host>:5699`. The data volume is `<folder name>_mum-data`; use that name in the backup commands below.

**Building from source** instead:

1. Download the MUM source code (on GitHub, use **Code → Download ZIP**, or `git clone`).
2. Edit the root `docker-compose.yml`: set `TZ` to your time zone. To use a different port, change the **left** number in `"5699:5699"`.
3. From the source folder, run:

   ```sh
   docker compose up -d --build
   ```

4. Open `http://<docker host>:5699` and finish setup.

Notes:

- Data lives in the Docker volume `mum-go_mum-data`. Inside the container MUM already listens on all interfaces; publish only the ports you need.
- Behind a reverse proxy container on the same Docker network, uncomment `MUM_TRUSTED_PROXIES` in the compose file, and `MUM_SECURE_COOKIES` if the site is HTTPS-only.
- Stop with `docker compose stop`. MUM gets 30 seconds to finish saving.
- The root Dockerfile builds both the frontend and Go app. Go and Node.js are only needed inside the build containers.
- A first Docker start uses its own data volume, separate from the executable's data folder. To keep your current Go setup, stop the executable and copy its whole data folder (including keys) into the volume before starting the container; never run both against the same folder.
- If the executable already uses port 5699, stop it first or publish another host port, such as `"5700:5699"`. Services running on the Docker host use `host.docker.internal` on Docker Desktop, rather than `localhost` inside the container.
- Backups made in MUM are in their own volume, `mum-go_mum-backups`. To keep them on another disk, replace `mum-backups` in the compose file with a folder there, such as `/mnt/backups:/data/backups`, and run `docker compose up -d`. User 1000 must be able to write to it.
- Update: download the new source code, then run the same `up -d --build` command again.

**Copy the data volume by hand** (from the source folder):

```sh
docker compose stop
docker run --rm -v mum-go_mum-data:/data -v "$PWD":/backup alpine tar czf /backup/mum-backup.tgz -C /data .
docker compose start
```

**Restore it** (this replaces the current data):

```sh
docker compose stop
docker run --rm -v mum-go_mum-data:/data -v "$PWD":/backup alpine sh -c "find /data -mindepth 1 -maxdepth 1 ! -name backups -exec rm -rf {} + && tar xzf /backup/mum-backup.tgz -C /data && chown -R 1000:1000 /data"
docker compose start
```

On Windows PowerShell, replace `"$PWD"` with `"${PWD}"`.

## Console and Docker logs

The executable writes timestamped INFO, WARN and ERROR messages to its console. Docker captures the same output in its Logs tab. The supplied Compose files rotate container logs at 10 MB per file, retaining three files. Follow the output with:

```sh
docker compose logs -f mum
```

Logs include startup, monitoring configuration, poll session counts and changes, provider sync results, log persistence stalls/recovery and shutdown. Provider credentials and raw session payloads are omitted. For more detail, set **Log Level** to **Debug** under **Settings → System → Info**. You can also use `--log-level debug` with the executable, or set `MUM_LOG_LEVEL: debug` under the Compose service's `environment` and recreate it; the page then can't change it. Supported levels are `debug`, `info` (default), `warn` and `error`.

Active Plex, Jellyfin, Emby and Tofa servers tell MUM about playback over a live WebSocket connection. If it drops, MUM keeps trying to reconnect. **Settings → System → Info** shows the connection of each server.

## Licence

MUM is free software under the GNU Affero General Public License v3.0; see `LICENSE`. Third-party licences are listed in `THIRD_PARTY_LICENSES.md` and the `licenses` folder that come with each release.

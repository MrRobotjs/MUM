# Security Policy

## Supported versions

MUM is still in development. Security fixes go into the latest release and the `main` branch only; older
releases are not patched.

## Reporting a vulnerability

Please report security problems privately through GitHub, not in a public issue, discussion or pull request:

1. Open the repository's **Security** tab.
2. Choose **Report a vulnerability**.
3. Describe the problem, the affected version or commit, and the steps to reproduce it. A proof of concept helps.

Only the maintainers can see the report. You will get a reply in the report thread, and the fix is coordinated
there before anything is made public. Please give a reasonable amount of time for a fix to be released before
you disclose the issue elsewhere.

Do not include real passwords, API keys, tokens or personal data from your own media servers in a report.

## Scope

In scope: the MUM application (the Go server and the web interface), its Docker image and its release files.

Out of scope: vulnerabilities in Plex, Jellyfin, Emby, Kavita, Audiobookshelf, Komga, RomM, Discord, Overseerr
or other connected services themselves. Report those to the service's own maintainers.

# Decibel Server with Docker

For hosts who already run things in Docker (a home server, NAS, Raspberry Pi, VPS).

```sh
# put compose.yaml in a folder, then:
docker compose up -d
docker compose logs decibel        # shows the setup code + claim link: open it in the Decibel app
```

- Everything (decibel.toml, the database, files, the server key) lives in the `decibel-data` volume.
  Back up that volume and the server can move anywhere with the same fingerprint.
- Admin panel: `docker compose exec decibel decibel admin-link --config /srv/decibel/decibel.toml --data /srv/decibel/data`
  (a one-time sign-in link), or the admin panel button in the app's Server settings.
- Update: `docker compose pull && docker compose up -d`.
- Image: `ghcr.io/safetymax/decibel-server` (amd64 + arm64, so a Raspberry Pi 4/5 with a 64-bit OS works).
  The admin panel's Updates page says so instead of updating itself.
- Networking: `network_mode: host` (default, Linux) lets voice (UDP) and the router port mapping work.
  On Docker Desktop (Windows/macOS) use the `ports:` block instead and set `[server] public_host`.
- Test the image: `tools/docker/test.sh`.

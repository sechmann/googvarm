# Running Go' og varm on NixOS

Add the input to your existing system flake and import its module:

```nix
{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    googvarm.url = "github:sechmann/googvarm";
  };
  outputs = { nixpkgs, googvarm, ... }: {
    nixosConfigurations.myserver = nixpkgs.lib.nixosSystem {
      system = "x86_64-linux";
      modules = [ googvarm.nixosModules.default ./configuration.nix ];
    };
  };
}
```

In `configuration.nix`:

```nix
{
  services.googvarm = {
    enable = true;
    domain = "googvarm.no";
    environmentFile = "/etc/googvarm.env";
  };
}
```

DNS must point the domain and `www` at this host. Setting `domain` enables
Caddy, HTTPS, HSTS, secure cookies, trusted proxy headers and the www redirect.
With no domain, the module serves local HTTP only.

## Credentials

Use agenix, sops-nix or a root-owned mode 0600 systemd environment file.
Keep it outside the Nix store. Generate the bcrypt hash locally in a checkout
with `nix build` and the following commands in Bash or zsh:

```bash
printf 'Admin password: '; read -rs password; echo
printf '%s' "$password" | result/bin/googvarm -hash-password
unset password
```

Put the output in the file as `ADMIN_PASSWORD_HASH=...` (literal hash,
including the dollar signs). Omit the
`environmentFile` option if you want the site with login disabled. An
explicitly configured file must exist before starting the service.

Deploy with `sudo nixos-rebuild switch --flake .#myserver` from the system
flake. After a password change, restart `googvarm` and run
`sudo googvarm-logout-all` to invalidate existing sessions.

## Database

The service stores data in `/var/lib/googvarm/googvarm-go.db` and applies
pending migrations on startup. If that file is missing, the module imports
`googvarm.db` from the same directory when present, otherwise it uses the
embedded seed data. Stop writes to the source before the first import.
See [SQLite data](../README.md#sqlite-data) for import details.

## Options

All under `services.googvarm`. See [module.nix](module.nix) for details.

| Option | Default | Purpose |
|---|---|---|
| `enable` | `false` | Run the website |
| `domain` | `null` | Public DNS name |
| `environmentFile` | `null` | `ADMIN_PASSWORD_HASH` and optional `PING_URL` |
| `port` | `3000` | Loopback HTTP port |
| `timeZone` | `Europe/Oslo` | Course calendar timezone |
| `sessionTtlDays` | `14` | Login lifetime |
| `caddy.enable` | domain set | Set false to provide your own proxy |
| `caddy.redirectWww` | `true` | Set false for a subdomain without www DNS |
| `caddy.openFirewall` | `true` | Open 80/443 when Caddy is enabled |
| `caddy.tlsConfig` | empty | Optional TLS directives for both hosts |
| `caddy.extraConfig` | empty | Extra directives for the main site |
| `secureCookies` | `caddy.enable` | Require HTTPS cookies |
| `trustProxy` | `caddy.enable` | Use proxy client address for throttling |
| `backup.enable` | `true` | SQLite backup timer |
| `backup.schedule` | `*-*-* 03:15:00` | systemd calendar |
| `backup.directory` | `/var/backups/googvarm` | Backup location |
| `backup.keepDays` | `30` | Retention |
| `backup.offsiteTarget` | `null` | Optional rsync destination |
| `healthCheck.enable` | `true` | Check `/healthz` every minute |
| `package` | flake package | Override application build |

If using another HTTPS proxy, enable `secureCookies`, configure the proxy
to replace `X-Forwarded-For` with the client address and then enable
`trustProxy`. Login allows five failed attempts per address per 15 minutes.

## Operations

```sh
journalctl -u googvarm -f
curl -fsS http://127.0.0.1:3000/healthz
systemctl list-timers 'googvarm-*'
sudo googvarm-logout-all
```

`PING_URL` is an optional healthchecks.io-style endpoint. It monitors app
and DB readiness, not backup runs. The backup timer uses the service database.
For SSH offsite copies the `googvarm` user needs an authorized key and known
host entry under `/var/lib/googvarm/.ssh`.

## Verification

```sh
nix build                              # includes Go tests
nix flake check --no-build --all-systems
nix build .#checks.x86_64-linux.vm      # Linux builder with KVM
```

The Go module dependencies are pinned by `go.sum` and `vendorHash` in
`nix/package.nix`. Regenerate the latter when changing dependencies.

# NixOS module: runs the website with embedded SQLite, nightly backups, a
# health check, and (optionally) Caddy in front with automatic HTTPS.
#
# `self` is this flake, so the packages default to the ones it builds.
self:
{ config, lib, pkgs, ... }:

let
  cfg = config.services.googvarm;
  inherit (lib) mkEnableOption mkIf mkOption types;

  flakePackages = self.packages.${pkgs.stdenv.hostPlatform.system};
  stateDir = "/var/lib/googvarm";
  database = "${stateDir}/googvarm-go.db";

  backupScript = pkgs.writeShellApplication {
    name = "googvarm-backup";
    runtimeInputs = with pkgs; [ sqlite gzip findutils coreutils rsync openssh ];
    text = builtins.readFile ./scripts/backup.sh;
  };

  healthScript = pkgs.writeShellApplication {
    name = "googvarm-healthcheck";
    runtimeInputs = [ pkgs.curl ];
    text = builtins.readFile ./scripts/healthcheck.sh;
  };

  logoutAll = pkgs.writeShellApplication {
    name = "googvarm-logout-all";
    runtimeInputs = [ pkgs.sqlite pkgs.util-linux ];
    text = ''
      # End all sessions after rotating ADMIN_PASSWORD_HASH.
      runuser -u googvarm -- sqlite3 ${database} 'DELETE FROM web_sessions;'
      echo "All admin sessions ended."
    '';
  };

  # Shared sandboxing for the website and health check.
  hardening = {
    NoNewPrivileges = true;
    ProtectSystem = "strict";
    ProtectHome = true;
    PrivateTmp = true;
    PrivateDevices = true;
    ProtectKernelTunables = true;
    ProtectKernelModules = true;
    ProtectControlGroups = true;
    RestrictSUIDSGID = true;
    RestrictAddressFamilies = [ "AF_INET" "AF_INET6" "AF_UNIX" ];
    LockPersonality = true;
  };
in
{
  options.services.googvarm = {
    enable = mkEnableOption "the Go' og varm website";

    package = mkOption {
      type = types.package;
      default = flakePackages.googvarm;
      defaultText = lib.literalExpression "googvarm.packages.\${system}.googvarm";
      description = "The website package.";
    };

    port = mkOption {
      type = types.port;
      default = 3000;
      description = "Port the website listens on (127.0.0.1 only).";
    };

    trustProxy = mkOption {
      type = types.bool;
      default = cfg.caddy.enable;
      defaultText = lib.literalExpression "config.services.googvarm.caddy.enable";
      description = "Trust the client address supplied by the local reverse proxy.";
    };

    environmentFile = mkOption {
      type = types.nullOr types.path;
      default = null;
      example = "/run/secrets/googvarm.env";
      description = ''
        File with secrets, loaded by the services. Keep it out of the Nix
        store (use agenix, sops-nix or a file you create by hand, mode 600).

        - `ADMIN_PASSWORD_HASH=...` (bcrypt; generate with googvarm -hash-password)
        - `PING_URL=...` (optional, see `healthCheck`)
      '';
    };

    timeZone = mkOption {
      type = types.str;
      default = "Europe/Oslo";
      description = "Time zone used for \"today\" (which course dates are past).";
    };

    sessionTtlDays = mkOption {
      type = types.ints.between 1 365;
      default = 14;
      description = "How long an admin login lasts.";
    };

    secureCookies = mkOption {
      type = types.bool;
      default = cfg.caddy.enable;
      defaultText = lib.literalExpression "config.services.googvarm.caddy.enable";
      description = ''
        Mark cookies `Secure` and use the `__Host-` prefix. Requires that the
        site is only reached over HTTPS.
      '';
    };

    domain = mkOption {
      type = types.nullOr types.str;
      default = null;
      example = "googvarm.no";
      description = "Public domain name. Required when `caddy.enable` is true.";
    };

    caddy = {
      enable = mkOption {
        type = types.bool;
        default = cfg.domain != null;
        defaultText = lib.literalExpression "config.services.googvarm.domain != null";
        description = ''
          Serve the site through Caddy with automatic HTTPS, HSTS and a
          www → bare-domain redirect.
        '';
      };

      redirectWww = mkOption {
        type = types.bool;
        default = true;
        description = "Redirect `www.<domain>` to `<domain>`.";
      };

      openFirewall = mkOption {
        type = types.bool;
        default = true;
        description = "Open TCP ports 80 and 443.";
      };

      tlsConfig = mkOption {
        type = types.lines;
        default = "";
        example = "tls internal";
        description = ''
          Caddy `tls` directive(s) for both site blocks. Empty means
          automatic public certificates (ACME).
        '';
      };

      extraConfig = mkOption {
        type = types.lines;
        default = "";
        description = "Extra Caddy directives for the main site block.";
      };
    };

    backup = {
      enable = mkOption {
        type = types.bool;
        default = true;
        description = "Nightly SQLite backups (integrity-checked, gzipped).";
      };

      schedule = mkOption {
        type = types.str;
        default = "*-*-* 03:15:00";
        description = "systemd `OnCalendar` expression for the backup.";
      };

      directory = mkOption {
        type = types.str;
        default = "/var/backups/googvarm";
        description = "Where backups are written.";
      };

      keepDays = mkOption {
        type = types.ints.positive;
        default = 30;
        description = "Delete local backups older than this.";
      };

      offsiteTarget = mkOption {
        type = types.nullOr types.str;
        default = null;
        example = "backup-host:/srv/backups/googvarm";
        description = ''
          rsync target for an offsite copy after each backup (over ssh as the
          `googvarm` user, which needs a key for that host). A failed copy
          fails the backup unit.
        '';
      };
    };

    healthCheck = {
      enable = mkOption {
        type = types.bool;
        default = true;
        description = ''
          Check `/healthz` (app + database) every minute. Failures show in
          `systemctl --failed`. Set `PING_URL` in `environmentFile` to a
          healthchecks.io-style URL to get alerts, including when the
          server stops pinging altogether.
        '';
      };
    };
  };

  config = mkIf cfg.enable {
    assertions = [
      {
        assertion = cfg.caddy.enable -> cfg.domain != null;
        message = "services.googvarm.domain must be set when services.googvarm.caddy.enable is true.";
      }
    ];

    warnings = lib.optional (cfg.environmentFile == null)
      "services.googvarm.environmentFile is not set, so ADMIN_PASSWORD_HASH is missing and admin login is disabled.";

    users.users.googvarm = {
      isSystemUser = true;
      group = "googvarm";
      home = stateDir;
    };
    users.groups.googvarm = { };

    environment.systemPackages = [ logoutAll cfg.package ];

    systemd.tmpfiles.rules = lib.optional cfg.backup.enable
      "d ${cfg.backup.directory} 0750 googvarm googvarm - -";

    systemd.services.googvarm = {
      description = "Go' og varm website";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];
      preStart = ''
        if [ -f ${stateDir}/googvarm.db ] && [ ! -e ${database} ]; then
          ${lib.getExe cfg.package} -import ${stateDir}/googvarm.db -db ${database}
        fi
      '';
      environment = {
        PORT = toString cfg.port;
        DB_PATH = database;
        TRUST_PROXY = if cfg.trustProxy then "1" else "0";
        COOKIE_SECURE = if cfg.secureCookies then "1" else "0";
        SESSION_TTL_DAYS = toString cfg.sessionTtlDays;
        TZ = cfg.timeZone;
      };
      serviceConfig = hardening // {
        User = "googvarm";
        Group = "googvarm";
        StateDirectory = "googvarm";
        StateDirectoryMode = "0750";
        UMask = "0077";
        EnvironmentFile = lib.mkIf (cfg.environmentFile != null) cfg.environmentFile;
        ExecStart = lib.getExe cfg.package;
        Restart = "always";
        RestartSec = 2;
      };
    };

    systemd.services.googvarm-backup = mkIf cfg.backup.enable {
      description = "Go' og varm database backup";
      environment = {
        DB = database;
        DEST = cfg.backup.directory;
        KEEP_DAYS = toString cfg.backup.keepDays;
      } // lib.optionalAttrs (cfg.backup.offsiteTarget != null) {
        OFFSITE_TARGET = cfg.backup.offsiteTarget;
      };
      serviceConfig = {
        Type = "oneshot";
        User = "googvarm";
        Group = "googvarm";
        ExecStart = lib.getExe backupScript;
        NoNewPrivileges = true;
        ProtectSystem = "strict";
        PrivateTmp = true;
        # sqlite3 needs write access to the WAL files next to the database.
        ReadWritePaths = [ stateDir cfg.backup.directory ];
      };
    };

    systemd.timers.googvarm-backup = mkIf cfg.backup.enable {
      wantedBy = [ "timers.target" ];
      timerConfig = {
        OnCalendar = cfg.backup.schedule;
        Persistent = true;
      };
    };

    systemd.services.googvarm-health = mkIf cfg.healthCheck.enable {
      description = "Go' og varm health check";
      environment.HEALTH_URL = "http://127.0.0.1:${toString cfg.port}/healthz";
      serviceConfig = hardening // {
        Type = "oneshot";
        DynamicUser = true;
        EnvironmentFile = lib.mkIf (cfg.environmentFile != null) cfg.environmentFile;
        UnsetEnvironment = [ "ADMIN_PASSWORD_HASH" ];
        ExecStart = lib.getExe healthScript;
      };
    };

    systemd.timers.googvarm-health = mkIf cfg.healthCheck.enable {
      wantedBy = [ "timers.target" ];
      timerConfig = {
        OnBootSec = "2min";
        OnUnitActiveSec = "1min";
        AccuracySec = "10s";
      };
    };

    # Guarded on domain too, so a missing domain reports the assertion above
    # instead of failing while building the Caddy config.
    services.caddy = mkIf (cfg.caddy.enable && cfg.domain != null) {
      enable = true;
      virtualHosts = {
        ${cfg.domain}.extraConfig = ''
          ${cfg.caddy.tlsConfig}
          encode zstd gzip
          # Sent for every response, including static files the app doesn't wrap.
          header {
            Strict-Transport-Security "max-age=31536000"
            X-Content-Type-Options "nosniff"
          }
          # Caddy sets X-Forwarded-For to the client IP (login throttling uses it).
          reverse_proxy 127.0.0.1:${toString cfg.port}
          ${cfg.caddy.extraConfig}
        '';
      } // lib.optionalAttrs cfg.caddy.redirectWww {
        "www.${cfg.domain}".extraConfig = ''
          ${cfg.caddy.tlsConfig}
          redir https://${cfg.domain}{uri} permanent
        '';
      };
    };

    networking.firewall.allowedTCPPorts = lib.mkIf (cfg.caddy.enable && cfg.caddy.openFirewall) [ 80 443 ];
  };
}

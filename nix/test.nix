# nix build .#checks.x86_64-linux.vm (Linux builder with KVM)
{ self, pkgs }:

pkgs.testers.runNixOSTest {
  name = "googvarm";
  nodes.machine = { pkgs, ... }: {
    imports = [ self.nixosModules.default ];
    services.googvarm = {
      enable = true;
      domain = "googvarm.test";
      caddy.tlsConfig = "tls internal";
      # Test-only hash. Keep real credentials outside the Nix store.
      environmentFile = pkgs.writeText "googvarm.env" ''
        ADMIN_PASSWORD_HASH=$2a$12$yyadgXzdenMNhTfqLIZNgejgQAy7pz58im3unoU4kzUSKbGD5xTGq
      '';
    };
    networking.hosts."127.0.0.1" = [ "googvarm.test" "www.googvarm.test" ];
    environment.systemPackages = [ pkgs.curl pkgs.sqlite ];
    virtualisation.memorySize = 1024;
  };

  testScript = ''
    import re

    https = "curl -fsSk --max-time 10"
    base = "https://googvarm.test"
    db = "/var/lib/googvarm/googvarm-go.db"
    jar = "/tmp/jar"
    machine.wait_for_unit("googvarm.service")
    machine.wait_until_succeeds("curl -fsS http://127.0.0.1:3000/healthz")
    machine.wait_for_unit("caddy.service")
    machine.wait_until_succeeds(f"{https} {base}/healthz")

    with subtest("embedded database and assets"):
        machine.succeed(f"test \"$(sqlite3 -readonly {db} 'SELECT count(*) FROM courses')\" = 23")
        machine.succeed(f"{https} {base}/styles.css -o /dev/null")
        machine.succeed("ss -ltnH | grep -F '127.0.0.1:3000'")

    with subtest("canonical HTTPS and security headers"):
        headers = machine.succeed(f"{https} -D - -o /tmp/login -c {jar} {base}/login").lower()
        assert "strict-transport-security: max-age=31536000" in headers
        assert "x-content-type-options: nosniff" in headers
        assert "script-src 'self'" in headers and "unsafe-inline" not in headers
        assert "set-cookie: __host-gv_session=" in headers and "secure" in headers
        location = machine.succeed(f"{https} -o /dev/null -w '%{{redirect_url}}' https://www.googvarm.test/side/kurs")
        assert location == base + "/side/kurs", location

    with subtest("password login, restart and logout-all"):
        csrf = re.search(r'name="_csrf" value="([^"]+)"', machine.succeed("cat /tmp/login")).group(1)
        status = machine.succeed(
            f"{https} -o /dev/null -w '%{{http_code}}' -b {jar} -c {jar} -X POST {base}/login "
            f"--data-urlencode _csrf={csrf} --data-urlencode password=vm-test-password"
        )
        assert status == "303", status
        courses = f"{https} -b {jar} {base}/side/kurs"
        assert "Nytt kurs" in machine.succeed(courses)
        machine.succeed("systemctl restart googvarm.service")
        machine.wait_until_succeeds(f"{https} {base}/healthz")
        assert "Nytt kurs" in machine.succeed(courses)
        machine.succeed("googvarm-logout-all")
        assert "Nytt kurs" not in machine.succeed(courses)

    with subtest("systemd timers"):
        machine.succeed("systemctl start googvarm-health.service googvarm-backup.service")
        machine.succeed("ls /var/backups/googvarm/googvarm-*.db.gz")
        timers = machine.succeed("systemctl list-timers --all")
        assert "googvarm-backup.timer" in timers and "googvarm-health.timer" in timers
  '';
}

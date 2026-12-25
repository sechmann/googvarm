{ lib, buildGoModule }:

buildGoModule {
  pname = "googvarm";
  version = "1.0.0";
  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      (lib.fileset.fileFilter (file: file.hasExt "go") ../.)
      ../go.mod ../go.sum ../db/migrations ../db/seed.json ../templates ../public
    ];
  };
  vendorHash = "sha256-V/xqUcfeKPMfVYC9nH9smmI/MoOX8W/Fk1MK/4XC5J0=";
  env.CGO_ENABLED = 0;
  ldflags = [ "-s" "-w" ];
  meta.mainProgram = "googvarm";
}

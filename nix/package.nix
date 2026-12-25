{ lib, buildGoModule }:

buildGoModule {
  pname = "googvarm";
  version = "1.0.0";
  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      (lib.fileset.fileFilter (file: file.hasExt "go") ../.)
      ../go.mod ../go.sum ../db/migrations ../db/seed.json ../db/images ../templates ../public
    ];
  };
  vendorHash = "sha256-NpIJJSEYfDG7jO9CpfWPhFNxe4gYTdouoWZWioVoD24=";
  env.CGO_ENABLED = 0;
  ldflags = [ "-s" "-w" ];
  meta.mainProgram = "googvarm";
}

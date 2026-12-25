{
  description = "Go' og varm website and NixOS module";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      linux = [ "x86_64-linux" "aarch64-linux" ];
      forSystems = systems: f: nixpkgs.lib.genAttrs systems (system: f system nixpkgs.legacyPackages.${system});
    in {
      packages = forSystems (linux ++ [ "aarch64-darwin" ]) (_: pkgs: rec {
        googvarm = pkgs.callPackage ./nix/package.nix { };
        default = googvarm;
      });
      nixosModules.default = import ./nix/module.nix self;
      nixosModules.googvarm = self.nixosModules.default;
      checks = forSystems linux (system: pkgs: {
        inherit (self.packages.${system}) googvarm;
        vm = import ./nix/test.nix { inherit self pkgs; };
      });
    };
}

{pkgs ? import <nixpkgs> {}}: let
  # Stable TinyGo release with the official patched LLVM (includes the Xtensa
  # backend needed for ESP32-S3). nixpkgs' LLVM does not build Xtensa, so the
  # prebuilt official release is used for Xtensa targets.
  tinygo =
    pkgs.runCommand "tinygo-0.45.0" {
      src = pkgs.fetchurl {
        url = "https://github.com/tinygo-org/tinygo/releases/download/v0.45.0/tinygo0.45.0.linux-amd64.tar.gz";
        hash = "sha256-qFV+UluLElsCylK27OXsO9m9qObZoEMho7OpxcgryKg=";
      };
      nativeBuildInputs = [pkgs.gnutar pkgs.gzip];
      dontFixup = true;
      meta.platforms = ["x86_64-linux"];
    } ''
      mkdir -p $out
      tar -xzf $src --strip-components=1 -C $out
    '';

  # The firmware needs TinyGo 0.46.0-dev for RISC-V ESP32-C5/C6 support (the
  # pinned tinygo.org/x/espradio module is not compatible with stable TinyGo).
  # Built from a pinned source snapshot with LLVM 22; cached after first build.
  # Nixpkgs' LLVM has no Xtensa backend, so this build covers RISC-V targets;
  # use `tinygo` (stable above) for ESP32-S3.
  tinygoDev = (pkgs.tinygo.override {llvmPackages_23 = pkgs.llvmPackages_22;}).overrideAttrs (old: {
    pname = "tinygo-dev";
    version = "0.46.0-dev-2e6dd952";

    src = pkgs.fetchFromGitHub {
      owner = "tinygo-org";
      repo = "tinygo";
      rev = "2e6dd952822b0c6216dd11b17f02365f625632dd";
      hash = "sha256-wrp7KOFnrA64dxkKAD6EM0AFXf8NLc+AxE0WP4wHpSE=";
      fetchSubmodules = true;
    };

    vendorHash = "sha256-kklNJVciqE/d2v9Yiwn2aI51UGGDZri9eCNxzGeVFTA=";
    patches = [];
    tinygoTests = [];
    doCheck = false;

    postPatch = ''
      mkdir -p lib/compiler-rt-builtins
      cp -a ${pkgs.llvmPackages_22.compiler-rt.src}/compiler-rt/lib/builtins/* lib/compiler-rt-builtins/
      substituteInPlace make/release.mk \
        --replace-fail 'build/release: tinygo gen-device $(if $(filter 1,$(USE_SYSTEM_BINARYEN)),,binaryen)' 'build/release:' \
        --replace-fail '@mkdir -p build/release/tinygo/lib/clang/include' "true" \
        --replace-fail '@cp -p $(abspath $(CLANG_SRC))/lib/Headers/*.h build/release/tinygo/lib/clang/include' "true" \
        --replace-fail '@cp -rp ''${LLVM_PROJECTDIR}/compiler-rt/lib/builtins build/release/tinygo/lib/compiler-rt-builtins' '@cp -rp lib/compiler-rt-builtins build/release/tinygo/lib/compiler-rt-builtins' \
        --replace-fail '@cp -rp ''${LLVM_PROJECTDIR}/compiler-rt/LICENSE.TXT  build/release/tinygo/lib/compiler-rt-builtins' "true"
      substituteInPlace make/release.mk \
        --replace 'build/release/tinygo/bin' "$out/bin" \
        --replace 'build/release/' "$out/share/"
    '';
  });

  # Expose the dev build as `tinygo-dev` without shadowing stable `tinygo`.
  tinygoDevCli =
    pkgs.runCommand "tinygo-dev-cli" {
      nativeBuildInputs = [pkgs.makeWrapper];
    } ''
      mkdir -p $out/bin
      makeWrapper ${tinygoDev}/bin/tinygo $out/bin/tinygo-dev
    '';

  # Official TinyGo dev build (the only one with both the Xtensa backend and
  # classic-ESP32 support: 0.46 added machine.Flash for the original ESP32,
  # while 0.45 has Xtensa but no machine.Flash there). Upstream replaces the
  # dev-latest asset after every passing dev build, so there is no versioned
  # URL to pin; fetch by URL and let Nix cache it (re-downloaded when it moves).
  tinygoXtensaDev =
    pkgs.runCommand "tinygo-xtensa-dev" {
      src = builtins.fetchurl {
        url = "https://github.com/tinygo-org/tinygo/releases/download/dev-latest/tinygo-dev.linux-amd64.tar.gz";
        name = "tinygo-dev.linux-amd64.tar.gz";
      };
      nativeBuildInputs = [pkgs.gnutar pkgs.gzip];
      dontFixup = true;
      meta.platforms = ["x86_64-linux"];
    } ''
      mkdir -p $out
      tar -xzf $src --strip-components=1 -C $out
    '';

  tinygoXtensaDevCli =
    pkgs.runCommand "tinygo-xtensa-dev-cli" {
      nativeBuildInputs = [pkgs.makeWrapper];
    } ''
      mkdir -p $out/bin
      makeWrapper ${tinygoXtensaDev}/bin/tinygo $out/bin/tinygo-xtensa-dev
    '';
in
  pkgs.mkShell {
    packages = with pkgs; [
      go
      tinygo
      tinygoDevCli
      tinygoXtensaDevCli
      gcc
      gnumake
      git
      cacert
    ];

    shellHook = ''
      export CGO_ENABLED=1
      export TINYGO_DEV=tinygo-dev
      export TINYGO_XTENSA_DEV=tinygo-xtensa-dev
      echo "medisana-bs dev shell: $(go version)"
      echo "  tinygo (stable 0.45, ESP32-S3): $(tinygo version)"
      echo "  tinygo-dev (RISC-V source build, ESP32-C3/C5/C6): $(tinygo-dev version)"
      echo "  tinygo-xtensa-dev (official dev, classic ESP32): $(tinygo-xtensa-dev version)"
    '';
  }

{
  description = "goshot - Wayland-native screenshot editor, offline OCR, Pin window, and MP4 recorder";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = import nixpkgs { inherit system; };
      lib = pkgs.lib;
      version = "1.3.0";

      src = pkgs.fetchurl {
        url = "https://github.com/qzartec/goshot/releases/download/v${version}/goshot-${version}-x86_64.AppImage";
        sha256 = "sha256-Pfm46Dt6REXSd07fxwWey/FHjID7y0Iy+APRSQ1c4pY=";
      };

      runtimeBins = with pkgs; [
        fontconfig
        pulseaudio
        wl-clipboard
        zenity
      ];

      goshot = pkgs.appimageTools.wrapType2 {
        pname = "goshot";
        inherit version src;

        extraPkgs = p: with p; [
          fontconfig
          gst_all_1.gst-plugins-bad
          gst_all_1.gst-plugins-base
          gst_all_1.gst-plugins-good
          gst_all_1.gstreamer
          gtk3
          libxkbcommon
          pipewire
          pulseaudio
          wl-clipboard
          zenity
          zlib
        ];

        extraInstallCommands = ''
          mkdir -p "$out/share/applications" \
                   "$out/share/icons/hicolor/128x128/apps" \
                   "$out/share/metainfo" \
                   "$out/share/licenses/goshot"
          install -Dm0644 ${./packaging/fedora/goshot.desktop} \
            "$out/share/applications/goshot.desktop"
          install -Dm0644 ${./packaging/linux/io.github.qzartec.Goshot.metainfo.xml} \
            "$out/share/metainfo/io.github.qzartec.Goshot.metainfo.xml"
          install -Dm0644 ${./assets/icons/launcher.png} \
            "$out/share/icons/hicolor/128x128/apps/goshot.png"
          install -Dm0644 ${./LICENSE} "$out/share/licenses/goshot/LICENSE"
          install -Dm0644 ${./NOTICE} "$out/share/licenses/goshot/NOTICE"
          install -Dm0644 ${./THIRD_PARTY_LICENSES.md} "$out/share/licenses/goshot/THIRD_PARTY_LICENSES.md"
        '';

        meta = with lib; {
          description = "Wayland-native screenshot editor, offline OCR, Pin window, and MP4 recorder";
          homepage = "https://github.com/qzartec/goshot";
          license = licenses.asl20;
          mainProgram = "goshot";
          platforms = [ "x86_64-linux" ];
        };
      };
    in
    {
      packages.${system} = {
        inherit goshot;
        default = goshot;
      };

      apps.${system} = {
        goshot = {
          type = "app";
          program = "${goshot}/bin/goshot";
        };
        default = self.apps.${system}.goshot;
      };
    };
}

{ pkgs, lib, config, inputs, ... }:

{
  env.GREET = "devenv";
  # Binário do Chromium gerenciado pelo devenv (Spring faz o binding
  # BUSSOLA_LATTES_CHROMIUM_PATH -> bussola.lattes.chromium-path).
  env.BUSSOLA_LATTES_CHROMIUM_PATH = "${pkgs.chromium}/bin/chromium";

  packages = [
    pkgs.git
    pkgs.chromium
  ];

  languages = {
    java = {
      enable = true;
      jdk.package = pkgs.jdk25;
      maven.enable = true;
      lsp.enable = true;
    };

    javascript = {
      enable = true;
      pnpm.enable = true;
      lsp.enable = true;
    };
  };
}

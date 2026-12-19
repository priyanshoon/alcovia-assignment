{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
    buildInputs = with pkgs; [
        go
        gopls
    ];

    shellHook = ''
        in the nix shell env
    '';
}

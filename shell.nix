{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
    buildInputs = with pkgs; [
        go
        gopls
    ];

    shellHook = ''
        echo "in the nix shell env"
    '';
}

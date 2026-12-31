{ pkgs, ... }:

{
  languages.go.enable = true;
  languages.go.package = pkgs.go_1_27;

  packages = [
    pkgs.golangci-lint
    pkgs.gotools
  ];

  env.GOTOOLCHAIN = "local";

  scripts.build.exec = "make build";
  scripts.test.exec = "make test";
  scripts.lint.exec = "make lint";
}

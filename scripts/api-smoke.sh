#!/usr/bin/env bash
# Consumer smoke for the published stubs module (ECO-040).
#
#   scripts/api-smoke.sh            # this checkout's api/, through a replace
#   scripts/api-smoke.sh api/v0.2.0 # a pushed tag, through the module proxy
#
# Builds a SetupServiceClient and an AuthorizationServiceClient from a scratch
# module outside this repo, the way core and the SDKs import the stubs. An
# import path under internal/ would fail here.
set -euo pipefail

mod=github.com/maintainerd/maintainerd-auth/api
version=${1:-}
repo=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT

cd "$scratch"
export GOWORK=off GOFLAGS=-mod=mod
go mod init example.com/apismoke >/dev/null 2>&1
cat > main.go <<'GO'
package main

import (
	"fmt"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	conn, err := grpc.NewClient("passthrough:///unused", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	_ = authv1.NewSetupServiceClient(conn)
	_ = authv1.NewAuthorizationServiceClient(conn)
	fmt.Println(authv1.File_maintainerd_auth_v1_setup_proto.Package())
}
GO
if [ -z "$version" ]; then
  go mod edit -require="$mod@v0.0.0-00010101000000-000000000000" -replace="$mod=$repo/api"
  go mod tidy >/dev/null
else
  # shortcut: a tag is api/vX.Y.Z in git, and the module version is vX.Y.Z.
  go get "$mod@${version#api/}"
  go mod tidy >/dev/null
fi
go build -o /dev/null .
out=$(go run .)
[ "$out" = "maintainerd.auth.v1" ] || { echo "unexpected proto package: $out" >&2; exit 1; }
echo "api module importable from an outside module (${version:-local checkout})"

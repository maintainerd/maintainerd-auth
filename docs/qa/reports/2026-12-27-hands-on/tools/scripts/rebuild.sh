# builds /tmp/all into /tmp/film/auth and restarts the local copy
set -e
cd /tmp/all; export PATH=/tmp/gl/go126/bin:/opt/node22/bin:$PATH GOROOT=/tmp/gl/go126 GOTOOLCHAIN=local GOFLAGS=-mod=vendor GOPROXY=off
if [ "$1" != go ]; then for a in console identity; do (cd web/$a && npm run build 2>&1 | tail -1); done; fi
git add -A; SRC=/tmp/all bash /tmp/vend/build.sh >/dev/null 2>&1
for a in console identity; do cp -r web/$a/dist/. /tmp/wt/internal/webui/$a/; done
cd /tmp/wt && go build -tags embedassets -ldflags "-X github.com/maintainerd/maintainerd-auth/internal/platform/config.AppVersion=0.2.1" -o /tmp/film/auth.new ./cmd/server
[ -f /tmp/film/server.pid ] && kill "$(cat /tmp/film/server.pid)" 2>/dev/null || true
sleep 1; mv /tmp/film/auth.new /tmp/film/auth
cd /tmp/film; setsid nohup bash run.sh > server.log 2>&1 & echo $! > /tmp/film/server.pid
for i in $(seq 1 30); do curl -s --noproxy '*' -o /dev/null http://127.0.0.1:8082/ready && break; sleep 1; done; curl -s --noproxy '*' http://127.0.0.1:8082/ready | head -c 200; echo

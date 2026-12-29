# up.sh before|after : that build on an empty database, behind the TLS edge
bash /tmp/film/stopit.sh; for p in 4000 4001 4002 4025; do P=$(ss -ltnp | grep ":$p " | grep -oE 'pid=[0-9]+' | cut -d= -f2 | sort -u); [ -n "$P" ] && kill $P; done; sleep 1
export PGPASSWORD=maintainerd; P="-h 127.0.0.1 -p 55432 -U maintainerd"; psql $P postgres -qc "drop database if exists offboard with (force)" -c "create database offboard"; redis-cli -p 56379 flushall >/dev/null
cd /tmp/all/web/e2e; export PATH=/opt/node22/bin:$PATH E2E_BIN=/tmp/qa/$1_bin/auth DB_PORT=55432 DB_NAME=offboard REDIS_ADDR=127.0.0.1:56379 SETUP_BOOTSTRAP_TOKEN=playwright-e2e-setup-token
setsid nohup scripts/stack.sh run > /tmp/qa/hands/server.log 2>&1 < /dev/null &
setsid nohup scripts/stack.sh tls > /tmp/qa/hands/tls.log 2>&1 < /dev/null &
setsid nohup node scripts/smtp-sink.mjs > /tmp/qa/hands/mail.log 2>&1 < /dev/null &
for i in $(seq 1 60); do curl -s --noproxy '*' http://127.0.0.1:8082/ready | grep -q '"ready"' && break; sleep .5; done
curl -s --noproxy '*' http://127.0.0.1:8082/ready; echo; curl -sk --noproxy '*' https://localhost:4001/login -o /dev/null -w '%{http_code}\n'

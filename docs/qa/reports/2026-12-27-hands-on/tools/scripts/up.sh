# starts the whole local stack again after a restart
cd /tmp/film; export PATH=/opt/node22/bin:$PATH; O=$(stat -c %U pg)
bash /tmp/film/hosts.sh
pg_isready -q -h 127.0.0.1 -p 5544 || { rm -f pg/postmaster.pid; setsid nohup su "$O" -s /bin/bash -c "/usr/lib/postgresql/16/bin/postgres -D /tmp/film/pg -p 5544 -k /tmp/film/pg" > pg.out 2>&1 < /dev/null & }
redis-cli -p 6399 ping >/dev/null 2>&1 || setsid nohup redis-server --port 6399 --save "" > redis.out 2>&1 < /dev/null &
pgrep -f smtp-sink >/dev/null || (cd /tmp/all/web/e2e; setsid nohup node scripts/smtp-sink.mjs > /tmp/film/smtp.out 2>&1 < /dev/null &)
for i in $(seq 1 20); do pg_isready -q -h 127.0.0.1 -p 5544 && break; sleep 1; done
pgrep -x nginx >/dev/null || nginx -c /tmp/film/ngx/nginx.conf
curl -s --noproxy '*' -o /dev/null http://127.0.0.1:8082/ready || { setsid nohup bash run.sh > server.log 2>&1 < /dev/null & echo $! > server.pid; }
for i in $(seq 1 30); do curl -s --noproxy '*' http://127.0.0.1:8082/ready | grep -q '"ready"' && break; sleep 1; done
curl -s --noproxy '*' http://127.0.0.1:8082/ready | head -c 200; echo; ss -ltnp | awk '{print $4}' | tr '\n' ' '

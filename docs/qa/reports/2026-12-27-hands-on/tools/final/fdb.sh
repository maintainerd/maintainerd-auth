# fdb.sh new | save N | load N : the empty database of the final pass, and its snapshots
cd /tmp/film; P="-h 127.0.0.1 -p 5544 -U maintainerd"
[ "$1" = save ] && { pg_dump $P -Fc final > final/$2.dump; cp final/state.json final/$2.state.json 2>/dev/null; mkdir -p final/ck$2; cp qa/F*.json final/ck$2/ 2>/dev/null; redis-cli -p 6399 save >/dev/null 2>&1; echo saved $2; exit; }
kill $(cat server.pid) 2>/dev/null; sleep 1.5
psql $P postgres -qc "drop database if exists final with (force)" -c "create database final"; redis-cli -p 6399 flushall >/dev/null
[ "$1" = load ] && { pg_restore $P -d final --no-owner final/$2.dump; cp final/$2.state.json final/state.json; rm -f qa/F*.json; cp final/ck$2/F*.json qa/ 2>/dev/null; }
[ "$1" = new ] && rm -f final/state.json final/results.jsonl qa/F*.json
setsid nohup bash run-final.sh > server.log 2>&1 < /dev/null & echo $! > server.pid
for i in $(seq 1 40); do curl -s --noproxy '*' http://127.0.0.1:8082/ready | grep -q '"ready"' && break; sleep 0.5; done; curl -s --noproxy '*' http://127.0.0.1:8082/ready | head -c 120; echo

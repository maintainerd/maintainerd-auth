# the upgrade from v0.2.2 with data, and back
export TZ=Asia/Manila; cd /tmp/film; P="-h 127.0.0.1 -p 5544 -U maintainerd"; Q="psql $P final -At"; OLD=/tmp/lib/old/auth-022
wait_(){ for i in $(seq 1 60); do curl -s --noproxy '*' http://127.0.0.1:8082/ready | grep -q '"ready"' && break; sleep 0.5; done; curl -s --noproxy '*' http://127.0.0.1:8082/ready | head -c 60; echo; }
sums(){ for t in $($Q -c "select tablename from pg_tables where schemaname='public' order by 1"); do echo "$t $($Q -c "select count(*),md5(coalesce(string_agg(x::text,'|' order by x::text),'')) from (select * from $t) x")"; done; }
cp final/state.json /tmp/lib/state.keep 2>/dev/null; bash stopit.sh; psql $P postgres -qc "drop database if exists final with (force)" -c "create database final"; redis-cli -p 6399 flushall >/dev/null
pg_restore $P -d final --no-owner final-022/06.dump; cp final-022/06.state.json final/state.json
BIN=$OLD setsid nohup bash run-final.sh > up_1.log 2>&1 < /dev/null & wait_; bash stopit.sh; sums > /tmp/s1.txt
setsid nohup bash run-final.sh > server.log 2>&1 < /dev/null & wait_; sums > /tmp/s2.txt
export DIFF="$(wc -l < /tmp/s1.txt) tables, changed: $(diff /tmp/s1.txt /tmp/s2.txt | grep '^>' | awk '{print $2}' | tr '\n' ' ')"; STEP=1 bash go.sh iso u4.mjs </dev/null | grep -E "^(PASS|FAIL|     )"; bash stopit.sh
BIN=$OLD MIGRATE_ON_BOOT=false setsid nohup bash run-final.sh > up_2.log 2>&1 < /dev/null & wait_; STEP=2 bash go.sh iso u4.mjs </dev/null | grep -E "^(PASS|FAIL|     )"; bash stopit.sh

K6_IMAGE := grafana/k6:2.4.0

# Host network, so that localhost is the server running on this machine. A -e
# without a value passes the variable through, and keeps the password off the
# command line of docker.
K6 := docker run --rm -i --network host \
	-e BASE -e TARGET -e SONG -e BENCH_USER -e BENCH_PASSWORD $(K6_IMAGE)

.PHONY: stress

stress:
	$(K6) run $(K6_ARGS) - < load/stress.js

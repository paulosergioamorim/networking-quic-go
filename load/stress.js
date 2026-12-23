import http from "k6/http";
import { check } from "k6";

const BASE = __ENV.BASE || "https://localhost:8443";

// One target per run, to tell which of them saturates first.
const TARGET = __ENV.TARGET || "catalog";

export const options = {
	insecureSkipTLSVerify: true,
	discardResponseBodies: true,
	scenarios: {
		stress: {
			// Keeps the request rate even when the server falls behind.
			executor: "ramping-arrival-rate",
			startRate: 50,
			timeUnit: "1s",
			preAllocatedVUs: 100,
			maxVUs: 1000,
			stages: [
				{ target: 200, duration: "1m" },
				{ target: 500, duration: "1m" },
				{ target: 1000, duration: "1m" },
				{ target: 2000, duration: "1m" },
				{ target: 0, duration: "30s" },
			],
		},
	},
	thresholds: {
		http_req_failed: [{ threshold: "rate<0.05", abortOnFail: true, delayAbortEval: "10s" }],
		http_req_duration: [{ threshold: "p(95)<1000", abortOnFail: true, delayAbortEval: "10s" }],
	},
};

// Logs in once: the server limits password attempts per IP and per username.
export function setup() {
	const res = http.post(
		`${BASE}/login`,
		{ username: __ENV.BENCH_USER, password: __ENV.BENCH_PASSWORD },
		{ redirects: 0 },
	);
	if (res.status !== 303) {
		throw new Error(`login failed with status ${res.status}`);
	}
	const cookie = Object.entries(res.cookies)
		.map(([name, values]) => `${name}=${values[0].value}`)
		.join("; ");
	return { cookie };
}

const requests = {
	catalog: (headers) => {
		const res = http.get(`${BASE}/`, { headers, redirects: 0 });
		check(res, { "200": (r) => r.status === 200 });
	},
	audio: (headers) => {
		const res = http.get(`${BASE}/songs/${__ENV.SONG || 1}/audio`, {
			headers: { ...headers, Range: "bytes=0-262143" },
			redirects: 0,
		});
		check(res, { "206": (r) => r.status === 206 });
	},
};

export default function ({ cookie }) {
	requests[TARGET]({ Cookie: cookie });
}

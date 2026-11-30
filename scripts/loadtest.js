import http from "k6/http";
import { check, sleep } from "k6";

export const options = {
  stages: [
    { duration: "10s", target: 20 },
    { duration: "30s", target: 50 },
    { duration: "10s", target: 0 },
  ],
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<250"],
  },
};

const BASE = __ENV.API_URL || "http://localhost:8080/api/v1";
const TOKEN = __ENV.API_TOKEN || "";

export default function () {
  const headers = {
    "Content-Type": "application/json",
    Authorization: `Bearer ${TOKEN}`,
  };

  const payload = JSON.stringify({
    type: "compute.hash",
    queue_name: "default",
    priority: 10,
    payload: { vu: __VU, iter: __ITER },
  });

  const res = http.post(`${BASE}/jobs`, payload, { headers });
  check(res, {
    "status is 201 or 200": (r) => r.status === 201 || r.status === 200,
  });
  sleep(0.1);
}

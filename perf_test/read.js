// GET /api/notes/all?limit=20: первая страница списка заметок случайного пользователя.
import http from 'k6/http';
import { check } from 'k6';
import { API, USERS, VUS, headers, report } from './common.js';

const sessions = JSON.parse(open(__ENV.SESSIONS));

export const options = {
  scenarios: {
    read: {
      executor: 'constant-vus',
      vus: VUS,
      duration: __ENV.READ_TIME || '2m',
    },
  },
  thresholds: { checks: ['rate==1'] },
  summaryTrendStats: ['avg', 'med', 'p(95)', 'p(99)', 'max'],
};

export default function () {
  const session = sessions[Math.floor(Math.random() * USERS)];
  const res = http.get(`${API}/notes/all?limit=20`, { headers: headers(session) });
  check(res, { 'статус 200': (r) => r.status === 200 });
}

export const handleSummary = report('read');

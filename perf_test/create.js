// POST /api/notes: ровно NOTES заметок, поровну на каждого пользователя.
import http from 'k6/http';
import exec from 'k6/execution';
import { check } from 'k6';
import { API, USERS, VUS, headers, report, words } from './common.js';

const sessions = JSON.parse(open(__ENV.SESSIONS));

export const options = {
  scenarios: {
    create: {
      executor: 'shared-iterations',
      vus: VUS,
      iterations: Number(__ENV.NOTES || 100000),
      maxDuration: '14m', // access-токен живёт 15 минут
    },
  },
  thresholds: { checks: ['rate==1'] },
  summaryTrendStats: ['avg', 'med', 'p(95)', 'p(99)', 'max'],
};

export default function () {
  const session = sessions[exec.scenario.iterationInTest % USERS];
  const note = { title: words(1, 6), header: words(3, 15), icon: '📒' };
  const res = http.post(`${API}/notes`, JSON.stringify(note), { headers: headers(session) });
  check(res, { 'статус 201': (r) => r.status === 201 });
}

export const handleSummary = report('create');

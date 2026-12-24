// Регистрация (MODE=signup) или вход (MODE=signin) тестовых пользователей.
// Сессии сохраняются в файл, чтобы эти запросы не попадали в замер.
import http from 'k6/http';
import { API, USERS, login } from './common.js';

export const options = { setupTimeout: '5m' };

export function setup() {
  const sessions = [];
  for (let i = 0; i < USERS; i++) {
    const res = http.post(
      `${API}/auth/${__ENV.MODE}`,
      JSON.stringify({ login: login(i), password: 'password123' }),
      { headers: { 'Content-Type': 'application/json' } },
    );
    if (res.status >= 300) {
      throw new Error(`${__ENV.MODE} ${login(i)}: ${res.status} ${res.body}`);
    }
    sessions.push({
      access: res.cookies.bnn_access[0].value,
      csrf: res.cookies.bnn_csrf[0].value,
    });
  }
  return sessions;
}

export default function () {}

export function handleSummary(data) {
  return { [__ENV.SESSIONS]: JSON.stringify(data.setup_data) };
}

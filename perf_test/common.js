export const API = __ENV.API;
export const USERS = 100;
export const VUS = Number(__ENV.VUS || 50);

const LETTERS = 'abcdefghijklmnopqrstuvwxyz';
const RU = 'абвгдежзиклмнопрстуфхцчшэюя';

function randomInt(min, max) {
  return min + Math.floor(Math.random() * (max - min + 1));
}

function word(min, max) {
  let s = '';
  for (let i = randomInt(min, max); i > 0; i--) {
    s += RU[randomInt(0, RU.length - 1)];
  }
  return s;
}

export function words(min, max) {
  const list = [];
  for (let i = randomInt(min, max); i > 0; i--) {
    list.push(word(2, 10));
  }
  const s = list.join(' ');
  return s[0].toUpperCase() + s.slice(1);
}

// Логины постоянные, чтобы тест чтения входил под теми же пользователями.
export function login(i) {
  return 'perf' + LETTERS[Math.floor(i / 26)] + LETTERS[i % 26];
}

export function headers(session) {
  return {
    'Content-Type': 'application/json',
    'X-CSRF-Token': session.csrf,
    Cookie: `bnn_access=${session.access}; bnn_csrf=${session.csrf}`,
  };
}

export function report(name) {
  return (data) => {
    const m = data.metrics;
    const d = m.http_req_duration.values;
    const ms = (v) => `${v.toFixed(1)} мс`;
    const seconds = data.state.testRunDurationMs / 1000;
    const lines = [
      `Тест:             ${name}`,
      `Потоков (VU):     ${VUS}`,
      `Время:            ${seconds.toFixed(1)} с`,
      `Запросов:         ${m.http_reqs.values.count}`,
      `RPS:              ${(m.http_reqs.values.count / seconds).toFixed(0)}`,
      `Ошибок:           ${m.checks.values.fails}`,
      `Среднее:          ${ms(d.avg)}`,
      `p50:              ${ms(d.med)}`,
      `p95:              ${ms(d['p(95)'])}`,
      `p99:              ${ms(d['p(99)'])}`,
      `Максимум:         ${ms(d.max)}`,
      `Получено данных:  ${(m.data_received.values.count / 1024 / 1024).toFixed(1)} МБ`,
    ];
    const text = lines.join('\n') + '\n';
    return { stdout: '\n' + text, [`${__ENV.OUT}/${name}.txt`]: text };
  };
}

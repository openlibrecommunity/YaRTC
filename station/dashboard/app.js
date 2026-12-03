'use strict';

const $ = id => document.getElementById(id);
let csrf = '';
let dirty = false;
const messageTimers = new Map();

function showDashboard(visible) {
  $('dashboard').hidden = !visible;
  $('login').hidden = visible;
}

async function api(path, data) {
  const response = await fetch('/api/' + path, {
    method: data === undefined ? 'GET' : 'POST',
    headers: {'Content-Type': 'application/json', 'X-CSRF-Token': csrf},
    body: data === undefined ? undefined : JSON.stringify(data),
  });
  if (response.status === 401) showDashboard(false);
  const result = await response.json();
  if (!response.ok) {
    throw Object.assign(new Error(result.error || 'Ошибка запроса'), {status: response.status});
  }
  return result;
}

function message(text, id = 'message', duration = 6500) {
  $(id).textContent = text;
  clearTimeout(messageTimers.get(id));
  messageTimers.set(id, setTimeout(() => { $(id).textContent = ''; }, duration));
}

function updateProxyFields() {
  $('proxyFields').hidden = $('mode').value === 'direct';
}

async function refresh() {
  try {
    const status = await api('status');
    csrf = status.csrf;
    if (!dirty) {
      $('stationLabel').value = status.label;
      $('enabled').checked = status.enabled;
      $('mode').value = status.outbound.mode || 'direct';
      $('address').value = status.outbound.address || '';
      $('username').value = status.outbound.username || '';
      updateProxyFields();
    }
    const opening = $('dashboard').hidden;
    showDashboard(true);
    if (opening) await createQR();
  } catch (error) {
    if (error.status !== 401) message(error.message);
  }
}

function action(handler, onError = error => message(error.message)) {
  return async event => {
    event.preventDefault();
    try {
      await handler();
    } catch (error) {
      onError(error);
    }
  };
}

function clearLoginError() {
  $('loginError').textContent = '';
  $('password').removeAttribute('aria-invalid');
}

$('password').oninput = clearLoginError;
$('loginForm').onsubmit = action(async () => {
  clearLoginError();
  const result = await api('login', {password: $('password').value});
  $('password').value = '';
  csrf = result.csrf;
  await refresh();
}, error => {
  $('loginError').textContent = error.message;
  if (error.status === 401) $('password').setAttribute('aria-invalid', 'true');
});

$('settingsToggle').onclick = () => {
  const show = $('settingsPanel').hidden;
  $('settingsPanel').hidden = !show;
  $('pairPanel').hidden = show;
  $('pairActions').hidden = show;
  $('panelTitle').hidden = !show;
  const label = show ? 'Закрыть настройки' : 'Настройки';
  $('settingsToggle').setAttribute('aria-label', label);
  $('settingsToggle').title = label;
  $('settingsToggle').setAttribute('aria-expanded', show);
};

$('settings').oninput = () => {
  dirty = true;
  updateProxyFields();
};
$('settings').onsubmit = action(async () => {
  const password = $('proxyPassword').value;
  await api('settings', {
    label: $('stationLabel').value,
    enabled: $('enabled').checked,
    outbound: {
      mode: $('mode').value,
      address: $('address').value.trim(),
      username: $('username').value,
      password,
    },
    keep_password: !password,
  });
  $('proxyPassword').value = '';
  dirty = false;
  message('Настройки сохранены', 'settingsMessage');
  await refresh();
}, error => message(error.message, 'settingsMessage'));

async function createQR() {
  if ($('pair').disabled) return;
  $('pair').disabled = true;
  try {
    const pair = await api('pair', {});
    const qr = qrcode(0, 'M');
    qr.addData(pair.uri);
    qr.make();
    $('qr').innerHTML = qr.createSvgTag({scalable: true, title: 'QR для привязки'});
    $('pairURI').value = pair.uri;
    $('pairBox').hidden = false;
    $('copy').disabled = false;
  } catch (error) {
    message(error.message, 'pairMessage');
  } finally {
    $('pair').disabled = false;
  }
}

$('pair').onclick = createQR;

$('copy').onclick = action(async () => {
  try {
    await navigator.clipboard.writeText($('pairURI').value);
    message('Ссылка скопирована', 'pairMessage', 1500);
  } catch {
    $('pairURI').focus();
    $('pairURI').select();
    message('Скопируйте выделенную ссылку', 'pairMessage');
  }
});

refresh();
setInterval(() => { if (!document.hidden) refresh(); }, 5000);

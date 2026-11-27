function lynxCSRFHeaders(extra) {
  const headers = Object.assign({}, extra || {});
  const meta = document.querySelector('meta[name="csrf-token"]');
  if (meta && meta.content) {
    headers['X-CSRF-Token'] = meta.content;
  }
  return headers;
}

async function lynxSetup() {
  const password = document.getElementById('password').value;
  const res = await fetch('/api/v1/setup', {
    method: 'POST',
    headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({ password }),
  });
  const data = await res.json();
  document.getElementById('out').textContent = JSON.stringify(data, null, 2);
}

async function lynxLogin() {
  const password = document.getElementById('password').value;
  const code = document.getElementById('totp').value;
  const res = await fetch('/api/v1/login', {
    method: 'POST',
    headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({ password }),
  });
  const data = await res.json();
  if (!res.ok) {
    window.alert(data.error || 'login failed');
    return;
  }
  const totpRes = await fetch('/api/v1/login/totp', {
    method: 'POST',
    headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({ pending_id: data.pending_id, code }),
  });
  const totpData = await totpRes.json();
  if (!totpRes.ok) {
    window.alert(totpData.error || 'totp failed');
    return;
  }
  window.location.href = '/app/events';
}

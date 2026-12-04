const lynxThemeKey = 'lynx-theme';

function lynxStoredTheme() {
  try {
    const theme = localStorage.getItem(lynxThemeKey);
    if (theme === 'light' || theme === 'dark') {
      return theme;
    }
  } catch {
    // private mode or disabled storage: stay with the system theme
  }
  return null;
}

function lynxSystemTheme() {
  return window.matchMedia('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light';
}

function lynxEffectiveTheme() {
  return lynxStoredTheme() || lynxSystemTheme();
}

function lynxApplyTheme(theme, persist) {
  const root = document.documentElement;
  if (theme === 'light' || theme === 'dark') {
    root.setAttribute('data-theme', theme);
    root.style.colorScheme = theme;
    if (persist) {
      try {
        localStorage.setItem(lynxThemeKey, theme);
      } catch {
        // ignore quota / private mode
      }
    }
  }
  lynxSyncThemeToggleTips();
}

function lynxThemeToggleTip() {
  return lynxEffectiveTheme() === 'dark'
    ? 'Switch to light appearance'
    : 'Switch to dark appearance';
}

function lynxSyncThemeToggleTips() {
  const tip = lynxThemeToggleTip();
  document.querySelectorAll('[data-theme-toggle]').forEach((el) => {
    el.setAttribute('aria-label', tip);
    el.setAttribute('data-tip', tip);
  });
}

function lynxToggleTheme() {
  const next = lynxEffectiveTheme() === 'dark' ? 'light' : 'dark';
  lynxApplyTheme(next, true);
}

document.addEventListener('click', (event) => {
  const toggle = event.target.closest('[data-theme-toggle]');
  if (!toggle) {
    return;
  }
  event.preventDefault();
  lynxToggleTheme();
});

function lynxCSRFHeaders(extra) {
  const headers = Object.assign({}, extra || {});
  const meta = document.querySelector('meta[name="csrf-token"]');
  if (meta && meta.content) {
    headers['X-CSRF-Token'] = meta.content;
  }
  return headers;
}

let lynxSetupResult = null;
let lynxTOTPVerified = false;
let lynxVerifyExpired = false;

function lynxShowSetupError(message) {
  const box = document.getElementById('setup-error');
  box.textContent = message;
  box.hidden = false;
}

function lynxTogglePassword() {
  const show = document.getElementById('show-password').checked;
  const type = show ? 'text' : 'password';
  document.getElementById('password').type = type;
  document.getElementById('password-confirm').type = type;
}

function lynxToggleSecret(id, btn) {
  const input = document.getElementById(id);
  const show = input.type === 'password';
  input.type = show ? 'text' : 'password';
  btn.textContent = show ? 'Hide' : 'Show';
}

async function lynxCopyText(text, btn) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const area = document.createElement('textarea');
    area.value = text;
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    document.execCommand('copy');
    area.remove();
  }
  if (btn) {
    const label = btn.textContent;
    btn.textContent = 'Copied';
    setTimeout(() => {
      btn.textContent = label;
    }, 1500);
  }
}

function lynxCopyField(id, btn) {
  lynxCopyText(document.getElementById(id).value, btn);
}

function lynxCopyAuditID(btn) {
  const text = btn.getAttribute('data-copy') || '';
  if (!text) {
    return;
  }
  lynxCopyText(text, btn);
}

function lynxCopyOtpauth(btn) {
  if (lynxSetupResult && lynxSetupResult.otpauth_url) {
    lynxCopyText(lynxSetupResult.otpauth_url, btn);
  }
}

function lynxCopyRecoveryCodes(btn) {
  if (lynxSetupResult) {
    lynxCopyText(lynxSetupResult.recovery_codes.join('\n'), btn);
  }
}

function lynxDownloadText(filename, text) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  link.click();
  URL.revokeObjectURL(url);
}

function lynxDownloadRecoveryCodes() {
  if (lynxSetupResult) {
    lynxDownloadText(
      'lynx-recovery-codes.txt',
      lynxSetupResult.recovery_codes.join('\n') + '\n',
    );
  }
}

function lynxDownloadSetupBackup() {
  if (!lynxSetupResult) {
    return;
  }
  const d = lynxSetupResult;
  const lines = [
    'Lynx setup secrets - store offline, shown only once.',
    '',
    'TOTP secret: ' + d.totp_secret,
    'otpauth URL: ' + (d.otpauth_url || ''),
    '',
    'Recovery codes:',
    ...d.recovery_codes,
    '',
    'Bootstrap ingest token: ' + d.ingest_token,
    '',
    d.note || '',
    '',
  ];
  lynxDownloadText('lynx-setup.txt', lines.join('\n'));
}

function lynxRenderTOTPQR(otpauthURL) {
  const box = document.getElementById('totp-qr');
  if (!otpauthURL || typeof window.qrcode !== 'function') {
    box.textContent = 'QR code unavailable. Enter the TOTP secret manually.';
    return;
  }
  try {
    const qr = window.qrcode(0, 'M');
    qr.addData(otpauthURL);
    qr.make();
    box.innerHTML = qr.createSvgTag({ cellSize: 4, margin: 8, scalable: true });
  } catch {
    box.textContent = 'QR code unavailable. Enter the TOTP secret manually.';
  }
}

function lynxToggleFinish() {
  const saved = document.getElementById('saved-confirm').checked;
  document.getElementById('setup-finish').disabled = !(
    saved &&
    (lynxTOTPVerified || lynxVerifyExpired)
  );
  const hint = document.getElementById('setup-finish-hint');
  if (lynxTOTPVerified) {
    hint.textContent = saved ? '' : 'Confirm you saved everything to continue.';
  } else if (lynxVerifyExpired) {
    hint.textContent = saved
      ? 'Verification expired. Sign-in will check your code.'
      : 'Verification expired. Confirm you saved everything; sign-in will check your code.';
  } else {
    hint.textContent =
      'Verify the authenticator code above and confirm you saved everything to continue.';
  }
}

function lynxShowVerifyError(message) {
  const box = document.getElementById('totp-verify-error');
  box.textContent = message;
  box.hidden = false;
}

async function lynxVerifySetupTOTP() {
  const input = document.getElementById('totp-verify-code');
  const btn = document.getElementById('totp-verify-btn');
  const code = input.value.trim();
  if (!/^\d{6}$/.test(code)) {
    lynxShowVerifyError('Enter the 6-digit code from your authenticator.');
    return;
  }
  if (!lynxSetupResult || !lynxSetupResult.verification_id) {
    lynxShowVerifyError(
      'Verification is not available. Sign in to check the code.',
    );
    return;
  }
  btn.disabled = true;
  btn.textContent = 'Verifying...';
  let res;
  let data;
  try {
    res = await fetch('/api/v1/setup/verify-totp', {
      method: 'POST',
      headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify({
        verification_id: lynxSetupResult.verification_id,
        code,
      }),
    });
    data = await res.json();
  } catch {
    btn.disabled = false;
    btn.textContent = 'Verify';
    lynxShowVerifyError(
      'Verification request failed. Check that the server is running.',
    );
    return;
  }
  if (!res.ok) {
    if (data.error && data.error.startsWith('verification expired')) {
      lynxVerifyExpired = true;
      input.disabled = true;
      btn.textContent = 'Expired';
      lynxShowVerifyError(data.error);
      lynxToggleFinish();
      return;
    }
    btn.disabled = false;
    btn.textContent = 'Verify';
    lynxShowVerifyError(data.error || 'Verification failed.');
    return;
  }
  lynxTOTPVerified = true;
  document.getElementById('totp-verify-error').hidden = true;
  document.getElementById('totp-verify-ok').hidden = false;
  input.disabled = true;
  btn.textContent = 'Verified';
  lynxToggleFinish();
}

function lynxRenderRecoveryCodes(codes) {
  const list = document.getElementById('recovery-codes');
  list.textContent = '';
  for (const code of codes) {
    const item = document.createElement('li');
    item.className = 'recovery-code';
    const text = document.createElement('code');
    text.textContent = code;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'btn btn-sm btn-ghost';
    btn.textContent = 'Copy';
    btn.addEventListener('click', () => lynxCopyText(code, btn));
    item.append(text, btn);
    list.appendChild(item);
  }
}

async function lynxSetup(event) {
  event.preventDefault();
  const password = document.getElementById('password').value;
  const confirm = document.getElementById('password-confirm').value;
  if (password.length < 8) {
    lynxShowSetupError('Password must be at least 8 characters.');
    return false;
  }
  if (password !== confirm) {
    lynxShowSetupError('Passwords do not match.');
    return false;
  }
  const submit = document.getElementById('setup-submit');
  submit.disabled = true;
  submit.textContent = 'Creating...';
  let res;
  let data;
  try {
    res = await fetch('/api/v1/setup', {
      method: 'POST',
      headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify({ password }),
    });
    data = await res.json();
  } catch {
    submit.disabled = false;
    submit.textContent = 'Create owner account';
    lynxShowSetupError(
      'Setup request failed. Check that the server is running.',
    );
    return false;
  }
  if (!res.ok) {
    submit.disabled = false;
    submit.textContent = 'Create owner account';
    lynxShowSetupError(data.error || 'Setup failed.');
    return false;
  }
  lynxSetupResult = data;
  lynxTOTPVerified = false;
  lynxVerifyExpired = false;
  document.getElementById('totp-verify-code').value = '';
  document.getElementById('totp-verify-error').hidden = true;
  document.getElementById('totp-verify-ok').hidden = true;
  lynxToggleFinish();
  document.getElementById('totp-secret').value = data.totp_secret;
  document.getElementById('ingest-token').value = data.ingest_token;
  document.getElementById('setup-note').textContent = data.note || '';
  const otpauth = document.getElementById('otpauth-link');
  if (data.otpauth_url) {
    otpauth.href = data.otpauth_url;
  } else {
    otpauth.hidden = true;
  }
  lynxRenderTOTPQR(data.otpauth_url);
  lynxRenderRecoveryCodes(data.recovery_codes || []);
  document.getElementById('password').value = '';
  document.getElementById('password-confirm').value = '';
  document.getElementById('setup-form').hidden = true;
  document.getElementById('setup-error').hidden = true;
  document.getElementById('setup-result').hidden = false;
  return false;
}

// lynxGoBack returns to the real previous page when it is a same-origin
// page in this tab's history; otherwise it follows the link's href, which
// stays the no-JS and direct-open fallback.
function lynxGoBack(event) {
  if (
    event &&
    (event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey ||
      (typeof event.button === 'number' && event.button !== 0))
  ) {
    return true;
  }
  if (event) {
    event.preventDefault();
  }
  const fallback =
    event && event.currentTarget && event.currentTarget.href
      ? event.currentTarget.href
      : '/app/';
  if (window.history.length > 1 && document.referrer) {
    try {
      const referrer = new URL(document.referrer);
      if (
        referrer.origin === window.location.origin &&
        referrer.href !== window.location.href
      ) {
        window.history.back();
        return false;
      }
    } catch {
      // Invalid referrer: use the link fallback below.
    }
  }
  window.location.href = fallback;
  return false;
}

async function lynxLogout() {
  try {
    await fetch('/api/v1/logout', {
      method: 'POST',
      headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify({}),
    });
  } catch {
    // The session cookie is cleared server-side on success; on failure the
    // login page is still the right place to land.
  }
  window.location.href = '/app/login';
}

function lynxShowLoginError(message) {
  const box = document.getElementById('login-error');
  box.textContent = message;
  box.hidden = false;
}

async function lynxLogin(event) {
  event.preventDefault();
  const submit = document.getElementById('login-submit');
  const password = document.getElementById('password').value;
  const code = document.getElementById('totp').value;
  document.getElementById('login-error').hidden = true;
  submit.disabled = true;
  submit.textContent = 'Signing in...';
  const fail = (message) => {
    submit.disabled = false;
    submit.textContent = 'Continue';
    lynxShowLoginError(message);
    return false;
  };
  let res;
  let data;
  try {
    res = await fetch('/api/v1/login', {
      method: 'POST',
      headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify({ password }),
    });
    data = await res.json();
  } catch {
    return fail('Sign-in request failed. Check that the server is running.');
  }
  if (!res.ok) {
    return fail(data.error || 'Sign-in failed.');
  }
  let totpRes;
  let totpData;
  try {
    totpRes = await fetch('/api/v1/login/totp', {
      method: 'POST',
      headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify({ pending_id: data.pending_id, code }),
    });
    totpData = await totpRes.json();
  } catch {
    return fail('Sign-in request failed. Check that the server is running.');
  }
  if (!totpRes.ok) {
    return fail(totpData.error || 'TOTP verification failed.');
  }
  window.location.href = '/app/events';
  return false;
}

function lynxShowDialog(dialog) {
  if (typeof dialog.showModal === 'function') {
    dialog.showModal();
  } else {
    dialog.setAttribute('open', '');
  }
}

function lynxCloseDialog(dialog) {
  if (typeof dialog.close === 'function') {
    dialog.close();
  } else {
    dialog.removeAttribute('open');
  }
}

async function lynxTokenRequest(url, options) {
  const res = await fetch(url, options);
  let data = {};
  try {
    data = await res.json();
  } catch {
    data = {};
  }
  if (!res.ok) {
    throw new Error(data.error || 'Request failed (' + res.status + ').');
  }
  return data;
}

function lynxTokenIsRead(scope) {
  const value = String(scope || '')
    .trim()
    .toLowerCase();
  return value === 'read' || value === 'read-only' || value === 'readonly';
}

function lynxTokenScopeLabel(scope) {
  return lynxTokenIsRead(scope) ? 'Read-only' : 'Ingest';
}

function lynxSyncCreateTokenKind() {
  const scopeEl = document.getElementById('create-token-scope');
  const block = document.getElementById('create-token-sources-block');
  const isRead = scopeEl && lynxTokenIsRead(scopeEl.value);
  if (block) {
    block.hidden = !!isRead;
  }
  if (isRead) {
    const limit = document.getElementById('create-token-limit-sources');
    const fields = document.getElementById('create-token-sources-fields');
    if (limit) {
      limit.checked = false;
    }
    if (fields) {
      fields.hidden = true;
    }
  }
}

function lynxParseTokenSources(raw, limitEnabled) {
  if (!limitEnabled) {
    return [];
  }
  return String(raw || '')
    .split(/[,\n]/)
    .map((s) => s.trim())
    .filter((s) => s.length > 0);
}

function lynxOpenCreateToken() {
  const dialog = document.getElementById('create-token-dialog');
  const errorBox = document.getElementById('create-token-error');
  const submit = document.getElementById('create-token-submit');
  errorBox.hidden = true;
  errorBox.textContent = '';
  document.getElementById('create-token-form').reset();
  const scopeEl = document.getElementById('create-token-scope');
  if (scopeEl) {
    scopeEl.value = 'ingest';
  }
  lynxSyncCreateTokenKind();
  const sourceFields = document.getElementById('create-token-sources-fields');
  if (sourceFields) {
    sourceFields.hidden = true;
  }
  submit.disabled = false;
  submit.textContent = 'Create';
  lynxShowDialog(dialog);
  document.getElementById('create-token-name').focus();
}

function lynxCloseCreateToken() {
  lynxCloseDialog(document.getElementById('create-token-dialog'));
}

async function lynxCreateToken(event) {
  event.preventDefault();
  const nameInput = document.getElementById('create-token-name');
  const errorBox = document.getElementById('create-token-error');
  const submit = document.getElementById('create-token-submit');
  const name = nameInput.value.trim();
  if (!name) {
    errorBox.textContent = 'Name is required.';
    errorBox.hidden = false;
    return false;
  }
  const note = document.getElementById('create-token-note').value.trim();
  const scopeEl = document.getElementById('create-token-scope');
  const scope = scopeEl ? scopeEl.value : 'ingest';
  const allowedSources = lynxTokenIsRead(scope)
    ? []
    : lynxParseTokenSources(
        document.getElementById('create-token-sources').value,
        document.getElementById('create-token-limit-sources').checked,
      );
  submit.disabled = true;
  submit.textContent = 'Creating...';
  let data;
  try {
    data = await lynxTokenRequest('/api/v1/tokens', {
      method: 'POST',
      headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify({
        name,
        note,
        scope,
        allowed_sources: allowedSources,
      }),
    });
  } catch (err) {
    submit.disabled = false;
    submit.textContent = 'Create';
    errorBox.textContent = err.message;
    errorBox.hidden = false;
    return false;
  }
  lynxCloseCreateToken();
  const value = document.getElementById('created-token-value');
  value.type = 'password';
  value.value = data.token || '';
  document.getElementById('created-token-toggle').textContent = 'Show';
  const hint = document.getElementById('created-token-name');
  hint.textContent = 'Name: ' + name;
  hint.hidden = false;
  const kindLabel = document.getElementById('created-token-kind-label');
  if (kindLabel) {
    kindLabel.textContent = lynxTokenIsRead(data.scope || scope)
      ? 'Read-only token'
      : 'Ingest token';
  }
  lynxShowDialog(document.getElementById('created-token-dialog'));
  return false;
}

let lynxCreatedTokenClosing = false;

function lynxFinishCreatedToken() {
  if (lynxCreatedTokenClosing) {
    return;
  }
  lynxCreatedTokenClosing = true;
  const value = document.getElementById('created-token-value');
  value.value = '';
  value.type = 'password';
  const dialog = document.getElementById('created-token-dialog');
  if (dialog && typeof dialog.close === 'function' && dialog.open) {
    dialog.close();
  } else if (dialog) {
    lynxCloseDialog(dialog);
  }
  window.location.reload();
}

function lynxCloseEditToken() {
  lynxCloseDialog(document.getElementById('edit-token-dialog'));
}

function lynxOpenEditToken(btn) {
  const dialog = document.getElementById('edit-token-dialog');
  const errorBox = document.getElementById('edit-token-error');
  const submit = document.getElementById('edit-token-submit');
  errorBox.hidden = true;
  errorBox.textContent = '';
  document.getElementById('edit-token-id').value = btn.dataset.tokenId || '';
  document.getElementById('edit-token-name').value =
    btn.dataset.tokenName || '';
  document.getElementById('edit-token-note').value =
    btn.dataset.tokenNote || '';
  const sources = btn.dataset.tokenSources || '';
  document.getElementById('edit-token-sources').value = sources;
  const isRead = lynxTokenIsRead(btn.dataset.tokenScope);
  const kind = document.getElementById('edit-token-kind');
  if (kind) {
    kind.textContent = lynxTokenScopeLabel(btn.dataset.tokenScope);
  }
  const sourceBlock = document.getElementById('edit-token-sources-block');
  if (sourceBlock) {
    sourceBlock.hidden = isRead;
  }
  const limit = !isRead && sources.trim().length > 0;
  document.getElementById('edit-token-limit-sources').checked = limit;
  document.getElementById('edit-token-sources-fields').hidden = !limit;
  submit.disabled = false;
  submit.textContent = 'Save';
  lynxShowDialog(dialog);
  document.getElementById('edit-token-name').focus();
}

async function lynxSaveToken(event) {
  event.preventDefault();
  const id = document.getElementById('edit-token-id').value.trim();
  const name = document.getElementById('edit-token-name').value.trim();
  const errorBox = document.getElementById('edit-token-error');
  const submit = document.getElementById('edit-token-submit');
  if (!name) {
    errorBox.textContent = 'Name is required.';
    errorBox.hidden = false;
    return false;
  }
  const note = document.getElementById('edit-token-note').value.trim();
  const editKind = document.getElementById('edit-token-kind');
  const isRead = !!(editKind && editKind.textContent === 'Read-only');
  const allowedSources = isRead
    ? []
    : lynxParseTokenSources(
        document.getElementById('edit-token-sources').value,
        document.getElementById('edit-token-limit-sources').checked,
      );
  submit.disabled = true;
  submit.textContent = 'Saving...';
  try {
    await lynxTokenRequest('/api/v1/tokens/' + encodeURIComponent(id), {
      method: 'PATCH',
      headers: lynxCSRFHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify({ name, note, allowed_sources: allowedSources }),
    });
  } catch (err) {
    submit.disabled = false;
    submit.textContent = 'Save';
    errorBox.textContent = err.message;
    errorBox.hidden = false;
    return false;
  }
  lynxCloseEditToken();
  window.location.reload();
  return false;
}

async function lynxRevokeToken(btn) {
  const id = btn.dataset.tokenId;
  const name = btn.dataset.tokenName;
  if (
    !window.confirm(
      'Revoke token "' +
        name +
        '"? This cannot be undone. Clients using it will stop working.',
    )
  ) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxTokenRequest('/api/v1/tokens/' + encodeURIComponent(id), {
      method: 'DELETE',
      headers: lynxCSRFHeaders(),
    });
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

async function lynxUnlinkGitHub(btn) {
  const login = btn.dataset.githubLogin;
  const who = login ? '"@' + login + '"' : 'the connected GitHub account';
  if (
    !window.confirm(
      'Unlink ' +
        who +
        '? This removes the sealed GitHub token from Lynx. Panel sign-in is unchanged.',
    )
  ) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxTokenRequest('/api/v1/oauth/github', {
      method: 'DELETE',
      headers: lynxCSRFHeaders(),
    });
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

async function lynxUnlinkSlack(btn) {
  const team = btn.dataset.slackTeam;
  const who = team ? '"' + team + '"' : 'the connected Slack workspace';
  if (
    !window.confirm(
      'Unlink ' +
        who +
        '? This removes the sealed Slack bot token from Lynx. Panel sign-in is unchanged.',
    )
  ) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxTokenRequest('/api/v1/oauth/slack', {
      method: 'DELETE',
      headers: lynxCSRFHeaders(),
    });
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

async function lynxUnlinkTrello(btn) {
  const user = btn.dataset.trelloUser;
  const who = user ? '"' + user + '"' : 'the connected Trello account';
  if (
    !window.confirm(
      'Unlink ' +
        who +
        '? This removes the sealed Trello token and unregisters Lynx webhooks. Panel sign-in is unchanged.',
    )
  ) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxTokenRequest('/api/v1/oauth/trello', {
      method: 'DELETE',
      headers: lynxCSRFHeaders(),
    });
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

function lynxLocalTimeFormatter(withSeconds) {
  const options = {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
    timeZoneName: 'short',
  };
  if (withSeconds) {
    options.second = '2-digit';
  }
  return new Intl.DateTimeFormat(undefined, options);
}

function lynxFormatRelative(iso) {
  if (!iso) {
    return '';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const deltaSec = Math.round((date.getTime() - Date.now()) / 1000);
  const abs = Math.abs(deltaSec);
  const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  if (abs < 60) {
    return rtf.format(deltaSec, 'second');
  }
  if (abs < 3600) {
    return rtf.format(Math.round(deltaSec / 60), 'minute');
  }
  if (abs < 86400) {
    return rtf.format(Math.round(deltaSec / 3600), 'hour');
  }
  if (abs < 86400 * 7) {
    return rtf.format(Math.round(deltaSec / 86400), 'day');
  }
  return lynxFormatInstant(iso, false);
}

function lynxFormatInstant(iso, withSeconds) {
  if (!iso) {
    return '';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const parts = lynxLocalTimeFormatter(withSeconds).formatToParts(date);
  const value = (type) => {
    const part = parts.find((item) => item.type === type);
    return part ? part.value : '';
  };
  let time = value('hour') + ':' + value('minute');
  if (withSeconds) {
    time += ':' + value('second');
  }
  const formatted =
    value('year') + '-' + value('month') + '-' + value('day') + ' ' + time;
  const zone = value('timeZoneName');
  return zone ? formatted + ' ' + zone : formatted;
}

function lynxFormatParts(date, withSeconds) {
  const parts = lynxLocalTimeFormatter(withSeconds).formatToParts(date);
  const value = (type) => {
    const part = parts.find((item) => item.type === type);
    return part ? part.value : '';
  };
  return value;
}

function lynxFormatInstantClock(iso) {
  if (!iso) {
    return '';
  }
  const date = iso instanceof Date ? iso : new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const value = lynxFormatParts(date, true);
  return (
    value('year') +
    '-' +
    value('month') +
    '-' +
    value('day') +
    ' ' +
    value('hour') +
    ':' +
    value('minute') +
    ':' +
    value('second')
  );
}

function lynxFormatInstantMinutes(iso) {
  if (!iso) {
    return '';
  }
  const date = iso instanceof Date ? iso : new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const value = lynxFormatParts(date, false);
  return (
    value('year') +
    '-' +
    value('month') +
    '-' +
    value('day') +
    ' ' +
    value('hour') +
    ':' +
    value('minute')
  );
}

function lynxFormatMonthDay(iso) {
  if (!iso) {
    return '';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const value = lynxFormatParts(date, false);
  return value('month') + '-' + value('day');
}

function lynxFormatMonthDayTime(iso) {
  if (!iso) {
    return '';
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const value = lynxFormatParts(date, false);
  return (
    value('month') +
    '-' +
    value('day') +
    ' ' +
    value('hour') +
    ':' +
    value('minute')
  );
}

function lynxFormatGMTOffset(date) {
  const minutes = -date.getTimezoneOffset();
  const sign = minutes >= 0 ? '+' : '-';
  const abs = Math.abs(minutes);
  const hours = Math.floor(abs / 60);
  const rest = abs % 60;
  if (rest === 0) {
    return 'GMT' + sign + hours;
  }
  return 'GMT' + sign + hours + ':' + String(rest).padStart(2, '0');
}

function lynxFormatBucketRange(iso) {
  const startDate = new Date(iso);
  if (!iso || Number.isNaN(startDate.getTime())) {
    return '';
  }
  const start = lynxFormatInstantMinutes(startDate);
  const end = lynxFormatInstantMinutes(
    new Date(startDate.getTime() + 60 * 60 * 1000),
  );
  if (start.slice(0, 10) === end.slice(0, 10)) {
    return start + '–' + end.slice(11);
  }
  return start + ' – ' + end;
}

function lynxLocalTimeNodes(scope, selector) {
  const root = scope && scope.querySelectorAll ? scope : document;
  const nodes = [];
  if (root.matches && root.matches(selector)) {
    nodes.push(root);
  }
  if (root.querySelectorAll) {
    nodes.push(...root.querySelectorAll(selector));
  }
  return nodes;
}

function lynxFormatLocalTimes(scope) {
  lynxLocalTimeNodes(scope, 'time[data-local]').forEach((el) => {
    const iso = el.getAttribute('datetime');
    const kind = el.getAttribute('data-local');
    let text;
    if (kind === 'relative') {
      text = lynxFormatRelative(iso);
      const full = lynxFormatInstant(iso, false);
      if (full) {
        el.setAttribute('title', full);
      }
    } else if (kind === 'minutes') {
      text = lynxFormatInstantMinutes(iso);
    } else if (kind === 'clock') {
      text = lynxFormatInstantClock(iso);
    } else if (kind === 'md') {
      text = lynxFormatMonthDay(iso);
    } else if (kind === 'mdhm') {
      text = lynxFormatMonthDayTime(iso);
      const full = lynxFormatInstant(iso, false);
      if (full) {
        el.setAttribute('title', full);
      }
    } else {
      text = lynxFormatInstant(iso, kind === 'datetime');
    }
    if (!text) {
      return;
    }
    el.textContent = text;
    el.setAttribute('data-ready', '');
  });
  lynxLocalTimeNodes(scope, '[data-local-option]').forEach((el) => {
    const iso = el.getAttribute('data-local-option');
    const text = lynxFormatInstant(iso, false);
    if (!text) {
      return;
    }
    const rest = el.textContent.split(' · ').slice(1).join(' · ');
    el.textContent = rest ? text + ' · ' + rest : text;
  });
  lynxLocalTimeNodes(scope, '[data-local-title]').forEach((el) => {
    const range = lynxFormatBucketRange(el.getAttribute('data-local-title'));
    if (!range) {
      return;
    }
    const count = Number(el.getAttribute('data-count') || '0');
    const noun = count === 1 ? 'event' : 'events';
    const text = range + ' · ' + count + ' ' + noun;
    const tip = el.querySelector('.chart-tooltip');
    if (tip) {
      tip.textContent = text;
    } else {
      el.setAttribute('title', text);
    }
  });
  lynxLocalTimeNodes(scope, '[data-local-offset]').forEach((el) => {
    const off = lynxFormatGMTOffset(new Date());
    if (off) {
      el.textContent = ' (' + off + ')';
    }
  });
  lynxLocalTimeNodes(scope, '[data-local-aria="timeline"]').forEach((el) => {
    const text = lynxFormatInstant(el.getAttribute('data-peak'), false);
    if (!text) {
      return;
    }
    const total = el.getAttribute('data-total') || '0';
    const buckets = el.getAttribute('data-buckets') || '0';
    const peak = el.getAttribute('data-peak-count') || '0';
    el.setAttribute(
      'aria-label',
      'Bar chart of events per bucket: ' +
        total +
        ' events across ' +
        buckets +
        ' buckets, peaking at ' +
        peak +
        ' events at ' +
        text +
        '.',
    );
  });
}

function lynxOnLocalTimeSwap(event) {
  const elt = (event.detail && event.detail.elt) || event.target;
  lynxFormatLocalTimes(elt);
}

function lynxInitLocalTimes() {
  lynxFormatLocalTimes(document);
  document.body.addEventListener('htmx:afterSwap', lynxOnLocalTimeSwap);
  document.body.addEventListener('htmx:afterSettle', lynxOnLocalTimeSwap);
}

function lynxInitRowMenus() {
  document.addEventListener('click', (event) => {
    document.querySelectorAll('details.row-menu[open]').forEach((menu) => {
      if (!menu.contains(event.target)) {
        menu.removeAttribute('open');
      }
    });
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') {
      return;
    }
    document.querySelectorAll('details.row-menu[open]').forEach((menu) => {
      menu.removeAttribute('open');
    });
  });
}

function lynxSetSiteNavOpen(open) {
  const nav = document.getElementById('site-primary-nav');
  const btn = document.querySelector('.site-nav-toggle');
  if (!nav || !btn) {
    return;
  }
  nav.classList.toggle('is-open', open);
  btn.setAttribute('aria-expanded', open ? 'true' : 'false');
  btn.setAttribute('aria-label', open ? 'Close menu' : 'Open menu');
}

function lynxInitSiteNav() {
  const nav = document.getElementById('site-primary-nav');
  const btn = document.querySelector('.site-nav-toggle');
  if (!nav || !btn) {
    return;
  }
  btn.addEventListener('click', (event) => {
    event.stopPropagation();
    lynxSetSiteNavOpen(!nav.classList.contains('is-open'));
  });
  document.addEventListener('click', (event) => {
    if (!nav.classList.contains('is-open')) {
      return;
    }
    if (nav.contains(event.target) || btn.contains(event.target)) {
      return;
    }
    lynxSetSiteNavOpen(false);
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || !nav.classList.contains('is-open')) {
      return;
    }
    lynxSetSiteNavOpen(false);
    btn.focus();
  });
}

function lynxInitAppUI() {
  lynxInitLocalTimes();
  lynxInitRowMenus();
  lynxInitSiteNav();
  lynxSyncThemeToggleTips();
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', lynxInitAppUI);
} else {
  lynxInitAppUI();
}

// Inline on* handlers in the templ templates resolve these through window;
// they have no caller inside this file.
Object.assign(window, {
  lynxGoBack,
  lynxLogin,
  lynxLogout,
  lynxSetup,
  lynxVerifySetupTOTP,
  lynxTogglePassword,
  lynxToggleSecret,
  lynxToggleFinish,
  lynxCopyField,
  lynxCopyOtpauth,
  lynxCopyRecoveryCodes,
  lynxDownloadRecoveryCodes,
  lynxDownloadSetupBackup,
  lynxOpenCreateToken,
  lynxCloseCreateToken,
  lynxCreateToken,
  lynxFinishCreatedToken,
  lynxOpenEditToken,
  lynxCloseEditToken,
  lynxSaveToken,
  lynxRevokeToken,
  lynxUnlinkGitHub,
  lynxUnlinkSlack,
  lynxUnlinkTrello,
  lynxCopyAuditID,
});

function lynxNotifyCSRFHeaders(extra) {
  const headers = Object.assign({}, extra || {});
  const meta = document.querySelector('meta[name="csrf-token"]');
  if (meta && meta.content) {
    headers['X-CSRF-Token'] = meta.content;
  }
  return headers;
}

function lynxNotifyJSONHeaders() {
  return lynxNotifyCSRFHeaders({ 'Content-Type': 'application/json' });
}

async function lynxNotifyRequest(url, options) {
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

function lynxChannelKindFields() {
  return document.querySelectorAll('[data-channel-kind-fields]');
}

function lynxShowChannelKindFields(kind) {
  lynxChannelKindFields().forEach((block) => {
    block.hidden = block.dataset.channelKindFields !== kind;
  });
}

function lynxClearChannelFormStatus() {
  const errorBox = document.getElementById('channel-form-error');
  errorBox.hidden = true;
  errorBox.textContent = '';
  const okBox = document.getElementById('channel-form-ok');
  if (okBox) {
    okBox.hidden = true;
    okBox.textContent = '';
  }
}

function lynxResetChannelForm() {
  const form = document.getElementById('channel-form');
  form.reset();
  document.getElementById('channel-id').value = '';
  document.getElementById('channel-enabled').checked = true;
  document.getElementById('channel-password').placeholder = '';
  document.getElementById('channel-kind').value = 'inapp';
  lynxShowChannelKindFields('inapp');
  lynxClearChannelFormStatus();
  const submit = document.getElementById('channel-form-submit');
  submit.disabled = false;
  submit.textContent = 'Save';
}

function lynxOpenCreateChannel() {
  lynxResetChannelForm();
  document.getElementById('channel-dialog-title').textContent = 'New channel';
  lynxShowDialog(document.getElementById('channel-dialog'));
  document.getElementById('channel-name').focus();
}

function lynxCloseChannelDialog() {
  lynxCloseDialog(document.getElementById('channel-dialog'));
}

function lynxEditChannel(btn) {
  lynxResetChannelForm();
  document.getElementById('channel-dialog-title').textContent = 'Edit channel';
  document.getElementById('channel-id').value = btn.dataset.channelId || '';
  document.getElementById('channel-name').value = btn.dataset.channelName || '';
  const kind = btn.dataset.channelKind || 'inapp';
  document.getElementById('channel-kind').value = kind;
  document.getElementById('channel-enabled').checked =
    btn.dataset.channelEnabled === 'true';
  lynxShowChannelKindFields(kind);
  let config = {};
  try {
    config = JSON.parse(btn.dataset.channelConfig || '{}');
  } catch {
    config = {};
  }
  document.getElementById('channel-webhook-url').value = config.url || '';
  document.getElementById('channel-ntfy-url').value = config.url || '';
  document.getElementById('channel-ntfy-topic').value = config.topic || '';
  document.getElementById('channel-email-smtp').value = config.smtp || '';
  document.getElementById('channel-email-from').value = config.from || '';
  document.getElementById('channel-email-to').value = config.to || '';
  document.getElementById('channel-email-username').value =
    config.username || '';
  document.getElementById('channel-password').value = '';
  if (btn.dataset.channelHasPassword === 'true') {
    document.getElementById('channel-password').placeholder =
      'Leave blank to keep the current password';
  }
  lynxShowDialog(document.getElementById('channel-dialog'));
  document.getElementById('channel-name').focus();
}

function lynxOnChannelKindChange(select) {
  lynxShowChannelKindFields(select.value);
}

function lynxChannelFormBody() {
  const body = {
    name: document.getElementById('channel-name').value.trim(),
    kind: document.getElementById('channel-kind').value,
    config: lynxChannelFormConfig(
      document.getElementById('channel-kind').value,
    ),
    enabled: document.getElementById('channel-enabled').checked,
  };
  const id = document.getElementById('channel-id').value.trim();
  if (id) {
    body.id = id;
  }
  return body;
}

function lynxChannelFormConfig(kind) {
  switch (kind) {
    case 'webhook':
      return {
        url: document.getElementById('channel-webhook-url').value.trim(),
      };
    case 'ntfy':
      return {
        url: document.getElementById('channel-ntfy-url').value.trim(),
        topic: document.getElementById('channel-ntfy-topic').value.trim(),
      };
    case 'email':
      return {
        smtp: document.getElementById('channel-email-smtp').value.trim(),
        from: document.getElementById('channel-email-from').value.trim(),
        to: document.getElementById('channel-email-to').value.trim(),
        username: document
          .getElementById('channel-email-username')
          .value.trim(),
        password: document.getElementById('channel-password').value,
      };
    default:
      return {};
  }
}

async function lynxSaveChannel(event) {
  event.preventDefault();
  const errorBox = document.getElementById('channel-form-error');
  const submit = document.getElementById('channel-form-submit');
  const body = lynxChannelFormBody();
  if (!body.name) {
    lynxClearChannelFormStatus();
    errorBox.textContent = 'Name is required.';
    errorBox.hidden = false;
    return false;
  }
  submit.disabled = true;
  submit.textContent = 'Saving...';
  try {
    await lynxNotifyRequest('/api/v1/notify/channels', {
      method: 'POST',
      headers: lynxNotifyJSONHeaders(),
      body: JSON.stringify(body),
    });
  } catch (err) {
    submit.disabled = false;
    submit.textContent = 'Save';
    lynxClearChannelFormStatus();
    errorBox.textContent = err.message;
    errorBox.hidden = false;
    return false;
  }
  window.location.reload();
  return false;
}

async function lynxTestChannel() {
  const errorBox = document.getElementById('channel-form-error');
  const okBox = document.getElementById('channel-form-ok');
  const testBtn = document.getElementById('channel-test');
  const body = lynxChannelFormBody();
  lynxClearChannelFormStatus();
  if (!body.name) {
    errorBox.textContent = 'Name is required.';
    errorBox.hidden = false;
    return;
  }
  testBtn.disabled = true;
  testBtn.textContent = 'Sending...';
  try {
    await lynxNotifyRequest('/api/v1/notify/channels/test', {
      method: 'POST',
      headers: lynxNotifyJSONHeaders(),
      body: JSON.stringify(body),
    });
  } catch (err) {
    testBtn.disabled = false;
    testBtn.textContent = 'Test';
    errorBox.textContent = err.message;
    errorBox.hidden = false;
    return;
  }
  testBtn.disabled = false;
  testBtn.textContent = 'Test';
  if (body.kind === 'inapp') {
    okBox.textContent =
      'Sent. Reload the page to see the test notice in Notices.';
  } else {
    okBox.textContent = 'Sent.';
  }
  okBox.hidden = false;
}

function lynxShowChannelListStatus(ok, message) {
  const box = document.getElementById('channel-list-status');
  if (!box) {
    return;
  }
  box.className = ok ? 'alert alert-success' : 'alert alert-error';
  box.setAttribute('role', ok ? 'status' : 'alert');
  box.textContent = message;
  box.hidden = false;
}

async function lynxTestSavedChannel(btn) {
  const id = btn.dataset.channelId;
  const kind = btn.dataset.channelKind;
  const box = document.getElementById('channel-list-status');
  if (box) {
    box.hidden = true;
  }
  btn.disabled = true;
  const label = btn.textContent;
  btn.textContent = 'Sending...';
  try {
    await lynxNotifyRequest(
      '/api/v1/notify/channels/' + encodeURIComponent(id) + '/test',
      {
        method: 'POST',
        headers: lynxNotifyJSONHeaders(),
        body: '{}',
      },
    );
  } catch (err) {
    btn.disabled = false;
    btn.textContent = label;
    lynxShowChannelListStatus(false, err.message);
    return;
  }
  btn.disabled = false;
  btn.textContent = label;
  if (kind === 'inapp') {
    lynxShowChannelListStatus(
      true,
      'Sent. Reload the page to see the test notice in Notices.',
    );
    return;
  }
  lynxShowChannelListStatus(true, 'Sent.');
}

async function lynxDeleteChannel(btn) {
  const id = btn.dataset.channelId;
  const name = btn.dataset.channelName;
  if (
    !window.confirm(
      'Delete channel "' +
        name +
        '"? This cannot be undone. Pipelines that use this channel will fail until they are pointed at another one.',
    )
  ) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxNotifyRequest(
      '/api/v1/notify/channels/' + encodeURIComponent(id),
      {
        method: 'DELETE',
        headers: lynxNotifyCSRFHeaders(),
      },
    );
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

function lynxNavUnreadLabel(count) {
  if (count <= 0) {
    return 'Notifications';
  }
  if (count === 1) {
    return 'Notifications, 1 unread';
  }
  if (count > 99) {
    return 'Notifications, 99 or more unread';
  }
  return 'Notifications, ' + count + ' unread';
}

function lynxSetNavUnread(count) {
  document.querySelectorAll('[data-nav="notifications"]').forEach((link) => {
    let badge = link.querySelector('.nav-unread');
    if (count <= 0) {
      if (badge) {
        badge.remove();
      }
      link.removeAttribute('aria-label');
      return;
    }
    const text = count > 99 ? '99+' : String(count);
    if (!badge) {
      badge = document.createElement('span');
      badge.className = 'nav-unread';
      badge.setAttribute('aria-hidden', 'true');
      link.appendChild(badge);
    }
    badge.textContent = text;
    link.setAttribute('aria-label', lynxNavUnreadLabel(count));
  });
}

function lynxNavUnreadCount() {
  const badge = document.querySelector(
    '[data-nav="notifications"] .nav-unread',
  );
  if (!badge) {
    return 0;
  }
  if (badge.textContent === '99+') {
    return 99;
  }
  const n = parseInt(badge.textContent, 10);
  return Number.isFinite(n) ? n : 0;
}

function lynxApplyNotificationRead(item) {
  item.classList.remove('is-unread');
  const badge = item.querySelector('.badge-new');
  if (badge) {
    badge.remove();
  }
  const btn = item.querySelector('[data-mark-read]');
  if (btn) {
    btn.remove();
  }
  if (!document.querySelector('.notice-item.is-unread')) {
    const markAll = document.getElementById('mark-all-read');
    if (markAll) {
      markAll.hidden = true;
    }
  }
  const remaining = lynxNavUnreadCount() - 1;
  lynxSetNavUnread(remaining > 0 ? remaining : 0);
}

async function lynxMarkNotificationRead(btn) {
  const item = btn.closest('.notice-item');
  const id = item && item.dataset.notificationId;
  if (!id) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxNotifyRequest(
      '/api/v1/notifications/' + encodeURIComponent(id) + '/read',
      {
        method: 'POST',
        headers: lynxNotifyJSONHeaders(),
        body: '{}',
      },
    );
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  lynxApplyNotificationRead(item);
}

async function lynxMarkAllNotificationsRead(btn) {
  btn.disabled = true;
  try {
    await lynxNotifyRequest('/api/v1/notifications/read-all', {
      method: 'POST',
      headers: lynxNotifyJSONHeaders(),
      body: '{}',
    });
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  document
    .querySelectorAll('.notice-item.is-unread')
    .forEach((item) => lynxApplyNotificationRead(item));
  lynxSetNavUnread(0);
}

function lynxNotifySettingsBody() {
  return {
    quiet_enabled: document.getElementById('notify-quiet-enabled').checked,
    quiet_start: document.getElementById('notify-quiet-start').value,
    quiet_end: document.getElementById('notify-quiet-end').value,
    timezone: document.getElementById('notify-timezone').value.trim(),
    storm_enabled: document.getElementById('notify-storm-enabled').checked,
    storm_window_sec: Number(
      document.getElementById('notify-storm-window').value,
    ),
    storm_max: Number(document.getElementById('notify-storm-max').value),
  };
}

let lynxNotifySettingsBaseline = '';

function lynxNotifySettingsSnapshot() {
  return JSON.stringify(lynxNotifySettingsBody());
}

function lynxSyncNotifySettingsToggles() {
  const quietOn = document.getElementById('notify-quiet-enabled')?.checked;
  const stormOn = document.getElementById('notify-storm-enabled')?.checked;
  const quietFields = document.getElementById('notify-quiet-fields');
  const stormFields = document.getElementById('notify-storm-fields');
  if (quietFields) {
    quietFields.hidden = !quietOn;
  }
  if (stormFields) {
    stormFields.hidden = !stormOn;
  }
  ['notify-quiet-start', 'notify-quiet-end', 'notify-timezone'].forEach(
    (id) => {
      const el = document.getElementById(id);
      if (el) {
        el.required = !!quietOn;
      }
    },
  );
  ['notify-storm-window', 'notify-storm-max'].forEach((id) => {
    const el = document.getElementById(id);
    if (el) {
      el.required = !!stormOn;
    }
  });
}

function lynxSyncNotifySettingsDirty() {
  const submit = document.getElementById('notify-settings-submit');
  if (!submit || !lynxNotifySettingsBaseline) {
    return;
  }
  const dirty = lynxNotifySettingsSnapshot() !== lynxNotifySettingsBaseline;
  submit.disabled = !dirty;
  submit.classList.toggle('btn-primary', dirty);
  submit.classList.toggle('btn-ghost', !dirty);
}

function lynxSetStatusChip(id, on, onLabel, offLabel) {
  const el = document.getElementById(id);
  if (!el) {
    return;
  }
  el.textContent = on ? onLabel : offLabel;
  el.classList.toggle('is-connected', on);
  el.classList.toggle('is-muted', !on);
}

function lynxSyncNotifySettingsStatus() {
  const quietOn = !!document.getElementById('notify-quiet-enabled')?.checked;
  const stormOn = !!document.getElementById('notify-storm-enabled')?.checked;
  lynxSetStatusChip(
    'notify-status-quiet',
    quietOn,
    'Quiet hours: On',
    'Quiet hours: Off',
  );
  lynxSetStatusChip(
    'notify-status-storm',
    stormOn,
    'Storm suppression: On',
    'Storm suppression: Off',
  );
  const heldChip = document.getElementById('notify-status-held');
  const held = document.querySelector('#notify-settings-form p.muted.num');
  if (heldChip) {
    const match = held && held.textContent.match(/^(\d+) held/);
    if (match) {
      heldChip.textContent = match[1] + ' held';
      heldChip.hidden = false;
    } else if (!heldChip.textContent.trim()) {
      heldChip.hidden = true;
    }
  }
}

function lynxInitNotifySettingsForm() {
  const form = document.getElementById('notify-settings-form');
  if (!form) {
    return;
  }
  lynxNotifySettingsBaseline = lynxNotifySettingsSnapshot();
  lynxSyncNotifySettingsToggles();
  lynxSyncNotifySettingsDirty();
  lynxSyncNotifySettingsStatus();
  form.addEventListener('input', () => {
    lynxSyncNotifySettingsToggles();
    lynxSyncNotifySettingsDirty();
    lynxSyncNotifySettingsStatus();
  });
  form.addEventListener('change', () => {
    lynxSyncNotifySettingsToggles();
    lynxSyncNotifySettingsDirty();
    lynxSyncNotifySettingsStatus();
  });
}

async function lynxSaveNotifySettings(event) {
  event.preventDefault();
  const errorBox = document.getElementById('notify-settings-error');
  const okBox = document.getElementById('notify-settings-ok');
  const submit = document.getElementById('notify-settings-submit');
  errorBox.hidden = true;
  okBox.hidden = true;
  const body = lynxNotifySettingsBody();
  submit.disabled = true;
  submit.textContent = 'Saving...';
  try {
    await lynxNotifyRequest('/api/v1/notify/settings', {
      method: 'POST',
      headers: lynxNotifyJSONHeaders(),
      body: JSON.stringify(body),
    });
  } catch (err) {
    submit.textContent = 'Save';
    lynxSyncNotifySettingsDirty();
    errorBox.textContent = err.message;
    errorBox.hidden = false;
    return false;
  }
  submit.textContent = 'Save';
  lynxNotifySettingsBaseline = JSON.stringify(body);
  lynxSyncNotifySettingsDirty();
  okBox.hidden = false;
  return false;
}

function lynxInitNotificationsPage() {
  lynxInitNotifySettingsForm();
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', lynxInitNotificationsPage);
} else {
  lynxInitNotificationsPage();
}

Object.assign(window, {
  lynxSaveNotifySettings,
  lynxOpenCreateChannel,
  lynxCloseChannelDialog,
  lynxEditChannel,
  lynxOnChannelKindChange,
  lynxSaveChannel,
  lynxTestChannel,
  lynxTestSavedChannel,
  lynxDeleteChannel,
  lynxMarkNotificationRead,
  lynxMarkAllNotificationsRead,
});

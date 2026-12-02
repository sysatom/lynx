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

function lynxShowNotifyDialog(dialog) {
  if (typeof dialog.showModal === 'function') {
    dialog.showModal();
  } else {
    dialog.setAttribute('open', '');
  }
}

function lynxCloseNotifyDialog(dialog) {
  if (typeof dialog.close === 'function') {
    dialog.close();
  } else {
    dialog.removeAttribute('open');
  }
}

function lynxChannelKindFields() {
  return document.querySelectorAll('[data-channel-kind-fields]');
}

function lynxShowChannelKindFields(kind) {
  lynxChannelKindFields().forEach((block) => {
    block.hidden = block.dataset.channelKindFields !== kind;
  });
}

function lynxClearChannelFormError() {
  const errorBox = document.getElementById('channel-form-error');
  errorBox.hidden = true;
  errorBox.textContent = '';
}

function lynxResetChannelForm() {
  const form = document.getElementById('channel-form');
  form.reset();
  document.getElementById('channel-id').value = '';
  document.getElementById('channel-enabled').checked = true;
  document.getElementById('channel-password').placeholder = '';
  document.getElementById('channel-kind').value = 'inapp';
  lynxShowChannelKindFields('inapp');
  lynxClearChannelFormError();
  const submit = document.getElementById('channel-form-submit');
  submit.disabled = false;
  submit.textContent = 'Save';
}

function lynxOpenCreateChannel() {
  lynxResetChannelForm();
  document.getElementById('channel-dialog-title').textContent = 'New channel';
  lynxShowNotifyDialog(document.getElementById('channel-dialog'));
  document.getElementById('channel-name').focus();
}

function lynxCloseChannelDialog() {
  lynxCloseNotifyDialog(document.getElementById('channel-dialog'));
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
  lynxShowNotifyDialog(document.getElementById('channel-dialog'));
  document.getElementById('channel-name').focus();
}

function lynxOnChannelKindChange(select) {
  lynxShowChannelKindFields(select.value);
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
  const name = document.getElementById('channel-name').value.trim();
  const kind = document.getElementById('channel-kind').value;
  if (!name) {
    errorBox.textContent = 'Name is required.';
    errorBox.hidden = false;
    return false;
  }
  const body = {
    name,
    kind,
    config: lynxChannelFormConfig(kind),
    enabled: document.getElementById('channel-enabled').checked,
  };
  const id = document.getElementById('channel-id').value.trim();
  if (id) {
    body.id = id;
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
    errorBox.textContent = err.message;
    errorBox.hidden = false;
    return false;
  }
  window.location.reload();
  return false;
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
}

Object.assign(window, {
  lynxOpenCreateChannel,
  lynxCloseChannelDialog,
  lynxEditChannel,
  lynxOnChannelKindChange,
  lynxSaveChannel,
  lynxDeleteChannel,
  lynxMarkNotificationRead,
  lynxMarkAllNotificationsRead,
});

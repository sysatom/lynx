function lynxPipelineCSRFHeaders(extra) {
  const headers = Object.assign({}, extra || {});
  const meta = document.querySelector('meta[name="csrf-token"]');
  if (meta && meta.content) {
    headers['X-CSRF-Token'] = meta.content;
  }
  return headers;
}

async function lynxPipelineRequest(url, options) {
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

function lynxPipelineJSONHeaders() {
  return lynxPipelineCSRFHeaders({ 'Content-Type': 'application/json' });
}

const LYNX_ACTION_NOTIFY = 'notify';
const LYNX_ACTION_HTTP_REQUEST = 'http_request';
const LYNX_ACTION_SET = 'set';
const LYNX_ACTION_CONDITION = 'condition';
const LYNX_ACTION_STOP = 'stop';
const LYNX_ACTION_LETTERS = {
  notify: 'N',
  http_request: 'H',
  set: 'V',
  condition: 'C',
  stop: 'X',
};
const LYNX_ACTION_FIELDS = {
  notify: '.step-notify-fields',
  http_request: '.step-http-fields',
  set: '.step-set-fields',
  condition: '.step-condition-fields',
  stop: '.step-stop-fields',
};

function lynxOpenCreatePipeline() {
  const dialog = document.getElementById('create-pipeline-dialog');
  document.getElementById('create-pipeline-error').hidden = true;
  lynxShowDialog(dialog);
  document.getElementById('create-pipeline-name').focus();
}

function lynxCloseCreatePipeline() {
  lynxCloseDialog(document.getElementById('create-pipeline-dialog'));
}

async function lynxCreatePipeline(event) {
  event.preventDefault();
  const nameInput = document.getElementById('create-pipeline-name');
  const errorBox = document.getElementById('create-pipeline-error');
  const submit = document.getElementById('create-pipeline-submit');
  const name = nameInput.value.trim();
  if (!name) {
    errorBox.textContent = 'Name is required.';
    errorBox.hidden = false;
    return false;
  }
  submit.disabled = true;
  submit.textContent = 'Creating...';
  try {
    await lynxPipelineRequest('/api/v1/pipelines/create', {
      method: 'POST',
      headers: lynxPipelineJSONHeaders(),
      body: JSON.stringify({
        name,
        enabled: true,
        trigger: { type: '' },
        steps: [],
      }),
    });
  } catch (err) {
    submit.disabled = false;
    submit.textContent = 'Create';
    errorBox.textContent = err.message;
    errorBox.hidden = false;
    return false;
  }
  window.location.href = '/app/pipelines/' + encodeURIComponent(name);
  return false;
}

async function lynxTogglePipeline(btn) {
  const name = btn.dataset.pipelineName;
  const enabled = btn.dataset.enabled === 'true';
  btn.disabled = true;
  try {
    await lynxPipelineRequest(
      '/api/v1/pipelines/' + encodeURIComponent(name) + '/enabled',
      {
        method: 'POST',
        headers: lynxPipelineJSONHeaders(),
        body: JSON.stringify({ enabled }),
      },
    );
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

async function lynxDeletePipeline(btn) {
  const name = btn.dataset.pipelineName;
  if (
    !window.confirm('Delete pipeline "' + name + '"? This cannot be undone.')
  ) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxPipelineRequest('/api/v1/pipelines/' + encodeURIComponent(name), {
      method: 'DELETE',
      headers: lynxPipelineCSRFHeaders(),
    });
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

let lynxPipelineCodeMode = false;

function lynxPipelineEditor() {
  return document.getElementById('pipeline-editor');
}

function lynxShowPipelineError(message) {
  const box = document.getElementById('pipeline-editor-error');
  const ok = document.getElementById('pipeline-editor-ok');
  if (ok) {
    ok.hidden = true;
  }
  box.textContent = message;
  box.hidden = false;
}

function lynxShowPipelineSaved(message) {
  const box = document.getElementById('pipeline-editor-error');
  const ok = document.getElementById('pipeline-editor-ok');
  box.hidden = true;
  ok.textContent = message || 'Saved.';
  ok.hidden = false;
}

function lynxParseJSONField(text, label) {
  const trimmed = (text || '').trim();
  if (!trimmed) {
    return {};
  }
  let value;
  try {
    value = JSON.parse(trimmed);
  } catch {
    throw new Error(label + ' is not valid JSON.');
  }
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    throw new Error(label + ' must be a JSON object.');
  }
  return value;
}

function lynxMarkStepVisualEdited(field) {
  const card = field.closest('.pipeline-step');
  const advanced = card ? card.querySelector('.step-config-raw') : null;
  if (advanced) {
    advanced.dataset.edited = 'false';
  }
}

function lynxCollectStep(card, index) {
  const name = card.querySelector('.step-name').value.trim();
  if (!name) {
    throw new Error('Step ' + (index + 1) + ' needs a name.');
  }
  const action = card.querySelector('.step-action').value;
  const advanced = card.querySelector('.step-config-raw');
  const config = lynxParseJSONField(
    advanced.value,
    'Step "' + name + '" config',
  );
  if (advanced.dataset.edited === 'true') {
    return { name, action, config };
  }
  if (action === LYNX_ACTION_NOTIFY) {
    config.title = card.querySelector('.notify-title').value;
    config.body = card.querySelector('.notify-body').value;
    const channel = card.querySelector('.notify-channel').value.trim();
    if (channel) {
      config.channel = channel;
    } else {
      delete config.channel;
    }
  } else if (action === LYNX_ACTION_HTTP_REQUEST) {
    config.url = card.querySelector('.http-url').value.trim();
    config.method = card.querySelector('.http-method').value;
    const headersText = card.querySelector('.http-headers').value.trim();
    if (headersText) {
      config.headers = lynxParseJSONField(
        headersText,
        'Step "' + name + '" headers',
      );
    } else {
      delete config.headers;
    }
    const body = card.querySelector('.http-body').value;
    if (body) {
      config.body = body;
    } else {
      delete config.body;
    }
  } else if (action === LYNX_ACTION_SET) {
    config.name = card.querySelector('.set-name').value.trim();
    config.value = card.querySelector('.set-value').value;
  } else if (action === LYNX_ACTION_CONDITION) {
    config.when = card.querySelector('.condition-when').value;
    config.on_false = card.querySelector('.condition-on-false').value;
    const target = card.querySelector('.condition-goto').value.trim();
    if (config.on_false === 'goto' && target) {
      config.goto = target;
    } else {
      delete config.goto;
    }
    const reason = card.querySelector('.condition-reason').value;
    if (reason) {
      config.reason = reason;
    } else {
      delete config.reason;
    }
  } else if (action === LYNX_ACTION_STOP) {
    const reason = card.querySelector('.stop-reason').value;
    if (reason) {
      config.reason = reason;
    } else {
      delete config.reason;
    }
  }
  return { name, action, config };
}

function lynxCollectPipeline() {
  const editor = lynxPipelineEditor();
  const cards = editor.querySelectorAll('#pipeline-steps .pipeline-step');
  const steps = [];
  cards.forEach((card, index) => {
    steps.push(lynxCollectStep(card, index));
  });
  return {
    name: editor.dataset.pipelineName,
    enabled: document.getElementById('pipeline-enabled').checked,
    trigger: {
      type: document.getElementById('pipeline-trigger-type').value.trim(),
    },
    steps,
  };
}

function lynxCurrentDefinition() {
  if (lynxPipelineCodeMode) {
    const parsed = JSON.parse(document.getElementById('pipeline-code').value);
    const name = lynxPipelineEditor().dataset.pipelineName;
    if (parsed.name && parsed.name !== name) {
      throw new Error(
        'The name in code view does not match this pipeline; renaming is not supported.',
      );
    }
    parsed.name = name;
    return parsed;
  }
  return lynxCollectPipeline();
}

function lynxTogglePipelineCodeView() {
  const visual = document.getElementById('pipeline-visual');
  const codeView = document.getElementById('pipeline-code-view');
  const toggle = document.getElementById('pipeline-code-toggle');
  if (!lynxPipelineCodeMode) {
    let definition;
    try {
      definition = lynxCollectPipeline();
    } catch (err) {
      lynxShowPipelineError(err.message);
      return;
    }
    document.getElementById('pipeline-code').value = JSON.stringify(
      definition,
      null,
      2,
    );
    lynxPipelineCodeMode = true;
    visual.hidden = true;
    codeView.hidden = false;
    toggle.textContent = 'Visual';
  } else {
    lynxPipelineCodeMode = false;
    visual.hidden = false;
    codeView.hidden = true;
    toggle.textContent = 'Code';
  }
}

async function lynxSavePipeline() {
  const saveBtn = document.getElementById('pipeline-save');
  let definition;
  try {
    definition = lynxCurrentDefinition();
  } catch (err) {
    lynxShowPipelineError(err.message);
    return;
  }
  saveBtn.disabled = true;
  saveBtn.textContent = 'Saving...';
  try {
    await lynxPipelineRequest('/api/v1/pipelines', {
      method: 'POST',
      headers: lynxPipelineJSONHeaders(),
      body: JSON.stringify(definition),
    });
  } catch (err) {
    saveBtn.disabled = false;
    saveBtn.textContent = 'Save';
    lynxShowPipelineError(err.message);
    return;
  }
  if (lynxPipelineCodeMode) {
    window.location.reload();
    return;
  }
  saveBtn.disabled = false;
  saveBtn.textContent = 'Save';
  const badge = document.getElementById('pipeline-status-badge');
  badge.textContent = definition.enabled ? 'Enabled' : 'Disabled';
  badge.className = definition.enabled
    ? 'badge badge-success'
    : 'badge badge-muted';
  lynxShowPipelineSaved(
    'Saved. Matching RawEvents will now run this definition.',
  );
}

function lynxDownloadPipeline() {
  let definition;
  try {
    definition = lynxCurrentDefinition();
  } catch (err) {
    lynxShowPipelineError(err.message);
    return;
  }
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(definition, null, 2) + '\n'], {
      type: 'application/json',
    }),
  );
  const link = document.createElement('a');
  link.href = url;
  link.download = definition.name + '.json';
  link.click();
  URL.revokeObjectURL(url);
}

async function lynxImportPipeline(input) {
  const file = input.files && input.files[0];
  input.value = '';
  if (!file) {
    return;
  }
  let parsed;
  try {
    parsed = JSON.parse(await file.text());
  } catch {
    lynxShowPipelineError('Import failed: the file is not valid JSON.');
    return;
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    lynxShowPipelineError(
      'Import failed: the file must contain a pipeline definition object.',
    );
    return;
  }
  document.getElementById('pipeline-code').value = JSON.stringify(
    parsed,
    null,
    2,
  );
  if (!lynxPipelineCodeMode) {
    lynxPipelineCodeMode = true;
    document.getElementById('pipeline-visual').hidden = true;
    document.getElementById('pipeline-code-view').hidden = false;
    document.getElementById('pipeline-code-toggle').textContent = 'Visual';
  }
  lynxShowPipelineSaved('Imported into code view. Review it, then Save.');
}

let lynxVariableTarget = null;

function lynxOpenVariablePicker(btn) {
  const wrap = btn.closest('.template-field');
  const field = wrap ? wrap.querySelector('input, textarea') : null;
  if (!field) {
    return;
  }
  lynxVariableTarget = {
    field,
    start:
      typeof field.selectionStart === 'number'
        ? field.selectionStart
        : field.value.length,
    end:
      typeof field.selectionEnd === 'number'
        ? field.selectionEnd
        : field.value.length,
  };
  const dialog = document.getElementById('pipeline-variable-dialog');
  document.getElementById('pipeline-variable-error').hidden = true;
  const search = document.getElementById('pipeline-variable-search');
  search.value = '';
  lynxFilterVariables(search);
  lynxShowDialog(dialog);
  search.focus();
}

function lynxCloseVariablePicker() {
  lynxCloseDialog(document.getElementById('pipeline-variable-dialog'));
  if (lynxVariableTarget) {
    lynxVariableTarget.field.focus();
  }
}

function lynxInsertVariableText(expression) {
  if (!lynxVariableTarget) {
    return;
  }
  const { field, start, end } = lynxVariableTarget;
  field.value =
    field.value.slice(0, start) + expression + field.value.slice(end);
  if (field.classList.contains('step-config-raw')) {
    field.dataset.edited = 'true';
  }
  lynxCloseVariablePicker();
  field.focus();
  // Select the placeholder in {{ .payload.field }} so it can be renamed
  // in place; for other variables just leave the cursor after the insert.
  const placeholderAt = expression.indexOf('field');
  if (placeholderAt >= 0) {
    field.setSelectionRange(start + placeholderAt, start + placeholderAt + 5);
  } else {
    const cursor = start + expression.length;
    field.setSelectionRange(cursor, cursor);
  }
  field.dispatchEvent(new Event('input', { bubbles: true }));
}

function lynxInsertVariable(btn) {
  lynxInsertVariableText(btn.dataset.expression);
}

function lynxInsertCustomPayloadVariable() {
  const input = document.getElementById('pipeline-variable-custom-path');
  const errorBox = document.getElementById('pipeline-variable-error');
  const path = input.value.trim();
  if (!/^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$/.test(path)) {
    errorBox.textContent =
      'Enter a payload path such as "message" or "nested.count".';
    errorBox.hidden = false;
    return;
  }
  errorBox.hidden = true;
  lynxInsertVariableText('{{ .payload.' + path + ' }}');
}

function lynxFilterVariables(input) {
  const query = input.value.trim().toLowerCase();
  document
    .querySelectorAll('#pipeline-variable-dialog .var-group')
    .forEach((group) => {
      let visible = 0;
      group.querySelectorAll('.var-item').forEach((item) => {
        const match =
          query === '' || item.textContent.toLowerCase().includes(query);
        item.hidden = !match;
        if (match) {
          visible++;
        }
      });
      // The custom-path group has no .var-item; never hide it.
      group.hidden = group.querySelector('.var-item') !== null && visible === 0;
    });
}

function lynxPipelineActionChange(select) {
  const card = select.closest('.pipeline-step');
  const action = select.value;
  Object.keys(LYNX_ACTION_FIELDS).forEach((kind) => {
    const fields = card.querySelector(LYNX_ACTION_FIELDS[kind]);
    if (fields) {
      fields.hidden = kind !== action;
    }
  });
  card.querySelector('.step-badge').textContent = LYNX_ACTION_LETTERS[action] || 'N';
}

function lynxCopyFieldValues(source, target) {
  const from = source.querySelectorAll('input, select, textarea');
  const to = target.querySelectorAll('input, select, textarea');
  from.forEach((field, i) => {
    if (to[i]) {
      to[i].value = field.value;
    }
  });
  lynxPipelineActionChange(target.querySelector('.step-action'));
}

function lynxRefreshStepsEmpty() {
  const zone = document.getElementById('pipeline-steps');
  const hasSteps = zone.querySelector('.pipeline-step') !== null;
  let empty = document.getElementById('pipeline-steps-empty');
  if (!hasSteps && !empty) {
    empty = document.createElement('div');
    empty.className = 'empty-state';
    empty.id = 'pipeline-steps-empty';
    empty.innerHTML =
      '<h2>No steps yet</h2><p>Add a notify, http_request, or logic step; the pipeline does nothing until it has at least one step.</p>';
    zone.appendChild(empty);
  }
  if (hasSteps && empty) {
    empty.remove();
  }
}

function lynxAddPipelineStep(btn) {
  const template = document.getElementById('pipeline-step-template');
  const wrap = template.content.firstElementChild.cloneNode(true);
  const sourceWrap = btn.closest('.pipeline-step-wrap');
  if (sourceWrap) {
    // The connector sits above its step, so inserting here places the new
    // step before that step.
    sourceWrap.before(wrap);
  } else {
    // Trailing connector: append before it.
    btn.closest('.step-connector').before(wrap);
  }
  lynxRefreshStepsEmpty();
  wrap.querySelector('.step-name').focus();
}

function lynxRemovePipelineStep(btn) {
  btn.closest('.pipeline-step-wrap').remove();
  lynxRefreshStepsEmpty();
}

function lynxDuplicatePipelineStep(btn) {
  const wrap = btn.closest('.pipeline-step-wrap');
  const copy = wrap.cloneNode(true);
  lynxCopyFieldValues(wrap, copy);
  wrap.after(copy);
  const name = copy.querySelector('.step-name');
  name.value = name.value ? name.value + '-copy' : 'step-copy';
  name.focus();
}

function lynxMovePipelineStep(btn, direction) {
  const wrap = btn.closest('.pipeline-step-wrap');
  const wraps = Array.from(
    document.querySelectorAll('#pipeline-steps .pipeline-step-wrap'),
  );
  const index = wraps.indexOf(wrap);
  const target = wraps[index + direction];
  if (!target) {
    return;
  }
  if (direction < 0) {
    target.before(wrap);
  } else {
    target.after(wrap);
  }
}

// Inline on* handlers in the templ templates resolve these through window;
// they have no caller inside this file.
async function lynxRetryDLQ(btn) {
  const id = btn.dataset.dlqId;
  const name = btn.dataset.pipelineName || 'this pipeline';
  if (
    !window.confirm(
      'Retry pipeline "' +
        name +
        '" for this RawEvent? A successful retry removes the message from the DLQ. A failed retry replaces it with the new error.',
    )
  ) {
    return;
  }
  btn.disabled = true;
  try {
    const data = await lynxPipelineRequest(
      '/api/v1/pipeline-dlq/' + encodeURIComponent(id) + '/retry',
      {
        method: 'POST',
        headers: lynxPipelineJSONHeaders(),
        body: '{}',
      },
    );
    if (data && data.ok === false && data.error) {
      window.alert('Retry failed: ' + data.error);
    }
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

async function lynxDeleteDLQ(btn) {
  const id = btn.dataset.dlqId;
  if (!window.confirm('Delete this dead letter? This cannot be undone.')) {
    return;
  }
  btn.disabled = true;
  try {
    await lynxPipelineRequest(
      '/api/v1/pipeline-dlq/' + encodeURIComponent(id),
      {
        method: 'DELETE',
        headers: lynxPipelineCSRFHeaders(),
      },
    );
  } catch (err) {
    btn.disabled = false;
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

async function lynxClearDLQ() {
  if (
    !window.confirm(
      'Delete ALL dead letters? This cannot be undone.',
    )
  ) {
    return;
  }
  try {
    await lynxPipelineRequest('/api/v1/pipeline-dlq/clear', {
      method: 'POST',
      headers: lynxPipelineJSONHeaders(),
      body: '{}',
    });
  } catch (err) {
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

Object.assign(window, {
  lynxOpenCreatePipeline,
  lynxCloseCreatePipeline,
  lynxCreatePipeline,
  lynxTogglePipeline,
  lynxDeletePipeline,
  lynxPipelineActionChange,
  lynxAddPipelineStep,
  lynxRemovePipelineStep,
  lynxDuplicatePipelineStep,
  lynxMovePipelineStep,
  lynxTogglePipelineCodeView,
  lynxSavePipeline,
  lynxDownloadPipeline,
  lynxImportPipeline,
  lynxMarkStepVisualEdited,
  lynxOpenVariablePicker,
  lynxCloseVariablePicker,
  lynxRetryDLQ,
  lynxDeleteDLQ,
  lynxClearDLQ,
  lynxInsertVariable,
  lynxInsertCustomPayloadVariable,
  lynxFilterVariables,
});

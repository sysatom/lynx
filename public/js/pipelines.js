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
    const err = new Error(data.error || 'Request failed (' + res.status + ').');
    if (Object.prototype.hasOwnProperty.call(data, 'step_index')) {
      err.stepIndex = data.step_index;
    }
    if (data.step_name) {
      err.stepName = data.step_name;
    }
    throw err;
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

function lynxShowPipelineError(message, stepIndex, stepName) {
  const box = document.getElementById('pipeline-editor-error');
  const ok = document.getElementById('pipeline-editor-ok');
  if (ok) {
    ok.hidden = true;
  }
  box.textContent = message;
  box.hidden = false;
  const parsed = lynxParseStepError(message);
  const index = Number.isInteger(stepIndex) ? stepIndex : parsed.index;
  const name = stepName || parsed.name;
  lynxHighlightPipelineStep(index, name);
}

function lynxShowPipelineSaved(message) {
  const box = document.getElementById('pipeline-editor-error');
  const ok = document.getElementById('pipeline-editor-ok');
  lynxClearPipelineStepHighlights();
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
      severity: document
        .getElementById('pipeline-trigger-severity')
        .value.trim(),
      cooldown_enabled: document.getElementById('pipeline-trigger-cooldown')
        .checked,
      cooldown_seconds:
        parseInt(
          document.getElementById('pipeline-trigger-cooldown-seconds').value,
          10,
        ) || 0,
    },
    retry: {
      enabled: document.getElementById('pipeline-retry').checked,
      attempts:
        parseInt(
          document.getElementById('pipeline-retry-attempts').value,
          10,
        ) || 3,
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
    lynxShowPipelineError(err.message, err.stepIndex, err.stepName);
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
    lynxShowPipelineError(err.message, err.stepIndex, err.stepName);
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
  card.querySelector('.step-badge').textContent =
    LYNX_ACTION_LETTERS[action] || 'N';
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
  lynxRefreshTryStepOptions();
  wrap.querySelector('.step-name').focus();
}

function lynxRemovePipelineStep(btn) {
  btn.closest('.pipeline-step-wrap').remove();
  lynxRefreshStepsEmpty();
  lynxRefreshTryStepOptions();
}

function lynxDuplicatePipelineStep(btn) {
  const wrap = btn.closest('.pipeline-step-wrap');
  const copy = wrap.cloneNode(true);
  lynxCopyFieldValues(wrap, copy);
  wrap.after(copy);
  const name = copy.querySelector('.step-name');
  name.value = name.value ? name.value + '-copy' : 'step-copy';
  lynxRefreshTryStepOptions();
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
  lynxRefreshTryStepOptions();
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
        '" with the current saved definition for this RawEvent? This does not replay the definition from when the run failed. A successful retry removes the message from the DLQ. A failed retry replaces it with the new error.',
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
  return lynxDeleteDLQBatch(true);
}

function lynxDLQPageState() {
  const page = document.getElementById('pipeline-dlq-page');
  const ids = [];
  document
    .querySelectorAll('#pipeline-dlq-tbody [data-dlq-id]')
    .forEach((el) => {
      if (el.dataset.dlqId) {
        ids.push(el.dataset.dlqId);
      }
    });
  const pipeline = page ? (page.dataset.pipeline || '').trim() : '';
  const depth = page ? parseInt(page.dataset.depth || '0', 10) : 0;
  let matched = page ? parseInt(page.dataset.matched || '0', 10) : 0;
  const capped = page && page.dataset.matchedCapped === 'true';
  if (!pipeline) {
    matched = depth;
  }
  return { ids, pipeline, depth, matched, capped };
}

function lynxDLQBatchBody(all, state) {
  const body = { all: !!all, pipeline: state.pipeline };
  if (!all) {
    body.ids = state.ids;
  }
  return body;
}

async function lynxRetryDLQBatch(all) {
  const state = lynxDLQPageState();
  const count = all ? state.matched : state.ids.length;
  if (!count) {
    window.alert('No dead letters to retry.');
    return;
  }
  const scope = all
    ? state.pipeline
      ? 'all ' +
        count +
        (state.capped ? '+' : '') +
        ' matching "' +
        state.pipeline +
        '"'
      : 'all ' + count + ' waiting'
    : count + ' on this page';
  if (
    !window.confirm(
      'Retry ' +
        scope +
        ' with the current saved definition? This does not replay the definition from when the run failed. A successful retry removes the message. A failed retry replaces it with the new error. At most 1000 messages are processed per request.',
    )
  ) {
    return;
  }
  try {
    const data = await lynxPipelineRequest('/api/v1/pipeline-dlq/retry', {
      method: 'POST',
      headers: lynxPipelineJSONHeaders(),
      body: JSON.stringify(lynxDLQBatchBody(all, state)),
    });
    if (data && data.failed) {
      window.alert(
        'Retried ' +
          (data.succeeded || 0) +
          ', ' +
          data.failed +
          ' still failed' +
          (data.error ? ': ' + data.error : '.'),
      );
    }
  } catch (err) {
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

async function lynxDeleteDLQBatch(all) {
  const state = lynxDLQPageState();
  const count = all ? state.matched : state.ids.length;
  if (!count && !(all && !state.pipeline && state.depth === 0)) {
    if (!count) {
      window.alert('No dead letters to discard.');
      return;
    }
  }
  const scope = all
    ? state.pipeline
      ? 'all ' +
        count +
        (state.capped ? '+' : '') +
        ' matching "' +
        state.pipeline +
        '"'
      : 'ALL ' + (state.depth || count) + ' waiting'
    : count + ' on this page';
  if (
    !window.confirm(
      'Discard ' + scope + ' dead letters? This cannot be undone.',
    )
  ) {
    return;
  }
  try {
    await lynxPipelineRequest('/api/v1/pipeline-dlq/delete', {
      method: 'POST',
      headers: lynxPipelineJSONHeaders(),
      body: JSON.stringify(lynxDLQBatchBody(all, state)),
    });
  } catch (err) {
    window.alert(err.message);
    return;
  }
  window.location.reload();
}

function lynxClearPipelineStepHighlights() {
  document
    .querySelectorAll('#pipeline-steps .pipeline-step.is-invalid')
    .forEach((card) => {
      card.classList.remove('is-invalid');
    });
}

function lynxParseStepError(message) {
  const text = String(message || '');
  let match = /^Step (\d+) needs a name/.exec(text);
  if (match) {
    return { index: Number(match[1]) - 1 };
  }
  match = /^Step "([^"]+)" /.exec(text);
  if (match) {
    return { name: match[1] };
  }
  match = /^step ([^:]+):/.exec(text);
  if (match) {
    const label = match[1];
    if (/^\d+$/.test(label)) {
      return { index: Number(label) - 1 };
    }
    return { name: label };
  }
  return {};
}

function lynxHighlightPipelineStep(stepIndex, stepName) {
  lynxClearPipelineStepHighlights();
  if (lynxPipelineCodeMode) {
    return;
  }
  const cards = Array.from(
    document.querySelectorAll('#pipeline-steps .pipeline-step'),
  );
  let card = null;
  if (Number.isInteger(stepIndex) && stepIndex >= 0 && cards[stepIndex]) {
    card = cards[stepIndex];
  } else if (stepName) {
    card = cards.find(
      (item) => item.querySelector('.step-name').value.trim() === stepName,
    );
  }
  if (!card) {
    return;
  }
  card.classList.add('is-invalid');
  card.scrollIntoView({ block: 'center', behavior: 'smooth' });
  const field = card.querySelector(
    'input:not([type="hidden"]), textarea, select',
  );
  if (field && typeof field.focus === 'function') {
    field.focus();
  }
}

function lynxRefreshTryStepOptions() {
  const select = document.getElementById('pipeline-try-step');
  if (!select) {
    return;
  }
  const previous = select.value;
  const cards = Array.from(
    document.querySelectorAll('#pipeline-steps .pipeline-step'),
  );
  select.innerHTML = '';
  if (cards.length === 0) {
    const opt = document.createElement('option');
    opt.value = '';
    opt.textContent = 'Add a step first';
    select.appendChild(opt);
    return;
  }
  cards.forEach((card, index) => {
    const name =
      card.querySelector('.step-name').value.trim() || 'Step ' + (index + 1);
    const action = card.querySelector('.step-action').value;
    const opt = document.createElement('option');
    opt.value = String(index);
    opt.textContent = index + 1 + '. ' + name + ' (' + action + ')';
    select.appendChild(opt);
  });
  if (
    previous !== '' &&
    Array.from(select.options).some((o) => o.value === previous)
  ) {
    select.value = previous;
  } else {
    select.value = String(cards.length - 1);
  }
}

function lynxTryDetailLines(detail) {
  if (!detail || typeof detail !== 'object') {
    return [];
  }
  const keys = [
    'title',
    'body',
    'channel',
    'method',
    'url',
    'headers',
    'name',
    'value',
    'when',
    'matched',
    'on_false',
    'goto',
    'next_index',
    'reason',
    'status',
  ];
  const lines = [];
  keys.forEach((key) => {
    if (!Object.prototype.hasOwnProperty.call(detail, key)) {
      return;
    }
    let value = detail[key];
    if (value && typeof value === 'object') {
      value = JSON.stringify(value);
    }
    lines.push({ key, value: String(value) });
  });
  return lines;
}

function lynxRenderTryResult(out) {
  const box = document.getElementById('pipeline-try-result');
  box.hidden = false;
  box.replaceChildren();
  const summary = document.createElement('p');
  summary.className = 'pipeline-try-summary';
  const status = out.status || 'ok';
  const statusLabel =
    status === 'ok' ? 'Completed' : status === 'stopped' ? 'Stopped' : 'Failed';
  summary.appendChild(
    Object.assign(document.createElement('span'), {
      className:
        'badge ' +
        (status === 'ok'
          ? 'badge-success'
          : status === 'stopped'
            ? 'badge-muted'
            : 'badge-error'),
      textContent: statusLabel,
    }),
  );
  if (out.delivered) {
    summary.appendChild(
      document.createTextNode(
        ' Live delivery was on; notify and HTTP steps may have been sent.',
      ),
    );
  } else {
    summary.appendChild(
      document.createTextNode(' Dry run: notify and HTTP were not sent.'),
    );
  }
  box.appendChild(summary);
  if (out.error) {
    const err = document.createElement('p');
    err.className = 'pipeline-try-error';
    err.textContent = out.error;
    box.appendChild(err);
  }
  const list = document.createElement('ol');
  list.className = 'pipeline-try-steps';
  (out.steps || []).forEach((step) => {
    const item = document.createElement('li');
    const head = document.createElement('div');
    head.className = 'pipeline-try-step-head';
    const title = document.createElement('strong');
    title.textContent =
      step.index +
      1 +
      '. ' +
      (step.name || 'step') +
      ' · ' +
      (step.action || '');
    head.appendChild(title);
    const badge = document.createElement('span');
    badge.className = 'badge badge-muted';
    badge.textContent = step.status || 'ran';
    head.appendChild(badge);
    if (step.detail && step.detail.sent === true) {
      const sent = document.createElement('span');
      sent.className = 'badge badge-error';
      sent.textContent = 'sent';
      head.appendChild(sent);
    } else if (step.action === 'notify' || step.action === 'http_request') {
      if (step.detail && step.detail.sent === false) {
        const dry = document.createElement('span');
        dry.className = 'badge badge-muted';
        dry.textContent = 'not sent';
        head.appendChild(dry);
      }
    }
    item.appendChild(head);
    if (step.error) {
      const stepErr = document.createElement('p');
      stepErr.className = 'pipeline-try-error';
      stepErr.textContent = step.error;
      item.appendChild(stepErr);
    }
    lynxTryDetailLines(step.detail).forEach((line) => {
      const row = document.createElement('div');
      row.className = 'pipeline-try-detail';
      const dt = document.createElement('span');
      dt.className = 'pipeline-try-k';
      dt.textContent = line.key;
      const dd = document.createElement('code');
      dd.className = 'pipeline-try-v';
      dd.textContent = line.value;
      row.appendChild(dt);
      row.appendChild(dd);
      item.appendChild(row);
    });
    list.appendChild(item);
  });
  if (list.childElementCount > 0) {
    box.appendChild(list);
  }
  const vars = out.vars || {};
  const varKeys = Object.keys(vars);
  if (varKeys.length > 0) {
    const varsBlock = document.createElement('div');
    varsBlock.className = 'pipeline-try-vars';
    const heading = document.createElement('h3');
    heading.textContent = 'Variables';
    varsBlock.appendChild(heading);
    varKeys.forEach((key) => {
      const row = document.createElement('div');
      row.className = 'pipeline-try-detail';
      const dt = document.createElement('span');
      dt.className = 'pipeline-try-k';
      dt.textContent = key;
      const dd = document.createElement('code');
      dd.className = 'pipeline-try-v';
      dd.textContent = String(vars[key]);
      row.appendChild(dt);
      row.appendChild(dd);
      varsBlock.appendChild(row);
    });
    box.appendChild(varsBlock);
  }
}

async function lynxTryPipeline() {
  const btn = document.getElementById('pipeline-try-run');
  const resultBox = document.getElementById('pipeline-try-result');
  let definition;
  try {
    definition = lynxCurrentDefinition();
  } catch (err) {
    lynxShowPipelineError(err.message, err.stepIndex, err.stepName);
    return;
  }
  const rawEventId =
    (document.getElementById('pipeline-try-event') || {}).value || '';
  const payloadText =
    (document.getElementById('pipeline-try-payload') || {}).value || '';
  let payload = null;
  if (!rawEventId) {
    const trimmed = payloadText.trim();
    if (!trimmed) {
      lynxShowPipelineError(
        'Choose a RawEvent or paste a payload JSON object.',
      );
      return;
    }
    try {
      payload = JSON.parse(trimmed);
    } catch {
      lynxShowPipelineError('Payload is not valid JSON.');
      return;
    }
    if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
      lynxShowPipelineError('Payload must be a JSON object.');
      return;
    }
  }
  const deliver = Boolean(
    document.getElementById('pipeline-try-deliver') &&
    document.getElementById('pipeline-try-deliver').checked,
  );
  if (
    deliver &&
    !window.confirm(
      'Live delivery is on. This will actually send notify steps and HTTP requests (private URL rules still apply). Continue?',
    )
  ) {
    return;
  }
  const stepIndexRaw = (document.getElementById('pipeline-try-step') || {})
    .value;
  const stepIndex = stepIndexRaw === '' ? -1 : Number(stepIndexRaw);
  const mode =
    (document.getElementById('pipeline-try-mode') || {}).value || 'through';
  const name = definition.name;
  btn.disabled = true;
  btn.textContent = 'Trying...';
  resultBox.hidden = true;
  try {
    const out = await lynxPipelineRequest(
      '/api/v1/pipelines/' + encodeURIComponent(name) + '/try',
      {
        method: 'POST',
        headers: lynxPipelineJSONHeaders(),
        body: JSON.stringify({
          definition: definition,
          raw_event_id: rawEventId,
          payload: payload,
          type:
            (document.getElementById('pipeline-try-type') || {}).value || '',
          source:
            (document.getElementById('pipeline-try-source') || {}).value || '',
          title:
            (document.getElementById('pipeline-try-title') || {}).value || '',
          mode: mode,
          step_index: Number.isFinite(stepIndex) ? stepIndex : -1,
          deliver: deliver,
        }),
      },
    );
    lynxClearPipelineStepHighlights();
    document.getElementById('pipeline-editor-error').hidden = true;
    lynxRenderTryResult(out);
    const failed = (out.steps || []).find((step) => step.status === 'failed');
    if (failed) {
      lynxHighlightPipelineStep(failed.index, failed.name);
    }
  } catch (err) {
    lynxShowPipelineError(err.message, err.stepIndex, err.stepName);
  }
  btn.disabled = false;
  btn.textContent = 'Try run';
}

async function lynxRetryPipelineRun(btn) {
  const name = btn.dataset.pipelineName;
  const runId = btn.dataset.runId;
  if (
    !window.confirm(
      'Retry pipeline "' +
        name +
        '" with the current saved definition against this RawEvent? This does not replay the definition from when the run failed. The pipeline may be disabled or no longer match the trigger.',
    )
  ) {
    return;
  }
  btn.disabled = true;
  try {
    const data = await lynxPipelineRequest(
      '/api/v1/pipelines/' + encodeURIComponent(name) + '/runs/retry',
      {
        method: 'POST',
        headers: lynxPipelineJSONHeaders(),
        body: JSON.stringify({ run_id: runId }),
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

document.addEventListener('DOMContentLoaded', () => {
  lynxRefreshTryStepOptions();
  const steps = document.getElementById('pipeline-steps');
  if (steps) {
    steps.addEventListener('input', (event) => {
      if (event.target && event.target.classList.contains('step-name')) {
        lynxRefreshTryStepOptions();
      }
    });
    steps.addEventListener('change', (event) => {
      if (event.target && event.target.classList.contains('step-action')) {
        lynxRefreshTryStepOptions();
      }
    });
  }
});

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
  lynxRetryDLQBatch,
  lynxRetryPipelineRun,
  lynxTryPipeline,
  lynxDeleteDLQ,
  lynxClearDLQ,
  lynxInsertVariable,
  lynxInsertCustomPayloadVariable,
  lynxFilterVariables,
});

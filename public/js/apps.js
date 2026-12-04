// Apps page: client-side catalog filtering and the read-only setup
// dialog. Filtering is presentational only; without JavaScript every
// card stays visible.

let lynxAppsCategory = 'all';

function lynxAppsItems() {
  return document.querySelectorAll('[data-apps-item]');
}

function lynxFilterApps() {
  const input = document.getElementById('apps-search-input');
  const query = input ? input.value.trim().toLowerCase() : '';
  let visible = 0;
  lynxAppsItems().forEach((item) => {
    const matchesCategory =
      lynxAppsCategory === 'all' || item.dataset.category === lynxAppsCategory;
    const matchesSearch =
      query === '' || (item.dataset.search || '').includes(query);
    item.hidden = !(matchesCategory && matchesSearch);
    if (!item.hidden && item.classList.contains('app-card')) {
      visible++;
    }
  });
  document.querySelectorAll('[data-apps-section]').forEach((section) => {
    const cards = section.querySelectorAll('.app-card');
    const anyVisible = [...cards].some((card) => !card.hidden);
    section.hidden = cards.length > 0 && !anyVisible;
  });
  const noResults = document.getElementById('apps-no-results');
  if (noResults) {
    noResults.hidden = visible > 0;
  }
}

function lynxSelectAppCategory(btn) {
  lynxAppsCategory = btn.dataset.appsCategory || 'all';
  document.querySelectorAll('[data-apps-category]').forEach((item) => {
    if (item.dataset.appsCategory === lynxAppsCategory) {
      item.classList.add('is-active');
    } else {
      item.classList.remove('is-active');
    }
  });
  lynxFilterApps();
}

function lynxOpenAppSetup(btn) {
  document.getElementById('app-setup-name').textContent =
    btn.dataset.appName || '';
  document.getElementById('app-setup-snippet').textContent =
    btn.dataset.setup || '';
  const note = document.getElementById('app-setup-note');
  note.textContent = btn.dataset.setupNote || '';
  note.hidden = !btn.dataset.setupNote;
  lynxShowDialog(document.getElementById('app-setup-dialog'));
}

function lynxCloseAppSetup() {
  lynxCloseDialog(document.getElementById('app-setup-dialog'));
}

function lynxCopyAppSetup(btn) {
  lynxCopyText(
    document.getElementById('app-setup-snippet').textContent,
    btn,
  );
}

Object.assign(window, {
  lynxFilterApps,
  lynxSelectAppCategory,
  lynxOpenAppSetup,
  lynxCloseAppSetup,
  lynxCopyAppSetup,
});

// Health page: persist dismissal of the TLS reverse-proxy hint.
const lynxHealthHintKey = 'lynx-health-tls-hint';

function lynxDismissHealthHint() {
  try {
    localStorage.setItem(lynxHealthHintKey, 'dismissed');
  } catch (err) {
    // Private mode or disabled storage; still hide for this view.
  }
  const bar = document.getElementById('health-tls-hint');
  if (bar) {
    bar.hidden = true;
  }
}

function lynxInitHealthHint() {
  const bar = document.getElementById('health-tls-hint');
  if (!bar) {
    return;
  }
  try {
    if (localStorage.getItem(lynxHealthHintKey) === 'dismissed') {
      bar.hidden = true;
    }
  } catch (err) {
    // Leave the hint visible when storage is unavailable.
  }
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', lynxInitHealthHint);
} else {
  lynxInitHealthHint();
}

Object.assign(window, { lynxDismissHealthHint });

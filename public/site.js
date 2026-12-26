// The server renders every field. Adding/removing rows changes ordinary form data.
function updateRows(fieldset) {
  const add = fieldset.querySelector('[data-add]');
  const sessions = add.dataset.add === 'session';
  const rows = fieldset.querySelectorAll(sessions ? '.session-row' : '.contact-row');
  add.disabled = rows.length >= (sessions ? 60 : 20);
  for (const row of rows) {
    row.querySelector('.btn-remove-row').disabled = sessions && rows.length === 1;
  }
}

function addSession(button) {
  const fieldset = button.closest('fieldset');
  const last = fieldset.querySelector('.session-row:last-of-type');
  const original = last.querySelector('[name=date]');
  if (!original.reportValidity()) return;
  fieldset.querySelector('.session-row--new')?.classList.remove('session-row--new');
  const row = last.cloneNode(true);
  const date = row.querySelector('[name=date]');
  // Native date inputs expose midnight UTC, so stepUp works across DST changes.
  date.stepUp(7);
  row.classList.add('session-row--new');
  button.before(row);
  date.focus();
}

for (const group of document.querySelectorAll('.course-form fieldset')) updateRows(group);

document.addEventListener('click', event => {
  const button = event.target.closest('button');
  if (!button) return;
  if (button.dataset.image) {
    const full = document.querySelector('#lightbox img');
    full.src = button.dataset.image;
    full.alt = button.querySelector('img').alt;
  }
  // Older browsers support dialog.showModal() but not invoker commands.
  if (button.hasAttribute('commandfor') && !('commandForElement' in button)) {
    const dialog = document.getElementById(button.getAttribute('commandfor'));
    if (button.getAttribute('command') === 'show-modal') dialog.showModal();
    else dialog.close();
  }
  const group = button.closest('fieldset');
  if (!group) return;
  if (button.dataset.add === 'session') addSession(button);
  if (button.dataset.add === 'contact') {
    button.before(document.querySelector('#new-contact').content.cloneNode(true));
    button.previousElementSibling.querySelector('select').focus();
  }
  if (button.classList.contains('btn-remove-row')) {
    button.parentElement.remove();
    group.querySelector('.session-row--new')?.classList.remove('session-row--new');
  }
  updateRows(group);
});

document.addEventListener('change', event => {
  if (event.target.matches('.contact-kind')) {
    event.target.parentElement.querySelector('.contact-label').hidden = event.target.value !== 'link';
  }
});

document.addEventListener('submit', event => {
  if (event.target.matches('.delete-form') && !confirm(event.target.dataset.confirm)) event.preventDefault();
});

// The yarn price list: ordinary form fields in page order, plus buttons to add,
// remove and move rows and categories. Nothing is stored until the form is saved.
function setupYarn(form) {
  const list = form.querySelector('.yarn-categories');
  const status = form.querySelector('.yarn-status');
  let changed = status.textContent.includes('ikke lagret');

  // Browsers without CSS field-sizing need help to show all the text.
  function fit(cells) {
    if (window.CSS?.supports?.('field-sizing', 'content')) return;
    for (const cell of cells) {
      cell.style.height = 'auto';
      cell.style.height = cell.scrollHeight + 'px';
    }
  }
  function touch() {
    changed = true;
    status.textContent = 'Ulagrede endringer';
  }
  function updateMoves() {
    for (const category of list.children) {
      category.querySelector('[data-yarn=up]').disabled = !category.previousElementSibling;
      category.querySelector('[data-yarn=down]').disabled = !category.nextElementSibling;
    }
  }
  const newCategory = () => document.querySelector('#new-yarn-category').content.firstElementChild.cloneNode(true);
  const hasText = part => [...part.querySelectorAll('textarea, .yarn-category-bar input[type=text]')].some(field => field.value.trim());

  function addRow(body, after) {
    const row = newCategory().querySelector('tr');
    if (after) after.after(row);
    else body.append(row);
    fit(row.querySelectorAll('textarea'));
    row.querySelector('textarea').focus();
  }
  function addCategory() {
    const category = newCategory();
    list.append(category);
    fit(category.querySelectorAll('textarea'));
    category.querySelector('input[type=text]').focus();
  }
  function move(category, button) {
    if (button.dataset.yarn === 'up') category.previousElementSibling.before(category);
    else category.nextElementSibling.after(category);
    updateMoves();
    // Stay with the category, so that it can be moved several steps in a row.
    (button.disabled ? category.querySelector('[data-yarn=up]:enabled, [data-yarn=down]:enabled') : button)?.focus();
    category.scrollIntoView?.({ block: 'nearest' });
  }

  form.addEventListener('input', event => {
    if (event.target.matches('textarea')) fit([event.target]);
    touch();
  });
  form.addEventListener('click', event => {
    const button = event.target.closest('[data-yarn]');
    if (!button) return;
    const row = button.closest('tr');
    const category = button.closest('.yarn-category');
    switch (button.dataset.yarn) {
      case 'insert':
        addRow(row.parentElement, row);
        break;
      case 'remove': {
        const body = row.parentElement;
        row.remove();
        if (!body.children.length) addRow(body);
        break;
      }
      case 'up':
      case 'down':
        move(category, button);
        break;
      case 'remove-category':
        if (hasText(category) && !confirm('Slette hele kategorien med alle radene?')) return;
        category.remove();
        if (!list.children.length) addCategory();
        break;
      case 'add-category':
        addCategory();
        break;
    }
    updateMoves();
    touch();
  });
  form.addEventListener('keydown', event => {
    const field = event.target;
    // As in Word: Tab in a table's last cell starts a new row. From an empty row it moves on.
    if (event.key === 'Tab' && !event.shiftKey && field.name === 'price' && field.matches('textarea')) {
      const row = field.closest('tr');
      if (row.nextElementSibling || !hasText(row)) return;
      event.preventDefault();
      addRow(row.parentElement);
      touch();
    }
    // Enter in a one-line field moves on instead of submitting the form.
    if (event.key === 'Enter' && field.matches('input[type=text]')) {
      event.preventDefault();
      (field.closest('.yarn-category') ?? list).querySelector('textarea').focus();
    }
  });
  document.addEventListener('keydown', event => {
    if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 's') {
      event.preventDefault();
      form.requestSubmit();
    }
  });
  form.addEventListener('submit', () => { changed = false; });
  window.addEventListener('beforeunload', event => { if (changed) event.preventDefault(); });
  window.addEventListener('resize', () => fit(list.querySelectorAll('textarea')));
  fit(list.querySelectorAll('textarea'));
  updateMoves();
}

const yarnForm = document.querySelector('.yarn-form');
if (yarnForm) setupYarn(yarnForm);

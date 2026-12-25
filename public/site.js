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

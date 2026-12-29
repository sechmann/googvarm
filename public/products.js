function setupGallery(gallery) {
  const track = gallery.querySelector('.gallery-track');
  const controls = gallery.querySelector('.gallery-controls');
  if (!controls) return;

  const slides = [...track.children];
  const [previous, next] = controls.querySelectorAll('button');
  const position = controls.querySelector('.gallery-position');
  const current = () => Math.max(0, Math.min(slides.length - 1, Math.round(track.scrollLeft / (track.clientWidth || 1))));

  function update() {
    const index = current();
    const label = `Bilde ${index + 1} av ${slides.length}`;
    if (position.textContent !== label) position.textContent = label;
    previous.setAttribute('aria-disabled', index === 0);
    next.setAttribute('aria-disabled', index === slides.length - 1);
  }

  function goTo(index) {
    if (index >= 0 && index < slides.length) track.scrollTo({left: index * track.clientWidth});
    update();
  }

  controls.hidden = false;
  controls.addEventListener('click', event => {
    const button = event.target.closest('[data-gallery-step]');
    if (button) goTo(current() + Number(button.dataset.galleryStep));
  });
  track.addEventListener('scroll', update, {passive: true});
  track.addEventListener('keydown', event => {
    const step = {ArrowLeft: -1, ArrowRight: 1}[event.key];
    if (!step) return;
    event.preventDefault();
    goTo(current() + step);
  });
  update();

  if (gallery.matches('dialog')) {
    const triggers = gallery.previousElementSibling.querySelectorAll('.lightbox-trigger');
    triggers.forEach((trigger, index) => {
      trigger.addEventListener('click', () => requestAnimationFrame(() => {
        if (gallery.open) goTo(index);
      }));
    });
  }
}

function setupPhotoEditor(editor) {
  const form = editor.closest('form');
  const list = editor.querySelector('.photo-previews');
  const input = editor.querySelector('input[type=file]');
  const status = editor.querySelector('.photo-status');
  const template = document.querySelector('#new-product-photo');
  const newPhotos = new Map();
  const limit = Number(editor.dataset.maxPhotos);

  function update() {
    [...list.children].forEach((row, index) => {
      row.querySelector('img').alt = `Bilde ${index + 1}`;
      row.querySelector('.photo-actions').hidden = false;
      const earlier = row.querySelector('[data-photo-action=earlier]');
      const later = row.querySelector('[data-photo-action=later]');
      earlier.setAttribute('aria-disabled', index === 0);
      later.setAttribute('aria-disabled', index === list.children.length - 1);
      earlier.setAttribute('aria-label', `Flytt bilde ${index + 1} frem`);
      later.setAttribute('aria-label', `Flytt bilde ${index + 1} tilbake`);
      row.querySelector('[data-photo-action=remove]').setAttribute('aria-label', `Fjern bilde ${index + 1}`);
    });
  }

  input.addEventListener('change', () => {
    const files = [...input.files];
    input.value = '';
    if (!files.length) return;
    if (list.children.length + files.length > limit) {
      status.textContent = `Et produkt kan ha maks ${limit} bilder.`;
      return;
    }
    const pending = [...newPhotos.values()].map(photo => photo.file);
    const bytes = [...pending, ...files].reduce((sum, file) => sum + file.size, 0);
    if (files.some(file => file.size > 20 * 1024 ** 2) || bytes > 40 * 1024 ** 2) {
      status.textContent = 'Maks 20 MB per bilde og 40 MB per lagring.';
      return;
    }
    for (const file of files) {
      const row = template.content.firstElementChild.cloneNode(true);
      const url = URL.createObjectURL(file);
      row.querySelector('img').src = url;
      newPhotos.set(row, {file, url});
      list.append(row);
    }
    status.textContent = '';
    update();
  });

  list.addEventListener('click', event => {
    const button = event.target.closest('[data-photo-action]');
    if (!button || button.getAttribute('aria-disabled') === 'true') return;
    const row = button.closest('li');
    switch (button.dataset.photoAction) {
      case 'earlier':
        row.previousElementSibling.before(row);
        button.focus();
        break;
      case 'later':
        row.nextElementSibling.after(row);
        button.focus();
        break;
      case 'remove': {
        const focus = (row.nextElementSibling ?? row.previousElementSibling)?.querySelector('[data-photo-action=remove]');
        const photo = newPhotos.get(row);
        if (photo) URL.revokeObjectURL(photo.url);
        newPhotos.delete(row);
        row.remove();
        (focus ?? input).focus();
        break;
      }
    }
    status.textContent = '';
    update();
  });

  form.addEventListener('formdata', event => {
    if (!newPhotos.size) return;
    event.formData.delete('image');
    for (const row of list.children) {
      const photo = newPhotos.get(row);
      if (photo) event.formData.append('image', photo.file, 'photo');
    }
  });

  update();
}

for (const gallery of document.querySelectorAll('[data-gallery]')) setupGallery(gallery);
for (const editor of document.querySelectorAll('.photo-editor')) setupPhotoEditor(editor);

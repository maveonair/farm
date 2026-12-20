// Applies a filter form as soon as one of its dropdowns changes.
// Without JavaScript the form's <noscript> submit button does the same.
document.addEventListener("change", (event) => {
  const field = event.target;
  if (!(field instanceof HTMLSelectElement)) {
    return;
  }

  const form = field.closest("form[data-filter]");
  if (!form) {
    return;
  }

  form.requestSubmit();
});

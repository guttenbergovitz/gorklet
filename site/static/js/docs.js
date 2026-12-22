(() => {
  const root = document.documentElement;
  const THEME_KEY = 'gorklet-docs-theme';

  const syncThemeButtons = () => {
    const current = root.dataset.theme || 'royal';
    document.querySelectorAll('[data-theme-choice]').forEach(btn => {
      btn.setAttribute('aria-pressed', String(btn.dataset.themeChoice === current));
    });
  };
  syncThemeButtons();
  document.querySelectorAll('[data-theme-choice]').forEach(btn => {
    btn.addEventListener('click', () => {
      const next = btn.dataset.themeChoice;
      root.dataset.theme = next;
      try { localStorage.setItem(THEME_KEY, next); } catch {}
      syncThemeButtons();
    });
  });

  const menuBtn = document.querySelector('[data-docs-menu]');
  const sidebar = document.querySelector('[data-docs-sidebar]');
  menuBtn?.addEventListener('click', () => {
    const open = sidebar?.classList.toggle('is-open');
    menuBtn.setAttribute('aria-expanded', String(Boolean(open)));
  });

  // Upgrade prose tables to a responsive card layout on small screens.
  document.querySelectorAll('.docs-prose table').forEach(table => {
    const headers = [...table.querySelectorAll('thead th')].map(th => th.textContent.trim());
    if (headers.length === 0) return;
    table.classList.add('ui-table', 'ui-table--stacked');
    if (!table.parentElement?.classList.contains('ui-table-scroll')) {
      const wrap = document.createElement('div');
      wrap.className = 'ui-table-scroll docs-table-wrap';
      table.parentNode.insertBefore(wrap, table);
      wrap.appendChild(table);
    }
    table.querySelectorAll('tbody tr').forEach(row => {
      [...row.children].forEach((cell, idx) => {
        if (!cell.hasAttribute('data-label') && headers[idx] !== undefined) {
          cell.setAttribute('data-label', headers[idx]);
        }
      });
    });
  });

})();

/* ─────────────────────────────────────────────────────
   HackMD Theme — Interactive Enhancements
   • Mobile navigation toggle
   • Reading progress bar
   • Table of Contents (auto-generated from headings)
   • Code block copy button
   • Active TOC section highlight on scroll
   ───────────────────────────────────────────────────── */

(function () {
  'use strict';

  /* ── Mobile Navigation ─────────────────────────── */
  var toggle = document.getElementById('hmd-mobile-toggle');
  var mobileNav = document.getElementById('hmd-mobile-nav');
  if (toggle && mobileNav) {
    toggle.addEventListener('click', function () {
      var open = mobileNav.classList.toggle('is-open');
      toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
      mobileNav.setAttribute('aria-hidden', open ? 'false' : 'true');
    });
    // Close on link click
    mobileNav.querySelectorAll('a').forEach(function (a) {
      a.addEventListener('click', function () {
        mobileNav.classList.remove('is-open');
        toggle.setAttribute('aria-expanded', 'false');
        mobileNav.setAttribute('aria-hidden', 'true');
      });
    });
  }

  /* ── Reading Progress Bar ──────────────────────── */
  var progressBar = document.getElementById('hmd-read-progress');
  if (progressBar) {
    var updateProgress = function () {
      var scrollTop = window.pageYOffset || document.documentElement.scrollTop;
      var docHeight = document.documentElement.scrollHeight - window.innerHeight;
      var pct = docHeight > 0 ? Math.min(100, (scrollTop / docHeight) * 100) : 0;
      progressBar.style.width = pct + '%';
    };
    window.addEventListener('scroll', updateProgress, { passive: true });
    updateProgress();
  }

  /* ── Table of Contents ─────────────────────────── */
  var tocNav = document.getElementById('hmd-toc-nav');
  var articleBody = document.getElementById('hmd-article-body');
  if (tocNav && articleBody) {
    var headings = articleBody.querySelectorAll('h2, h3, h4');
    if (headings.length > 0) {
      var fragment = document.createDocumentFragment();
      var headingEls = [];

      headings.forEach(function (h) {
        // Ensure heading has an id
        if (!h.id) {
          var slug = (h.textContent || '')
            .toLowerCase()
            .trim()
            .replace(/[\s]+/g, '-')
            .replace(/[^\u4e00-\u9fff\w-]/g, '')
            .replace(/--+/g, '-');
          h.id = slug || ('heading-' + Math.random().toString(36).slice(2, 7));
        }

        var level = parseInt(h.tagName.charAt(1), 10);
        var a = document.createElement('a');
        a.href = '#' + h.id;
        a.textContent = h.textContent || '';
        a.setAttribute('data-level', String(level));

        a.addEventListener('click', function (e) {
          e.preventDefault();
          var target = document.getElementById(h.id);
          if (target) {
            var navH = parseInt(
              getComputedStyle(document.documentElement).getPropertyValue('--nav-h') || '56',
              10
            );
            var top = target.getBoundingClientRect().top + window.pageYOffset - navH - 20;
            window.scrollTo({ top: top, behavior: 'smooth' });
          }
        });

        fragment.appendChild(a);
        headingEls.push({ el: h, link: a });
      });

      tocNav.appendChild(fragment);

      /* ── Active section highlight ──────────────── */
      var navH = parseInt(
        getComputedStyle(document.documentElement).getPropertyValue('--nav-h') || '56',
        10
      );
      var onScroll = function () {
        var scrollY = window.pageYOffset + navH + 32;
        var active = null;
        for (var i = 0; i < headingEls.length; i++) {
          if (headingEls[i].el.getBoundingClientRect().top + window.pageYOffset <= scrollY) {
            active = headingEls[i];
          } else {
            break;
          }
        }
        headingEls.forEach(function (item) {
          item.link.classList.toggle('active', item === active);
        });
      };
      window.addEventListener('scroll', onScroll, { passive: true });
      onScroll();

      // Show TOC sidebar
      var tocAside = document.getElementById('hmd-toc');
      if (tocAside) tocAside.style.display = '';
    } else {
      // Hide ToC if no headings
      var tocAside2 = document.getElementById('hmd-toc');
      if (tocAside2) tocAside2.style.display = 'none';
    }
  }

  /* ── Code Block Copy Button ────────────────────── */
  var pres = document.querySelectorAll('.hmd-article-body pre');
  pres.forEach(function (pre) {
    var btn = document.createElement('button');
    btn.className = 'hmd-copy-btn';
    btn.textContent = 'copy';
    btn.setAttribute('aria-label', 'Copy code');
    btn.addEventListener('click', function () {
      var code = pre.querySelector('code');
      var text = code ? code.textContent : pre.textContent;
      if (navigator.clipboard && text) {
        navigator.clipboard.writeText(text).then(function () {
          btn.textContent = 'copied!';
          btn.classList.add('copied');
          setTimeout(function () {
            btn.textContent = 'copy';
            btn.classList.remove('copied');
          }, 2000);
        }).catch(function () {
          // fallback: select all
          var sel = window.getSelection();
          var range = document.createRange();
          range.selectNodeContents(pre);
          sel.removeAllRanges();
          sel.addRange(range);
        });
      }
    });
    pre.style.position = 'relative';
    pre.appendChild(btn);
  });

})();

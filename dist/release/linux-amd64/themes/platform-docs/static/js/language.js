(function () {
  var KEY = "platform_site_lang";

  function detectByPath(pathname) {
    var p = (pathname || "").toLowerCase();
    if (p.indexOf("-zh") >= 0 || p.indexOf("/zh/") >= 0) {
      return "zh";
    }
    if (p.indexOf("-en") >= 0 || p.indexOf("/en/") >= 0) {
      return "en";
    }
    return "";
  }

  function getPreferredLang() {
    try {
      var qs = new URLSearchParams(window.location.search);
      var queryLang = qs.get("lang");
      if (queryLang === "zh" || queryLang === "en") {
        return queryLang;
      }
    } catch (err) {}

    var pathLang = detectByPath(window.location.pathname);
    if (pathLang) {
      return pathLang;
    }

    try {
      var cached = window.localStorage.getItem(KEY);
      if (cached === "zh" || cached === "en") {
        return cached;
      }
    } catch (err) {}

    var navLang = (navigator.language || "").toLowerCase();
    if (navLang.indexOf("zh") === 0) {
      return "zh";
    }
    return "en";
  }

  function markVisibility(nodes, lang, attr) {
    for (var i = 0; i < nodes.length; i++) {
      var node = nodes[i];
      var target = node.getAttribute(attr) || "all";
      if (target === "all" || target === lang) {
        node.classList.remove("is-hidden");
      } else {
        node.classList.add("is-hidden");
      }
    }
  }

  function updateEmptyHint() {
    var lists = document.querySelectorAll("[data-card-list]");
    for (var i = 0; i < lists.length; i++) {
      var list = lists[i];
      var cards = list.querySelectorAll(".doc-card");
      var hasVisible = false;
      for (var j = 0; j < cards.length; j++) {
        if (!cards[j].classList.contains("is-hidden")) {
          hasVisible = true;
          break;
        }
      }
      var hint = list.parentElement.querySelector("[data-empty-hint]");
      if (!hint) {
        continue;
      }
      if (hasVisible) {
        hint.classList.remove("visible");
      } else {
        hint.classList.add("visible");
      }
    }
  }

  function setLang(lang) {
    if (lang !== "zh" && lang !== "en") {
      lang = "en";
    }

    document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";
    document.body.setAttribute("data-lang", lang);

    try {
      window.localStorage.setItem(KEY, lang);
    } catch (err) {}

    markVisibility(document.querySelectorAll("[data-lang-nav]"), lang, "data-lang-nav");
    markVisibility(document.querySelectorAll("[data-lang-card]"), lang, "data-lang-card");

    var switches = document.querySelectorAll("[data-switch-lang]");
    for (var i = 0; i < switches.length; i++) {
      var sw = switches[i];
      var targetLang = sw.getAttribute("data-switch-lang");
      var active = targetLang === lang;
      sw.classList.toggle("active", active);
      if (active) {
        sw.setAttribute("aria-current", "true");
      } else {
        sw.removeAttribute("aria-current");
      }
    }

    updateEmptyHint();
  }

  function mapCurrentPathToLang(targetLang) {
    var path = window.location.pathname || "/";
    if (path.match(/-zh\/?$/)) {
      return path.replace(/-zh\/?$/, "-" + targetLang + "/");
    }
    if (path.match(/-en\/?$/)) {
      return path.replace(/-en\/?$/, "-" + targetLang + "/");
    }

    var navTarget = document.querySelector('[data-lang-nav="' + targetLang + '"]');
    if (navTarget && navTarget.getAttribute("href")) {
      return navTarget.getAttribute("href");
    }

    return targetLang === "zh" ? "/home-zh/" : "/home-en/";
  }

  function bindSwitch() {
    document.addEventListener("click", function (event) {
      var node = event.target;
      if (!node || typeof node.closest !== "function") {
        return;
      }
      var trigger = node.closest("[data-switch-lang]");
      if (!trigger) {
        return;
      }
      var targetLang = trigger.getAttribute("data-switch-lang");
      if (targetLang !== "zh" && targetLang !== "en") {
        return;
      }
      event.preventDefault();
      try {
        window.localStorage.setItem(KEY, targetLang);
      } catch (err) {}
      window.location.href = mapCurrentPathToLang(targetLang);
    });
  }

  function init() {
    bindSwitch();
    setLang(getPreferredLang());
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();

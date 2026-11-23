/* News Platform — shared site chrome + helpers (RTL, burgundy/cream) */
(function () {
  "use strict";

  /* ---------- icons (inline SVG, stroke) ---------- */
  var I = {
    search: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/></svg>',
    menu: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h10"/></svg>',
    close: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>',
    home: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 11.2L12 4l8 7.2"/><path d="M6.5 10.4V20h11v-9.6"/></svg>',
    paper: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 4h11l4 4v12H5z"/><path d="M16 4v4h4M9 12h7M9 16h7"/></svg>',
    gauge: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 21a9 9 0 1 1 9-9"/><path d="M12 12l4.5-4.5"/><circle cx="12" cy="12" r="1.6" fill="currentColor" stroke="none"/></svg>',
    info: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8v.5"/></svg>',
    mail: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="5.5" width="17" height="13" rx="2.5"/><path d="M4.5 7.5l7.5 5.5 7.5-5.5"/></svg>',
    tg: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M21.9 4.3c.3-1.1-.8-2-1.9-1.6L2.8 9.1c-1.1.4-1 1.9.1 2.2l4.4 1.3 1.7 5.4c.3 1 1.6 1.2 2.2.4l2.5-3 4.6 3.4c.9.6 2.1.2 2.4-.8l3.2-13.7zM7.9 12.2l9.5-5.9c.4-.3.9.3.5.6l-7.5 7.2-.3 3.1-2.2-5z"/></svg>',
    rss: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M5 19a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3z"/><path d="M4 11a9 9 0 0 1 9 9M4 4a16 16 0 0 1 16 16"/></svg>',
    map: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 4L4 6v14l5-2 6 2 5-2V4l-5 2-6-2z"/><path d="M9 4v14M15 6v14"/></svg>',
    arrowUp: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 19V5M5 12l7-7 7 7"/></svg>',
    arrowL: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 12H5M11 6l-6 6 6 6"/></svg>',
    copy: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg>',
    ok: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M8 12.5l2.8 2.8L16 9.5"/></svg>',
    warn: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4L2.8 20h18.4z"/><path d="M12 10v4.5M12 17.5v.5"/></svg>',
    ext: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 5h5v5M19 5l-8 8"/><path d="M19 14v4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2h4"/></svg>',
    clock: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.2 1.9"/></svg>',
    chart: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M4 19V9M10 19V5M16 19v-7M21.5 19H2.5"/></svg>',
    flag: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 21V3.5"/><path d="M5 5c3.2-2.2 6.3 2.2 9.5 0s5 .2 5 .2v8.6c-3.2 2.2-6.3-2.2-9.5 0S5 14.5 5 14.5"/></svg>',
    bolt: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M13 2 4.5 13.5H11l-1 8.5 8.5-11.5H12z"/></svg>',
    palette: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3a9 9 0 1 0 0 18c1.3 0 2-.8 2-1.7 0-.6-.4-1-.8-1.4-.5-.4-.9-.9-.9-1.6 0-1.1.9-2 2-2H16a4.8 4.8 0 0 0 4.9-4.9C20.9 5.9 17 3 12 3z"/><circle cx="7.5" cy="11.5" r="1.1" fill="currentColor" stroke="none"/><circle cx="10.5" cy="7.5" r="1.1" fill="currentColor" stroke="none"/><circle cx="15" cy="7.2" r="1.1" fill="currentColor" stroke="none"/></svg>',
    heart: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 20s-7-4.5-9.2-8.6C1.3 8.5 3.2 5 6.5 5c1.9 0 3.3 1 4.5 2.7C12.2 6 13.6 5 15.5 5c3.3 0 5.2 3.5 3.7 6.4C19 15.5 12 20 12 20z"/><path d="M12 7.7c.7-1.1 1.6-1.7 2.9-1.7 1.9 0 3 1.4 2.3 3.1"/></svg>',
    plane: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 2 11 13"/><path d="M22 2 15 22l-4-9-9-4z"/></svg>',
  };

  /* Icon key -> inline SVG: used by the hamburger menu and the footer.
     Keep the keys stable; they are referenced from NAV/CATEGORIES. */
  var ICONS = {
    home: "home", paper: "paper", gauge: "gauge", info: "info", mail: "mail",
    tg: "tg", rss: "rss", map: "map", ext: "ext",
    chart: "chart", flag: "flag", bolt: "bolt", palette: "palette",
    heart: "heart", plane: "plane",
  };
  function icon(key) { return I[ICONS[key] || "paper"] || ""; }

  /* Editorial category tree — keep slug/label/desc/icon in sync with the
     categories table seeded by migration 022. Three domains (حوزه) each own
     their subcategories; top-level nodes carry the icon and desc, children
     inherit the icon and show only their label. */
  var TREE = [
    { slug: "tech", label: "کامپیوتر و فناوری", desc: "هوش مصنوعی، سخت‌افزار، توسعه نرم‌افزار، گجت و امنیت سایبری", icon: "bolt", children: [
      { slug: "tech-ai", label: "هوش مصنوعی و مدل‌ها" },
      { slug: "tech-hardware", label: "سخت‌افزار و زیرساخت" },
      { slug: "tech-software", label: "نرم‌افزار و ابزارها" },
      { slug: "tech-dev", label: "توسعه، کدنویسی و نوآوری" },
      { slug: "tech-devices", label: "دیوایس، گجت و موبایل" },
      { slug: "tech-security", label: "امنیت سایبری و آسیب‌پذیری" }
    ] },
    { slug: "health", label: "سلامت و سبک زندگی", desc: "تغذیه، ایمنی غذا، آشپزی، تناسب اندام، پزشکی و سلامت روان", icon: "heart", children: [
      { slug: "health-nutrition", label: "تغذیه و علم مواد غذایی" },
      { slug: "health-food-safety", label: "خرید خوراک سالم و ایمنی غذا" },
      { slug: "health-cooking", label: "آشپزی، تکنیک و بارتندری" },
      { slug: "health-fitness", label: "تناسب اندام و عضله‌سازی" },
      { slug: "health-medical", label: "نیازهای بدن، پزشکی و مکمل‌ها" },
      { slug: "health-lifestyle", label: "لایف‌استایل سالم و سلامت روان" }
    ] },
    { slug: "work", label: "ابزارها و اکوسیستم‌های شغلی", desc: "کشف ابزار، پکیج‌ها، مدیریت کار، اتوماسیون، سیستم‌عامل، طراحی و ترند بازار", icon: "gauge", children: [
      { slug: "work-discovery", label: "کشف ابزار و محصولات حرفه‌ای" },
      { slug: "work-packages", label: "پکیج‌ها، کتابخانه‌ها و وابستگی‌ها" },
      { slug: "work-management", label: "مدیریت کار، پروژه و دانش" },
      { slug: "work-automation", label: "اتوماسیون، یکپارچه‌سازی و بدون‌کد" },
      { slug: "work-os", label: "سیستم‌عامل‌ها و اکوسیستم‌ها" },
      { slug: "work-design", label: "طراحی، اپلیکیشن و الهام محصول" },
      { slug: "work-trends", label: "ترند، بازار، نوآوری و فرصت" }
    ] }
  ];

  /* Flat mirrors for legacy lookups (category pages, active states):
     CATEGORIES = every node (with href/desc/icon/depth),
     PARENT      = child slug -> parent slug,
     CHILDREN    = slug -> direct children (render order). */
  var CATEGORIES = [], PARENT = {}, CHILDREN = {};
  (function flatten(nodes, parentSlug, depth) {
    nodes.forEach(function (n) {
      var c = { href: "/category/" + n.slug, slug: n.slug, label: n.label, desc: n.desc || "", icon: n.icon || "paper", depth: depth };
      if (!ICONS[c.icon]) c.icon = "paper";
      CATEGORIES.push(c);
      if (parentSlug) PARENT[n.slug] = parentSlug;
      CHILDREN[n.slug] = n.children || [];
      flatten(n.children || [], n.slug, depth + 1);
    });
  })(TREE, null, 0);

  /* Site sitemap — drives the hamburger menu and footer. New pages: add here.
     صفحه اصلی همان فهرست «آخرین اخبار» است (خانه و آخرین اخبار یکی‌شده).
     Menu order: خانه، then each top-level section card followed by its
     descendant categories (depth 1..3), then درباره/تماس. */
  var NAV = [{ href: "/", label: "خانه", icon: "home", depth: 0, navId: "nav-home" }];
  TREE.forEach(function (top) {
    NAV.push({ href: "/category/" + top.slug, label: top.label, desc: top.desc, icon: top.icon, depth: 0, slug: top.slug, hasKids: !!(top.children && top.children.length) });
    if (top.children && top.children.length) {
      top.children.forEach(function (n, ci) {
        NAV.push({ href: "/category/" + n.slug, label: n.label, icon: "", depth: 1, parentSlug: top.slug, isChild: true, childOrder: ci });
      });
    }
  });
  NAV.push({ href: "/about", label: "درباره", icon: "info", depth: 0 });
  NAV.push({ href: "/contact", label: "تماس", icon: "mail", depth: 0 });

  var PAGE_META = { "/": "خانه", "/about": "درباره", "/contact": "تماس" };
  CATEGORIES.forEach(function (c) { PAGE_META[c.href] = c.label; });

  var SITE_NAME = "خبرآور";
  var TG_LINK = "https://t.me/khabaravar_news";

  function currentPage() {
    var p = location.pathname;
    if (p.indexOf("/articles/") === 0) return "/";
    return p;
  }
  function activeFor(href) {
    if (href === "/") return currentPage() === "/" ? "active" : "";
    return currentPage() === href ? "active" : "";
  }

  /* ---------- helpers ---------- */
  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }

  function fetchJSON(url, opts) {
    return fetch(url, opts).then(function (r) {
      return r.json().then(function (data) {
        if (!r.ok) throw new Error(data.error || ("HTTP " + r.status));
        return data;
      });
    });
  }

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  var FA_NUM = { 0: "۰", 1: "۱", 2: "۲", 3: "۳", 4: "۴", 5: "۵", 6: "۶", 7: "۷", 8: "۸", 9: "۹" };
  function faNum(s) { return String(s).replace(/[0-9]/g, function (d) { return FA_NUM[d]; }); }

  function fmtDate(iso, style) {
    if (!iso) return "—";
    try { return new Intl.DateTimeFormat("fa-IR", style || { dateStyle: "medium", timeStyle: "short" }).format(new Date(iso)); }
    catch (e) { return String(iso); }
  }
  function fmtDateDay(iso) { return fmtDate(iso, { dateStyle: "long" }); }

  function lockScroll(lock) {
    document.documentElement.style.overflow = lock ? "hidden" : "";
  }

  var toastTimer = null;
  var closeDrawer = null; /* set by bindDrawer; used by the drawer X button */
  function toast(msg, kind) {
    var el = $("#toast");
    if (!el) {
      el = document.createElement("div");
      el.id = "toast";
      el.className = "toast";
      document.body.appendChild(el);
    }
    var ico = kind === "err" ? I.warn : I.ok;
    el.innerHTML = '<span class="t-ico">' + ico + "</span><span></span>";
    el.lastChild.textContent = msg;
    el.className = "toast show " + (kind || "ok");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.className = "toast"; }, 3600);
  }

  /* ---------- live Persian date (utility bar) ---------- */
  function renderDate() {
    var el = $("#livedate");
    if (!el) return;
    var now = new Date();
    var s = "";
    try {
      var d = new Intl.DateTimeFormat("fa-IR", { weekday: "long", day: "numeric", month: "long", year: "numeric" }).format(now);
      var t = new Intl.DateTimeFormat("fa-IR", { hour: "2-digit", minute: "2-digit" }).format(now);
      s = d + " · " + t;
    } catch (e) { s = String(now); }
    el.textContent = s;
  }

  /* ---------- breaking ticker ---------- */
  function renderTicker() {
    var ul = $("#ticker-list");
    var wrap = $("#ticker");
    if (!ul || !wrap) return;
    App.fetchJSON("/api/v1/articles?limit=12")
      .then(function (items) {
        if (!items || !items.length) { wrap.style.display = "none"; return; }
        ul.innerHTML = items.map(function (a) {
          return "<li><a href=\"/articles/" + a.id + "\">" + App.esc(a.title || "") + "</a></li>";
        }).join("");
      })
      .catch(function () { wrap.style.display = "none"; });
  }

  /* ---------- chrome: header + drawer + footer ---------- */
  function injectChrome() {
    var header =
      '<div class="utilbar"><div class="utilbar-inner">' +
        '<span class="live-tag"><span class="pulse-dot"></span><span>پخش زنده · هر ۶ دقیقه</span></span>' +
        '<span class="side">' +
          '<span class="date"><span class="lbl">امروز: </span><b id="livedate"></b></span>' +
          '<span class="links"><a href="' + TG_LINK + '" target="_blank" rel="noopener">کانال تلگرام</a>' +
          '<a href="/feed.xml">فید خبری</a></span>' +
        "</span>" +
      "</div></div>" +
      '<header class="main-header"><div class="header-inner">' +
        '<div class="header-meta">' +
          '<button class="icon-btn nav-toggle" id="navBtn" type="button" aria-label="باز کردن منو" aria-expanded="false" title="منو">' + I.menu + "</button>" +
          '<button class="icon-btn" id="searchBtn" type="button" aria-label="جستجو در اخبار" title="جستجو (Esc)">' + I.search + "</button>" +
        "</div>" +
        '<a class="brand" href="/"><span class="logo">خ</span><span class="wordmark"><b>خبرآور</b><small>پوشش خودکار اخبار ایران و جهان</small></span></a>' +
      "</div></header>";

    var footer =
      '<footer class="site-footer"><div class="footer-inner">' +
        '<div class="footer-grid">' +
          '<div class="footer-brand">' +
            '<span class="logo">خ</span><b class="t">' + SITE_NAME + "</b>" +
            "<p>سامانه خودکار خبری: جمع‌آوری از منابع معتبر بین‌المللی، بازنویسی حرفه‌ای با هوش مصنوعی و انتشار لحظه‌ای در تلگرام و همین وب‌سایت.</p>" +
          "</div>" +
          '<div class="footer-col"><h4>دسته‌های خبری</h4><ul>' +
            TREE.map(function (t) {
              return '<li><a href="/category/' + t.slug + '">' + icon(t.icon) + t.label + "</a></li>";
            }).join("") +
          "</ul></div>" +
          '<div class="footer-col"><h4>منابع معتبر</h4><ul id="footerSources">' +
            '<li><span class="f-desc">در حال بارگذاری…</span></li>' +
          "</ul></div>" +
          '<div class="footer-col"><h4>اتصال</h4><ul>' +
            '<li><a href="' + TG_LINK + '" target="_blank" rel="noopener">' + I.tg + " کانال تلگرام</a></li>" +
            '<li><a href="/feed.xml">' + I.rss + " فید خبری (RSS)</a></li>" +
            '<li><a href="/sitemap.xml">' + I.map + " نقشه سایت</a></li>" +
            '<li><span class="f-desc">گردآوری هر ۵ دقیقه از فیدهای رسمی و نشر با کپشن فارسی در تلگرام</span></li>' +
          "</ul></div>" +
        "</div>" +
        '<div class="footer-bottom">' +
          "<span>© " + faNum(new Date().getFullYear()) + " " + SITE_NAME + " · تمامی حقوق برای DEl4VAR محفوظ است.</span>" +
        "</div>" +
      "</div></footer>";

    var h = document.getElementById("site-header");
    var f = document.getElementById("site-footer");
    if (h) h.outerHTML = header; else document.body.insertAdjacentHTML("afterbegin", header);
    if (f) f.outerHTML = footer; else document.body.insertAdjacentHTML("beforeend", footer);

    /* The footer source list is rendered from the SAME enabled sources in the
       database that feed the site pages and the Telegram channels — one
       unified list, never a second hard-coded copy. */
    (function renderFooterSources() {
      var el = document.getElementById("footerSources");
      if (!el) return;
      fetchJSON("/api/v1/sources")
        .then(function (list) {
          var srcs = (list || []).filter(function (s) { return s.kind === "rss" && s.enabled; });
          if (!srcs.length) { el.innerHTML = '<li><span class="f-desc">—</span></li>'; return; }
          el.innerHTML = srcs.map(function (s) {
            var cat = s.category ? "/category/" + encodeURIComponent(s.category) : "/";
            return '<li><a href="' + cat + '">' + I.paper + esc(s.name) + "</a></li>";
          }).join("");
        })
        .catch(function () {
          el.innerHTML = '<li><span class="f-desc">منابع معتبر بین‌المللی</span></li>';
        });
    })();
  }

  /* ---------- search overlay ---------- */
  var searchCache = null;
  var searchCacheP = null;

  function getSearchCache() {
    if (searchCache) return Promise.resolve(searchCache);
    if (searchCacheP) return searchCacheP;
    searchCacheP = App.fetchJSON("/api/v1/articles?limit=200").then(function (items) {
      searchCache = items || [];
      return searchCache;
    }).catch(function (e) { searchCacheP = null; throw e; });
    return searchCacheP;
  }

  function highlight(text, q) {
    var h = App.esc(text);
    var m = App.esc(q);
    if (!m) return h;
    try {
      var re = new RegExp("(" + m.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")", "gi");
      return h.replace(re, "<mark>$1</mark>");
    } catch (e) { return h; }
  }

  function openSearch() {
    var sc = $("#search-scrim");
    var input = $("#searchInput");
    if (!sc) return;
    sc.classList.add("open");
    lockScroll(true);
    setTimeout(function () { if (input) input.focus(); }, 60);
    if (!input.value) runSearch("");
  }

  function closeSearch() {
    var sc = $("#search-scrim");
    if (!sc) return;
    sc.classList.remove("open");
    lockScroll(false);
  }

  function runSearch(q) {
    var body = $("#searchResults");
    var status = $("#searchStatus");
    q = (q || "").trim();
    if (!q) {
      status.innerHTML = '<span class="spin"></span> در حال آماده‌سازی جستجو…';
      body.innerHTML = "";
      getSearchCache().then(function () {
        if (!q && !$("#searchInput").value.trim()) {
          status.innerHTML = "برای جستجو در " + faNum(searchCache.length) + " خبر، عبارت را تایپ کنید.";
          body.innerHTML = "";
        }
      }).catch(function () { status.innerHTML = "دسترسی به فهرست اخبار ممکن نشد."; });
      return;
    }
    status.innerHTML = '<span class="spin"></span> جستجو…';
    getSearchCache()
      .then(function (items) {
        var ql = q.toLowerCase();
        var hits = items.filter(function (a) {
          return (a.title || "").toLowerCase().indexOf(ql) !== -1;
        }).slice(0, 8);
        if (!hits.length) {
          body.innerHTML = '<div class="sr-empty"><div class="big">🔍</div>نتیجه‌ای برای «' + App.esc(q) + '» یافت نشد.<br><small>عبارت دیگری را امتحان کنید.</small></div>';
          status.innerHTML = "";
          return;
        }
        status.innerHTML = faNum(hits.length) + " نتیجه برای «" + App.esc(q) + "» · <kbd style='padding:0 7px;border:1px solid var(--cream-300);border-radius:6px;font:inherit;font-size:.72rem'>Enter</kbd> برای باز کردن نتیجه اول";
        body.innerHTML = hits.map(function (a) {
          var img = a.image_url
            ? '<img src="' + App.esc(a.image_url) + '" alt="" loading="lazy" onerror="this.outerHTML=\'<div class=&quot;ph&quot;>📰</div>\'">'
            : '<div class="ph">📰</div>';
          return '<a class="sr-item" href="/articles/' + a.id + '">' + img +
            '<span class="txt"><b>' + highlight(a.title || "", q) + "</b>" +
            "<small>" + App.fmtDateDay(a.published_at) + "</small></span></a>";
        }).join("");
      })
      .catch(function () {
        body.innerHTML = '<div class="sr-empty"><div class="big">⚠️</div>خطا در جستجو. دوباره تلاش کنید.</div>';
        status.innerHTML = "";
      });
  }

  function bindSearch() {
    var sc = $("#search-scrim");
    var input = $("#searchInput");
    if (!sc || !input) return;
    var t = null;
    input.addEventListener("input", function () {
      clearTimeout(t);
      t = setTimeout(function () { runSearch(input.value); }, 160);
    });
    input.addEventListener("keydown", function (e) {
      if (e.key === "Enter") {
        e.preventDefault();
        var first = $("#searchResults .sr-item");
        if (first) location.href = first.getAttribute("href");
      } else if (e.key === "Escape") {
        closeSearch();
      }
    });
    sc.addEventListener("click", function (e) { if (e.target === sc) closeSearch(); });
    $("#searchClose").addEventListener("click", closeSearch);
    $("#searchBtn").addEventListener("click", openSearch);
  }

  /* ---------- drawer ---------- */
  function bindDrawer() {
    var btn = $("#navBtn");
    var drawer = $("#drawer");
    var scrim = $("#drawer-scrim");
    if (!btn || !drawer || !scrim) return;
    var closeTimer = null;
    /* کل آبشار ۰.۶ ثانیه: ۰.۲۴ حرکت هر آیتم + (تعداد آیتم‌ها × گام) + ۰.۰۴ بافر.
       گام با تعداد آیتم‌ها تطبیق می‌یابد (۹ آیتم → ۴۰ms مثل قبل؛ منوی بزرگ ~۵ms)
       تا منوی ۶۰+ آیتمی هم همان ۰.۶ ثانیه باز و بسته شود. */
    function cascadeStep() {
      var items = drawer.querySelectorAll(".drawer-nav a").length;
      var step = Math.max(1, Math.round(320 / Math.max(1, items - 1)));
      drawer.style.setProperty("--step", step + "ms");
      return step;
    }
    function cascadeMs() {
      var items = drawer.querySelectorAll(".drawer-nav a").length;
      return 240 + Math.max(0, items - 1) * cascadeStep() + 40;
    }
    /* The dropdown opens directly under the hamburger button: anchor its
       right edge to the button's right edge and its top to the button's
       bottom, regardless of the viewport/container width. */
    function anchorToButton() {
      var r = btn.getBoundingClientRect();
      // clientWidth = عرض viewport بدون اسکرولبار؛ هم‌راست با مختصات مرورگر
      var vw = document.documentElement.clientWidth || window.innerWidth;
      /* هم‌راستایی: کارت‌های منو ۱۲px داخلِ drawer هستند (padding .drawer-nav)،
         پس drawer را ۱۲px به سمت راست می‌بریم تا لبه‌ی راستِ کارت‌ها دقیقاً
         با لبه‌ی راستِ دکمه‌ی همبرگر در یک راستا بیفتد */
      drawer.style.right = Math.max(0, Math.round(vw - r.right - 12)) + "px";
      /* بدون فاصله: منو دقیقاً از نقطه‌ی دکمه همبرگر شروع می‌شود */
      drawer.style.top = Math.round(r.bottom) + "px";
    }
    /* همبرگر در همان نقطه‌اش به دکمه‌ی بستن (✕) تبدیل می‌شود */
    function setBtnIcon(open) {
      btn.innerHTML = open ? I.close : I.menu;
      btn.setAttribute("aria-label", open ? "بستن منو" : "باز کردن منو");
    }
    function open() {
      clearTimeout(closeTimer);
      drawer.classList.remove("closing");
      anchorToButton();
      /* گام آبشار را همین‌جا هم ست کن (نه فقط هنگام بستن) تا بازشدنِ منوی
         ۶۰+ آیتمی هم ~۰.۶ ثانیه بماند نه چند ثانیه */
      cascadeStep();
      drawer.classList.add("open");
      scrim.classList.add("open");
      btn.setAttribute("aria-expanded", "true");
      setBtnIcon(true);
      lockScroll(true);
    }
    function close() {
      if (!drawer.classList.contains("open")) return;
      /* آبشار خروجِ معکوس: آیتم‌ها از پایین به بالا یکی‌یکی محو می‌شوند (--ci)، سپس منو می‌بندد */
      drawer.classList.add("closing");
      scrim.classList.remove("open");
      btn.setAttribute("aria-expanded", "false");
      setBtnIcon(false);
      lockScroll(false);
      clearTimeout(closeTimer);
      closeTimer = setTimeout(function () {
        drawer.classList.remove("open");
        drawer.classList.remove("closing");
        drawer.style.right = "";
        drawer.style.top = "";
      }, cascadeMs());
    }
    btn.addEventListener("click", function () { drawer.classList.contains("open") ? close() : open(); });
    scrim.addEventListener("click", close);
    document.addEventListener("keydown", function (e) { if (e.key === "Escape") close(); });
    window.addEventListener("resize", function () { if (drawer.classList.contains("open")) anchorToButton(); });
    closeDrawer = close;
    /* navigating via a drawer link must close it (same cascade) */
    drawer.querySelector(".drawer-nav").addEventListener("click", function (e) {
      if (e.target.closest("a")) close();
    });
    /* if the viewport grows back past the mobile breakpoint, never leave the
       drawer + scrim stuck over the desktop layout */
    var wide = window.matchMedia("(min-width: 981px)");
    var onWide = function (e) { if (e.matches) close(); };
    if (wide.addEventListener) wide.addEventListener("change", onWide); else wide.addListener(onWide);
    /* Collapsible menu groups (BRICS): click the toggle icon to show/hide children, click the text/label to navigate to the category page */
    drawer.querySelectorAll(".nav-collapse").forEach(function(group) {
      var toggle = group.querySelector("[data-toggle]");
      if (toggle) toggle.addEventListener("click", function(e) {
        e.preventDefault();
        e.stopPropagation();
        group.classList.toggle("collapsed");
      });
    });
    /* Collapse BRICS by default */
    var bricsGroup = drawer.querySelector(".nav-collapse");
    if (bricsGroup) bricsGroup.classList.add("collapsed");
  }

  /* ---------- back to top + scroll progress ---------- */
  function bindScrollFx() {
    var toTop = $("#toTop");
    var bar = $("#progressBar");
    var ticking = false;
    function onScroll() {
      var y = window.scrollY || document.documentElement.scrollTop;
      var h = document.documentElement.scrollHeight - window.innerHeight;
      if (toTop) toTop.classList.toggle("show", y > 520);
      if (bar) bar.style.width = (h > 0 ? (y / h) * 100 : 0) + "%";
      ticking = false;
    }
    window.addEventListener("scroll", function () {
      if (!ticking) { ticking = true; requestAnimationFrame(onScroll); }
    }, { passive: true });
    if (toTop) toTop.addEventListener("click", function () {
      window.scrollTo({ top: 0, behavior: "smooth" });
    });
    onScroll();
  }

  /* ---------- bootstrap ---------- */
  document.addEventListener("DOMContentLoaded", function () {
    injectChrome();
    document.body.insertAdjacentHTML("beforeend",
      '<div class="drawer-scrim" id="drawer-scrim"></div>' +
      '<div class="drawer" id="drawer" role="dialog" aria-modal="true" aria-label="منو">' +
        '<nav class="drawer-nav" aria-label="ناوبری">' + function() {
          var out = [], g = [];
          function flushGroup() {
            if (g.length) {
              out.push('<div class="nav-collapse" data-slug="' + g[0].slug + '">');
              out.push(g.map(function(a){ return a.html; }).join(""));
              out.push("</div>");
              g = [];
            }
          }
          NAV.forEach(function (n, i) {
            var lbl = '<span class="lbl"><b>' + n.label + "</b>";
            if (n.desc) { lbl += "<small>" + n.desc + "</small>"; }
            lbl += "</span>";
            var cls = activeFor(n.href);
            if (n.depth > 0) cls += " sub d" + Math.min(n.depth, 3);
            var ic = n.icon ? '<span class="nav-ico">' + icon(n.icon) + '</span>' : '<span class="nav-ico sub-dot"></span>';
            var a = '<a class="' + cls + '" style="--i:' + i + ";--ci:" + (NAV.length - 1 - i) + '" href="' + n.href + '"' + (n.childOrder !== undefined ? ' data-order="' + n.childOrder + '"' : '') + '>' + ic + lbl;
            if (n.hasKids) {
              flushGroup();
              var chevron = '<span class="collapse-ico" data-toggle><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.8" stroke-linecap="round" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg></span>';
              g.push({ slug: n.slug, html: a + chevron + "</a>" });
            } else if (n.isChild) {
              g.push({ html: a + "</a>", isChild: true });
            } else {
              flushGroup();
              out.push(a + "</a>");
            }
          });
          flushGroup();
          return out.join("");
        }() + "</nav>" +
        '<div class="drawer-foot">' + SITE_NAME + ' · پوشش خودکار اخبار به فارسی با هوش مصنوعی' +
      '<div class="drawer-tools">' +
        '<label class="tg-wrap" id="darkToggle" title="تغییر تم">' +
          '<span class="tg-track"><span class="tg-knob"><span class="tg-ico drk-ico">🌙</span></span></span>' +
        '</label>' +
        '<label class="tg-wrap lang" id="langToggle" title="English / فارسی">' +
          '<span class="tg-track"><span class="tg-knob"><span class="tg-ico lng-ico">FA</span></span></span>' +
        '</label>' +
      "</div></div>" +
      "</div>" +
      '<div class="search-scrim" id="search-scrim">' +
        '<div class="search-panel" role="dialog" aria-modal="true" aria-label="جستجو">' +
          '<div class="search-head">' + I.search +
            '<input id="searchInput" type="search" placeholder="جستجو در عناوین اخبار…" autocomplete="off">' +
            '<span class="search-hint"><span class="kbd-hint"><kbd>Esc</kbd> بستن</span></span>' +
            '<button class="icon-btn" id="searchClose" type="button" aria-label="بستن جستجو" style="width:38px;height:38px">' + I.close + "</button>" +
          "</div>" +
          '<div class="search-status" id="searchStatus"></div>' +
          '<div class="search-body" id="searchResults"></div>' +
        "</div>" +
      "</div>" +
      '<div class="progress" aria-hidden="true"><i id="progressBar"></i></div>' +
      '<button class="to-top" id="toTop" type="button" aria-label="بازگشت به بالای صفحه">' + I.arrowUp + "</button>");
    renderDate();
    setInterval(renderDate, 60000);
    renderTicker();
    bindSearch();
    bindDrawer();
    bindScrollFx();
    document.title = (PAGE_META[currentPage()] || SITE_NAME) + " · " + SITE_NAME;
    var drawerCloseBtn = $("#drawerClose");
    if (drawerCloseBtn) {
      drawerCloseBtn.addEventListener("click", function () {
        if (closeDrawer) { closeDrawer(); return; }
        $("#drawer").classList.remove("open");
        $("#drawer-scrim").classList.remove("open");
        $("#navBtn").setAttribute("aria-expanded", "false");
        lockScroll(false);
      });
    }
    if (window.PageInit) window.PageInit();
    /* Dark mode toggle */
    (function initTheme() {
      var html = document.documentElement;
      var wrap = document.getElementById("darkToggle");
      var ico = wrap && wrap.querySelector(".tg-ico");
      function apply(t) {
        html.classList.toggle("dark-mode", t === "dark");
        if (wrap) wrap.classList.toggle("active", t === "dark");
        if (ico) ico.textContent = t === "dark" ? "☀️" : "🌙";
        try { localStorage.setItem("theme", t); } catch(e) {}
      }
      apply(localStorage.getItem("theme") || "light");
      if (wrap) wrap.addEventListener("click", function() {
        apply(html.classList.contains("dark-mode") ? "light" : "dark");
      });
    })();
    /* Language toggle (Persian / English) */
    (function initLang() {
      var html = document.documentElement;
      var wrap = document.getElementById("langToggle");
      var ico = wrap && wrap.querySelector(".tg-ico");
      function apply(l) {
        html.setAttribute("dir", l === "en" ? "ltr" : "rtl");
        html.setAttribute("lang", l === "en" ? "en" : "fa");
        if (wrap) wrap.classList.toggle("active", l === "en");
        if (ico) ico.textContent = l === "en" ? "EN" : "FA";
        try { localStorage.setItem("lang", l); } catch(e) {}
      }
      apply(localStorage.getItem("lang") || "fa");
      if (wrap) wrap.addEventListener("click", function() {
        apply(html.getAttribute("lang") === "en" ? "fa" : "en");
      });
    })();
  });

  window.App = {
    I: I,
    ICONS: ICONS,
    NAV: NAV,
    TREE: TREE,
    CATEGORIES: CATEGORIES,
    PARENT: PARENT,
    CHILDREN: CHILDREN,
    PAGE_META: PAGE_META,
    SITE_NAME: SITE_NAME,
    TG_LINK: TG_LINK,
    $: $, $$: $$,
    fetchJSON: fetchJSON,
    esc: esc,
    faNum: faNum,
    fmtDate: fmtDate,
    fmtDateDay: fmtDateDay,
    toast: toast,
    lockScroll: lockScroll,
  };
})();

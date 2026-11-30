// SHARD landing page: header state, parallax mountains, section indicator. No dependencies.
(() => {
  const header = document.querySelector(".top");
  const layers = [
    [document.querySelector(".layer-photo"), 0.25],
    [document.querySelector(".hero-copy"), 0.45],
  ];
  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  let ticking = false;
  const onScroll = () => {
    const y = window.scrollY;
    header.classList.toggle("scrolled", y > 40);
    if (!reduced && y < window.innerHeight * 1.2) {
      for (const [el, speed] of layers) {
        if (el) el.style.transform = `translate3d(0, ${y * speed}px, 0)`;
      }
    }
    ticking = false;
  };
  window.addEventListener("scroll", () => {
    if (!ticking) {
      ticking = true;
      requestAnimationFrame(onScroll);
    }
  }, { passive: true });
  onScroll();

  // Right-hand section indicator.
  const links = [...document.querySelectorAll(".rail-right a")];
  const thumb = document.querySelector(".rail-thumb");
  const sections = links.map((a) => document.getElementById(a.dataset.section));
  const setActive = (i) => {
    links.forEach((a, j) => a.classList.toggle("active", i === j));
    if (thumb) thumb.style.top = `${(i / links.length) * 100}%`;
  };
  const io = new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (e.isIntersecting) setActive(sections.indexOf(e.target));
    }
  }, { rootMargin: "-45% 0px -45% 0px" });
  sections.forEach((s) => s && io.observe(s));
  setActive(0);
})();

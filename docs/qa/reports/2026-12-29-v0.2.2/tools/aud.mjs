// audit(p,label): axe with every rule, layout faults and heading/title facts for the page as it stands
import { readFileSync, appendFileSync } from "node:fs";
const axe = readFileSync("/tmp/all/web/node_modules/axe-core/axe.min.js", "utf8");
export async function audit(p, label, out = "/tmp/film/qa/audit.log") {
  const s = await p.context().newCDPSession(p);
  await s.send("Runtime.evaluate", { expression: axe + ";0" }).catch(() => {});
  const r = await p.evaluate(async () => {
    const res = await window.axe.run(document, { resultTypes: ["violations"], rules: { region: { enabled: true } } });
    const vis = (e) => {
      const b = e.getBoundingClientRect(),
        c = getComputedStyle(e);
      return b.width > 0 && b.height > 0 && c.visibility !== "hidden" && c.opacity !== "0";
    };
    const name = (e) => (e.getAttribute("aria-label") || e.innerText || e.tagName).replace(/\s+/g, " ").slice(0, 50);
    const cut = [],
      small = [],
      off = [];
    for (const e of document.querySelectorAll("button,a,h1,h2,h3,p,span,label,td,th,input,[role=tab]")) {
      if (!vis(e)) continue;
      const b = e.getBoundingClientRect(),
        c = getComputedStyle(e);
      if (
        e.children.length === 0 &&
        e.scrollWidth > e.clientWidth + 1 &&
        c.overflowX !== "visible" &&
        !e.title &&
        e.tagName !== "INPUT"
      )
        cut.push(name(e));
      if (
        innerWidth < 500 &&
        /^(BUTTON|A|INPUT)$/.test(e.tagName) &&
        (b.height < 24 || b.width < 24) &&
        !e.closest("p") &&
        !e.classList.contains("sr-only")
      )
        small.push(`${name(e)} ${Math.round(b.width)}x${Math.round(b.height)}`);
      if (
        (b.right > innerWidth + 2 || b.left < -2) &&
        !e.closest("[class*=overflow-x],[data-slot=table-container],[role=tablist],.sr-only") &&
        !e.classList.contains("sr-only")
      ) {
        let q = e.parentElement,
          sc = false;
        while (q && q !== document.body) {
          if (/auto|scroll|hidden/.test(getComputedStyle(q).overflowX)) {
            sc = true;
            break;
          }
          q = q.parentElement;
        }
        if (!sc) off.push(name(e));
      }
    }
    return {
      v: res.violations.map(
        (v) =>
          `${v.impact} ${v.id} x${v.nodes.length}: ${v.nodes
            .slice(0, 2)
            .map((n) => n.html.replace(/\s+/g, " ").slice(0, 130))
            .join(" || ")}`,
      ),
      h1: [...document.querySelectorAll("h1")].filter(vis).map(name),
      title: document.title,
      over: document.documentElement.scrollWidth - innerWidth,
      cut: [...new Set(cut)].slice(0, 6),
      small: [...new Set(small)].slice(0, 6),
      off: [...new Set(off)].slice(0, 6),
      keys: (document.body.innerText.match(/\b[a-z]+(?:\.[a-zA-Z-]+){2,}\b/g) || [])
        .filter((k) => !/\.(test|com|local|dev|io|org)/.test(k))
        .slice(0, 4),
    };
  });
  const l = [];
  for (const v of r.v) l.push("  axe " + v);
  if (r.h1.length !== 1) l.push("  h1 " + JSON.stringify(r.h1));
  if (r.over > 0) l.push("  PAGE WIDER by " + r.over);
  for (const k of ["cut", "small", "off", "keys"]) if (r[k].length) l.push(`  ${k} ${JSON.stringify(r[k])}`);
  if (l.length) appendFileSync(out, `## ${label} [${r.title}]\n${l.join("\n")}\n`);
  return l;
}

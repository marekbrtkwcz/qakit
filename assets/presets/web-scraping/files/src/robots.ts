export interface RobotsRules {
  disallow: string[];
  crawlDelayMs?: number;
}

/**
 * Parses User-agent: * (or matching token) Disallow and Crawl-delay directives
 * from a robots.txt body.
 */
export function parseRobotsTxt(body: string, userAgent = "*"): RobotsRules {
  const target = userAgent.toLowerCase();
  const disallow: string[] = [];
  let crawlDelayMs: number | undefined;
  let active = false;

  for (const rawLine of body.split(/\r?\n/)) {
    const line = rawLine.replace(/#.*$/, "").trim();
    if (!line) continue;
    const sep = line.indexOf(":");
    if (sep < 0) continue;
    const key = line.slice(0, sep).trim().toLowerCase();
    const val = line.slice(sep + 1).trim();

    if (key === "user-agent") {
      const ua = val.toLowerCase();
      active = ua === "*" || (target !== "*" && target.includes(ua));
      continue;
    }
    if (!active) continue;
    if (key === "disallow" && val !== "") {
      disallow.push(val);
    } else if (key === "crawl-delay") {
      const secs = Number.parseFloat(val);
      if (Number.isFinite(secs) && secs >= 0) {
        crawlDelayMs = Math.ceil(secs * 1000);
      }
    }
  }
  return { disallow, crawlDelayMs };
}

/** Returns true when pathname is permitted by the parsed robots.txt rules. */
export function isAllowedByRobots(pathname: string, rules: RobotsRules): boolean {
  for (const prefix of rules.disallow) {
    if (prefix === "/" || pathname.startsWith(prefix)) {
      return false;
    }
  }
  return true;
}

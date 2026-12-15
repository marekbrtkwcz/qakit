import * as cheerio from "cheerio";
import { z } from "zod";

export const ExtractedItemSchema = z.object({
  title: z.string().min(1),
  url: z.string().url(),
  summary: z.string().default(""),
});

export const PageExtractionSchema = z.object({
  sourceUrl: z.string().url(),
  pageTitle: z.string().min(1),
  items: z.array(ExtractedItemSchema),
});

export type ExtractedItem = z.infer<typeof ExtractedItemSchema>;
export type PageExtraction = z.infer<typeof PageExtractionSchema>;

/**
 * Pure, side-effect-free HTML extractor validated with Zod.
 * Keep network/browser I/O outside this module so parsers are 100% offline-testable.
 */
export function extractPage(html: string, sourceUrl: string): PageExtraction {
  const $ = cheerio.load(html);
  const base = new URL(sourceUrl);
  const pageTitle = $("title").first().text().trim() || $("h1").first().text().trim() || base.hostname;

  const items: ExtractedItem[] = [];
  $("article[data-item]").each((_, el) => {
    const node = $(el);
    const title = node.find("h2, h3, [data-title]").first().text().trim();
    const rawHref = node.find("a[href]").first().attr("href")?.trim() ?? "";
    const summary = node.find("p, [data-summary]").first().text().trim();
    if (!title || !rawHref) return;
    items.push({
      title,
      url: new URL(rawHref, base).toString(),
      summary,
    });
  });

  return PageExtractionSchema.parse({ sourceUrl: base.toString(), pageTitle, items });
}

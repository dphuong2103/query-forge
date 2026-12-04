#!/usr/bin/env node
/**
 * Ensures every protected admin route under src/app/admin/(protected) is
 * documented in src/lib/admin-guide-data.ts (which drives both StudioSidebar
 * and /admin/guide), and that no stale/deleted routes remain listed.
 */
import fs from "node:fs";
import path from "node:path";

const webRoot = path.resolve(import.meta.dirname, "..");
const protectedRoot = path.join(webRoot, "src/app/admin/(protected)");
const guideDataFile = path.join(webRoot, "src/lib/admin-guide-data.ts");

function collectAdminRoutes(dir, rel = "") {
  const routes = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      const nextRel = rel ? `${rel}/${entry.name}` : entry.name;
      routes.push(...collectAdminRoutes(full, nextRel));
    } else if (entry.isFile() && entry.name === "page.tsx") {
      routes.push(rel ? `/admin/${rel}` : "/admin");
    }
  }
  return routes.sort();
}

const actualRoutes = new Set(collectAdminRoutes(protectedRoot));
const source = fs.readFileSync(guideDataFile, "utf8");

// Parse item blocks in ADMIN_NAV_GROUPS: { href: "...", label: "...", purpose: "..." }
const navBlockMatch = source.match(
  /export const ADMIN_NAV_GROUPS[\s\S]*?=\s*\[([\s\S]*?)\n\];/
);
if (!navBlockMatch) {
  console.error("ERROR: Could not locate ADMIN_NAV_GROUPS in admin-guide-data.ts");
  process.exit(1);
}

const navBlock = navBlockMatch[1];
const hrefMatches = [...navBlock.matchAll(/href:\s*"([^"]+)"/g)].map((m) => m[1]);
const listedRoutes = new Set(hrefMatches);

const errors = [];

if (hrefMatches.length !== listedRoutes.size) {
  errors.push("Duplicate href found in ADMIN_NAV_GROUPS.");
}

for (const route of actualRoutes) {
  if (!listedRoutes.has(route)) {
    errors.push(
      `Missing route in ADMIN_NAV_GROUPS (sidebar + /admin/guide): ${route}`
    );
  }
}

for (const route of listedRoutes) {
  if (!actualRoutes.has(route)) {
    errors.push(
      `Stale route in ADMIN_NAV_GROUPS (no matching page.tsx): ${route}`
    );
  }
}

// Verify every listed item has a non-empty label and purpose.
const labelCount = [...navBlock.matchAll(/label:\s*"([^"]+)"/g)].length;
const purposeCount = [...navBlock.matchAll(/purpose:\s*\n?\s*"([^"]+)"/g)].length;
if (purposeCount < listedRoutes.size) {
  errors.push(
    `Expected a non-empty purpose for all ${listedRoutes.size} routes in ADMIN_NAV_GROUPS (found ${purposeCount}).`
  );
}
if (labelCount < listedRoutes.size) {
  errors.push(
    `Expected a non-empty label for all ${listedRoutes.size} routes in ADMIN_NAV_GROUPS.`
  );
}

if (errors.length > 0) {
  console.error("Admin guide sync check FAILED:");
  for (const err of errors) {
    console.error(`  - ${err}`);
  }
  console.error(
    "Update web/src/lib/admin-guide-data.ts whenever you add, rename, or remove an /admin page."
  );
  process.exit(1);
}

console.log(
  `OK: admin-guide-data.ts matches all ${actualRoutes.size} protected /admin routes.`
);

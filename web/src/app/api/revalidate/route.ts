import { revalidatePath } from "next/cache";
import { NextRequest, NextResponse } from "next/server";

export async function POST(request: NextRequest) {
  const expected = (process.env.ISR_REVALIDATE_SECRET || "").trim();
  const provided = (request.headers.get("x-revalidate-secret") || "").trim();

  if (!expected || !provided || provided !== expected) {
    return NextResponse.json({ error: "Unauthorized" }, { status: 401 });
  }

  let paths: string[] = ["/", "/sitemap.xml", "/rss.xml"];
  try {
    const body = (await request.json()) as { paths?: unknown };
    if (Array.isArray(body.paths) && body.paths.length > 0) {
      paths = body.paths
        .filter((p): p is string => typeof p === "string" && p.startsWith("/"))
        .slice(0, 20);
    }
  } catch {
    // Allow empty body to revalidate default public paths.
  }

  for (const path of paths) {
    revalidatePath(path);
  }

  return NextResponse.json({ revalidated: true, paths });
}

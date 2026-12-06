
import { NextRequest, NextResponse } from "next/server";

const API_URL =
  process.env.CONTEXT_GRAPH_API_URL ?? "http://localhost:8080";

export async function GET(request: NextRequest) {
  const { searchParams } = new URL(request.url);

  const repositoryId = searchParams.get("repositoryId");
  const query = searchParams.get("query")?.trim();

  if (!repositoryId || !query) {
    return NextResponse.json(
      { error: "repositoryId and query are required" },
      { status: 400 }
    );
  }

  try {
    const response = await fetch(
      `${API_URL}/api/v1/repositories/${encodeURIComponent(repositoryId)}/entities?query=${encodeURIComponent(query)}`,
      { cache: "no-store" }
    );

    const payload = await response.json();

    if (!response.ok) {
      return NextResponse.json(
        { error: payload.error ?? "Entity search failed" },
        { status: response.status }
      );
    }

    return NextResponse.json(payload);
  } catch {
    return NextResponse.json(
      { error: "Unable to connect to backend API" },
      { status: 502 }
    );
  }
}

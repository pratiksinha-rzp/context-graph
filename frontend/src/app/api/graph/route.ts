import { NextRequest, NextResponse } from "next/server";

const API_URL =
  process.env.CONTEXT_GRAPH_API_URL ?? "http://localhost:8080";

export async function GET(request: NextRequest) {
  const { searchParams } = new URL(request.url);

  const repositoryId = searchParams.get("repositoryId");
  const entityId = searchParams.get("entityId");

  if (!repositoryId || !entityId) {
    return NextResponse.json(
      { error: "repositoryId and entityId are required" },
      { status: 400 }
    );
  }

  try {
    const baseUrl = `${API_URL}/api/v1/repositories/${repositoryId}`;

    const [dependenciesResponse, callersResponse] = await Promise.all([
      fetch(
        `${baseUrl}/graph/dependencies?entity_id=${encodeURIComponent(entityId)}`,
        { cache: "no-store" }
      ),
      fetch(
        `${baseUrl}/entities/${encodeURIComponent(entityId)}/callers`,
        { cache: "no-store" }
      ),
    ]);

    if (!dependenciesResponse.ok || !callersResponse.ok) {
      return NextResponse.json(
        { error: "Backend API request failed" },
        { status: 502 }
      );
    }

    const [dependencies, callers] = await Promise.all([
      dependenciesResponse.json(),
      callersResponse.json(),
    ]);

    return NextResponse.json({ dependencies, callers });
  } catch {
    return NextResponse.json(
      { error: "Unable to connect to backend API" },
      { status: 502 }
    );
  }
}

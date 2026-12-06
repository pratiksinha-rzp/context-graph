import {
  MarkerType,
  type Edge,
  type Node,
} from "@xyflow/react";

export type EntityData = {
  label: string;
  kind: string;
  file: string;
  description: string;
};

type ApiCallSite = {
  source_file: string;
  target_file: string;
  line: number;
  resolution_type: string;
};

type ApiEntity = {
  id: string;
  name: string;
  entity_type: string;
};

type ApiDependency = ApiEntity & {
  external_import_path?: string;
  depth: number;
  call_sites: ApiCallSite[];
  dependencies: ApiDependency[];
};

type ApiCaller = ApiEntity & {
  file_path: string;
  call_sites: ApiCallSite[];
};

export type GraphApiResponse = {
  dependencies: {
    entity: ApiEntity;
    max_depth: number;
    dependencies: ApiDependency[];
  };
  callers: {
    entity: ApiEntity;
    callers: ApiCaller[];
  };
};

type DependencyEdge = {
  source: string;
  target: string;
};

function getKind(entityType: string): string {
  const labels: Record<string, string> = {
    function: "Function",
    method: "Method",
    struct: "Struct",
    external_function: "External Function",
    external_method: "External Method",
    external_type: "External Type",
  };

  return labels[entityType] ?? entityType;
}

function getNodeStyle(kind: string): React.CSSProperties {
  if (kind.startsWith("External")) {
    return {
      background: "#382817",
      color: "#fdba74",
      border: "1px solid #f97316",
      borderRadius: 10,
      padding: 14,
      width: 210,
    };
  }

  if (kind === "Struct") {
    return {
      background: "#17372e",
      color: "#6ee7b7",
      border: "1px solid #10b981",
      borderRadius: 10,
      padding: 14,
      width: 175,
    };
  }

  if (kind === "Method") {
    return {
      background: "#29213e",
      color: "#c4b5fd",
      border: "1px solid #8b5cf6",
      borderRadius: 10,
      padding: 14,
      width: 175,
    };
  }

  return {
    background: "#172c46",
    color: "#bfdbfe",
    border: "1px solid #3b82f6",
    borderRadius: 10,
    padding: 14,
    width: 190,
    fontWeight: 600,
  };
}

function getEdgeColor(kind: string): string {
  if (kind.startsWith("External")) return "#f97316";
  if (kind === "Struct") return "#10b981";
  if (kind === "Method") return "#8b5cf6";
  return "#60a5fa";
}

function makeNode(
  entity: ApiEntity,
  file: string,
  description: string,
  position: { x: number; y: number },
): Node<EntityData> {
  const kind = getKind(entity.entity_type);

  return {
    id: entity.id,
    position,
    data: {
      label: entity.name,
      kind,
      file,
      description,
    },
    style: getNodeStyle(kind),
  };
}

export function mapApiGraph(response: GraphApiResponse): {
  nodes: Node<EntityData>[];
  edges: Edge[];
} {
  const root = response.dependencies.entity;
  const directDependencies = response.dependencies.dependencies;
  const callers = response.callers.callers;

  const nodes: Node<EntityData>[] = [];
  const edges: Edge[] = [];

  // Infer the selected entity's file from available call-site evidence.
  const rootFile =
  directDependencies
    .flatMap((dependency) => dependency.call_sites ?? [])
    .find((site) => site.source_file)?.source_file ??
  callers
    .flatMap((caller) => caller.call_sites ?? [])
    .find((site) => site.target_file)?.target_file ??
  "File path unavailable";

  // Store every unique dependency entity and its graph depth.
  const dependencyMap = new Map<string, ApiDependency>();
  const dependencyLevels = new Map<string, number>();
  const dependencyEdges: DependencyEdge[] = [];
  const edgeKeys = new Set<string>();

  // Traverse the nested dependency response breadth-first.
  const queue: {
    parentId: string;
    dependency: ApiDependency;
    level: number;
  }[] = directDependencies.map((dependency) => ({
    parentId: root.id,
    dependency,
    level: 1,
  }));

  let queueIndex = 0;

  const maxDepth = Math.max(
    1,
    response.dependencies.max_depth || 1,
  );

  while (queueIndex < queue.length) {
    const current = queue[queueIndex++];

    const { parentId, dependency, level } = current;

    if (level > maxDepth || dependency.id === root.id) {
      continue;
    }

    // Keep every actual parent-child relationship.
    const edgeKey = `${parentId}->${dependency.id}`;

    if (!edgeKeys.has(edgeKey)) {
      edgeKeys.add(edgeKey);

      dependencyEdges.push({
        source: parentId,
        target: dependency.id,
      });
    }

    const existingLevel = dependencyLevels.get(dependency.id);

    // Keep the shortest discovered depth for each unique entity.
    if (
      existingLevel !== undefined &&
      existingLevel <= level
    ) {
      continue;
    }

    dependencyMap.set(dependency.id, dependency);
    dependencyLevels.set(dependency.id, level);

    // Explore this dependency's own dependencies.
    for (const child of dependency.dependencies ?? []) {
      queue.push({
        parentId: dependency.id,
        dependency: child,
        level: level + 1,
      });
    }
  }

  // Group dependencies by their actual graph depth.
  const dependenciesByLevel = new Map<
    number,
    ApiDependency[]
  >();

  for (const [id, dependency] of dependencyMap) {
    const level = dependencyLevels.get(id)!;

    const current = dependenciesByLevel.get(level) ?? [];

    current.push(dependency);
    dependenciesByLevel.set(level, current);
  }

  // Root entity.
  nodes.push(
    makeNode(
      root,
      rootFile,
      `Selected ${getKind(root.entity_type).toLowerCase()} in the repository.`,
      { x: 0, y: 0 },
    ),
  );

  const nodeIds = new Set<string>([root.id]);

  // Place callers above the selected entity.
  const uniqueCallers = callers.filter(
    (caller, index, all) =>
      caller.id !== root.id &&
      all.findIndex((item) => item.id === caller.id) === index,
  );

  uniqueCallers.forEach((caller, index) => {
    const spacing = 250;
    const startX =
      -((uniqueCallers.length - 1) * spacing) / 2;

    if (!nodeIds.has(caller.id)) {
      nodes.push(
        makeNode(
          caller,
          caller.file_path || "File path unavailable",
          `Calls ${root.name}.`,
          {
            x: startX + index * spacing,
            y: -190,
          },
        ),
      );

      nodeIds.add(caller.id);
    }

    edges.push({
      id: `${caller.id}-${root.id}`,
      source: caller.id,
      target: root.id,
      animated: true,
      markerEnd: {
        type: MarkerType.ArrowClosed,
        color: "#60a5fa",
      },
      style: {
        stroke: "#60a5fa",
        strokeWidth: 2,
      },
    });
  });

  // Calculate vertical positions for each dependency level.
  const columns = 4;
  const horizontalSpacing = 260;
  const verticalSpacing = 170;
  const levelGap = 150;

  const levelStartY = new Map<number, number>();

  let currentY = 220;

  const sortedLevels = Array.from(
    dependenciesByLevel.keys(),
  ).sort((a, b) => a - b);

  for (const level of sortedLevels) {
    const levelDependencies =
      dependenciesByLevel.get(level) ?? [];

    levelStartY.set(level, currentY);

    const rowCount = Math.ceil(
      levelDependencies.length / columns,
    );

    currentY +=
      rowCount * verticalSpacing + levelGap;
  }

  // Position each level in a centered grid.
  for (const level of sortedLevels) {
    const levelDependencies =
      dependenciesByLevel.get(level) ?? [];

    const startY = levelStartY.get(level) ?? 220;

    levelDependencies.forEach((dependency, index) => {
      const row = Math.floor(index / columns);
      const column = index % columns;

      const itemsInRow = Math.min(
        columns,
        levelDependencies.length - row * columns,
      );

      const startX =
        -((itemsInRow - 1) * horizontalSpacing) / 2;

      const dependencyFile =
        dependency.external_import_path ||
        dependency.call_sites?.find(
          (site) => site.target_file,
        )?.target_file ||
        dependency.call_sites?.find(
          (site) => site.source_file,
        )?.source_file ||
        "File path unavailable";

      if (!nodeIds.has(dependency.id)) {
        nodes.push(
          makeNode(
            dependency,
            dependencyFile,
            dependency.external_import_path
              ? `External dependency from ${dependency.external_import_path}.`
              : `Dependency of ${root.name}.`,
            {
              x: startX + column * horizontalSpacing,
              y: startY + row * verticalSpacing,
            },
          ),
        );

        nodeIds.add(dependency.id);
      }
    });
  }

  // Create edges using actual parent-child relationships.
  for (const dependencyEdge of dependencyEdges) {
    const dependency = dependencyMap.get(
      dependencyEdge.target,
    );

    if (!dependency) continue;

    const kind = getKind(dependency.entity_type);
    const color = getEdgeColor(kind);

    edges.push({
      id: `${dependencyEdge.source}-${dependencyEdge.target}`,
      source: dependencyEdge.source,
      target: dependencyEdge.target,
      markerEnd: {
        type: MarkerType.ArrowClosed,
        color,
      },
      style: {
        stroke: color,
        strokeWidth: 1.5,
      },
    });
  }

  return { nodes, edges };
}

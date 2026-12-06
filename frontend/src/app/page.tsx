
"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { MouseEvent, ReactNode } from "react";
import EntitySearch from "@/components/EntitySearch";
import CodeViewer from "@/components/CodeViewer";

import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  useNodesState,
  useEdgesState,
  type Node,
  type Edge,
  type ReactFlowInstance,
} from "@xyflow/react";

import {
  Network,
  GitBranch,
  Box,
  Code2,
  ChevronDown,
  ChevronRight,
  PanelLeftClose,
  PanelRightClose,
  RefreshCw,
  Settings,
  CircleHelp,
  X,
  ArrowDownRight,
  ArrowUpRight,
  FileCode2,
  Layers3,
  Menu,
  Focus,
} from "lucide-react";

import "@xyflow/react/dist/style.css";

import {
  mapApiGraph,
  type EntityData,
  type GraphApiResponse,
} from "@/lib/graph";

type MobilePanel = "explorer" | "inspector" | null;

const REPOSITORY_ID = "d5cac1fb-ef35-4098-a928-889969bb69a1";
const INITIAL_ENTITY_ID = "4fc9256e-f657-4dd7-905b-364457b0e4c0";

function Home() {
  const [nodes, setNodes, onNodesChange] = useNodesState<Node<EntityData>>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);

  const [selectedNode, setSelectedNode] = useState<Node<EntityData> | null>(null);
  const [loading, setLoading] = useState(true);
  const [graphError, setGraphError] = useState<string | null>(null);

  const requestSequenceRef = useRef(0);

  // Source code viewer
  const [showCodeViewer, setShowCodeViewer] = useState(false);

  const [search, setSearch] = useState("");
  const [showExternal, setShowExternal] = useState(true);
  const [showExplorer, setShowExplorer] = useState(true);
  const [showInspector, setShowInspector] = useState(true);
  const [mobilePanel, setMobilePanel] = useState<MobilePanel>(null);

  // Focus mode state
  const [focusedNodeId, setFocusedNodeId] = useState<string | null>(null);
  const [focusedNodeIds, setFocusedNodeIds] = useState<Set<string> | null>(null);

  const graphContainerRef = useRef<HTMLDivElement>(null);

  const flowInstanceRef = useRef<
    ReactFlowInstance<Node<EntityData>, Edge> | null
  >(null);

  const resizeFrameRef = useRef<number | null>(null);
  const focusLockRef = useRef(false);
  const focusUnlockTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Fetch the selected entity's graph from the backend.
  const loadGraph = useCallback(
    async (entityId: string) => {
      const requestId = ++requestSequenceRef.current;

      setLoading(true);
      setGraphError(null);

      setFocusedNodeId(null);
      setFocusedNodeIds(null);
      focusLockRef.current = false;

      if (focusUnlockTimerRef.current) {
        clearTimeout(focusUnlockTimerRef.current);
        focusUnlockTimerRef.current = null;
      }

      try {
        const params = new URLSearchParams({
          repositoryId: REPOSITORY_ID,
          entityId,
        });

        const response = await fetch(`/api/graph?${params.toString()}`, {
          cache: "no-store",
        });

        const payload = await response.json();

        if (!response.ok) {
          throw new Error(
            typeof payload.error === "string"
              ? payload.error
              : `Graph request failed (${response.status})`,
          );
        }

        const graph = mapApiGraph(payload as GraphApiResponse);

        const selected =
          graph.nodes.find((node) => node.id === entityId) ?? null;

        if (requestId !== requestSequenceRef.current) return;

        setNodes(graph.nodes);
        setEdges(graph.edges);
        setSelectedNode(selected);
        setShowCodeViewer(false);

        requestAnimationFrame(() => {
          requestAnimationFrame(() => {
            flowInstanceRef.current?.fitView({
              padding: 0.22,
              duration: 250,
              minZoom: 0.2,
              maxZoom: 1.4,
            });
          });
        });
      } catch (error) {
        if (requestId !== requestSequenceRef.current) return;

        setGraphError(
          error instanceof Error
            ? error.message
            : "Unable to load this graph.",
        );
      } finally {
        if (requestId === requestSequenceRef.current) {
          setLoading(false);
        }
      }
    },
    [setNodes, setEdges],
  );

  // Load Connect() when the page opens.
  useEffect(() => {
    void loadGraph(INITIAL_ENTITY_ID);

    return () => {
      requestSequenceRef.current += 1;
    };
  }, [loadGraph]);

  // Focus on the selected node and its direct dependencies/callers.
  const focusNode = useCallback(
    (node: Node<EntityData>) => {
      const connectedIds = new Set<string>([node.id]);

      edges.forEach((edge) => {
        if (edge.source === node.id) {
          connectedIds.add(edge.target);
        }

        if (edge.target === node.id) {
          connectedIds.add(edge.source);
        }
      });

      const connectedNodes = nodes.filter((item) =>
        connectedIds.has(item.id),
      );

      if (!connectedNodes.length) return;

      setFocusedNodeId(node.id);
      setFocusedNodeIds(connectedIds);

      focusLockRef.current = true;

      if (focusUnlockTimerRef.current) {
        clearTimeout(focusUnlockTimerRef.current);
      }

      requestAnimationFrame(() => {
        requestAnimationFrame(() => {
          flowInstanceRef.current?.fitView({
            nodes: connectedNodes,
            padding: 0.3,
            minZoom: 0.2,
            maxZoom: 1.1,
            duration: 450,
          });

          focusUnlockTimerRef.current = setTimeout(() => {
            focusLockRef.current = false;
            focusUnlockTimerRef.current = null;
          }, 700);
        });
      });
    },
    [nodes, edges],
  );

  const fitGraph = useCallback(() => {
    if (focusLockRef.current) return;

    if (resizeFrameRef.current !== null) {
      cancelAnimationFrame(resizeFrameRef.current);
    }

    resizeFrameRef.current = requestAnimationFrame(() => {
      const container = graphContainerRef.current;

      if (
        !container ||
        container.clientWidth === 0 ||
        container.clientHeight === 0
      ) {
        return;
      }

      flowInstanceRef.current?.fitView({
        padding: 0.22,
        duration: 200,
        minZoom: 0.2,
        maxZoom: 1.4,
      });
    });
  }, []);

  useEffect(() => {
    const container = graphContainerRef.current;
    if (!container) return;

    const observer = new ResizeObserver(() => {
      fitGraph();
    });

    observer.observe(container);

    return () => {
      observer.disconnect();

      if (resizeFrameRef.current !== null) {
        cancelAnimationFrame(resizeFrameRef.current);
      }

      if (focusUnlockTimerRef.current) {
        clearTimeout(focusUnlockTimerRef.current);
      }
    };
  }, [fitGraph]);

  // Single-click: load the selected entity's dependency graph.
  const onNodeClick = useCallback(
    (_: MouseEvent, node: Node<EntityData>) => {
      setMobilePanel("inspector");

      if (node.data.kind.startsWith("External")) {
        setSelectedNode(node);
        return;
      }

      void loadGraph(node.id);
    },
    [loadGraph],
  );

  // Double-click: open source code directly.
  const onNodeDoubleClick = useCallback(
    (_: MouseEvent, node: Node<EntityData>) => {
      if (node.data.kind.startsWith("External")) return;

      // Invalidate any pending graph request triggered by the first click.
      requestSequenceRef.current += 1;

      setLoading(false);
      setGraphError(null);
      setSelectedNode(node);
      setMobilePanel("inspector");
      setShowCodeViewer(true);
    },
    [],
  );

  // Apply search, external filter and focus filter together.
  const visibleNodes = useMemo(
    () =>
      nodes.filter((node) => {
        const matchesSearch = node.data.label
          .toLowerCase()
          .includes(search.toLowerCase());

        const isExternal = node.data.kind.startsWith("External");
        const matchesExternal = showExternal || !isExternal;
        const matchesFocus = !focusedNodeIds || focusedNodeIds.has(node.id);

        return matchesSearch && matchesExternal && matchesFocus;
      }),
    [nodes, search, showExternal, focusedNodeIds],
  );

  const visibleNodeIds = useMemo(
    () => new Set(visibleNodes.map((node) => node.id)),
    [visibleNodes],
  );

  const visibleEdges = useMemo(
    () =>
      edges.filter(
        (edge) =>
          visibleNodeIds.has(edge.source) &&
          visibleNodeIds.has(edge.target),
      ),
    [edges, visibleNodeIds],
  );

  const dependencies = edges.filter(
    (edge) => edge.source === selectedNode?.id,
  );

  const callers = edges.filter(
    (edge) => edge.target === selectedNode?.id,
  );

  function selectEntity(id: string) {
    const entity = nodes.find((node) => node.id === id);

    if (!entity) return;

    setMobilePanel("inspector");

    if (entity.data.kind.startsWith("External")) {
      setSelectedNode(entity);
      return;
    }

    void loadGraph(id);
  }

  // Exit focus mode and restore all nodes matching current filters.
  function resetFocus() {
    setFocusedNodeId(null);
    setFocusedNodeIds(null);
    focusLockRef.current = false;

    if (focusUnlockTimerRef.current) {
      clearTimeout(focusUnlockTimerRef.current);
      focusUnlockTimerRef.current = null;
    }

    const restoredNodes = nodes.filter((node) => {
      const matchesSearch = node.data.label
        .toLowerCase()
        .includes(search.toLowerCase());

      const isExternal = node.data.kind.startsWith("External");

      return matchesSearch && (showExternal || !isExternal);
    });

    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        flowInstanceRef.current?.fitView({
          nodes: restoredNodes,
          padding: 0.22,
          duration: 450,
          minZoom: 0.2,
          maxZoom: 1.4,
        });
      });
    });
  }

  // Reset the complete graph and all filters.
  function resetGraph() {
    setSearch("");
    setShowExternal(true);
    setFocusedNodeId(null);
    setFocusedNodeIds(null);
    setShowCodeViewer(false);
    void loadGraph(INITIAL_ENTITY_ID);
  }

  const explorer = (
    <ExplorerPanel
      search={search}
      setSearch={setSearch}
      visibleNodes={visibleNodes}
      selectedNode={selectedNode}
      onSelect={selectEntity}
      onClose={() => {
        setShowExplorer(false);
        setMobilePanel(null);
      }}
    />
  );

  const inspector = (
    <InspectorPanel
      selectedNode={selectedNode}
      nodes={nodes}
      dependencies={dependencies}
      callers={callers}
      onSelect={selectEntity}
      onFocus={focusNode}
      onViewSource={() => setShowCodeViewer(true)}
      onClose={() => {
        setShowInspector(false);
        setMobilePanel(null);
      }}
    />
  );

  return (
    <main className="flex h-dvh min-h-0 flex-col overflow-hidden bg-[#090b10] text-[#e6eaf2]">
      {/* Header */}
      <header className="relative z-20 flex h-14 shrink-0 items-center justify-between gap-2 border-b border-[#252d3b] bg-[#10141d] px-3 sm:px-5">
        <div className="flex min-w-0 items-center gap-2 sm:gap-3">
          <button
            onClick={() =>
              setMobilePanel(mobilePanel === "explorer" ? null : "explorer")
            }
            className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-blue-500/15 text-blue-400 md:hidden"
            aria-label="Open explorer"
          >
            <Menu size={19} />
          </button>

          <div className="hidden h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-blue-500/15 text-blue-400 md:flex">
            <Network size={19} />
          </div>

          <div className="shrink-0 text-sm font-semibold tracking-tight sm:text-[15px]">
            context<span className="text-blue-400">graph</span>
          </div>

          <div className="mx-1 hidden h-5 w-px bg-[#30394a] sm:block" />

          <div className="flex min-w-0 items-center gap-2 text-xs text-[#aab4c5] sm:text-sm">
            <GitBranch size={15} className="shrink-0" />
            <span className="max-w-[105px] truncate sm:max-w-none">
              PaymentsIntegrationStudio
            </span>
            <ChevronDown size={14} className="shrink-0" />
          </div>

          <span className="hidden rounded-md border border-[#294c3d] bg-[#17372e] px-2 py-1 text-[10px] font-medium text-emerald-400 sm:block">
            MAIN
          </span>
        </div>

        <div className="flex shrink-0 items-center gap-1 sm:gap-2">
          <div className="w-[min(34vw,220px)] sm:w-64">
            <EntitySearch
              repositoryId={REPOSITORY_ID}
              onSelect={(entity) => {
                setMobilePanel("inspector");
                void loadGraph(entity.id);
              }}
            />
          </div>

          <button
            className="hidden rounded-md p-2 text-[#8993a5] hover:bg-[#1c2432] hover:text-white sm:block"
            aria-label="Settings"
          >
            <Settings size={17} />
          </button>

          <button
            className="hidden rounded-md p-2 text-[#8993a5] hover:bg-[#1c2432] hover:text-white sm:block"
            aria-label="Help"
          >
            <CircleHelp size={17} />
          </button>

          <button
            onClick={() =>
              setMobilePanel(mobilePanel === "inspector" ? null : "inspector")
            }
            className="flex h-10 w-10 items-center justify-center rounded-lg text-[#8993a5] hover:bg-[#1c2432] md:hidden"
            aria-label="Open inspector"
          >
            <PanelRightClose size={18} />
          </button>
        </div>
      </header>

      {/* Workspace */}
      <div className="relative flex min-h-0 flex-1 overflow-hidden">
        {/* Desktop Explorer */}
        {showExplorer && (
          <aside className="hidden w-[250px] shrink-0 border-r border-[#252d3b] bg-[#10141d] md:flex">
            {explorer}
          </aside>
        )}

        {/* Graph area */}
        <section className="relative flex h-full min-h-0 min-w-0 flex-1 flex-col">
          {/* Toolbar */}
          <div className="flex h-12 shrink-0 items-center justify-between gap-2 border-b border-[#252d3b] bg-[#10141d] px-2 sm:px-4">
            <div className="flex min-w-0 items-center gap-2 sm:gap-3">
              {!showExplorer && (
                <button
                  onClick={() => setShowExplorer(true)}
                  className="hidden text-[#8993a5] hover:text-white md:block"
                  aria-label="Show explorer"
                >
                  <PanelLeftClose size={16} />
                </button>
              )}

              <span className="truncate text-xs font-medium">
                Dependency graph
              </span>

              <span className="whitespace-nowrap rounded bg-[#1c2432] px-2 py-1 text-[10px] text-[#8993a5]">
                {visibleNodes.length} nodes
              </span>

              <span className="hidden whitespace-nowrap rounded bg-[#1c2432] px-2 py-1 text-[10px] text-[#8993a5] sm:block">
                {visibleEdges.length} edges
              </span>
            </div>

            <div className="flex shrink-0 items-center gap-1 sm:gap-2">
              <button
                onClick={() => setShowExternal((value) => !value)}
                className={`rounded-md border px-2 py-1.5 text-[10px] sm:px-2.5 sm:text-[11px] ${
                  showExternal
                    ? "border-[#3b82f6]/40 bg-blue-500/10 text-blue-300"
                    : "border-[#30394a] text-[#8993a5]"
                }`}
              >
                External
              </button>

              {focusedNodeId && (
                <button
                  onClick={resetFocus}
                  className="whitespace-nowrap rounded-md border border-blue-500/40 bg-blue-500/10 px-2.5 py-1.5 text-[10px] text-blue-300 hover:bg-blue-500/20 sm:text-[11px]"
                >
                  Reset Focus
                </button>
              )}

              <button
                onClick={resetGraph}
                className="rounded-md p-2 text-[#8993a5] hover:bg-[#1c2432] hover:text-white"
                title="Reset graph"
                aria-label="Reset graph"
              >
                <RefreshCw size={15} />
              </button>

              <button
                onClick={() => setShowInspector((value) => !value)}
                className="hidden rounded-md p-2 text-[#8993a5] hover:bg-[#1c2432] hover:text-white md:block"
                title="Toggle inspector"
                aria-label="Toggle inspector"
              >
                <PanelRightClose size={15} />
              </button>
            </div>
          </div>

          {/* React Flow canvas */}
          <div
            ref={graphContainerRef}
            className="relative h-full min-h-[240px] min-w-0 flex-1 overflow-hidden"
            style={{ width: "100%" }}
          >
            <ReactFlow
              nodes={visibleNodes}
              edges={visibleEdges}
              style={{ width: "100%", height: "100%" }}
              onNodesChange={onNodesChange}
              onEdgesChange={onEdgesChange}
              onNodeClick={onNodeClick}
              onNodeDoubleClick={onNodeDoubleClick}
              onInit={(instance) => {
                flowInstanceRef.current = instance;
                fitGraph();
              }}
              fitView
              fitViewOptions={{
                padding: 0.22,
                maxZoom: 1.2,
              }}
              minZoom={0.15}
              maxZoom={2}
              panOnDrag
              zoomOnPinch
              zoomOnScroll
              preventScrolling
            >
              <Background color="#283243" gap={22} size={1} />

              <Controls position="bottom-left" />

              <MiniMap
                position="bottom-right"
                nodeColor={(node) => {
                  const kind = (node.data as EntityData).kind;

                  if (kind === "Struct") return "#10b981";
                  if (kind.startsWith("External")) return "#f97316";

                  return "#3b82f6";
                }}
                maskColor="rgba(9, 11, 16, 0.75)"
              />
            </ReactFlow>

            {loading && (
              <div className="absolute inset-0 z-10 flex items-center justify-center bg-[#090b10]/65 backdrop-blur-[2px]">
                <div className="flex items-center gap-3 rounded-lg border border-[#30394a] bg-[#10141d] px-4 py-3 text-xs text-[#cbd5e1]">
                  <RefreshCw size={15} className="animate-spin text-blue-400" />
                  Loading dependency graph...
                </div>
              </div>
            )}

            {graphError && !loading && (
              <div className="absolute inset-0 z-10 flex items-center justify-center bg-[#090b10]/80 p-4">
                <div className="max-w-sm rounded-xl border border-red-500/30 bg-[#10141d] p-5 text-center">
                  <p className="mb-2 text-sm font-semibold text-red-300">
                    Unable to load graph
                  </p>
                  <p className="mb-4 text-xs leading-5 text-[#8993a5]">
                    {graphError}
                  </p>
                  <button
                    onClick={() =>
                      void loadGraph(selectedNode?.id ?? INITIAL_ENTITY_ID)
                    }
                    className="rounded-md border border-blue-500/40 bg-blue-500/10 px-4 py-2 text-xs text-blue-300 hover:bg-blue-500/20"
                  >
                    Retry
                  </button>
                </div>
              </div>
            )}
          </div>

          {/* Legend */}
          <div className="hidden h-9 shrink-0 items-center justify-between border-t border-[#252d3b] bg-[#10141d] px-4 text-[10px] text-[#657084] sm:flex">
            <div className="flex items-center gap-4">
              <span>● Functions</span>
              <span className="text-violet-400">● Methods</span>
              <span className="text-emerald-400">● Structs</span>
              <span className="text-orange-400">● External</span>
            </div>
            <span>Drag to move · Scroll to zoom · Select to inspect · Double-click to view source</span>
          </div>
        </section>

        {/* Desktop Inspector */}
        {showInspector && (
          <aside className="hidden w-[290px] shrink-0 border-l border-[#252d3b] bg-[#10141d] md:flex">
            {inspector}
          </aside>
        )}

        {/* Mobile backdrop */}
        {mobilePanel && (
          <button
            className="absolute inset-0 z-30 bg-black/60 md:hidden"
            onClick={() => setMobilePanel(null)}
            aria-label="Close panel"
          />
        )}

        {/* Mobile Explorer */}
        {mobilePanel === "explorer" && (
          <aside className="absolute inset-y-0 left-0 z-40 flex w-[min(85vw,320px)] flex-col border-r border-[#252d3b] bg-[#10141d] shadow-2xl md:hidden">
            {explorer}
          </aside>
        )}

        {/* Mobile Inspector */}
        {mobilePanel === "inspector" && (
          <aside className="safe-area-bottom absolute inset-x-0 bottom-0 z-40 flex max-h-[78%] flex-col rounded-t-2xl border-t border-[#30394a] bg-[#10141d] shadow-2xl md:hidden">
            <div className="flex justify-center py-2">
              <div className="h-1 w-10 rounded-full bg-[#475569]" />
            </div>
            {inspector}
          </aside>
        )}
      </div>

      {/* Source Code Viewer */}
      {showCodeViewer && selectedNode && (
        <CodeViewer
          repositoryId={REPOSITORY_ID}
          entityId={selectedNode.id}
          onClose={() => setShowCodeViewer(false)}
          onNavigateToEntity={async (name) => {
            const params = new URLSearchParams({
              repositoryId: REPOSITORY_ID,
              query: name,
            });

            const response = await fetch(`/api/entities?${params}`, {
              cache: "no-store",
            });

            if (!response.ok) {
              throw new Error("Entity search failed");
            }

            const payload = await response.json();

            const match = payload.entities?.find(
              (entity: { name: string; entity_type: string }) =>
                entity.name.toLowerCase() === name.toLowerCase() &&
                !entity.entity_type.startsWith("external"),
            );

            if (!match) return false;

            await loadGraph(match.id);
            return true;
          }}
        />
      )}
    </main>
  );
}

/* Explorer */

function ExplorerPanel({
  search,
  setSearch,
  visibleNodes,
  selectedNode,
  onSelect,
  onClose,
}: {
  search: string;
  setSearch: (value: string) => void;
  visibleNodes: Node<EntityData>[];
  selectedNode: Node<EntityData> | null;
  onSelect: (id: string) => void;
  onClose: () => void;
}) {
  return (
    <div className="flex min-h-0 w-full flex-1 flex-col">
      <div className="flex h-12 shrink-0 items-center justify-between border-b border-[#252d3b] px-4">
        <span className="text-[11px] font-semibold tracking-wider text-[#8993a5]">
          EXPLORER
        </span>

        <button
          onClick={onClose}
          className="flex h-9 w-9 items-center justify-center text-[#657084] hover:text-white"
          aria-label="Close explorer"
        >
          <X size={16} />
        </button>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-3">
        <div className="mb-3">
          <EntitySearch
            repositoryId={REPOSITORY_ID}
            onSelect={(entity) => {
              onSelect(entity.id);
            }}
          />
        </div>

        <div className="mb-3 flex items-center gap-2 text-xs font-medium text-[#cbd5e1]">
          <ChevronDown size={14} />
          <GitBranch size={14} />
          PaymentsIntegrationStudio
        </div>

        <div className="space-y-1 pl-4">
          <ExplorerItem
            icon={<Code2 size={14} />}
            label="Functions"
            count="28"
            color="text-blue-400"
          />
          <ExplorerItem
            icon={<GitBranch size={14} />}
            label="Methods"
            count="64"
            color="text-violet-400"
          />
          <ExplorerItem
            icon={<Box size={14} />}
            label="Structs"
            count="29"
            color="text-emerald-400"
          />
          <ExplorerItem
            icon={<Layers3 size={14} />}
            label="External entities"
            count="41"
            color="text-orange-400"
          />
        </div>

        <div className="mb-2 mt-7 text-[10px] font-semibold tracking-wider text-[#657084]">
          GRAPH ENTITIES
        </div>

        <div className="space-y-1">
          {visibleNodes.map((node) => (
            <button
              key={node.id}
              onClick={() => onSelect(node.id)}
              className={`flex min-h-10 w-full items-center gap-2 rounded-md px-2 py-2 text-left text-xs transition-colors ${
                selectedNode?.id === node.id
                  ? "bg-blue-500/10 text-blue-300"
                  : "text-[#aab4c5] hover:bg-[#1c2432]"
              }`}
            >
              <Code2
                size={14}
                className={
                  node.data.kind.startsWith("External")
                    ? "text-orange-400"
                    : "text-blue-400"
                }
              />
              <span className="truncate">{node.data.label}</span>
            </button>
          ))}
        </div>
      </div>

      <div className="shrink-0 border-t border-[#252d3b] p-3">
        <div className="flex items-center justify-between text-xs">
          <span className="text-[#8993a5]">Repository health</span>
          <span className="text-emerald-400">Synced</span>
        </div>
      </div>
    </div>
  );
}

/* Inspector */

function InspectorPanel({
  selectedNode,
  nodes,
  dependencies,
  callers,
  onSelect,
  onFocus,
  onViewSource,
  onClose,
}: {
  selectedNode: Node<EntityData> | null;
  nodes: Node<EntityData>[];
  dependencies: Edge[];
  callers: Edge[];
  onSelect: (id: string) => void;
  onFocus: (node: Node<EntityData>) => void;
  onViewSource: () => void;
  onClose: () => void;
}) {
  const isExternal = selectedNode?.data.kind.startsWith("External") ?? false;

  return (
    <div className="flex min-h-0 w-full flex-1 flex-col">
      <div className="flex h-12 shrink-0 items-center justify-between border-b border-[#252d3b] px-4">
        <span className="text-[11px] font-semibold tracking-wider text-[#8993a5]">
          ENTITY INSPECTOR
        </span>

        <button
          onClick={onClose}
          className="flex h-9 w-9 items-center justify-center text-[#657084] hover:text-white"
          aria-label="Close inspector"
        >
          <X size={16} />
        </button>
      </div>

      {selectedNode ? (
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4">
          <div className="mb-3 flex items-center gap-2">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-blue-500/10 text-blue-400">
              <Code2 size={18} />
            </div>

            <div className="min-w-0">
              <h2 className="truncate text-sm font-semibold">
                {selectedNode.data.label}
              </h2>
              <span className="text-[10px] text-blue-400">
                {selectedNode.data.kind}
              </span>
            </div>
          </div>

          <p className="mb-3 text-xs leading-5 text-[#8993a5]">
            {selectedNode.data.description}
          </p>

          <button
            onClick={() => onFocus(selectedNode)}
            className="mb-5 flex min-h-10 w-full items-center justify-center gap-2 rounded-md border border-blue-500/40 bg-blue-500/10 px-3 py-2 text-xs font-medium text-blue-300 transition-colors hover:bg-blue-500/20"
          >
            <Focus size={14} />
            Focus in graph
          </button>

          <InspectorLabel>DEFINITION</InspectorLabel>

          <div className="mb-3 flex items-start gap-2 rounded-md border border-[#252d3b] bg-[#090b10] p-3">
            <FileCode2 size={15} className="mt-0.5 shrink-0 text-[#8993a5]" />
            <span className="break-all text-[11px] leading-5 text-[#cbd5e1]">
              {selectedNode.data.file}
            </span>
          </div>

          {!isExternal && (
            <button
              onClick={onViewSource}
              className="mb-5 flex min-h-10 w-full items-center justify-center gap-2 rounded-md border border-[#30394a] bg-[#1c2432] px-3 py-2 text-xs font-medium text-[#cbd5e1] transition-colors hover:border-blue-500/50 hover:bg-blue-500/10 hover:text-blue-300"
            >
              <FileCode2 size={14} />
              View Source Code
            </button>
          )}

          <InspectorLabel>
            <span className="flex items-center gap-2">
              <ArrowDownRight size={13} className="text-emerald-400" />
              OUTGOING DEPENDENCIES ({dependencies.length})
            </span>
          </InspectorLabel>

          <div className="mb-5 space-y-1">
            {dependencies.length ? (
              dependencies.map((edge) => {
                const target = nodes.find((node) => node.id === edge.target);

                return (
                  <button
                    key={edge.id}
                    onClick={() => onSelect(edge.target)}
                    className="flex min-h-10 w-full items-center gap-2 rounded-md px-2 py-2 text-left text-xs text-[#aab4c5] hover:bg-[#1c2432]"
                  >
                    <GitBranch size={13} className="shrink-0 text-blue-400" />
                    <span className="truncate">{target?.data.label}</span>
                    <ChevronRight
                      size={13}
                      className="ml-auto shrink-0 text-[#657084]"
                    />
                  </button>
                );
              })
            ) : (
              <p className="text-xs text-[#657084]">
                No outgoing dependencies
              </p>
            )}
          </div>

          <InspectorLabel>
            <span className="flex items-center gap-2">
              <ArrowUpRight size={13} className="text-violet-400" />
              INCOMING CALLERS ({callers.length})
            </span>
          </InspectorLabel>

          <div className="space-y-1">
            {callers.length ? (
              callers.map((edge) => {
                const source = nodes.find((node) => node.id === edge.source);

                return (
                  <button
                    key={edge.id}
                    onClick={() => onSelect(edge.source)}
                    className="flex min-h-10 w-full items-center gap-2 rounded-md px-2 py-2 text-left text-xs text-[#aab4c5] hover:bg-[#1c2432]"
                  >
                    <GitBranch size={13} className="shrink-0 text-violet-400" />
                    <span className="truncate">{source?.data.label}</span>
                    <ChevronRight
                      size={13}
                      className="ml-auto shrink-0 text-[#657084]"
                    />
                  </button>
                );
              })
            ) : (
              <p className="text-xs text-[#657084]">
                No incoming callers
              </p>
            )}
          </div>
        </div>
      ) : (
        <div className="flex flex-1 items-center justify-center text-xs text-[#657084]">
          Select an entity to inspect
        </div>
      )}
    </div>
  );
}

/* Explorer category */

function ExplorerItem({
  icon,
  label,
  count,
  color,
}: {
  icon: ReactNode;
  label: string;
  count: string;
  color: string;
}) {
  return (
    <button className="flex min-h-10 w-full items-center gap-2 rounded-md px-2 py-2 text-xs text-[#aab4c5] hover:bg-[#1c2432]">
      <span className={color}>{icon}</span>
      <span>{label}</span>
      <span className="ml-auto text-[10px] text-[#657084]">{count}</span>
    </button>
  );
}

/* Inspector label */

function InspectorLabel({ children }: { children: ReactNode }) {
  return (
    <div className="mb-2 text-[10px] font-semibold tracking-wider text-[#657084]">
      {children}
    </div>
  );
}

export default Home;

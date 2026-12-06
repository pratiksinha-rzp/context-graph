"use client";

import { useEffect, useMemo, useState } from "react";
import { Highlight, themes } from "prism-react-renderer";
import { X, Copy, Check, LoaderCircle } from "lucide-react";

type SourceResponse = {
  entity_id: string;
  entity_name: string;
  entity_type: string;
  file_path: string;
  source_code: string;
  start_line: number;
  end_line: number;
};

type CodeViewerProps = {
  repositoryId: string;
  entityId: string;
  onClose: () => void;
  onNavigateToEntity: (name: string) => Promise<boolean>;
};

export default function CodeViewer({
  repositoryId,
  entityId,
  onClose,
  onNavigateToEntity,
}: CodeViewerProps) {
  const [source, setSource] = useState<SourceResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [navigating, setNavigating] = useState<string | null>(null);
  const [navigationMessage, setNavigationMessage] = useState("");

  useEffect(() => {
    const controller = new AbortController();

    async function loadSource() {
      setLoading(true);
      setError(null);
      setSource(null);

      try {
        const params = new URLSearchParams({
          repositoryId,
          entityId,
        });

        const response = await fetch(`/api/source?${params}`, {
          cache: "no-store",
          signal: controller.signal,
        });

        const payload = await response.json();

        if (!response.ok) {
          throw new Error(payload.error ?? "Unable to load source code");
        }

        setSource(payload);
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") return;

        setError(
          err instanceof Error ? err.message : "Something went wrong"
        );
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    }

    void loadSource();

    return () => controller.abort();
  }, [repositoryId, entityId]);

  const lines = useMemo(
    () => source?.source_code.split("\n") ?? [],
    [source]
  );

  async function copySource() {
    if (!source) return;

    try {
      await navigator.clipboard.writeText(source.source_code);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setError("Unable to copy source code");
    }
  }

  async function navigateToIdentifier(name: string) {
    if (navigating) return;

    setNavigating(name);
    setNavigationMessage("");

    try {
      const found = await onNavigateToEntity(name);

      if (!found) {
        setNavigationMessage(`No matching internal entity found for "${name}"`);
      }
    } catch {
      setNavigationMessage("Unable to navigate to this entity");
    } finally {
      setNavigating(null);
    }
  }

  return (
    <div
      className="fixed inset-0 z-[100] flex items-center justify-center bg-black/70 p-2 backdrop-blur-sm sm:p-6"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <section className="flex h-[92dvh] w-full max-w-6xl flex-col overflow-hidden rounded-xl border border-[#30394a] bg-[#10141d] shadow-2xl">
        <header className="flex min-h-14 shrink-0 items-center justify-between gap-3 border-b border-[#252d3b] px-3 sm:px-5">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold text-white">
                {source?.entity_name ?? "Source Code"}
              </span>

              {source && (
                <span className="rounded bg-blue-500/10 px-2 py-1 text-[10px] text-blue-300">
                  {source.entity_type}
                </span>
              )}
            </div>

            <p className="mt-0.5 truncate text-[10px] text-[#8993a5]">
              {source?.file_path ?? "Loading source file..."}
            </p>
          </div>

          <div className="flex shrink-0 items-center gap-1">
            {source && (
              <button
                onClick={copySource}
                className="flex h-9 items-center gap-2 rounded-md px-2 text-xs text-[#aab4c5] hover:bg-[#1c2432] hover:text-white"
              >
                {copied ? <Check size={15} /> : <Copy size={15} />}
                <span className="hidden sm:inline">
                  {copied ? "Copied" : "Copy"}
                </span>
              </button>
            )}

            <button
              onClick={onClose}
              className="flex h-9 w-9 items-center justify-center rounded-md text-[#8993a5] hover:bg-[#1c2432] hover:text-white"
              aria-label="Close source viewer"
            >
              <X size={17} />
            </button>
          </div>
        </header>

        {loading ? (
          <div className="flex flex-1 items-center justify-center gap-2 text-sm text-[#8993a5]">
            <LoaderCircle size={18} className="animate-spin" />
            Loading source code...
          </div>
        ) : error ? (
          <div className="flex flex-1 items-center justify-center p-6 text-center text-sm text-red-400">
            {error}
          </div>
        ) : source ? (
          <>
            <div className="flex shrink-0 items-center justify-between border-b border-[#252d3b] px-4 py-2 text-[10px] text-[#8993a5]">
              <span>{lines.length} lines</span>
              <span>
                Highlighted lines {source.start_line}–{source.end_line}
              </span>
            </div>

            {navigationMessage && (
              <div className="border-b border-[#252d3b] px-4 py-2 text-xs text-amber-300">
                {navigationMessage}
              </div>
            )}

            <div className="min-h-0 flex-1 overflow-auto bg-[#090b10] py-3 font-mono text-[11px] leading-6 sm:text-xs">
              <Highlight
                theme={themes.nightOwl}
                code={source.source_code}
                language="go"
              >
                {({ tokens, getLineProps, getTokenProps }) => (
                  <div className="min-w-max">
                    {tokens.map((line, index) => {
                      const lineNumber = index + 1;
                      const highlighted =
                        lineNumber >= source.start_line &&
                        lineNumber <= source.end_line;

                      return (
                        <div
                          key={lineNumber}
                          {...getLineProps({ line })}
                          className={`flex min-h-6 pr-6 ${
                            highlighted
                              ? "bg-blue-500/10"
                              : "hover:bg-white/[0.03]"
                          }`}
                        >
                          <span
                            className={`sticky left-0 w-14 shrink-0 select-none border-r border-[#252d3b] px-3 text-right ${
                              highlighted
                                ? "bg-[#142238] text-blue-300"
                                : "bg-[#090b10] text-[#657084]"
                            }`}
                          >
                            {lineNumber}
                          </span>

                          <span className="whitespace-pre px-4">
                            {line.map((token, tokenIndex) => {
                              const tokenProps = getTokenProps({ token });
                              const isIdentifier =
                                token.types.includes("plain")&&
                                /^[a-zA-Z_$][a-zA-Z0-9_$]*$/.test(
                                  token.content
                                );

                              return (
                                <span
                                  key={tokenIndex}
                                  {...tokenProps}
                                  onClick={
                                    isIdentifier
                                      ? () =>
                                          void navigateToIdentifier(
                                            token.content
                                          )
                                      : undefined
                                  }
                                  title={
                                    isIdentifier
                                      ? `Find ${token.content} in graph`
                                      : undefined
                                  }
                                  className={
                                    isIdentifier
                                      ? "cursor-pointer rounded-sm hover:bg-blue-500/20 hover:text-blue-300"
                                      : undefined
                                  }
                                />
                              );
                            })}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                )}
              </Highlight>
            </div>

            {navigating && (
              <div className="shrink-0 border-t border-[#252d3b] px-4 py-2 text-xs text-blue-300">
                Finding {navigating} in graph...
              </div>
            )}
          </>
        ) : null}
      </section>
    </div>
  );
}

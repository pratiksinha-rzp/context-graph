"use client";

import { useEffect, useRef, useState } from "react";
import { Search, X, LoaderCircle, Code2 } from "lucide-react";

type SearchEntity = {
  id: string;
  name: string;
  entity_type: string;
  file_path: string;
  start_line: number;
  end_line: number;
};

type EntitySearchProps = {
  repositoryId: string;
  onSelect: (entity: SearchEntity) => void;
};

export default function EntitySearch({
  repositoryId,
  onSelect,
}: EntitySearchProps) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SearchEntity[]>([]);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);

  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const value = query.trim();

    if (value.length < 2) {
      setResults([]);
      setLoading(false);
      return;
    }

    const controller = new AbortController();

    const timeout = setTimeout(async () => {
      setLoading(true);

      try {
        const params = new URLSearchParams({
          repositoryId,
          query: value,
        });

        const response = await fetch(
          `/api/entities?${params.toString()}`,
          {
            cache: "no-store",
            signal: controller.signal,
          },
        );

        if (!response.ok) {
          throw new Error("Entity search failed");
        }

        const payload = await response.json();

        setResults(payload.entities ?? []);
      } catch (error) {
        if (
          error instanceof Error &&
          error.name !== "AbortError"
        ) {
          setResults([]);
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    }, 250);

    return () => {
      clearTimeout(timeout);
      controller.abort();
    };
  }, [query, repositoryId]);

  useEffect(() => {
    function handleClickOutside(event: MouseEvent) {
      if (
        containerRef.current &&
        !containerRef.current.contains(event.target as Node)
      ) {
        setOpen(false);
      }
    }

    document.addEventListener("mousedown", handleClickOutside);

    return () => {
      document.removeEventListener(
        "mousedown",
        handleClickOutside,
      );
    };
  }, []);

  function handleSelect(entity: SearchEntity) {
    setQuery(entity.name);
    setOpen(false);
    onSelect(entity);
  }

  return (
    <div
      ref={containerRef}
      className="relative w-full"
    >
      <div className="flex h-9 w-full items-center gap-2 rounded-md border border-[#252d3b] bg-[#090b10] px-3">
        <Search
          size={14}
          className="shrink-0 text-[#8993a5]"
        />

        <input
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setOpen(true);
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              setOpen(false);
            }
          }}
          placeholder="Search entities..."
          className="w-full min-w-0 bg-transparent text-xs outline-none placeholder:text-[#657084]"
        />

        {loading && (
          <LoaderCircle
            size={14}
            className="animate-spin text-blue-400"
          />
        )}

        {query && (
          <button
            onClick={() => {
              setQuery("");
              setResults([]);
              setOpen(false);
            }}
            className="text-[#657084] hover:text-white"
            aria-label="Clear search"
          >
            <X size={14} />
          </button>
        )}
      </div>

      {open && query.trim().length >= 2 && (
        <div className="absolute left-0 right-0 top-11 z-50 max-h-[360px] overflow-y-auto rounded-lg border border-[#30394a] bg-[#10141d] p-1 shadow-2xl">
          {loading && results.length === 0 && (
            <div className="px-3 py-5 text-center text-xs text-[#8993a5]">
              Searching entities...
            </div>
          )}

          {!loading && results.length === 0 && (
            <div className="px-3 py-5 text-center text-xs text-[#8993a5]">
              No matching entities found
            </div>
          )}

          {results.map((entity) => (
            <button
              key={entity.id}
              onClick={() => handleSelect(entity)}
              className="flex w-full items-start gap-3 rounded-md px-3 py-3 text-left transition-colors hover:bg-[#1c2432]"
            >
              <div className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-blue-500/10 text-blue-400">
                <Code2 size={15} />
              </div>

              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <span className="truncate text-xs font-medium text-[#e6eaf2]">
                    {entity.name}
                  </span>

                  <span className="shrink-0 rounded bg-[#1c2432] px-1.5 py-0.5 text-[9px] text-blue-300">
                    {entity.entity_type}
                  </span>
                </div>

                <p className="mt-1 truncate text-[10px] text-[#8993a5]">
                  {entity.file_path}
                </p>

                <p className="mt-1 text-[10px] text-[#657084]">
                  Lines {entity.start_line}–{entity.end_line}
                </p>
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
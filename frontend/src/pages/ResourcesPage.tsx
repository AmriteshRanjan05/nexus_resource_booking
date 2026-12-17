import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { MapPin, Users, Search } from "lucide-react";
import { resourcesApi } from "../api/endpoints";
import { ApiClientError } from "../api/http";
import type { PaginationMeta, ResourceItem } from "../types/api";
import { Alert } from "../components/ui/Alert";
import { Badge } from "../components/ui/Badge";
import { Button, buttonClasses } from "../components/ui/Button";
import { Pagination } from "../components/ui/Pagination";
import { EmptyState, LoadingState } from "../components/ui/States";

export function ResourcesPage() {
  const [resources, setResources] = useState<ResourceItem[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | undefined>();
  const [searchInput, setSearchInput] = useState("");
  const [searchQuery, setSearchQuery] = useState("");
  const [category, setCategory] = useState("");
  const [activeOnly, setActiveOnly] = useState(true);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    async function load() {
      try {
        const res = await resourcesApi.list({
          search: searchQuery || undefined,
          category: category || undefined,
          activeOnly,
          page,
          limit: 9,
        });
        if (active) {
          setResources(res.data);
          setMeta(res.meta);
          setError(null);
        }
      } catch (err) {
        if (active) {
          setError(err instanceof ApiClientError ? err.message : "Failed to load resources.");
        }
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [searchQuery, category, activeOnly, page]);

  function handleSearchSubmit(e: FormEvent) {
    e.preventDefault();
    setLoading(true);
    setPage(1);
    setSearchQuery(searchInput.trim());
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold text-slate-900">Shared Resources</h1>
          <p className="mt-1 text-sm text-slate-600">
            Search rooms, labs, equipment, and facilities to view live availability and book slots.
          </p>
        </div>
      </div>

      <form
        onSubmit={handleSearchSubmit}
        className="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-4"
      >
        <div className="min-w-[220px] flex-1">
          <label htmlFor="resource-search" className="block text-xs font-medium text-slate-600">
            Search
          </label>
          <div className="relative mt-1">
            <Search
              className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-slate-400"
              aria-hidden="true"
            />
            <input
              id="resource-search"
              type="text"
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              placeholder="Search by name, room, or description..."
              className="block w-full rounded-lg border border-slate-300 py-2 pr-3 pl-9 text-sm text-slate-900 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/20 focus:outline-none"
            />
          </div>
        </div>

        <div className="w-44">
          <label htmlFor="resource-category" className="block text-xs font-medium text-slate-600">
            Category
          </label>
          <select
            id="resource-category"
            value={category}
            onChange={(e) => {
              setLoading(true);
              setPage(1);
              setCategory(e.target.value);
            }}
            className="mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/20 focus:outline-none"
          >
            <option value="">All categories</option>
            <option value="meeting-room">Meeting Room</option>
            <option value="laboratory">Laboratory</option>
            <option value="equipment">Equipment</option>
            <option value="sports">Sports Facility</option>
            <option value="vehicle">Vehicle</option>
          </select>
        </div>

        <label className="flex items-center gap-2 pb-2 text-sm text-slate-700">
          <input
            type="checkbox"
            checked={activeOnly}
            onChange={(e) => {
              setLoading(true);
              setPage(1);
              setActiveOnly(e.target.checked);
            }}
            className="h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
          />
          <span>Active only</span>
        </label>

        <Button type="submit" variant="secondary">
          Apply Filters
        </Button>
      </form>

      {error ? <Alert variant="error">{error}</Alert> : null}

      {loading ? (
        <LoadingState label="Searching resources..." />
      ) : resources.length === 0 ? (
        <EmptyState
          title="No matching resources"
          description="Adjust your search term or category filter to see more resources."
        />
      ) : (
        <>
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {resources.map((resource) => (
              <article
                key={resource.id}
                className="flex flex-col justify-between rounded-xl border border-slate-200 bg-white p-5 transition-shadow hover:shadow-sm"
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <Badge variant="indigo">{resource.category}</Badge>
                    <Badge variant={resource.isActive ? "emerald" : "red"}>
                      {resource.isActive ? "Active" : "Inactive"}
                    </Badge>
                  </div>
                  <h2 className="mt-3 text-lg font-semibold text-slate-900">{resource.name}</h2>
                  <p className="mt-1 line-clamp-2 text-sm text-slate-600">
                    {resource.description || "Shared schedulable resource."}
                  </p>
                  <div className="mt-4 flex flex-wrap gap-4 text-xs text-slate-500">
                    <span className="inline-flex items-center gap-1">
                      <MapPin className="h-3.5 w-3.5" aria-hidden="true" />
                      {resource.location || "Main Campus"}
                    </span>
                    <span className="inline-flex items-center gap-1">
                      <Users className="h-3.5 w-3.5" aria-hidden="true" />
                      Capacity: {resource.capacity}
                    </span>
                  </div>
                </div>

                <div className="mt-5 border-t border-slate-100 pt-4">
                  <Link
                    to={`/resources/${resource.id}`}
                    className={buttonClasses("primary", "sm", "w-full")}
                  >
                    View Availability & Book
                  </Link>
                </div>
              </article>
            ))}
          </div>

          <Pagination
            meta={meta}
            onPageChange={(nextPage) => {
              setLoading(true);
              setPage(nextPage);
            }}
          />
        </>
      )}
    </div>
  );
}

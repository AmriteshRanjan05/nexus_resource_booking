import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { Plus, Power } from "lucide-react";
import { resourcesApi } from "../api/endpoints";
import { ApiClientError } from "../api/http";
import type { AvailabilityWindow, ResourceItem } from "../types/api";
import { Alert } from "../components/ui/Alert";
import { Badge } from "../components/ui/Badge";
import { Button, buttonClasses } from "../components/ui/Button";
import { EmptyState, LoadingState } from "../components/ui/States";
import { formatMinutes, weekdayLabel } from "../utils/datetime";

const DEFAULT_WEEKDAY_WINDOWS: AvailabilityWindow[] = [1, 2, 3, 4, 5].map((dayOfWeek) => ({
  dayOfWeek,
  startMinute: 480,
  endMinute: 1200,
}));

export function AdminResourcesPage() {
  const [resources, setResources] = useState<ResourceItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [togglingId, setTogglingId] = useState<string | null>(null);

  const [name, setName] = useState("");
  const [category, setCategory] = useState("meeting-room");
  const [location, setLocation] = useState("");
  const [capacity, setCapacity] = useState("8");
  const [description, setDescription] = useState("");
  const [selectedDays, setSelectedDays] = useState<number[]>([1, 2, 3, 4, 5]);
  const [startHour, setStartHour] = useState("8");
  const [endHour, setEndHour] = useState("20");
  const [submitting, setSubmitting] = useState(false);

  const [editingResource, setEditingResource] = useState<ResourceItem | null>(null);
  const [editName, setEditName] = useState("");
  const [editLocation, setEditLocation] = useState("");
  const [editCapacity, setEditCapacity] = useState("1");
  const [editDescription, setEditDescription] = useState("");
  const [savingEdit, setSavingEdit] = useState(false);

  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    let active = true;
    async function loadAll() {
      try {
        const res = await resourcesApi.list({ activeOnly: false, page: 1, limit: 50 });
        if (active) {
          setResources(res.data);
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
    void loadAll();
    return () => {
      active = false;
    };
  }, [refreshKey]);

  function toggleDay(day: number) {
    setSelectedDays((prev) =>
      prev.includes(day) ? prev.filter((d) => d !== day) : [...prev, day].sort((a, b) => a - b),
    );
  }

  async function handleCreate(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setFeedback(null);

    const cap = Number(capacity);
    const sMin = Number(startHour) * 60;
    const eMin = Number(endHour) * 60;
    if (!Number.isFinite(cap) || cap < 1) {
      setError("Capacity must be at least 1.");
      return;
    }
    if (sMin >= eMin) {
      setError("Availability end hour must be after start hour.");
      return;
    }

    const windows: AvailabilityWindow[] =
      selectedDays.length > 0
        ? selectedDays.map((dayOfWeek) => ({ dayOfWeek, startMinute: sMin, endMinute: eMin }))
        : DEFAULT_WEEKDAY_WINDOWS;

    setSubmitting(true);
    try {
      await resourcesApi.create({
        name: name.trim(),
        category,
        description: description.trim(),
        location: location.trim(),
        capacity: cap,
        timezone: "UTC",
        isActive: true,
        availabilityWindows: windows,
      });
      setFeedback(`Created resource "${name.trim()}".`);
      setName("");
      setLocation("");
      setDescription("");
      setCapacity("8");
      setRefreshKey((k) => k + 1);
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "Failed to create resource.");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleToggleActive(resource: ResourceItem) {
    setError(null);
    setFeedback(null);
    setTogglingId(resource.id);
    try {
      await resourcesApi.update(resource.id, { isActive: !resource.isActive });
      setFeedback(`${resource.name} is now ${!resource.isActive ? "active" : "inactive"}.`);
      setRefreshKey((k) => k + 1);
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "Failed to update resource status.");
    } finally {
      setTogglingId(null);
    }
  }

  function startEdit(resource: ResourceItem) {
    setEditingResource(resource);
    setEditName(resource.name);
    setEditLocation(resource.location);
    setEditCapacity(String(resource.capacity));
    setEditDescription(resource.description);
    setError(null);
    setFeedback(null);
  }

  async function handleSaveEdit(e: FormEvent) {
    e.preventDefault();
    if (!editingResource) return;
    setSavingEdit(true);
    setError(null);
    try {
      await resourcesApi.update(editingResource.id, {
        name: editName.trim(),
        location: editLocation.trim(),
        capacity: Number(editCapacity) || 1,
        description: editDescription.trim(),
      });
      setFeedback(`Updated "${editName.trim()}".`);
      setEditingResource(null);
      setRefreshKey((k) => k + 1);
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "Failed to save changes.");
    } finally {
      setSavingEdit(false);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold text-slate-900">Admin Resource Management</h1>
        <p className="mt-1 text-sm text-slate-600">
          Create shared resources, configure weekly UTC availability windows, and toggle active
          status.
        </p>
      </div>

      {feedback ? <Alert variant="success">{feedback}</Alert> : null}
      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="grid gap-6 lg:grid-cols-3">
        {/* Create Form */}
        <section className="rounded-xl border border-slate-200 bg-white p-5">
          <div className="flex items-center gap-2 text-base font-semibold text-slate-900">
            <Plus className="h-4 w-4 text-indigo-600" aria-hidden="true" />
            <h2>Add New Resource</h2>
          </div>

          <form onSubmit={(e) => void handleCreate(e)} className="mt-4 space-y-3.5">
            <div>
              <label htmlFor="admin-res-name" className="block text-xs font-medium text-slate-700">
                Resource name
              </label>
              <input
                id="admin-res-name"
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Robotics Prototype Bench"
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label
                  htmlFor="admin-res-category"
                  className="block text-xs font-medium text-slate-700"
                >
                  Category
                </label>
                <select
                  id="admin-res-category"
                  value={category}
                  onChange={(e) => setCategory(e.target.value)}
                  className="mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
                >
                  <option value="meeting-room">Meeting Room</option>
                  <option value="laboratory">Laboratory</option>
                  <option value="equipment">Equipment</option>
                  <option value="sports">Sports Facility</option>
                  <option value="vehicle">Vehicle</option>
                </select>
              </div>
              <div>
                <label
                  htmlFor="admin-res-capacity"
                  className="block text-xs font-medium text-slate-700"
                >
                  Capacity
                </label>
                <input
                  id="admin-res-capacity"
                  type="number"
                  min={1}
                  required
                  value={capacity}
                  onChange={(e) => setCapacity(e.target.value)}
                  className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
                />
              </div>
            </div>

            <div>
              <label
                htmlFor="admin-res-location"
                className="block text-xs font-medium text-slate-700"
              >
                Location
              </label>
              <input
                id="admin-res-location"
                type="text"
                value={location}
                onChange={(e) => setLocation(e.target.value)}
                placeholder="Building B, Lab 204"
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <div>
              <label
                htmlFor="admin-res-description"
                className="block text-xs font-medium text-slate-700"
              >
                Description
              </label>
              <textarea
                id="admin-res-description"
                rows={2}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Equipment specs and access guidelines..."
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <div>
              <span className="block text-xs font-medium text-slate-700">Available Days (UTC)</span>
              <div className="mt-1.5 flex flex-wrap gap-1.5">
                {[0, 1, 2, 3, 4, 5, 6].map((day) => {
                  const active = selectedDays.includes(day);
                  return (
                    <button
                      key={day}
                      type="button"
                      onClick={() => toggleDay(day)}
                      className={`rounded-md border px-2 py-1 text-xs font-medium ${
                        active
                          ? "border-indigo-600 bg-indigo-50 text-indigo-700"
                          : "border-slate-200 bg-white text-slate-600"
                      }`}
                    >
                      {weekdayLabel(day)}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label
                  htmlFor="admin-start-hour"
                  className="block text-xs font-medium text-slate-700"
                >
                  Start Hour (UTC)
                </label>
                <input
                  id="admin-start-hour"
                  type="number"
                  min={0}
                  max={23}
                  value={startHour}
                  onChange={(e) => setStartHour(e.target.value)}
                  className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                />
              </div>
              <div>
                <label
                  htmlFor="admin-end-hour"
                  className="block text-xs font-medium text-slate-700"
                >
                  End Hour (UTC)
                </label>
                <input
                  id="admin-end-hour"
                  type="number"
                  min={1}
                  max={24}
                  value={endHour}
                  onChange={(e) => setEndHour(e.target.value)}
                  className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                />
              </div>
            </div>

            <Button type="submit" loading={submitting} className="w-full">
              Create Resource
            </Button>
          </form>
        </section>

        {/* Existing Resources Inventory */}
        <section className="space-y-4 lg:col-span-2">
          {editingResource ? (
            <form
              onSubmit={(e) => void handleSaveEdit(e)}
              className="rounded-xl border border-indigo-200 bg-indigo-50/40 p-5"
            >
              <div className="flex items-center justify-between">
                <h2 className="text-base font-semibold text-slate-900">
                  Edit Resource: {editingResource.name}
                </h2>
                <Button variant="ghost" size="sm" onClick={() => setEditingResource(null)}>
                  Cancel
                </Button>
              </div>
              <div className="mt-4 grid gap-3 sm:grid-cols-3">
                <div>
                  <label
                    htmlFor="edit-res-name"
                    className="block text-xs font-medium text-slate-700"
                  >
                    Name
                  </label>
                  <input
                    id="edit-res-name"
                    type="text"
                    required
                    value={editName}
                    onChange={(e) => setEditName(e.target.value)}
                    className="mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
                  />
                </div>
                <div>
                  <label
                    htmlFor="edit-res-location"
                    className="block text-xs font-medium text-slate-700"
                  >
                    Location
                  </label>
                  <input
                    id="edit-res-location"
                    type="text"
                    value={editLocation}
                    onChange={(e) => setEditLocation(e.target.value)}
                    className="mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
                  />
                </div>
                <div>
                  <label
                    htmlFor="edit-res-capacity"
                    className="block text-xs font-medium text-slate-700"
                  >
                    Capacity
                  </label>
                  <input
                    id="edit-res-capacity"
                    type="number"
                    min={1}
                    required
                    value={editCapacity}
                    onChange={(e) => setEditCapacity(e.target.value)}
                    className="mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
                  />
                </div>
              </div>
              <div className="mt-3">
                <label
                  htmlFor="edit-res-description"
                  className="block text-xs font-medium text-slate-700"
                >
                  Description
                </label>
                <input
                  id="edit-res-description"
                  type="text"
                  value={editDescription}
                  onChange={(e) => setEditDescription(e.target.value)}
                  className="mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
                />
              </div>
              <div className="mt-3 flex justify-end">
                <Button type="submit" size="sm" loading={savingEdit}>
                  Save Changes
                </Button>
              </div>
            </form>
          ) : null}

          {loading ? (
            <LoadingState label="Loading resource inventory..." />
          ) : resources.length === 0 ? (
            <EmptyState
              title="No resources configured"
              description="Use the form on the left to register your first shared resource."
            />
          ) : (
            <div className="space-y-3">
              {resources.map((res) => (
                <article key={res.id} className="rounded-xl border border-slate-200 bg-white p-4">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-base font-semibold text-slate-900">{res.name}</h3>
                        <Badge variant="indigo">{res.category}</Badge>
                        <Badge variant={res.isActive ? "emerald" : "red"}>
                          {res.isActive ? "Active" : "Inactive"}
                        </Badge>
                      </div>
                      <p className="mt-1 text-sm text-slate-600">{res.description}</p>
                      <p className="mt-1 text-xs text-slate-500">
                        {res.location || "No location"} · Capacity {res.capacity} ·{" "}
                        {res.availabilityWindows[0]
                          ? `${res.availabilityWindows.length} weekly window(s) (${formatMinutes(res.availabilityWindows[0].startMinute)}-${formatMinutes(res.availabilityWindows[0].endMinute)})`
                          : "Open 24/7"}
                      </p>
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        to={`/resources/${res.id}`}
                        className={buttonClasses("secondary", "sm")}
                      >
                        Schedule
                      </Link>
                      <Button variant="secondary" size="sm" onClick={() => startEdit(res)}>
                        Edit
                      </Button>
                      <Button
                        variant={res.isActive ? "danger" : "primary"}
                        size="sm"
                        loading={togglingId === res.id}
                        onClick={() => void handleToggleActive(res)}
                      >
                        <Power className="h-3.5 w-3.5" aria-hidden="true" />
                        {res.isActive ? "Deactivate" : "Activate"}
                      </Button>
                    </div>
                  </div>
                </article>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}

import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { Calendar, Clock, MapPin, RefreshCw, Users, ArrowLeft } from "lucide-react";
import { bookingsApi, resourcesApi } from "../api/endpoints";
import { ApiClientError } from "../api/http";
import type { BookedSlot, BookingItem, ResourceItem } from "../types/api";
import { Alert } from "../components/ui/Alert";
import { Badge } from "../components/ui/Badge";
import { Button, buttonClasses } from "../components/ui/Button";
import { LoadingState } from "../components/ui/States";
import {
  formatDateTimeRange,
  formatMinutes,
  todayDateInputValue,
  toUtcIso,
  weekdayLabel,
} from "../utils/datetime";

interface HourlySlot {
  startHour: number;
  label: string;
  startTime: string;
  endTime: string;
  inWindow: boolean;
  isBooked: boolean;
}

function makeIdempotencyKey(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `nexus-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function padHour(hour: number): string {
  return `${String(hour).padStart(2, "0")}:00`;
}

export function ResourceDetailPage() {
  const { id } = useParams<{ id: string }>();

  const [resource, setResource] = useState<ResourceItem | null>(null);
  const [bookedSlots, setBookedSlots] = useState<BookedSlot[]>([]);
  const [selectedDate, setSelectedDate] = useState<string>(todayDateInputValue);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [title, setTitle] = useState("");
  const [notes, setNotes] = useState("");
  const [startTime, setStartTime] = useState("10:00");
  const [endTime, setEndTime] = useState("11:00");
  const [submitting, setSubmitting] = useState(false);
  const [bookingError, setBookingError] = useState<{
    code: string;
    message: string;
    status: number;
  } | null>(null);
  const [createdBooking, setCreatedBooking] = useState<BookingItem | null>(null);

  const [refreshKey, setRefreshKey] = useState(0);
  const idempotencyKeyRef = useRef<string>(makeIdempotencyKey());

  useEffect(() => {
    if (!id) return;
    let active = true;
    async function loadAvailability() {
      try {
        const res = await resourcesApi.availability(
          id!,
          `${selectedDate}T00:00:00Z`,
          `${selectedDate}T23:59:59Z`,
        );
        if (active) {
          setResource(res.data.resource);
          setBookedSlots(res.data.bookedSlots);
          setLoadError(null);
        }
      } catch (err) {
        if (active) {
          setLoadError(
            err instanceof ApiClientError ? err.message : "Failed to load resource availability.",
          );
        }
      } finally {
        if (active) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    }
    void loadAvailability();
    return () => {
      active = false;
    };
  }, [id, selectedDate, refreshKey]);

  function handleDateChange(nextDate: string) {
    setRefreshing(true);
    setSelectedDate(nextDate);
    setBookingError(null);
    idempotencyKeyRef.current = makeIdempotencyKey();
  }

  function handleManualRefresh() {
    setRefreshing(true);
    setRefreshKey((k) => k + 1);
  }

  const hourlySlots: HourlySlot[] = useMemo(() => {
    if (!resource) return [];
    const targetDay = new Date(`${selectedDate}T00:00:00Z`).getUTCDay();
    const dayWindows = resource.availabilityWindows.filter((w) => w.dayOfWeek === targetDay);

    const slots: HourlySlot[] = [];
    for (let hour = 0; hour < 24; hour++) {
      const slotStartMin = hour * 60;
      const slotEndMin = (hour + 1) * 60;
      const inWindow =
        resource.availabilityWindows.length === 0 ||
        dayWindows.some((w) => slotStartMin >= w.startMinute && slotEndMin <= w.endMinute);

      const slotStartMs = Date.parse(`${selectedDate}T${padHour(hour)}:00Z`);
      const slotEndMs = slotStartMs + 60 * 60 * 1000;
      const isBooked = bookedSlots.some((b) => {
        const bStart = Date.parse(b.startAt);
        const bEnd = Date.parse(b.endAt);
        return bStart < slotEndMs && bEnd > slotStartMs;
      });

      if (inWindow || isBooked || (hour >= 8 && hour < 20)) {
        slots.push({
          startHour: hour,
          label: `${padHour(hour)} - ${padHour(hour + 1)}`,
          startTime: padHour(hour),
          endTime: padHour(hour + 1),
          inWindow,
          isBooked,
        });
      }
    }
    return slots;
  }, [resource, selectedDate, bookedSlots]);

  function selectSlot(slot: HourlySlot) {
    setStartTime(slot.startTime);
    setEndTime(slot.endTime);
    setBookingError(null);
    setCreatedBooking(null);
    idempotencyKeyRef.current = makeIdempotencyKey();
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!id) return;
    setBookingError(null);
    setCreatedBooking(null);

    const startAt = toUtcIso(selectedDate, startTime);
    const endAt = toUtcIso(selectedDate, endTime);
    if (Date.parse(startAt) >= Date.parse(endAt)) {
      setBookingError({
        code: "VALIDATION_ERROR",
        status: 400,
        message: "End time must be after start time.",
      });
      return;
    }

    setSubmitting(true);
    try {
      const res = await bookingsApi.create(
        {
          resourceId: id,
          title: title.trim(),
          notes: notes.trim() || undefined,
          startAt,
          endAt,
        },
        idempotencyKeyRef.current,
      );
      setCreatedBooking(res.data);
      setTitle("");
      setNotes("");
      idempotencyKeyRef.current = makeIdempotencyKey();
      setRefreshing(true);
      setRefreshKey((k) => k + 1);
    } catch (err) {
      if (err instanceof ApiClientError) {
        setBookingError({
          code: err.code,
          status: err.status,
          message: err.message,
        });
      } else {
        setBookingError({
          code: "UNKNOWN_ERROR",
          status: 500,
          message: "Failed to create booking.",
        });
      }
      idempotencyKeyRef.current = makeIdempotencyKey();
    } finally {
      setSubmitting(false);
    }
  }

  if (loading) {
    return <LoadingState label="Loading resource availability..." />;
  }

  if (loadError && !resource) {
    return (
      <div className="space-y-4">
        <Link to="/resources" className={buttonClasses("secondary", "sm")}>
          <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          Back to resources
        </Link>
        <Alert variant="error">{loadError}</Alert>
      </div>
    );
  }

  if (!resource) {
    return null;
  }

  const isConflict = bookingError?.status === 409;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <Link
            to="/resources"
            className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-600 hover:text-slate-900"
          >
            <ArrowLeft className="h-4 w-4" aria-hidden="true" />
            All resources
          </Link>
          <div className="mt-2 flex flex-wrap items-center gap-3">
            <h1 className="text-2xl font-semibold text-slate-900">{resource.name}</h1>
            <Badge variant="indigo">{resource.category}</Badge>
            <Badge variant={resource.isActive ? "emerald" : "red"}>
              {resource.isActive ? "Active" : "Inactive"}
            </Badge>
          </div>
          <p className="mt-1 text-sm text-slate-600">{resource.description}</p>
        </div>

        <div className="flex flex-wrap gap-4 rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm text-slate-600">
          <span className="inline-flex items-center gap-1.5">
            <MapPin className="h-4 w-4 text-slate-400" aria-hidden="true" />
            {resource.location || "Main Facility"}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Users className="h-4 w-4 text-slate-400" aria-hidden="true" />
            Capacity {resource.capacity}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Clock className="h-4 w-4 text-slate-400" aria-hidden="true" />
            {resource.timezone}
          </span>
        </div>
      </div>

      {!resource.isActive ? (
        <Alert variant="warning" title="Resource Deactivated">
          This resource is currently inactive and cannot accept new bookings.
        </Alert>
      ) : null}

      <div className="grid gap-6 lg:grid-cols-3">
        {/* Availability Calendar & Time Slots */}
        <section className="space-y-4 rounded-xl border border-slate-200 bg-white p-5 lg:col-span-2">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-4">
            <div>
              <h2 className="text-base font-semibold text-slate-900">Availability Calendar</h2>
              <p className="text-xs text-slate-500">
                All slot times are evaluated in UTC against MySQL active reservations.
              </p>
            </div>
            <div className="flex items-center gap-2">
              <label htmlFor="availability-date" className="sr-only">
                Select UTC date
              </label>
              <div className="relative">
                <Calendar
                  className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-slate-400"
                  aria-hidden="true"
                />
                <input
                  id="availability-date"
                  type="date"
                  value={selectedDate}
                  onChange={(e) => handleDateChange(e.target.value)}
                  className="rounded-lg border border-slate-300 py-1.5 pr-3 pl-9 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
                />
              </div>
              <Button
                variant="secondary"
                size="sm"
                loading={refreshing}
                onClick={handleManualRefresh}
                aria-label="Refresh availability"
              >
                <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                Refresh
              </Button>
            </div>
          </div>

          {/* Weekly Schedule Windows */}
          <div>
            <p className="text-xs font-medium tracking-wide text-slate-500 uppercase">
              Weekly Operating Windows
            </p>
            {resource.availabilityWindows.length === 0 ? (
              <p className="mt-1 text-sm text-slate-600">Open 24/7 (no restricted windows).</p>
            ) : (
              <div className="mt-2 flex flex-wrap gap-2">
                {resource.availabilityWindows.map((win, idx) => (
                  <span
                    key={win.id ?? `${win.dayOfWeek}-${idx}`}
                    className="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-medium text-slate-700"
                  >
                    {weekdayLabel(win.dayOfWeek)}: {formatMinutes(win.startMinute)} -{" "}
                    {formatMinutes(win.endMinute)}
                  </span>
                ))}
              </div>
            )}
          </div>

          {/* Time Slot Picker Grid */}
          <div>
            <p className="mb-2 text-xs font-medium tracking-wide text-slate-500 uppercase">
              UTC Hourly Slots for {selectedDate}
            </p>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 md:grid-cols-4">
              {hourlySlots.map((slot) => {
                const isSelected = startTime === slot.startTime && endTime === slot.endTime;
                const disabled = !slot.inWindow || slot.isBooked || !resource.isActive;
                return (
                  <button
                    key={slot.startHour}
                    type="button"
                    disabled={disabled}
                    onClick={() => selectSlot(slot)}
                    className={`rounded-lg border px-3 py-2 text-left text-xs transition-colors ${
                      slot.isBooked
                        ? "cursor-not-allowed border-red-200 bg-red-50 text-red-700"
                        : !slot.inWindow || !resource.isActive
                          ? "cursor-not-allowed border-slate-200 bg-slate-100 text-slate-400"
                          : isSelected
                            ? "border-indigo-600 bg-indigo-50 font-semibold text-indigo-800 ring-1 ring-indigo-600"
                            : "border-slate-200 bg-white text-slate-800 hover:border-indigo-300 hover:bg-indigo-50/40"
                    }`}
                  >
                    <span className="block font-medium">{slot.label}</span>
                    <span className="mt-0.5 block text-[11px]">
                      {slot.isBooked
                        ? "Booked"
                        : !slot.inWindow
                          ? "Closed"
                          : isSelected
                            ? "Selected"
                            : "Available"}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>

          {/* Reserved intervals list for selected day */}
          <div className="border-t border-slate-200 pt-4">
            <h3 className="text-sm font-medium text-slate-900">
              Active Reservations on {selectedDate} ({bookedSlots.length})
            </h3>
            {bookedSlots.length === 0 ? (
              <p className="mt-1 text-sm text-slate-500">
                No reservations hold this resource on {selectedDate}.
              </p>
            ) : (
              <ul className="mt-2 space-y-2">
                {bookedSlots.map((slot) => (
                  <li
                    key={slot.id}
                    className="flex items-center justify-between rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs text-slate-700"
                  >
                    <span>{formatDateTimeRange(slot.startAt, slot.endAt)}</span>
                    <Badge variant="amber">{slot.status}</Badge>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </section>

        {/* Booking Form */}
        <section className="rounded-xl border border-slate-200 bg-white p-5">
          <h2 className="text-base font-semibold text-slate-900">Reserve Resource</h2>
          <p className="mt-1 text-xs text-slate-500">
            Protected by MySQL row-level locking (<code>SELECT ... FOR UPDATE</code>) and
            idempotency keys.
          </p>

          {createdBooking ? (
            <Alert variant="success" title="Reservation Confirmed" className="mt-4">
              <p>
                <strong>{createdBooking.title}</strong> is confirmed.
              </p>
              <Link
                to={`/bookings/${createdBooking.id}`}
                className="mt-2 inline-block font-medium text-emerald-800 underline"
              >
                View booking details
              </Link>
            </Alert>
          ) : null}

          {bookingError ? (
            <Alert
              variant={isConflict ? "warning" : "error"}
              title={
                bookingError.code === "BOOKING_CONFLICT"
                  ? "Time Slot Conflict (409)"
                  : bookingError.code === "OUTSIDE_AVAILABILITY"
                    ? "Outside Availability Window"
                    : "Unable to Complete Booking"
              }
              action={
                isConflict ? (
                  <Button variant="secondary" size="sm" onClick={handleManualRefresh}>
                    Refresh Slots
                  </Button>
                ) : undefined
              }
              className="mt-4"
            >
              <p>{bookingError.message}</p>
              {isConflict ? (
                <p className="mt-1 text-xs">
                  Another reservation overlaps this interval. Refresh slots to pick an open window.
                </p>
              ) : null}
            </Alert>
          ) : null}

          <form onSubmit={(e) => void handleSubmit(e)} className="mt-4 space-y-4">
            <div>
              <label htmlFor="booking-title" className="block text-sm font-medium text-slate-700">
                Reservation title
              </label>
              <input
                id="booking-title"
                type="text"
                required
                minLength={2}
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="Architecture Design Sync"
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label
                  htmlFor="booking-start-time"
                  className="block text-sm font-medium text-slate-700"
                >
                  Start (UTC)
                </label>
                <input
                  id="booking-start-time"
                  type="time"
                  required
                  value={startTime}
                  onChange={(e) => {
                    setStartTime(e.target.value);
                    idempotencyKeyRef.current = makeIdempotencyKey();
                  }}
                  className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
                />
              </div>
              <div>
                <label
                  htmlFor="booking-end-time"
                  className="block text-sm font-medium text-slate-700"
                >
                  End (UTC)
                </label>
                <input
                  id="booking-end-time"
                  type="time"
                  required
                  value={endTime}
                  onChange={(e) => {
                    setEndTime(e.target.value);
                    idempotencyKeyRef.current = makeIdempotencyKey();
                  }}
                  className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
                />
              </div>
            </div>

            <div>
              <label htmlFor="booking-notes" className="block text-sm font-medium text-slate-700">
                Notes (optional)
              </label>
              <textarea
                id="booking-notes"
                rows={3}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="Equipment setup or session details..."
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <Button
              type="submit"
              loading={submitting}
              disabled={!resource.isActive}
              className="w-full"
            >
              Confirm Booking
            </Button>
          </form>
        </section>
      </div>
    </div>
  );
}

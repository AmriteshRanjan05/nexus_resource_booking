import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { ArrowLeft, CalendarClock, History } from "lucide-react";
import { bookingsApi } from "../api/endpoints";
import { ApiClientError } from "../api/http";
import type { BookingDetail } from "../types/api";
import { Alert } from "../components/ui/Alert";
import { Badge, statusBadgeVariant } from "../components/ui/Badge";
import { Button, buttonClasses } from "../components/ui/Button";
import { LoadingState } from "../components/ui/States";
import { formatDateTimeRange, formatUtcTimestamp } from "../utils/datetime";

export function BookingDetailPage() {
  const { id } = useParams<{ id: string }>();

  const [booking, setBooking] = useState<BookingDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [cancelling, setCancelling] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);

  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    if (!id) return;
    let active = true;
    async function loadDetail() {
      try {
        const res = await bookingsApi.get(id!);
        if (active) {
          setBooking(res.data);
          setError(null);
        }
      } catch (err) {
        if (active) {
          setError(err instanceof ApiClientError ? err.message : "Failed to load booking details.");
        }
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    }
    void loadDetail();
    return () => {
      active = false;
    };
  }, [id, refreshKey]);

  async function handleCancel() {
    if (!id) return;
    setCancelling(true);
    setError(null);
    setFeedback(null);
    try {
      await bookingsApi.cancel(id);
      setFeedback("Reservation cancelled successfully. Audit log recorded.");
      setRefreshKey((k) => k + 1);
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "Failed to cancel reservation.");
    } finally {
      setCancelling(false);
    }
  }

  if (loading) {
    return <LoadingState label="Loading reservation details..." />;
  }

  if (error && !booking) {
    return (
      <div className="space-y-4">
        <Link to="/bookings" className={buttonClasses("secondary", "sm")}>
          <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          Back to reservations
        </Link>
        <Alert variant="error">{error}</Alert>
      </div>
    );
  }

  if (!booking) return null;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <Link
            to="/bookings"
            className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-600 hover:text-slate-900"
          >
            <ArrowLeft className="h-4 w-4" aria-hidden="true" />
            All reservations
          </Link>
          <div className="mt-2 flex flex-wrap items-center gap-3">
            <h1 className="text-2xl font-semibold text-slate-900">{booking.title}</h1>
            <Badge variant={statusBadgeVariant(booking.status)}>{booking.status}</Badge>
          </div>
          <p className="mt-1 text-sm text-slate-600">
            Resource:{" "}
            <Link
              to={`/resources/${booking.resourceId}`}
              className="font-medium text-indigo-600 hover:underline"
            >
              {booking.resourceName ?? booking.resourceId}
            </Link>
          </p>
        </div>

        {booking.status !== "cancelled" ? (
          <Button variant="danger" loading={cancelling} onClick={() => void handleCancel()}>
            Cancel Reservation
          </Button>
        ) : null}
      </div>

      {feedback ? <Alert variant="success">{feedback}</Alert> : null}
      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="grid gap-6 lg:grid-cols-2">
        <section className="rounded-xl border border-slate-200 bg-white p-5">
          <div className="flex items-center gap-2 text-base font-semibold text-slate-900">
            <CalendarClock className="h-4 w-4 text-indigo-600" aria-hidden="true" />
            <h2>Reservation Summary</h2>
          </div>

          <dl className="mt-4 space-y-3 text-sm">
            <div className="flex justify-between gap-4 border-b border-slate-100 pb-2">
              <dt className="text-slate-500">Local Window</dt>
              <dd className="font-medium text-slate-900">
                {formatDateTimeRange(booking.startAt, booking.endAt)}
              </dd>
            </div>
            <div className="flex justify-between gap-4 border-b border-slate-100 pb-2">
              <dt className="text-slate-500">UTC Start</dt>
              <dd className="font-mono text-xs text-slate-800">
                {formatUtcTimestamp(booking.startAt)}
              </dd>
            </div>
            <div className="flex justify-between gap-4 border-b border-slate-100 pb-2">
              <dt className="text-slate-500">UTC End</dt>
              <dd className="font-mono text-xs text-slate-800">
                {formatUtcTimestamp(booking.endAt)}
              </dd>
            </div>
            <div className="flex justify-between gap-4 border-b border-slate-100 pb-2">
              <dt className="text-slate-500">Reserved By</dt>
              <dd className="text-slate-900">{booking.userName ?? booking.userId}</dd>
            </div>
            {booking.notes ? (
              <div className="pt-1">
                <dt className="text-slate-500">Notes</dt>
                <dd className="mt-1 rounded-lg bg-slate-50 p-3 text-slate-700">{booking.notes}</dd>
              </div>
            ) : null}
          </dl>
        </section>

        <section className="rounded-xl border border-slate-200 bg-white p-5">
          <div className="flex items-center gap-2 text-base font-semibold text-slate-900">
            <History className="h-4 w-4 text-indigo-600" aria-hidden="true" />
            <h2>Audit History</h2>
          </div>

          {booking.auditLogs.length === 0 ? (
            <p className="mt-4 text-sm text-slate-500">No audit entries recorded.</p>
          ) : (
            <ol className="mt-4 space-y-3">
              {booking.auditLogs.map((entry) => (
                <li
                  key={entry.id}
                  className="rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-sm"
                >
                  <div className="flex items-center justify-between gap-2">
                    <Badge
                      variant={
                        entry.action === "CANCELLED"
                          ? "red"
                          : entry.action === "CONFIRMED"
                            ? "emerald"
                            : "indigo"
                      }
                    >
                      {entry.action}
                    </Badge>
                    <span className="font-mono text-xs text-slate-500">
                      {formatUtcTimestamp(entry.createdAt)}
                    </span>
                  </div>
                  <p className="mt-1.5 text-slate-800">{entry.details}</p>
                  <p className="mt-0.5 text-xs text-slate-500">
                    Actor: {entry.actorName ?? entry.actorId}
                  </p>
                </li>
              ))}
            </ol>
          )}
        </section>
      </div>
    </div>
  );
}

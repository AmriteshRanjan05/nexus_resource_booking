import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { bookingsApi } from "../api/endpoints";
import { ApiClientError } from "../api/http";
import { useAuth } from "../context/AuthContext";
import type { BookingItem, BookingStatus, PaginationMeta } from "../types/api";
import { Alert } from "../components/ui/Alert";
import { Badge, statusBadgeVariant } from "../components/ui/Badge";
import { Button, buttonClasses } from "../components/ui/Button";
import { Pagination } from "../components/ui/Pagination";
import { EmptyState, LoadingState } from "../components/ui/States";
import { formatDateTimeRange } from "../utils/datetime";

export function BookingsPage() {
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";

  const [bookings, setBookings] = useState<BookingItem[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | undefined>();
  const [statusFilter, setStatusFilter] = useState<"" | BookingStatus>("");
  const [mineOnly, setMineOnly] = useState(true);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [cancellingId, setCancellingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);

  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    let active = true;
    async function loadBookings() {
      try {
        const res = await bookingsApi.list({
          mine: isAdmin ? mineOnly : true,
          status: statusFilter || undefined,
          page,
          limit: 10,
        });
        if (active) {
          setBookings(res.data);
          setMeta(res.meta);
          setError(null);
        }
      } catch (err) {
        if (active) {
          setError(err instanceof ApiClientError ? err.message : "Failed to load reservations.");
        }
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    }
    void loadBookings();
    return () => {
      active = false;
    };
  }, [isAdmin, mineOnly, statusFilter, page, refreshKey]);

  async function handleCancel(bookingId: string) {
    setError(null);
    setFeedback(null);
    setCancellingId(bookingId);
    try {
      await bookingsApi.cancel(bookingId);
      setFeedback("Reservation cancelled and time slot released.");
      setRefreshKey((k) => k + 1);
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "Failed to cancel reservation.");
    } finally {
      setCancellingId(null);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold text-slate-900">
            {isAdmin && !mineOnly ? "All Organization Reservations" : "My Reservations"}
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Track upcoming holds, review audit history, or cancel permitted bookings.
          </p>
        </div>
        <Link to="/resources" className={buttonClasses("primary", "md")}>
          New Reservation
        </Link>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white p-4">
        <div className="flex flex-wrap items-center gap-3">
          <label htmlFor="booking-status-filter" className="text-xs font-medium text-slate-600">
            Status
          </label>
          <select
            id="booking-status-filter"
            value={statusFilter}
            onChange={(e) => {
              setLoading(true);
              setPage(1);
              setStatusFilter(e.target.value as "" | BookingStatus);
            }}
            className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none"
          >
            <option value="">All statuses</option>
            <option value="confirmed">Confirmed</option>
            <option value="pending">Pending</option>
            <option value="cancelled">Cancelled</option>
          </select>

          {isAdmin ? (
            <label className="flex items-center gap-2 text-sm text-slate-700">
              <input
                type="checkbox"
                checked={!mineOnly}
                onChange={(e) => {
                  setLoading(true);
                  setPage(1);
                  setMineOnly(!e.target.checked);
                }}
                className="h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
              />
              <span>Show all users (Admin)</span>
            </label>
          ) : null}
        </div>
      </div>

      {feedback ? <Alert variant="success">{feedback}</Alert> : null}
      {error ? <Alert variant="error">{error}</Alert> : null}

      {loading ? (
        <LoadingState label="Loading reservations..." />
      ) : bookings.length === 0 ? (
        <EmptyState
          title="No reservations found"
          description="No reservations match your active filters."
          action={
            <Link to="/resources" className={buttonClasses("primary", "sm")}>
              Book a resource
            </Link>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-xl border border-slate-200 bg-white">
          {/* Mobile card layout */}
          <ul className="divide-y divide-slate-200 md:hidden">
            {bookings.map((booking) => (
              <li key={booking.id} className="space-y-3 p-4">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <Link
                      to={`/bookings/${booking.id}`}
                      className="block font-medium text-slate-900 hover:text-indigo-600"
                    >
                      {booking.title}
                    </Link>
                    <Link
                      to={`/resources/${booking.resourceId}`}
                      className="mt-0.5 block text-xs text-slate-600 hover:text-indigo-600 hover:underline"
                    >
                      {booking.resourceName ?? booking.resourceId}
                    </Link>
                  </div>
                  <Badge variant={statusBadgeVariant(booking.status)}>{booking.status}</Badge>
                </div>
                <p className="text-xs text-slate-500">
                  {formatDateTimeRange(booking.startAt, booking.endAt)}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                  <Link to={`/bookings/${booking.id}`} className={buttonClasses("secondary", "sm")}>
                    Details
                  </Link>
                  {booking.status !== "cancelled" ? (
                    <Button
                      variant="danger"
                      size="sm"
                      loading={cancellingId === booking.id}
                      onClick={() => void handleCancel(booking.id)}
                    >
                      Cancel
                    </Button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>

          {/* Desktop table layout */}
          <div className="hidden overflow-x-auto md:block">
            <table className="min-w-full divide-y divide-slate-200 text-sm">
              <thead className="bg-slate-50 text-left text-xs font-medium text-slate-500 uppercase">
                <tr>
                  <th className="px-5 py-3">Reservation</th>
                  <th className="px-5 py-3">Resource</th>
                  <th className="px-5 py-3">Time Window</th>
                  <th className="px-5 py-3">Status</th>
                  <th className="px-5 py-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200">
                {bookings.map((booking) => (
                  <tr key={booking.id} className="hover:bg-slate-50">
                    <td className="px-5 py-4">
                      <Link
                        to={`/bookings/${booking.id}`}
                        className="font-medium text-slate-900 hover:text-indigo-600"
                      >
                        {booking.title}
                      </Link>
                      {booking.userName ? (
                        <p className="text-xs text-slate-500">By {booking.userName}</p>
                      ) : null}
                    </td>
                    <td className="px-5 py-4 text-slate-700">
                      <Link
                        to={`/resources/${booking.resourceId}`}
                        className="hover:text-indigo-600 hover:underline"
                      >
                        {booking.resourceName ?? booking.resourceId}
                      </Link>
                    </td>
                    <td className="px-5 py-4 text-slate-600">
                      {formatDateTimeRange(booking.startAt, booking.endAt)}
                    </td>
                    <td className="px-5 py-4">
                      <Badge variant={statusBadgeVariant(booking.status)}>{booking.status}</Badge>
                    </td>
                    <td className="px-5 py-4 text-right">
                      <div className="inline-flex items-center gap-2">
                        <Link
                          to={`/bookings/${booking.id}`}
                          className={buttonClasses("secondary", "sm")}
                        >
                          Details
                        </Link>
                        {booking.status !== "cancelled" ? (
                          <Button
                            variant="danger"
                            size="sm"
                            loading={cancellingId === booking.id}
                            onClick={() => void handleCancel(booking.id)}
                          >
                            Cancel
                          </Button>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="px-5 pb-4">
            <Pagination
              meta={meta}
              onPageChange={(nextPage) => {
                setLoading(true);
                setPage(nextPage);
              }}
            />
          </div>
        </div>
      )}
    </div>
  );
}

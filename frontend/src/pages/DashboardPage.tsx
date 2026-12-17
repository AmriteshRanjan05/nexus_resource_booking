import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Boxes, CalendarCheck2, Clock3, XCircle, ArrowRight } from "lucide-react";
import { bookingsApi } from "../api/endpoints";
import { ApiClientError } from "../api/http";
import type { DashboardSummary } from "../types/api";
import { useAuth } from "../context/AuthContext";
import { Alert } from "../components/ui/Alert";
import { Badge, statusBadgeVariant } from "../components/ui/Badge";
import { buttonClasses } from "../components/ui/Button";
import { EmptyState, LoadingState } from "../components/ui/States";
import { formatDateTimeRange } from "../utils/datetime";

export function DashboardPage() {
  const { user } = useAuth();
  const [summary, setSummary] = useState<DashboardSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    async function loadSummary() {
      try {
        const res = await bookingsApi.dashboard();
        if (active) {
          setSummary(res.data);
          setError(null);
        }
      } catch (err) {
        if (active) {
          setError(
            err instanceof ApiClientError ? err.message : "Failed to load scheduling dashboard.",
          );
        }
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    }
    void loadSummary();
    return () => {
      active = false;
    };
  }, []);

  if (loading) {
    return <LoadingState label="Loading dashboard metrics..." />;
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold text-slate-900">Scheduling Dashboard</h1>
          <p className="mt-1 text-sm text-slate-600">
            Welcome back, {user?.name ?? "Member"}. Live availability and reservation metrics from
            MySQL.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link to="/resources" className={buttonClasses("primary", "md")}>
            Browse Resources
          </Link>
          <Link to="/bookings" className={buttonClasses("secondary", "md")}>
            My Reservations
          </Link>
        </div>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}

      {summary ? (
        <>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard
              title="Active Resources"
              value={`${summary.activeResources} / ${summary.totalResources}`}
              subtitle="Bookable shared resources"
              icon={Boxes}
              accent="text-indigo-600 bg-indigo-50"
            />
            <StatCard
              title="Upcoming Confirmed"
              value={String(summary.upcomingConfirmedBookings)}
              subtitle="System-wide active holds"
              icon={CalendarCheck2}
              accent="text-emerald-600 bg-emerald-50"
            />
            <StatCard
              title="My Upcoming"
              value={String(summary.myUpcomingBookings)}
              subtitle="Your scheduled reservations"
              icon={Clock3}
              accent="text-sky-600 bg-sky-50"
            />
            <StatCard
              title="Cancelled Bookings"
              value={String(summary.cancelledBookings)}
              subtitle="Released time slots"
              icon={XCircle}
              accent="text-amber-600 bg-amber-50"
            />
          </div>

          <section className="rounded-xl border border-slate-200 bg-white">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <div>
                <h2 className="text-base font-semibold text-slate-900">Recent Reservations</h2>
                <p className="text-xs text-slate-500">Latest booking activity across Nexus</p>
              </div>
              <Link
                to="/bookings"
                className="inline-flex items-center gap-1 text-sm font-medium text-indigo-600 hover:text-indigo-500"
              >
                <span>View all</span>
                <ArrowRight className="h-4 w-4" aria-hidden="true" />
              </Link>
            </div>

            {summary.recentBookings.length === 0 ? (
              <div className="p-6">
                <EmptyState
                  title="No reservations yet"
                  description="Pick an active resource to reserve your first time slot."
                  action={
                    <Link to="/resources" className={buttonClasses("primary", "sm")}>
                      Explore resources
                    </Link>
                  }
                />
              </div>
            ) : (
              <ul className="divide-y divide-slate-200">
                {summary.recentBookings.map((booking) => (
                  <li
                    key={booking.id}
                    className="flex flex-wrap items-center justify-between gap-4 px-5 py-4 hover:bg-slate-50"
                  >
                    <div className="min-w-0">
                      <Link
                        to={`/bookings/${booking.id}`}
                        className="font-medium text-slate-900 hover:text-indigo-600"
                      >
                        {booking.title}
                      </Link>
                      <p className="mt-0.5 text-sm text-slate-500">
                        {booking.resourceName ?? booking.resourceId} ·{" "}
                        {formatDateTimeRange(booking.startAt, booking.endAt)}
                      </p>
                    </div>
                    <div className="flex items-center gap-3">
                      <Badge variant={statusBadgeVariant(booking.status)}>{booking.status}</Badge>
                      <Link
                        to={`/bookings/${booking.id}`}
                        className={buttonClasses("secondary", "sm")}
                      >
                        Details
                      </Link>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      ) : null}
    </div>
  );
}

function StatCard({
  title,
  value,
  subtitle,
  icon: Icon,
  accent,
}: {
  title: string;
  value: string;
  subtitle: string;
  icon: typeof Boxes;
  accent: string;
}) {
  return (
    <div className="rounded-xl border border-slate-200 bg-white p-5">
      <div className="flex items-center justify-between">
        <p className="text-sm font-medium text-slate-500">{title}</p>
        <span className={`rounded-lg p-2 ${accent}`}>
          <Icon className="h-4 w-4" aria-hidden="true" />
        </span>
      </div>
      <p className="mt-3 text-2xl font-semibold text-slate-900">{value}</p>
      <p className="mt-1 text-xs text-slate-500">{subtitle}</p>
    </div>
  );
}

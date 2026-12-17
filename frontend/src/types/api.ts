export type UserRole = "admin" | "member";
export type BookingStatus = "pending" | "confirmed" | "cancelled";

export interface ApiErrorBody {
  error: {
    code: string;
    message: string;
    requestId?: string;
  };
}

export interface PaginationMeta {
  page: number;
  limit: number;
  total: number;
  totalPages: number;
}

export interface ApiSuccess<T> {
  data: T;
  meta?: PaginationMeta;
}

export interface UserProfile {
  id: string;
  email: string;
  name: string;
  role: UserRole;
  createdAt?: string;
}

export interface AvailabilityWindow {
  id?: string;
  resourceId?: string;
  dayOfWeek: number;
  startMinute: number;
  endMinute: number;
}

export interface ResourceItem {
  id: string;
  name: string;
  category: string;
  description: string;
  location: string;
  capacity: number;
  timezone: string;
  isActive: boolean;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  availabilityWindows: AvailabilityWindow[];
}

export interface BookedSlot {
  id: string;
  startAt: string;
  endAt: string;
  status: string;
}

export interface ResourceAvailabilityResponse {
  resource: ResourceItem;
  from: string;
  to: string;
  bookedSlots: BookedSlot[];
}

export interface BookingItem {
  id: string;
  resourceId: string;
  resourceName?: string;
  userId: string;
  userName?: string;
  title: string;
  notes: string;
  startAt: string;
  endAt: string;
  status: BookingStatus;
  idempotencyKey?: string;
  cancelledAt?: string | null;
  cancelledBy?: string;
  createdAt: string;
  updatedAt: string;
}

export interface AuditLogEntry {
  id: string;
  bookingId: string;
  actorId: string;
  actorName?: string;
  action: "CREATED" | "CONFIRMED" | "CANCELLED";
  details: string;
  createdAt: string;
}

export interface BookingDetail extends BookingItem {
  auditLogs: AuditLogEntry[];
}

export interface DashboardSummary {
  totalResources: number;
  activeResources: number;
  upcomingConfirmedBookings: number;
  myUpcomingBookings: number;
  cancelledBookings: number;
  recentBookings: BookingItem[];
}

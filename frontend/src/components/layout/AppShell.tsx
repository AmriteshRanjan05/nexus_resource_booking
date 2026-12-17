import { Calendar, Clock, LayoutDashboard, Layers, ShieldCheck } from "lucide-react";
import type { ReactNode } from "react";

const navItems = [
  { label: "Dashboard", icon: LayoutDashboard, active: true, badge: "Phase 5" },
  { label: "Resources", icon: Layers, active: false, badge: "Phase 7" },
  { label: "Availability", icon: Calendar, active: false, badge: "Phase 7" },
  { label: "My Bookings", icon: Clock, active: false, badge: "Phase 7" },
  { label: "Admin", icon: ShieldCheck, active: false, badge: "Phase 7" },
];

export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-screen bg-slate-50 text-slate-900 flex flex-col md:flex-row">
      <aside className="w-full md:w-64 bg-slate-950 text-slate-100 flex flex-col border-b md:border-b-0 md:border-r border-slate-800 shrink-0">
        <div className="px-5 py-5 border-b border-slate-800 flex items-center gap-3">
          <div className="h-9 w-9 rounded-lg bg-emerald-500 flex items-center justify-center font-bold text-slate-950">
            NX
          </div>
          <div>
            <p className="font-semibold tracking-tight text-white">Nexus</p>
            <p className="text-xs text-slate-400">Resource Scheduling</p>
          </div>
        </div>

        <nav aria-label="Primary navigation" className="p-3 flex-1 space-y-1">
          {navItems.map((item) => {
            const Icon = item.icon;
            return (
              <div
                key={item.label}
                className={`flex items-center justify-between rounded-lg px-3 py-2 text-sm ${
                  item.active
                    ? "bg-emerald-500/15 text-emerald-200 border border-emerald-500/30 font-medium"
                    : "text-slate-400"
                }`}
              >
                <span className="flex items-center gap-2.5">
                  <Icon className="h-4 w-4" />
                  {item.label}
                </span>
                <span className="text-[10px] uppercase tracking-wider px-1.5 py-0.5 rounded bg-slate-900 text-slate-400 border border-slate-800">
                  {item.badge}
                </span>
              </div>
            );
          })}
        </nav>
      </aside>

      <div className="flex-1 flex flex-col min-w-0">
        <header className="bg-white border-b border-slate-200 px-6 py-4 flex items-center justify-between">
          <div>
            <h1 className="text-lg font-semibold text-slate-900">Nexus Platform Initialization</h1>
            <p className="text-sm text-slate-500">
              Phase 5 foundation — Go net/http + database/sql + MySQL 8.4 + React + TypeScript
            </p>
          </div>
          <span className="inline-flex items-center rounded-full bg-slate-100 px-3 py-1 text-xs font-medium text-slate-700 border border-slate-200">
            v0.1.0-phase5
          </span>
        </header>
        <main className="flex-1 p-6 max-w-5xl w-full">{children}</main>
      </div>
    </div>
  );
}
